package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/domain"
)

type errorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// CustomHTTPErrorHandler はドメインエラーを適切な HTTP ステータスと統一 JSON に変換する．
func CustomHTTPErrorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}

	status := http.StatusInternalServerError
	resp := errorResponse{
		Code:    "INTERNAL_ERROR",
		Message: "サーバー内部でエラーが発生しました",
	}

	var appErr *domain.AppError
	var httpErr *echo.HTTPError

	switch {
	case errors.As(err, &appErr):
		resp.Code = appErr.Code
		resp.Message = appErr.Message
		switch {
		case errors.Is(appErr, domain.ErrBadRequest):
			status = http.StatusBadRequest
		case errors.Is(appErr, domain.ErrUnauthorized):
			status = http.StatusUnauthorized
		case errors.Is(appErr, domain.ErrForbidden):
			status = http.StatusForbidden
		case errors.Is(appErr, domain.ErrNotFound):
			status = http.StatusNotFound
		case errors.Is(appErr, domain.ErrConflict):
			status = http.StatusConflict
		}
	case errors.As(err, &httpErr):
		status = httpErr.Code
		resp.Code = http.StatusText(status)
		if msg, ok := httpErr.Message.(string); ok {
			resp.Message = msg
		}
	}

	if status >= 500 {
		slog.Error("HTTP 5xx エラー", "method", c.Request().Method, "path", c.Request().URL.Path, "error", err)
	}

	_ = c.JSON(status, resp)
}
