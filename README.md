# 🚀 文件下载器 v3.0

> **离线下载中转站** —— 把慢速/不稳定的外链丢给服务器，多线程拉回本地
>
> Go + Gin + GORM ｜ Vue 3 + TypeScript + Vite ｜ MySQL 8 ｜ Docker 三阶段构建

<p align="left">
  <img alt="Go" src="https://img.shields.io/badge/Go-1.23-00ADD8?logo=go&logoColor=white">
  <img alt="Vue" src="https://img.shields.io/badge/Vue-3.4-4FC08D?logo=vue.js&logoColor=white">
  <img alt="TypeScript" src="https://img.shields.io/badge/TypeScript-5.5-3178C6?logo=typescript&logoColor=white">
  <img alt="MySQL" src="https://img.shields.io/badge/MySQL-8.0-4479A1?logo=mysql&logoColor=white">
  <img alt="Docker" src="https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&logoColor=white">
  <img alt="License" src="https://img.shields.io/badge/license-MIT-green">
</p>

---

## 📖 这是什么

一个自托管的**下载中转服务**。你在网页上填入一个文件链接，服务端替你把它下载到自己的磁盘（或对象存储），
你再从本地以满速取回。适合这些场景：

- 外网资源到你本机很慢，但服务器到源站很快
- 需要断点续传、多线程加速的大文件
- 想把零散资源归档、分享给他人，或挂载到本地播放器
- 定时抓取某个固定 URL（比如每日数据包）

**它不做的事**：不提供资源、不绕过任何付费/鉴权、不解析付费网盘。

---

## ⚡ 快速开始

### 方式一：Docker 一键部署（推荐）

```bash
git clone https://github.com/leaf2019820/down.git
cd down
docker compose up -d --build
```

打开 <http://localhost:3000> 即可。

> **数据库、表结构、JWT 密钥全部自动生成**，不需要写任何配置。
> **首个注册的账号自动成为管理员。**

首次构建约 3–5 分钟（要拉 Alpine、装 Node、编译 Go、构建前端），之后走缓存会快很多。

### 方式二：使用外部数据库

```bash
cp .env.example .env
# 编辑 .env，填 DB_HOST / DB_PORT / DB_USER / DB_PASSWORD / DB_NAME

docker compose -f docker-compose.yml -f docker-compose.external-db.yml up -d
```

`docker-compose.external-db.yml` 用 `profiles` 关闭内置 MySQL，
`app` 的 `depends_on` 指向未激活的 profile 时会自动忽略，无需新版 compose 语法。

### 方式三：本地开发（需要 Go 1.23+ 与 MySQL 8）

```bash
cp config.example.yaml config.yaml   # 填数据库账号；其余可留空
go run ./cmd/server
```

前端单独开发：

```bash
cd web
npm install
npm run dev      # 自动把 /api 与 /dav 代理到 :3000
```

---

## ✨ 功能

### 账号体系

| 功能 | 说明 |
| --- | --- |
| 密码登录 | bcrypt 哈希，至少 8 位且含字母+数字 |
| 邮箱验证码登录 | 需接入外部验证码服务 |
| 注册 | 第一个用户自动成为管理员 |
| 找回密码 | 通过验证码重置 |
| 修改密码 | 原密码或验证码二选一 |
| 变更邮箱 | 新邮箱验证码 + 密码确认 |
| 登录记录 | 记录 IP、时间、User-Agent |

### 下载引擎

- **多线程分片**：≥ 4 MB 且源站支持 `Range` 时自动分片，默认 4 线程，上限 8
- **断点续传**：暂停/中断后保留已下载字节，恢复时从断点继续
- **秒传去重**：SHA-256 命中已有文件则直接复用，不重复占盘
- **排队调度**：超出并发上限自动排队，而非直接报错
- **全局限速**：管理后台设置 MB/s，所有任务共享
- **实时进度**：SSE (`/api/events`) 推送百分比、速度、ETA
- **任务控制**：暂停 / 继续 / 重试 / 取消
- **批量导入**：拖入 `.txt`，每行一个 URL
- **定时任务**：5 段 cron 表达式定期抓取固定链接

> 分片探测用 `GET + Range: bytes=0-0` 而非 `HEAD`——很多镜像站对 `HEAD`
> 返回 302 或不带 `Accept-Ranges`，只有真正发 Range 请求才能确认。

### 文件管理

- **在线预览**：图片 / 文本 / PDF / 视频 / 音频（支持 `Range` 拖动播放）
- **图片缩略图**：自动生成，列表加载更快
- **批量操作**：多选删除、多选分享
- **筛选排序**：按类型筛选，按时间 / 大小 / 名称排序
- **回收站**：默认保留 7 天，可恢复或彻底删除
- **分享链接**：可设有效期、访问密码、最大下载次数
- **配额管理**：每用户存储配额与用量统计

### 协作与开放接口

- **团队空间**：多人共享文件，创建者管理成员（默认上限 50 人）
- **WebDAV 只读挂载**：`/dav` 路径，支持 `OPTIONS / GET / HEAD / PROPFIND`，
  可直接用系统文件管理器或播放器挂载
- **API Key**：`X-API-Key` 头，SHA-256 存储，可随时吊销
- **浏览器插件接口**：`/api/ext/submit` 支持带 API Key 提交
- **磁力链接校验**：`/api/torrent/validate`

### 运维与存储

- **多存储后端**：本地磁盘 / S3 兼容（阿里云 OSS、MinIO、AWS S3），后台可切换
- **健康检查**：`/api/health`，Docker `HEALTHCHECK` 内置
- **统计面板**：文件数、类型占比、下载趋势、热门文件
- **管理后台**：概览 / 存储后端 / 系统设置 / 验证码服务 / 用户管理

---

## 🏗️ 架构

```
┌─────────────────────────────────────────────┐
│  web/   Vue 3 + TypeScript + Pinia + Vite   │
│         构建产物 → public/                   │
└───────────────────┬─────────────────────────┘
                    │ REST + SSE
┌───────────────────▼─────────────────────────┐
│  Gin  ──  JWT / API Key / 限流 / SSRF 防护   │
│    /api/auth       注册登录、验证码、改密    │
│    /api/download   下载任务、进度、SSE       │
│    /api/files      列表、预览、缩略图        │
│    /api/trash      回收站                    │
│    /api/shares     分享链接                  │
│    /api/teams      团队空间                  │
│    /api/scheduled  定时任务                  │
│    /api/stats      统计                      │
│    /api/admin      管理后台                  │
│    /api/ext        浏览器插件                │
│    /api/torrent    磁力校验                  │
│    /dav            WebDAV 只读               │
└───────────────────┬─────────────────────────┘
                    │
┌───────────────────▼─────────────────────────┐
│  download.TaskManager                        │
│    队列 / 信号量并发 / 分片 / 续传 / 限速     │
│    / 秒传 / 临时文件 / 进度持久化             │
└───────────────────┬─────────────────────────┘
                    │
┌───────────────────▼─────────────────────────┐
│  storage.Provider  ──  local  |  s3          │
└───────────────────┬─────────────────────────┘
                    │
              ┌─────▼─────┐
              │  MySQL 8  │
              └───────────┘
```

### 请求流转

```
浏览器 → POST /api/download {url}
       → safeurl 校验（协议 / 内网 / 白名单）
       → 入队，SSE 推 "queued"
       → 取到并发槽 → GET + Range 探测大小
       → 支持 Range 且 ≥4MB ? 分片并发 : 单连接
       → 落到 temp/ → 校验 SHA-256
       → 命中已有文件 ? 秒传复用 : 移入存储后端
       → SSE 推完成，前端从 /api/files/:id/download 取回
```

---

## 📂 目录结构

```
cmd/server/              程序入口（配置→DB→JWT→存储→调度→优雅关闭）
internal/
  api/                   HTTP 接口
    api.go               路由总装、SPA 兜底、静态资源
    admin/               管理后台、API Key 管理
    auth/                注册、登录、验证码、改密改邮箱
    download/            下载任务、进度、SSE、历史
    file/                文件列表、预览、缩略图、下载、回收站
    share/               分享链接
    scheduled/           定时任务 CRUD
    stats/               统计
    team/                团队空间
    ext/                 浏览器插件接口
    torrent/             磁力链接校验
    webdav/              WebDAV 只读
    monitor/             系统与访客位置
  auth/                  JWT 签发校验、API Key 哈希
  config/                Viper 配置（env > config.yaml > 默认值）
  db/                    GORM 模型、自动迁移、系统设置、历史修复
  download/              下载引擎（分片、限速、缩略图）
  email/ mail/           邮件发送（开发模式下验证码打印到日志）
  verifymail/            外部验证码服务客户端
  safeurl/               SSRF 防护（拨号层 + 重定向双重校验）
  storage/               存储抽象：local / s3
  scheduler/             cron 调度
  monitor/               系统资源采集
  location/              高德地图 IP 定位
  middleware/            JWT 解析、鉴权、限流
  task/                  过期文件清理
web/                     前端源码（Vue3 + TS）
  src/api/               HTTP 客户端封装
  src/components/        通用组件
  src/stores/            Pinia（user / tasks / theme）
  src/views/             页面视图
public/                  前端构建产物（由 Vite 输出，已被 .gitignore 忽略）
down.sql                 建表脚本（容器首次启动自动执行）
```

---

## ⚙️ 配置

### 配置优先级

```
环境变量  >  config.yaml  >  代码内置默认值
```

Docker 部署不需要 `config.yaml`；本地开发从 `config.example.yaml` 复制一份。

### 环境变量

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `APP_PORT` | 3000 | 宿主机端口（compose） |
| `SERVER_PORT` | 3000 | 容器内监听端口 |
| `SERVER_ENV` | production | `production` 关闭 Gin 调试输出 |
| `DB_HOST` | mysql | 数据库地址 |
| `DB_PORT` | 3306 | 数据库端口 |
| `DB_USER` | root | 数据库用户 |
| `DB_PASSWORD` | down_default_pwd | 数据库密码 |
| `DB_NAME` | down | 库名（不存在会自动创建） |
| `JWT_SECRET` | 自动生成 | 留空则首次启动生成并持久化到 `data/.jwt_secret` |
| `JWT_EXPIRES_IN` | 7 | 令牌有效期（天） |
| `VERIFY_MAIL_URL` | 空 | 验证码服务地址 |
| `VERIFY_MAIL_KEY` | 空 | 验证码服务 API Key（`ak_` 开头） |
| `SMTP_HOST` | smtp.qq.com | 留空即开发模式 |
| `SMTP_PORT` | 465 | 465 隐式 TLS，其余走 STARTTLS |
| `SMTP_USERNAME` | 空 | 完整邮箱地址 |
| `SMTP_PASSWORD` | 空 | **授权码**，不是登录密码 |
| `SMTP_DEV_MODE` | 空 | 强制开发模式，验证码只打日志 |
| `AMAP_API_KEY` | 空 | 高德地图 Key，用于页脚显示服务器归属地 |
| `CORS_ORIGINS` | 空 | 逗号分隔，`*` 表示全放开 |
| `TRUSTED_PROXIES` | 空 | 反代场景下信任的代理 IP |
| `ALLOWED_HOSTS` | 空 | 下载域名白名单，空则不限 |
| `RATE_LIMIT_PER_MINUTE` | 120 | 每分钟请求上限 |
| `MAX_CONCURRENT_DOWNLOADS` | 5 | 单用户并发下载数 |
| `MAX_FILE_SIZE_MB` | 2048 | 单文件大小上限 |
| `FILE_RETENTION_HOURS` | 24 | 文件保留时长 |
| `ALLOW_ANONYMOUS_DOWNLOAD` | true | 是否允许未登录下载 |
| `ALLOW_PRIVATE_IP_DOWNLOAD` | false | 允许下载内网地址（**谨慎**） |
| `TOKEN_MAX_AGE_MINUTES` | 0 | >0 时额外限制令牌签发时间 |

> 构建期参数：`ALPINE_BASE` / `NPM_REGISTRY` / `GO_VERSION` / `GO_MIRROR` /
> `ALPINE_MIRROR_HOST` / `GOPROXY`，默认全部指向国内镜像，见 `.env.example`。

### 运行时设置（管理后台修改，保存即生效）

| 设置项 | 默认 | 说明 |
| --- | --- | --- |
| `max_global_downloads` | 10 | 服务器总并发下载数 |
| `max_concurrent_downloads` | 5 | 单用户并发下载数 |
| `segment_count` | 4 | 分片线程数，1 = 关闭分片 |
| `max_speed_mbps` | 0 | 全局限速 MB/s，0 = 不限 |
| `queue_enabled` | true | 超并发时排队而非报错 |
| `max_file_size_mb` | 2048 | 单文件大小上限 |
| `file_retention_hours` | 24 | 文件保留时长 |
| `cleanup_interval_minutes` | 60 | 清理任务间隔 |
| `trash_retention_days` | 7 | 回收站保留天数 |
| `default_storage_quota_mb` | 0 | 新用户配额，0 = 不限 |
| `max_team_members` | 50 | 团队空间成员上限 |
| `allow_registration` | true | 是否开放注册 |
| `storage_provider` | local | `local` 或 `s3` |
| `s3_endpoint` / `s3_bucket` / `s3_region` | 空 | S3 兼容服务参数 |
| `s3_access_key` / `s3_secret_key` | 空 | 密钥（API 不回传明文） |
| `s3_use_ssl` / `s3_path_style` | true / false | 协议与访问风格 |
| `verify_required_register` | true | 注册需验证码 |
| `verify_required_login` | false | 登录需验证码 |
| `allow_password_reset` | true | 允许找回密码 |

---

## 🔌 API 速查

```bash
# 健康检查
curl http://localhost:3000/api/health

# 登录
curl -X POST http://localhost:3000/api/auth/login \
  -H 'Content-Type: application/json' \
  -d '{"email":"me@example.com","password":"12345678"}'

# 创建下载任务（匿名可用，取决于配置）
curl -X POST http://localhost:3000/api/download \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/file.zip"}'

# 订阅进度（SSE）
curl -N http://localhost:3000/api/events

# 用 API Key 提交（开放接口 / 插件）
curl -X POST http://localhost:3000/api/ext/submit \
  -H 'X-API-Key: ak_你的密钥' \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://example.com/file.zip"}'
```

主要接口分组：

| 前缀 | 说明 | 鉴权 |
| --- | --- | --- |
| `/api/auth/*` | 登录、注册、验证码、改密 | 部分 |
| `/api/download`、`/api/progress/:id`、`/api/events` | 下载与进度 | 匿名可配 |
| `/api/files/*` | 列表、预览、缩略图、下载 | 部分 |
| `/api/trash/*` | 回收站 | ✅ |
| `/api/shares/*` | 分享（`/public/:token` 免登录） | 部分 |
| `/api/teams/*` | 团队空间 | ✅ |
| `/api/scheduled/*` | 定时任务 | ✅ |
| `/api/admin/*` | 管理后台 | 管理员 |
| `/api/ext/*` | 浏览器插件 | 可选 API Key |
| `/api/torrent/*` | 磁力校验 | 否 |
| `/dav/*` | WebDAV 只读 | ✅ |

---

## 🔒 安全

- **SSRF 防护**：在 `net.Dialer.Control` 的拨号层拦截内网/回环/链路本地/云元数据
  `169.254.0.0/16`，并对**重定向逐跳**重新校验；重定向时丢弃 `Authorization` 与 `Cookie`
- **JWT**：强制 `HS256`，校验 `exp` 必填，可选限制签发时间上限
- **API Key**：仅存 SHA-256 哈希，支持吊销
- **密码**：bcrypt，强度校验（≥8 位且含字母与数字）
- **验证码**：由外部服务管理，本项目不落库、不自行生成；错误次数与发送频率均有上限
- **路径穿越**：静态资源路径规范化 + 拒绝 `..`；文件名净化；文件归属校验
- **限流**：按 IP 每分钟请求数可配
- **密钥管理**：`config.yaml`、`.env`、`data/` 均已加入 `.gitignore`，
  仓库中不含任何真实凭据

> 如果确实需要下载内网地址，才把 `ALLOW_PRIVATE_IP_DOWNLOAD` 设为 `true`——
> 这会让服务器成为内网探测代理，请自行评估风险。

---

## 🗄️ 数据库

共 12 张表，`down.sql` 供容器首次启动时初始化，服务端 `AutoMigrate` 会补齐后续变更：

`users` `files` `download_tasks` `shares` `scheduled_tasks` `api_keys`
`verification_codes` `settings` `cleanup_logs` `teams` `team_members` `stat_daily`

启动时会自动修复两类历史遗留问题（早期版本留下的坑）：

1. `users.email` / `users.username` 被建成 `LONGTEXT` → 改为 `varchar`，
   否则 MySQL 报 `1170 (BLOB/TEXT column used in key specification)`
2. `download_tasks.status` 是 `ENUM` → 改为 `varchar`，避免 `AutoMigrate` 子句冲突

---

## 🎨 前端开发

```bash
cd web
npm install       # 或 pnpm install
npm run dev       # 开发服务器 :5173，自动代理 /api /dav 到 :3000
npm run build     # 类型检查 + 构建，产物输出到 ../public
npm run build:only  # 跳过类型检查直接构建（Docker 内使用）
```

Vite 的 `outDir` 指向 `../public`，Docker 构建时无需额外拷贝。
`public/assets/` 已在 `.gitignore` 中，构建产物不入库。

---

## 🐳 Docker 说明

三阶段构建，**最终镜像内既没有 Node 也没有 Go**：

| 阶段 | 基础镜像 | 做什么 |
| --- | --- | --- |
| `frontend` | `alpine:3.20` + apk nodejs/npm | 构建 Vue 前端 |
| `backend` | `alpine:3.20` + Go 1.23.4 | 编译静态二进制，拷贝前端产物 |
| 运行 | `alpine:3.20` | 仅二进制 + 静态资源 + CA 证书，以 `1000:1000` 运行 |

运行阶段用 `VOLUME ["/app/data", "/app/downloads", "/app/temp"]` 持久化，
`HEALTHCHECK` 调用 `downloader healthcheck`（内部请求 `/api/health`）。

> **为什么在 Alpine 里用 `apk add nodejs` 而不是官方 Node 压缩包？**
> 官方 `node-vXX-linux-x64.tar.gz` 是 glibc 构建，在 Alpine（musl）上会报
> `node: not found`（缺 `/lib64/ld-linux-x86-64.so.2`）。

---

## 🔧 常见问题

**注册收不到验证码**
未配置 SMTP 时是**预期行为**，验证码会打印在日志里：
```bash
docker compose logs -f app | grep 验证码
```
配置了 SMTP 仍收不到：QQ 邮箱必须用**授权码**（16 位），不是登录密码；端口用 465。

**提示"不允许访问内网或保留地址"**
这是 SSRF 防护，属于正常工作。确需内网下载才把 `ALLOW_PRIVATE_IP_DOWNLOAD` 设为 `true`。

**无法注册，提示未配置验证码服务**
注册依赖外部验证码服务。在 `.env` 填 `VERIFY_MAIL_URL` 与 `VERIFY_MAIL_KEY`，
或登录后台 → **验证码服务** 页签填写，保存即生效，无需重启。

**端口被占用**
改 `.env` 里的 `APP_PORT`（宿主机端口），或本地改 `config.yaml` 的 `server.port`。

**数据库连接失败**
容器部署：确认 `docker compose ps` 中 mysql 为 healthy，应用会自动重试最多 2 分钟。
本地部署：确认 MySQL 已启动、`config.yaml` 账号正确（库不存在会自动创建）。

**构建时前端产物缺失**
`npm run build:only` 失败通常是依赖没装好。Dockerfile 在构建后会检查
`/src/public/index.html` 是否存在，缺失会直接报错而不是产出一个空站点。

---

## 📄 许可

[MIT](LICENSE)

---

<sub>本项目仅用于个人/团队自建的下载中转，请遵守目标站点的服务条款与当地法律法规。</sub>
