package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/yuma25/uni-steps/domain"
	"github.com/yuma25/uni-steps/port"
)

const SessionTTL = 30 * 24 * time.Hour

// MeInfo は /api/me で返却する安全なユーザー情報である．
type MeInfo struct {
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	Email                 string `json:"email"`
	AvatarURL             string `json:"avatar_url"`
	PushSubscriptionCount int    `json:"push_subscription_count"`
}

// AuthUsecase はログイン・セッション検証・ログアウト・自分の情報取得を担当する．
type AuthUsecase struct {
	userRepo    port.UserRepository
	sessionRepo port.SessionRepository
	pushSubRepo port.PushSubscriptionRepository
}

func NewAuthUsecase(ur port.UserRepository, sr port.SessionRepository, pr port.PushSubscriptionRepository) *AuthUsecase {
	return &AuthUsecase{
		userRepo:    ur,
		sessionRepo: sr,
		pushSubRepo: pr,
	}
}

// LoginWithGoogle は Google ユーザーを Upsert し，新規セッショントークンを発行して返す．
func (uc *AuthUsecase) LoginWithGoogle(ctx context.Context, input *domain.User) (*domain.User, string, time.Time, error) {
	savedUser, err := uc.userRepo.UpsertByEmail(ctx, input)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("ユーザー保存に失敗しました: %w", err)
	}

	rawToken, err := generateRandomToken(32)
	if err != nil {
		return nil, "", time.Time{}, fmt.Errorf("セッショントークン生成に失敗しました: %w", err)
	}

	expiresAt := time.Now().Add(SessionTTL)
	session := &domain.Session{
		TokenHash: hashToken(rawToken),
		UserID:    savedUser.ID,
		ExpiresAt: expiresAt,
	}
	if err := uc.sessionRepo.Create(ctx, session); err != nil {
		return nil, "", time.Time{}, fmt.Errorf("セッション保存に失敗しました: %w", err)
	}

	return savedUser, rawToken, expiresAt, nil
}

// Authenticate は生のセッショントークンを検証し，紐づく userID を返す．
func (uc *AuthUsecase) Authenticate(ctx context.Context, rawToken string) (string, error) {
	if rawToken == "" {
		return "", domain.NewUnauthorized("ログインが必要です")
	}

	session, err := uc.sessionRepo.FindValidByTokenHash(ctx, hashToken(rawToken))
	if err != nil {
		return "", fmt.Errorf("セッション検証エラー: %w", err)
	}
	if session == nil {
		return "", domain.NewUnauthorized("セッションが無効または期限切れです")
	}

	return session.UserID, nil
}

// Logout は指定されたセッショントークンを DB から削除する．
func (uc *AuthUsecase) Logout(ctx context.Context, rawToken string) error {
	if rawToken == "" {
		return nil
	}
	return uc.sessionRepo.DeleteByTokenHash(ctx, hashToken(rawToken))
}

// GetMe はログイン中ユーザーのプロフィールと登録済み Web Push 端末数を返す．
func (uc *AuthUsecase) GetMe(ctx context.Context, userID string) (*MeInfo, error) {
	user, err := uc.userRepo.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, domain.NewNotFound("ユーザーが見つかりません")
	}

	subCount, err := uc.pushSubRepo.CountByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &MeInfo{
		ID:                    user.ID,
		Name:                  user.Name,
		Email:                 user.Email,
		AvatarURL:             user.AvatarURL,
		PushSubscriptionCount: subCount,
	}, nil
}

func generateRandomToken(byteLen int) (string, error) {
	b := make([]byte, byteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
