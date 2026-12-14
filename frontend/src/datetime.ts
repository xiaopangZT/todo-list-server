// Due times travel as RFC 3339 (UTC) and are shown/entered in the browser's time zone.

const pad = (n: number) => String(n).padStart(2, '0')

/** "2026-12-25T10:00:00Z" -> "2026-12-25T18:00" in the browser's zone (for <input type="datetime-local">). */
export function toLocalInputValue(iso: string | null): string {
  if (!iso) return ''
  const d = new Date(iso)
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** "2026-12-25T18:00" typed in the browser's zone -> RFC 3339 UTC; '' -> null. */
export function fromLocalInputValue(value: string): string | null {
  if (!value) return null
  return new Date(value).toISOString()
}

export function formatDue(iso: string): string {
  return new Date(iso).toLocaleString([], { year: 'numeric', month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}

export type DueStatus = 'overdue' | 'today' | null

/**
 * "Overdue" (past the due time, not done) and "due today" (same calendar day as
 * now) are judged in the browser's current time zone. Done todos get no marker.
 */
export function dueStatus(dueAt: string | null, done: boolean, now: Date = new Date()): DueStatus {
  if (!dueAt || done) return null
  const due = new Date(dueAt)
  if (due.getTime() < now.getTime()) return 'overdue'
  const sameDay =
    due.getFullYear() === now.getFullYear() && due.getMonth() === now.getMonth() && due.getDate() === now.getDate()
  return sameDay ? 'today' : null
}
