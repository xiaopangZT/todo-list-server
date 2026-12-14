import { Pencil, Plus, Tag as TagIcon, Trash2 } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { ApiError } from '../api'
import { createTag, deleteTag, renameTag, type Tag } from '../tags'

function messageOf(e: unknown): string {
  return e instanceof ApiError ? e.message : '出错了，请稍后再试'
}

interface Props {
  tags: Tag[]
  /** Called after any change so the parent can reload tags and todos. */
  onChanged: () => Promise<void> | void
}

export default function TagsPanel({ tags, onChanged }: Props) {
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
    if (await run(() => createTag(newName))) setNewName('')
  }

  async function onRename(e: FormEvent) {
    e.preventDefault()
    if (!editing) return
    if (await run(() => renameTag(editing.id, editing.name))) setEditing(null)
  }

  async function onDelete(tag: Tag) {
    if (!window.confirm(`删除标签“${tag.name}”会把它从所有待办上移除，待办本身会保留。确定删除吗？`)) return
    await run(() => deleteTag(tag.id))
  }

  return (
    <section>
      <div className="section-head"><h2>我的标签</h2></div>
      {error && <p role="alert" className="msg-error" style={{ marginBottom: '0.5rem' }}>{error}</p>}
      {tags.length === 0 && <p className="muted" style={{ padding: '0 0.75rem' }}>还没有标签。在下面输入名字，新建第一个。</p>}
      <ul className="nav">
        {tags.map((tg) => (
          <li key={tg.id} className="nav-row">
            {editing?.id === tg.id ? (
              <form onSubmit={onRename} className="rename-form">
                <input
                  autoFocus
                  value={editing.name}
                  onChange={(e) => setEditing({ id: tg.id, name: e.target.value })}
                  aria-label="新的标签名"
                />
                <button type="submit" className="btn btn-primary">保存</button>
                <button type="button" className="btn" onClick={() => setEditing(null)}>取消</button>
              </form>
            ) : (
              <>
                <span className="nav-tag"><TagIcon size={15} />{tg.name}</span>
                <button className="btn btn-ghost btn-icon" aria-label="重命名" title="重命名" onClick={() => setEditing({ id: tg.id, name: tg.name })}>
                  <Pencil size={15} />
                </button>
                <button className="btn btn-ghost btn-icon is-danger" aria-label="删除" title="删除" onClick={() => void onDelete(tg)}>
                  <Trash2 size={15} />
                </button>
              </>
            )}
          </li>
        ))}
      </ul>
      <form onSubmit={onCreate} className="add-form">
        <input
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="新标签的名字"
          aria-label="新标签的名字"
          required
        />
        <button type="submit" className="btn"><Plus size={15} />新建标签</button>
      </form>
    </section>
  )
}
