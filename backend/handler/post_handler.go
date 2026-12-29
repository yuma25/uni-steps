package handler

import (
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/usecase"
)

// GroupPostCommentResponse は掲示板コメントの DTO である．
type GroupPostCommentResponse struct {
	ID              string    `json:"id"`
	PostID          string    `json:"post_id"`
	AuthorID        *string   `json:"author_id"`
	AuthorName      string    `json:"author_name"`
	AuthorAvatarURL string    `json:"author_avatar_url"`
	Body            string    `json:"body"`
	CreatedAt       time.Time `json:"created_at"`
}

func toCommentResponse(c *domain.GroupPostComment) *GroupPostCommentResponse {
	if c == nil {
		return nil
	}
	return &GroupPostCommentResponse{
		ID:              c.ID,
		PostID:          c.PostID,
		AuthorID:        c.AuthorID,
		AuthorName:      c.AuthorName,
		AuthorAvatarURL: c.AuthorAvatarURL,
		Body:            c.Body,
		CreatedAt:       c.CreatedAt,
	}
}

// GroupPostResponse はアプリ内掲示板投稿の DTO である．
type GroupPostResponse struct {
	ID              string                      `json:"id"`
	GroupID         string                      `json:"group_id"`
	AuthorID        *string                     `json:"author_id"`
	AuthorName      string                      `json:"author_name"`
	AuthorAvatarURL string                      `json:"author_avatar_url"`
	Subject         string                      `json:"subject"`
	Title           string                      `json:"title"`
	Body            string                      `json:"body"`
	IsPinned        bool                        `json:"is_pinned"`
	CreatedAt       time.Time                   `json:"created_at"`
	UpdatedAt       time.Time                   `json:"updated_at"`
	Comments        []*GroupPostCommentResponse `json:"comments"`
}

func toPostResponse(p *domain.GroupPost) *GroupPostResponse {
	if p == nil {
		return nil
	}
	comments := make([]*GroupPostCommentResponse, 0, len(p.Comments))
	for _, c := range p.Comments {
		comments = append(comments, toCommentResponse(c))
	}
	return &GroupPostResponse{
		ID:              p.ID,
		GroupID:         p.GroupID,
		AuthorID:        p.AuthorID,
		AuthorName:      p.AuthorName,
		AuthorAvatarURL: p.AuthorAvatarURL,
		Subject:         p.Subject,
		Title:           p.Title,
		Body:            p.Body,
		IsPinned:        p.IsPinned,
		CreatedAt:       p.CreatedAt,
		UpdatedAt:       p.UpdatedAt,
		Comments:        comments,
	}
}

// PostHandler はアプリ内掲示板およびコメントのエンドポイントを担当する．
type PostHandler struct {
	postUC *usecase.PostUsecase
}

func NewPostHandler(e *echo.Echo, postUC *usecase.PostUsecase, authMW echo.MiddlewareFunc) {
	h := &PostHandler{postUC: postUC}

	e.GET("/api/groups/:groupId/posts", h.List, authMW)
	e.POST("/api/groups/:groupId/posts", h.Create, authMW)
	e.PATCH("/api/posts/:postId/pin", h.TogglePin, authMW)
	e.DELETE("/api/posts/:postId", h.Delete, authMW)
	e.POST("/api/posts/:postId/comments", h.AddComment, authMW)
	e.DELETE("/api/comments/:commentId", h.DeleteComment, authMW)
}

func (h *PostHandler) List(c echo.Context) error {
	posts, err := h.postUC.List(c.Request().Context(), c.Param("groupId"), GetUserID(c))
	if err != nil {
		return err
	}
	res := make([]*GroupPostResponse, 0, len(posts))
	for _, p := range posts {
		res = append(res, toPostResponse(p))
	}
	return c.JSON(http.StatusOK, res)
}

func (h *PostHandler) Create(c echo.Context) error {
	var req struct {
		Subject  string `json:"subject"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		IsPinned bool   `json:"is_pinned"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	created, err := h.postUC.Create(c.Request().Context(), c.Param("groupId"), GetUserID(c), usecase.CreatePostInput{
		Subject:  req.Subject,
		Title:    req.Title,
		Body:     req.Body,
		IsPinned: req.IsPinned,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, toPostResponse(created))
}

func (h *PostHandler) TogglePin(c echo.Context) error {
	pinned, err := h.postUC.TogglePin(c.Request().Context(), c.Param("postId"), GetUserID(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"is_pinned": pinned})
}

func (h *PostHandler) Delete(c echo.Context) error {
	if err := h.postUC.Delete(c.Request().Context(), c.Param("postId"), GetUserID(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *PostHandler) AddComment(c echo.Context) error {
	var req struct {
		Body string `json:"body"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	comment, err := h.postUC.AddComment(c.Request().Context(), c.Param("postId"), GetUserID(c), req.Body)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, toCommentResponse(comment))
}

func (h *PostHandler) DeleteComment(c echo.Context) error {
	if err := h.postUC.DeleteComment(c.Request().Context(), c.Param("commentId"), GetUserID(c)); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
