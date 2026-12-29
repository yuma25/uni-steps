package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

type taskRepository struct {
	pool *pgxpool.Pool
}

func NewTaskRepository(pool *pgxpool.Pool) port.TaskRepository {
	return &taskRepository{pool: pool}
}

func (r *taskRepository) Create(ctx context.Context, task *domain.Task) (*domain.Task, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertTask = `
		INSERT INTO tasks (
			group_id, source, external_id, creator_id,
			title, subject, description, link_url, deadline, is_lms_deadline_set
		) VALUES ($1::uuid, $2, $3, $4::uuid, $5, $6, $7, $8, $9, $10)
		RETURNING id::text;
	`
	var taskID string
	if err := tx.QueryRow(ctx, insertTask,
		task.GroupID, task.Source, task.ExternalID, task.CreatorID,
		task.Title, task.Subject, task.Description, task.LinkURL, task.Deadline, task.IsLMSDeadlineSet,
	).Scan(&taskID); err != nil {
		return nil, err
	}

	if len(task.Progresses) > 0 {
		batch := &pgx.Batch{}
		const insertProg = `
			INSERT INTO task_progresses (task_id, user_id, is_completed)
			VALUES ($1::uuid, $2::uuid, $3)
			ON CONFLICT (task_id, user_id) DO NOTHING;
		`
		for _, p := range task.Progresses {
			batch.Queue(insertProg, taskID, p.UserID, p.IsCompleted)
		}
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, taskID)
}

func (r *taskRepository) FindByID(ctx context.Context, taskID string) (*domain.Task, error) {
	const query = `
		SELECT id::text, group_id::text, source, external_id, creator_id::text,
		       title, subject, description, link_url, deadline, is_lms_deadline_set,
		       created_at, updated_at
		FROM tasks
		WHERE id = $1::uuid;
	`
	tasks, err := r.queryTasks(ctx, query, taskID)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, nil
	}
	return tasks[0], nil
}

func (r *taskRepository) FindByGroupID(ctx context.Context, groupID string, from, to *time.Time) ([]*domain.Task, error) {
	query := `
		SELECT id::text, group_id::text, source, external_id, creator_id::text,
		       title, subject, description, link_url, deadline, is_lms_deadline_set,
		       created_at, updated_at
		FROM tasks
		WHERE group_id = $1::uuid
	`
	args := []any{groupID}
	argIdx := 2
	if from != nil {
		query += fmt.Sprintf(" AND (deadline IS NULL OR deadline >= $%d)", argIdx)
		args = append(args, *from)
		argIdx++
	}
	if to != nil {
		query += fmt.Sprintf(" AND (deadline IS NULL OR deadline <= $%d)", argIdx)
		args = append(args, *to)
	}
	query += " ORDER BY deadline ASC NULLS LAST, created_at DESC;"

	return r.queryTasks(ctx, query, args...)
}

func (r *taskRepository) Update(ctx context.Context, task *domain.Task) (*domain.Task, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const updateTask = `
		UPDATE tasks
		SET title = $1,
		    subject = $2,
		    description = $3,
		    link_url = $4,
		    deadline = $5,
		    updated_at = NOW()
		WHERE id = $6::uuid;
	`
	if _, err := tx.Exec(ctx, updateTask,
		task.Title, task.Subject, task.Description, task.LinkURL, task.Deadline, task.ID,
	); err != nil {
		return nil, err
	}

	if task.Progresses != nil {
		if _, err := tx.Exec(ctx, `DELETE FROM task_progresses WHERE task_id = $1::uuid;`, task.ID); err != nil {
			return nil, err
		}
		if len(task.Progresses) > 0 {
			batch := &pgx.Batch{}
			const insertProg = `
				INSERT INTO task_progresses (task_id, user_id, is_completed, updated_at)
				VALUES ($1::uuid, $2::uuid, $3, $4)
				ON CONFLICT (task_id, user_id) DO NOTHING;
			`
			for _, p := range task.Progresses {
				updatedAt := p.UpdatedAt
				if updatedAt.IsZero() {
					updatedAt = time.Now()
				}
				batch.Queue(insertProg, task.ID, p.UserID, p.IsCompleted, updatedAt)
			}
			if err := tx.SendBatch(ctx, batch).Close(); err != nil {
				return nil, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, task.ID)
}

func (r *taskRepository) ToggleProgress(ctx context.Context, taskID, userID string) (bool, error) {
	const query = `
		INSERT INTO task_progresses (task_id, user_id, is_completed, updated_at)
		VALUES ($1::uuid, $2::uuid, TRUE, NOW())
		ON CONFLICT (task_id, user_id) DO UPDATE SET
			is_completed = NOT task_progresses.is_completed,
			updated_at = NOW()
		RETURNING is_completed;
	`
	var isCompleted bool
	err := r.pool.QueryRow(ctx, query, taskID, userID).Scan(&isCompleted)
	return isCompleted, err
}

func (r *taskRepository) Delete(ctx context.Context, taskID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM tasks WHERE id = $1::uuid;`, taskID)
	return err
}

// BatchUpsertSyncedTasks は pgx.Batch を用いて複数メンバーの Google Classroom 課題と進捗を 1 トランザクションで高速一括保存する．
func (r *taskRepository) BatchUpsertSyncedTasks(ctx context.Context, groupID, source string, inputs []*domain.SyncedTaskInput) error {
	if len(inputs) == 0 {
		return nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 1. 課題本体を pgx.Batch で一括 Upsert し，確定した task_id を受け取る
	// LMS 側で締切未定の課題にローカルで手動設定された締切がある場合は保護する
	const upsertTask = `
		INSERT INTO tasks (
			group_id, source, external_id, title, subject, description, link_url,
			deadline, is_lms_deadline_set
		) VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (group_id, external_id) WHERE external_id <> '' DO UPDATE SET
			title = EXCLUDED.title,
			subject = EXCLUDED.subject,
			description = CASE WHEN EXCLUDED.description <> '' THEN EXCLUDED.description ELSE tasks.description END,
			link_url = CASE WHEN EXCLUDED.link_url <> '' THEN EXCLUDED.link_url ELSE tasks.link_url END,
			deadline = CASE
				WHEN tasks.is_lms_deadline_set = FALSE AND tasks.deadline IS NOT NULL AND EXCLUDED.is_lms_deadline_set = FALSE
				THEN tasks.deadline
				ELSE EXCLUDED.deadline
			END,
			is_lms_deadline_set = CASE
				WHEN EXCLUDED.is_lms_deadline_set = TRUE THEN TRUE
				ELSE tasks.is_lms_deadline_set
			END,
			updated_at = NOW()
		RETURNING id::text;
	`

	taskBatch := &pgx.Batch{}
	for _, in := range inputs {
		taskBatch.Queue(upsertTask,
			groupID, source, in.ExternalID, in.Title, in.Subject, in.Description, in.LinkURL,
			in.Deadline, in.IsLMSDeadlineSet,
		)
	}

	br := tx.SendBatch(ctx, taskBatch)
	taskIDs := make([]string, len(inputs))
	for i := range inputs {
		if err := br.QueryRow().Scan(&taskIDs[i]); err != nil {
			_ = br.Close()
			return fmt.Errorf("課題の一括 Upsert に失敗しました (index=%d): %w", i, err)
		}
	}
	if err := br.Close(); err != nil {
		return err
	}

	// 2. 各メンバーの提出進捗を pgx.Batch で一括 Upsert
	const upsertProgress = `
		INSERT INTO task_progresses (task_id, user_id, is_completed, updated_at)
		VALUES ($1::uuid, $2::uuid, $3, NOW())
		ON CONFLICT (task_id, user_id) DO UPDATE SET
			is_completed = EXCLUDED.is_completed,
			updated_at = NOW();
	`
	progBatch := &pgx.Batch{}
	progCount := 0
	for i, in := range inputs {
		for _, p := range in.Progresses {
			progBatch.Queue(upsertProgress, taskIDs[i], p.UserID, p.IsCompleted)
			progCount++
		}
	}

	if progCount > 0 {
		if err := tx.SendBatch(ctx, progBatch).Close(); err != nil {
			return fmt.Errorf("進捗の一括 Upsert に失敗しました: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (r *taskRepository) queryTasks(ctx context.Context, query string, args ...any) ([]*domain.Task, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []*domain.Task
	taskMap := make(map[string]*domain.Task)
	var taskIDs []string

	for rows.Next() {
		var t domain.Task
		if err := rows.Scan(
			&t.ID, &t.GroupID, &t.Source, &t.ExternalID, &t.CreatorID,
			&t.Title, &t.Subject, &t.Description, &t.LinkURL, &t.Deadline, &t.IsLMSDeadlineSet,
			&t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		t.Progresses = []*domain.TaskProgress{}
		tasks = append(tasks, &t)
		taskMap[t.ID] = &t
		taskIDs = append(taskIDs, t.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(taskIDs) == 0 {
		return tasks, nil
	}

	// N+1 回避のため進捗一覧を一括取得
	const progQuery = `
		SELECT tp.task_id::text, tp.user_id::text, u.name, u.avatar_url, tp.is_completed, tp.updated_at
		FROM task_progresses tp
		JOIN users u ON u.id = tp.user_id
		WHERE tp.task_id = ANY($1::uuid[])
		ORDER BY u.name ASC;
	`
	pRows, err := r.pool.Query(ctx, progQuery, taskIDs)
	if err != nil {
		return nil, err
	}
	defer pRows.Close()

	for pRows.Next() {
		var p domain.TaskProgress
		if err := pRows.Scan(&p.TaskID, &p.UserID, &p.UserName, &p.AvatarURL, &p.IsCompleted, &p.UpdatedAt); err != nil {
			return nil, err
		}
		if t, ok := taskMap[p.TaskID]; ok {
			t.Progresses = append(t.Progresses, &p)
		}
	}

	return tasks, pRows.Err()
}
