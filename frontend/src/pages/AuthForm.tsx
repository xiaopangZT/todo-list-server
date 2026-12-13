import { useState, type FormEvent } from 'react'
import { Link, Navigate } from 'react-router-dom'
import { ApiError } from '../api'
import { useAuth } from '../auth'

interface Props {
  mode: 'login' | 'register'
}

const copy = {
  login: { title: '登录', submit: '登录', other: '还没有账号？去注册', otherTo: '/register', autocomplete: 'current-password' },
  register: { title: '注册', submit: '注册', other: '已有账号？去登录', otherTo: '/login', autocomplete: 'new-password' },
} as const

export default function AuthForm({ mode }: Props) {
  const { user, notice, login, register } = useAuth()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const t = copy[mode]

  if (user) return <Navigate to="/" replace />

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setBusy(true)
    try {
      await (mode === 'login' ? login : register)(username, password)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '出错了，请稍后再试')
    } finally {
      setBusy(false)
    }
  }

  return (
    <section>
      <h1>{t.title}</h1>
      {mode === 'login' && notice && <p role="status" style={{ color: '#b45309' }}>{notice}</p>}
      <form onSubmit={onSubmit} style={{ display: 'grid', gap: '0.75rem' }}>
        <label>
          用户名（3 到 32 个字符）
          <input
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            required
            style={{ display: 'block', width: '100%' }}
          />
        </label>
        <label>
          密码{mode === 'register' && '（至少 8 位）'}
          <input
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete={t.autocomplete}
            required
            style={{ display: 'block', width: '100%' }}
          />
        </label>
        {error && <p role="alert" style={{ color: '#b91c1c', margin: 0 }}>{error}</p>}
        <button type="submit" disabled={busy}>{busy ? '请稍候…' : t.submit}</button>
      </form>
      <p><Link to={t.otherTo}>{t.other}</Link></p>
    </section>
  )
}
