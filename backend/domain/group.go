package domain

import "time"

const (
	RoleOwner  = "owner"
	RoleMember = "member"

	AICharacterDefault = "default"
	AICharacterStrict  = "strict"
	AICharacterKind    = "kind"
	AICharacterCool    = "cool"

	NotificationTypeRemind  = "remind"
	NotificationTypeSummary = "summary"
	NotificationTypeTest    = "test"
)

// Group は課題を共有する部屋エンティティである．
type Group struct {
	ID                      string
	Name                    string
	InviteCode              string
	LineChannelToken        string
	LineGroupID             string
	SharedDriveURL          string
	TestNotificationMessage string
	RemindIntervals         []int
	AICharacter             string
	SummaryMorningTime      string
	SummaryEveningTime      string
	LastSyncedAt            *time.Time
	CreatedAt               time.Time
	UpdatedAt               time.Time
	Members                 []*GroupMember
}

// GroupMember はグループに所属するメンバー情報とロール（owner / member）を保持する．
type GroupMember struct {
	GroupID   string
	UserID    string
	Name      string
	Email     string
	AvatarURL string
	Role      string
	JoinedAt  time.Time
}

// NotificationLog は配信履歴および重複送信防止レコードである．
type NotificationLog struct {
	ID        string
	GroupID   string
	UserID    *string
	Type      string
	DedupeKey *string
	Message   string
	CreatedAt time.Time
}

// IsValidAICharacter は許可された AI キャラクター設定値かを検証する．
func IsValidAICharacter(c string) bool {
	switch c {
	case AICharacterDefault, AICharacterStrict, AICharacterKind, AICharacterCool:
		return true
	default:
		return false
	}
}
