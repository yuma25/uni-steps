package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"github.com/yuma25/uni-steps/di"
	"github.com/yuma25/uni-steps/handler"
)

func main() {
	// 日本時間 (JST) をデフォルトタイムゾーンに設定
	if loc, err := time.LoadLocation("Asia/Tokyo"); err == nil {
		time.Local = loc
	}

	// JSON 構造化ロガーを初期化
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	ctx := context.Background()
	container, err := di.NewContainer(ctx)
	if err != nil {
		slog.Error("DI コンテナの初期化に失敗しました", "error", err)
		os.Exit(1)
	}
	defer container.Close()

	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.HTTPErrorHandler = handler.CustomHTTPErrorHandler

	e.Use(middleware.Recover())
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogStatus:  true,
		LogURI:     true,
		LogMethod:  true,
		LogLatency: true,
		LogError:   true,
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			attrs := []any{
				"method", v.Method,
				"uri", v.URI,
				"status", v.Status,
				"latency_ms", v.Latency.Milliseconds(),
			}
			if v.Error != nil {
				attrs = append(attrs, "error", v.Error.Error())
				slog.Warn("request", attrs...)
			} else {
				slog.Info("request", attrs...)
			}
			return nil
		},
	}))

	allowOrigins := []string{"http://localhost:5173", "https://uni-steps.vercel.app"}
	if container.Config.FrontendURL != "" &&
		container.Config.FrontendURL != "http://localhost:5173" &&
		container.Config.FrontendURL != "https://uni-steps.vercel.app" {
		allowOrigins = append(allowOrigins, container.Config.FrontendURL)
	}
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     allowOrigins,
		AllowCredentials: true,
		AllowHeaders:     []string{echo.HeaderOrigin, echo.HeaderContentType, echo.HeaderAccept, echo.HeaderAuthorization},
		AllowMethods:     []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions},
	}))

	// 全ハンドラー登録
	container.RegisterHandlers(e)

	// グレースフルシャットダウン対応サーバー起動
	go func() {
		addr := ":" + container.Config.Port
		slog.Info("Uni-Steps v2 API サーバーを起動しました", "addr", addr, "env", container.Config.Env)
		if err := e.Start(addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("サーバー異常終了", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	slog.Info("シャットダウンを開始します...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := e.Shutdown(shutdownCtx); err != nil {
		slog.Error("シャットダウンエラー", "error", err)
	}
	slog.Info("シャットダウン完了")
}
