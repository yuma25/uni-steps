import { useState, type FormEvent } from 'react';
import { format } from 'date-fns';
import { X } from 'lucide-react';
import type { GroupMember, Task } from '../types/models';

export interface TaskFormValues {
  title: string;
  subject: string;
  description: string;
  link_url: string;
  deadline: string | null;
  assignee_ids: string[];
}

interface TaskModalProps {
  task: Task | null;
  defaultDate: Date | null;
  members: GroupMember[];
  currentUserId: string;
  saving: boolean;
  onClose: () => void;
  onSubmit: (values: TaskFormValues) => Promise<void>;
}

function toDatetimeLocalValue(iso: string | null, fallbackDate: Date | null): string {
  if (iso) {
    return format(new Date(iso), "yyyy-MM-dd'T'HH:mm");
  }
  if (fallbackDate) {
    return format(fallbackDate, "yyyy-MM-dd'T'23:59");
  }
  return '';
}

export function TaskModal({
  task,
  defaultDate,
  members,
  currentUserId,
  saving,
  onClose,
  onSubmit,
}: TaskModalProps) {
  const [title, setTitle] = useState(task?.title || '');
  const [subject, setSubject] = useState(task?.subject || '');
  const [description, setDescription] = useState(task?.description || '');
  const [linkUrl, setLinkUrl] = useState(task?.link_url || '');
  const [deadlineLocal, setDeadlineLocal] = useState(
    toDatetimeLocalValue(task?.deadline || null, task ? null : defaultDate)
  );
  const [assigneeIds, setAssigneeIds] = useState<string[]>(() => {
    if (task) return task.progresses.map((p) => p.user_id);
    if (members.length > 0) return members.map((m) => m.user_id);
    return [currentUserId];
  });

  const isLmsTask = task?.source === 'google_classroom';
  const deadlineLocked = isLmsTask && !!task?.is_lms_deadline_set;

  const toggleAssignee = (uid: string) => {
    setAssigneeIds((prev) =>
      prev.includes(uid) ? prev.filter((id) => id !== uid) : [...prev, uid]
    );
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    const deadlineISO = deadlineLocal ? new Date(deadlineLocal).toISOString() : null;
    await onSubmit({
      title,
      subject,
      description,
      link_url: linkUrl,
      deadline: deadlineISO,
      assignee_ids: assigneeIds,
    });
  };

  return (
    <div className="modal-backdrop" onClick={onClose}>
      <div className="modal-panel" onClick={(e) => e.stopPropagation()}>
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            marginBottom: 16,
          }}
        >
          <h3 style={{ margin: 0, fontSize: 15, fontWeight: 700 }}>
            {task ? '課題を編集' : '課題を追加'}
          </h3>
          <button type="button" className="btn btn-ghost btn-sm" onClick={onClose}>
            <X size={15} />
          </button>
        </div>

        <form onSubmit={handleSubmit} style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div className="field">
            <label htmlFor="task-title">課題名 *</label>
            <input
              id="task-title"
              className="input"
              required
              disabled={isLmsTask}
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="例: 第5回 レポート提出"
            />
          </div>

          <div className="field">
            <label htmlFor="task-subject">科目名</label>
            <input
              id="task-subject"
              className="input"
              value={subject}
              onChange={(e) => setSubject(e.target.value)}
              placeholder="例: データベース論"
            />
          </div>

          <div className="field">
            <label htmlFor="task-deadline">締切日時</label>
            <input
              id="task-deadline"
              type="datetime-local"
              className="input tabular"
              disabled={deadlineLocked}
              value={deadlineLocal}
              onChange={(e) => setDeadlineLocal(e.target.value)}
            />
          </div>

          <div className="field">
            <label htmlFor="task-link">提出・参照リンク URL</label>
            <input
              id="task-link"
              type="url"
              className="input"
              value={linkUrl}
              onChange={(e) => setLinkUrl(e.target.value)}
              placeholder="https://classroom.google.com/..."
            />
          </div>

          <div className="field">
            <label htmlFor="task-desc">メモ・説明</label>
            <textarea
              id="task-desc"
              className="textarea"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="提出形式や注意点など"
            />
          </div>

          <div className="field">
            <label>対象メンバー</label>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
              {members.map((m) => {
                const checked = assigneeIds.includes(m.user_id);
                return (
                  <button
                    key={m.user_id}
                    type="button"
                    className={`btn btn-sm ${checked ? 'btn-primary' : ''}`}
                    onClick={() => toggleAssignee(m.user_id)}
                  >
                    {m.name}
                  </button>
                );
              })}
            </div>
          </div>

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 8 }}>
            <button type="button" className="btn" onClick={onClose}>
              キャンセル
            </button>
            <button type="submit" className="btn btn-primary" disabled={saving}>
              {saving ? '保存中...' : '保存'}
            </button>
          </div>
        </form>
      </div>
    </div>
  );
}
