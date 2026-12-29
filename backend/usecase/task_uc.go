package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

// CreateTaskInput は手動課題作成の入力 DTO である．
type CreateTaskInput struct {
	Title       string
	Subject     string
	Description string
	LinkURL     string
	Deadline    *time.Time
	AssigneeIDs []string
}

// UpdateTaskInput は課題更新の入力 DTO である．
type UpdateTaskInput struct {
	Title       string
	Subject     string
	Description string
	LinkURL     string
	Deadline    *time.Time
	AssigneeIDs []string // nil の場合は担当者を変更しない
}

// TaskUsecase は課題の CRUD と進捗管理のビジネスロジックを担当する．
type TaskUsecase struct {
	taskRepo  port.TaskRepository
	groupRepo port.GroupRepository
}

func NewTaskUsecase(tr port.TaskRepository, gr port.GroupRepository) *TaskUsecase {
	return &TaskUsecase{
		taskRepo:  tr,
		groupRepo: gr,
	}
}

func (uc *TaskUsecase) ListTasks(ctx context.Context, groupID, userID string, from, to *time.Time) ([]*domain.Task, error) {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, userID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, domain.NewForbidden("このグループへのアクセス権限がありません")
	}
	return uc.taskRepo.FindByGroupID(ctx, groupID, from, to)
}

func (uc *TaskUsecase) CreateManualTask(ctx context.Context, groupID, creatorID string, input CreateTaskInput) (*domain.Task, error) {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, creatorID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, domain.NewForbidden("このグループへのアクセス権限がありません")
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, domain.NewBadRequest("課題タイトルを入力してください")
	}

	linkURL := strings.TrimSpace(input.LinkURL)
	if linkURL != "" && !strings.HasPrefix(linkURL, "http://") && !strings.HasPrefix(linkURL, "https://") {
		return nil, domain.NewBadRequest("リンク URL は http:// または https:// で始まる形式で入力してください")
	}

	assigneeIDs := input.AssigneeIDs
	if len(assigneeIDs) == 0 {
		// 未指定時は作成者自身を担当者にする
		assigneeIDs = []string{creatorID}
	}

	progresses := make([]*domain.TaskProgress, 0, len(assigneeIDs))
	seen := make(map[string]bool)
	for _, uid := range assigneeIDs {
		if uid == "" || seen[uid] {
			continue
		}
		seen[uid] = true
		progresses = append(progresses, &domain.TaskProgress{
			UserID:      uid,
			IsCompleted: false,
		})
	}

	creator := creatorID
	task := &domain.Task{
		GroupID:          groupID,
		Source:           domain.SourceManual,
		CreatorID:        &creator,
		Title:            title,
		Subject:          strings.TrimSpace(input.Subject),
		Description:      strings.TrimSpace(input.Description),
		LinkURL:          linkURL,
		Deadline:         input.Deadline,
		IsLMSDeadlineSet: false,
		Progresses:       progresses,
	}

	return uc.taskRepo.Create(ctx, task)
}

func (uc *TaskUsecase) UpdateTask(ctx context.Context, taskID, operatorID string, input UpdateTaskInput) (*domain.Task, error) {
	existing, err := uc.taskRepo.FindByID(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, domain.NewNotFound("課題が見つかりません")
	}

	role, err := uc.groupRepo.GetMemberRole(ctx, existing.GroupID, operatorID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, domain.NewForbidden("このグループへのアクセス権限がありません")
	}

	isOwner := role == domain.RoleOwner
	isCreator := existing.CreatorID != nil && *existing.CreatorID == operatorID

	newTitle := strings.TrimSpace(input.Title)
	if newTitle == "" {
		newTitle = existing.Title
	}
	newSubject := strings.TrimSpace(input.Subject)
	newDescription := strings.TrimSpace(input.Description)
	newLinkURL := strings.TrimSpace(input.LinkURL)
	if newLinkURL != "" && !strings.HasPrefix(newLinkURL, "http://") && !strings.HasPrefix(newLinkURL, "https://") {
		return nil, domain.NewBadRequest("リンク URL は http:// または https:// で始まる形式で入力してください")
	}

	contentChanged := newTitle != existing.Title ||
		newSubject != existing.Subject ||
		newDescription != existing.Description ||
		newLinkURL != existing.LinkURL ||
		!equalTimePtr(existing.Deadline, input.Deadline)

	if contentChanged {
		if existing.Source == domain.SourceManual {
			if !isCreator && !isOwner {
				return nil, domain.NewForbidden("課題内容の編集は作成者またはグループオーナーのみ可能です")
			}
			existing.Title = newTitle
			existing.Subject = newSubject
			existing.Description = newDescription
			existing.LinkURL = newLinkURL
			existing.Deadline = input.Deadline
		} else {
			// Classroom 課題は科目・説明・リンクの補足と，LMS 期限未定時のみ締切設定を許可
			existing.Subject = newSubject
			existing.Description = newDescription
			if newLinkURL != "" {
				existing.LinkURL = newLinkURL
			}
			if !existing.IsLMSDeadlineSet {
				existing.Deadline = input.Deadline
			}
		}
	}

	if input.AssigneeIDs != nil {
		// 手動課題のみ，担当者が 0 人になったら自動削除
		if len(input.AssigneeIDs) == 0 {
			if existing.Source == domain.SourceGoogleClassroom {
				return nil, domain.NewBadRequest("Google Classroom の課題は担当者を 0 人にできません")
			}
			if err := uc.taskRepo.Delete(ctx, taskID); err != nil {
				return nil, err
			}
			return nil, nil
		}

		existingMap := make(map[string]*domain.TaskProgress, len(existing.Progresses))
		for _, p := range existing.Progresses {
			existingMap[p.UserID] = p
		}

		newProgresses := make([]*domain.TaskProgress, 0, len(input.AssigneeIDs))
		seen := make(map[string]bool)
		for _, uid := range input.AssigneeIDs {
			if uid == "" || seen[uid] {
				continue
			}
			seen[uid] = true
			if ep, ok := existingMap[uid]; ok {
				newProgresses = append(newProgresses, ep)
			} else {
				newProgresses = append(newProgresses, &domain.TaskProgress{
					TaskID:      taskID,
					UserID:      uid,
					IsCompleted: false,
					UpdatedAt:   time.Now(),
				})
			}
		}
		existing.Progresses = newProgresses
	} else {
		existing.Progresses = nil // nil のまま渡して既存進捗を維持
	}

	return uc.taskRepo.Update(ctx, existing)
}

func (uc *TaskUsecase) ToggleProgress(ctx context.Context, taskID, userID string) (bool, error) {
	existing, err := uc.taskRepo.FindByID(ctx, taskID)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, domain.NewNotFound("課題が見つかりません")
	}
	if existing.Source == domain.SourceGoogleClassroom {
		return false, domain.NewBadRequest("Google Classroom の課題は手動で完了状態を変更できません（Classroom 上で提出後に同期してください）")
	}

	role, err := uc.groupRepo.GetMemberRole(ctx, existing.GroupID, userID)
	if err != nil {
		return false, err
	}
	if role == "" {
		return false, domain.NewForbidden("このグループへのアクセス権限がありません")
	}

	return uc.taskRepo.ToggleProgress(ctx, taskID, userID)
}

func (uc *TaskUsecase) DeleteTask(ctx context.Context, taskID, operatorID string) error {
	existing, err := uc.taskRepo.FindByID(ctx, taskID)
	if err != nil {
		return err
	}
	if existing == nil {
		return domain.NewNotFound("課題が見つかりません")
	}
	if existing.Source == domain.SourceGoogleClassroom {
		return domain.NewBadRequest("Google Classroom の課題は削除できません")
	}

	role, err := uc.groupRepo.GetMemberRole(ctx, existing.GroupID, operatorID)
	if err != nil {
		return err
	}
	isOwner := role == domain.RoleOwner
	isCreator := existing.CreatorID != nil && *existing.CreatorID == operatorID
	if !isOwner && !isCreator {
		return domain.NewForbidden("課題の削除は作成者またはグループオーナーのみ可能です")
	}

	return uc.taskRepo.Delete(ctx, taskID)
}

func equalTimePtr(a, b *time.Time) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Unix() == b.Unix()
}
