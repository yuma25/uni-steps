import { useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { API_BASE_URL } from '../api/client';
import { useAuth } from '../hooks/useAuth';

export function LoginPage() {
  const { user, loading } = useAuth();
  const navigate = useNavigate();

  useEffect(() => {
    if (!loading && user) {
      navigate('/select-group', { replace: true });
    }
  }, [user, loading, navigate]);

  const handleGoogleLogin = () => {
    // OAuth の state Cookie と callback ドメインを一致させるため，本番は Render を直接開く
    const oauthBase = import.meta.env.PROD
      ? import.meta.env.VITE_API_BASE_URL || 'https://uni-steps.onrender.com'
      : API_BASE_URL;
    window.location.href = `${oauthBase}/api/auth/google/login`;
  };

  return (
    <div className="center-page">
      <div className="card" style={{ width: '100%', maxWidth: 360, padding: 28 }}>
        <h1 style={{ margin: '0 0 6px 0', fontSize: 18, fontWeight: 700, letterSpacing: '-0.02em' }}>
          Uni-Steps
        </h1>
        <p style={{ margin: '0 0 24px 0', fontSize: 13, color: 'var(--text-secondary)' }}>
          Google Classroom と手動の課題をカレンダーでまとめて管理します。
        </p>

        <button
          type="button"
          className="btn btn-primary"
          onClick={handleGoogleLogin}
          style={{ width: '100%', height: 38 }}
        >
          Google アカウントでログイン
        </button>
      </div>
    </div>
  );
}
