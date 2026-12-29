package domain

import "time"

// GroupPost はアプリ内で完結して読み書きできるグループ掲示板の投稿エンティティである．
type GroupPost struct {
	ID              string
	GroupID         string
	AuthorID        *string
	AuthorName      string
	AuthorAvatarURL string
	Subject         string
	Title           string
	Body            string
	IsPinned        bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Comments        []*GroupPostComment
}

// GroupPostComment は掲示板投稿に対するコメント（返信）エンティティである．
type GroupPostComment struct {
	ID              string
	PostID          string
	AuthorID        *string
	AuthorName      string
	AuthorAvatarURL string
	Body            string
	CreatedAt       time.Time
}
