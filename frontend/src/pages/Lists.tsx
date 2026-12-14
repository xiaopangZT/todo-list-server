import { Folder, Inbox, Layers, Pencil, Plus, Trash2 } from 'lucide-react'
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
      <div className="section-head"><h2>我的清单</h2></div>
      {error && <p role="alert" className="msg-error" style={{ marginBottom: '0.5rem' }}>{error}</p>}
      <ul className="nav">
        <li className="nav-row">
          <button className="nav-item" onClick={() => onSelect('all')} aria-current={selectedId === 'all'}>
            <Layers size={16} />
            <span className="nav-name">全部清单</span>
          </button>
        </li>
        {lists.map((l) => (
          <li key={l.id} className="nav-row">
            {editing?.id === l.id ? (
              <form onSubmit={onRename} className="rename-form">
                <input
                  autoFocus
                  value={editing.name}
                  onChange={(e) => setEditing({ id: l.id, name: e.target.value })}
                  aria-label="新的清单名"
                />
                <button type="submit" className="btn btn-primary">保存</button>
                <button type="button" className="btn" onClick={() => setEditing(null)}>取消</button>
              </form>
            ) : (
              <>
                <button className="nav-item" onClick={() => onSelect(l.id)} aria-current={l.id === selectedId}>
                  {l.is_inbox ? <Inbox size={16} /> : <Folder size={16} />}
                  <span className="nav-name">{l.name}</span>
                  <span className="count">{l.todo_count}</span>
                </button>
                <button className="btn btn-ghost btn-icon" aria-label="重命名" title="重命名" onClick={() => setEditing({ id: l.id, name: l.name })}>
                  <Pencil size={15} />
                </button>
                {!l.is_inbox && (
                  <button className="btn btn-ghost btn-icon is-danger" aria-label="删除" title="删除" onClick={() => void onDelete(l)}>
                    <Trash2 size={15} />
                  </button>
                )}
              </>
            )}
          </li>
        ))}
      </ul>
      <form onSubmit={onCreate} className="add-form">
        <input
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="新清单的名字"
          aria-label="新清单的名字"
          required
        />
        <button type="submit" className="btn"><Plus size={15} />新建清单</button>
      </form>
    </section>
  )
}
