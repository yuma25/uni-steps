package port

import (
	"context"
	"time"

	"github.com/yuma25/uni-steps/domain"
)

// HealthChecker は DB 等のインフラ疎通を確認するための抽象インターフェースである．
type HealthChecker interface {
	Ping(ctx context.Context) error
}

// UserRepository はユーザーデータの永続化インターフェースである．
type UserRepository interface {
	UpsertByEmail(ctx context.Context, user *domain.User) (*domain.User, error)
	FindByID(ctx context.Context, id string) (*domain.User, error)
	UpdateGoogleToken(ctx context.Context, userID, accessToken, refreshToken string, expiry *time.Time) error
}

// SessionRepository はログインセッションの永続化インターフェースである．
type SessionRepository interface {
	Create(ctx context.Context, session *domain.Session) error
	FindValidByTokenHash(ctx context.Context, tokenHash string) (*domain.Session, error)
	DeleteByTokenHash(ctx context.Context, tokenHash string) error
	DeleteExpired(ctx context.Context) (int64, error)
}

// PushSubscriptionRepository は Web Push 購読情報（複数端末）の永続化インターフェースである．
type PushSubscriptionRepository interface {
	Upsert(ctx context.Context, sub *domain.PushSubscription) error
	FindByUserID(ctx context.Context, userID string) ([]*domain.PushSubscription, error)
	CountByUserID(ctx context.Context, userID string) (int, error)
	DeleteByEndpoint(ctx context.Context, userID, endpoint string) error
	DeleteByEndpointOnly(ctx context.Context, endpoint string) error
}

// GroupRepository はグループおよび所属メンバーの永続化インターフェースである．
type GroupRepository interface {
	CreateWithOwner(ctx context.Context, group *domain.Group, ownerID string) (*domain.Group, error)
	FindByID(ctx context.Context, groupID string) (*domain.Group, error)
	FindByInviteCode(ctx context.Context, inviteCode string) (*domain.Group, error)
	FindByUserID(ctx context.Context, userID string) ([]*domain.Group, error)
	FindAll(ctx context.Context) ([]*domain.Group, error)
	GetMemberRole(ctx context.Context, groupID, userID string) (string, error)
	AddMember(ctx context.Context, groupID, userID, role string) error
	RemoveMember(ctx context.Context, groupID, userID string) error
	TransferOwnership(ctx context.Context, groupID, currentOwnerID, newOwnerID string) error
	UpdateSettings(ctx context.Context, group *domain.Group) error
	UpdateLastSyncedAt(ctx context.Context, groupID string, syncedAt time.Time) error
	Delete(ctx context.Context, groupID string) error
}

// TaskRepository は課題および進捗の永続化インターフェースである．
type TaskRepository interface {
	Create(ctx context.Context, task *domain.Task) (*domain.Task, error)
	FindByID(ctx context.Context, taskID string) (*domain.Task, error)
	FindByGroupID(ctx context.Context, groupID string, from, to *time.Time) ([]*domain.Task, error)
	Update(ctx context.Context, task *domain.Task) (*domain.Task, error)
	ToggleProgress(ctx context.Context, taskID, userID string) (bool, error)
	Delete(ctx context.Context, taskID string) error
	BatchUpsertSyncedTasks(ctx context.Context, groupID, source string, inputs []*domain.SyncedTaskInput) error
}

// NotificationLogRepository は通知履歴および重複防止キーの永続化インターフェースである．
type NotificationLogRepository interface {
	Create(ctx context.Context, log *domain.NotificationLog) (bool, error)
	FindByGroupID(ctx context.Context, groupID string, limit int) ([]*domain.NotificationLog, error)
}

// GroupPostRepository はアプリ内掲示板投稿およびコメントの永続化インターフェースである．
type GroupPostRepository interface {
	Create(ctx context.Context, post *domain.GroupPost) (*domain.GroupPost, error)
	FindByID(ctx context.Context, postID string) (*domain.GroupPost, error)
	FindByGroupID(ctx context.Context, groupID string) ([]*domain.GroupPost, error)
	TogglePin(ctx context.Context, postID string) (bool, error)
	Delete(ctx context.Context, postID string) error
	CreateComment(ctx context.Context, comment *domain.GroupPostComment) (*domain.GroupPostComment, error)
	FindCommentByID(ctx context.Context, commentID string) (*domain.GroupPostComment, error)
	DeleteComment(ctx context.Context, commentID string) error
}
