import { useCallback, useEffect, useMemo, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { format } from 'date-fns';
import {
  ChevronRight,
  ExternalLink,
  File as FileIcon,
  Folder,
  FolderOpen,
  FolderPlus,
  MessageSquare,
  Pin,
  Plus,
  RefreshCw,
  Settings,
  Trash2,
  Upload,
  X,
} from 'lucide-react';
import { driveApi } from '../api/endpoints';
import { extractErrorMessage } from '../api/client';
import type { DriveItem, GroupPost } from '../types/models';

interface SharedDriveViewProps {
  groupId: string;
  sharedDriveUrl: string;
  posts: GroupPost[];
  subjectSuggestions: string[];
  currentUserId: string;
  isOwner: boolean;
  saving: boolean;
  onGoToSettings: () => void;
  onCreatePost: (payload: {
    subject: string;
    title: string;
    body: string;
    is_pinned: boolean;
  }) => Promise<void>;
  onTogglePin: (post: GroupPost) => Promise<void>;
  onDeletePost: (post: GroupPost) => Promise<void>;
  onAddComment: (postId: string, body: string) => Promise<void>;
  onDeleteComment: (postId: string, commentId: string) => Promise<void>;
}

interface Crumb {
  id: string;
  name: string;
}

function formatFileSize(bytes: number): string {
  if (!bytes || bytes <= 0) return '';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

function getPreviewEmbedUrl(item: DriveItem): string {
  if (item.mime_type === 'application/vnd.google-apps.document') {
    return `https://docs.google.com/document/d/${item.id}/preview`;
  }
  if (item.mime_type === 'application/vnd.google-apps.spreadsheet') {
    return `https://docs.google.com/spreadsheets/d/${item.id}/preview`;
  }
  if (item.mime_type === 'application/vnd.google-apps.presentation') {
    return `https://docs.google.com/presentation/d/${item.id}/preview`;
  }
  return `https://drive.google.com/file/d/${item.id}/preview`;
}

export function SharedDriveView({
  groupId,
  sharedDriveUrl,
  posts,
  subjectSuggestions,
  currentUserId,
  isOwner,
  saving,
  onGoToSettings,
  onCreatePost,
  onTogglePin,
  onDeletePost,
  onAddComment,
  onDeleteComment,
}: SharedDriveViewProps) {
  // 掲示板 state
  const [subjectFilter, setSubjectFilter] = useState<string>('ALL');
  const [showPostForm, setShowPostForm] = useState(false);
  const [subject, setSubject] = useState('');
  const [title, setTitle] = useState('');
  const [body, setBody] = useState('');
  const [isPinned, setIsPinned] = useState(false);
  const [openComments, setOpenComments] = useState<Record<string, boolean>>({});
  const [commentDrafts, setCommentDrafts] = useState<Record<string, string>>({});

  // Google Drive state
  const [crumbs, setCrumbs] = useState<Crumb[]>([{ id: '', name: 'ルート' }]);
  const [driveItems, setDriveItems] = useState<DriveItem[]>([]);
  const [driveLoading, setDriveLoading] = useState(false);
  const [driveError, setDriveError] = useState<string | null>(null);
  const [driveBusy, setDriveBusy] = useState(false);
  const [showFolderForm, setShowFolderForm] = useState(false);
  const [newFolderName, setNewFolderName] = useState('');
  const [previewItem, setPreviewItem] = useState<DriveItem | null>(null);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  const currentFolderId = crumbs[crumbs.length - 1]?.id || '';

  const loadDriveFiles = useCallback(
    async (folderId?: string) => {
      if (!sharedDriveUrl) return;
      setDriveLoading(true);
      setDriveError(null);
      try {
        const res = await driveApi.listFiles(groupId, folderId || undefined);
        setDriveItems(res.items);
        if (!folderId) {
          setCrumbs([{ id: res.folder_id, name: 'ルート' }]);
        }
      } catch (err) {
        setDriveError(extractErrorMessage(err, 'Google ドライブの読み込みに失敗しました'));
      } finally {
        setDriveLoading(false);
      }
    },
    [groupId, sharedDriveUrl]
  );

  useEffect(() => {
    if (!sharedDriveUrl) return;
    let active = true;
    driveApi
      .listFiles(groupId)
      .then((res) => {
        if (!active) return;
        setDriveItems(res.items);
        setCrumbs([{ id: res.folder_id, name: 'ルート' }]);
        setDriveError(null);
      })
      .catch((err) => {
        if (active) {
          setDriveError(extractErrorMessage(err, 'Google ドライブの読み込みに失敗しました'));
        }
      });
    return () => {
      active = false;
    };
  }, [groupId, sharedDriveUrl]);

  const handleOpenFolder = async (folder: DriveItem) => {
    setCrumbs((prev) => [...prev, { id: folder.id, name: folder.name }]);
    await loadDriveFiles(folder.id);
  };

  const handleJumpCrumb = async (index: number) => {
    const target = crumbs[index];
    setCrumbs((prev) => prev.slice(0, index + 1));
    await loadDriveFiles(target.id);
  };

  const handleCreateFolder = async (e: FormEvent) => {
    e.preventDefault();
    if (!newFolderName.trim()) return;
    setDriveBusy(true);
    setDriveError(null);
    try {
      await driveApi.createFolder(groupId, currentFolderId, newFolderName.trim());
      setNewFolderName('');
      setShowFolderForm(false);
      await loadDriveFiles(currentFolderId);
    } catch (err) {
      setDriveError(extractErrorMessage(err, 'フォルダの作成に失敗しました'));
    } finally {
      setDriveBusy(false);
    }
  };

  const handleFileSelected = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;

    setDriveBusy(true);
    setDriveError(null);
    try {
      await driveApi.uploadFile(groupId, currentFolderId, file);
      await loadDriveFiles(currentFolderId);
    } catch (err) {
      setDriveError(extractErrorMessage(err, 'ファイルのアップロードに失敗しました'));
    } finally {
      setDriveBusy(false);
    }
  };

  const handleTrashItem = async (item: DriveItem) => {
    if (!window.confirm(`「${item.name}」を Google ドライブのゴミ箱へ移動しますか？`)) return;
    setDriveBusy(true);
    setDriveError(null);
    try {
      await driveApi.trashFile(groupId, item.id);
      if (previewItem?.id === item.id) setPreviewItem(null);
      await loadDriveFiles(currentFolderId);
    } catch (err) {
      setDriveError(extractErrorMessage(err, '削除に失敗しました'));
    } finally {
      setDriveBusy(false);
    }
  };

  const subjects = useMemo(() => {
    const set = new Set<string>();
    for (const p of posts) {
      if (p.subject) set.add(p.subject);
    }
    return Array.from(set).sort();
  }, [posts]);

  const filteredPosts = useMemo(() => {
    if (subjectFilter === 'ALL') return posts;
    return posts.filter((p) => (p.subject || '一般') === subjectFilter);
  }, [posts, subjectFilter]);

  if (!sharedDriveUrl) {
    return (
      <section className="card" style={{ maxWidth: 560, padding: 24, display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <FolderOpen size={18} />
          <h2 style={{ margin: 0, fontSize: 15, fontWeight: 700 }}>共有ドライブ・掲示板は未設定です</h2>
        </div>
        <p style={{ margin: 0, fontSize: 13, color: 'var(--text-secondary)' }}>
          グループオーナーが設定画面に共有 Google ドライブ URL を保存すると、共有ドライブと掲示板が利用できるようになります。
        </p>
        {isOwner && (
          <div>
            <button type="button" className="btn btn-primary btn-sm" onClick={onGoToSettings}>
              <Settings size={14} />
              設定画面で共有ドライブ URL を登録する
            </button>
          </div>
        )}
      </section>
    );
  }

  const handleSubmitPost = async (e: FormEvent) => {
    e.preventDefault();
    await onCreatePost({
      subject: subject.trim(),
      title: title.trim(),
      body: body.trim(),
      is_pinned: isPinned,
    });
    setSubject('');
    setTitle('');
    setBody('');
    setIsPinned(false);
    setShowPostForm(false);
  };

  return (
    <>
      <div className="board-workspace">
        {/* 左：アプリ内完結の掲示板 */}
        <section style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              flexWrap: 'wrap',
              gap: 8,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontWeight: 700, fontSize: 14, marginRight: 4 }}>
                <MessageSquare size={15} />
                掲示板（{filteredPosts.length}）
              </span>
              <button
                type="button"
                className={`btn btn-sm ${subjectFilter === 'ALL' ? 'btn-primary' : ''}`}
                onClick={() => setSubjectFilter('ALL')}
              >
                すべて
              </button>
              {subjects.map((sub) => (
                <button
                  key={sub}
                  type="button"
                  className={`btn btn-sm ${subjectFilter === sub ? 'btn-primary' : ''}`}
                  onClick={() => setSubjectFilter(sub)}
                >
                  {sub}
                </button>
              ))}
            </div>

            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={() => setShowPostForm((prev) => !prev)}
            >
              <Plus size={14} />
              書き込む
            </button>
          </div>

          {showPostForm && (
            <form
              className="card"
              onSubmit={handleSubmitPost}
              style={{ display: 'flex', flexDirection: 'column', gap: 10 }}
            >
              <div className="form-row-2">
                <div className="field">
                  <label htmlFor="post-title">件名 *</label>
                  <input
                    id="post-title"
                    className="input"
                    required
                    value={title}
                    onChange={(e) => setTitle(e.target.value)}
                    placeholder="例: テスト範囲のまとめ"
                  />
                </div>
                <div className="field">
                  <label htmlFor="post-subject">科目名 / カテゴリ</label>
                  <input
                    id="post-subject"
                    list="board-subject-suggestions"
                    className="input"
                    value={subject}
                    onChange={(e) => setSubject(e.target.value)}
                    placeholder="例: データベース論"
                  />
                  <datalist id="board-subject-suggestions">
                    {subjectSuggestions.map((s) => (
                      <option key={s} value={s} />
                    ))}
                  </datalist>
                </div>
              </div>

              <div className="field">
                <label htmlFor="post-body">本文</label>
                <textarea
                  id="post-body"
                  className="textarea"
                  style={{ minHeight: 110 }}
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  placeholder="連絡事項・講義メモなどを自由に書き込めます"
                />
              </div>

              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 12 }}>
                  <input
                    type="checkbox"
                    checked={isPinned}
                    onChange={(e) => setIsPinned(e.target.checked)}
                  />
                  上部にピン留めする
                </label>
                <div style={{ display: 'flex', gap: 8 }}>
                  <button type="button" className="btn btn-sm" onClick={() => setShowPostForm(false)}>
                    キャンセル
                  </button>
                  <button type="submit" className="btn btn-primary btn-sm" disabled={saving}>
                    {saving ? '投稿中...' : '投稿する'}
                  </button>
                </div>
              </div>
            </form>
          )}

          {filteredPosts.length === 0 ? (
            <div className="card" style={{ color: 'var(--text-muted)', fontSize: 13 }}>
              まだ書き込みはありません。
            </div>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              {filteredPosts.map((post) => {
                const canDelete = isOwner || post.author_id === currentUserId;
                return (
                  <article key={post.id} className="card" style={{ padding: 14 }}>
                    <div
                      style={{
                        display: 'flex',
                        alignItems: 'flex-start',
                        justifyContent: 'space-between',
                        gap: 8,
                      }}
                    >
                      <div>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                          {post.is_pinned && <span className="badge badge-blue">ピン留め</span>}
                          {post.subject && <span className="badge">{post.subject}</span>}
                          <h3 style={{ margin: 0, fontSize: 14, fontWeight: 700 }}>{post.title}</h3>
                        </div>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6, marginTop: 4 }}>
                          {post.author_avatar_url ? (
                            <img src={post.author_avatar_url} alt={post.author_name} className="avatar" style={{ width: 18, height: 18 }} />
                          ) : (
                            <span className="avatar-fallback" style={{ width: 18, height: 18, fontSize: 10 }}>
                              {post.author_name.slice(0, 1)}
                            </span>
                          )}
                          <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                            {post.author_name} ・{' '}
                            <span className="tabular">{format(new Date(post.created_at), 'yyyy/M/d HH:mm')}</span>
                          </span>
                        </div>
                      </div>

                      <div style={{ display: 'flex', alignItems: 'center', gap: 4, flexShrink: 0 }}>
                        <button
                          type="button"
                          className="btn btn-ghost btn-sm"
                          style={{
                            padding: '0 6px',
                            color: post.is_pinned ? 'var(--blue)' : 'var(--text-muted)',
                          }}
                          title={post.is_pinned ? 'ピン留め解除' : 'ピン留め'}
                          onClick={() => void onTogglePin(post)}
                        >
                          <Pin size={13} />
                        </button>
                        {canDelete && (
                          <button
                            type="button"
                            className="btn btn-ghost btn-sm"
                            style={{ padding: '0 6px', color: 'var(--red)' }}
                            title="削除"
                            onClick={() => void onDeletePost(post)}
                          >
                            <Trash2 size={13} />
                          </button>
                        )}
                      </div>
                    </div>

                    {post.body && (
                      <p
                        style={{
                          margin: '10px 0 0 0',
                          fontSize: 13,
                          color: 'var(--text)',
                          whiteSpace: 'pre-wrap',
                          wordBreak: 'break-word',
                        }}
                      >
                        {post.body}
                      </p>
                    )}

                    {/* コメントスレッド */}
                    <div
                      style={{
                        marginTop: 12,
                        paddingTop: 10,
                        borderTop: '1px solid var(--border)',
                        display: 'flex',
                        flexDirection: 'column',
                        gap: 8,
                      }}
                    >
                      <button
                        type="button"
                        onClick={() =>
                          setOpenComments((prev) => ({ ...prev, [post.id]: !prev[post.id] }))
                        }
                        style={{
                          display: 'inline-flex',
                          alignItems: 'center',
                          gap: 5,
                          alignSelf: 'flex-start',
                          border: 'none',
                          background: 'transparent',
                          padding: 0,
                          fontSize: 12,
                          color: 'var(--text-secondary)',
                          fontWeight: 500,
                        }}
                      >
                        <MessageSquare size={12} />
                        コメント {post.comments?.length || 0} 件
                      </button>

                      {openComments[post.id] && (
                        <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                          {(post.comments || []).map((c) => {
                            const canDeleteComment =
                              isOwner ||
                              c.author_id === currentUserId ||
                              post.author_id === currentUserId;
                            return (
                              <div
                                key={c.id}
                                style={{
                                  padding: '8px 10px',
                                  borderRadius: 'var(--radius-sm)',
                                  background: 'var(--surface-subtle)',
                                  display: 'flex',
                                  justifyContent: 'space-between',
                                  gap: 8,
                                }}
                              >
                                <div style={{ minWidth: 0 }}>
                                  <div style={{ fontSize: 11, color: 'var(--text-muted)', marginBottom: 2 }}>
                                    <strong style={{ color: 'var(--text-secondary)' }}>{c.author_name}</strong> ・{' '}
                                    <span className="tabular">{format(new Date(c.created_at), 'M/d HH:mm')}</span>
                                  </div>
                                  <div style={{ fontSize: 13, whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                                    {c.body}
                                  </div>
                                </div>
                                {canDeleteComment && (
                                  <button
                                    type="button"
                                    className="btn btn-ghost btn-sm"
                                    style={{ padding: '0 4px', color: 'var(--red)', flexShrink: 0 }}
                                    onClick={() => void onDeleteComment(post.id, c.id)}
                                    title="コメントを削除"
                                  >
                                    <Trash2 size={12} />
                                  </button>
                                )}
                              </div>
                            );
                          })}

                          <form
                            onSubmit={async (e) => {
                              e.preventDefault();
                              const draft = (commentDrafts[post.id] || '').trim();
                              if (!draft) return;
                              await onAddComment(post.id, draft);
                              setCommentDrafts((prev) => ({ ...prev, [post.id]: '' }));
                            }}
                            style={{ display: 'flex', gap: 6 }}
                          >
                            <input
                              className="input"
                              value={commentDrafts[post.id] || ''}
                              onChange={(e) =>
                                setCommentDrafts((prev) => ({ ...prev, [post.id]: e.target.value }))
                              }
                              placeholder="コメントを入力..."
                            />
                            <button type="submit" className="btn btn-sm" disabled={saving}>
                              返信
                            </button>
                          </form>
                        </div>
                      )}
                    </div>
                  </article>
                );
              })}
            </div>
          )}
        </section>

        {/* 右：アプリ内 Google Drive ファイルマネージャー */}
        <aside className="card" style={{ padding: 14, display: 'flex', flexDirection: 'column', gap: 10 }}>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 6,
              flexWrap: 'wrap',
            }}
          >
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontWeight: 700, fontSize: 14 }}>
              <FolderOpen size={15} />
              共有ドライブ
            </span>
            <div style={{ display: 'flex', alignItems: 'center', gap: 4, flexWrap: 'wrap' }}>
              <button
                type="button"
                className="btn btn-sm"
                disabled={driveBusy}
                onClick={() => setShowFolderForm((prev) => !prev)}
              >
                <FolderPlus size={13} />
                フォルダ作成
              </button>
              <button
                type="button"
                className="btn btn-primary btn-sm"
                disabled={driveBusy}
                onClick={() => fileInputRef.current?.click()}
              >
                <Upload size={13} />
                {driveBusy ? '処理中...' : 'アップロード'}
              </button>
              <input
                ref={fileInputRef}
                type="file"
                style={{ display: 'none' }}
                onChange={handleFileSelected}
              />
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                style={{ padding: '0 6px' }}
                disabled={driveLoading}
                onClick={() => void loadDriveFiles(currentFolderId)}
                title="再読み込み"
              >
                <RefreshCw size={13} />
              </button>
              <a
                href={sharedDriveUrl}
                target="_blank"
                rel="noopener noreferrer"
                className="btn btn-ghost btn-sm"
                style={{ padding: '0 6px', textDecoration: 'none' }}
                title="Google ドライブで開く"
              >
                <ExternalLink size={13} />
              </a>
            </div>
          </div>

          {/* パンくずリスト */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 4,
              flexWrap: 'wrap',
              fontSize: 12,
              padding: '6px 8px',
              borderRadius: 'var(--radius-sm)',
              background: 'var(--surface-subtle)',
            }}
          >
            {crumbs.map((c, idx) => (
              <span key={`${c.id}-${idx}`} style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                {idx > 0 && <ChevronRight size={12} color="var(--text-muted)" />}
                <button
                  type="button"
                  onClick={() => void handleJumpCrumb(idx)}
                  style={{
                    border: 'none',
                    background: 'transparent',
                    padding: 0,
                    fontSize: 12,
                    fontWeight: idx === crumbs.length - 1 ? 700 : 400,
                    color: idx === crumbs.length - 1 ? 'var(--text)' : 'var(--text-secondary)',
                  }}
                >
                  {c.name}
                </button>
              </span>
            ))}
          </div>

          {/* フォルダ作成フォーム */}
          {showFolderForm && (
            <form onSubmit={handleCreateFolder} style={{ display: 'flex', gap: 6 }}>
              <input
                list="drive-subject-suggestions"
                className="input"
                required
                value={newFolderName}
                onChange={(e) => setNewFolderName(e.target.value)}
                placeholder="新しいフォルダ名（例: データベース論）"
              />
              <datalist id="drive-subject-suggestions">
                {subjectSuggestions.map((s) => (
                  <option key={s} value={s} />
                ))}
              </datalist>
              <button type="submit" className="btn btn-primary btn-sm" disabled={driveBusy}>
                作成
              </button>
            </form>
          )}

          {driveError && (
            <div className="notice-bar error" style={{ marginBottom: 0 }}>
              <span>{driveError}</span>
            </div>
          )}

          {/* ファイル・フォルダ一覧 */}
          {driveLoading ? (
            <p style={{ margin: '16px 0', fontSize: 12, color: 'var(--text-muted)' }}>読み込み中...</p>
          ) : driveItems.length === 0 ? (
            <p style={{ margin: '16px 0', fontSize: 12, color: 'var(--text-muted)' }}>
              このフォルダは空です。上のボタンからフォルダ作成やファイルアップロードができます。
            </p>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              {driveItems.map((item) => (
                <div
                  key={item.id}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 8,
                    padding: '8px 10px',
                    borderRadius: 'var(--radius-sm)',
                    border: '1px solid var(--border)',
                    background: 'var(--surface)',
                  }}
                >
                  <button
                    type="button"
                    onClick={() => {
                      if (item.is_folder) {
                        void handleOpenFolder(item);
                      } else {
                        setPreviewItem(item);
                      }
                    }}
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 8,
                      minWidth: 0,
                      flex: 1,
                      border: 'none',
                      background: 'transparent',
                      padding: 0,
                      textAlign: 'left',
                    }}
                  >
                    {item.is_folder ? (
                      <Folder size={15} color="var(--blue)" style={{ flexShrink: 0 }} />
                    ) : (
                      <FileIcon size={15} color="var(--text-secondary)" style={{ flexShrink: 0 }} />
                    )}
                    <div style={{ minWidth: 0 }}>
                      <div
                        style={{
                          fontSize: 13,
                          fontWeight: item.is_folder ? 600 : 500,
                          overflow: 'hidden',
                          textOverflow: 'ellipsis',
                          whiteSpace: 'nowrap',
                        }}
                      >
                        {item.name}
                      </div>
                      <div className="tabular" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                        {item.modified_time ? format(new Date(item.modified_time), 'yyyy/M/d HH:mm') : ''}
                        {!item.is_folder && item.size > 0 ? ` ・ ${formatFileSize(item.size)}` : ''}
                      </div>
                    </div>
                  </button>

                  <div style={{ display: 'flex', alignItems: 'center', gap: 2, flexShrink: 0 }}>
                    {item.web_view_link && (
                      <a
                        href={item.web_view_link}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="btn btn-ghost btn-sm"
                        style={{ padding: '0 5px' }}
                        title="Google ドライブで開く"
                      >
                        <ExternalLink size={12} />
                      </a>
                    )}
                    <button
                      type="button"
                      className="btn btn-ghost btn-sm"
                      style={{ padding: '0 5px', color: 'var(--red)' }}
                      disabled={driveBusy}
                      onClick={() => void handleTrashItem(item)}
                      title="ゴミ箱へ移動"
                    >
                      <Trash2 size={12} />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </aside>
      </div>

      {/* アプリ内ファイル閲覧モーダル */}
      {previewItem && (
        <div className="modal-backdrop" onClick={() => setPreviewItem(null)}>
          <div
            className="modal-panel"
            style={{ maxWidth: 920, width: '100%', padding: 16 }}
            onClick={(e) => e.stopPropagation()}
          >
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 8,
                marginBottom: 12,
              }}
            >
              <h3 style={{ margin: 0, fontSize: 14, fontWeight: 700, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {previewItem.name}
              </h3>
              <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexShrink: 0 }}>
                {previewItem.web_view_link && (
                  <a
                    href={previewItem.web_view_link}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="btn btn-sm"
                    style={{ textDecoration: 'none' }}
                  >
                    Google ドライブで開く
                    <ExternalLink size={12} />
                  </a>
                )}
                <button type="button" className="btn btn-ghost btn-sm" onClick={() => setPreviewItem(null)}>
                  <X size={15} />
                </button>
              </div>
            </div>

            <iframe
              title={previewItem.name}
              src={getPreviewEmbedUrl(previewItem)}
              style={{
                width: '100%',
                height: '72vh',
                border: '1px solid var(--border)',
                borderRadius: 'var(--radius-sm)',
                background: '#ffffff',
              }}
            />
          </div>
        </div>
      )}
    </>
  );
}
