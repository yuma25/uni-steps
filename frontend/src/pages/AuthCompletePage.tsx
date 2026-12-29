import { useEffect, useRef } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { authApi } from '../api/endpoints';
import { useAuth } from '../hooks/useAuth';

export function AuthCompletePage() {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const { refreshUser } = useAuth();
  const handledRef = useRef(false);

  useEffect(() => {
    if (handledRef.current) return;
    handledRef.current = true;

    const code = searchParams.get('code');
    if (!code) {
      navigate('/login', { replace: true });
      return;
    }

    authApi
      .exchangeSession(code)
      .then(() => refreshUser())
      .then(() => navigate('/select-group', { replace: true }))
      .catch(() => navigate('/login', { replace: true }));
  }, [searchParams, navigate, refreshUser]);

  return (
    <div className="center-page">
      <span style={{ color: 'var(--text-muted)', fontSize: 13 }}>ログイン処理中...</span>
    </div>
  );
}
