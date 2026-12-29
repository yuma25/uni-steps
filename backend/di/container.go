package di

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/gateway/ai"
	"github.com/yuma25/uni-steps/gateway/db"
	"github.com/yuma25/uni-steps/gateway/drive"
	"github.com/yuma25/uni-steps/gateway/line"
	"github.com/yuma25/uni-steps/gateway/lms"
	"github.com/yuma25/uni-steps/gateway/webpush"
	"github.com/yuma25/uni-steps/handler"
	"github.com/yuma25/uni-steps/infra"
	"github.com/yuma25/uni-steps/port"
	"github.com/yuma25/uni-steps/usecase"
	"golang.org/x/oauth2"
)

// Container は Clean Architecture の全レイヤー（Infra / Gateway / UseCase / Handler）を配線する DI コンテナである．
type Container struct {
	Config              *infra.Config
	Pool                *pgxpool.Pool
	OAuthConfig         *oauth2.Config
	GroupRepo           port.GroupRepository
	LineService         port.LineService
	HealthUsecase       *usecase.HealthUsecase
	AuthUsecase         *usecase.AuthUsecase
	NotificationUsecase *usecase.NotificationUsecase
	GroupUsecase        *usecase.GroupUsecase
	TaskUsecase         *usecase.TaskUsecase
	SyncUsecase         *usecase.SyncUsecase
	CronUsecase         *usecase.CronUsecase
	PostUsecase         *usecase.PostUsecase
	DriveUsecase        *usecase.DriveUsecase
}

// NewContainer は設定読み込み・DB 初期化・マイグレーション・各層の依存注入を行う．
func NewContainer(ctx context.Context) (*Container, error) {
	cfg, err := infra.LoadConfig()
	if err != nil {
		return nil, err
	}

	pool, err := infra.NewDBPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	if err := infra.MigrateDB(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}

	oauthCfg := infra.NewGoogleOAuthConfig(cfg)

	// Gateway (Repositories)
	healthRepo := db.NewHealthRepository(pool)
	userRepo := db.NewUserRepository(pool)
	sessionRepo := db.NewSessionRepository(pool)
	pushSubRepo := db.NewPushSubscriptionRepository(pool)
	groupRepo := db.NewGroupRepository(pool)
	taskRepo := db.NewTaskRepository(pool)
	logRepo := db.NewNotificationLogRepository(pool)
	postRepo := db.NewGroupPostRepository(pool)

	// Gateway (External Services)
	webPushService := webpush.NewService(pushSubRepo, cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDContact)
	lmsService := lms.NewGoogleClassroomService(userRepo, oauthCfg)
	driveService := drive.NewGoogleDriveService(userRepo, oauthCfg)
	aiService, err := ai.NewGeminiService(ctx, cfg.GeminiAPIKey, cfg.GeminiModel)
	if err != nil {
		pool.Close()
		return nil, err
	}
	lineService := line.NewService()

	// UseCases
	healthUC := usecase.NewHealthUsecase(healthRepo)
	authUC := usecase.NewAuthUsecase(userRepo, sessionRepo, pushSubRepo)
	notifUC := usecase.NewNotificationUsecase(pushSubRepo, groupRepo, webPushService, aiService, cfg.VAPIDPublicKey)
	groupUC := usecase.NewGroupUsecase(groupRepo, logRepo)
	taskUC := usecase.NewTaskUsecase(taskRepo, groupRepo)
	syncUC := usecase.NewSyncUsecase(groupRepo, taskRepo, lmsService)
	cronUC := usecase.NewCronUsecase(sessionRepo, groupRepo, taskRepo, logRepo, syncUC, aiService, webPushService, lineService)
	postUC := usecase.NewPostUsecase(postRepo, groupRepo)
	driveUC := usecase.NewDriveUsecase(groupRepo, driveService)

	return &Container{
		Config:              cfg,
		Pool:                pool,
		OAuthConfig:         oauthCfg,
		GroupRepo:           groupRepo,
		LineService:         lineService,
		HealthUsecase:       healthUC,
		AuthUsecase:         authUC,
		NotificationUsecase: notifUC,
		GroupUsecase:        groupUC,
		TaskUsecase:         taskUC,
		SyncUsecase:         syncUC,
		CronUsecase:         cronUC,
		PostUsecase:         postUC,
		DriveUsecase:        driveUC,
	}, nil
}

// RegisterHandlers は Echo ルーターに全ハンドラーを登録する．
func (c *Container) RegisterHandlers(e *echo.Echo) {
	authMW := handler.RequireAuth(c.AuthUsecase)

	handler.NewHealthHandler(e, c.HealthUsecase)
	handler.NewAuthHandler(e, c.AuthUsecase, c.OAuthConfig, c.Config, authMW)
	handler.NewNotificationHandler(e, c.NotificationUsecase, authMW)
	handler.NewGroupHandler(e, c.GroupUsecase, authMW)
	handler.NewTaskHandler(e, c.TaskUsecase, c.SyncUsecase, authMW)
	handler.NewCronHandler(e, c.CronUsecase, c.Config.CronToken())
	handler.NewLineWebhookHandler(e, c.GroupRepo, c.LineService)
	handler.NewPostHandler(e, c.PostUsecase, authMW)
	handler.NewDriveHandler(e, c.DriveUsecase, authMW)
}

// Close は DB コネクションプール等のリソースを解放する．
func (c *Container) Close() {
	if c.Pool != nil {
		c.Pool.Close()
	}
}
