package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

// GroupSettingsInput はグループ設定更新の入力 DTO である．
type GroupSettingsInput struct {
	Name                    string
	RemindIntervals         []int
	AICharacter             string
	LineChannelToken        string // 空文字の場合は既存値を維持（明示的クリアが必要な場合は別途対応）
	LineGroupID             string
	SharedDriveURL          *string // nil なら既存値維持，空文字でクリア，URL で更新
	TestNotificationMessage *string // nil なら既存値維持，空文字で自動生成に戻す
	SummaryMorningTime      string
	SummaryEveningTime      string
}

// GroupUsecase はグループ管理とメンバー権限に関するビジネスロジックを担当する．
type GroupUsecase struct {
	groupRepo port.GroupRepository
	logRepo   port.NotificationLogRepository
}

func NewGroupUsecase(gr port.GroupRepository, lr port.NotificationLogRepository) *GroupUsecase {
	return &GroupUsecase{
		groupRepo: gr,
		logRepo:   lr,
	}
}

func (uc *GroupUsecase) CreateGroup(ctx context.Context, ownerID, name string) (*domain.Group, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, domain.NewBadRequest("グループ名を入力してください")
	}

	inviteCode, err := generateInviteCode()
	if err != nil {
		return nil, err
	}

	group := &domain.Group{
		Name:               name,
		InviteCode:         inviteCode,
		RemindIntervals:    []int{1440, 180, 60},
		AICharacter:        domain.AICharacterDefault,
		SummaryMorningTime: "07:00",
		SummaryEveningTime: "22:00",
	}

	return uc.groupRepo.CreateWithOwner(ctx, group, ownerID)
}

func (uc *GroupUsecase) JoinByInviteCode(ctx context.Context, userID, inviteCode string) (*domain.Group, error) {
	inviteCode = strings.TrimSpace(inviteCode)
	if inviteCode == "" {
		return nil, domain.NewBadRequest("招待コードを入力してください")
	}

	group, err := uc.groupRepo.FindByInviteCode(ctx, inviteCode)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, domain.NewNotFound("無効な招待コードです")
	}

	if err := uc.groupRepo.AddMember(ctx, group.ID, userID, domain.RoleMember); err != nil {
		return nil, err
	}

	return uc.groupRepo.FindByID(ctx, group.ID)
}

func (uc *GroupUsecase) ListUserGroups(ctx context.Context, userID string) ([]*domain.Group, error) {
	return uc.groupRepo.FindByUserID(ctx, userID)
}

func (uc *GroupUsecase) GetGroup(ctx context.Context, groupID, userID string) (*domain.Group, error) {
	if err := uc.requireMember(ctx, groupID, userID); err != nil {
		return nil, err
	}
	group, err := uc.groupRepo.FindByID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, domain.NewNotFound("グループが見つかりません")
	}
	return group, nil
}

func (uc *GroupUsecase) UpdateSettings(ctx context.Context, groupID, userID string, input GroupSettingsInput) (*domain.Group, error) {
	if err := uc.requireOwner(ctx, groupID, userID); err != nil {
		return nil, err
	}

	group, err := uc.groupRepo.FindByID(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, domain.NewNotFound("グループが見つかりません")
	}

	if name := strings.TrimSpace(input.Name); name != "" {
		group.Name = name
	}
	if len(input.RemindIntervals) > 0 {
		group.RemindIntervals = input.RemindIntervals
	}
	if input.AICharacter != "" {
		if !domain.IsValidAICharacter(input.AICharacter) {
			return nil, domain.NewBadRequest("不正な AI キャラクター設定です")
		}
		group.AICharacter = input.AICharacter
	}
	// LINE トークンは入力がある場合のみ上書き（フロントは既存トークン本体を持たないため）
	if token := strings.TrimSpace(input.LineChannelToken); token != "" {
		group.LineChannelToken = token
	}
	if lineGroupID := strings.TrimSpace(input.LineGroupID); lineGroupID != "" {
		group.LineGroupID = lineGroupID
	}
	if input.SharedDriveURL != nil {
		driveURL := strings.TrimSpace(*input.SharedDriveURL)
		if driveURL != "" && !strings.HasPrefix(driveURL, "http://") && !strings.HasPrefix(driveURL, "https://") {
			return nil, domain.NewBadRequest("共有ドライブ URL は http:// または https:// で始まる形式で入力してください")
		}
		group.SharedDriveURL = driveURL
	}
	if input.TestNotificationMessage != nil {
		group.TestNotificationMessage = strings.TrimSpace(*input.TestNotificationMessage)
	}
	group.SummaryMorningTime = strings.TrimSpace(input.SummaryMorningTime)
	group.SummaryEveningTime = strings.TrimSpace(input.SummaryEveningTime)

	if err := uc.groupRepo.UpdateSettings(ctx, group); err != nil {
		return nil, err
	}
	return uc.groupRepo.FindByID(ctx, groupID)
}

func (uc *GroupUsecase) TransferOwnership(ctx context.Context, groupID, currentOwnerID, newOwnerID string) error {
	if err := uc.requireOwner(ctx, groupID, currentOwnerID); err != nil {
		return err
	}
	if currentOwnerID == newOwnerID {
		return domain.NewBadRequest("すでにオーナーです")
	}

	targetRole, err := uc.groupRepo.GetMemberRole(ctx, groupID, newOwnerID)
	if err != nil {
		return err
	}
	if targetRole == "" {
		return domain.NewBadRequest("譲渡先はグループのメンバーである必要があります")
	}

	return uc.groupRepo.TransferOwnership(ctx, groupID, currentOwnerID, newOwnerID)
}

func (uc *GroupUsecase) LeaveGroup(ctx context.Context, groupID, userID string) error {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if role == "" {
		return domain.NewForbidden("このグループに所属していません")
	}

	group, err := uc.groupRepo.FindByID(ctx, groupID)
	if err != nil {
		return err
	}
	if group == nil {
		return domain.NewNotFound("グループが見つかりません")
	}

	if role == domain.RoleOwner {
		ownerCount := 0
		for _, m := range group.Members {
			if m.Role == domain.RoleOwner {
				ownerCount++
			}
		}
		if ownerCount <= 1 && len(group.Members) > 1 {
			return domain.NewConflict("オーナーが退出する前に，他のメンバーへオーナー権限を譲渡してください")
		}
		if len(group.Members) <= 1 {
			// 最後の 1 人が退出する場合はグループ自体を削除
			return uc.groupRepo.Delete(ctx, groupID)
		}
	}

	return uc.groupRepo.RemoveMember(ctx, groupID, userID)
}

func (uc *GroupUsecase) DeleteGroup(ctx context.Context, groupID, userID string) error {
	if err := uc.requireOwner(ctx, groupID, userID); err != nil {
		return err
	}
	return uc.groupRepo.Delete(ctx, groupID)
}

func (uc *GroupUsecase) GetNotificationLogs(ctx context.Context, groupID, userID string, limit int) ([]*domain.NotificationLog, error) {
	if err := uc.requireMember(ctx, groupID, userID); err != nil {
		return nil, err
	}
	return uc.logRepo.FindByGroupID(ctx, groupID, limit)
}

func (uc *GroupUsecase) requireMember(ctx context.Context, groupID, userID string) error {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if role == "" {
		return domain.NewForbidden("このグループへのアクセス権限がありません")
	}
	return nil
}

func (uc *GroupUsecase) requireOwner(ctx context.Context, groupID, userID string) error {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if role != domain.RoleOwner {
		return domain.NewForbidden("この操作はグループオーナーのみ実行できます")
	}
	return nil
}

func generateInviteCode() (string, error) {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
