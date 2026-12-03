# 🚀 文件下载器 v3

> Go + Gin + Vue 3 + TypeScript 的离线下载中转服务
> 队列调度 · 断点续传 · 秒传去重 · 在线预览 · 分享链接 · 定时任务 · 多存储后端 · 团队空间

---

## ⚡ 一键部署

```bash
docker compose up -d --build
```

打开 <http://localhost:3000>。数据库、表结构、JWT 密钥全部自动生成。

**首个注册的账号自动成为管理员。**

### 接入验证码邮件系统

本项目的注册、登录、找回密码、变更邮箱依赖独立的验证码服务：

```bash
# .env
VERIFY_MAIL_URL=https://mail.rxleaf.cn
VERIFY_MAIL_KEY=ak_xxxxxxxxxxxxxxxx
```

也可以登录后台 → **验证码服务** 页签填写，保存即生效，无需重启。

> 在邮件系统的「模板管理」中新建应用，就能拿到 `ak_` 开头的 API Key。
> 未配置时，已有账号仍可用密码登录，但无法注册。

### 使用外部数据库

```bash
cp .env.example .env
docker compose -f docker-compose.yml -f docker-compose.external-db.yml up -d
```

---

## ✨ 功能

### 账号
- 密码登录 / **邮箱验证码登录**（验证码服务可用时）
- 注册需验证码，**首个用户自动成为管理员**
- **找回密码**（验证码重置）
- **修改密码**（原密码或验证码）
- **变更邮箱**（新邮箱验证码 + 密码确认）

### 下载
- 排队调度，超出并发自动排队
- 暂停 / 继续 / 取消 / 重试，**断点续传进度可见**
- **多线程分片下载**（默认 4 线程，8 线程上限）
- **全局限速**（管理后台设置 MB/s）
- 秒传去重（SHA256 命中直接复用）
- 拖拽 .txt 批量导入
- SSE 实时进度推送

### 文件
- 在线预览：图片 / 文本 / PDF / 视频 / 音频（支持 Range）
- **图片自动生成缩略图**
- **批量选择、批量删除、批量分享**
- **按类型筛选、按时间/大小/名称排序**
- **回收站**（默认保留 7 天，可恢复）
- 分享链接：有效期、密码、下载次数限制
- 存储配额与用量统计

### 协作
- **团队空间**：多人共享文件，创建者管理成员

### 运维
- 多存储后端：本地 / S3 兼容（阿里云 OSS、MinIO、AWS S3）
- 定时下载任务（5 段 cron）
- 只读 WebDAV
- 开放 API Key
- **统计面板**：文件数、占比、下载趋势、热门文件
- 管理后台：概览 / 存储后端 / 系统设置 / 验证码服务 / 用户管理

### 扩展
- **浏览器插件接口**（`/api/ext/submit`，支持 API Key）
- **磁力链接校验**（`/api/torrent/validate`）

---

## 🏗️ 架构

```
Vue3 + Vite + TS（毛玻璃主题）
        │ REST + SSE
        ▼
Gin ── JWT / API Key / 限流 / SSRF 防护
  ├─ /api/auth       注册登录、验证码、改密改邮箱
  ├─ /api/download   下载任务
  ├─ /api/files      预览、缩略图、批量
  ├─ /api/trash      回收站
  ├─ /api/teams      团队空间
  ├─ /api/stats      统计
  ├─ /api/admin      管理后台
  ├─ /api/ext        浏览器插件
  └─ /dav            WebDAV
        ▼
download.TaskManager（队列 / 分片 / 续传 / 限速 / 秒传）
        ▼
storage.Provider ── local | s3
        ▼
MySQL
```

## 📂 目录

```
cmd/server/           程序入口
internal/
  api/                HTTP 接口
    admin/  auth/  download/  file/  share/
    scheduled/  team/  stats/  ext/  torrent/  webdav/
  auth/               JWT 与 API Key
  config/             配置
  db/                 模型与连接
  download/           下载引擎（分片、限速、缩略图）
  scheduler/          cron 调度
  storage/            存储抽象（local/s3）
  safeurl/            SSRF 防护
  verifymail/         验证码邮件系统客户端
web/                  Vue3 前端源码
public/               前端构建产物
```

## 🎨 前端开发

```bash
cd web
npm install
npm run dev      # 自动代理到 :3000
npm run build    # 产出到 ../public
```

## ⚙️ 主要配置

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `APP_PORT` | 3000 | 宿主机端口 |
| `VERIFY_MAIL_URL` | 空 | 验证码服务地址（也可后台配置） |
| `VERIFY_MAIL_KEY` | 空 | 验证码服务 API Key |
| `DB_PASSWORD` | down_default_pwd | 数据库密码 |
| `JWT_SECRET` | 自动生成 | 留空自动生成并持久化 |
| `NPM_REGISTRY` | registry.npmmirror.com | npm 源 |
| `GO_VERSION` | 1.23.4 | Go 版本 |

运行时可调项都在**管理后台**修改，保存即生效：并发数、分片线程、限速、配额、回收站天数、存储后端、验证码服务。

## 🔒 安全

- SSRF 防护：拦截内网 / 回环 / 云元数据，DNS 与重定向双重校验
- JWT 强制 HS256；API Key 用 SHA256 存储
- 验证码由外部服务管理，本项目不落库、不自行生成
- 密码 bcrypt，至少 8 位且含字母数字
- 文件名净化、路径穿越防护、归属校验
- 仓库不含任何真实凭据

## 📄 许可

MIT
