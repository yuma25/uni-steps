package ai

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
	"google.golang.org/genai"
)

// GeminiService は新公式 SDK (google.golang.org/genai) を用いた AIService の具象実装である．
type GeminiService struct {
	client    *genai.Client
	modelName string
}

var _ port.AIService = (*GeminiService)(nil)

func NewGeminiService(ctx context.Context, apiKey, modelName string) (*GeminiService, error) {
	if strings.TrimSpace(apiKey) == "" {
		// API キー未設定でもサーバー起動を止めずフォールバック文面で動作させる
		return &GeminiService{modelName: modelName}, nil
	}

	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, fmt.Errorf("Gemini クライアントの初期化に失敗しました: %w", err)
	}

	// 旧形式 "models/gemini-..." が .env に書かれていてもそのまま動くよう正規化
	modelName = strings.TrimPrefix(strings.TrimSpace(modelName), "models/")
	if modelName == "" {
		modelName = "gemini-2.5-flash"
	}

	return &GeminiService{
		client:    client,
		modelName: modelName,
	}, nil
}

func (s *GeminiService) GenerateRemindMessage(ctx context.Context, task *domain.Task, character string) (string, error) {
	if s.client == nil {
		return "", fmt.Errorf("Gemini クライアントが未初期化です")
	}

	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		loc = time.FixedZone("JST", 9*60*60)
	}
	deadlineStr := "期限未定"
	if task.Deadline != nil {
		deadlineStr = task.Deadline.In(loc).Format("1月2日 15時04分")
	}

	prompt := fmt.Sprintf(`%s
以下の課題について、ユーザーのやる気を引き出すリマインドメッセージを作成してください。
課題名: %s
科目: %s
期限: %s

条件:
- 100文字以内で短く印象的にすること
- キャラクター設定を徹底すること`, characterPromptForRemind(character), task.Title, task.Subject, deadlineStr)

	resp, err := s.client.Models.GenerateContent(ctx, s.modelName, genai.Text(prompt), nil)
	if err != nil {
		return "", fmt.Errorf("Gemini リマインド生成エラー: %w", err)
	}
	text := strings.TrimSpace(resp.Text())
	if text == "" {
		return "", fmt.Errorf("Gemini からの応答が空です")
	}
	return text, nil
}

func (s *GeminiService) GenerateGroupSummaryMessage(ctx context.Context, summaryType, workloadSummary, character string) (string, error) {
	if s.client == nil {
		return "", fmt.Errorf("Gemini クライアントが未初期化です")
	}

	timeContext := "朝（おはようございます等の挨拶）"
	if summaryType == "evening" {
		timeContext = "夜（こんばんは・お疲れ様です等の挨拶）"
	}

	prompt := fmt.Sprintf(`%s
以下のグループ全体の課題状況を確認し、時間帯（%s）にふさわしい挨拶を含めたまとめメッセージを作成してください。

状況:
%s

条件:
- 150文字以内で簡潔かつ印象的にまとめること
- チーム全体へ呼びかけるメッセージにすること
- キャラクター設定を徹底すること`, characterPromptForSummary(character), timeContext, workloadSummary)

	resp, err := s.client.Models.GenerateContent(ctx, s.modelName, genai.Text(prompt), nil)
	if err != nil {
		return "", fmt.Errorf("Gemini サマリー生成エラー: %w", err)
	}
	text := strings.TrimSpace(resp.Text())
	if text == "" {
		return "", fmt.Errorf("Gemini からの応答が空です")
	}
	return text, nil
}

func characterPromptForRemind(character string) string {
	switch character {
	case domain.AICharacterStrict:
		return "あなたは非常に厳しい軍隊の指導官です。遅延は一切許されません。"
	case domain.AICharacterKind:
		return "あなたはユーザーをいつも心配している、優しくてお節介な幼馴染です。"
	case domain.AICharacterCool:
		return "あなたは冷徹で仕事が完璧な執事です。感情を表に出さず論理的に促してください。"
	default:
		return "あなたは親切で頼れる学習アシスタントです。"
	}
}

func characterPromptForSummary(character string) string {
	switch character {
	case domain.AICharacterStrict:
		return "あなたは非常に厳しい軍隊の指導官です。部下たちを叱咤激励してください。"
	case domain.AICharacterKind:
		return "あなたは仲間思いでお節介な幼馴染です。みんなを気遣いつつ優しく背中を押してください。"
	case domain.AICharacterCool:
		return "あなたは冷徹で論理的な執事です。淡々と状況を報告し最善の行動を促してください。"
	default:
		return "あなたは親切なチーム学習アシスタントです。"
	}
}
