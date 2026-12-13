import { del, get, post, put } from './api'

export interface Tag {
  id: number
  name: string
}

export const fetchTags = () => get<{ tags: Tag[] }>('/api/tags').then((r) => r.tags)
export const createTag = (name: string) => post<{ tag: Tag }>('/api/tags', { name }).then((r) => r.tag)
export const renameTag = (id: number, name: string) =>
  put<{ tag: Tag }>(`/api/tags/${id}`, { name }).then((r) => r.tag)
export const deleteTag = (id: number) => del(`/api/tags/${id}`)
