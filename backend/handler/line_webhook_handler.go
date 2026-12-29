package handler

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/labstack/echo/v4"
	"github.com/yuma25/uni-steps/port"
)

// LineWebhookHandler は LINE Messaging API からの Webhook イベントを受信し，
// グループ内で "/id" が送信された際に LINE Group ID を自動返信する．
type LineWebhookHandler struct {
	groupRepo   port.GroupRepository
	lineService port.LineService
}

func NewLineWebhookHandler(e *echo.Echo, gr port.GroupRepository, ls port.LineService) {
	h := &LineWebhookHandler{
		groupRepo:   gr,
		lineService: ls,
	}
	e.POST("/api/line/webhook", h.HandleWebhook)
}

type lineWebhookBody struct {
	Events []struct {
		Type       string `json:"type"`
		ReplyToken string `json:"replyToken"`
		Source     struct {
			Type    string `json:"type"`
			GroupID string `json:"groupId"`
			RoomID  string `json:"roomId"`
			UserID  string `json:"userId"`
		} `json:"source"`
		Message struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"message"`
	} `json:"events"`
}

func (h *LineWebhookHandler) HandleWebhook(c echo.Context) error {
	var body lineWebhookBody
	if err := c.Bind(&body); err != nil {
		// LINE の疎通確認（Verify）や不正ボディでも 200 を返すのが Webhook の定石
		return c.NoContent(http.StatusOK)
	}

	// 返信に使う Channel Access Token を決定（クエリ ?group_id=... のグループ設定 → 環境変数の順で解決）
	var channelToken string
	if uniGroupID := strings.TrimSpace(c.QueryParam("group_id")); uniGroupID != "" {
		if g, err := h.groupRepo.FindByID(c.Request().Context(), uniGroupID); err == nil && g != nil {
			channelToken = strings.TrimSpace(g.LineChannelToken)
		}
	}
	if channelToken == "" {
		channelToken = strings.TrimSpace(os.Getenv("LINE_CHANNEL_TOKEN"))
	}

	for _, ev := range body.Events {
		if ev.Type != "message" || ev.Message.Type != "text" {
			continue
		}
		text := strings.TrimSpace(ev.Message.Text)
		if text != "/id" && text != "/ID" {
			continue
		}

		var replyText string
		switch {
		case ev.Source.GroupID != "":
			replyText = fmt.Sprintf("この LINE グループの Group ID です。\n設定画面の「LINE Group ID」に貼り付けてください：\n\n%s", ev.Source.GroupID)
		case ev.Source.RoomID != "":
			replyText = fmt.Sprintf("このトークルームの Room ID です：\n\n%s", ev.Source.RoomID)
		default:
			replyText = "このコマンドは LINE グループ内で送信してください。"
		}

		if channelToken == "" {
			slog.Warn("LINE Webhook /id を受信しましたが Channel Access Token が未設定のため返信できません",
				"line_group_id", ev.Source.GroupID,
			)
			continue
		}

		if err := h.lineService.ReplyMessage(c.Request().Context(), channelToken, ev.ReplyToken, replyText); err != nil {
			slog.Warn("LINE Webhook 返信エラー", "error", err)
		}
	}

	return c.NoContent(http.StatusOK)
}
