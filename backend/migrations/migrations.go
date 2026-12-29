package migrations

import "embed"

// FS は起動時マイグレーション用の SQL ファイルをバイナリに埋め込む．
//
//go:embed *.sql
var FS embed.FS
