import axios from 'axios';

// ローカル開発時は Vite プロキシ，本番は Vercel Rewrites (/api/* -> Render) により
// 常に同一オリジン (/api/...) で通信し，ファーストパーティ HttpOnly Cookie を確実に動作させる．
export const API_BASE_URL = '';

export const apiClient = axios.create({
  baseURL: API_BASE_URL,
  withCredentials: true,
  headers: {
    'Content-Type': 'application/json',
  },
});

export function extractErrorMessage(err: unknown, fallback = '処理に失敗しました'): string {
  if (axios.isAxiosError(err)) {
    const data = err.response?.data as { message?: string; error?: string } | undefined;
    if (data?.message) return data.message;
    if (data?.error) return data.error;
  }
  if (err instanceof Error && err.message) {
    return err.message;
  }
  return fallback;
}
