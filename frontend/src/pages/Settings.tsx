import { ArrowLeft, KeyRound, TriangleAlert, Type } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { Link } from 'react-router-dom'
import { changePassword, deleteAccount } from '../account'
import { ApiError } from '../api'
import { useAuth } from '../auth'
import { FontSizeControl } from '../fontsize'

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
    <form onSubmit={onSubmit} className="panel">
      <h2><KeyRound size={18} />修改密码</h2>
      <label className="field">
        当前密码
        <input type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} required />
      </label>
      <label className="field">
        新密码（至少 8 位）
        <input type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} required />
      </label>
      {error && <p role="alert" className="msg-error">{error}</p>}
      {done && <p role="status" className="msg-ok">密码已修改，其他设备上的登录已全部退出。</p>}
      <div><button type="submit" className="btn btn-primary">修改密码</button></div>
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
    <form onSubmit={onSubmit} className="panel panel-danger">
      <h2><TriangleAlert size={18} />注销账号</h2>
      <p role="note" className="warning">
        注销会永久删除你的账号以及全部清单、标签和待办，<strong>无法恢复</strong>。需要再次输入密码确认。
      </p>
      <label className="field">
        当前密码
        <input type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} required />
      </label>
      {error && <p role="alert" className="msg-error">{error}</p>}
      <div><button type="submit" className="btn btn-danger">永久注销账号</button></div>
    </form>
  )
}

function Appearance() {
  return (
    <section className="panel">
      <h2><Type size={18} />字号</h2>
      <p className="muted">调整整个页面的文字大小，设置只保存在这个浏览器里。</p>
      <div><FontSizeControl /></div>
      <p className="font-sample">待办清单示例文字：完成周报，下午三点开会。</p>
    </section>
  )
}

export default function Settings() {
  return (
    <section className="page-settings">
      <div className="page-title">
        <Link to="/" className="btn btn-ghost"><ArrowLeft size={16} />返回待办</Link>
        <h1>设置</h1>
      </div>
      <Appearance />
      <ChangePassword />
      <DeleteAccount />
    </section>
  )
}
