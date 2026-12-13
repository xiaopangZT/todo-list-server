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
      <h2>我的标签</h2>
      {error && <p role="alert" style={{ color: '#b91c1c' }}>{error}</p>}
      {tags.length === 0 && <p style={{ color: '#666' }}>还没有标签。</p>}
      <ul style={{ listStyle: 'none', padding: 0, display: 'grid', gap: '0.5rem' }}>
        {tags.map((tg) => (
          <li key={tg.id} style={{ display: 'flex', gap: '0.5rem', alignItems: 'center' }}>
            {editing?.id === tg.id ? (
              <form onSubmit={onRename} style={{ display: 'flex', gap: '0.5rem' }}>
                <input
                  autoFocus
                  value={editing.name}
                  onChange={(e) => setEditing({ id: tg.id, name: e.target.value })}
                  aria-label="新的标签名"
                />
                <button type="submit">保存</button>
                <button type="button" onClick={() => setEditing(null)}>取消</button>
              </form>
            ) : (
              <>
                <span style={{ flex: 1 }}>🏷 {tg.name}</span>
                <button onClick={() => setEditing({ id: tg.id, name: tg.name })}>重命名</button>
                <button onClick={() => void onDelete(tg)}>删除</button>
              </>
            )}
          </li>
        ))}
      </ul>
      <form onSubmit={onCreate} style={{ display: 'flex', gap: '0.5rem', marginTop: '1rem' }}>
        <input
          value={newName}
          onChange={(e) => setNewName(e.target.value)}
          placeholder="新标签的名字"
          aria-label="新标签的名字"
          required
        />
        <button type="submit">新建标签</button>
      </form>
    </section>
  )
}
