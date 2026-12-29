package usecase

import (
	"context"
	"strings"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

// CreatePostInput はアプリ内掲示板投稿の入力 DTO である．
type CreatePostInput struct {
	Subject  string
	Title    string
	Body     string
	IsPinned bool
}

// PostUsecase はアプリ内掲示板の閲覧・投稿・ピン留め・削除を担当する．
type PostUsecase struct {
	postRepo  port.GroupPostRepository
	groupRepo port.GroupRepository
}

func NewPostUsecase(pr port.GroupPostRepository, gr port.GroupRepository) *PostUsecase {
	return &PostUsecase{
		postRepo:  pr,
		groupRepo: gr,
	}
}

func (uc *PostUsecase) List(ctx context.Context, groupID, userID string) ([]*domain.GroupPost, error) {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, userID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, domain.NewForbidden("このグループへのアクセス権限がありません")
	}
	return uc.postRepo.FindByGroupID(ctx, groupID)
}

func (uc *PostUsecase) Create(ctx context.Context, groupID, authorID string, input CreatePostInput) (*domain.GroupPost, error) {
	role, err := uc.groupRepo.GetMemberRole(ctx, groupID, authorID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, domain.NewForbidden("このグループへのアクセス権限がありません")
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, domain.NewBadRequest("件名を入力してください")
	}

	author := authorID
	return uc.postRepo.Create(ctx, &domain.GroupPost{
		GroupID:  groupID,
		AuthorID: &author,
		Subject:  strings.TrimSpace(input.Subject),
		Title:    title,
		Body:     strings.TrimSpace(input.Body),
		IsPinned: input.IsPinned,
	})
}

func (uc *PostUsecase) TogglePin(ctx context.Context, postID, userID string) (bool, error) {
	existing, err := uc.postRepo.FindByID(ctx, postID)
	if err != nil {
		return false, err
	}
	if existing == nil {
		return false, domain.NewNotFound("投稿が見つかりません")
	}

	role, err := uc.groupRepo.GetMemberRole(ctx, existing.GroupID, userID)
	if err != nil {
		return false, err
	}
	if role == "" {
		return false, domain.NewForbidden("このグループへのアクセス権限がありません")
	}
	return uc.postRepo.TogglePin(ctx, postID)
}

func (uc *PostUsecase) Delete(ctx context.Context, postID, operatorID string) error {
	existing, err := uc.postRepo.FindByID(ctx, postID)
	if err != nil {
		return err
	}
	if existing == nil {
		return domain.NewNotFound("投稿が見つかりません")
	}

	role, err := uc.groupRepo.GetMemberRole(ctx, existing.GroupID, operatorID)
	if err != nil {
		return err
	}
	isOwner := role == domain.RoleOwner
	isAuthor := existing.AuthorID != nil && *existing.AuthorID == operatorID
	if !isOwner && !isAuthor {
		return domain.NewForbidden("削除は投稿者またはグループオーナーのみ可能です")
	}

	return uc.postRepo.Delete(ctx, postID)
}

func (uc *PostUsecase) AddComment(ctx context.Context, postID, authorID, body string) (*domain.GroupPostComment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil, domain.NewBadRequest("コメント内容を入力してください")
	}

	post, err := uc.postRepo.FindByID(ctx, postID)
	if err != nil {
		return nil, err
	}
	if post == nil {
		return nil, domain.NewNotFound("投稿が見つかりません")
	}

	role, err := uc.groupRepo.GetMemberRole(ctx, post.GroupID, authorID)
	if err != nil {
		return nil, err
	}
	if role == "" {
		return nil, domain.NewForbidden("このグループへのアクセス権限がありません")
	}

	author := authorID
	return uc.postRepo.CreateComment(ctx, &domain.GroupPostComment{
		PostID:   postID,
		AuthorID: &author,
		Body:     body,
	})
}

func (uc *PostUsecase) DeleteComment(ctx context.Context, commentID, operatorID string) error {
	comment, err := uc.postRepo.FindCommentByID(ctx, commentID)
	if err != nil {
		return err
	}
	if comment == nil {
		return domain.NewNotFound("コメントが見つかりません")
	}

	post, err := uc.postRepo.FindByID(ctx, comment.PostID)
	if err != nil {
		return err
	}
	if post == nil {
		return domain.NewNotFound("投稿が見つかりません")
	}

	role, err := uc.groupRepo.GetMemberRole(ctx, post.GroupID, operatorID)
	if err != nil {
		return err
	}
	isOwner := role == domain.RoleOwner
	isCommentAuthor := comment.AuthorID != nil && *comment.AuthorID == operatorID
	isPostAuthor := post.AuthorID != nil && *post.AuthorID == operatorID
	if !isOwner && !isCommentAuthor && !isPostAuthor {
		return domain.NewForbidden("コメントの削除はコメント本人・投稿者・グループオーナーのみ可能です")
	}

	return uc.postRepo.DeleteComment(ctx, commentID)
}
