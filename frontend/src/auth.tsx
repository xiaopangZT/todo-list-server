import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { get, post, setUnauthorizedHandler, type User } from './api'

interface AuthState {
  /** undefined while the first /me request is in flight */
  user: User | null | undefined
  /** Why the user was sent back to the login page, if they were */
  notice: string | null
  login: (username: string, password: string) => Promise<void>
  register: (username: string, password: string) => Promise<void>
  logout: () => Promise<void>
  /** Call after the server deleted the account: ends the local session and says why. */
  accountDeleted: () => void
}

const AuthContext = createContext<AuthState | null>(null)

const EXPIRED_NOTICE = '登录已过期，请重新登录'
const DELETED_NOTICE = '账号及其全部数据已注销'

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null | undefined>(undefined)
  const [notice, setNotice] = useState<string | null>(null)

  useEffect(() => {
    setUnauthorizedHandler((code) => {
      setUser((current) => {
        if (code === 'session_expired' || current) setNotice(EXPIRED_NOTICE)
        return null
      })
    })
    get<{ user: User }>('/api/auth/me')
      .then((r) => setUser(r.user))
      .catch(() => setUser((u) => (u === undefined ? null : u)))
  }, [])

  const login = useCallback(async (username: string, password: string) => {
    const r = await post<{ user: User }>('/api/auth/login', { username, password })
    setNotice(null)
    setUser(r.user)
  }, [])

  const register = useCallback(async (username: string, password: string) => {
    const r = await post<{ user: User }>('/api/auth/register', { username, password })
    setNotice(null)
    setUser(r.user)
  }, [])

  const logout = useCallback(async () => {
    try {
      await post('/api/auth/logout')
    } finally {
      setNotice(null)
      setUser(null)
    }
  }, [])

  const accountDeleted = useCallback(() => {
    setNotice(DELETED_NOTICE)
    setUser(null)
  }, [])

  const value = useMemo(
    () => ({ user, notice, login, register, logout, accountDeleted }),
    [user, notice, login, register, logout, accountDeleted],
  )
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
