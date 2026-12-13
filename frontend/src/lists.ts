import { del, get, post, put } from './api'

export interface TodoList {
  id: number
  name: string
  is_inbox: boolean
  todo_count: number
}

export const fetchLists = () => get<{ lists: TodoList[] }>('/api/lists').then((r) => r.lists)
export const createList = (name: string) => post<{ list: TodoList }>('/api/lists', { name }).then((r) => r.list)
export const renameList = (id: number, name: string) =>
  put<{ list: TodoList }>(`/api/lists/${id}`, { name }).then((r) => r.list)
/** confirmed must be true to delete a list that still has todos. */
export const deleteList = (id: number, confirmed: boolean) =>
  del(`/api/lists/${id}${confirmed ? '?confirm=true' : ''}`)
