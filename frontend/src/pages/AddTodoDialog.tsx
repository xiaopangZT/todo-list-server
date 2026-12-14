import { Plus, X } from 'lucide-react'
import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ApiError } from '../api'
import { fromLocalInputValue } from '../datetime'
import type { TodoList } from '../lists'
import type { Tag } from '../tags'
import { createTodo } from '../todos'
import { emptyDraft, TodoFields, type Draft } from './todoForm'

interface Props {
  open: boolean
  lists: TodoList[]
  tags: Tag[]
  /** List preselected in the form: the one being viewed, or the inbox */
  defaultListId: number
  onClose: () => void
  /** Called after the task was saved */
  onCreated: () => Promise<void> | void
}

/** "Add a task" as a modal dialog (native <dialog>: focus is trapped, Esc closes). */
export default function AddTodoDialog({ open, lists, tags, defaultListId, onClose, onCreated }: Props) {
  const ref = useRef<HTMLDialogElement>(null)
  const [draft, setDraft] = useState<Draft>(emptyDraft(defaultListId))
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    const d = ref.current
    if (!d) return
    if (open && !d.open) {
      setDraft(emptyDraft(defaultListId))
      setError(null)
      d.showModal()
    } else if (!open && d.open) {
      d.close()
    }
  }, [open, defaultListId])

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      await createTodo(draft.listId, {
        title: draft.title,
        notes: draft.notes,
        due_at: fromLocalInputValue(draft.due),
        tag_ids: draft.tagIds,
      })
      await onCreated()
      onClose()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '出错了，请稍后再试')
    } finally {
      setBusy(false)
    }
  }

  return (
    <dialog
      ref={ref}
      className="modal"
      aria-labelledby="add-todo-title"
      onClose={onClose}
      onClick={(e) => {
        if (e.target === ref.current) onClose() // a click on the dimmed backdrop
      }}
    >
      <form onSubmit={onSubmit} className="modal-body">
        <div className="modal-head">
          <h2 id="add-todo-title"><Plus size={18} />添加任务</h2>
          <button type="button" className="btn btn-ghost btn-icon" onClick={onClose} aria-label="关闭"><X size={18} /></button>
        </div>
        <TodoFields draft={draft} lists={lists} tags={tags} titleLabel="新待办的标题" onChange={setDraft} />
        {error && <p role="alert" className="msg-error">{error}</p>}
        <div className="btn-row modal-actions">
          <button type="button" className="btn" onClick={onClose}>取消</button>
          <button type="submit" className="btn btn-primary" disabled={busy}>添加</button>
        </div>
      </form>
    </dialog>
  )
}
