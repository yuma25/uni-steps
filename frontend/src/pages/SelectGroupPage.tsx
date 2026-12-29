import { useEffect, useState, type FormEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowRight, LogOut, Plus, Users } from 'lucide-react';
import { groupApi } from '../api/endpoints';
import { extractErrorMessage } from '../api/client';
import { useAuth } from '../hooks/useAuth';
import type { Group } from '../types/models';

export function SelectGroupPage() {
  const { user, loading: authLoading, logout } = useAuth();
  const navigate = useNavigate();

  const [groups, setGroups] = useState<Group[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [newGroupName, setNewGroupName] = useState('');
  const [inviteCode, setInviteCode] = useState('');
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!authLoading && !user) {
      navigate('/login', { replace: true });
      return;
    }
    if (!user) return;

    const load = async () => {
      try {
        const list = await groupApi.listMine();
        setGroups(list);
      } catch (err) {
        setError(extractErrorMessage(err, 'グループ一覧の取得に失敗しました'));
      } finally {
        setLoading(false);
      }
    };
    void load();
  }, [user, authLoading, navigate]);

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault();
    if (!newGroupName.trim()) return;
    setSubmitting(true);
    setError(null);
    try {
      const created = await groupApi.create(newGroupName.trim());
      navigate(`/dashboard?group_id=${created.id}`);
    } catch (err) {
      setError(extractErrorMessage(err, 'グループ作成に失敗しました'));
    } finally {
      setSubmitting(false);
    }
  };

  const handleJoin = async (e: FormEvent) => {
    e.preventDefault();
    if (!inviteCode.trim()) return;
    setSubmitting(true);
    setError(null);
    try {
      const joined = await groupApi.join(inviteCode.trim());
      navigate(`/dashboard?group_id=${joined.id}`);
    } catch (err) {
      setError(extractErrorMessage(err, '招待コードでの参加に失敗しました'));
    } finally {
      setSubmitting(false);
    }
  };

  const handleLogout = async () => {
    await logout();
    navigate('/login', { replace: true });
  };

  if (authLoading || loading) {
    return (
      <div className="center-page">
        <span style={{ color: 'var(--text-muted)', fontSize: 13 }}>読み込み中...</span>
      </div>
    );
  }

  return (
    <div>
      <header className="topbar">
        <div className="topbar-inner">
          <span className="brand">Uni-Steps</span>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <span style={{ fontSize: 13, color: 'var(--text-secondary)' }}>{user?.name}</span>
            <button type="button" className="btn btn-sm" onClick={handleLogout}>
              <LogOut size={13} />
              ログアウト
            </button>
          </div>
        </div>
      </header>

      <main className="main-container" style={{ maxWidth: 680 }}>
        <h1 style={{ margin: '0 0 16px 0', fontSize: 18, fontWeight: 700 }}>グループを選択</h1>

        {error && (
          <div className="notice-bar error">
            <span>{error}</span>
          </div>
        )}

        <section className="card" style={{ marginBottom: 16 }}>
          <h2 style={{ margin: '0 0 12px 0', fontSize: 13, fontWeight: 700, color: 'var(--text-secondary)' }}>
            参加中のグループ（{groups.length}）
          </h2>

          {groups.length === 0 ? (
            <p style={{ margin: 0, fontSize: 13, color: 'var(--text-muted)' }}>
              まだグループに参加していません。下から作成するか、招待コードで参加してください。
            </p>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {groups.map((g) => (
                <button
                  key={g.id}
                  type="button"
                  onClick={() => navigate(`/dashboard?group_id=${g.id}`)}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    padding: '10px 12px',
                    borderRadius: 'var(--radius-sm)',
                    border: '1px solid var(--border)',
                    background: 'var(--surface)',
                    textAlign: 'left',
                  }}
                >
                  <div>
                    <div style={{ fontWeight: 600, fontSize: 14 }}>{g.name}</div>
                    <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
                      <Users size={11} style={{ verticalAlign: 'middle', marginRight: 4 }} />
                      {g.members.length} 名
                    </div>
                  </div>
                  <ArrowRight size={15} color="var(--text-muted)" />
                </button>
              ))}
            </div>
          )}
        </section>

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: 16 }}>
          <form className="card" onSubmit={handleCreate} style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <h2 style={{ margin: 0, fontSize: 14, fontWeight: 700 }}>新しいグループを作成</h2>
            <input
              className="input"
              required
              value={newGroupName}
              onChange={(e) => setNewGroupName(e.target.value)}
              placeholder="例: 情報工学 3年"
            />
            <button type="submit" className="btn btn-primary" disabled={submitting}>
              <Plus size={14} />
              作成する
            </button>
          </form>

          <form className="card" onSubmit={handleJoin} style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            <h2 style={{ margin: 0, fontSize: 14, fontWeight: 700 }}>招待コードで参加</h2>
            <input
              className="input tabular"
              required
              value={inviteCode}
              onChange={(e) => setInviteCode(e.target.value)}
              placeholder="8桁の招待コード"
            />
            <button type="submit" className="btn" disabled={submitting}>
              参加する
            </button>
          </form>
        </div>
      </main>
    </div>
  );
}
