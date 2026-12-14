import { CalendarClock, CircleAlert, ListChecks, ListFilter, Pencil, Sun, Tag as TagIcon, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError } from '../api'
import { dueStatus, formatDue, fromLocalInputValue, toLocalInputValue } from '../datetime'
import type { TodoList } from '../lists'
import type { Tag } from '../tags'
import { deleteTodo, fetchTodos, updateTodo, type DoneFilter, type Todo } from '../todos'
import { TodoFields, type Draft } from './todoForm'

function messageOf(e: unknown): string {
  return e instanceof ApiError ? e.message : '出错了，请稍后再试'
}

interface Props {
  /** The list being shown, or null for the todos of every list */
  list: TodoList | null
  lists: TodoList[]
  tags: Tag[]
  tagId: number | null
  done: DoneFilter
  onTagChange: (id: number | null) => void
  onDoneChange: (done: DoneFilter) => void
  onChanged: () => Promise<void> | void
}

function EditForm({ draft, lists, tags, onChange, onSave, onCancel }: {
  draft: Draft
  lists: TodoList[]
  tags: Tag[]
  onChange: (d: Draft) => void
  onSave: (e: FormEvent) => void
  onCancel: () => void
}) {
  return (
    <form onSubmit={onSave} className="edit-form">
      <TodoFields draft={draft} lists={lists} tags={tags} titleLabel="标题" onChange={onChange} />
      <span className="btn-row">
        <button type="submit" className="btn btn-primary">保存</button>
        <button type="button" className="btn" onClick={onCancel}>取消</button>
      </span>
    </form>
  )
}

function DueBadge({ todo }: { todo: Todo }) {
  const status = dueStatus(todo.due_at, todo.done)
  if (!status) return null
  const overdue = status === 'overdue'
  return (
    <span data-testid={overdue ? 'badge-overdue' : 'badge-today'} className={`badge ${overdue ? 'badge-overdue' : 'badge-today'}`}>
      {overdue ? <CircleAlert size={13} /> : <Sun size={13} />}
      {overdue ? '已逾期' : '今天截止'}
    </span>
  )
}

export default function Todos({ list, lists, tags, tagId, done, onTagChange, onDoneChange, onChanged }: Props) {
  const listId = list?.id ?? null
  const [todos, setTodos] = useState<Todo[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [editing, setEditing] = useState<{ id: number; draft: Draft } | null>(null)
  const latest = useRef(0)

  const reload = useCallback(async () => {
    const seq = ++latest.current
    try {
      const result = await fetchTodos({ listId, tagId, done })
      if (seq === latest.current) setTodos(result)
    } catch (e) {
      if (seq === latest.current) setError(messageOf(e))
    }
  }, [listId, tagId, done])

  useEffect(() => {
    setError(null)
    void reload()
  }, [reload])

  useEffect(() => {
    setEditing(null)
  }, [listId])

  const filtered = listId !== null || tagId !== null || done !== 'all'

  async function run(action: () => Promise<unknown>) {
    setError(null)
    try {
      await action()
      await Promise.all([reload(), onChanged()])
      return true
    } catch (e) {
      setError(messageOf(e))
      return false
    }
  }

  async function onSave(e: FormEvent) {
    e.preventDefault()
    if (!editing) return
    const d = editing.draft
    const ok = await run(() =>
      updateTodo(editing.id, {
        title: d.title,
        notes: d.notes,
        due_at: fromLocalInputValue(d.due),
        list_id: d.listId,
        tag_ids: d.tagIds,
      }),
    )
    if (ok) setEditing(null)
  }

  return (
    <section className="sheet">
      <div className="sheet-head">
        <h2>{list ? list.name : '全部清单'}</h2>
        <div className="filters">
          <ListFilter size={16} className="muted" aria-hidden />
          <label className="inline">
            标签
            <select aria-label="按标签过滤" value={tagId ?? ''} onChange={(e) => onTagChange(e.target.value === '' ? null : Number(e.target.value))}>
              <option value="">全部标签</option>
              {tags.map((tg) => <option key={tg.id} value={tg.id}>{tg.name}</option>)}
            </select>
          </label>
          <label className="inline">
            状态
            <select aria-label="按完成状态过滤" value={done} onChange={(e) => onDoneChange(e.target.value as DoneFilter)}>
              <option value="all">全部</option>
              <option value="open">未完成</option>
              <option value="done">已完成</option>
            </select>
          </label>
        </div>
        {error && <p role="alert" className="msg-error">{error}</p>}
      </div>
      <div className="sheet-scroll" tabIndex={0} aria-label="待办列表">
        {todos === null ? (
          <p className="empty">加载中…</p>
        ) : todos.length === 0 ? (
          <div data-testid="empty-state" className="empty">
            <ListChecks size={36} strokeWidth={1.5} />
            {filtered ? (
              <p><strong>没有符合当前过滤条件的待办。</strong>换个条件试试，或者添加一条新任务。</p>
            ) : (
              <p><strong>还没有任何待办，在左侧点“添加任务”开始吧。</strong></p>
            )}
          </div>
        ) : (
          <ul className="todos">
            {todos.map((t) => (
              <li key={t.id} className={`todo${t.done ? ' is-done' : ''}${editing?.id === t.id ? ' is-editing' : ''}`}>
                {editing?.id === t.id ? (
                  <EditForm
                    draft={editing.draft}
                    lists={lists}
                    tags={tags}
                    onChange={(draft) => setEditing({ id: t.id, draft })}
                    onSave={onSave}
                    onCancel={() => setEditing(null)}
                  />
                ) : (
                  <>
                    <div className="todo-check">
                      <input
                        type="checkbox"
                        checked={t.done}
                        aria-label={`完成：${t.title}`}
                        onChange={() => void run(() => updateTodo(t.id, { done: !t.done }))}
                      />
                    </div>
                    <div>
                      <div className="todo-title">{t.title}</div>
                      {t.notes && <div className="todo-notes">{t.notes}</div>}
                      {t.tags.length > 0 && (
                        <div className="todo-tags">
                          {t.tags.map((tg) => <span key={tg.id} className="tag"><TagIcon size={12} />{tg.name}</span>)}
                        </div>
                      )}
                    </div>
                    <div className="todo-side">
                      {t.due_at && (
                        <>
                          <span className="due"><CalendarClock size={14} />截止：{formatDue(t.due_at)}</span>
                          <DueBadge todo={t} />
                        </>
                      )}
                      <span className="todo-actions">
                        <button
                          className="btn btn-ghost btn-icon"
                          aria-label="编辑"
                          title="编辑"
                          onClick={() =>
                            setEditing({
                              id: t.id,
                              draft: {
                                title: t.title,
                                notes: t.notes,
                                due: toLocalInputValue(t.due_at),
                                listId: t.list_id,
                                tagIds: t.tags.map((tg) => tg.id),
                              },
                            })
                          }
                        >
                          <Pencil size={16} />
                        </button>
                        <button
                          className="btn btn-ghost btn-icon is-danger"
                          aria-label="删除"
                          title="删除"
                          onClick={() => {
                            if (window.confirm(`确定删除待办“${t.title}”吗？删除后无法恢复。`)) void run(() => deleteTodo(t.id))
                          }}
                        >
                          <Trash2 size={16} />
                        </button>
                      </span>
                    </div>
                  </>
                )}
              </li>
            ))}
          </ul>
        )}
      </div>
    </section>
  )
}
