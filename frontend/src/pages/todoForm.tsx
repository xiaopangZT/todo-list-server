import type { TodoList } from '../lists'
import type { Tag } from '../tags'

/** What the todo form edits; `due` is the value of an <input type="datetime-local"> ('' = none). */
export interface Draft {
  title: string
  notes: string
  due: string
  listId: number
  tagIds: number[]
}

export const emptyDraft = (listId: number): Draft => ({ title: '', notes: '', due: '', listId, tagIds: [] })

export function TagPicker({ tags, selected, onChange }: { tags: Tag[]; selected: number[]; onChange: (ids: number[]) => void }) {
  if (tags.length === 0) return null
  return (
    <fieldset className="tag-picker">
      <legend>标签</legend>
      {tags.map((tg) => (
        <label key={tg.id}>
          <input
            type="checkbox"
            checked={selected.includes(tg.id)}
            onChange={(e) => onChange(e.target.checked ? [...selected, tg.id] : selected.filter((id) => id !== tg.id))}
          />
          {tg.name}
        </label>
      ))}
    </fieldset>
  )
}

/** The fields shared by "add a task" and "edit a task". */
export function TodoFields({ draft, lists, tags, titleLabel, onChange }: {
  draft: Draft
  lists: TodoList[]
  tags: Tag[]
  titleLabel: string
  onChange: (d: Draft) => void
}) {
  return (
    <>
      <input aria-label={titleLabel} placeholder="要做什么？" value={draft.title} onChange={(e) => onChange({ ...draft, title: e.target.value })} required />
      <textarea aria-label="备注" placeholder="备注（可选）" value={draft.notes} onChange={(e) => onChange({ ...draft, notes: e.target.value })} rows={3} />
      <div className="field-row">
        <label className="field">
          所属清单
          <select value={draft.listId} onChange={(e) => onChange({ ...draft, listId: Number(e.target.value) })}>
            {lists.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
          </select>
        </label>
        <label className="field">
          截止时刻（可选）
          <input type="datetime-local" value={draft.due} onChange={(e) => onChange({ ...draft, due: e.target.value })} />
        </label>
      </div>
      <TagPicker tags={tags} selected={draft.tagIds} onChange={(tagIds) => onChange({ ...draft, tagIds })} />
    </>
  )
}
