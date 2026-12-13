import { useEffect, useState, type ReactNode } from 'react'
import { Link, Navigate, Route, Routes } from 'react-router-dom'
import { ApiError, getHealth } from './api'
import { useAuth } from './auth'
import AuthForm from './pages/AuthForm'
import Lists from './pages/Lists'

type Backend = { state: 'checking' } | { state: 'ok' } | { state: 'error'; message: string }

function Home() {
  const { user } = useAuth()
  const [backend, setBackend] = useState<Backend>({ state: 'checking' })

  useEffect(() => {
    getHealth()
      .then((h) =>
        setBackend(h.status === 'ok' ? { state: 'ok' } : { state: 'error', message: `状态异常：${h.status}` }),
      )
      .catch((e: unknown) =>
        setBackend({ state: 'error', message: e instanceof ApiError ? e.message : '未知错误' }),
      )
  }, [])

  return (
    <section>
      <h1>待办清单</h1>
      <p>你好，{user?.username}。</p>
      <Lists />
      <p>
        后端连接：
        {backend.state === 'checking' && '检查中…'}
        {backend.state === 'ok' && '正常'}
        {backend.state === 'error' && `失败（${backend.message}）`}
      </p>
    </section>
  )
}

function NotFound() {
  return (
    <section>
      <h1>页面不存在</h1>
      <Link to="/">回到首页</Link>
    </section>
  )
}

/** Sends visitors who are not logged in to the login page. */
function RequireLogin({ children }: { children: ReactNode }) {
  const { user } = useAuth()
  if (user === undefined) return <p>加载中…</p>
  if (user === null) return <Navigate to="/login" replace />
  return children
}

function Header() {
  const { user, logout } = useAuth()
  return (
    <header style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', borderBottom: '1px solid #ddd', paddingBottom: '0.5rem' }}>
      <strong>待办清单</strong>
      {user && (
        <span>
          当前用户：<span data-testid="current-user">{user.username}</span>{' '}
          <button onClick={() => void logout()}>登出</button>
        </span>
      )}
    </header>
  )
}

export default function App() {
  const { user } = useAuth()
  return (
    <main style={{ fontFamily: 'system-ui, sans-serif', margin: '2rem auto', maxWidth: '40rem', padding: '0 1rem' }}>
      {user !== undefined && <Header />}
      <Routes>
        <Route path="/" element={<RequireLogin><Home /></RequireLogin>} />
        <Route path="/login" element={<AuthForm mode="login" />} />
        <Route path="/register" element={<AuthForm mode="register" />} />
        <Route path="*" element={<NotFound />} />
      </Routes>
    </main>
  )
}
