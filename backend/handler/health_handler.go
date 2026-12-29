package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/usecase"
)

// HealthHandler は /health エンドポイントを担当する．
type HealthHandler struct {
	healthUC *usecase.HealthUsecase
}

func NewHealthHandler(e *echo.Echo, healthUC *usecase.HealthUsecase) {
	h := &HealthHandler{healthUC: healthUC}
	e.GET("/health", h.Check)
}

func (h *HealthHandler) Check(c echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), 3*time.Second)
	defer cancel()

	if err := h.healthUC.Check(ctx); err != nil {
		slog.Error("health check DB ping failed", "error", err)
		return c.JSON(http.StatusServiceUnavailable, map[string]string{
			"status": "unhealthy",
			"db":     "down",
		})
	}

	return c.JSON(http.StatusOK, map[string]string{
		"status": "ok",
		"db":     "up",
	})
}
