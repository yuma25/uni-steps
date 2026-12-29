package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

type notificationLogRepository struct {
	pool *pgxpool.Pool
}

func NewNotificationLogRepository(pool *pgxpool.Pool) port.NotificationLogRepository {
	return &notificationLogRepository{pool: pool}
}

// Create は通知履歴を保存する．dedupe_key が重複した場合は false を返し二重送信を防ぐ．
func (r *notificationLogRepository) Create(ctx context.Context, log *domain.NotificationLog) (bool, error) {
	const query = `
		INSERT INTO notification_logs (group_id, user_id, type, dedupe_key, message)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5)
		ON CONFLICT (dedupe_key) DO NOTHING;
	`
	tag, err := r.pool.Exec(ctx, query, log.GroupID, log.UserID, log.Type, log.DedupeKey, log.Message)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *notificationLogRepository) FindByGroupID(ctx context.Context, groupID string, limit int) ([]*domain.NotificationLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	const query = `
		SELECT id::text, group_id::text, user_id::text, type, dedupe_key, message, created_at
		FROM notification_logs
		WHERE group_id = $1::uuid
		ORDER BY created_at DESC
		LIMIT $2;
	`
	rows, err := r.pool.Query(ctx, query, groupID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []*domain.NotificationLog
	for rows.Next() {
		var l domain.NotificationLog
		if err := rows.Scan(&l.ID, &l.GroupID, &l.UserID, &l.Type, &l.DedupeKey, &l.Message, &l.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, &l)
	}
	return logs, rows.Err()
}
