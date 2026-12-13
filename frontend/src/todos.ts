import { del, get, patch, post } from './api'

export interface Todo {
  id: number
  list_id: number
  title: string
  notes: string
  done: boolean
  /** RFC 3339 in UTC, or null */
  due_at: string | null
  created_at: string
}

export interface TodoEdit {
  title?: string
  notes?: string
  done?: boolean
  list_id?: number
  /** RFC 3339; null clears the due time */
  due_at?: string | null
}

export const fetchTodos = (listId: number) =>
  get<{ todos: Todo[] }>(`/api/lists/${listId}/todos`).then((r) => r.todos)
export const createTodo = (listId: number, input: { title: string; notes?: string; due_at?: string | null }) =>
  post<{ todo: Todo }>(`/api/lists/${listId}/todos`, input).then((r) => r.todo)
export const updateTodo = (id: number, edit: TodoEdit) =>
  patch<{ todo: Todo }>(`/api/todos/${id}`, edit).then((r) => r.todo)
export const deleteTodo = (id: number) => del(`/api/todos/${id}`)
