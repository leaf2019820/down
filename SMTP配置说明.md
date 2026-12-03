# SMTP 邮件配置说明

不配置也能用：未填写账号密码时，服务会自动进入**开发模式**，
验证码直接打印在服务端日志里。

```bash
docker compose logs -f app | grep 验证码
```

## 配置真实发信（以 QQ 邮箱为例）

1. 登录 <https://mail.qq.com> → 设置 → 账户
2. 找到「POP3/IMAP/SMTP/Exchange/CardDAV/CalDAV 服务」
3. 开启「IMAP/SMTP 服务」，按提示发送短信
4. 生成**授权码**（16 位字符串）
5. 写入 `.env`：

```ini
SMTP_HOST=smtp.qq.com
SMTP_PORT=465
SMTP_USERNAME=your@qq.com
SMTP_PASSWORD=你的16位授权码
SMTP_FROM_NAME=文件下载器
```

6. `docker compose up -d` 使其生效

## 其他服务商

| 服务商 | SMTP_HOST | 端口 |
| --- | --- | --- |
| QQ 邮箱 | smtp.qq.com | 465 |
| 163 邮箱 | smtp.163.com | 465 |
| Gmail | smtp.gmail.com | 587（STARTTLS） |

端口 465 走隐式 TLS，其他端口走 STARTTLS，程序会自动选择。

## 常见问题

**SMTP 认证失败**
- `SMTP_USERNAME` 必须是完整邮箱地址
- `SMTP_PASSWORD` 必须是授权码/应用专用密码，不是登录密码

**日志里只有“开发模式验证码”**
- 说明 `SMTP_USERNAME` 或 `SMTP_PASSWORD` 为空，填好后重启即可

**邮件发送超时**
- 检查容器能否访问外网 465 端口；部分云主机默认封禁 25 端口，465 一般可用
