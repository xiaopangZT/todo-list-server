import { useState, type FormEvent } from 'react'
import { ApiError } from '../api'
import { createList, deleteList, renameList, type TodoList } from '../lists'

function messageOf(e: unknown): string {
  return e instanceof ApiError ? e.message : '出错了，请稍后再试'
}

interface Props {
  lists: TodoList[]
  /** A list id, or 'all' for the todos of every list */
  selectedId: number | 'all' | null
  onSelect: (id: number | 'all') => void
  /** Called after any change so the parent can reload. */
  onChanged: () => Promise<void> | void
}

export default function Lists({ lists, selectedId, onSelect, onChanged }: Props) {
  const [error, setError] = useState<string | null>(null)
  const [newName, setNewName] = useState('')
  const [editing, setEditing] = useState<{ id: number; name: string } | null>(null)

  async function run(action: () => Promise<unknown>) {
    setError(null)
    try {
      await action()
      await onChanged()
      return true
    } catch (e) {
      setError(messageOf(e))
      return false
    }
  }

  async function onCreate(e: FormEvent) {
    e.preventDefault()
    if (await run(() => createList(newName))) setNewName('')
  }

  async function onRename(e: FormEvent) {
    e.preventDefault()
    if (!editing) return
    if (await run(() => renameList(editing.id, editing.name))) setEditing(null)
  }

  async function onDelete(list: TodoList) {
    const message =
      list.todo_count > 0
        ? `清单“${list.name}”里有 ${list.todo_count} 条待办。删除清单会把这些待办一并永久删除，无法恢复。确定删除吗？`
        : `确定删除清单“${list.name}”吗？`
    if (!window.confirm(message)) return
    await run(() => deleteList(list.id, list.todo_count > 0))
  }

  return (
    <section>
      <h2>我的清单</h2>
      {error && <p role="alert" style={{ color: '#b91c1c' }}>{error}</p>}
      <ul style={{ listStyle: 'none', padding: 0, display: 'grid', gap: '0.5rem' }}>
        <li>
          <button
            onClick={() => onSelect('all')}
            aria-current={selectedId === 'all'}
            style={{ width: '100%', textAlign: 'left', fontWeight: selectedId === 'all' ? 700 : 400 }}
          >
            全部清单
          </button>
        </li>
        {lists.map((l) => (
          <li key={l.id} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
            {editing?.id === l.id ? (
              <form onSubmit={onRename} style={{ display: 'flex', gap: '0.5rem' }}>
                <input
                  autoFocus
                  value={editing.name}
                  onChange={(e) => setEditing({ id: l.id, name: e.target.value })}
                  aria-label="新的清单名"
                />
                <button type="submit">保存</button>
                <button type="button" onClick={() => setEditing(null)}>取消</button>
              </form>
            ) : (
              <>
                <button
                  onClick={() => onSelect(l.id)}
                  aria-current={l.id === selectedId}
                  style={{ flex: 1, textAlign: 'left', fontWeight: l.id === selectedId ? 700 : 400 }}
                >
                  {l.name} <small style={{ color: '#666' }}>（{l.todo_count}）</small>
                </button>
                {!l.is_inbox && (
                  <>
                    <button onClick={() => setEditing({ id: l.id, name: l.name })}>重命名</button>
                    <button onClick={() => void onDelete(l)}>删除</button>
                  </>
                )}
              </>
            )}
          </li>
        ))}
      </ul>
      <form onSubmit={onCreate} style={{ display: 'flex', gap: '0.5rem', marginTop: '1rem' }}>
        <input
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="新清单的名字"
          aria-label="新清单的名字"
          required
        />
        <button type="submit">新建清单</button>
      </form>
    </section>
  )
}
