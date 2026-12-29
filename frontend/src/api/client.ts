import axios from 'axios';

// ローカル開発時は Vite プロキシ (/api -> localhost:8080) を使用し，
// 本番ビルド時は VITE_API_BASE_URL（未指定時は Render 本番 URL）を使用する．
export const API_BASE_URL =
  import.meta.env.VITE_API_BASE_URL ||
  (import.meta.env.PROD ? 'https://uni-steps.onrender.com' : '');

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
