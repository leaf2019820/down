# 文件下载器项目说明

## 项目简介

本项目是一个基于Go语言开发的文件下载器系统，提供Web界面，支持多文件并发下载、断点续传、用户注册登录、下载历史记录管理等功能。系统采用前后端分离架构，后端提供RESTful API接口，前端使用原生JavaScript构建交互界面。

## 主要功能

- **用户系统**：支持邮箱验证码注册、账号登录
- **文件下载**：支持URL链接下载，自动识别文件名
- **下载管理**：实时显示下载进度、速度、状态
- **个人历史**：登录用户拥有独立的下载历史记录
- **断点续传**：支持下载中断后的续传功能
- **定时清理**：自动清理过期的下载文件，减少存储占用

## 技术栈

- **后端**：Go + Gin + GORM
- **数据库**：MySQL
- **前端**：HTML + CSS + JavaScript
- **认证**：JWT (JSON Web Token)
- **邮件服务**：SMTP

## 项目结构

```
├── cmd/                # 命令行入口
│   └── server/         # 服务器启动入口
├── internal/           # 内部包
│   ├── api/            # API接口层
│   ├── auth/           # 认证相关
│   ├── config/         # 配置管理
│   ├── db/             # 数据库模型和操作
│   ├── download/       # 下载核心功能
│   ├── email/          # 邮件服务
│   ├── mail/           # SMTP邮件发送
│   ├── middleware/     # 中间件
│   ├── storage/        # 存储管理
│   ├── task/           # 定时任务
│   └── utils/          # 工具函数
├── public/             # 前端静态资源
├── downloads/          # 下载文件存储目录
├── config.yaml         # 配置文件
├── go.mod              # Go模块依赖
└── go.sum              # 依赖版本锁定
```

## 部署步骤

### 1. 环境准备

- Go 1.16+ 环境
- MySQL 5.7+ 数据库
- 可用的SMTP邮箱账号（推荐使用QQ邮箱）

### 2. 下载代码

```bash
git clone https://github.com/your-username/downloader.git
cd downloader
```

### 3. 配置修改

编辑`config.yaml`文件，修改以下配置：

```yaml
# 服务器配置
server:
  port: 8080             # 服务器端口

# 数据库配置
database:
  host: localhost        # 数据库主机地址
  port: 3306             # 数据库端口
  user: root             # 数据库用户名
  password: your_password # 数据库密码
  dbname: downloader     # 数据库名称

# JWT配置
jwt:
  secret: your_secret_key # JWT密钥（请修改为随机字符串）
  expires_in: 168         # Token过期时间（小时）

# SMTP邮件配置
smtp:
  host: smtp.qq.com      # SMTP服务器地址
  port: 465              # SMTP端口
  username: your_email@qq.com # 邮箱账号
  password: your_smtp_password # SMTP授权码（非邮箱密码）
  from_name: 文件下载器   # 发件人名称

# 下载配置
download:
  path: ./downloads      # 文件保存路径
  max_concurrent: 5      # 最大并发下载数
  max_file_size: 2048    # 最大文件大小(MB)
  retention_hours: 24    # 文件保留时间(小时)
```

### 4. 数据库准备

创建MySQL数据库：

```sql
CREATE DATABASE downloader CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

数据表会在程序首次运行时自动创建。

### 5. 编译程序

```bash
# Windows
go build -o downloader.exe github.com/downloader/cmd/server

# Linux/Mac
go build -o downloader github.com/downloader/cmd/server
```

或者使用提供的构建脚本：

```bash
# 赋予执行权限
chmod +x build.sh

# 执行构建
./build.sh
```

### 6. 启动服务

```bash
# Windows
downloader.exe

# Linux/Mac
./downloader
```

启动成功后，将看到类似以下日志：

```
文件下载器服务启动中...
配置加载成功，服务将在端口 8080 上启动
数据库连接成功
邮件服务初始化完成
服务器已启动，监听端口: 8080
```

### 7. 访问系统

打开浏览器访问：`http://localhost:8080`

## 使用说明

1. **注册账号**：点击右上角"注册"，填写邮箱、验证码和密码
2. **登录系统**：使用注册的邮箱和密码登录
3. **下载文件**：在输入框中粘贴要下载的文件URL，点击"下载"按钮
4. **查看进度**：在下载列表中可以看到实时下载进度和速度
5. **取消下载**：点击下载任务旁的"取消"按钮可以终止下载
6. **下载历史**：登录后可以查看个人下载历史记录

## 常见问题

1. **验证码发送失败**
   - 检查SMTP配置是否正确
   - 确认邮箱授权码（而非邮箱密码）是否正确设置
   - QQ邮箱需要在设置中开启SMTP服务

2. **下载失败**
   - 检查URL是否有效
   - 检查磁盘空间是否充足
   - 确认下载文件大小是否超过系统限制

3. **并发下载限制**
   - 系统默认限制每个用户最多同时下载5个文件
   - 可以通过修改配置文件中的`max_concurrent`参数调整

4. **文件保留时间**
   - 下载的文件默认保留24小时后自动清理
   - 可以通过修改配置文件中的`retention_hours`参数调整保留时间

## 开发团队

感谢所有为本项目做出贡献的开发者！

## 许可证

本项目遵循MIT许可证。