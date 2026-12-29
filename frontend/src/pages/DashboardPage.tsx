import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { format, isPast } from 'date-fns';
import {
  Bell,
  Calendar as CalendarIcon,
  Check,
  CheckSquare,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Copy,
  ExternalLink,
  FolderOpen,
  List,
  LogOut,
  Pencil,
  Plus,
  RefreshCw,
  Settings,
  Square,
  Trash2,
} from 'lucide-react';
import { groupApi, postApi, taskApi } from '../api/endpoints';
import { extractErrorMessage } from '../api/client';
import { useAuth } from '../hooks/useAuth';
import { useWebPush } from '../hooks/useWebPush';
import { CalendarView } from '../components/CalendarView';
import { SharedDriveView } from '../components/SharedDriveView';
import { TaskModal, type TaskFormValues } from '../components/TaskModal';
import type { Group, GroupPost, NotificationLog, Task } from '../types/models';

type TabKey = 'calendar' | 'list' | 'drive' | 'logs' | 'settings';

export function DashboardPage() {
  const [searchParams] = useSearchParams();
  const groupId = searchParams.get('group_id') || '';
  const navigate = useNavigate();
  const { user, loading: authLoading, refreshUser, logout } = useAuth();

  const [activeTab, setActiveTab] = useState<TabKey>('calendar');
  const [group, setGroup] = useState<Group | null>(null);
  const [tasks, setTasks] = useState<Task[]>([]);
  const [posts, setPosts] = useState<GroupPost[]>([]);
  const [logs, setLogs] = useState<NotificationLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState<{ text: string; isError?: boolean } | null>(null);

  // Calendar states
  const [currentMonth, setCurrentMonth] = useState(() => new Date());
  const [selectedDate, setSelectedDate] = useState(() => new Date());
  const [onlyMyTasks, setOnlyMyTasks] = useState(false);
  const [showFinished, setShowFinished] = useState(false);

  // Modal states
  const [modalOpen, setModalOpen] = useState(false);
  const [editingTask, setEditingTask] = useState<Task | null>(null);
  const [defaultModalDate, setDefaultModalDate] = useState<Date | null>(null);

  // Settings form
  const [settingsName, setSettingsName] = useState('');
  const [settingsIntervals, setSettingsIntervals] = useState('1440, 180, 60');
  const [settingsChar, setSettingsChar] = useState('default');
  const [settingsMorning, setSettingsMorning] = useState('07:00');
  const [settingsEvening, setSettingsEvening] = useState('22:00');
  const [settingsLineToken, setSettingsLineToken] = useState('');
  const [settingsLineGroupId, setSettingsLineGroupId] = useState('');
  const [settingsDriveUrl, setSettingsDriveUrl] = useState('');
  const [settingsTestMsg, setSettingsTestMsg] = useState('');
  const [settingsSaved, setSettingsSaved] = useState(false);
  const [copiedCode, setCopiedCode] = useState(false);

  const webPush = useWebPush(() => {
    void refreshUser();
  });

  const showNotice = useCallback((text: string, isError = false) => {
    setNotice({ text, isError });
  }, []);

  const fetchAll = useCallback(async () => {
    if (!groupId) return;
    try {
      const [g, t, l, p] = await Promise.all([
        groupApi.get(groupId),
        taskApi.list(groupId),
        groupApi.getNotifications(groupId),
        postApi.list(groupId).catch(() => [] as GroupPost[]),
      ]);
      setGroup(g);
      setTasks(t);
      setLogs(l);
      setPosts(p);
      setSettingsName(g.name);
      setSettingsIntervals(g.remind_intervals.join(', '));
      setSettingsChar(g.ai_character);
      setSettingsMorning(g.summary_morning_time);
      setSettingsEvening(g.summary_evening_time);
      setSettingsLineGroupId(g.line_group_id || '');
      setSettingsDriveUrl(g.shared_drive_url || '');
      setSettingsTestMsg(g.test_notification_message || '');
      setSettingsLineToken(g.line_channel_token || '');
    } catch (err) {
      showNotice(extractErrorMessage(err, 'データの読み込みに失敗しました'), true);
    } finally {
      setLoading(false);
    }
  }, [groupId, showNotice]);

  useEffect(() => {
    if (!authLoading && !user) {
      navigate('/login', { replace: true });
      return;
    }
    if (!groupId) {
      navigate('/select-group', { replace: true });
      return;
    }
    if (!user) return;

    let active = true;
    Promise.all([
      groupApi.get(groupId),
      taskApi.list(groupId),
      groupApi.getNotifications(groupId),
      postApi.list(groupId).catch(() => [] as GroupPost[]),
    ])
      .then(([g, t, l, p]) => {
        if (!active) return;
        setGroup(g);
        setTasks(t);
        setLogs(l);
        setPosts(p);
        setSettingsName(g.name);
        setSettingsIntervals(g.remind_intervals.join(', '));
        setSettingsChar(g.ai_character);
        setSettingsMorning(g.summary_morning_time);
        setSettingsEvening(g.summary_evening_time);
        setSettingsLineGroupId(g.line_group_id || '');
        setSettingsDriveUrl(g.shared_drive_url || '');
        setSettingsTestMsg(g.test_notification_message || '');
        setSettingsLineToken(g.line_channel_token || '');
      })
      .catch((err) => {
        if (active) {
          showNotice(extractErrorMessage(err, 'データの読み込みに失敗しました'), true);
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });

    return () => {
      active = false;
    };
  }, [authLoading, user, groupId, navigate, showNotice]);

  const isOwner = useMemo(() => {
    if (!group || !user) return false;
    return group.members.some((m) => m.user_id === user.id && m.role === 'owner');
  }, [group, user]);

  const handleSync = async () => {
    if (!groupId || syncing) return;
    setSyncing(true);
    setNotice(null);
    try {
      const res = await taskApi.syncGroup(groupId);
      setTasks(res.tasks);
      const updatedGroup = await groupApi.get(groupId);
      setGroup(updatedGroup);
      const failNote =
        res.failed_members.length > 0
          ? `（未同期メンバー: ${res.failed_members.join(', ')}）`
          : '';
      showNotice(
        `グループ ${res.synced_members} 名の Classroom を同期しました（${res.synced_task_count} 件）${failNote}`
      );
    } catch (err) {
      showNotice(extractErrorMessage(err, 'Google Classroom との同期に失敗しました'), true);
    } finally {
      setSyncing(false);
    }
  };

  const handleToggleProgress = async (task: Task) => {
    if (!user) return;
    try {
      const res = await taskApi.toggleProgress(task.id);
      setTasks((prev) =>
        prev.map((t) => {
          if (t.id !== task.id) return t;
          const exists = t.progresses.some((p) => p.user_id === user.id);
          const nextProgs = exists
            ? t.progresses.map((p) =>
                p.user_id === user.id ? { ...p, is_completed: res.is_completed } : p
              )
            : [
                ...t.progresses,
                {
                  user_id: user.id,
                  user_name: user.name,
                  avatar_url: user.avatar_url,
                  is_completed: res.is_completed,
                  updated_at: new Date().toISOString(),
                },
              ];
          return { ...t, progresses: nextProgs };
        })
      );
    } catch (err) {
      showNotice(extractErrorMessage(err, '完了状態の更新に失敗しました'), true);
    }
  };

  const handleSaveTask = async (values: TaskFormValues) => {
    if (!groupId) return;
    setSaving(true);
    try {
      if (editingTask) {
        const res = await taskApi.update(editingTask.id, values);
        if ('deleted' in res) {
          setTasks((prev) => prev.filter((t) => t.id !== editingTask.id));
          showNotice('担当者が 0 人になったため課題を自動削除しました');
        } else {
          setTasks((prev) => prev.map((t) => (t.id === res.id ? res : t)));
          showNotice('課題を更新しました');
        }
      } else {
        const created = await taskApi.create(groupId, values);
        setTasks((prev) => [...prev, created]);
        showNotice('課題を追加しました');
      }
      setModalOpen(false);
      setEditingTask(null);
    } catch (err) {
      showNotice(extractErrorMessage(err, '課題の保存に失敗しました'), true);
    } finally {
      setSaving(false);
    }
  };

  const handleDeleteTask = async (task: Task) => {
    if (!window.confirm(`課題「${task.title}」を削除しますか？`)) return;
    try {
      await taskApi.remove(task.id);
      setTasks((prev) => prev.filter((t) => t.id !== task.id));
      showNotice('課題を削除しました');
    } catch (err) {
      showNotice(extractErrorMessage(err, '課題の削除に失敗しました'), true);
    }
  };

  const handleSaveSettings = async (e: FormEvent) => {
    e.preventDefault();
    if (!groupId) return;
    const intervals = settingsIntervals
      .split(',')
      .map((s) => parseInt(s.trim(), 10))
      .filter((n) => !Number.isNaN(n) && n > 0);

    setSaving(true);
    try {
      const updated = await groupApi.updateSettings(groupId, {
        name: settingsName,
        remind_intervals: intervals.length > 0 ? intervals : [1440, 180, 60],
        ai_character: settingsChar,
        line_channel_token: settingsLineToken || undefined,
        line_group_id: settingsLineGroupId || undefined,
        shared_drive_url: settingsDriveUrl,
        test_notification_message: settingsTestMsg,
        summary_morning_time: settingsMorning,
        summary_evening_time: settingsEvening,
      });
      setGroup(updated);
      setSettingsLineToken(updated.line_channel_token || '');
      setSettingsSaved(true);
      setTimeout(() => setSettingsSaved(false), 2500);
      showNotice('グループ設定を保存しました');
    } catch (err) {
      showNotice(extractErrorMessage(err, '設定の保存に失敗しました'), true);
    } finally {
      setSaving(false);
    }
  };

  const handleTransferOwner = async (newOwnerId: string, memberName: string) => {
    if (!groupId) return;
    if (!window.confirm(`${memberName} さんにオーナー権限を譲渡しますか？`)) return;
    try {
      await groupApi.transferOwnership(groupId, newOwnerId);
      await fetchAll();
      showNotice('オーナー権限を譲渡しました');
    } catch (err) {
      showNotice(extractErrorMessage(err, '権限譲渡に失敗しました'), true);
    }
  };

  const handleLeaveGroup = async () => {
    if (!groupId) return;
    if (!window.confirm('このグループから退出しますか？')) return;
    try {
      await groupApi.leave(groupId);
      navigate('/select-group', { replace: true });
    } catch (err) {
      showNotice(extractErrorMessage(err, '退出に失敗しました'), true);
    }
  };

  const handleDeleteGroup = async () => {
    if (!groupId || !group) return;
    if (!window.confirm(`グループ「${group.name}」と全課題を完全に削除しますか？`)) return;
    try {
      await groupApi.remove(groupId);
      navigate('/select-group', { replace: true });
    } catch (err) {
      showNotice(extractErrorMessage(err, 'グループ削除に失敗しました'), true);
    }
  };

  const handleCreatePost = async (payload: {
    subject: string;
    title: string;
    body: string;
    is_pinned: boolean;
  }) => {
    if (!groupId) return;
    setSaving(true);
    try {
      await postApi.create(groupId, payload);
      const updated = await postApi.list(groupId);
      setPosts(updated);
      showNotice('掲示板に投稿しました');
    } catch (err) {
      showNotice(extractErrorMessage(err, '投稿に失敗しました'), true);
    } finally {
      setSaving(false);
    }
  };

  const handleTogglePin = async (post: GroupPost) => {
    if (!groupId) return;
    try {
      await postApi.togglePin(post.id);
      const updated = await postApi.list(groupId);
      setPosts(updated);
    } catch (err) {
      showNotice(extractErrorMessage(err, 'ピン留めの変更に失敗しました'), true);
    }
  };

  const handleDeletePost = async (post: GroupPost) => {
    if (!window.confirm(`投稿「${post.title}」を削除しますか？`)) return;
    try {
      await postApi.remove(post.id);
      setPosts((prev) => prev.filter((item) => item.id !== post.id));
      showNotice('投稿を削除しました');
    } catch (err) {
      showNotice(extractErrorMessage(err, '削除に失敗しました'), true);
    }
  };

  const handleAddComment = async (postId: string, commentBody: string) => {
    setSaving(true);
    try {
      const created = await postApi.addComment(postId, commentBody);
      setPosts((prev) =>
        prev.map((p) =>
          p.id === postId ? { ...p, comments: [...(p.comments || []), created] } : p
        )
      );
    } catch (err) {
      showNotice(extractErrorMessage(err, 'コメントの投稿に失敗しました'), true);
    } finally {
      setSaving(false);
    }
  };

  const handleDeleteComment = async (postId: string, commentId: string) => {
    try {
      await postApi.deleteComment(commentId);
      setPosts((prev) =>
        prev.map((p) =>
          p.id === postId
            ? { ...p, comments: (p.comments || []).filter((c) => c.id !== commentId) }
            : p
        )
      );
    } catch (err) {
      showNotice(extractErrorMessage(err, 'コメントの削除に失敗しました'), true);
    }
  };

  const subjectSuggestions = useMemo(() => {
    const set = new Set<string>();
    for (const t of tasks) {
      if (t.subject) set.add(t.subject);
    }
    for (const p of posts) {
      if (p.subject) set.add(p.subject);
    }
    return Array.from(set).sort();
  }, [tasks, posts]);

  const { activeTasks, finishedTasks } = useMemo(() => {
    if (!user) return { activeTasks: [] as Task[], finishedTasks: [] as Task[] };
    const active: Task[] = [];
    const finished: Task[] = [];

    for (const t of tasks) {
      const isMine = t.progresses.some((p) => p.user_id === user.id);
      if (onlyMyTasks && !isMine) continue;
      const done = t.progresses.some((p) => p.user_id === user.id && p.is_completed);
      const isExpired = !!t.deadline && isPast(new Date(t.deadline));
      if (done || isExpired) {
        finished.push(t);
      } else {
        active.push(t);
      }
    }

    // 進行中: 締切が近い（直近の）ものを上に，締切未定をその下に並べる
    active.sort((a, b) => {
      const aTime = a.deadline ? new Date(a.deadline).getTime() : Number.MAX_SAFE_INTEGER;
      const bTime = b.deadline ? new Date(b.deadline).getTime() : Number.MAX_SAFE_INTEGER;
      return aTime - bTime;
    });

    // 終了・完了済み: 新しいものを上，古い課題を下に並べる（締切降順）
    finished.sort((a, b) => {
      const aTime = a.deadline ? new Date(a.deadline).getTime() : new Date(a.updated_at).getTime();
      const bTime = b.deadline ? new Date(b.deadline).getTime() : new Date(b.updated_at).getTime();
      return bTime - aTime;
    });

    return { activeTasks: active, finishedTasks: finished };
  }, [tasks, user, onlyMyTasks]);

  if (authLoading || loading) {
    return (
      <div className="center-page">
        <span style={{ color: 'var(--text-muted)', fontSize: 13 }}>読み込み中...</span>
      </div>
    );
  }

  if (!user) return null;

  if (!group) {
    return (
      <div className="center-page">
        <div className="card" style={{ maxWidth: 400, width: '100%', display: 'flex', flexDirection: 'column', gap: 12 }}>
          <h2 style={{ margin: 0, fontSize: 15, fontWeight: 700 }}>グループを読み込めませんでした</h2>
          {notice && <p style={{ margin: 0, fontSize: 13, color: 'var(--red)' }}>{notice.text}</p>}
          <div style={{ display: 'flex', gap: 8 }}>
            <button type="button" className="btn btn-primary" onClick={() => void fetchAll()}>
              再読み込み
            </button>
            <button type="button" className="btn" onClick={() => navigate('/select-group')}>
              グループ選択に戻る
            </button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div>
      {/* 上部バー */}
      <header className="topbar">
        <div className="topbar-inner">
          <div className="topbar-left">
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => navigate('/select-group')}
              style={{ padding: '0 6px' }}
              aria-label="グループ一覧へ戻る"
            >
              <ChevronLeft size={16} />
            </button>
            <span className="brand" style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
              {group.name}
            </span>
            {group.last_synced_at && (
              <span
                className="tabular hide-mobile"
                style={{ fontSize: 11, color: 'var(--text-muted)', whiteSpace: 'nowrap' }}
              >
                最終同期: {format(new Date(group.last_synced_at), 'M/d HH:mm')}
              </span>
            )}
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexShrink: 0 }}>
            <button type="button" className="btn btn-sm" onClick={handleSync} disabled={syncing}>
              <RefreshCw size={13} />
              <span>{syncing ? '同期中' : '同期'}</span>
            </button>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={async () => {
                await logout();
                navigate('/login', { replace: true });
              }}
              aria-label="ログアウト"
            >
              <LogOut size={14} />
            </button>
          </div>
        </div>
      </header>

      {/* ナビゲーションタブ */}
      <nav className="nav-tabs">
        <div className="nav-tabs-inner">
          <button
            type="button"
            className={`nav-tab ${activeTab === 'calendar' ? 'active' : ''}`}
            onClick={() => setActiveTab('calendar')}
          >
            <CalendarIcon size={14} />
            カレンダー
          </button>
          <button
            type="button"
            className={`nav-tab ${activeTab === 'list' ? 'active' : ''}`}
            onClick={() => setActiveTab('list')}
          >
            <List size={14} />
            課題一覧 ({tasks.length})
          </button>
          <button
            type="button"
            className={`nav-tab ${activeTab === 'drive' ? 'active' : ''}`}
            onClick={() => setActiveTab('drive')}
          >
            <FolderOpen size={14} />
            掲示板・ドライブ ({posts.length})
          </button>
          <button
            type="button"
            className={`nav-tab ${activeTab === 'logs' ? 'active' : ''}`}
            onClick={() => setActiveTab('logs')}
          >
            <Bell size={14} />
            通知履歴
          </button>
          <button
            type="button"
            className={`nav-tab ${activeTab === 'settings' ? 'active' : ''}`}
            onClick={() => setActiveTab('settings')}
          >
            <Settings size={14} />
            設定
          </button>
        </div>
      </nav>

      {/* メインエリア */}
      <main className="main-container">
        {notice && (
          <div className={`notice-bar ${notice.isError ? 'error' : ''}`}>
            <span>{notice.text}</span>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => setNotice(null)}
              style={{ height: 22 }}
            >
              閉じる
            </button>
          </div>
        )}

        {activeTab === 'calendar' && (
          <CalendarView
            currentMonth={currentMonth}
            selectedDate={selectedDate}
            tasks={tasks}
            currentUserId={user.id}
            isOwner={isOwner}
            onChangeMonth={setCurrentMonth}
            onSelectDate={setSelectedDate}
            onAddTaskForDate={(date) => {
              setEditingTask(null);
              setDefaultModalDate(date);
              setModalOpen(true);
            }}
            onEditTask={(task) => {
              setEditingTask(task);
              setDefaultModalDate(null);
              setModalOpen(true);
            }}
            onDeleteTask={handleDeleteTask}
            onToggleProgress={handleToggleProgress}
          />
        )}

        {activeTab === 'list' && (
          <section style={{ display: 'flex', flexDirection: 'column', gap: 18 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
              <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 13 }}>
                <input
                  type="checkbox"
                  checked={onlyMyTasks}
                  onChange={(e) => setOnlyMyTasks(e.target.checked)}
                />
                自分の課題のみ表示
              </label>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                onClick={() => {
                  setEditingTask(null);
                  setDefaultModalDate(new Date());
                  setModalOpen(true);
                }}
              >
                <Plus size={14} />
                課題を追加
              </button>
            </div>

            {/* 進行中の課題セクション */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              <h2 style={{ margin: 0, fontSize: 13, fontWeight: 700, color: 'var(--text)' }}>
                進行中の課題（{activeTasks.length}）
              </h2>
              {activeTasks.length === 0 ? (
                <div className="card" style={{ color: 'var(--text-muted)', fontSize: 13 }}>
                  進行中の課題はありません。
                </div>
              ) : (
                activeTasks.map((t) => {
                  const completedCount = t.progresses.filter((p) => p.is_completed).length;
                  const canDelete = t.source === 'manual' && (isOwner || t.creator_id === user.id);
                  return (
                    <div key={t.id} className="task-item">
                      <div className="task-item-top">
                        <div style={{ display: 'flex', alignItems: 'flex-start', gap: 8 }}>
                          <button
                            type="button"
                            className="btn-ghost"
                            disabled={t.source === 'google_classroom'}
                            onClick={() => handleToggleProgress(t)}
                            title={
                              t.source === 'google_classroom'
                                ? 'Classroom 課題は Classroom 上で提出後に同期すると自動で完了になります'
                                : '完了状態を切り替え'
                            }
                            style={{
                              border: 'none',
                              padding: 2,
                              color: 'var(--text-muted)',
                              opacity: t.source === 'google_classroom' ? 0.45 : 1,
                              cursor: t.source === 'google_classroom' ? 'not-allowed' : 'pointer',
                            }}
                          >
                            <Square size={17} />
                          </button>
                          <div>
                            <div style={{ fontWeight: 600 }}>{t.title}</div>
                            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 4 }}>
                              <span className="badge badge-blue">進行中</span>
                              {t.subject && <span className="badge">{t.subject}</span>}
                              <span className="badge">
                                {t.source === 'google_classroom' ? 'Classroom' : '手動'}
                              </span>
                              <span className="badge tabular">
                                {t.deadline ? format(new Date(t.deadline), 'yyyy/M/d HH:mm') : '締切未定'}
                              </span>
                              <span className="badge tabular">
                                {completedCount}/{t.progresses.length} 名完了
                              </span>
                            </div>
                          </div>
                        </div>

                        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                          {t.link_url && (
                            <a
                              href={t.link_url}
                              target="_blank"
                              rel="noopener noreferrer"
                              className="btn btn-sm"
                              style={{ textDecoration: 'none' }}
                            >
                              開く
                              <ExternalLink size={12} />
                            </a>
                          )}
                          <button
                            type="button"
                            className="btn btn-ghost btn-sm"
                            onClick={() => {
                              setEditingTask(t);
                              setModalOpen(true);
                            }}
                          >
                            <Pencil size={13} />
                          </button>
                          {canDelete && (
                            <button
                              type="button"
                              className="btn btn-ghost btn-sm"
                              style={{ color: 'var(--red)' }}
                              onClick={() => handleDeleteTask(t)}
                            >
                              <Trash2 size={13} />
                            </button>
                          )}
                        </div>
                      </div>
                    </div>
                  );
                })
              )}
            </div>

            {/* 終わった課題セクション（通常時は閉じていてクリックで開閉・古い課題ほど下） */}
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              <button
                  type="button"
                  onClick={() => setShowFinished((prev) => !prev)}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    width: '100%',
                    padding: '10px 12px',
                    borderRadius: 'var(--radius-sm)',
                    border: '1px solid var(--border)',
                    background: 'var(--surface)',
                    color: 'var(--text-secondary)',
                    fontSize: 13,
                    fontWeight: 600,
                    textAlign: 'left',
                  }}
                >
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    {showFinished ? <ChevronDown size={15} /> : <ChevronRight size={15} />}
                    完了・終了した課題（{finishedTasks.length}）
                  </span>
                  <span style={{ fontSize: 12, fontWeight: 400, color: 'var(--text-muted)' }}>
                    {showFinished ? '閉じる' : '開く'}
                  </span>
                </button>
                {showFinished && (
                  finishedTasks.length === 0 ? (
                    <div className="card" style={{ color: 'var(--text-muted)', fontSize: 13 }}>
                      完了・終了した課題はありません。
                    </div>
                  ) : (
                    finishedTasks.map((t) => {
                    const done = t.progresses.some((p) => p.user_id === user.id && p.is_completed);
                    const overdue = !!t.deadline && !done && isPast(new Date(t.deadline));
                    const completedCount = t.progresses.filter((p) => p.is_completed).length;
                    const canDelete = t.source === 'manual' && (isOwner || t.creator_id === user.id);

                    return (
                      <div
                        key={t.id}
                        className="task-item"
                        style={{
                          opacity: done ? 0.72 : 0.9,
                          background: 'var(--surface-subtle)',
                        }}
                      >
                        <div className="task-item-top">
                          <div style={{ display: 'flex', alignItems: 'flex-start', gap: 8 }}>
                            <button
                              type="button"
                              className="btn-ghost"
                              disabled={t.source === 'google_classroom'}
                              onClick={() => handleToggleProgress(t)}
                              title={
                                t.source === 'google_classroom'
                                  ? 'Classroom 課題は Classroom 上で提出後に同期すると自動で完了になります'
                                  : '完了状態を切り替え'
                              }
                              style={{
                                border: 'none',
                                padding: 2,
                                color: done ? 'var(--green)' : 'var(--text-muted)',
                                opacity: t.source === 'google_classroom' ? 0.45 : 1,
                                cursor: t.source === 'google_classroom' ? 'not-allowed' : 'pointer',
                              }}
                            >
                              {done ? <CheckSquare size={17} /> : <Square size={17} />}
                            </button>
                            <div>
                              <div
                                style={{
                                  fontWeight: 600,
                                  textDecoration: done ? 'line-through' : 'none',
                                  color: done ? 'var(--text-muted)' : 'var(--text)',
                                }}
                              >
                                {t.title}
                              </div>
                              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 4 }}>
                                <span className={`badge ${done ? 'badge-green' : 'badge-red'}`}>
                                  {done ? '完了' : overdue ? '期限切れ' : '終了'}
                                </span>
                                {t.subject && <span className="badge">{t.subject}</span>}
                                <span className="badge">
                                  {t.source === 'google_classroom' ? 'Classroom' : '手動'}
                                </span>
                                <span className={`badge tabular ${overdue ? 'badge-red' : ''}`}>
                                  {t.deadline ? format(new Date(t.deadline), 'yyyy/M/d HH:mm') : '締切未定'}
                                </span>
                                <span className="badge tabular">
                                  {completedCount}/{t.progresses.length} 名完了
                                </span>
                              </div>
                            </div>
                          </div>

                          <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                            {t.link_url && (
                              <a
                                href={t.link_url}
                                target="_blank"
                                rel="noopener noreferrer"
                                className="btn btn-sm"
                                style={{ textDecoration: 'none' }}
                              >
                                開く
                                <ExternalLink size={12} />
                              </a>
                            )}
                            <button
                              type="button"
                              className="btn btn-ghost btn-sm"
                              onClick={() => {
                                setEditingTask(t);
                                setModalOpen(true);
                              }}
                            >
                              <Pencil size={13} />
                            </button>
                            {canDelete && (
                              <button
                                type="button"
                                className="btn btn-ghost btn-sm"
                                style={{ color: 'var(--red)' }}
                                onClick={() => handleDeleteTask(t)}
                              >
                                <Trash2 size={13} />
                              </button>
                            )}
                          </div>
                        </div>
                      </div>
                    );
                  })
                  )
                )}
            </div>
          </section>
        )}

        {activeTab === 'drive' && (
          <SharedDriveView
            groupId={group.id}
            sharedDriveUrl={group.shared_drive_url}
            posts={posts}
            subjectSuggestions={subjectSuggestions}
            currentUserId={user.id}
            isOwner={isOwner}
            saving={saving}
            onGoToSettings={() => setActiveTab('settings')}
            onCreatePost={handleCreatePost}
            onTogglePin={handleTogglePin}
            onDeletePost={handleDeletePost}
            onAddComment={handleAddComment}
            onDeleteComment={handleDeleteComment}
          />
        )}

        {activeTab === 'logs' && (
          <section className="card" style={{ maxWidth: 760 }}>
            <h2 style={{ margin: '0 0 12px 0', fontSize: 15, fontWeight: 700 }}>通知履歴</h2>
            {logs.length === 0 ? (
              <p style={{ margin: 0, fontSize: 13, color: 'var(--text-muted)' }}>
                まだ通知履歴はありません。
              </p>
            ) : (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                {logs.map((l) => (
                  <div
                    key={l.id}
                    style={{
                      borderBottom: '1px solid var(--border)',
                      paddingBottom: 10,
                    }}
                  >
                    <div style={{ display: 'flex', gap: 8, alignItems: 'center', marginBottom: 4 }}>
                      <span className="badge">{l.type}</span>
                      <span className="tabular" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                        {format(new Date(l.created_at), 'yyyy/M/d HH:mm')}
                      </span>
                    </div>
                    <p style={{ margin: 0, fontSize: 13, whiteSpace: 'pre-wrap' }}>{l.message}</p>
                  </div>
                ))}
              </div>
            )}
          </section>
        )}

        {activeTab === 'settings' && (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 16, maxWidth: 640 }}>
            {/* Web Push 通知設定 */}
            <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              <h2 style={{ margin: 0, fontSize: 15, fontWeight: 700 }}>プッシュ通知</h2>
              <p style={{ margin: 0, fontSize: 12, color: 'var(--text-secondary)' }}>
                ブラウザ権限: <strong>{webPush.permission}</strong> ／ 登録済み端末数:{' '}
                <strong className="tabular">{user.push_subscription_count}</strong> 台
              </p>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 8 }}>
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={webPush.busy}
                  onClick={async () => {
                    const res = await webPush.enableNotifications();
                    showNotice(res.message, !res.ok);
                  }}
                >
                  <Bell size={14} />
                  {user.push_subscription_count > 0 ? 'この端末を再登録' : '通知を有効にする'}
                </button>
                <button
                  type="button"
                  className="btn"
                  disabled={webPush.busy || user.push_subscription_count === 0}
                  onClick={async () => {
                    const res = await webPush.sendTestNotification(group.id, group.ai_character);
                    showNotice(res.message, !res.ok);
                  }}
                >
                  テスト通知を送信
                </button>
                <button
                  type="button"
                  className="btn btn-danger"
                  disabled={webPush.busy}
                  onClick={async () => {
                    const res = await webPush.disableNotifications();
                    showNotice(res.message, !res.ok);
                  }}
                >
                  この端末の通知をオフ
                </button>
              </div>
            </section>

            {/* 招待コード & メンバー */}
            <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <h2 style={{ margin: 0, fontSize: 15, fontWeight: 700 }}>
                  メンバー（{group.members.length}）
                </h2>
                <button
                  type="button"
                  className="btn btn-sm tabular"
                  onClick={async () => {
                    await navigator.clipboard.writeText(group.invite_code);
                    setCopiedCode(true);
                    setTimeout(() => setCopiedCode(false), 1800);
                  }}
                >
                  {copiedCode ? <Check size={13} /> : <Copy size={13} />}
                  招待コード: {group.invite_code}
                </button>
              </div>

              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                {group.members.map((m) => (
                  <div
                    key={m.user_id}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      gap: 8,
                    }}
                  >
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      {m.avatar_url ? (
                        <img src={m.avatar_url} alt={m.name} className="avatar" />
                      ) : (
                        <span className="avatar-fallback">{m.name.slice(0, 1)}</span>
                      )}
                      <div>
                        <div style={{ fontSize: 13, fontWeight: 500 }}>{m.name}</div>
                        <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{m.email}</div>
                      </div>
                    </div>
                    <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                      <span className="badge">{m.role === 'owner' ? 'オーナー' : 'メンバー'}</span>
                      {isOwner && m.user_id !== user.id && (
                        <button
                          type="button"
                          className="btn btn-sm"
                          onClick={() => handleTransferOwner(m.user_id, m.name)}
                        >
                          オーナー譲渡
                        </button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            </section>

            {/* オーナー向けグループ設定 */}
            {isOwner && (
              <form
                className="card"
                onSubmit={handleSaveSettings}
                style={{ display: 'flex', flexDirection: 'column', gap: 12 }}
              >
                <h2 style={{ margin: 0, fontSize: 15, fontWeight: 700 }}>グループ設定</h2>

                <div className="field">
                  <label htmlFor="s-name">グループ名</label>
                  <input
                    id="s-name"
                    className="input"
                    required
                    value={settingsName}
                    onChange={(e) => setSettingsName(e.target.value)}
                  />
                </div>

                <div className="field">
                  <label htmlFor="s-intervals">リマインド間隔</label>
                  <input
                    id="s-intervals"
                    className="input tabular"
                    value={settingsIntervals}
                    onChange={(e) => setSettingsIntervals(e.target.value)}
                    placeholder="1440, 180, 60"
                  />
                </div>

                <div className="field">
                  <label htmlFor="s-char">通知メッセージの口調</label>
                  <select
                    id="s-char"
                    className="select"
                    value={settingsChar}
                    onChange={(e) => setSettingsChar(e.target.value)}
                  >
                    <option value="default">標準</option>
                    <option value="strict">厳格（教官）</option>
                    <option value="kind">やさしい（幼馴染）</option>
                    <option value="cool">冷静（執事）</option>
                  </select>
                </div>

                <div className="form-row-2">
                  <div className="field">
                    <label htmlFor="s-morning">朝サマリー時刻 (HH:MM)</label>
                    <input
                      id="s-morning"
                      className="input tabular"
                      value={settingsMorning}
                      onChange={(e) => setSettingsMorning(e.target.value)}
                      placeholder="07:00"
                    />
                  </div>
                  <div className="field">
                    <label htmlFor="s-evening">夜サマリー時刻 (HH:MM)</label>
                    <input
                      id="s-evening"
                      className="input tabular"
                      value={settingsEvening}
                      onChange={(e) => setSettingsEvening(e.target.value)}
                      placeholder="22:00"
                    />
                  </div>
                </div>

                <div className="field">
                  <label htmlFor="s-test-msg">テスト通知メッセージ</label>
                  <input
                    id="s-test-msg"
                    className="input"
                    value={settingsTestMsg}
                    onChange={(e) => setSettingsTestMsg(e.target.value)}
                    placeholder="空欄の場合は AI が自動生成します"
                  />
                </div>

                <div className="field">
                  <label htmlFor="s-drive-url">共有 Google ドライブ URL</label>
                  <input
                    id="s-drive-url"
                    type="url"
                    className="input"
                    value={settingsDriveUrl}
                    onChange={(e) => setSettingsDriveUrl(e.target.value)}
                    placeholder="https://drive.google.com/drive/folders/..."
                  />
                </div>

                <div className="field">
                  <label htmlFor="s-line-token" style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                    LINE Channel Access Token
                    <span className={`badge ${group.has_line_token ? 'badge-green' : ''}`}>
                      {group.has_line_token ? '設定済み' : '未設定'}
                    </span>
                  </label>
                  <input
                    id="s-line-token"
                    type="text"
                    className="input tabular"
                    value={settingsLineToken}
                    onChange={(e) => setSettingsLineToken(e.target.value)}
                    placeholder="Channel Access Token"
                  />
                </div>

                <div className="field">
                  <label htmlFor="s-line-group">LINE Group ID</label>
                  <input
                    id="s-line-group"
                    className="input tabular"
                    value={settingsLineGroupId}
                    onChange={(e) => setSettingsLineGroupId(e.target.value)}
                    placeholder="C..."
                  />
                  <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                    Webhook URL: <code>{`https://uni-steps.onrender.com/api/line/webhook?group_id=${group.id}`}</code>
                  </span>
                </div>

                <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
                  <button
                    type="submit"
                    className="btn btn-primary"
                    disabled={saving}
                    style={
                      settingsSaved
                        ? { background: 'var(--green)', borderColor: 'var(--green)', color: '#ffffff' }
                        : undefined
                    }
                  >
                    {saving ? (
                      '保存中...'
                    ) : settingsSaved ? (
                      <>
                        <Check size={14} />
                        保存しました
                      </>
                    ) : (
                      '設定を保存'
                    )}
                  </button>
                </div>
              </form>
            )}

            {/* 退出・削除 */}
            <section className="card" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 8 }}>
              <button type="button" className="btn btn-danger" onClick={handleLeaveGroup}>
                グループを退出
              </button>
              {isOwner && (
                <button type="button" className="btn btn-danger" onClick={handleDeleteGroup}>
                  グループを削除
                </button>
              )}
            </section>
          </div>
        )}
      </main>

      {modalOpen && (
        <TaskModal
          task={editingTask}
          defaultDate={defaultModalDate}
          members={group.members}
          currentUserId={user.id}
          saving={saving}
          onClose={() => {
            setModalOpen(false);
            setEditingTask(null);
          }}
          onSubmit={handleSaveTask}
        />
      )}
    </div>
  );
}
