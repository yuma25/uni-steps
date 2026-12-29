package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

type groupRepository struct {
	pool *pgxpool.Pool
}

func NewGroupRepository(pool *pgxpool.Pool) port.GroupRepository {
	return &groupRepository{pool: pool}
}

func (r *groupRepository) CreateWithOwner(ctx context.Context, g *domain.Group, ownerID string) (*domain.Group, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertGroup = `
		INSERT INTO groups (
			name, invite_code, remind_intervals, ai_character,
			summary_morning_time, summary_evening_time
		) VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id::text, name, invite_code, line_channel_token, line_group_id, shared_drive_url, test_notification_message,
		          remind_intervals, ai_character, summary_morning_time, summary_evening_time,
		          last_synced_at, created_at, updated_at;
	`
	var created domain.Group
	if err := tx.QueryRow(ctx, insertGroup,
		g.Name, g.InviteCode, g.RemindIntervals, g.AICharacter,
		g.SummaryMorningTime, g.SummaryEveningTime,
	).Scan(
		&created.ID, &created.Name, &created.InviteCode,
		&created.LineChannelToken, &created.LineGroupID, &created.SharedDriveURL, &created.TestNotificationMessage,
		&created.RemindIntervals, &created.AICharacter,
		&created.SummaryMorningTime, &created.SummaryEveningTime,
		&created.LastSyncedAt, &created.CreatedAt, &created.UpdatedAt,
	); err != nil {
		return nil, err
	}

	const insertOwner = `
		INSERT INTO group_members (group_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, $3);
	`
	if _, err := tx.Exec(ctx, insertOwner, created.ID, ownerID, domain.RoleOwner); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return r.FindByID(ctx, created.ID)
}

func (r *groupRepository) FindByID(ctx context.Context, groupID string) (*domain.Group, error) {
	const query = `
		SELECT id::text, name, invite_code, line_channel_token, line_group_id, shared_drive_url, test_notification_message,
		       remind_intervals, ai_character, summary_morning_time, summary_evening_time,
		       last_synced_at, created_at, updated_at
		FROM groups
		WHERE id = $1::uuid;
	`
	groups, err := r.queryGroups(ctx, query, groupID)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, nil
	}
	return groups[0], nil
}

func (r *groupRepository) FindByInviteCode(ctx context.Context, inviteCode string) (*domain.Group, error) {
	const query = `
		SELECT id::text, name, invite_code, line_channel_token, line_group_id, shared_drive_url, test_notification_message,
		       remind_intervals, ai_character, summary_morning_time, summary_evening_time,
		       last_synced_at, created_at, updated_at
		FROM groups
		WHERE invite_code = $1;
	`
	groups, err := r.queryGroups(ctx, query, inviteCode)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return nil, nil
	}
	return groups[0], nil
}

func (r *groupRepository) FindByUserID(ctx context.Context, userID string) ([]*domain.Group, error) {
	const query = `
		SELECT g.id::text, g.name, g.invite_code, g.line_channel_token, g.line_group_id, g.shared_drive_url, g.test_notification_message,
		       g.remind_intervals, g.ai_character, g.summary_morning_time, g.summary_evening_time,
		       g.last_synced_at, g.created_at, g.updated_at
		FROM groups g
		JOIN group_members gm ON gm.group_id = g.id
		WHERE gm.user_id = $1::uuid
		ORDER BY g.created_at DESC;
	`
	return r.queryGroups(ctx, query, userID)
}

func (r *groupRepository) FindAll(ctx context.Context) ([]*domain.Group, error) {
	const query = `
		SELECT id::text, name, invite_code, line_channel_token, line_group_id, shared_drive_url, test_notification_message,
		       remind_intervals, ai_character, summary_morning_time, summary_evening_time,
		       last_synced_at, created_at, updated_at
		FROM groups
		ORDER BY created_at ASC;
	`
	return r.queryGroups(ctx, query)
}

func (r *groupRepository) GetMemberRole(ctx context.Context, groupID, userID string) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx,
		`SELECT role FROM group_members WHERE group_id = $1::uuid AND user_id = $2::uuid;`,
		groupID, userID,
	).Scan(&role)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return role, nil
}

func (r *groupRepository) AddMember(ctx context.Context, groupID, userID, role string) error {
	const query = `
		INSERT INTO group_members (group_id, user_id, role)
		VALUES ($1::uuid, $2::uuid, $3)
		ON CONFLICT (group_id, user_id) DO NOTHING;
	`
	_, err := r.pool.Exec(ctx, query, groupID, userID, role)
	return err
}

func (r *groupRepository) RemoveMember(ctx context.Context, groupID, userID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM group_members WHERE group_id = $1::uuid AND user_id = $2::uuid;`, groupID, userID)
	return err
}

func (r *groupRepository) TransferOwnership(ctx context.Context, groupID, currentOwnerID, newOwnerID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`UPDATE group_members SET role = $1 WHERE group_id = $2::uuid AND user_id = $3::uuid;`,
		domain.RoleOwner, groupID, newOwnerID,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(ctx,
		`UPDATE group_members SET role = $1 WHERE group_id = $2::uuid AND user_id = $3::uuid;`,
		domain.RoleMember, groupID, currentOwnerID,
	); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *groupRepository) UpdateSettings(ctx context.Context, g *domain.Group) error {
	const query = `
		UPDATE groups
		SET name = $1,
		    remind_intervals = $2,
		    ai_character = $3,
		    line_channel_token = $4,
		    line_group_id = $5,
		    shared_drive_url = $6,
		    test_notification_message = $7,
		    summary_morning_time = $8,
		    summary_evening_time = $9,
		    updated_at = NOW()
		WHERE id = $10::uuid;
	`
	_, err := r.pool.Exec(ctx, query,
		g.Name,
		g.RemindIntervals,
		g.AICharacter,
		g.LineChannelToken,
		g.LineGroupID,
		g.SharedDriveURL,
		g.TestNotificationMessage,
		g.SummaryMorningTime,
		g.SummaryEveningTime,
		g.ID,
	)
	return err
}

func (r *groupRepository) UpdateLastSyncedAt(ctx context.Context, groupID string, syncedAt time.Time) error {
	_, err := r.pool.Exec(ctx, `UPDATE groups SET last_synced_at = $1, updated_at = NOW() WHERE id = $2::uuid;`, syncedAt, groupID)
	return err
}

func (r *groupRepository) Delete(ctx context.Context, groupID string) error {
	// ON DELETE CASCADE により group_members / tasks / task_progresses / notification_logs も一括削除される
	_, err := r.pool.Exec(ctx, `DELETE FROM groups WHERE id = $1::uuid;`, groupID)
	return err
}

func (r *groupRepository) queryGroups(ctx context.Context, query string, args ...any) ([]*domain.Group, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []*domain.Group
	groupMap := make(map[string]*domain.Group)
	var groupIDs []string

	for rows.Next() {
		var g domain.Group
		if err := rows.Scan(
			&g.ID, &g.Name, &g.InviteCode,
			&g.LineChannelToken, &g.LineGroupID, &g.SharedDriveURL, &g.TestNotificationMessage,
			&g.RemindIntervals, &g.AICharacter,
			&g.SummaryMorningTime, &g.SummaryEveningTime,
			&g.LastSyncedAt, &g.CreatedAt, &g.UpdatedAt,
		); err != nil {
			return nil, err
		}
		g.Members = []*domain.GroupMember{}
		groups = append(groups, &g)
		groupMap[g.ID] = &g
		groupIDs = append(groupIDs, g.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(groupIDs) == 0 {
		return groups, nil
	}

	// N+1 回避のため全グループのメンバーを一括取得
	const memberQuery = `
		SELECT gm.group_id::text, gm.user_id::text, u.name, u.email, u.avatar_url, gm.role, gm.joined_at
		FROM group_members gm
		JOIN users u ON u.id = gm.user_id
		WHERE gm.group_id = ANY($1::uuid[])
		ORDER BY CASE WHEN gm.role = 'owner' THEN 0 ELSE 1 END, gm.joined_at ASC;
	`
	mRows, err := r.pool.Query(ctx, memberQuery, groupIDs)
	if err != nil {
		return nil, err
	}
	defer mRows.Close()

	for mRows.Next() {
		var m domain.GroupMember
		if err := mRows.Scan(&m.GroupID, &m.UserID, &m.Name, &m.Email, &m.AvatarURL, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		if g, ok := groupMap[m.GroupID]; ok {
			g.Members = append(g.Members, &m)
		}
	}

	return groups, mRows.Err()
}
