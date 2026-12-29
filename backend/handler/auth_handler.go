package handler

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/infra"
	"github.com/yuma25/uni-steps/usecase"
	"golang.org/x/oauth2"
)

const oauthStateCookieName = "oauth_state"

// AuthHandler は Google OAuth 2.0 およびセッション認証エンドポイントを担当する．
type AuthHandler struct {
	authUC   *usecase.AuthUsecase
	oauthCfg *oauth2.Config
	cfg      *infra.Config
}

func NewAuthHandler(e *echo.Echo, authUC *usecase.AuthUsecase, oauthCfg *oauth2.Config, cfg *infra.Config, authMW echo.MiddlewareFunc) {
	h := &AuthHandler{
		authUC:   authUC,
		oauthCfg: oauthCfg,
		cfg:      cfg,
	}

	e.GET("/api/auth/google/login", h.GoogleLogin)
	e.GET("/api/auth/google/callback", h.GoogleCallback)
	e.POST("/api/auth/logout", h.Logout, authMW)
	e.GET("/api/me", h.GetMe, authMW)
}

func (h *AuthHandler) getOAuthConfig(c echo.Context) oauth2.Config {
	cfg := *h.oauthCfg
	host := c.Request().Host
	if strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.0.0.1") {
		cfg.RedirectURL = fmt.Sprintf("http://%s/api/auth/google/callback", host)
	}
	return cfg
}

func (h *AuthHandler) isSecureRequest(c echo.Context) bool {
	return h.cfg.IsProduction() ||
		c.Scheme() == "https" ||
		c.Request().Header.Get("X-Forwarded-Proto") == "https"
}

func (h *AuthHandler) sessionCookieSameSite(isSecure bool) http.SameSite {
	if isSecure {
		// Vercel (uni-steps.vercel.app) <-> Render (uni-steps.onrender.com) 間で Cookie を送信可能にする
		return http.SameSiteNoneMode
	}
	return http.SameSiteLaxMode
}

// GoogleLogin は CSRF 対策用 state Cookie を設定し，Google 認可画面へリダイレクトする．
func (h *AuthHandler) GoogleLogin(c echo.Context) error {
	state := uuid.NewString()
	c.SetCookie(&http.Cookie{
		Name:     oauthStateCookieName,
		Value:    state,
		Expires:  time.Now().Add(15 * time.Minute),
		Path:     "/",
		HttpOnly: true,
		Secure:   h.isSecureRequest(c),
		SameSite: http.SameSiteLaxMode,
	})

	cfg := h.getOAuthConfig(c)
	url := cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.ApprovalForce)
	return c.Redirect(http.StatusTemporaryRedirect, url)
}

// GoogleCallback は Google 認可コードを受け取り，ユーザー Upsert ＋ HttpOnly セッション Cookie を発行する．
func (h *AuthHandler) GoogleCallback(c echo.Context) error {
	state := c.QueryParam("state")
	cookie, err := c.Cookie(oauthStateCookieName)
	if err != nil || state == "" || state != cookie.Value {
		slog.Warn("OAuth state 検証失敗", "error", err)
		return domain.NewForbidden("不正な認証リクエスト（state 不一致）が検出されました")
	}

	isSecure := h.isSecureRequest(c)

	// 使用済み state Cookie を削除
	c.SetCookie(&http.Cookie{
		Name:     oauthStateCookieName,
		Value:    "",
		MaxAge:   -1,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
	})

	code := c.QueryParam("code")
	if code == "" {
		return domain.NewBadRequest("認可コードが提供されていません")
	}

	cfg := h.getOAuthConfig(c)
	token, err := cfg.Exchange(c.Request().Context(), code)
	if err != nil {
		slog.Error("Google トークン交換失敗", "error", err)
		return fmt.Errorf("トークン交換に失敗しました: %w", err)
	}

	client := cfg.Client(c.Request().Context(), token)
	resp, err := client.Get("https://www.googleapis.com/oauth2/v3/userinfo")
	if err != nil {
		return fmt.Errorf("Google ユーザー情報の取得に失敗しました: %w", err)
	}
	defer resp.Body.Close()

	var googleUser struct {
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&googleUser); err != nil {
		return fmt.Errorf("Google ユーザー情報の解析に失敗しました: %w", err)
	}
	if googleUser.Email == "" {
		return domain.NewBadRequest("Google アカウントのメールアドレスを取得できませんでした")
	}

	var expiry *time.Time
	if !token.Expiry.IsZero() {
		t := token.Expiry
		expiry = &t
	}

	_, rawSessionToken, expiresAt, err := h.authUC.LoginWithGoogle(c.Request().Context(), &domain.User{
		Name:               googleUser.Name,
		Email:              googleUser.Email,
		AvatarURL:          googleUser.Picture,
		GoogleAccessToken:  token.AccessToken,
		GoogleRefreshToken: token.RefreshToken,
		GoogleTokenExpiry:  expiry,
	})
	if err != nil {
		return err
	}

	// HttpOnly セッション Cookie を発行（URL に user_id を露出しない）
	c.SetCookie(&http.Cookie{
		Name:     SessionCookieName,
		Value:    rawSessionToken,
		Expires:  expiresAt,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: h.sessionCookieSameSite(isSecure),
	})

	frontendURL := h.cfg.FrontendURL
	host := c.Request().Host
	if strings.HasPrefix(host, "localhost") || strings.HasPrefix(host, "127.0.0.1") {
		frontendURL = "http://localhost:5173"
	}
	return c.Redirect(http.StatusTemporaryRedirect, strings.TrimRight(frontendURL, "/")+"/select-group")
}

// Logout はセッションを DB から削除し，Cookie をクリアする．
func (h *AuthHandler) Logout(c echo.Context) error {
	if cookie, err := c.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		_ = h.authUC.Logout(c.Request().Context(), cookie.Value)
	}

	isSecure := h.isSecureRequest(c)
	c.SetCookie(&http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		MaxAge:   -1,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: h.sessionCookieSameSite(isSecure),
	})

	return c.NoContent(http.StatusNoContent)
}

// GetMe はログイン中のユーザー情報を返す．
func (h *AuthHandler) GetMe(c echo.Context) error {
	userID := GetUserID(c)
	me, err := h.authUC.GetMe(c.Request().Context(), userID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, me)
}
