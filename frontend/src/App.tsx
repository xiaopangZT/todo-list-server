import { ClipboardList, LogOut, Plus, Settings as SettingsIcon, UserRound } from 'lucide-react'
import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { Link, Navigate, Route, Routes } from 'react-router-dom'
import { ApiError, getHealth } from './api'
import { useAuth } from './auth'
import AuthForm from './pages/AuthForm'
import { fetchLists, type TodoList } from './lists'
import AddTodoDialog from './pages/AddTodoDialog'
import Lists from './pages/Lists'
import Settings from './pages/Settings'
import TagsPanel from './pages/TagsPanel'
import Todos from './pages/Todos'
import { fetchTags, type Tag } from './tags'
import type { DoneFilter } from './todos'

type Backend = { state: 'checking' } | { state: 'ok' } | { state: 'error'; message: string }

function Home() {
  const [backend, setBackend] = useState<Backend>({ state: 'checking' })
  const [lists, setLists] = useState<TodoList[] | null>(null)
  const [tags, setTags] = useState<Tag[]>([])
  const [selectedId, setSelectedId] = useState<number | 'all' | null>(null)
  const [tagFilter, setTagFilter] = useState<number | null>(null)
  const [doneFilter, setDoneFilter] = useState<DoneFilter>('all')
  const [adding, setAdding] = useState(false)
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
      {loadError && <p role="alert" className="msg-error">{loadError}</p>}
      {lists === null ? (
        <p className="muted">加载中…</p>
      ) : (
        <div className="home">
          <div className="sidebar">
            <button className="btn btn-primary add-task" onClick={() => setAdding(true)}>
              <Plus size={18} />添加任务
            </button>
            <Lists lists={lists} selectedId={selected === 'all' ? 'all' : (selected?.id ?? null)} onSelect={setSelectedId} onChanged={reloadLists} />
            <TagsPanel tags={tags} onChanged={reloadTagsAndTodos} />
            <p className="muted backend-status">
              后端连接：
              {backend.state === 'checking' && '检查中…'}
              {backend.state === 'ok' && '正常'}
              {backend.state === 'error' && `失败（${backend.message}）`}
            </p>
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
      {lists && (
        <AddTodoDialog
          open={adding}
          lists={lists}
          tags={tags}
          defaultListId={selected && selected !== 'all' ? selected.id : (lists.find((l) => l.is_inbox)?.id ?? lists[0]?.id ?? 0)}
          onClose={() => setAdding(false)}
          onCreated={async () => {
            await reloadLists()
            setTodosVersion((v) => v + 1)
          }}
        />
      )}
    </section>
  )
}

/** Slow, soft colour fields in the empty margins; purely decorative and static when motion is reduced. */
function Backdrop() {
  return (
    <div className="bg" aria-hidden="true">
      <span className="orb orb-a" />
      <span className="orb orb-b" />
      <span className="orb orb-c" />
      <span className="orb orb-d" />
    </div>
  )
}

function NotFound() {
  return (
    <section className="page-narrow stack">
      <h1>页面不存在</h1>
      <p><Link to="/">回到首页</Link></p>
    </section>
  )
}

/** Sends visitors who are not logged in to the login page. */
function RequireLogin({ children }: { children: ReactNode }) {
  const { user } = useAuth()
  if (user === undefined) return <p className="muted">加载中…</p>
  if (user === null) return <Navigate to="/login" replace />
  return children
}

function Header() {
  const { user, logout } = useAuth()
  return (
    <header className="topbar">
      <Link to="/" className="brand"><ClipboardList size={22} />待办清单</Link>
      {user && (
        <div className="topbar-tools">
          <span className="who">
            <UserRound size={16} />当前用户：<span data-testid="current-user">{user.username}</span>
          </span>
          <Link to="/settings" className="btn"><SettingsIcon size={16} />设置</Link>
          <button className="btn" onClick={() => void logout()}><LogOut size={16} />登出</button>
        </div>
      )}
    </header>
  )
}

export default function App() {
  const { user } = useAuth()
  return (
    <>
    <Backdrop />
    <main className="shell">
      {user !== undefined && <Header />}
      <Routes>
        <Route path="/" element={<RequireLogin><Home /></RequireLogin>} />
        <Route path="/settings" element={<RequireLogin><Settings /></RequireLogin>} />
        <Route path="/account" element={<Navigate to="/settings" replace />} />
        <Route path="/login" element={<AuthForm mode="login" />} />
        <Route path="/register" element={<AuthForm mode="register" />} />
        <Route path="*" element={<NotFound />} />
      </Routes>
    </main>
    </>
  )
}
