package handler

import (
	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/usecase"
)

const (
	SessionCookieName = "uni_steps_session"
	ContextKeyUserID  = "auth_user_id"
)

// RequireAuth は HttpOnly Cookie セッションを検証し，認証済みユーザー ID を Context に格納するミドルウェアである．
func RequireAuth(authUC *usecase.AuthUsecase) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			cookie, err := c.Cookie(SessionCookieName)
			if err != nil || cookie.Value == "" {
				return domain.NewUnauthorized("ログインが必要です")
			}

			userID, err := authUC.Authenticate(c.Request().Context(), cookie.Value)
			if err != nil {
				return err
			}

			c.Set(ContextKeyUserID, userID)
			return next(c)
		}
	}
}

// GetUserID は認証ミドルウェアがセットしたログイン中ユーザーの ID を取得する．
func GetUserID(c echo.Context) string {
	v, _ := c.Get(ContextKeyUserID).(string)
	return v
}
