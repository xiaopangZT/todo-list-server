import { del, get, patch, post } from './api'
import type { Tag } from './tags'

export interface Todo {
  id: number
  list_id: number
  title: string
  notes: string
  done: boolean
  /** RFC 3339 in UTC, or null */
  due_at: string | null
  created_at: string
  tags: Tag[]
}

export interface TodoEdit {
  title?: string
  notes?: string
  done?: boolean
  list_id?: number
  /** RFC 3339; null clears the due time */
  due_at?: string | null
  /** The complete set of tags the todo should have */
  tag_ids?: number[]
}

export type DoneFilter = 'all' | 'open' | 'done'

export interface TodoFilter {
  listId: number | null
  tagId: number | null
  done: DoneFilter
}

/** The user's todos matching every filter that is set, earliest due time first, undated last. */
export const fetchTodos = (f: TodoFilter) => {
  const q = new URLSearchParams()
  if (f.listId !== null) q.set('list_id', String(f.listId))
  if (f.tagId !== null) q.set('tag_id', String(f.tagId))
  if (f.done !== 'all') q.set('done', f.done === 'done' ? 'true' : 'false')
  const qs = q.toString()
  return get<{ todos: Todo[] }>(`/api/todos${qs ? `?${qs}` : ''}`).then((r) => r.todos)
}
export const createTodo = (listId: number, input: { title: string; notes?: string; due_at?: string | null; tag_ids?: number[] }) =>
  post<{ todo: Todo }>(`/api/lists/${listId}/todos`, input).then((r) => r.todo)
export const updateTodo = (id: number, edit: TodoEdit) =>
  patch<{ todo: Todo }>(`/api/todos/${id}`, edit).then((r) => r.todo)
export const deleteTodo = (id: number) => del(`/api/todos/${id}`)
