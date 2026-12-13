import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { ApiError } from '../api'
import { formatDue, fromLocalInputValue, toLocalInputValue } from '../datetime'
import type { TodoList } from '../lists'
import type { Tag } from '../tags'
import { createTodo, deleteTodo, fetchTodos, updateTodo, type Todo } from '../todos'

function messageOf(e: unknown): string {
  return e instanceof ApiError ? e.message : '出错了，请稍后再试'
}

interface Props {
  list: TodoList
  lists: TodoList[]
  tags: Tag[]
  onChanged: () => Promise<void> | void
}

interface Draft {
  title: string
  notes: string
  due: string // value of <input type="datetime-local">, '' = none
  listId: number
  tagIds: number[]
}

function TagPicker({ tags, selected, onChange }: { tags: Tag[]; selected: number[]; onChange: (ids: number[]) => void }) {
  if (tags.length === 0) return null
  return (
    <fieldset style={{ border: 'none', padding: 0, display: 'flex', gap: '0.75rem', flexWrap: 'wrap' }}>
      <legend>标签</legend>
      {tags.map((tg) => (
        <label key={tg.id}>
          <input
            type="checkbox"
            checked={selected.includes(tg.id)}
            onChange={(e) => onChange(e.target.checked ? [...selected, tg.id] : selected.filter((id) => id !== tg.id))}
          />{' '}
          {tg.name}
        </label>
      ))}
    </fieldset>
  )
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
    <form onSubmit={onSave} style={{ display: 'grid', gap: '0.5rem' }}>
      <input aria-label="标题" value={draft.title} onChange={(e) => onChange({ ...draft, title: e.target.value })} required />
      <textarea aria-label="备注" value={draft.notes} onChange={(e) => onChange({ ...draft, notes: e.target.value })} rows={3} />
      <label>
        截止时刻{' '}
        <input type="datetime-local" value={draft.due} onChange={(e) => onChange({ ...draft, due: e.target.value })} />
      </label>
      <label>
        所属清单{' '}
        <select value={draft.listId} onChange={(e) => onChange({ ...draft, listId: Number(e.target.value) })}>
          {lists.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
        </select>
      </label>
      <TagPicker tags={tags} selected={draft.tagIds} onChange={(tagIds) => onChange({ ...draft, tagIds })} />
      <span style={{ display: 'flex', gap: '0.5rem' }}>
        <button type="submit">保存</button>
        <button type="button" onClick={onCancel}>取消</button>
      </span>
    </form>
  )
}

export default function Todos({ list, lists, tags, onChanged }: Props) {
  const [todos, setTodos] = useState<Todo[] | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [newDraft, setNewDraft] = useState<Draft>({ title: '', notes: '', due: '', listId: list.id, tagIds: [] })
  const [editing, setEditing] = useState<{ id: number; draft: Draft } | null>(null)

  const reload = useCallback(async () => {
    try {
      setTodos(await fetchTodos(list.id))
    } catch (e) {
      setError(messageOf(e))
    }
  }, [list.id])

  useEffect(() => {
    setTodos(null)
    setError(null)
    setEditing(null)
    setNewDraft({ title: '', notes: '', due: '', listId: list.id, tagIds: [] })
    void reload()
  }, [list.id, reload])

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

  async function onCreate(e: FormEvent) {
    e.preventDefault()
    const ok = await run(() =>
      createTodo(list.id, {
        title: newDraft.title,
        notes: newDraft.notes,
        due_at: fromLocalInputValue(newDraft.due),
        tag_ids: newDraft.tagIds,
      }),
    )
    if (ok) setNewDraft({ title: '', notes: '', due: '', listId: list.id, tagIds: [] })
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
    <section>
      <h2>{list.name}</h2>
      {error && <p role="alert" style={{ color: '#b91c1c' }}>{error}</p>}
      {todos === null ? (
        <p>加载中…</p>
      ) : (
        <ul style={{ listStyle: 'none', padding: 0, display: 'grid', gap: '0.75rem' }}>
          {todos.map((t) => (
            <li key={t.id}>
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
                <div style={{ display: 'flex', gap: '0.5rem', alignItems: 'flex-start' }}>
                  <input
                    type="checkbox"
                    checked={t.done}
                    aria-label={`完成：${t.title}`}
                    onChange={() => void run(() => updateTodo(t.id, { done: !t.done }))}
                  />
                  <div style={{ flex: 1 }}>
                    <div style={{ textDecoration: t.done ? 'line-through' : 'none' }}>{t.title}</div>
                    {t.notes && <div style={{ color: '#555', whiteSpace: 'pre-wrap' }}>{t.notes}</div>}
                    {t.tags.length > 0 && (
                      <div>{t.tags.map((tg) => <span key={tg.id} style={{ marginRight: '0.5rem', color: '#2563eb' }}>🏷 {tg.name}</span>)}</div>
                    )}
                    {t.due_at && <small style={{ color: '#666' }}>截止：{formatDue(t.due_at)}</small>}
                  </div>
                  <button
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
                    编辑
                  </button>
                  <button
                    onClick={() => {
                      if (window.confirm(`确定删除待办“${t.title}”吗？删除后无法恢复。`)) void run(() => deleteTodo(t.id))
                    }}
                  >
                    删除
                  </button>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
      <form onSubmit={onCreate} style={{ display: 'grid', gap: '0.5rem', marginTop: '1rem' }}>
        <input
          aria-label="新待办的标题"
          placeholder="要做什么？"
          value={newDraft.title}
          onChange={(e) => setNewDraft({ ...newDraft, title: e.target.value })}
          required
        />
        <textarea
          aria-label="备注"
          placeholder="备注（可选）"
          value={newDraft.notes}
          onChange={(e) => setNewDraft({ ...newDraft, notes: e.target.value })}
          rows={2}
        />
        <label>
          截止时刻（可选）{' '}
          <input type="datetime-local" value={newDraft.due} onChange={(e) => setNewDraft({ ...newDraft, due: e.target.value })} />
        </label>
        <TagPicker tags={tags} selected={newDraft.tagIds} onChange={(tagIds) => setNewDraft({ ...newDraft, tagIds })} />
        <button type="submit">添加待办</button>
      </form>
    </section>
  )
}
