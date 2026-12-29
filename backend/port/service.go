package port

import (
	"context"
	"io"

	"github.com/yuma25/uni-steps/domain"
)

// WebPushService はユーザーの全登録端末へ Web Push 通知を送信するインターフェースである．
type WebPushService interface {
	SendToUser(ctx context.Context, userID string, payload domain.PushPayload) (*domain.PushSendResult, error)
}

// LMSService は外部 LMS（Google Classroom 等）から課題と提出状況を取得するインターフェースである．
type LMSService interface {
	FetchUserTasks(ctx context.Context, userID string) ([]*domain.SyncedTaskInput, error)
	ProviderName() string
}

// AIService は生成 AI（Google Gemini）を用いてリマインド文やサマリー文を生成するインターフェースである．
type AIService interface {
	GenerateRemindMessage(ctx context.Context, task *domain.Task, character string) (string, error)
	GenerateGroupSummaryMessage(ctx context.Context, summaryType, workloadSummary, character string) (string, error)
}

// LineService は LINE Messaging API を用いてグループへメッセージを送信するインターフェースである．
type LineService interface {
	SendGroupMessage(ctx context.Context, channelToken, lineGroupID, message string) error
	ReplyMessage(ctx context.Context, channelToken, replyToken, message string) error
}

// DriveService は Google Drive API v3 によるファイル閲覧・フォルダ作成・アップロードを担当するインターフェースである．
type DriveService interface {
	ListFiles(ctx context.Context, userID, folderID string) ([]*domain.DriveItem, error)
	CreateFolder(ctx context.Context, userID, parentFolderID, name string) (*domain.DriveItem, error)
	UploadFile(ctx context.Context, userID, parentFolderID, fileName, mimeType string, content io.Reader) (*domain.DriveItem, error)
	TrashFile(ctx context.Context, userID, fileID string) error
}
