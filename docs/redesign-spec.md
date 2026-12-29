# Uni-Steps v2 アーキテクチャ & 詳細設計書

本ドキュメントは、Uni-Steps を **DB 設計・認証認可・通知基盤・ライブラリ/SDK・API 仕様** までゼロから再設計するための仕様書です。  
**既存の環境変数（`backend/.env`）およびインフラ（Vercel / Render / Supabase）はそのまま維持** しつつ、旧版で課題だったセキュリティ・通知不達・データ整合性の問題を根本から解決します。

---

## 1. 再設計のゴール（旧版からの改善点）

| 課題（旧版） | 新設計（v2）での解決策 |
| :--- | :--- |
| API に認証ミドルウェアがなく `?user_id=` でなりすまし可能 | **Google OAuth + HttpOnly Cookie セッション**（`sessions` テーブル）と認証ミドルウェアを導入 |
| `mailto:` 二重付与で Web Push が Push サーバーに拒否される | `webpush-go` の仕様に合わせ `mailto:` を事前除去し、送信ログ・エラー処理も厳格化 |
| Render スリープ／再起動でリマインド・サマリーが消滅 | インメモリタイマーを廃止し、**DB の `scheduled_jobs` テーブル ＋ 外部 Cron（GitHub Actions）** に統一 |
| 1 ユーザー 1 端末しか Web Push できない | `push_subscriptions` テーブルを分離し、PC・スマホ等の **複数端末同時受信** に対応 |
| `GroupResponse` に LINE Channel Token が露出 | 秘密トークンは一切 API レスポンスに含めず、`has_line_config: boolean` のみ返却 |
| グループ削除時に課題・ログ等の孤児データが残留 | 全テーブルに外部キー制約（`ON DELETE CASCADE`）とインデックスを正しく定義 |
| 全エラーが HTTP `500` で返る | ドメインエラーを定義し、`400 / 401 / 403 / 404 / 409 / 500` を適切に返却 |
| Vercel ↔ Render 間のクロスドメイン Cookie / CORS 問題 | `vercel.json` のリバースプロキシ（`/api/*` → Render）で **同一オリジン化** |

---

## 2. インフラ構成 & 既存環境変数の維持

### 2.1 全体構成図

```mermaid
flowchart LR
    Browser["ブラウザ / PWA<br>(Vercel: uni-steps.vercel.app)"]
    VercelProxy["Vercel Rewrites<br>/api/* → Render"]
    API["Go API Server<br>(Render / Echo v4)"]
    DB[("Supabase<br>PostgreSQL")]
    Cron["GitHub Actions Cron<br>(5分おき / 定期実行)"]

    Google["Google OAuth 2.0 &<br>Classroom API v1"]
    Gemini["Google Gemini API"]
    LINE["LINE Messaging API"]
    WebPush["Web Push<br>(FCM / APNs)"]

    Browser -- "同一オリジン + HttpOnly Cookie" --> VercelProxy
    VercelProxy --> API
    Cron -- "POST /api/internal/cron/tick" --> API
    API --> DB
    API --> Google
    API --> Gemini
    API --> LINE
    API --> WebPush
    WebPush -- "Service Worker Push" --> Browser
```

### 2.2 環境変数（既存のまま変更なし）

| 環境変数名 | 用途 | 備考 |
| :--- | :--- | :--- |
| `DATABASE_URL` | Supabase (PostgreSQL) 接続 URL | PgBouncer 互換 `simple_protocol` と `TimeZone=Asia/Tokyo` を自動付与 |
| `GEMINI_API_KEY` | Google Gemini API キー | 新公式 SDK `google.golang.org/genai` でもそのまま利用可能 |
| `GEMINI_MODEL` | 使用モデル名 | 未指定時は `gemini-2.5-flash` |
| `GOOGLE_CLIENT_ID` | Google OAuth 2.0 クライアント ID | 既存のまま |
| `GOOGLE_CLIENT_SECRET` | Google OAuth 2.0 シークレット | OAuth 通信に加え、内部 Cron 認証用トークンの HMAC 導出元にも利用（新規変数不要） |
| `GOOGLE_REDIRECT_URL` | OAuth コールバック URL | ローカル開発時はホスト名から自動切替 |
| `VAPID_PUBLIC_KEY` | Web Push VAPID 公開鍵 | バックエンドから `GET /api/notifications/vapid-public-key` で配信（フロントのハードコード廃止） |
| `VAPID_PRIVATE_KEY` | Web Push VAPID 秘密鍵 | 既存のまま |
| `VAPID_CONTACT` | Web Push 連絡先メール | `mailto:` が含まれていても自動除去して `webpush-go` へ渡す |
| `FRONTEND_URL` | フロントエンド URL | OAuth ログイン後のリダイレクト先 |
| `PORT` | サーバー待受ポート | デフォルト `8080` |

---

## 3. 採用ライブラリ・SDK 選定

### 3.1 バックエンド（Go 1.25）

| カテゴリ | 採用ライブラリ / SDK | 選定理由 |
| :--- | :--- | :--- |
| **HTTP フレームワーク** | `github.com/labstack/echo/v4` | 軽量・高速・ミドルウェア機構が明確 |
| **DB ドライバ / プール** | `github.com/jackc/pgx/v5/pgxpool` | PostgreSQL ネイティブ接続・高性能・PgBouncer (`QueryExecModeSimpleProtocol`) をネイティブサポート |
| **SQL コード生成** | **`sqlc`**（開発時 CLI） | 生 SQL の透明性を保ちつつ、型安全な Go コードを自動生成（手書き `Scan` ミスや N+1 を防止） |
| **マイグレーション** | 埋め込み SQL マイグレーション（`embed.FS` + `schema_migrations` テーブル） | 外部 CLI 依存なしで起動時に冪等・順序保証されたバージョン管理を実現 |
| **ロギング** | Go 標準 `log/slog` | 外部依存ゼロで構造化 JSON ログ出力 |
| **Google 認証 / LMS** | `golang.org/x/oauth2`, `google.golang.org/api/classroom/v1` | 公式 SDK。トークン自動リフレッシュ時の DB 永続化ラッパーを実装 |
| **生成 AI** | `google.golang.org/genai` | Google Gemini の最新公式 Go SDK（旧 `generative-ai-go` は非推奨化のため刷新） |
| **LINE 通知** | `github.com/line/line-bot-sdk-go/v8/linebot/messaging_api` | 公式 v8 SDK（グループごとの BYOT 方式） |
| **Web Push** | `github.com/SherClockHolmes/webpush-go` | VAPID 署名・暗号化対応（`mailto:` 二重付与対策をラッパーで担保） |
| **ID 生成** | `github.com/google/uuid` | UUID v4 / ランダムトークン生成（セッション ID は `crypto/rand` の 32 バイト hex） |

### 3.2 フロントエンド（React + TypeScript）

| カテゴリ | 採用ライブラリ | 選定理由 |
| :--- | :--- | :--- |
| **コア / ビルド** | React 19 / TypeScript / Vite / React Router v7 | 高速ビルド・モダン SPA 構成 |
| **HTTP クライアント** | **Axios**（`withCredentials: true`） | Cookie 自動送信・`401` 時の自動ログイン画面遷移 Interceptor を一元管理 |
| **アイコン** | `lucide-react` | 軽量・統一感のあるアイコンセット |
| **PWA / Push** | Service Worker (`public/sw.js`) + `manifest.json` | `skipWaiting()` / `clients.claim()` 対応、VAPID 公開鍵は API から動的取得 |

---

## 4. 認証・認可アーキテクチャ

### 4.1 認証フロー（Google OAuth 2.0 + HttpOnly Cookie セッション）

```mermaid
sequenceDiagram
    participant U as ブラウザ (Vercel)
    participant API as Go API (Render)
    participant DB as Supabase
    participant G as Google OAuth

    U->>API: GET /api/auth/google/login
    API->>U: Set-Cookie: oauth_state (HttpOnly, 15m) + 307 Redirect to Google
    U->>G: ログイン & Classroom 権限許可
    G->>API: GET /api/auth/google/callback?code=...&state=...
    API->>API: oauth_state Cookie と state を検証
    API->>G: 認可コード → AccessToken / RefreshToken 交換 & UserInfo 取得
    API->>DB: users へ Upsert（Google トークンは DB 内にのみ保管）
    API->>DB: sessions へ新規セッション保存（有効期限 30 日）
    API->>U: Set-Cookie: uni_steps_session (HttpOnly, Secure, SameSite=Lax)<br>307 Redirect → /select-group
```

### 4.2 認可ルール（バックエンド全保護 API 共通）
- **認証ミドルウェア (`RequireAuth`)**:
  - `uni_steps_session` Cookie を検証し、DB の `sessions`（未失効かつ期限内）から `user_id` を取得して Echo Context に格納する。
  - 未ログイン／期限切れの場合は即座に **`401 Unauthorized`** を返す。
  - クライアントから `user_id` をクエリやボディで受け取ることは **完全廃止** する。
- **ロールベース認可**:
  - グループ系 API: 呼び出し元ユーザーが対象グループのメンバー（`group_members`）であることを確認（非メンバーは `403 Forbidden`）。
  - グループ設定更新・オーナー譲渡・グループ削除: `role = 'owner'` のみ許可（それ以外は `403 Forbidden`）。
  - 課題のタイトル／期限／削除: 課題作成者またはグループオーナーのみ許可（それ以外は `403 Forbidden`）。

---

## 5. データベース設計（PostgreSQL / Supabase）

### 5.1 ER 図

```mermaid
erDiagram
    users ||--o{ sessions : has
    users ||--o{ push_subscriptions : has
    users ||--o{ group_members : joins
    groups ||--o{ group_members : contains
    groups ||--o{ tasks : owns
    tasks ||--o{ task_progresses : tracks
    users ||--o{ task_progresses : updates
    groups ||--o{ notification_logs : records
    groups ||--o{ scheduled_jobs : schedules

    users {
        uuid id PK
        text name
        text email UK
        text google_access_token
        text google_refresh_token
        timestamptz google_token_expiry
        timestamptz created_at
        timestamptz updated_at
    }
    sessions {
        text token_hash PK
        uuid user_id FK
        timestamptz expires_at
        timestamptz created_at
    }
    push_subscriptions {
        uuid id PK
        uuid user_id FK
        text endpoint UK
        text p256dh
        text auth
        text user_agent
        timestamptz created_at
        timestamptz updated_at
    }
    groups {
        uuid id PK
        text name
        uuid owner_id FK
        text invite_code UK
        text line_channel_token
        text line_group_id
        int_array remind_intervals
        text ai_character
        text summary_morning_time
        text summary_evening_time
        timestamptz last_synced_at
        timestamptz lms_last_updated_at
        timestamptz created_at
        timestamptz updated_at
    }
    group_members {
        uuid group_id PK,FK
        uuid user_id PK,FK
        text role
        timestamptz joined_at
    }
    tasks {
        uuid id PK
        uuid group_id FK
        text source
        text external_id
        uuid creator_id FK
        text title
        text subject
        timestamptz deadline
        boolean is_lms_deadline_set
        timestamptz lms_update_time
        jsonb recurrence
        timestamptz created_at
        timestamptz updated_at
    }
    task_progresses {
        uuid task_id PK,FK
        uuid user_id PK,FK
        boolean is_completed
        timestamptz updated_at
    }
    scheduled_jobs {
        uuid id PK
        text job_type
        text dedupe_key UK
        uuid group_id FK
        uuid target_id
        jsonb payload
        timestamptz run_at
        text status
        int attempts
        text last_error
        timestamptz created_at
        timestamptz updated_at
    }
    notification_logs {
        uuid id PK
        uuid group_id FK
        uuid user_id FK
        text type
        text message
        timestamptz created_at
    }
```

### 5.2 テーブル定義（DDL: `migrations/0001_init.sql`）

```sql
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. ユーザー
CREATE TABLE users (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                 TEXT NOT NULL,
    email                TEXT NOT NULL UNIQUE,
    google_access_token  TEXT NOT NULL DEFAULT '',
    google_refresh_token TEXT NOT NULL DEFAULT '',
    google_token_expiry  TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. ログインセッション（トークンは SHA-256 ハッシュを保存）
CREATE TABLE sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_sessions_user_id ON sessions(user_id);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

-- 3. Web Push 購読情報（1ユーザー複数端末対応）
CREATE TABLE push_subscriptions (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    endpoint   TEXT NOT NULL UNIQUE,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_push_subscriptions_user_id ON push_subscriptions(user_id);

-- 4. グループ（部屋）
CREATE TABLE groups (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                 TEXT NOT NULL,
    owner_id             UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    invite_code          TEXT NOT NULL UNIQUE,
    line_channel_token   TEXT NOT NULL DEFAULT '',
    line_group_id        TEXT NOT NULL DEFAULT '',
    remind_intervals     INT[] NOT NULL DEFAULT ARRAY[1440, 180, 60],
    ai_character         TEXT NOT NULL DEFAULT 'default'
                         CHECK (ai_character IN ('default', 'strict', 'kind', 'cool')),
    summary_morning_time TEXT NOT NULL DEFAULT '07:00',
    summary_evening_time TEXT NOT NULL DEFAULT '22:00',
    last_synced_at       TIMESTAMPTZ,
    lms_last_updated_at  TIMESTAMPTZ,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. グループ所属メンバー
CREATE TABLE group_members (
    group_id  UUID NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role      TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'member')),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX idx_group_members_user_id ON group_members(user_id);

-- 6. 課題
CREATE TABLE tasks (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id            UUID NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    source              TEXT NOT NULL DEFAULT 'manual'
                        CHECK (source IN ('manual', 'google_classroom')),
    external_id         TEXT NOT NULL DEFAULT '',
    creator_id          UUID REFERENCES users(id) ON DELETE SET NULL,
    title               TEXT NOT NULL,
    subject             TEXT NOT NULL DEFAULT '',
    deadline            TIMESTAMPTZ,
    is_lms_deadline_set BOOLEAN NOT NULL DEFAULT FALSE,
    lms_update_time     TIMESTAMPTZ,
    recurrence          JSONB NOT NULL DEFAULT '{"type":"none"}'::jsonb,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_tasks_group_id_deadline ON tasks(group_id, deadline);
CREATE UNIQUE INDEX idx_tasks_group_external ON tasks(group_id, external_id) WHERE external_id <> '';

-- 7. 課題のユーザー別進捗
CREATE TABLE task_progresses (
    task_id      UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    user_id      UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    is_completed BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (task_id, user_id)
);
CREATE INDEX idx_task_progresses_user_id ON task_progresses(user_id);

-- 8. スケジュールジョブ（リマインド・サマリー・同期の永続キュー）
CREATE TABLE scheduled_jobs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_type   TEXT NOT NULL CHECK (job_type IN ('task_remind', 'daily_summary', 'lms_sync')),
    dedupe_key TEXT NOT NULL UNIQUE,
    group_id   UUID REFERENCES groups(id) ON DELETE CASCADE,
    target_id  UUID,
    payload    JSONB NOT NULL DEFAULT '{}'::jsonb,
    run_at     TIMESTAMPTZ NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending'
               CHECK (status IN ('pending', 'running', 'done', 'failed', 'cancelled')),
    attempts   INT NOT NULL DEFAULT 0,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_scheduled_jobs_due ON scheduled_jobs(status, run_at) WHERE status = 'pending';

-- 9. 通知履歴
CREATE TABLE notification_logs (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id   UUID NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    user_id    UUID REFERENCES users(id) ON DELETE SET NULL,
    type       TEXT NOT NULL CHECK (type IN ('remind', 'summary', 'test')),
    message    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX idx_notification_logs_group_created ON notification_logs(group_id, created_at DESC);
```

---

## 6. ジョブスケジューラ設計（Render スリープ完全耐性）

インメモリタイマーを廃止し、**PostgreSQL の `scheduled_jobs` テーブル ＋ GitHub Actions Cron** で駆動します。

### 6.1 仕組み
1. **ジョブ登録（Upsert）**:
   - 課題作成・更新時: `dedupe_key = "task_remind:<taskID>:<interval>"` で `scheduled_jobs` に登録（全員完了・削除時は `DELETE`）。
   - グループ作成・設定更新時: `dedupe_key = "daily_summary:<groupID>:morning"` / `:evening` で次回実行時刻を登録（実行完了時に翌日分を自動再登録）。
   - LMS 自動同期: `dedupe_key = "lms_sync:all"` で 6 時間おきに自動再登録。
2. **定期実行（GitHub Actions Cron）**:
   - `.github/workflows/cron.yml` が 5 分おきに `POST https://<render-url>/api/internal/cron/tick` を呼び出す。
   - 認証には既存 `GOOGLE_CLIENT_SECRET` から導出した HMAC-SHA256 署名（または任意のヘッダシークレット）を検証し、第三者からの不正実行を防止する。
3. **二重実行防止 & リトライ**:
   - `SELECT ... FROM scheduled_jobs WHERE status = 'pending' AND run_at <= NOW() ORDER BY run_at LIMIT 20 FOR UPDATE SKIP LOCKED` で安全にジョブを取得。
   - 失敗時は `attempts` をインクリメントし、最大 3 回まで指数バックオフで再試行。
   - 期限切れセッション（`sessions.expires_at < NOW()`）の自動掃除も同時に実施。

---

## 7. バックエンド API 仕様（RESTful & 認証保護）

### 7.1 統一エラーレスポンス
```json
{
  "code": "FORBIDDEN",
  "message": "この操作はグループオーナーのみ実行できます"
}
```
使用ステータスコード: `200 OK`, `201 Created`, `204 No Content`, `400 Bad Request`, `401 Unauthorized`, `403 Forbidden`, `404 Not Found`, `409 Conflict`, `500 Internal Server Error`

### 7.2 エンドポイント一覧

#### ヘルスチェック・内部 Cron
| Method | Path | 認証 | 概要 |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | 不要 | 死活監視（DB Ping 結果も返却） |
| `POST` | `/api/internal/cron/tick` | Cron 署名 | 実行時刻に達した `scheduled_jobs` を処理＆期限切れセッション削除 |

#### 認証・自分の情報
| Method | Path | 認証 | 概要 |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/auth/google/login` | 不要 | Google OAuth 認可画面へリダイレクト |
| `GET` | `/api/auth/google/callback` | 不要 | OAuth コールバック → セッション Cookie 発行 → `/select-group` へリダイレクト |
| `POST` | `/api/auth/logout` | Cookie | 現セッションを DB から削除＆Cookie クリア |
| `GET` | `/api/me` | Cookie | ログイン中のユーザー情報（`id`, `name`, `email`, `push_subscription_count`） |

#### グループ管理
| Method | Path | 認証・権限 | 概要 |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/groups` | Cookie | 自分が所属するグループ一覧を取得 |
| `POST` | `/api/groups` | Cookie | グループ新規作成（自分が `owner` になり、朝夕サマリージョブを自動登録） |
| `POST` | `/api/groups/join` | Cookie | 招待コード（`invite_code`）でグループへ参加 |
| `GET` | `/api/groups/:groupId` | Member | グループ詳細・メンバー一覧取得（`line_channel_token` は返さず `has_line_config` のみ返却） |
| `PATCH` | `/api/groups/:groupId/settings` | Owner | グループ設定更新（LINE トークンは空文字以外が送られた時のみ上書き）＆サマリージョブ再予約 |
| `PUT` | `/api/groups/:groupId/owner` | Owner | オーナー権限譲渡（`group_members.role` と `groups.owner_id` をトランザクション更新） |
| `DELETE` | `/api/groups/:groupId/members/me` | Member | グループ退出（他メンバーがいる場合のオーナー退出は `409 Conflict`） |
| `DELETE` | `/api/groups/:groupId` | Owner | グループ完全削除（`ON DELETE CASCADE` で関連タスク・ジョブ・ログも一括削除） |
| `GET` | `/api/groups/:groupId/notifications` | Member | グループの通知履歴（最新 50 件、`limit` / `offset` 対応） |

#### 課題管理・LMS 同期
| Method | Path | 認証・権限 | 概要 |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/groups/:groupId/tasks` | Member | グループ内の課題一覧（メンバー別進捗含む） |
| `POST` | `/api/groups/:groupId/tasks` | Member | 手動課題作成＆リマインドジョブ登録 |
| `POST` | `/api/groups/:groupId/tasks/sync` | Member | 自分の Google Classroom から課題・提出状況を並列同期＆リマインド再計算 |
| `PUT` | `/api/tasks/:taskId` | Member / Creator / Owner | 課題更新（タイトル・期限・繰り返し変更は作成者またはオーナーのみ）。担当者 0 人で自動削除 |
| `PATCH` | `/api/tasks/:taskId/progress/toggle` | Member | 自分の完了状態を反転＆全員完了でリマインドジョブ削除／未完了復帰で再登録 |
| `DELETE` | `/api/tasks/:taskId` | Creator / Owner | 課題削除＆関連リマインドジョブ削除 |

#### 通知・Web Push
| Method | Path | 認証 | 概要 |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/notifications/vapid-public-key` | 不要 | VAPID 公開鍵を返却（フロントでのハードコードを廃止） |
| `POST` | `/api/notifications/subscriptions` | Cookie | 現端末の PushSubscription を `push_subscriptions` へ Upsert |
| `DELETE` | `/api/notifications/subscriptions` | Cookie | 指定 `endpoint` の購読情報を削除 |
| `POST` | `/api/notifications/test` | Cookie | 自分の全登録端末へ Gemini 生成文でテスト Web Push を送信し、成否件数を返却 |

---

## 8. ディレクトリ構成 & 実装ロードマップ

### 8.1 ディレクトリ構成

```text
uni-steps/
├── .github/workflows/
│   ├── backend.yml          # Go lint / vet / test / build
│   ├── frontend.yml         # ESLint / TypeScript / Vite build
│   └── cron.yml             # 5分おき定期ジョブ実行
├── docs/
│   └── redesign-spec.md     # 本設計書
├── backend/
│   ├── .env / .env.example  # 既存環境変数を維持
│   ├── cmd/server/main.go   # エントリーポイント
│   ├── migrations/          # SQL マイグレーションファイル (embed.FS)
│   ├── sql/                 # sqlc 用クエリ定義 & sqlc.yaml
│   └── internal/
│       ├── config/          # 環境変数読み込み・バリデーション
│       ├── domain/          # エンティティ・ドメインエラー
│       ├── db/              # sqlc 生成コード + pgxpool + マイグレータ
│       ├── gateway/         # Google Classroom / Gemini / LINE / WebPush
│       ├── service/         # Auth / Group / Task / Sync / Notification / JobRunner
│       └── http/            # Echo ルーター・ミドルウェア・ハンドラー・DTO
└── frontend/
    ├── vercel.json          # SPA リライト + /api/* リバースプロキシ
    ├── public/
    │   ├── manifest.json
    │   └── sw.js            # Service Worker (skipWaiting / push / notificationclick)
    └── src/
        ├── api/             # Axios クライアント (withCredentials: true) + API 関数群
        ├── types/           # バックエンド DTO に対応した型定義
        ├── hooks/           # 認証・Web Push・各画面ロジック
        ├── components/      # 再利用 UI コンポーネント
        └── pages/           # Login / SelectGroup / Dashboard
```

### 8.2 実装ステップ（Phase 分け）

1. **Phase 1: バックエンド基盤 & DB 構築**
   - `go.mod` 初期化、`config`・`pgxpool`・埋め込みマイグレーション・`sqlc`（または型安全リポジトリ層）・`/health`・Echo サーバー起動確認
2. **Phase 2: 認証・ユーザー・Web Push 基盤**
   - Google OAuth 2.0 + `sessions` HttpOnly Cookie 認証ミドルウェア
   - `push_subscriptions`（複数端末）＋ `webpush-go`（`mailto:` 修正済み）＋ テスト通知 API
3. **Phase 3: コアドメイン（グループ・課題・LMS 同期）**
   - グループ CRUD・権限譲渡・メンバー管理
   - 課題 CRUD・Google Classroom 並列同期・進捗トグル
4. **Phase 4: 永続ジョブスケジューラ & 外部連携**
   - `scheduled_jobs` + `POST /api/internal/cron/tick`（リマインド・朝夕サマリー・6時間自動同期）
   - Gemini (`google.golang.org/genai`) & LINE Messaging API v8 連携
   - `.github/workflows/cron.yml` / CI ワークフロー作成
5. **Phase 5: フロントエンド再構築 & 結合検証**
   - Vite + React 19 + TypeScript 初期化、Axios（`withCredentials: true`）、PWA / Service Worker
   - ログイン・グループ選択・ダッシュボード（課題・通知履歴・設定＋テスト通知）
   - 全機能のビルド・リント・動作確認
