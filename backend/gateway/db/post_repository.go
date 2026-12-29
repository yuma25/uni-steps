package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

type groupPostRepository struct {
	pool *pgxpool.Pool
}

func NewGroupPostRepository(pool *pgxpool.Pool) port.GroupPostRepository {
	return &groupPostRepository{pool: pool}
}

func (r *groupPostRepository) Create(ctx context.Context, post *domain.GroupPost) (*domain.GroupPost, error) {
	const query = `
		INSERT INTO group_posts (group_id, author_id, subject, title, body, is_pinned)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6)
		RETURNING id::text;
	`
	var id string
	if err := r.pool.QueryRow(ctx, query,
		post.GroupID, post.AuthorID, post.Subject, post.Title, post.Body, post.IsPinned,
	).Scan(&id); err != nil {
		return nil, err
	}
	return r.FindByID(ctx, id)
}

func (r *groupPostRepository) FindByID(ctx context.Context, postID string) (*domain.GroupPost, error) {
	const query = `
		SELECT gp.id::text, gp.group_id::text, gp.author_id::text,
		       COALESCE(u.name, '退会済みユーザー'), COALESCE(u.avatar_url, ''),
		       gp.subject, gp.title, gp.body, gp.is_pinned, gp.created_at, gp.updated_at
		FROM group_posts gp
		LEFT JOIN users u ON u.id = gp.author_id
		WHERE gp.id = $1::uuid;
	`
	posts, err := r.queryPosts(ctx, query, postID)
	if err != nil {
		return nil, err
	}
	if len(posts) == 0 {
		return nil, nil
	}
	return posts[0], nil
}

func (r *groupPostRepository) FindByGroupID(ctx context.Context, groupID string) ([]*domain.GroupPost, error) {
	const query = `
		SELECT gp.id::text, gp.group_id::text, gp.author_id::text,
		       COALESCE(u.name, '退会済みユーザー'), COALESCE(u.avatar_url, ''),
		       gp.subject, gp.title, gp.body, gp.is_pinned, gp.created_at, gp.updated_at
		FROM group_posts gp
		LEFT JOIN users u ON u.id = gp.author_id
		WHERE gp.group_id = $1::uuid
		ORDER BY gp.is_pinned DESC, gp.created_at DESC;
	`
	return r.queryPosts(ctx, query, groupID)
}

func (r *groupPostRepository) TogglePin(ctx context.Context, postID string) (bool, error) {
	const query = `
		UPDATE group_posts
		SET is_pinned = NOT is_pinned, updated_at = NOW()
		WHERE id = $1::uuid
		RETURNING is_pinned;
	`
	var pinned bool
	err := r.pool.QueryRow(ctx, query, postID).Scan(&pinned)
	return pinned, err
}

func (r *groupPostRepository) Delete(ctx context.Context, postID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM group_posts WHERE id = $1::uuid;`, postID)
	return err
}

func (r *groupPostRepository) CreateComment(ctx context.Context, comment *domain.GroupPostComment) (*domain.GroupPostComment, error) {
	const query = `
		INSERT INTO group_post_comments (post_id, author_id, body)
		VALUES ($1::uuid, $2::uuid, $3)
		RETURNING id::text;
	`
	var id string
	if err := r.pool.QueryRow(ctx, query, comment.PostID, comment.AuthorID, comment.Body).Scan(&id); err != nil {
		return nil, err
	}
	return r.FindCommentByID(ctx, id)
}

func (r *groupPostRepository) FindCommentByID(ctx context.Context, commentID string) (*domain.GroupPostComment, error) {
	const query = `
		SELECT c.id::text, c.post_id::text, c.author_id::text,
		       COALESCE(u.name, '退会済みユーザー'), COALESCE(u.avatar_url, ''),
		       c.body, c.created_at
		FROM group_post_comments c
		LEFT JOIN users u ON u.id = c.author_id
		WHERE c.id = $1::uuid;
	`
	var item domain.GroupPostComment
	err := r.pool.QueryRow(ctx, query, commentID).Scan(
		&item.ID, &item.PostID, &item.AuthorID, &item.AuthorName, &item.AuthorAvatarURL,
		&item.Body, &item.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (r *groupPostRepository) DeleteComment(ctx context.Context, commentID string) error {
	_, err := r.pool.Exec(ctx, `DELETE FROM group_post_comments WHERE id = $1::uuid;`, commentID)
	return err
}

func (r *groupPostRepository) queryPosts(ctx context.Context, query string, args ...any) ([]*domain.GroupPost, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := make([]*domain.GroupPost, 0)
	postMap := make(map[string]*domain.GroupPost)
	postIDs := make([]string, 0)

	for rows.Next() {
		var p domain.GroupPost
		if err := rows.Scan(
			&p.ID, &p.GroupID, &p.AuthorID, &p.AuthorName, &p.AuthorAvatarURL,
			&p.Subject, &p.Title, &p.Body, &p.IsPinned, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		p.Comments = []*domain.GroupPostComment{}
		posts = append(posts, &p)
		postMap[p.ID] = &p
		postIDs = append(postIDs, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(postIDs) == 0 {
		return posts, nil
	}

	// N+1 回避のため全投稿のコメントを一括取得
	const commentQuery = `
		SELECT c.id::text, c.post_id::text, c.author_id::text,
		       COALESCE(u.name, '退会済みユーザー'), COALESCE(u.avatar_url, ''),
		       c.body, c.created_at
		FROM group_post_comments c
		LEFT JOIN users u ON u.id = c.author_id
		WHERE c.post_id = ANY($1::uuid[])
		ORDER BY c.created_at ASC;
	`
	cRows, err := r.pool.Query(ctx, commentQuery, postIDs)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()

	for cRows.Next() {
		var c domain.GroupPostComment
		if err := cRows.Scan(&c.ID, &c.PostID, &c.AuthorID, &c.AuthorName, &c.AuthorAvatarURL, &c.Body, &c.CreatedAt); err != nil {
			return nil, err
		}
		if p, ok := postMap[c.PostID]; ok {
			p.Comments = append(p.Comments, &c)
		}
	}
	return posts, cRows.Err()
}
