package webpush

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"

	wp "github.com/SherClockHolmes/webpush-go"
	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

// Service はユーザーの全登録端末へ Web Push 通知を並列送信するゲートウェイ実装である．
type Service struct {
	subRepo    port.PushSubscriptionRepository
	publicKey  string
	privateKey string
	contact    string // webpush-go 側で mailto: が自動付与されるためプレフィックス無しで保持する
}

var _ port.WebPushService = (*Service)(nil)

func NewService(subRepo port.PushSubscriptionRepository, publicKey, privateKey, contact string) *Service {
	contact = strings.TrimSpace(contact)
	contact = strings.TrimPrefix(contact, "mailto:")
	return &Service{
		subRepo:    subRepo,
		publicKey:  strings.TrimSpace(publicKey),
		privateKey: strings.TrimSpace(privateKey),
		contact:    contact,
	}
}

func (s *Service) SendToUser(ctx context.Context, userID string, payload domain.PushPayload) (*domain.PushSendResult, error) {
	if s.publicKey == "" || s.privateKey == "" {
		return nil, fmt.Errorf("VAPID キーが設定されていません")
	}

	subs, err := s.subRepo.FindByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("購読情報の取得に失敗しました: %w", err)
	}
	if len(subs) == 0 {
		return &domain.PushSendResult{}, nil
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("通知ペイロードの JSON 化に失敗しました: %w", err)
	}

	result := &domain.PushSendResult{}
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, sub := range subs {
		wg.Add(1)
		go func(target *domain.PushSubscription) {
			defer wg.Done()

			resp, sendErr := wp.SendNotification(payloadBytes, &wp.Subscription{
				Endpoint: target.Endpoint,
				Keys: wp.Keys{
					P256dh: target.P256dh,
					Auth:   target.Auth,
				},
			}, &wp.Options{
				Subscriber:      s.contact,
				VAPIDPublicKey:  s.publicKey,
				VAPIDPrivateKey: s.privateKey,
				TTL:             86400,
			})

			if sendErr != nil {
				slog.Warn("Web Push 送信エラー", "user_id", userID, "error", sendErr)
				mu.Lock()
				result.FailedCount++
				mu.Unlock()
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				slog.Info("Web Push 送信成功", "user_id", userID, "status", resp.StatusCode)
				mu.Lock()
				result.SentCount++
				mu.Unlock()
				return
			}

			bodyBytes, _ := io.ReadAll(resp.Body)
			slog.Warn("Web Push サーバーからエラー応答",
				"user_id", userID,
				"status", resp.StatusCode,
				"body", string(bodyBytes),
			)

			// 404 / 410 (Gone) は端末の購読が失効しているため該当レコードのみ自動削除する
			if resp.StatusCode == 404 || resp.StatusCode == 410 {
				_ = s.subRepo.DeleteByEndpointOnly(ctx, target.Endpoint)
				mu.Lock()
				result.RemovedCount++
				result.FailedCount++
				mu.Unlock()
				return
			}

			mu.Lock()
			result.FailedCount++
			mu.Unlock()
		}(sub)
	}

	wg.Wait()
	return result, nil
}
