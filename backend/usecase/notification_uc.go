package usecase

import (
	"context"
	"strings"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

// NotificationUsecase は Web Push 購読管理およびテスト通知送信を担当する．
type NotificationUsecase struct {
	subRepo        port.PushSubscriptionRepository
	groupRepo      port.GroupRepository
	webPushService port.WebPushService
	aiService      port.AIService
	vapidPublicKey string
}

func NewNotificationUsecase(sr port.PushSubscriptionRepository, gr port.GroupRepository, wps port.WebPushService, ai port.AIService, vapidPublicKey string) *NotificationUsecase {
	return &NotificationUsecase{
		subRepo:        sr,
		groupRepo:      gr,
		webPushService: wps,
		aiService:      ai,
		vapidPublicKey: vapidPublicKey,
	}
}

func (uc *NotificationUsecase) GetVAPIDPublicKey() string {
	return uc.vapidPublicKey
}

// Subscribe は現端末の PushSubscription を保存（Upsert）する．
func (uc *NotificationUsecase) Subscribe(ctx context.Context, userID, endpoint, p256dh, auth, userAgent string) error {
	endpoint = strings.TrimSpace(endpoint)
	p256dh = strings.TrimSpace(p256dh)
	auth = strings.TrimSpace(auth)

	if endpoint == "" || p256dh == "" || auth == "" {
		return domain.NewBadRequest("endpoint, p256dh, auth は必須です")
	}

	return uc.subRepo.Upsert(ctx, &domain.PushSubscription{
		UserID:    userID,
		Endpoint:  endpoint,
		P256dh:    p256dh,
		Auth:      auth,
		UserAgent: userAgent,
	})
}

// Unsubscribe は指定 endpoint の購読情報を削除する．
func (uc *NotificationUsecase) Unsubscribe(ctx context.Context, userID, endpoint string) error {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return domain.NewBadRequest("endpoint は必須です")
	}
	return uc.subRepo.DeleteByEndpoint(ctx, userID, endpoint)
}

// SendTestNotification は自分の全登録端末へテスト Web Push を送信する．
// グループ設定にオーナー指定のカスタムメッセージがあればそれを優先し，未設定時は Gemini 生成文を使用する．
func (uc *NotificationUsecase) SendTestNotification(ctx context.Context, userID, groupID, aiCharacter string) (*domain.PushSendResult, error) {
	targetURL := "/select-group"
	var customMsg string
	if groupID != "" {
		targetURL = "/dashboard?group_id=" + groupID
		if uc.groupRepo != nil {
			if g, err := uc.groupRepo.FindByID(ctx, groupID); err == nil && g != nil {
				customMsg = strings.TrimSpace(g.TestNotificationMessage)
			}
		}
	}

	body := customMsg
	if body == "" {
		body = "Web Push 通知は正常に動作しています！"
		if uc.aiService != nil {
			dl := time.Now().Add(1 * time.Hour)
			dummyTask := &domain.Task{
				Title:    "テスト通知の確認",
				Subject:  "Uni-Steps",
				Deadline: &dl,
			}
			if generated, err := uc.aiService.GenerateRemindMessage(ctx, dummyTask, aiCharacter); err == nil && generated != "" {
				body = generated
			}
		}
	}

	payload := domain.PushPayload{
		Title: "Uni-Steps テスト通知",
		Body:  body,
		URL:   targetURL,
	}

	res, err := uc.webPushService.SendToUser(ctx, userID, payload)
	if err != nil {
		return nil, err
	}
	if res.SentCount == 0 && res.FailedCount == 0 {
		return nil, domain.NewBadRequest("通知先の端末が登録されていません。先に通知を有効にしてください")
	}
	return res, nil
}
