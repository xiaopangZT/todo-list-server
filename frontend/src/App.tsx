import { useEffect, useState } from 'react'
import { Link, Route, Routes } from 'react-router-dom'
import { ApiError, getHealth } from './api'

type Backend = { state: 'checking' } | { state: 'ok' } | { state: 'error'; message: string }

function Home() {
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

export default function App() {
  return (
    <main style={{ fontFamily: 'system-ui, sans-serif', margin: '2rem auto', maxWidth: '40rem', padding: '0 1rem' }}>
      <Routes>
        <Route path="/" element={<Home />} />
        <Route path="*" element={<NotFound />} />
      </Routes>
    </main>
  )
}
