import { useMemo } from 'react';
import {
  addMonths,
  eachDayOfInterval,
  endOfMonth,
  endOfWeek,
  format,
  isPast,
  isSameDay,
  isSameMonth,
  isToday,
  startOfMonth,
  startOfWeek,
  subMonths,
} from 'date-fns';
import {
  CheckSquare,
  ChevronLeft,
  ChevronRight,
  ExternalLink,
  Pencil,
  Plus,
  Square,
  Trash2,
} from 'lucide-react';
import type { Task } from '../types/models';

const WEEKDAYS = ['日', '月', '火', '水', '木', '金', '土'];

interface CalendarViewProps {
  currentMonth: Date;
  selectedDate: Date;
  tasks: Task[];
  currentUserId: string;
  isOwner: boolean;
  onChangeMonth: (next: Date) => void;
  onSelectDate: (date: Date) => void;
  onAddTaskForDate: (date: Date) => void;
  onEditTask: (task: Task) => void;
  onDeleteTask: (task: Task) => void;
  onToggleProgress: (task: Task) => void;
}

export function CalendarView({
  currentMonth,
  selectedDate,
  tasks,
  currentUserId,
  isOwner,
  onChangeMonth,
  onSelectDate,
  onAddTaskForDate,
  onEditTask,
  onDeleteTask,
  onToggleProgress,
}: CalendarViewProps) {
  const days = useMemo(() => {
    const start = startOfWeek(startOfMonth(currentMonth), { weekStartsOn: 0 });
    const end = endOfWeek(endOfMonth(currentMonth), { weekStartsOn: 0 });
    return eachDayOfInterval({ start, end });
  }, [currentMonth]);

  const tasksByDay = useMemo(() => {
    const map = new Map<string, Task[]>();
    for (const task of tasks) {
      if (!task.deadline) continue;
      const key = format(new Date(task.deadline), 'yyyy-MM-dd');
      const list = map.get(key) || [];
      list.push(task);
      map.set(key, list);
    }
    for (const list of map.values()) {
      list.sort((a, b) => {
        const aDone = a.progresses.some((p) => p.user_id === currentUserId && p.is_completed);
        const bDone = b.progresses.some((p) => p.user_id === currentUserId && p.is_completed);
        if (aDone !== bDone) return aDone ? 1 : -1;
        const aTime = a.deadline ? new Date(a.deadline).getTime() : Number.MAX_SAFE_INTEGER;
        const bTime = b.deadline ? new Date(b.deadline).getTime() : Number.MAX_SAFE_INTEGER;
        return aTime - bTime;
      });
    }
    return map;
  }, [tasks, currentUserId]);

  const selectedKey = format(selectedDate, 'yyyy-MM-dd');
  const selectedDayTasks = tasksByDay.get(selectedKey) || [];

  const isMyCompleted = (task: Task) =>
    task.progresses.some((p) => p.user_id === currentUserId && p.is_completed);

  const canDelete = (task: Task) =>
    task.source === 'manual' && (isOwner || task.creator_id === currentUserId);

  const renderTaskCard = (task: Task) => {
    const done = isMyCompleted(task);
    const overdue = !!task.deadline && !done && isPast(new Date(task.deadline));
    const completedCount = task.progresses.filter((p) => p.is_completed).length;

    return (
      <div
        key={task.id}
        className="task-item"
        style={{
          opacity: done ? 0.72 : 1,
          background: done ? 'var(--surface-subtle)' : 'var(--surface)',
        }}
      >
        <div className="task-item-top">
          <div style={{ display: 'flex', alignItems: 'flex-start', gap: 8, minWidth: 0 }}>
            <button
              type="button"
              className="btn-ghost"
              disabled={task.source === 'google_classroom'}
              onClick={() => onToggleProgress(task)}
              title={
                task.source === 'google_classroom'
                  ? 'Classroom 課題は Classroom 上で提出後に同期すると自動で完了になります'
                  : '完了状態を切り替え'
              }
              style={{
                border: 'none',
                padding: 2,
                color: done ? 'var(--green)' : 'var(--text-muted)',
                opacity: task.source === 'google_classroom' ? 0.45 : 1,
                cursor: task.source === 'google_classroom' ? 'not-allowed' : 'pointer',
              }}
              aria-label="完了切り替え"
            >
              {done ? <CheckSquare size={17} /> : <Square size={17} />}
            </button>
            <div style={{ minWidth: 0 }}>
              <div
                style={{
                  fontWeight: 600,
                  fontSize: 13,
                  textDecoration: done ? 'line-through' : 'none',
                  color: done ? 'var(--text-muted)' : 'var(--text)',
                  wordBreak: 'break-word',
                }}
              >
                {task.title}
              </div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6, marginTop: 4 }}>
                <span className={`badge ${done ? 'badge-green' : overdue ? 'badge-red' : 'badge-blue'}`}>
                  {done ? '完了' : overdue ? '期限超過' : '進行中'}
                </span>
                {task.subject && <span className="badge">{task.subject}</span>}
                <span className="badge">
                  {task.source === 'google_classroom' ? 'Classroom' : '手動'}
                </span>
                {task.deadline && (
                  <span className={`badge tabular ${overdue ? 'badge-red' : ''}`}>
                    {format(new Date(task.deadline), 'HH:mm')} 締切
                  </span>
                )}
              </div>
            </div>
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: 2, flexShrink: 0 }}>
            <button
              type="button"
              className="btn btn-ghost btn-sm"
              onClick={() => onEditTask(task)}
              aria-label="編集"
              style={{ padding: '0 6px' }}
            >
              <Pencil size={13} />
            </button>
            {canDelete(task) && (
              <button
                type="button"
                className="btn btn-ghost btn-sm"
                onClick={() => onDeleteTask(task)}
                aria-label="削除"
                style={{ padding: '0 6px', color: 'var(--red)' }}
              >
                <Trash2 size={13} />
              </button>
            )}
          </div>
        </div>

        {task.description && (
          <p
            style={{
              margin: '2px 0 0 25px',
              fontSize: 12,
              color: 'var(--text-secondary)',
              whiteSpace: 'pre-wrap',
              wordBreak: 'break-word',
            }}
          >
            {task.description}
          </p>
        )}

        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            marginLeft: 25,
            marginTop: 2,
            gap: 8,
            flexWrap: 'wrap',
          }}
        >
          <span className="tabular" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
            進捗: {completedCount} / {task.progresses.length} 名完了
          </span>
          {task.link_url && (
            <a
              href={task.link_url}
              target="_blank"
              rel="noopener noreferrer"
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: 4,
                fontSize: 12,
                fontWeight: 500,
              }}
            >
              提出・詳細リンク
              <ExternalLink size={12} />
            </a>
          )}
        </div>
      </div>
    );
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div className="calendar-workspace">
        {/* 左：月間課題カレンダー */}
        <div>
          <div className="cal-header">
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <h2 className="tabular" style={{ margin: 0, fontSize: 16, fontWeight: 700 }}>
                {format(currentMonth, 'yyyy年 M月')}
              </h2>
              <div style={{ display: 'flex', gap: 4 }}>
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={() => onChangeMonth(subMonths(currentMonth, 1))}
                  aria-label="前月"
                >
                  <ChevronLeft size={14} />
                </button>
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={() => {
                    const today = new Date();
                    onChangeMonth(today);
                    onSelectDate(today);
                  }}
                >
                  今日
                </button>
                <button
                  type="button"
                  className="btn btn-sm"
                  onClick={() => onChangeMonth(addMonths(currentMonth, 1))}
                  aria-label="翌月"
                >
                  <ChevronRight size={14} />
                </button>
              </div>
            </div>

            <button
              type="button"
              className="btn btn-primary btn-sm"
              onClick={() => onAddTaskForDate(selectedDate)}
            >
              <Plus size={14} />
              課題を追加
            </button>
          </div>

          <div className="cal-grid">
            {WEEKDAYS.map((w) => (
              <div key={w} className="cal-weekday">
                {w}
              </div>
            ))}
            {days.map((day) => {
              const key = format(day, 'yyyy-MM-dd');
              const dayTasks = tasksByDay.get(key) || [];
              const outside = !isSameMonth(day, currentMonth);
              const selected = isSameDay(day, selectedDate);
              const today = isToday(day);

              return (
                <div
                  key={key}
                  className={`cal-cell ${outside ? 'outside' : ''} ${selected ? 'selected' : ''}`}
                  onClick={() => onSelectDate(day)}
                >
                  <div className={`cal-day-num tabular ${today ? 'today' : ''}`}>
                    {format(day, 'd')}
                  </div>
                  {dayTasks.length > 0 && (
                    <div className="cal-dots">
                      {dayTasks.slice(0, 4).map((t) => {
                        const done = isMyCompleted(t);
                        const overdue = !!t.deadline && !done && isPast(new Date(t.deadline));
                        return (
                          <span
                            key={t.id}
                            className={`cal-dot ${done ? 'done' : overdue ? 'overdue' : ''}`}
                          />
                        );
                      })}
                    </div>
                  )}
                  {dayTasks.slice(0, 3).map((t) => {
                    const done = isMyCompleted(t);
                    const overdue = !!t.deadline && !done && isPast(new Date(t.deadline));
                    return (
                      <div
                        key={t.id}
                        className={`cal-pill ${done ? 'done' : overdue ? 'overdue' : ''}`}
                        title={t.title}
                      >
                        {t.title}
                      </div>
                    );
                  })}
                  {dayTasks.length > 3 && (
                    <div className="cal-more" style={{ fontSize: 11, color: 'var(--text-muted)', paddingLeft: 4 }}>
                      +{dayTasks.length - 3} 件
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </div>

        {/* 右：選択日の課題詳細パネル */}
        <aside className="card" style={{ padding: 16 }}>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: 12,
            }}
          >
            <h3 className="tabular" style={{ margin: 0, fontSize: 14, fontWeight: 700 }}>
              {format(selectedDate, 'M月d日')} の課題（{selectedDayTasks.length}）
            </h3>
            <button
              type="button"
              className="btn btn-sm"
              onClick={() => onAddTaskForDate(selectedDate)}
            >
              <Plus size={13} />
              この日に追加
            </button>
          </div>

          {selectedDayTasks.length === 0 ? (
            <p style={{ margin: '16px 0', fontSize: 13, color: 'var(--text-muted)' }}>
              この日が締切の課題はありません。
            </p>
          ) : (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
              {selectedDayTasks.map(renderTaskCard)}
            </div>
          )}
        </aside>
      </div>
    </div>
  );
}
