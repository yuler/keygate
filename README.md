# keygate

内部用的 AI Key 集中网关（LLM Gateway / 内部用量代理）。

## 背景

DeepSeek 等上游 API Key 官方统计偏粗，单 Key 也难以按应用做细粒度限额。`keygate` 在上游挂载真实 API Key，在下游给自己的多个应用（如 WeBot、K41 等）签发虚拟 Key / 应用身份，所有请求经网关转发，集中控制额度与审计，避免单一服务把整把上游 Key 打爆。

定位为独立小服务、先当自用工具，不做对外卖 Key 的平台，也不和业务侧账号体系（如微信登录）耦合。

## 核心能力

- **上游管理**：DeepSeek、火山方舟 / 豆包（Ark）、阿里云百炼 / DashScope（OpenAI 兼容协议）；支持上游 Key 轮换、失败熔断与密钥隔离（加密落库，看板只显示掩码）。
- **下游鉴权与转发**：按应用签发虚拟 Key，透传请求与 SSE 流式响应。
- **计量与限额**：按应用统计并限制用量（日/月 token、费用 `$`、请求数），超限自动熔断。
- **审计看板**：React 管理后台查看每个应用的调用量、花费、失败率与最近请求。

## v1 已实现

1. 应用虚拟 Key 鉴权（`kg_…`，哈希存储；明文仅创建时返回一次）
2. 上游转发（含 SSE 透传）与上游 Key 隔离；同 provider 多 Key 按 priority 轮询，401/403/429/5xx 简单 failover
3. 请求 / token / 估算费用记账（异步落库，尽量不挡响应）
4. 按应用限额与超限熔断（可在看板重置）
5. Admin API + 内嵌 React 看板（`KEYGATE_ADMIN_TOKEN`）
6. 纯 Go SQLite（`modernc.org/sqlite`，默认无 CGO）+ 内置迁移
7. Docker / Compose（本地跑通即可；生产部署另议）

## 架构

```
apps/<WeBot|K41>/  --virtual key-->  keygate (/v1/*)  --upstream key-->  DeepSeek | Ark | DashScope
                                         |
                                    SQLite + Admin UI
```

建议布局：

- `cmd/keygate` — 入口（可嵌入 `webdist/`）
- `internal/` — config / db / store / proxy / quota / api
- `web/` — Vite + React 管理后台
- `migrations/` → `internal/db/migrations/`（goose 风格 SQL，启动时自动应用）

## Providers（OpenAI 兼容）

| Provider ID | 平台 | Base URL | Auth |
|---|---|---|---|
| `deepseek` | DeepSeek | `https://api.deepseek.com` | `Authorization: Bearer <key>` |
| `ark` | 火山方舟 / 豆包 | `https://ark.cn-beijing.volces.com/api/v3` | `Authorization: Bearer <key>` |
| `dashscope` | 阿里云百炼 | `https://dashscope.aliyuncs.com/compatible-mode/v1` | `Authorization: Bearer <key>` |

下游客户端把 OpenAI SDK 的 `base_url` 指到本网关，例如 `http://127.0.0.1:8080/v1`，`api_key` 使用签发的虚拟 Key。应用在创建时绑定一个 provider；网关按该 provider 选择上游 Key。

> 不要把真实上游 Key 提交进仓库。看板 / API 在创建上游 Key 后只保存密文与掩码。

## 本地运行

需要：Go 1.22+、Node 20+（或 pnpm）、可选 Docker。

```bash
cp .env.example .env
# 编辑 KEYGATE_ADMIN_TOKEN / KEYGATE_SECRET_KEY

# 构建前端并编译单二进制
make build

# 启动
KEYGATE_ADMIN_TOKEN=dev-admin-token-change-me \
KEYGATE_SECRET_KEY=dev-secret-change-me-32bytes!! \
KEYGATE_DB_PATH=./data/keygate.db \
./bin/keygate
```

打开 http://127.0.0.1:8080/ ，用 admin token 登录。

仅跑 API（开发时前端用 Vite 代理）：

```bash
# terminal 1
KEYGATE_ADMIN_TOKEN=dev-admin-token-change-me go run ./cmd/keygate

# terminal 2
cd web && pnpm install && pnpm dev
```

### 快速验收（不调用真实上游）

```bash
TOKEN=dev-admin-token-change-me

# 创建应用
curl -s -X POST http://127.0.0.1:8080/admin/api/apps \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"WeBot","provider":"deepseek","quota":{"daily_request_limit":1000}}'

# 签发虚拟 Key（响应里的 key 只出现一次）
curl -s -X POST http://127.0.0.1:8080/admin/api/apps/<app_id>/virtual-keys \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"name":"default"}'

# 挂载上游 Key（可用占位符；真实调用前换成有效 Key）
curl -s -X POST http://127.0.0.1:8080/admin/api/upstream-keys \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"provider":"deepseek","name":"prod","api_key":"sk-REPLACE_ME","priority":100}'
```

下游调用示例：

```bash
curl http://127.0.0.1:8080/v1/chat/completions \
  -H "Authorization: Bearer kg_..." \
  -H 'Content-Type: application/json' \
  -d '{"model":"deepseek-chat","messages":[{"role":"user","content":"hi"}]}'
```

## Docker

```bash
export KEYGATE_ADMIN_TOKEN=dev-admin-token-change-me
docker compose up --build
```

数据目录挂载在 named volume `keygate-data`（`/data/keygate.db`）。

## 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `KEYGATE_ADDR` | `:8080` | 监听地址 |
| `KEYGATE_ADMIN_TOKEN` | _(empty)_ | 管理后台 / Admin API Bearer |
| `KEYGATE_DB_PATH` | `./data/keygate.db` | SQLite 路径 |
| `KEYGATE_SECRET_KEY` | dev placeholder | 上游 Key 加密密钥（务必更换） |
| `KEYGATE_PRICE_PROMPT_PER_M` | `0.14` | 默认估算：每 1M prompt tokens USD |
| `KEYGATE_PRICE_COMPLETION_PER_M` | `0.28` | 默认估算：每 1M completion tokens USD |

费用为**估算**，用于限额与看板，不保证与账单一致。

## 测试

```bash
go test ./...
```

覆盖：虚拟 Key 鉴权、用量记账、限额熔断、上游 failover、SSE / 非流式代理（假上游）。

## 明确延后

- 生产部署（K8s / CDN / 托管）、高可用多实例
- 智能路由 / 按模型自动选 provider / 复杂负载策略
- Ollama、DeepSeek 以外的更多平台、Anthropic 协议
- 精细化成本与官方账单对账、告警通知渠道
- 多管理员 RBAC、SSO、微信登录
- 上游 Key 自动健康探测调度器（当前为请求路径上的失败计数）

## License

Private / internal use unless otherwise stated.
