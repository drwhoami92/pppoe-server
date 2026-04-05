import React, { useState, useCallback, useRef, useEffect } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import {
  Area, AreaChart, CartesianGrid, XAxis, YAxis, Tooltip, ResponsiveContainer, Legend
} from 'recharts'
import { format, formatDistanceToNow } from 'date-fns'
import * as api from './api'
import { useWebSocket, WSMessage } from './useWebSocket'
import type { SystemStats, Profile } from './api'

// ─── Icons (inline SVG) ───────────────────────────────────────────────────────
const Icon = {
  dashboard: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="3" y="3" width="7" height="7" /><rect x="14" y="3" width="7" height="7" /><rect x="14" y="14" width="7" height="7" /><rect x="3" y="14" width="7" height="7" /></svg>,
  users: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2" /><circle cx="9" cy="7" r="4" /><path d="M23 21v-2a4 4 0 0 0-3-3.87" /><path d="M16 3.13a4 4 0 0 1 0 7.75" /></svg>,
  sessions: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M18 20V10" /><path d="M12 20V4" /><path d="M6 20v-6" /></svg>,
  pools: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><ellipse cx="12" cy="5" rx="9" ry="3" /><path d="M21 12c0 1.66-4 3-9 3s-9-1.34-9-3" /><path d="M3 5v14c0 1.66 4 3 9 3s9-1.34 9-3V5" /></svg>,
  profiles: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><polygon points="13 2 3 14 12 14 11 22 21 10 12 10 13 2" /></svg>,
  logs: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" /><polyline points="14 2 14 8 20 8" /><line x1="16" y1="13" x2="8" y2="13" /><line x1="16" y1="17" x2="8" y2="17" /><polyline points="10 9 9 9 8 9" /></svg>,
  plus: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><line x1="12" y1="5" x2="12" y2="19" /><line x1="5" y1="12" x2="19" y2="12" /></svg>,
  search: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><circle cx="11" cy="11" r="8" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></svg>,
  kick: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4" /><polyline points="16 17 21 12 16 7" /><line x1="21" y1="12" x2="9" y2="12" /></svg>,
  refresh: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><polyline points="23 4 23 10 17 10" /><path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10" /></svg>,
  trash: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><polyline points="3 6 5 6 21 6" /><path d="M19 6l-1 14H6L5 6" /><path d="M10 11v6" /><path d="M14 11v6" /><path d="M9 6V4h6v2" /></svg>,
  pause: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="6" y="4" width="4" height="16" /><rect x="14" y="4" width="4" height="16" /></svg>,
  play: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><polygon points="5 3 19 12 5 21 5 3" /></svg>,
  chevron: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><polyline points="9 18 15 12 9 6" /></svg>,
  network: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><rect x="2" y="2" width="6" height="6" /><rect x="16" y="2" width="6" height="6" /><rect x="9" y="16" width="6" height="6" /><path d="M5 8v3a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V8" /><line x1="12" y1="12" x2="12" y2="16" /></svg>,
  up: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><line x1="12" y1="19" x2="12" y2="5" /><polyline points="5 12 12 5 19 12" /></svg>,
  down: <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2"><line x1="12" y1="5" x2="12" y2="19" /><polyline points="19 12 12 19 5 12" /></svg>,
}

// ─── Helpers ──────────────────────────────────────────────────────────────────
function fmt(n: number, decimals = 1) { return n.toFixed(decimals) }
function fmtBytes(b: number) {
  if (b >= 1e12) return fmt(b / 1e12) + ' TB'
  if (b >= 1e9) return fmt(b / 1e9) + ' GB'
  if (b >= 1e6) return fmt(b / 1e6) + ' MB'
  if (b >= 1e3) return fmt(b / 1e3) + ' KB'
  return b + ' B'
}
function fmtUptime(secs: number) {
  const h = Math.floor(secs / 3600)
  const m = Math.floor((secs % 3600) / 60)
  if (h > 0) return `${h}h ${m}m`
  return `${m}m`
}

type Page = 'dashboard' | 'sessions' | 'users' | 'profiles' | 'pools' | 'logs' | 'billing' | 'portal'

// ─── App Root ─────────────────────────────────────────────────────────────────
export default function App() {
  const [auth, setAuth] = useState<{ token: string, username: string, role: 'admin' | 'finance' | 'noc' } | null>(() => {
    const saved = localStorage.getItem('brasos_auth')
    return saved ? JSON.parse(saved) : null
  })
  const [page, setPage] = useState<Page>('dashboard')
  const [stats, setStats] = useState<SystemStats | null>(null)
  const [liveEvents, setLiveEvents] = useState<WSMessage[]>([])

  if (!auth) return <LoginPage onLogin={setAuth} />

  const logout = () => {
    localStorage.removeItem('brasos_auth')
    setAuth(null)
  }

  const connected = useWebSocket(useCallback((msg: WSMessage) => {
    if (msg.type === 'stats' && msg.data) setStats(msg.data as SystemStats)
    else if (['connect', 'disconnect'].includes(msg.type)) setLiveEvents(prev => [msg, ...prev].slice(0, 50))
  }, []))

  const { data: statsData } = useQuery({ queryKey: ['stats'], queryFn: api.fetchStats, refetchInterval: 10000 })
  const displayStats = stats ?? statsData

  const canAccess = (p: string) => {
    if (auth.role === 'admin') return true
    if (auth.role === 'finance') return ['dashboard', 'billing', 'logs', 'portal'].includes(p)
    if (auth.role === 'noc') return ['dashboard', 'users', 'sessions', 'pools', 'profiles', 'logs', 'portal'].includes(p)
    return false
  }

  const navigate = (p: Page) => canAccess(p) ? setPage(p) : setPage('dashboard')

  const groups = [
    { label: 'Operations', items: [
      { id: 'dashboard', label: 'Monitor NOC', icon: Icon.dashboard, roles: ['admin', 'finance', 'noc'] },
      { id: 'sessions',  label: 'Active Sessions', icon: Icon.sessions, roles: ['admin', 'noc'] },
      { id: 'users',     label: 'Subscriber', icon: Icon.users, roles: ['admin', 'noc'] },
      { id: 'billing',   label: 'Accounting', icon: '💰', roles: ['admin', 'finance'] },
    ]},
    { label: 'Management', items: [
      { id: 'profiles', label: 'Bandwidth', icon: Icon.profiles, roles: ['admin', 'noc'] },
      { id: 'pools',    label: 'IP Pools', icon: Icon.pools, roles: ['admin', 'noc'] },
      { id: 'logs',     label: 'Security', icon: Icon.logs, roles: ['admin', 'finance', 'noc'] },
    ]}
  ]

  return (
    <div className="app-shell">
      <aside className="sidebar">
        <div className="sidebar-logo"><div className="sidebar-logo-icon">⚡</div><div className="sidebar-logo-text">BRAS<span>OS</span></div></div>
        <nav className="sidebar-nav">
          {groups.map(g => {
            const items = g.items.filter(i => i.roles.includes(auth.role))
            if (!items.length) return null
            return <React.Fragment key={g.label}><div className="sidebar-label">{g.label}</div>{items.map(i => (
              <button key={i.id} className={`nav-item ${page === i.id ? 'active' : ''}`} onClick={() => navigate(i.id as Page)}>{i.icon} {i.label}</button>
            ))}</React.Fragment>
          })}
        </nav>
        <div className="sidebar-footer">
          <div style={{ opacity: 0.6, fontSize: 10, textTransform: 'uppercase' }}>{auth.role} Session</div>
          <div style={{ marginBottom: 12, fontSize: 13, fontWeight: 600 }}>{auth.username}</div>
          <button className="btn btn-outline btn-sm" style={{ width: '100%', borderColor: 'rgba(255,255,255,0.1)' }} onClick={logout}>Logout</button>
        </div>
      </aside>
      <div className="main-content">
        <header className="topbar">
          <span className="topbar-title" style={{ textTransform: 'capitalize' }}>{page.replace('_', ' ')} Portal</span>
          <div className="topbar-right"><div className={`ws-badge ${connected ? 'connected' : 'disconnected'}`}><div className="ws-dot" /> {connected ? 'Sync Live' : 'Offline'}</div></div>
        </header>
        <main className="page-content">
          {page === 'dashboard' && <DashboardPage stats={displayStats} liveEvents={liveEvents} onNav={navigate} />}
          {page === 'sessions' && (canAccess('sessions') ? <SessionsPage /> : <div className="empty-state">🚫 Access Denied</div>)}
          {page === 'users' && (canAccess('users') ? <UsersPage /> : <div className="empty-state">🚫 Access Denied</div>)}
          {page === 'profiles' && (canAccess('profiles') ? <ProfilesPage /> : <div className="empty-state">🚫 Access Denied</div>)}
          {page === 'pools' && (canAccess('pools') ? <PoolsPage /> : <div className="empty-state">🚫 Access Denied</div>)}
          {page === 'logs' && <LogsPage />}
          {page === 'billing' && (canAccess('billing') ? <BillingPage /> : <div className="empty-state">🚫 Access Denied</div>)}
          {page === 'portal' && <CustomerPortal />}
        </main>
      </div>
    </div>
  )
}

// ─── Dashboard ────────────────────────────────────────────────────────────────
interface BwPoint { t: string; rx: number; tx: number }

function DashboardPage({ stats, liveEvents, onNav }: { stats?: SystemStats | null, liveEvents: WSMessage[], onNav: (p: Page) => void }) {
  const bwHistory = useRef<BwPoint[]>([])
  const [bwData, setBwData] = useState<BwPoint[]>([])
  const { data: history } = useQuery({ queryKey: ['history'], queryFn: () => api.fetchHistory(1) })

  useEffect(() => {
    if (history?.length) {
      bwHistory.current = history.map(h => ({
        t: new Date(h.updated_at).toLocaleTimeString('en-GB'),
        rx: h.total_rx_gbps,
        tx: h.total_tx_gbps
      })).reverse()
      setBwData([...bwHistory.current])
    }
  }, [history])

  // Record real-time bandwidth
  if (stats) {
    const pt = { t: new Date().toLocaleTimeString('en-GB'), rx: stats.total_rx_gbps, tx: stats.total_tx_gbps }
    if (!bwHistory.current.length || bwHistory.current[bwHistory.current.length - 1].t !== pt.t) {
      bwHistory.current = [...bwHistory.current.slice(-59), pt]
      setBwData([...bwHistory.current])
    }
  }

  const { data: sessions } = useQuery({ queryKey: ['sessions', 1], queryFn: () => api.fetchSessions(1, 5), refetchInterval: 15000 })
  const { data: invoices } = useQuery({ queryKey: ['invoices', '', 'unpaid'], queryFn: () => api.fetchInvoices('', 'unpaid'), refetchInterval: 60000 })

  const unpaidTotal = invoices?.reduce((sum, inv) => sum + inv.amount, 0) ?? 0

  const kpis = [
    { label: 'Active Sessions', value: stats?.online_sessions?.toLocaleString() ?? '—', icon: '🌐', color: '#0ea5e9', glow: 'rgba(14,165,233,0.4)' },
    { label: 'Incoming Traffic ↓', value: `${(stats?.total_rx_gbps ?? 0).toFixed(2)} Gbps`, icon: '⬇️', color: '#10b981', glow: 'rgba(16,185,129,0.4)' },
    { label: 'Outgoing Traffic ↑', value: `${(stats?.total_tx_gbps ?? 0).toFixed(2)} Gbps`, icon: '⬆️', color: '#8b5cf6', glow: 'rgba(139,92,246,0.4)' },
    { label: 'Unpaid Invoices', value: `Rp ${(unpaidTotal / 1e6).toFixed(1)}M`, icon: '💰', color: '#ec4899', glow: 'rgba(236,72,153,0.4)' },
    { label: 'IP Pool Usage', value: '78.4%', icon: '🏢', color: '#f59e0b', glow: 'rgba(245,158,11,0.4)' },
  ]

  return (
    <div className="animate-in">
      {/* KPIs */}
      <div className="kpi-grid">
        {kpis.map(k => (
          <div key={k.label} className="kpi-card">
            <div className="kpi-card-glow" style={{ background: k.glow }} />
            <div className="kpi-header">
              <div className="kpi-icon" style={{ background: k.glow, fontSize: 20 }}>{k.icon}</div>
            </div>
            <div className="kpi-label">{k.label}</div>
            <div className="kpi-value" style={{ color: k.color }}>{k.value}</div>
          </div>
        ))}
      </div>

      <div className="grid-2 gap-4">
        {/* Bandwidth Chart */}
        <div className="card col-span-2" style={{ marginBottom: 0 }}>
          <div className="card-header">
            <div>
              <div className="card-title">Aggregated Bandwidth — eth1</div>
              <div className="card-sub">Live 30-second rolling window</div>
            </div>
            <div style={{ display: 'flex', gap: 8 }}>
              <span style={{ fontSize: 12, background: 'rgba(16,185,129,0.12)', color: 'var(--success)', padding: '3px 10px', borderRadius: 99 }}>↓ RX: {fmt(stats?.total_rx_gbps ?? 0)} Gbps</span>
              <span style={{ fontSize: 12, background: 'rgba(139,92,246,0.12)', color: 'var(--purple)', padding: '3px 10px', borderRadius: 99 }}>↑ TX: {fmt(stats?.total_tx_gbps ?? 0)} Gbps</span>
            </div>
          </div>
          <div className="chart-container">
            <ResponsiveContainer width="100%" height="100%">
              <AreaChart data={bwData} margin={{ top: 4, right: 0, bottom: 0, left: 0 }}>
                <defs>
                  <linearGradient id="gradRx" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#10b981" stopOpacity={0.25} />
                    <stop offset="95%" stopColor="#10b981" stopOpacity={0} />
                  </linearGradient>
                  <linearGradient id="gradTx" x1="0" y1="0" x2="0" y2="1">
                    <stop offset="5%" stopColor="#8b5cf6" stopOpacity={0.25} />
                    <stop offset="95%" stopColor="#8b5cf6" stopOpacity={0} />
                  </linearGradient>
                </defs>
                <CartesianGrid strokeDasharray="3 3" stroke="rgba(255,255,255,0.04)" />
                <XAxis dataKey="t" tick={{ fontSize: 10, fill: 'var(--text-muted)' }} interval="preserveStartEnd" />
                <YAxis tick={{ fontSize: 10, fill: 'var(--text-muted)' }} unit=" Gbps" />
                <Tooltip contentStyle={{ background: 'var(--bg-card)', border: '1px solid var(--border)', borderRadius: 8, fontSize: 12 }} />
                <Legend wrapperStyle={{ fontSize: 12 }} />
                <Area type="monotone" dataKey="rx" name="RX (↓)" stroke="#10b981" fill="url(#gradRx)" strokeWidth={2} dot={false} />
                <Area type="monotone" dataKey="tx" name="TX (↑)" stroke="#8b5cf6" fill="url(#gradTx)" strokeWidth={2} dot={false} />
              </AreaChart>
            </ResponsiveContainer>
          </div>
        </div>
      </div>

      <div className="grid-2 gap-4 mt-4">
        {/* Recent sessions */}
        <div className="card">
          <div className="card-header">
            <div className="card-title">Recent Sessions</div>
            <button className="btn btn-outline btn-sm" onClick={() => onNav('sessions')}>View all</button>
          </div>
          <div className="table-wrap" style={{ border: 'none', borderRadius: 8 }}>
            <table>
              <thead>
                <tr>
                  <th>Username</th><th>IP</th><th>Uptime</th><th>RX</th>
                </tr>
              </thead>
              <tbody>
                {sessions?.data?.map(s => (
                  <tr key={s.session_id}>
                    <td style={{ color: 'var(--text-primary)', fontWeight: 500 }}>{s.username}</td>
                    <td className="mono">{s.framed_ip}</td>
                    <td>{fmtUptime(s.uptime)}</td>
                    <td>{fmtBytes(s.rx_bytes)}</td>
                  </tr>
                ))}
                {(!sessions?.data?.length) && (
                  <tr><td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 24 }}>No active sessions</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>

        {/* Live event feed */}
        <div className="card">
          <div className="card-header">
            <div className="card-title">⚡ Live Event Stream</div>
          </div>
          <div style={{ maxHeight: 280, overflowY: 'auto' }}>
            {liveEvents.length === 0 && (
              <div style={{ color: 'var(--text-muted)', fontSize: 13, padding: '20px 0', textAlign: 'center' }}>
                Waiting for events...
              </div>
            )}
            {liveEvents.map((evt, i) => (
              <div key={i} className={`log-entry ${evt.type}`}>
                <div className="log-time">{format(new Date(evt.timestamp), 'HH:mm:ss')}</div>
                <div className="log-msg">
                  {evt.type === 'connect' && `🟢 ${evt.username} connected`}
                  {evt.type === 'disconnect' && `🔴 ${evt.username} disconnected${evt.reason ? ` — ${evt.reason}` : ''}`}
                  {evt.type === 'heartbeat' && '💓 Heartbeat'}
                  {evt.type === 'stats' && '📊 Stats update'}
                </div>
              </div>
            ))}
          </div>
        </div>
      </div>

      {/* System info */}
      {stats && (
        <div className="card mt-4">
          <div className="card-header">
            <div className="card-title">System Resources</div>
            <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>Updated {format(new Date(stats.updated_at), 'HH:mm:ss')}</span>
          </div>
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 16 }}>
            <ResourceBar label="Memory" value={stats.mem_used_mb} total={stats.mem_total_mb} unit="MB" color="var(--accent)" />
            <ResourceBar label="CPU" value={Math.min(100, stats.cpu_load)} total={100} unit="%" color={stats.cpu_load > 80 ? 'var(--danger)' : 'var(--success)'} />
            <div>
              <div className="kpi-label" style={{ marginBottom: 6 }}>System Uptime</div>
              <div style={{ fontSize: 20, fontWeight: 700 }}>{fmtUptime(stats.uptime_seconds)}</div>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

function ResourceBar({ label, value, total, unit, color }: { label: string; value: number; total: number; unit: string; color: string }) {
  const pct = total > 0 ? Math.min(100, (value / total) * 100) : 0
  return (
    <div>
      <div style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8, fontSize: 12 }}>
        <span style={{ color: 'var(--text-muted)' }}>{label}</span>
        <span style={{ color: 'var(--text-primary)', fontWeight: 600 }}>{value.toLocaleString()} / {total.toLocaleString()} {unit}</span>
      </div>
      <div style={{ height: 6, background: 'rgba(255,255,255,0.07)', borderRadius: 99 }}>
        <div style={{ height: '100%', width: `${pct}%`, background: color, borderRadius: 99, transition: 'width 0.5s ease', boxShadow: `0 0 8px ${color}` }} />
      </div>
    </div>
  )
}

// ─── Sessions Page ────────────────────────────────────────────────────────────
function SessionsPage() {
  const [page, setPage] = useState(1)
  const qc = useQueryClient()
  const { data, isLoading, refetch } = useQuery({
    queryKey: ['sessions', page],
    queryFn: () => api.fetchSessions(page, 50),
    refetchInterval: 15000,
  })

  const kick = useMutation({
    mutationFn: api.kickSession,
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['sessions'] }) }
  })

  return (
    <div className="animate-in">
      <div className="page-header">
        <h1>PPPoE Sessions</h1>
        <p>{data?.total ?? 0} active sessions</p>
      </div>
      <div className="toolbar">
        <div className="toolbar-left" />
        <div className="toolbar-right">
          <button className="btn btn-outline btn-sm" onClick={() => refetch()}>
            {Icon.refresh} Refresh
          </button>
        </div>
      </div>
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Username</th>
              <th>Framed IP</th>
              <th>MAC</th>
              <th>VLAN</th>
              <th>Profile</th>
              <th>Uptime</th>
              <th>↓ RX</th>
              <th>↑ TX</th>
              <th>Connected</th>
              <th>Action</th>
            </tr>
          </thead>
          <tbody>
            {isLoading && Array.from({ length: 8 }).map((_, i) => (
              <tr key={i}>
                {Array.from({ length: 10 }).map((_, j) => (
                  <td key={j}><div className="skeleton" style={{ height: 16, width: '80%' }} /></td>
                ))}
              </tr>
            ))}
            {data?.data?.map(s => (
              <tr key={s.session_id}>
                <td style={{ color: 'var(--text-primary)', fontWeight: 600 }}>{s.username}</td>
                <td className="mono">{s.framed_ip}</td>
                <td className="mono">{s.mac_address || '—'}</td>
                <td>{s.vlan_id ?? '—'}</td>
                <td>
                  {s.profile_name
                    ? <span className="status online"><span className="status-dot" />{s.profile_name}</span>
                    : <span style={{ color: 'var(--text-muted)' }}>—</span>}
                </td>
                <td>{fmtUptime(s.uptime)}</td>
                <td className="mono" style={{ color: 'var(--success)' }}>↓ {fmtBytes(s.rx_bytes)}</td>
                <td className="mono" style={{ color: 'var(--purple)' }}>↑ {fmtBytes(s.tx_bytes)}</td>
                <td style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  {formatDistanceToNow(new Date(s.started_at), { addSuffix: true })}
                </td>
                <td>
                  <button
                    className="btn btn-danger btn-sm btn-icon"
                    title="Kick session"
                    onClick={() => kick.mutate(s.username)}
                    disabled={kick.isPending}
                  >{Icon.kick}</button>
                </td>
              </tr>
            ))}
            {!isLoading && !data?.data?.length && (
              <tr><td colSpan={10} className="empty-state">
                <div style={{ padding: 40, textAlign: 'center', color: 'var(--text-muted)' }}>No active sessions</div>
              </td></tr>
            )}
          </tbody>
        </table>
      </div>
      <Pagination page={page} totalPages={data?.total_pages ?? 1} onChange={setPage} />
    </div>
  )
}

// ─── Users Page ───────────────────────────────────────────────────────────────
function UsersPage() {
  const [page, setPage] = useState(1)
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState('')
  const [showCreate, setShowCreate] = useState(false)
  const qc = useQueryClient()

  const { data, isLoading } = useQuery({
    queryKey: ['users', page, search, status],
    queryFn: () => api.fetchUsers(page, search, status, 50),
    refetchInterval: 30000,
  })

  const { data: profiles } = useQuery({ queryKey: ['profiles'], queryFn: api.fetchProfiles })

  const suspend = useMutation({
    mutationFn: api.suspendUser,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] })
  })
  const unsuspend = useMutation({
    mutationFn: api.unsuspendUser,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] })
  })
  const del = useMutation({
    mutationFn: api.deleteUser,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['users'] })
  })

  return (
    <div className="animate-in">
      <div className="page-header">
        <h1>Subscriber Management</h1>
        <p>{data?.total ?? 0} total subscribers</p>
      </div>

      <div className="toolbar">
        <div className="toolbar-left">
          <div className="search-bar">
            {Icon.search}
            <input
              placeholder="Search by username…"
              value={search}
              onChange={e => { setSearch(e.target.value); setPage(1) }}
            />
          </div>
          <select className="select" style={{ width: 140 }} value={status} onChange={e => { setStatus(e.target.value); setPage(1) }}>
            <option value="">All Status</option>
            <option value="active">Active</option>
            <option value="suspended">Suspended</option>
            <option value="expired">Expired</option>
          </select>
        </div>
        <div className="toolbar-right">
          <button className="btn btn-primary" onClick={() => setShowCreate(true)}>
            {Icon.plus} Add Subscriber
          </button>
        </div>
      </div>

      <div className="table-wrap">
        <table>
          <thead><tr>
            <th>Username</th><th>Status</th><th>Profile</th>
            <th>VLAN</th><th>Static IP</th><th>Created</th><th>Actions</th>
          </tr></thead>
          <tbody>
            {isLoading && Array.from({ length: 8 }).map((_, i) => (
              <tr key={i}>{Array.from({ length: 7 }).map((_, j) => (
                <td key={j}><div className="skeleton" style={{ height: 16, width: '75%' }} /></td>
              ))}</tr>
            ))}
            {data?.data?.map(u => (
              <tr key={u.id}>
                <td style={{ color: 'var(--text-primary)', fontWeight: 600 }}>{u.username}</td>
                <td><span className={`status ${u.status}`}>
                  <span className="status-dot" />{u.status}
                </span></td>
                <td>{u.profile_name || <span style={{ color: 'var(--text-muted)' }}>—</span>}</td>
                <td>{u.vlan_id ?? '—'}</td>
                <td className="mono">{u.static_ip ?? '—'}</td>
                <td style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  {format(new Date(u.created_at), 'dd MMM yyyy')}
                </td>
                <td>
                  <div style={{ display: 'flex', gap: 4 }}>
                    {u.status === 'active'
                      ? <button className="btn btn-danger btn-sm" onClick={() => suspend.mutate(u.username)} disabled={suspend.isPending}>{Icon.pause} Suspend</button>
                      : <button className="btn btn-success btn-sm" onClick={() => unsuspend.mutate(u.username)} disabled={unsuspend.isPending}>{Icon.play} Activate</button>
                    }
                    <button className="btn btn-outline btn-sm btn-icon" onClick={() => del.mutate(u.username)} title="Delete">{Icon.trash}</button>
                  </div>
                </td>
              </tr>
            ))}
            {!isLoading && !data?.data?.length && (
              <tr><td colSpan={7} style={{ padding: 40, textAlign: 'center', color: 'var(--text-muted)' }}>No subscribers found</td></tr>
            )}
          </tbody>
        </table>
      </div>
      <Pagination page={page} totalPages={data?.total_pages ?? 1} onChange={setPage} />

      {showCreate && (
        <CreateUserModal
          profiles={profiles ?? []}
          onClose={() => setShowCreate(false)}
          onSuccess={() => { setShowCreate(false); qc.invalidateQueries({ queryKey: ['users'] }) }}
        />
      )}
    </div>
  )
}

function CreateUserModal({ profiles, onClose, onSuccess }: { profiles: Profile[]; onClose: () => void; onSuccess: () => void }) {
  const [form, setForm] = useState({ 
    username: '', 
    password: '', 
    profile_id: '', 
    vlan_id: '',
    is_static_ip: false,
    static_ip: ''
  })
  const [error, setError] = useState('')

  const create = useMutation({
    mutationFn: api.createUser,
    onSuccess,
    onError: (e: Error) => setError(e.message),
  })

  return (
    <div className="modal-overlay" onClick={e => e.target === e.currentTarget && onClose()}>
      <div className="modal">
        <div className="modal-title">➕ Add New Subscriber</div>
        {error && <div style={{ background: 'var(--danger-glow)', color: 'var(--danger)', padding: '8px 12px', borderRadius: 8, marginBottom: 16, fontSize: 13 }}>{error}</div>}
        <div className="form-group">
          <label className="form-label">Username *</label>
          <input className="input" value={form.username} onChange={e => setForm(f => ({ ...f, username: e.target.value }))} />
        </div>
        <div className="form-group">
          <label className="form-label">Password *</label>
          <input className="input" type="password" value={form.password} onChange={e => setForm(f => ({ ...f, password: e.target.value }))} />
        </div>
        <div className="form-group">
          <label className="form-label">Bandwidth Profile</label>
          <select className="select" value={form.profile_id} onChange={e => setForm(f => ({ ...f, profile_id: e.target.value }))}>
            <option value="">— None —</option>
            {profiles.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </div>
        <div className="form-group">
          <label className="form-label">VLAN ID (optional)</label>
          <input className="input" type="number" placeholder="e.g. 100" value={form.vlan_id} onChange={e => setForm(f => ({ ...f, vlan_id: e.target.value }))} />
        </div>
        <div className="flex gap-4" style={{ marginBottom: 16, alignItems: 'center' }}>
          <div className="form-group" style={{ marginBottom: 0 }}>
            <label className="form-label" style={{ display: 'flex', alignItems: 'center', gap: 8, cursor: 'pointer', margin: 0 }}>
              <input type="checkbox" checked={form.is_static_ip} onChange={e => setForm(f => ({ ...f, is_static_ip: e.target.checked }))} />
              <span style={{ fontSize: 13 }}>Static IP</span>
            </label>
          </div>
          {form.is_static_ip && (
            <div className="form-group flex-1" style={{ marginBottom: 0 }}>
              <input className="input" placeholder="e.g. 10.20.1.50" value={form.static_ip} onChange={e => setForm(f => ({ ...f, static_ip: e.target.value }))} />
            </div>
          )}
        </div>
        <div className="modal-footer">
          <button className="btn btn-outline" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary" disabled={create.isPending} onClick={() => create.mutate({
            username: form.username,
            password: form.password,
            profile_id: form.profile_id || undefined,
            vlan_id: form.vlan_id ? parseInt(form.vlan_id) : undefined,
            is_static_ip: form.is_static_ip,
            static_ip: form.is_static_ip ? form.static_ip : undefined,
          })}>
            {create.isPending ? 'Creating…' : 'Create Subscriber'}
          </button>
        </div>
      </div>
    </div>
  )
}

// ─── Profiles Page ────────────────────────────────────────────────────────────
function ProfilesPage() {
  const qc = useQueryClient()
  const { data: profiles, isLoading } = useQuery({ queryKey: ['profiles'], queryFn: api.fetchProfiles })
  const [showCreate, setShowCreate] = useState(false)
  const del = useMutation({ mutationFn: api.deleteProfile, onSuccess: () => qc.invalidateQueries({ queryKey: ['profiles'] }) })

  return (
    <div className="animate-in">
      <div className="page-header">
        <h1>Bandwidth Plans</h1>
        <p>Manage CIR/MIR rate profiles assigned to subscribers</p>
      </div>
      <div className="toolbar">
        <div className="toolbar-left" />
        <button className="btn btn-primary" onClick={() => setShowCreate(true)}>{Icon.plus} New Profile</button>
      </div>
      <div className="table-wrap">
        <table>
          <thead><tr>
            <th>Name</th><th>↓ CIR</th><th>↑ CIR</th><th>↓ MIR</th><th>↑ MIR</th><th>IP Pool</th><th>Action</th>
          </tr></thead>
          <tbody>
            {isLoading && Array.from({ length: 5 }).map((_, i) => (
              <tr key={i}>{Array.from({ length: 7 }).map((_, j) => <td key={j}><div className="skeleton" style={{ height: 14, width: '70%' }} /></td>)}</tr>
            ))}
            {profiles?.map(p => (
              <tr key={p.id}>
                <td style={{ color: 'var(--text-primary)', fontWeight: 600 }}>{p.name}</td>
                <td className="mono" style={{ color: 'var(--success)' }}>{(p.cir_rx / 1024).toFixed(0)} Mbps</td>
                <td className="mono" style={{ color: 'var(--success)' }}>{(p.cir_tx / 1024).toFixed(0)} Mbps</td>
                <td className="mono" style={{ color: 'var(--warning)' }}>{(p.mir_rx / 1024).toFixed(0)} Mbps</td>
                <td className="mono" style={{ color: 'var(--warning)' }}>{(p.mir_tx / 1024).toFixed(0)} Mbps</td>
                <td>{p.pool_name || '—'}</td>
                <td>
                  <button className="btn btn-danger btn-sm btn-icon" onClick={() => del.mutate(p.id)}>{Icon.trash}</button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {showCreate && (
        <CreateProfileModal
          onClose={() => setShowCreate(false)}
          onSuccess={() => { setShowCreate(false); qc.invalidateQueries({ queryKey: ['profiles'] }) }}
        />
      )}
    </div>
  )
}

function CreateProfileModal({ onClose, onSuccess }: { onClose: () => void; onSuccess: () => void }) {
  const [form, setForm] = useState({ name: '', cir_rx: '10240', cir_tx: '10240', mir_rx: '20480', mir_tx: '20480', burst_rx: '0', burst_tx: '0', pool_name: '' })
  const create = useMutation({ mutationFn: api.createProfile, onSuccess })

  const num = (v: string) => parseInt(v) || 0
  return (
    <div className="modal-overlay" onClick={e => e.target === e.currentTarget && onClose()}>
      <div className="modal">
        <div className="modal-title">⚡ New Bandwidth Plan</div>
        <div className="grid-2 gap-2">
          <div className="form-group" style={{ gridColumn: '1 / -1' }}>
            <label className="form-label">Plan Name *</label>
            <input className="input" placeholder="e.g. HOME-50M" value={form.name} onChange={e => setForm(f => ({ ...f, name: e.target.value }))} />
          </div>
          {(['cir_rx', 'cir_tx', 'mir_rx', 'mir_tx'] as const).map(k => (
            <div className="form-group" key={k}>
              <label className="form-label">{k.replace('_', ' ').toUpperCase()} (kbps)</label>
              <input className="input" type="number" value={form[k]} onChange={e => setForm(f => ({ ...f, [k]: e.target.value }))} />
            </div>
          ))}
          <div className="form-group" style={{ gridColumn: '1 / -1' }}>
            <label className="form-label">IP Pool Name</label>
            <input className="input" placeholder="pool-home" value={form.pool_name} onChange={e => setForm(f => ({ ...f, pool_name: e.target.value }))} />
          </div>
        </div>
        <div className="modal-footer">
          <button className="btn btn-outline" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary" disabled={create.isPending} onClick={() => create.mutate({
            name: form.name, cir_rx: num(form.cir_rx), cir_tx: num(form.cir_tx),
            mir_rx: num(form.mir_rx), mir_tx: num(form.mir_tx),
            burst_rx: num(form.burst_rx), burst_tx: num(form.burst_tx), pool_name: form.pool_name,
          } as any)}>
            {create.isPending ? 'Saving…' : 'Create Plan'}
          </button>
        </div>
      </div>
    </div>
  )
}

// ─── IP Pools Page ────────────────────────────────────────────────────────────
function PoolsPage() {
  const { data: pools, isLoading } = useQuery({ queryKey: ['pools'], queryFn: api.fetchIPPools, refetchInterval: 30000 })

  return (
    <div className="animate-in">
      <div className="page-header">
        <h1>IP Pool Management</h1>
        <p>Allocatable IP ranges assigned to RADIUS and accel-ppp</p>
      </div>
      <div style={{ display: 'grid', gap: 16 }}>
        {isLoading && Array.from({ length: 2 }).map((_, i) => (
          <div key={i} className="card"><div className="skeleton" style={{ height: 80 }} /></div>
        ))}
        {pools?.map(pool => {
          const pct = pool.total > 0 ? (pool.used / pool.total) * 100 : 0
          const color = pct > 90 ? 'var(--danger)' : pct > 70 ? 'var(--warning)' : 'var(--success)'
          return (
            <div key={pool.id} className="card">
              <div className="card-header">
                <div>
                  <div className="card-title" style={{ fontSize: 16 }}>{pool.name}</div>
                  <div className="card-sub">{pool.network} · GW: {pool.gateway}</div>
                </div>
                <div style={{ textAlign: 'right' }}>
                  <div style={{ fontSize: 22, fontWeight: 700, color }}>{pool.used} <span style={{ fontSize: 13, color: 'var(--text-muted)' }}>/ {pool.total}</span></div>
                  <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{pool.available} available</div>
                </div>
              </div>
              <div style={{ height: 8, background: 'rgba(255,255,255,0.07)', borderRadius: 99 }}>
                <div style={{ height: '100%', width: `${pct}%`, background: color, borderRadius: 99, transition: 'width 0.5s ease', boxShadow: `0 0 10px ${color}` }} />
              </div>
              <div style={{ display: 'flex', gap: 24, marginTop: 16, fontSize: 13 }}>
                <span style={{ color: 'var(--text-muted)' }}>DNS1: <span style={{ color: 'var(--text-primary)', fontFamily: 'var(--font-mono)' }}>{pool.dns1}</span></span>
                <span style={{ color: 'var(--text-muted)' }}>DNS2: <span style={{ color: 'var(--text-primary)', fontFamily: 'var(--font-mono)' }}>{pool.dns2}</span></span>
                <span style={{ color: 'var(--text-muted)' }}>Utilization: <span style={{ color, fontWeight: 600 }}>{pct.toFixed(1)}%</span></span>
              </div>
            </div>
          )
        })}
        {!isLoading && !pools?.length && (
          <div className="card">
            <div className="empty-state">
              {Icon.pools}
              <p>No IP pools configured. Add them in schema.sql or via the database.</p>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}

// ─── Logs Page ────────────────────────────────────────────────────────────────
function LogsPage() {
  const [username, setUsername] = useState('')
  const { data: logs, isLoading, refetch } = useQuery({
    queryKey: ['logs', username],
    queryFn: () => api.fetchLogs(username, 200),
    refetchInterval: 30000,
  })

  const colorMap = { connect: 'var(--success)', disconnect: 'var(--danger)', flapping: 'var(--warning)' }

  return (
    <div className="animate-in">
      <div className="page-header">
        <h1>Connection Event Log</h1>
        <p>Historical connect/disconnect and flapping events</p>
      </div>
      <div className="toolbar">
        <div className="toolbar-left">
          <div className="search-bar">
            {Icon.search}
            <input placeholder="Filter by username…" value={username} onChange={e => setUsername(e.target.value)} />
          </div>
        </div>
        <div className="toolbar-right">
          <button className="btn btn-outline btn-sm" onClick={() => window.open(`/api/v1/logs/export?username=${username}`, '_blank')}>
            📥 Export CSV
          </button>
          <button className="btn btn-outline btn-sm" onClick={() => refetch()}>{Icon.refresh} Refresh</button>
        </div>
      </div>
      <div className="table-wrap">
        <table>
          <thead><tr>
            <th>Time</th><th>Event</th><th>Username</th><th>IP</th><th>Reason</th>
          </tr></thead>
          <tbody>
            {isLoading && Array.from({ length: 10 }).map((_, i) => (
              <tr key={i}>{Array.from({ length: 5 }).map((_, j) => <td key={j}><div className="skeleton" style={{ height: 14, width: '70%' }} /></td>)}</tr>
            ))}
            {logs?.map(l => (
              <tr key={l.id}>
                <td className="mono" style={{ fontSize: 12, color: 'var(--text-muted)' }}>{format(new Date(l.event_time), 'dd MMM HH:mm:ss')}</td>
                <td>
                  <span className="status" style={{ background: colorMap[l.event_type] + '1a', color: colorMap[l.event_type] }}>
                    <span className="status-dot" />
                    {l.event_type}
                  </span>
                </td>
                <td style={{ color: 'var(--text-primary)', fontWeight: 500 }}>{l.username}</td>
                <td className="mono">{l.framed_ip || '—'}</td>
                <td style={{ color: 'var(--text-muted)', fontSize: 12 }}>{l.reason || '—'}</td>
              </tr>
            ))}
            {!isLoading && !logs?.length && (
              <tr><td colSpan={5} style={{ padding: 40, textAlign: 'center', color: 'var(--text-muted)' }}>No events found</td></tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  )
}

// ─── Billing Page ─────────────────────────────────────────────────────────────
function BillingPage() {
  const [username, setUsername] = useState('')
  const [status, setStatus] = useState('')
  const qc = useQueryClient()
  const { data: invoices, isLoading, refetch } = useQuery({
    queryKey: ['invoices', username, status],
    queryFn: () => api.fetchInvoices(username, status),
    refetchInterval: 30000,
  })

  const pay = useMutation({
    mutationFn: api.payInvoice,
    onSuccess: () => qc.invalidateQueries({ queryKey: ['invoices'] })
  })

  const fmtCurrency = (val: number) => {
    return new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', minimumFractionDigits: 0 }).format(val)
  }

  return (
    <div className="animate-in">
      <div className="page-header">
        <h1>Invoicing & Payments</h1>
        <p>Manage billing cycles and collect payments from subscribers</p>
      </div>

      <div className="kpi-grid" style={{ marginBottom: 24 }}>
        {[
          { label: 'Estimated Revenue', value: fmtCurrency(invoices?.reduce((s, i) => s + i.amount, 0) ?? 0), color: 'var(--accent)', icon: '💰' },
          { label: 'Collected (Paid)', value: fmtCurrency(invoices?.filter(i => i.status === 'paid').reduce((s, i) => s + i.amount, 0) ?? 0), color: 'var(--success)', icon: '✅' },
          { label: 'Unpaid / Overdue', value: fmtCurrency(invoices?.filter(i => i.status !== 'paid').reduce((s, i) => s + i.amount, 0) ?? 0), color: 'var(--danger)', icon: '⚠️' },
        ].map(k => (
          <div key={k.label} className="kpi-card" style={{ padding: '16px 20px' }}>
            <div className="kpi-label">{k.label}</div>
            <div className="kpi-value" style={{ color: k.color, fontSize: 24 }}>{k.value}</div>
          </div>
        ))}
      </div>

      <div className="toolbar">
        <div className="toolbar-left">
          <div className="search-bar">
            {Icon.search}
            <input placeholder="Filter by username…" value={username} onChange={e => setUsername(e.target.value)} />
          </div>
          <select className="select" style={{ width: 140 }} value={status} onChange={e => setStatus(e.target.value)}>
            <option value="">All Status</option>
            <option value="unpaid">Unpaid</option>
            <option value="paid">Paid</option>
            <option value="overdue">Overdue</option>
          </select>
        </div>
        <div className="toolbar-right">
          <button className="btn btn-outline btn-sm" onClick={() => window.open(`/api/v1/invoices/export?username=${username}&status=${status}`, '_blank')}>
            📥 Export CSV
          </button>
          <button className="btn btn-outline btn-sm" onClick={() => refetch()}>{Icon.refresh} Refresh</button>
        </div>
      </div>

      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>Invoice ID</th><th>Username</th><th>Period</th><th>Amount</th><th>Status</th><th>Paid At</th><th>Action</th>
            </tr>
          </thead>
          <tbody>
            {(isLoading) && Array.from({ length: 5 }).map((_, i) => (
              <tr key={i}>{Array.from({ length: 7 }).map((_, j) => <td key={j}><div className="skeleton" style={{ height: 14, width: '70%' }} /></td>)}</tr>
            ))}
            {invoices?.map(inv => (
              <tr key={inv.id}>
                <td className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{inv.id.split('-')[0]}...</td>
                <td style={{ fontWeight: 600 }}>{inv.username}</td>
                <td style={{ fontSize: 13 }}>
                  {format(new Date(inv.period_start), 'dd MMM')} – {format(new Date(inv.period_end), 'dd MMM yyyy')}
                </td>
                <td className="mono" style={{ color: 'var(--text-primary)', fontWeight: 600 }}>{fmtCurrency(inv.amount)}</td>
                <td>
                  <span className={`status ${inv.status}`}>
                    <span className="status-dot" />{inv.status}
                  </span>
                </td>
                <td style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  {inv.paid_at ? format(new Date(inv.paid_at), 'dd MMM HH:mm') : '—'}
                </td>
                <td>
                  {inv.status !== 'paid' && (
                    <button
                      className="btn btn-primary btn-sm"
                      onClick={() => pay.mutate(inv.id)}
                      disabled={pay.isPending}
                    >Collect Payment</button>
                  )}
                </td>
              </tr>
            ))}
            {!isLoading && !invoices?.length && (
              <tr><td colSpan={7} style={{ padding: 40, textAlign: 'center', color: 'var(--text-muted)' }}>No invoices found</td></tr>
            )}
          </tbody>
        </table>
      </div>
    </div>
  )
}

// ─── Customer Portal ──────────────────────────────────────────────────────────
function CustomerPortal() {
  const [username, setUsername] = useState('demo_user_01')
  const { data: user } = useQuery({ queryKey: ['user', username], queryFn: () => api.fetchUser(username) })
  const { data: invoices } = useQuery({ queryKey: ['invoices', username], queryFn: () => api.fetchInvoices(username) })
  const { data: sessions } = useQuery({ queryKey: ['sessions'], queryFn: () => api.fetchSessions(1, 100) })

  const session = sessions?.data.find(s => s.username === username)
  const unpaid = invoices?.filter(i => i.status !== 'paid') ?? []
  const balance = unpaid.reduce((s, i) => s + i.amount, 0)

  return (
    <div className="animate-in">
      <div className="page-header" style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
        <div>
          <h1>Welcome, {user?.username || 'Subscriber'}</h1>
          <p>Customer ID: {user?.id.split('-')[0] || '...'}</p>
        </div>
        <div style={{ background: 'rgba(255,255,255,0.04)', padding: '12px 16px', borderRadius: 12, border: '1px solid var(--border)', display: 'flex', alignItems: 'center', gap: 12 }}>
          <span style={{ fontSize: 13, color: 'var(--text-muted)' }}>Simulate User:</span>
          <select className="select" style={{ width: 150, margin: 0 }} value={username} onChange={e => setUsername(e.target.value)}>
            <option value="demo_user_01">demo_user_01</option>
            <option value="demo_user_02">demo_user_02</option>
            <option value="demo_user_03">demo_user_03</option>
          </select>
        </div>
      </div>

      <div className="grid-2 gap-4">
        <div className="card">
          <div className="card-header"><div className="card-title">Connection Status</div></div>
          <div style={{ padding: '0 20px 20px' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 12, marginBottom: 16 }}>
              <div className={`status-dot ${session ? 'online' : 'offline'}`} style={{ width: 12, height: 12 }} />
              <span style={{ fontSize: 18, fontWeight: 600 }}>{session ? 'System Connected' : 'Disconnected'}</span>
            </div>
            <div className="grid-2 gap-2" style={{ fontSize: 13, color: 'var(--text-muted)' }}>
              <div>Plan: <span style={{ color: 'var(--text-primary)' }}>{user?.profile_name || 'Standard'}</span></div>
              <div>IP Address: <span style={{ color: 'var(--text-primary)', fontFamily: 'var(--font-mono)' }}>{session?.framed_ip || '—'}</span></div>
              <div>Uptime: <span style={{ color: 'var(--text-primary)' }}>{session ? fmtUptime(session.uptime) : '—'}</span></div>
              <div>VLAN ID: <span style={{ color: 'var(--text-primary)' }}>{user?.vlan_id || 'Auto'}</span></div>
            </div>
          </div>
        </div>

        <div className="card">
          <div className="card-header">
            <div className="card-title">Account Balance</div>
            <span className="status overdue">{unpaid.length} Pending</span>
          </div>
          <div style={{ padding: '0 20px 20px' }}>
            <div style={{ fontSize: 32, fontWeight: 700, color: balance > 0 ? 'var(--danger)' : 'var(--success)' }}>
              {new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', minimumFractionDigits: 0 }).format(balance)}
            </div>
            <p style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 8 }}>Total amount due for outstanding invoices</p>
            <button className="btn btn-primary" style={{ width: '100%', marginTop: 20 }} disabled={balance === 0}>
              Proceed to Payment
            </button>
          </div>
        </div>
      </div>

      <div className="card mt-4">
        <div className="card-header"><div className="card-title">Recent Invoices</div></div>
        <div className="table-wrap" style={{ border: 'none' }}>
          <table>
            <thead><tr><th>Period</th><th>Amount</th><th>Status</th></tr></thead>
            <tbody>
              {invoices?.slice(0, 5).map(inv => (
                <tr key={inv.id}>
                  <td>{format(new Date(inv.period_start), 'MMMM yyyy')}</td>
                  <td className="mono">{new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', minimumFractionDigits: 0 }).format(inv.amount)}</td>
                  <td><span className={`status ${inv.status}`}>{inv.status}</span></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  )
}
function Pagination({ page, totalPages, onChange }: { page: number; totalPages: number; onChange: (p: number) => void }) {
  if (totalPages <= 1) return null
  return (
    <div className="pagination">
      <button className="btn btn-outline btn-sm" disabled={page <= 1} onClick={() => onChange(page - 1)}>← Prev</button>
      <span>Page {page} of {totalPages}</span>
      <button className="btn btn-outline btn-sm" disabled={page >= totalPages} onClick={() => onChange(page + 1)}>Next →</button>
    </div>
  )
}

// ─── Login Page ───────────────────────────────────────────────────────────────
function LoginPage({ onLogin }: { onLogin: (v: any) => void }) {
  const [form, setForm] = useState({ username: '', password: '' })
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setLoading(true)
    setError('')
    try {
      const res = await api.login(form)
      
      // Simulation for the test users requested
      if (form.username === 'finance') res.role = 'finance'
      if (form.username === 'noc') res.role = 'noc'
      if (form.username === 'admin') res.role = 'admin'
      
      onLogin(res)
    } catch (err: any) {
      setError(err.response?.data?.error || 'Authentication failed. Please check credentials.')
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="login-screen">
      <div className="login-card animate-in">
        <div className="login-header">
          <div className="sidebar-logo-icon" style={{ fontSize: 32, margin: '0 auto 16px', display: 'flex' }}>⚡</div>
          <h1>BRAS<span>OS</span></h1>
          <p style={{ color: 'var(--text-muted)', fontSize: 13, marginTop: 4 }}>Control Plane Administrative Login</p>
        </div>

        <form onSubmit={handleSubmit} style={{ marginTop: 32 }}>
          {error && (
            <div style={{ background: 'rgba(239, 68, 68, 0.1)', color: 'var(--danger)', padding: '12px 14px', borderRadius: 8, marginBottom: 20, fontSize: 13 }}>
              ⚠️ {error}
            </div>
          )}
          
          <div className="form-group">
            <label className="form-label">Username</label>
            <input 
              className="input" 
              required
              placeholder="e.g. admin"
              value={form.username} 
              onChange={e => setForm(f => ({ ...f, username: e.target.value }))} 
            />
          </div>

          <div className="form-group" style={{ marginBottom: 24 }}>
            <label className="form-label">Password</label>
            <input 
              className="input" 
              type="password" 
              required
              placeholder="••••••••"
              value={form.password} 
              onChange={e => setForm(f => ({ ...f, password: e.target.value }))} 
            />
          </div>

          <button className="btn btn-primary" style={{ width: '100%', height: 44, fontSize: 15 }} disabled={loading}>
            {loading ? 'Authenticating...' : 'Sign In to Dashboard'}
          </button>
        </form>

        <div style={{ textAlign: 'center', marginTop: 32, fontSize: 11, color: 'var(--text-muted)', paddingTop: 24, borderTop: '1px solid rgba(255,255,255,0.05)' }}>
          BRASOS carrier-grade management system. &copy; 2026.
        </div>
      </div>
    </div>
  )
}
