package usecase

import (
	"context"

	"github.com/yuma25/uni-steps/port"
)

// HealthUsecase はシステムの死活監視ロジックを担当する．
type HealthUsecase struct {
	checker port.HealthChecker
}

func NewHealthUsecase(checker port.HealthChecker) *HealthUsecase {
	return &HealthUsecase{checker: checker}
}

func (uc *HealthUsecase) Check(ctx context.Context) error {
	return uc.checker.Ping(ctx)
}
