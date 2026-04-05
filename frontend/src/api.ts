import axios from 'axios'

const api = axios.create({ baseURL: '/api/v1' })

api.interceptors.request.use((config) => {
  const authStr = localStorage.getItem('auth')
  if (authStr) {
    try {
      const auth = JSON.parse(authStr)
      if (auth && auth.token) {
        config.headers.Authorization = `Bearer ${auth.token}`
      }
    } catch (e) {}
  }
  return config
})

api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (error.response && error.response.status === 401) {
      if (window.location.pathname !== '/login') {
        localStorage.removeItem('auth')
        window.location.href = '/'
      }
    }
    return Promise.reject(error)
  }
)

export interface SystemStats {
  online_sessions: number
  total_rx_gbps: number
  total_tx_gbps: number
  cpu_load: number
  mem_used_mb: number
  mem_total_mb: number
  uptime_seconds: number
  updated_at: string
}

export interface User {
  id: string
  username: string
  status: 'active' | 'suspended' | 'expired'
  vlan_id?: number
  is_static_ip: boolean
  static_ip?: string
  profile_id?: string
  profile_name?: string
  expired_at?: string
  created_at: string
  updated_at: string
}

export interface Session {
  session_id: string
  username: string
  framed_ip: string
  mac_address?: string
  vlan_id?: number
  uptime: number
  rx_bytes: number
  tx_bytes: number
  rx_rate?: number
  tx_rate?: number
  started_at: string
  last_update: string
  profile_name?: string
}

export interface Profile {
  id: string
  name: string
  cir_rx: number
  cir_tx: number
  mir_rx: number
  mir_tx: number
  burst_rx: number
  burst_tx: number
  pool_name: string
  created_at: string
}

export interface IPPool {
  id: string
  name: string
  network: string
  gateway: string
  dns1: string
  dns2: string
  total: number
  used: number
  available: number
}

export interface ConnectionLog {
  id: string
  username: string
  event_type: 'connect' | 'disconnect' | 'flapping'
  framed_ip?: string
  reason?: string
  event_time: string
}

export interface Paginated<T> {
  data: T[]
  total: number
  page: number
  page_size: number
  total_pages: number
}

// ─── API calls ────────────────────────────────────────────────────────────────

export const fetchStats = (): Promise<SystemStats> =>
  api.get('/stats').then(r => r.data)

export const fetchSessions = (page = 1, pageSize = 50): Promise<Paginated<Session>> =>
  api.get('/sessions', { params: { page, page_size: pageSize } }).then(r => r.data)

export const kickSession = (username: string) =>
  api.delete(`/sessions/${username}`).then(r => r.data)

export const fetchUsers = (page = 1, search = '', status = '', pageSize = 50): Promise<Paginated<User>> =>
  api.get('/users', { params: { page, search, status, page_size: pageSize } }).then(r => r.data)

export const fetchUser = (username: string): Promise<User> =>
  api.get(`/users/${username}`).then(r => r.data)

export const createUser = (data: { username: string; password: string; profile_id?: string; vlan_id?: number; is_static_ip: boolean; static_ip?: string }) =>
  api.post('/users', data).then(r => r.data)

export const suspendUser = (username: string) =>
  api.post(`/users/${username}/suspend`).then(r => r.data)

export const unsuspendUser = (username: string) =>
  api.post(`/users/${username}/unsuspend`).then(r => r.data)

export const deleteUser = (username: string) =>
  api.delete(`/users/${username}`).then(r => r.data)

export const disconnectUser = (username: string) =>
  api.post(`/users/${username}/disconnect`).then(r => r.data)

export const fetchProfiles = (): Promise<Profile[]> =>
  api.get('/profiles').then(r => r.data)

export const createProfile = (data: Omit<Profile, 'id' | 'created_at'>) =>
  api.post('/profiles', data).then(r => r.data)

export const deleteProfile = (id: string) =>
  api.delete(`/profiles/${id}`).then(r => r.data)

export const fetchIPPools = (): Promise<IPPool[]> =>
  api.get('/pools').then(r => r.data)

export interface Invoice {
  id: string
  username: string
  amount: number
  period_start: string
  period_end: string
  status: 'unpaid' | 'paid' | 'overdue' | 'cancelled'
  paid_at?: string
  created_at: string
}

export const fetchInvoices = (username = '', status = ''): Promise<Invoice[]> =>
  api.get('/invoices', { params: { username, status } }).then(r => r.data)

export const payInvoice = (id: string) =>
  api.post(`/invoices/${id}/pay`).then(r => r.data)

export interface AuthResponse {
  token: string
  username: string
  role: string
}

export const login = (data: any): Promise<AuthResponse> =>
  api.post('/auth/login', data).then(r => r.data)

export const fetchLogs = (username = '', limit = 100): Promise<ConnectionLog[]> =>
  api.get('/logs', { params: { username, limit } }).then(r => r.data)

export const fetchHistory = (hours = 24): Promise<SystemStats[]> =>
  api.get('/stats/history', { params: { hours } }).then(r => r.data)
