package handler

import (
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/usecase"
)

// NotificationHandler は Web Push の公開鍵配信・購読管理・テスト通知を担当する．
type NotificationHandler struct {
	notifUC *usecase.NotificationUsecase
}

func NewNotificationHandler(e *echo.Echo, notifUC *usecase.NotificationUsecase, authMW echo.MiddlewareFunc) {
	h := &NotificationHandler{notifUC: notifUC}

	e.GET("/api/notifications/vapid-public-key", h.GetVAPIDPublicKey)
	e.POST("/api/notifications/subscriptions", h.Subscribe, authMW)
	e.DELETE("/api/notifications/subscriptions", h.Unsubscribe, authMW)
	e.POST("/api/notifications/test", h.SendTestNotification, authMW)
}

func (h *NotificationHandler) GetVAPIDPublicKey(c echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{
		"public_key": h.notifUC.GetVAPIDPublicKey(),
	})
}

func (h *NotificationHandler) Subscribe(c echo.Context) error {
	var req struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	userID := GetUserID(c)
	userAgent := c.Request().UserAgent()
	if err := h.notifUC.Subscribe(c.Request().Context(), userID, req.Endpoint, req.Keys.P256dh, req.Keys.Auth, userAgent); err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "Web Push 購読情報を保存しました"})
}

func (h *NotificationHandler) Unsubscribe(c echo.Context) error {
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := c.Bind(&req); err != nil {
		return domain.NewBadRequest("リクエスト形式が不正です")
	}

	userID := GetUserID(c)
	if err := h.notifUC.Unsubscribe(c.Request().Context(), userID, req.Endpoint); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}

func (h *NotificationHandler) SendTestNotification(c echo.Context) error {
	var req struct {
		GroupID     string `json:"group_id"`
		AICharacter string `json:"ai_character"`
	}
	_ = c.Bind(&req)

	userID := GetUserID(c)
	res, err := h.notifUC.SendTestNotification(c.Request().Context(), userID, req.GroupID, req.AICharacter)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}
