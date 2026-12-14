import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { changePassword, deleteAccount } from '../account'
import { ApiError } from '../api'
import { useAuth } from '../auth'

function messageOf(e: unknown): string {
  return e instanceof ApiError ? e.message : '出错了，请稍后再试'
}

function ChangePassword() {
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [done, setDone] = useState(false)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setDone(false)
    try {
      await changePassword(current, next)
      setCurrent('')
      setNext('')
      setDone(true)
    } catch (err) {
      setError(messageOf(err))
    }
  }

  return (
    <form onSubmit={onSubmit} style={{ display: 'grid', gap: '0.5rem', maxWidth: '24rem' }}>
      <h2>修改密码</h2>
      <label>
        当前密码
        <input type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} required />
      </label>
      <label>
        新密码（至少 8 位）
        <input type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} required />
      </label>
      {error && <p role="alert" style={{ color: '#b91c1c' }}>{error}</p>}
      {done && <p role="status" style={{ color: '#15803d' }}>密码已修改，其他设备上的登录已全部退出。</p>}
      <button type="submit">修改密码</button>
    </form>
  )
}

function DeleteAccount() {
  const { user, accountDeleted } = useAuth()
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if (!window.confirm(`再确认一次：注销账号“${user?.username}”后，所有清单、标签和待办都会被永久删除，无法恢复。确定注销吗？`)) return
    try {
      await deleteAccount(password)
      accountDeleted()
    } catch (err) {
      setError(messageOf(err))
    }
  }

  return (
    <form onSubmit={onSubmit} style={{ display: 'grid', gap: '0.5rem', maxWidth: '24rem' }}>
      <h2 style={{ color: '#b91c1c' }}>注销账号</h2>
      <p role="note" style={{ border: '1px solid #b91c1c', padding: '0.5rem', color: '#b91c1c' }}>
        警告：注销会永久删除你的账号以及全部清单、标签和待办，<strong>无法恢复</strong>。需要再次输入密码确认。
      </p>
      <label>
        当前密码
        <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
      </label>
      {error && <p role="alert" style={{ color: '#b91c1c' }}>{error}</p>}
      <button type="submit" style={{ color: '#fff', background: '#b91c1c' }}>永久注销账号</button>
    </form>
  )
}

export default function Account() {
  return (
    <section style={{ display: 'grid', gap: '2rem' }}>
      <p><Link to="/">← 返回待办</Link></p>
      <ChangePassword />
      <DeleteAccount />
    </section>
  )
}
