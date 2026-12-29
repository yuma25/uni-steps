package line

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/line/line-bot-sdk-go/v8/linebot/messaging_api"
	"github.com/yuma25/uni-steps/port"
)

// Service は LINE Messaging API v8 を用いたグループ通知ゲートウェイ（BYOT 方式）である．
type Service struct{}

var _ port.LineService = (*Service)(nil)

func NewService() *Service {
	return &Service{}
}

func (s *Service) SendGroupMessage(_ context.Context, channelToken, lineGroupID, message string) error {
	token := strings.TrimSpace(channelToken)
	target := strings.TrimSpace(lineGroupID)
	if token == "" || target == "" {
		return nil
	}

	client, err := messaging_api.NewMessagingApiAPI(token)
	if err != nil {
		return fmt.Errorf("LINE クライアント生成エラー: %w", err)
	}

	_, err = client.PushMessage(&messaging_api.PushMessageRequest{
		To: target,
		Messages: []messaging_api.MessageInterface{
			messaging_api.TextMessage{Text: message},
		},
	}, "")
	if err != nil {
		return fmt.Errorf("LINE PushMessage 送信エラー: %w", err)
	}

	slog.Info("LINE グループ通知を送信しました", "line_group_id", target)
	return nil
}

func (s *Service) ReplyMessage(_ context.Context, channelToken, replyToken, message string) error {
	token := strings.TrimSpace(channelToken)
	replyToken = strings.TrimSpace(replyToken)
	if token == "" || replyToken == "" {
		return nil
	}

	client, err := messaging_api.NewMessagingApiAPI(token)
	if err != nil {
		return fmt.Errorf("LINE クライアント生成エラー: %w", err)
	}

	_, err = client.ReplyMessage(&messaging_api.ReplyMessageRequest{
		ReplyToken: replyToken,
		Messages: []messaging_api.MessageInterface{
			messaging_api.TextMessage{Text: message},
		},
	})
	if err != nil {
		return fmt.Errorf("LINE ReplyMessage 送信エラー: %w", err)
	}

	slog.Info("LINE Webhook へ返信を送信しました")
	return nil
}
