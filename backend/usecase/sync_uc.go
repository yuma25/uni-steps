package usecase

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/singleflight"
)

// SyncResult はグループ全体の並列同期結果サマリーである．
type SyncResult struct {
	SyncedTaskCount int
	SyncedMembers   int
	FailedMembers   []string
	Tasks           []*domain.Task
}

// SyncUsecase はグループ全メンバーの Google Classroom を高速並列同期するユースケースである．
type SyncUsecase struct {
	groupRepo  port.GroupRepository
	taskRepo   port.TaskRepository
	lmsService port.LMSService
	sfGroup    singleflight.Group // 同一グループへの重複同期リクエストを 1 回に合流させる
}

func NewSyncUsecase(gr port.GroupRepository, tr port.TaskRepository, lms port.LMSService) *SyncUsecase {
	return &SyncUsecase{
		groupRepo:  gr,
		taskRepo:   tr,
		lmsService: lms,
	}
}

// SyncGroup はメンバー権限を検証したうえで，グループ全メンバーの Google Classroom を並列同期する．
func (uc *SyncUsecase) SyncGroup(ctx context.Context, groupID, requesterID string) (*SyncResult, error) {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, requesterID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, domain.NewForbidden("このグループへのアクセス権限がありません")
	}
	return uc.SyncGroupInternal(ctx, groupID)
}

// SyncGroupInternal は Cron や内部処理からグループ全メンバーの並列同期を実行する．
func (uc *SyncUsecase) SyncGroupInternal(ctx context.Context, groupID string) (*SyncResult, error) {
	val, err, _ := uc.sfGroup.Do(groupID, func() (any, error) {
		return uc.executeGroupSync(ctx, groupID)
	})
	if err != nil {
		return nil, err
	}
	return val.(*SyncResult), nil
}

func (uc *SyncUsecase) executeGroupSync(ctx context.Context, groupID string) (*SyncResult, error) {
	group, err := uc.groupRepo.FindByID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, domain.NewNotFound("グループが見つかりません")
	}

	var (
		mu            sync.Mutex
		mergedByExtID = make(map[string]*domain.SyncedTaskInput)
		mergedOrder   = make([]*domain.SyncedTaskInput, 0)
		syncedMembers = 0
		failedMembers = make([]string, 0)
	)

	// グループ全メンバーの Google Classroom 取得を同時並列で実行（上限 5 並列）
	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(5)

	for _, member := range group.Members {
		m := member
		g.Go(func() error {
			userTasks, fetchErr := uc.lmsService.FetchUserTasks(gCtx, m.UserID)
			if fetchErr != nil {
				slog.Warn("メンバーの Classroom 同期をスキップ",
					"group_id", groupID,
					"user_id", m.UserID,
					"user_name", m.Name,
					"error", fetchErr,
				)
				mu.Lock()
				failedMembers = append(failedMembers, m.Name)
				mu.Unlock()
				return nil // 他メンバーの同期は止めない
			}

			mu.Lock()
			syncedMembers++
			for _, t := range userTasks {
				if t.ExternalID == "" {
					continue
				}
				if existing, ok := mergedByExtID[t.ExternalID]; ok {
					// 複数メンバーが同じ課題を持つ場合，進捗をマージする
					existing.Progresses = append(existing.Progresses, t.Progresses...)
					if existing.Description == "" && t.Description != "" {
						existing.Description = t.Description
					}
					if existing.LinkURL == "" && t.LinkURL != "" {
						existing.LinkURL = t.LinkURL
					}
				} else {
					copied := *t
					copied.Progresses = append([]*domain.TaskProgress(nil), t.Progresses...)
					mergedByExtID[t.ExternalID] = &copied
					mergedOrder = append(mergedOrder, &copied)
				}
			}
			mu.Unlock()
			return nil
		})
	}

	_ = g.Wait()

	// 1 トランザクション・pgx.Batch で全課題と全員の進捗を一括 Upsert
	if len(mergedOrder) > 0 {
		if err := uc.taskRepo.BatchUpsertSyncedTasks(ctx, groupID, uc.lmsService.ProviderName(), mergedOrder); err != nil {
			return nil, err
		}
	}

	_ = uc.groupRepo.UpdateLastSyncedAt(ctx, groupID, time.Now())

	latestTasks, err := uc.taskRepo.FindByGroupID(ctx, groupID, nil, nil)
	if err != nil {
		return nil, err
	}

	return &SyncResult{
		SyncedTaskCount: len(mergedOrder),
		SyncedMembers:   syncedMembers,
		FailedMembers:   failedMembers,
		Tasks:           latestTasks,
	}, nil
}
