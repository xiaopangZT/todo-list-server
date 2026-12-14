import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link, Navigate, Route, Routes } from 'react-router-dom'
import { ApiError, getHealth } from './api'
import { useAuth } from './auth'
import Account from './pages/Account'
import AuthForm from './pages/AuthForm'
import { fetchLists, type TodoList } from './lists'
import Lists from './pages/Lists'
import TagsPanel from './pages/TagsPanel'
import Todos from './pages/Todos'
import { fetchTags, type Tag } from './tags'
import type { DoneFilter } from './todos'

type Backend = { state: 'checking' } | { state: 'ok' } | { state: 'error'; message: string }

function Home() {
  const { user } = useAuth()
  const [backend, setBackend] = useState<Backend>({ state: 'checking' })
  const [lists, setLists] = useState<TodoList[] | null>(null)
  const [tags, setTags] = useState<Tag[]>([])
  const [selectedId, setSelectedId] = useState<number | 'all' | null>(null)
  const [tagFilter, setTagFilter] = useState<number | null>(null)
  const [doneFilter, setDoneFilter] = useState<DoneFilter>('all')
  const [loadError, setLoadError] = useState<string | null>(null)

  useEffect(() => {
    getHealth()
      .then((h) =>
        setBackend(h.status === 'ok' ? { state: 'ok' } : { state: 'error', message: `状态异常：${h.status}` }),
      )
      .catch((e: unknown) =>
        setBackend({ state: 'error', message: e instanceof ApiError ? e.message : '未知错误' }),
      )
  }, [])

  const reloadLists = useCallback(async () => {
    try {
      setLists(await fetchLists())
      setLoadError(null)
    } catch (e) {
      setLoadError(e instanceof ApiError ? e.message : '加载清单失败')
    }
  }, [])

  const reloadTags = useCallback(async () => {
    try {
      setTags(await fetchTags())
    } catch (e) {
      setLoadError(e instanceof ApiError ? e.message : '加载标签失败')
    }
  }, [])

  useEffect(() => {
    void reloadLists()
    void reloadTags()
  }, [reloadLists, reloadTags])

  // Deleting or renaming a tag changes todos too: remount the todo panel to reload them.
  const [todosVersion, setTodosVersion] = useState(0)
  const reloadTagsAndTodos = useCallback(async () => {
    await reloadTags()
    setTodosVersion((v) => v + 1)
  }, [reloadTags])

  // The selected list may have been deleted: fall back to the inbox.
  const selected: TodoList | 'all' | null =
    selectedId === 'all' ? 'all' : (lists?.find((l) => l.id === selectedId) ?? lists?.find((l) => l.is_inbox) ?? null)
  // The filtered tag may have been deleted: stop filtering by it.
  const activeTagId = tags.some((tg) => tg.id === tagFilter) ? tagFilter : null

  return (
    <section>
      <p>你好，{user?.username}。</p>
      {loadError && <p role="alert" style={{ color: '#b91c1c' }}>{loadError}</p>}
      {lists === null ? (
        <p>加载中…</p>
      ) : (
        <div style={{ display: 'grid', gridTemplateColumns: 'minmax(12rem, 1fr) 2fr', gap: '2rem' }}>
          <div style={{ display: 'grid', gap: '2rem', alignContent: 'start' }}>
            <Lists lists={lists} selectedId={selected === 'all' ? 'all' : (selected?.id ?? null)} onSelect={setSelectedId} onChanged={reloadLists} />
            <TagsPanel tags={tags} onChanged={reloadTagsAndTodos} />
          </div>
          {selected && (
            <Todos
              key={todosVersion}
              list={selected === 'all' ? null : selected}
              lists={lists}
              tags={tags}
              tagId={activeTagId}
              done={doneFilter}
              onTagChange={setTagFilter}
              onDoneChange={setDoneFilter}
              onChanged={reloadLists}
            />
          )}
        </div>
      )}
      <p style={{ color: '#666', fontSize: '0.85rem' }}>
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
          <Link to="/account">账号设置</Link>{' '}
          <button onClick={() => void logout()}>登出</button>
        </span>
      )}
    </header>
  )
}

export default function App() {
  const { user } = useAuth()
  return (
    <main style={{ fontFamily: 'system-ui, sans-serif', margin: '2rem auto', maxWidth: '60rem', padding: '0 1rem' }}>
      {user !== undefined && <Header />}
      <Routes>
        <Route path="/" element={<RequireLogin><Home /></RequireLogin>} />
        <Route path="/account" element={<RequireLogin><Account /></RequireLogin>} />
        <Route path="/login" element={<AuthForm mode="login" />} />
        <Route path="/register" element={<AuthForm mode="register" />} />
        <Route path="*" element={<NotFound />} />
      </Routes>
    </main>
  )
}
