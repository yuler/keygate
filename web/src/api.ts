const TOKEN_KEY = 'keygate_admin_token'

export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

export function setToken(token: string) {
  localStorage.setItem(TOKEN_KEY, token.trim())
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY)
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set('Content-Type', 'application/json')
  const token = getToken()
  if (token) headers.set('Authorization', `Bearer ${token}`)
  const res = await fetch(`/admin/api${path}`, { ...init, headers })
  if (res.status === 204) return undefined as T
  const text = await res.text()
  let data: any = null
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = { error: text }
  }
  if (!res.ok) {
    throw new Error(data?.error || res.statusText || 'request failed')
  }
  return data as T
}

export type Overview = {
  apps: number
  active_apps: number
  circuit_open_apps: number
  virtual_keys: number
  upstream_keys: number
  requests_today: number
  tokens_today: number
  cost_today_usd: number
  failure_rate_today: number
}

export type Provider = { ID: string; Name: string; BaseURL: string; Description: string } | {
  id: string
  name: string
  base_url?: string
  BaseURL?: string
  description?: string
}

export type Quota = {
  app_id?: string
  daily_token_limit: number
  monthly_token_limit: number
  daily_cost_limit_usd: number
  monthly_cost_limit_usd: number
  daily_request_limit: number
  monthly_request_limit: number
}

export type UsageBucket = {
  app_id: string
  period: string
  request_count: number
  success_count: number
  failure_count: number
  prompt_tokens: number
  completion_tokens: number
  total_tokens: number
  cost_usd: number
}

export type AppRow = {
  id: string
  name: string
  description: string
  provider: string
  status: string
  circuit_reason?: string
  created_at: string
  updated_at: string
  quota: Quota
  usage_today: UsageBucket
  usage_month: UsageBucket
}

export type VirtualKey = {
  id: string
  app_id: string
  name: string
  key_prefix: string
  status: string
  created_at: string
  key?: string
}

export type UpstreamKey = {
  id: string
  provider: string
  name: string
  masked_key: string
  status: string
  priority: number
  fail_count: number
  last_error?: string
  created_at: string
}

export type RequestLog = {
  id: string
  app_id: string
  provider: string
  model: string
  method: string
  path: string
  status_code: number
  stream: boolean
  total_tokens: number
  cost_usd: number
  latency_ms: number
  error?: string
  created_at: string
}

export const api = {
  overview: () => request<Overview>('/overview'),
  providers: () => request<any[]>('/providers'),
  apps: () => request<AppRow[]>('/apps'),
  createApp: (body: any) => request('/apps', { method: 'POST', body: JSON.stringify(body) }),
  updateApp: (id: string, body: any) => request(`/apps/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteApp: (id: string) => request(`/apps/${id}`, { method: 'DELETE' }),
  putQuota: (id: string, body: Quota) => request(`/apps/${id}/quota`, { method: 'PUT', body: JSON.stringify(body) }),
  resetCircuit: (id: string) => request(`/apps/${id}/circuit/reset`, { method: 'POST' }),
  virtualKeys: (appId?: string) => request<VirtualKey[]>(`/virtual-keys${appId ? `?app_id=${encodeURIComponent(appId)}` : ''}`),
  createVirtualKey: (appId: string, name: string) =>
    request<VirtualKey>(`/apps/${appId}/virtual-keys`, { method: 'POST', body: JSON.stringify({ name }) }),
  revokeVirtualKey: (id: string) => request(`/virtual-keys/${id}/revoke`, { method: 'POST' }),
  upstreamKeys: (provider?: string) =>
    request<UpstreamKey[]>(`/upstream-keys${provider ? `?provider=${encodeURIComponent(provider)}` : ''}`),
  createUpstreamKey: (body: any) => request('/upstream-keys', { method: 'POST', body: JSON.stringify(body) }),
  patchUpstreamKey: (id: string, status: string) =>
    request(`/upstream-keys/${id}`, { method: 'PATCH', body: JSON.stringify({ status }) }),
  deleteUpstreamKey: (id: string) => request(`/upstream-keys/${id}`, { method: 'DELETE' }),
  usageDaily: (appId?: string) =>
    request<UsageBucket[]>(`/usage/daily?limit=30${appId ? `&app_id=${encodeURIComponent(appId)}` : ''}`),
  usageRequests: (appId?: string) =>
    request<RequestLog[]>(`/usage/requests?limit=80${appId ? `&app_id=${encodeURIComponent(appId)}` : ''}`),
}
