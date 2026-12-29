package usecase

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

// CronTickResult は 1 回の定期実行（/api/internal/cron/tick）の処理結果サマリーである．
type CronTickResult struct {
	ExpiredSessionsDeleted int64 `json:"expired_sessions_deleted"`
	GroupsSynced           int   `json:"groups_synced"`
	RemindsSent            int   `json:"reminds_sent"`
	SummariesSent          int   `json:"summaries_sent"`
}

// CronUsecase は外部 Cron から定期実行され，期限切れセッション掃除・自動同期・リマインド・朝夕サマリーを処理する．
type CronUsecase struct {
	sessionRepo port.SessionRepository
	groupRepo   port.GroupRepository
	taskRepo    port.TaskRepository
	logRepo     port.NotificationLogRepository
	syncUC      *SyncUsecase
	aiService   port.AIService
	webPush     port.WebPushService
	lineService port.LineService
	loc         *time.Location
}

func NewCronUsecase(
	sr port.SessionRepository,
	gr port.GroupRepository,
	tr port.TaskRepository,
	lr port.NotificationLogRepository,
	syncUC *SyncUsecase,
	ai port.AIService,
	wp port.WebPushService,
	ls port.LineService,
) *CronUsecase {
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		loc = time.FixedZone("JST", 9*60*60)
	}
	return &CronUsecase{
		sessionRepo: sr,
		groupRepo:   gr,
		taskRepo:    tr,
		logRepo:     lr,
		syncUC:      syncUC,
		aiService:   ai,
		webPush:     wp,
		lineService: ls,
		loc:         loc,
	}
}

// Tick は 5 分おき等の外部 Cron から呼び出されるメイン処理である．
func (uc *CronUsecase) Tick(ctx context.Context) (*CronTickResult, error) {
	result := &CronTickResult{}
	now := time.Now().In(uc.loc)

	// 1. 期限切れセッション掃除
	if deleted, err := uc.sessionRepo.DeleteExpired(ctx); err != nil {
		slog.Warn("期限切れセッション削除エラー", "error", err)
	} else {
		result.ExpiredSessionsDeleted = deleted
	}

	// 2. 全グループを取得して自動同期・リマインド・サマリーを処理
	groups, err := uc.groupRepo.FindAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("全グループ取得エラー: %w", err)
	}

	for _, group := range groups {
		// 2-A. 6 時間以上同期されていないグループを自動同期
		if group.LastSyncedAt == nil || now.Sub(*group.LastSyncedAt) >= 6*time.Hour {
			if _, err := uc.syncUC.SyncGroupInternal(ctx, group.ID); err != nil {
				slog.Warn("自動 LMS 同期エラー", "group_id", group.ID, "error", err)
			} else {
				result.GroupsSynced++
			}
		}

		// グループの課題一覧を取得（以降の判定で共通利用）
		tasks, err := uc.taskRepo.FindByGroupID(ctx, group.ID, nil, nil)
		if err != nil {
			slog.Warn("Cron 課題取得エラー", "group_id", group.ID, "error", err)
			continue
		}

		// 2-B. 締切前リマインドチェック
		result.RemindsSent += uc.processTaskReminds(ctx, group, tasks, now)

		// 2-C. 朝・夕サマリーチェック
		if uc.isWithinSummaryWindow(group.SummaryMorningTime, now) {
			if uc.sendDailySummary(ctx, group, tasks, "morning", now) {
				result.SummariesSent++
			}
		}
		if uc.isWithinSummaryWindow(group.SummaryEveningTime, now) {
			if uc.sendDailySummary(ctx, group, tasks, "evening", now) {
				result.SummariesSent++
			}
		}
	}

	return result, nil
}

func (uc *CronUsecase) processTaskReminds(ctx context.Context, group *domain.Group, tasks []*domain.Task, now time.Time) int {
	sent := 0
	for _, task := range tasks {
		if task.Deadline == nil || !task.Deadline.After(now) {
			continue
		}

		// 未完了メンバーを抽出
		var pendingUserIDs []string
		for _, p := range task.Progresses {
			if !p.IsCompleted {
				pendingUserIDs = append(pendingUserIDs, p.UserID)
			}
		}
		if len(pendingUserIDs) == 0 {
			continue
		}

		for _, intervalMin := range group.RemindIntervals {
			if intervalMin <= 0 {
				continue
			}
			triggerAt := task.Deadline.Add(-time.Duration(intervalMin) * time.Minute)
			// 通知予定時刻を過ぎていて，かつ 15 分以内の実行ウィンドウ内であれば発火
			if now.Before(triggerAt) || now.Sub(triggerAt) > 15*time.Minute {
				continue
			}

			dedupeKey := fmt.Sprintf("remind:%s:%d:%d", task.ID, intervalMin, task.Deadline.Unix())

			msg, err := uc.aiService.GenerateRemindMessage(ctx, task, group.AICharacter)
			if err != nil {
				msg = fmt.Sprintf("【リマインド】課題「%s」の締切まであと %d 分です！", task.Title, intervalMin)
			}

			// dedupe_key の UNIQUE 制約により重複送信を確実に防止
			inserted, err := uc.logRepo.Create(ctx, &domain.NotificationLog{
				GroupID:   group.ID,
				Type:      domain.NotificationTypeRemind,
				DedupeKey: &dedupeKey,
				Message:   msg,
			})
			if err != nil || !inserted {
				continue
			}

			payload := domain.PushPayload{
				Title: "Uni-Steps リマインド",
				Body:  msg,
				URL:   "/dashboard?group_id=" + group.ID,
			}
			for _, uid := range pendingUserIDs {
				if _, err := uc.webPush.SendToUser(ctx, uid, payload); err != nil {
					slog.Warn("リマインド Web Push 送信エラー", "user_id", uid, "error", err)
				}
			}
			sent++
		}
	}
	return sent
}

func (uc *CronUsecase) sendDailySummary(ctx context.Context, group *domain.Group, tasks []*domain.Task, summaryType string, now time.Time) bool {
	dedupeKey := fmt.Sprintf("summary:%s:%s:%s", group.ID, now.Format("2006-01-02"), summaryType)

	// 今日〜明日（翌々日 00:00 未満）が締切の未完了課題をメンバー別に集計
	tomorrowStart := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, uc.loc)
	targetEnd := time.Date(now.Year(), now.Month(), now.Day()+2, 0, 0, 0, 0, uc.loc)

	var lines []string
	for _, member := range group.Members {
		var items []string
		for _, task := range tasks {
			if task.Deadline == nil || task.Deadline.Before(now) || !task.Deadline.Before(targetEnd) {
				continue
			}
			for _, p := range task.Progresses {
				if p.UserID == member.UserID && !p.IsCompleted {
					dl := task.Deadline.In(uc.loc)
					dayLabel := "明日"
					if dl.Before(tomorrowStart) {
						dayLabel = "今日"
					}
					items = append(items, fmt.Sprintf("- 「%s」(%s %s)", task.Title, dayLabel, dl.Format("15:04")))
				}
			}
		}
		if len(items) > 0 {
			lines = append(lines, fmt.Sprintf("%s の未完了課題:\n%s", member.Name, strings.Join(items, "\n")))
		} else {
			lines = append(lines, fmt.Sprintf("%s: 対象課題なし", member.Name))
		}
	}

	workloadText := strings.Join(lines, "\n")
	aiMsg, err := uc.aiService.GenerateGroupSummaryMessage(ctx, summaryType, workloadText, group.AICharacter)
	var fullMsg string
	if err != nil {
		label := "朝"
		if summaryType == "evening" {
			label = "夜"
		}
		fullMsg = fmt.Sprintf("【%sの課題サマリー】\n%s", label, workloadText)
	} else {
		fullMsg = fmt.Sprintf("%s\n\n--- 課題一覧 ---\n%s", aiMsg, workloadText)
	}

	inserted, err := uc.logRepo.Create(ctx, &domain.NotificationLog{
		GroupID:   group.ID,
		Type:      domain.NotificationTypeSummary,
		DedupeKey: &dedupeKey,
		Message:   fullMsg,
	})
	if err != nil || !inserted {
		return false
	}

	// LINE グループへ一斉送信（設定されている場合）
	if group.LineChannelToken != "" && group.LineGroupID != "" {
		if err := uc.lineService.SendGroupMessage(ctx, group.LineChannelToken, group.LineGroupID, fullMsg); err != nil {
			slog.Warn("サマリー LINE 送信エラー", "group_id", group.ID, "error", err)
		}
	}

	// 全メンバーの全登録端末へ Web Push 送信
	payload := domain.PushPayload{
		Title: "Uni-Steps デイリーサマリー",
		Body:  fullMsg,
		URL:   "/dashboard?group_id=" + group.ID,
	}
	for _, member := range group.Members {
		if _, err := uc.webPush.SendToUser(ctx, member.UserID, payload); err != nil {
			slog.Warn("サマリー Web Push 送信エラー", "user_id", member.UserID, "error", err)
		}
	}

	return true
}

func (uc *CronUsecase) isWithinSummaryWindow(hhmm string, now time.Time) bool {
	hhmm = strings.TrimSpace(hhmm)
	if hhmm == "" {
		return false
	}
	parsed, err := time.Parse("15:04", hhmm)
	if err != nil {
		return false
	}
	target := time.Date(now.Year(), now.Month(), now.Day(), parsed.Hour(), parsed.Minute(), 0, 0, uc.loc)
	diff := now.Sub(target)
	return diff >= 0 && diff <= 15*time.Minute
}
