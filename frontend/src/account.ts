import { api, post } from './api'

export const changePassword = (current_password: string, new_password: string) =>
  post<void>('/api/auth/password', { current_password, new_password })

/** Permanently deletes the account and all of its data. */
export const deleteAccount = (password: string) => api<void>('DELETE', '/api/auth/me', { password })
