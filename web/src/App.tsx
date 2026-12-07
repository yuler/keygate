import { useEffect, useMemo, useState } from 'react'
import type { FormEvent } from 'react'
import {
  api,
  clearToken,
  getToken,
  setToken,
} from './api'
import type {
  AppRow,
  Overview,
  RequestLog,
  UpstreamKey,
  UsageBucket,
  VirtualKey,
} from './api'
import './index.css'

type Tab = 'overview' | 'apps' | 'virtual' | 'upstream' | 'usage'

const emptyQuota = {
  daily_token_limit: 0,
  monthly_token_limit: 0,
  daily_cost_limit_usd: 0,
  monthly_cost_limit_usd: 0,
  daily_request_limit: 0,
  monthly_request_limit: 0,
}

function money(n: number) {
  return `$${(n || 0).toFixed(4)}`
}
function num(n: number) {
  return new Intl.NumberFormat().format(n || 0)
}
function pct(n: number) {
  return `${((n || 0) * 100).toFixed(1)}%`
}

export default function App() {
  const [token, setTok] = useState(getToken())
  const [tab, setTab] = useState<Tab>('overview')
  const [error, setError] = useState('')
  const [overview, setOverview] = useState<Overview | null>(null)
  const [apps, setApps] = useState<AppRow[]>([])
  const [vkeys, setVkeys] = useState<VirtualKey[]>([])
  const [ukeys, setUkeys] = useState<UpstreamKey[]>([])
  const [daily, setDaily] = useState<UsageBucket[]>([])
  const [requests, setRequests] = useState<RequestLog[]>([])
  const [providers, setProviders] = useState<any[]>([])
  const [createdKey, setCreatedKey] = useState('')
  const [busy, setBusy] = useState(false)

  const [appForm, setAppForm] = useState({
    name: '',
    description: '',
    provider: 'deepseek',
    ...emptyQuota,
  })
  const [vkForm, setVkForm] = useState({ app_id: '', name: 'default' })
  const [ukForm, setUkForm] = useState({ provider: 'deepseek', name: '', api_key: '', priority: 100 })

  async function refresh() {
    setError('')
    try {
      const [o, a, v, u, d, r, p] = await Promise.all([
        api.overview(),
        api.apps(),
        api.virtualKeys(),
        api.upstreamKeys(),
        api.usageDaily(),
        api.usageRequests(),
        api.providers(),
      ])
      setOverview(o)
      setApps(a || [])
      setVkeys(v || [])
      setUkeys(u || [])
      setDaily(d || [])
      setRequests(r || [])
      setProviders(p || [])
      if (!vkForm.app_id && a?.[0]?.id) setVkForm((f) => ({ ...f, app_id: a[0].id }))
    } catch (e: any) {
      setError(e.message || String(e))
      if (String(e.message || '').includes('unauthorized')) {
        clearToken()
        setTok('')
      }
    }
  }

  useEffect(() => {
    if (token) refresh()
  }, [token])

  const maxTokens = useMemo(() => Math.max(1, ...daily.map((x) => x.total_tokens || 0)), [daily])

  function onLogin(e: FormEvent) {
    e.preventDefault()
    const fd = new FormData(e.target as HTMLFormElement)
    const t = String(fd.get('token') || '')
    setToken(t)
    setTok(t)
  }

  if (!token) {
    return (
      <div className="login">
        <form className="card form" onSubmit={onLogin}>
          <h2>keygate admin</h2>
          <p className="muted">使用环境变量 <span className="mono">KEYGATE_ADMIN_TOKEN</span> 登录内部看板。</p>
          <label>
            Admin token
            <input name="token" type="password" placeholder="dev-admin-token-change-me" required />
          </label>
          <button className="btn primary" type="submit">进入看板</button>
        </form>
      </div>
    )
  }

  async function createApp(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.createApp({
        name: appForm.name,
        description: appForm.description,
        provider: appForm.provider,
        quota: {
          daily_token_limit: Number(appForm.daily_token_limit) || 0,
          monthly_token_limit: Number(appForm.monthly_token_limit) || 0,
          daily_cost_limit_usd: Number(appForm.daily_cost_limit_usd) || 0,
          monthly_cost_limit_usd: Number(appForm.monthly_cost_limit_usd) || 0,
          daily_request_limit: Number(appForm.daily_request_limit) || 0,
          monthly_request_limit: Number(appForm.monthly_request_limit) || 0,
        },
      })
      setAppForm({ name: '', description: '', provider: 'deepseek', ...emptyQuota })
      await refresh()
    } catch (err: any) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  async function createVK(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    setCreatedKey('')
    try {
      const vk = await api.createVirtualKey(vkForm.app_id, vkForm.name)
      setCreatedKey(vk.key || '')
      await refresh()
    } catch (err: any) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  async function createUK(e: FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await api.createUpstreamKey(ukForm)
      setUkForm({ provider: ukForm.provider, name: '', api_key: '', priority: 100 })
      await refresh()
    } catch (err: any) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="app-shell">
      <div className="topbar">
        <div className="brand">
          <h1>keygate</h1>
          <span>内部 AI Key 网关 · 用量 / 限额 / 审计</span>
        </div>
        <div className="actions">
          <button className="btn ghost" onClick={() => refresh()}>刷新</button>
          <button className="btn" onClick={() => { clearToken(); setTok('') }}>退出</button>
        </div>
      </div>

      <div className="nav" style={{ marginBottom: 16 }}>
        {([
          ['overview', '总览'],
          ['apps', '应用 / 限额'],
          ['virtual', '虚拟 Key'],
          ['upstream', '上游 Key'],
          ['usage', '用量审计'],
        ] as [Tab, string][]).map(([id, label]) => (
          <button key={id} className={tab === id ? 'active' : ''} onClick={() => setTab(id)}>{label}</button>
        ))}
      </div>

      {error && <div className="error">{error}</div>}
      {createdKey && (
        <div className="banner">
          虚拟 Key 只显示一次，请立即保存： <span className="mono">{createdKey}</span>
        </div>
      )}

      {tab === 'overview' && overview && (
        <div className="grid" style={{ gap: 16 }}>
          <div className="grid stats">
            <div className="card"><div className="stat-label">应用</div><div className="stat-value">{overview.apps}</div><div className="muted">活跃 {overview.active_apps} · 熔断 {overview.circuit_open_apps}</div></div>
            <div className="card"><div className="stat-label">今日请求</div><div className="stat-value">{num(overview.requests_today)}</div><div className="muted">失败率 {pct(overview.failure_rate_today)}</div></div>
            <div className="card"><div className="stat-label">今日 Tokens</div><div className="stat-value">{num(overview.tokens_today)}</div></div>
            <div className="card"><div className="stat-label">今日花费 (估)</div><div className="stat-value">{money(overview.cost_today_usd)}</div></div>
            <div className="card"><div className="stat-label">虚拟 Key</div><div className="stat-value">{overview.virtual_keys}</div></div>
            <div className="card"><div className="stat-label">上游 Key</div><div className="stat-value">{overview.upstream_keys}</div></div>
          </div>
          <div className="card">
            <h3>近 30 日 token 用量</h3>
            <div className="bars">
              {[...daily].reverse().map((d) => (
                <div className="bar-row" key={`${d.app_id}-${d.period}`}>
                  <span className="mono">{d.period.slice(5)}</span>
                  <div className="bar-track"><div className="bar-fill" style={{ width: `${Math.max(4, (d.total_tokens / maxTokens) * 100)}%` }} /></div>
                  <span>{num(d.total_tokens)}</span>
                </div>
              ))}
              {daily.length === 0 && <div className="muted">暂无用量</div>}
            </div>
          </div>
          <div className="card">
            <h3>Providers</h3>
            <div className="table-wrap">
              <table>
                <thead><tr><th>ID</th><th>名称</th><th>Base URL</th></tr></thead>
                <tbody>
                  {providers.map((p) => (
                    <tr key={p.id}>
                      <td className="mono">{p.id}</td>
                      <td>{p.name}</td>
                      <td className="mono">{p.base_url}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}

      {tab === 'apps' && (
        <div className="grid" style={{ gap: 16 }}>
          <form className="card form" onSubmit={createApp}>
            <h3>创建应用</h3>
            <div className="form row">
              <label>名称<input value={appForm.name} onChange={(e) => setAppForm({ ...appForm, name: e.target.value })} required placeholder="WeBot" /></label>
              <label>Provider
                <select value={appForm.provider} onChange={(e) => setAppForm({ ...appForm, provider: e.target.value })}>
                  <option value="deepseek">deepseek</option>
                  <option value="ark">ark (豆包/火山方舟)</option>
                  <option value="dashscope">dashscope (百炼)</option>
                </select>
              </label>
              <label>描述<input value={appForm.description} onChange={(e) => setAppForm({ ...appForm, description: e.target.value })} placeholder="可选" /></label>
            </div>
            <div className="form row">
              <label>日请求限额<input type="number" value={appForm.daily_request_limit} onChange={(e) => setAppForm({ ...appForm, daily_request_limit: Number(e.target.value) })} /></label>
              <label>月请求限额<input type="number" value={appForm.monthly_request_limit} onChange={(e) => setAppForm({ ...appForm, monthly_request_limit: Number(e.target.value) })} /></label>
              <label>日 token 限额<input type="number" value={appForm.daily_token_limit} onChange={(e) => setAppForm({ ...appForm, daily_token_limit: Number(e.target.value) })} /></label>
              <label>月 token 限额<input type="number" value={appForm.monthly_token_limit} onChange={(e) => setAppForm({ ...appForm, monthly_token_limit: Number(e.target.value) })} /></label>
              <label>日费用限额 USD<input type="number" step="0.01" value={appForm.daily_cost_limit_usd} onChange={(e) => setAppForm({ ...appForm, daily_cost_limit_usd: Number(e.target.value) })} /></label>
              <label>月费用限额 USD<input type="number" step="0.01" value={appForm.monthly_cost_limit_usd} onChange={(e) => setAppForm({ ...appForm, monthly_cost_limit_usd: Number(e.target.value) })} /></label>
            </div>
            <p className="muted">限额填 0 表示不限制。超限后自动熔断，可在列表中重置。</p>
            <button className="btn primary" disabled={busy} type="submit">创建</button>
          </form>

          <div className="card table-wrap">
            <h3>应用列表</h3>
            <table>
              <thead>
                <tr>
                  <th>应用</th><th>Provider</th><th>状态</th><th>今日</th><th>本月</th><th>限额</th><th>操作</th>
                </tr>
              </thead>
              <tbody>
                {apps.map((a) => (
                  <tr key={a.id}>
                    <td>
                      <div><strong>{a.name}</strong></div>
                      <div className="mono muted">{a.id}</div>
                      {a.description && <div className="muted">{a.description}</div>}
                    </td>
                    <td className="mono">{a.provider}</td>
                    <td>
                      <span className={`pill ${a.status}`}>{a.status}</span>
                      {a.circuit_reason && <div className="danger" style={{ marginTop: 6 }}>{a.circuit_reason}</div>}
                    </td>
                    <td>{num(a.usage_today?.request_count)} req<br />{num(a.usage_today?.total_tokens)} tok<br />{money(a.usage_today?.cost_usd)}</td>
                    <td>{num(a.usage_month?.request_count)} req<br />{num(a.usage_month?.total_tokens)} tok<br />{money(a.usage_month?.cost_usd)}</td>
                    <td className="muted">
                      req d/m: {a.quota?.daily_request_limit || '∞'}/{a.quota?.monthly_request_limit || '∞'}<br />
                      tok d/m: {a.quota?.daily_token_limit || '∞'}/{a.quota?.monthly_token_limit || '∞'}<br />
                      $ d/m: {a.quota?.daily_cost_limit_usd || '∞'}/{a.quota?.monthly_cost_limit_usd || '∞'}
                    </td>
                    <td className="actions">
                      {a.status === 'circuit_open' && (
                        <button className="btn" onClick={async () => { await api.resetCircuit(a.id); refresh() }}>重置熔断</button>
                      )}
                      {a.status !== 'disabled' ? (
                        <button className="btn" onClick={async () => { await api.updateApp(a.id, { status: 'disabled' }); refresh() }}>停用</button>
                      ) : (
                        <button className="btn" onClick={async () => { await api.updateApp(a.id, { status: 'active' }); refresh() }}>启用</button>
                      )}
                      <button className="btn danger" onClick={async () => { if (confirm(`删除应用 ${a.name}?`)) { await api.deleteApp(a.id); refresh() } }}>删除</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === 'virtual' && (
        <div className="grid" style={{ gap: 16 }}>
          <form className="card form" onSubmit={createVK}>
            <h3>签发虚拟 Key</h3>
            <div className="form row">
              <label>应用
                <select value={vkForm.app_id} onChange={(e) => setVkForm({ ...vkForm, app_id: e.target.value })} required>
                  <option value="" disabled>选择应用</option>
                  {apps.map((a) => <option key={a.id} value={a.id}>{a.name} ({a.provider})</option>)}
                </select>
              </label>
              <label>名称<input value={vkForm.name} onChange={(e) => setVkForm({ ...vkForm, name: e.target.value })} /></label>
            </div>
            <button className="btn primary" disabled={busy || !vkForm.app_id} type="submit">签发</button>
          </form>
          <div className="card table-wrap">
            <h3>虚拟 Key</h3>
            <table>
              <thead><tr><th>名称</th><th>App</th><th>前缀</th><th>状态</th><th>创建时间</th><th></th></tr></thead>
              <tbody>
                {vkeys.map((k) => (
                  <tr key={k.id}>
                    <td>{k.name}<div className="mono muted">{k.id}</div></td>
                    <td className="mono">{k.app_id}</td>
                    <td className="mono">{k.key_prefix}…</td>
                    <td><span className={`pill ${k.status}`}>{k.status}</span></td>
                    <td className="muted">{new Date(k.created_at).toLocaleString()}</td>
                    <td>
                      {k.status === 'active' && (
                        <button className="btn danger" onClick={async () => { await api.revokeVirtualKey(k.id); refresh() }}>吊销</button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === 'upstream' && (
        <div className="grid" style={{ gap: 16 }}>
          <form className="card form" onSubmit={createUK}>
            <h3>挂载上游 Key</h3>
            <p className="muted">密钥加密存储；创建后只显示掩码，不会再次返回明文。</p>
            <div className="form row">
              <label>Provider
                <select value={ukForm.provider} onChange={(e) => setUkForm({ ...ukForm, provider: e.target.value })}>
                  <option value="deepseek">deepseek</option>
                  <option value="ark">ark</option>
                  <option value="dashscope">dashscope</option>
                </select>
              </label>
              <label>名称<input value={ukForm.name} onChange={(e) => setUkForm({ ...ukForm, name: e.target.value })} placeholder="prod-1" /></label>
              <label>Priority<input type="number" value={ukForm.priority} onChange={(e) => setUkForm({ ...ukForm, priority: Number(e.target.value) })} /></label>
              <label>API Key<input value={ukForm.api_key} onChange={(e) => setUkForm({ ...ukForm, api_key: e.target.value })} required placeholder="sk-..." /></label>
            </div>
            <button className="btn primary" disabled={busy} type="submit">添加</button>
          </form>
          <div className="card table-wrap">
            <h3>上游 Key</h3>
            <table>
              <thead><tr><th>名称</th><th>Provider</th><th>掩码</th><th>优先级</th><th>状态</th><th>失败</th><th></th></tr></thead>
              <tbody>
                {ukeys.map((k) => (
                  <tr key={k.id}>
                    <td>{k.name}<div className="mono muted">{k.id}</div></td>
                    <td className="mono">{k.provider}</td>
                    <td className="mono">{k.masked_key}</td>
                    <td>{k.priority}</td>
                    <td><span className={`pill ${k.status}`}>{k.status}</span>{k.last_error && <div className="danger">{k.last_error}</div>}</td>
                    <td>{k.fail_count}</td>
                    <td className="actions">
                      {k.status !== 'active' ? (
                        <button className="btn" onClick={async () => { await api.patchUpstreamKey(k.id, 'active'); refresh() }}>启用</button>
                      ) : (
                        <button className="btn" onClick={async () => { await api.patchUpstreamKey(k.id, 'disabled'); refresh() }}>停用</button>
                      )}
                      <button className="btn danger" onClick={async () => { if (confirm('删除该上游 Key?')) { await api.deleteUpstreamKey(k.id); refresh() } }}>删除</button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === 'usage' && (
        <div className="grid" style={{ gap: 16 }}>
          <div className="card table-wrap">
            <h3>每日汇总</h3>
            <table>
              <thead><tr><th>日</th><th>App</th><th>请求</th><th>成功</th><th>失败</th><th>Tokens</th><th>花费</th></tr></thead>
              <tbody>
                {daily.map((d) => (
                  <tr key={`${d.app_id}-${d.period}`}>
                    <td className="mono">{d.period}</td>
                    <td className="mono">{d.app_id}</td>
                    <td>{num(d.request_count)}</td>
                    <td>{num(d.success_count)}</td>
                    <td>{num(d.failure_count)}</td>
                    <td>{num(d.total_tokens)}</td>
                    <td>{money(d.cost_usd)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="card table-wrap">
            <h3>最近请求</h3>
            <table>
              <thead><tr><th>时间</th><th>App</th><th>模型</th><th>状态</th><th>Tokens</th><th>延迟</th><th>错误</th></tr></thead>
              <tbody>
                {requests.map((r) => (
                  <tr key={r.id}>
                    <td className="muted">{new Date(r.created_at).toLocaleString()}</td>
                    <td className="mono">{r.app_id}</td>
                    <td>{r.model || '-'}<div className="mono muted">{r.method} {r.path}{r.stream ? ' · sse' : ''}</div></td>
                    <td className={r.status_code >= 400 ? 'danger' : 'ok'}>{r.status_code}</td>
                    <td>{num(r.total_tokens)} · {money(r.cost_usd)}</td>
                    <td>{r.latency_ms}ms</td>
                    <td className="danger">{r.error}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
