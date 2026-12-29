package handler

import (
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/usecase"
)

// CronHandler は外部 Cron（cron-job.org / Cloudflare Workers Cron 等）からの定期実行を受け付ける．
type CronHandler struct {
	cronUC    *usecase.CronUsecase
	cronToken string
}

func NewCronHandler(e *echo.Echo, cronUC *usecase.CronUsecase, cronToken string) {
	h := &CronHandler{
		cronUC:    cronUC,
		cronToken: cronToken,
	}
	e.POST("/api/internal/cron/tick", h.Tick)
}

func (h *CronHandler) Tick(c echo.Context) error {
	provided := strings.TrimSpace(c.Request().Header.Get("X-Cron-Token"))
	if provided == "" {
		authHeader := strings.TrimSpace(c.Request().Header.Get("Authorization"))
		provided = strings.TrimPrefix(authHeader, "Bearer ")
	}

	if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(h.cronToken)) != 1 {
		return domain.NewUnauthorized("Cron 認証トークンが無効です")
	}

	res, err := h.cronUC.Tick(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}
