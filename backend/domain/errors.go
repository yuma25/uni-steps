package domain

import "errors"

// 各層で共有する標準ドメインエラー（外部ライブラリ非依存）．
var (
	ErrBadRequest   = errors.New("bad request")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
)

// AppError はクライアント向けの日本語メッセージと種別エラーを保持する．
type AppError struct {
	Kind    error
	Code    string
	Message string
	Err     error
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Kind
}

func NewBadRequest(msg string) *AppError {
	return &AppError{Kind: ErrBadRequest, Code: "BAD_REQUEST", Message: msg}
}

func NewUnauthorized(msg string) *AppError {
	return &AppError{Kind: ErrUnauthorized, Code: "UNAUTHORIZED", Message: msg}
}

func NewForbidden(msg string) *AppError {
	return &AppError{Kind: ErrForbidden, Code: "FORBIDDEN", Message: msg}
}

func NewNotFound(msg string) *AppError {
	return &AppError{Kind: ErrNotFound, Code: "NOT_FOUND", Message: msg}
}

func NewConflict(msg string) *AppError {
	return &AppError{Kind: ErrConflict, Code: "CONFLICT", Message: msg}
}
