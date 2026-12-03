# ================================================================
# 三阶段构建：Node 构建前端 → Go 编译后端 → 精简运行镜像
# 最终镜像内既没有 Node 也没有 Go
#
# 可覆盖参数：
#   GO_VERSION / GO_MIRROR           Go 工具链
#   ALPINE_BASE                      基础镜像（同时提供 nodejs/npm）
#   ALPINE_MIRROR_HOST               apk 软件源域名
#   NPM_REGISTRY                     npm 源
#   GOPROXY                          Go 模块代理
# ================================================================

ARG ALPINE_BASE=alpine:3.20

# ---------- 阶段一：前端 ----------
FROM ${ALPINE_BASE} AS frontend

ARG ALPINE_MIRROR_HOST=mirrors.aliyun.com
ARG NPM_REGISTRY=https://registry.npmmirror.com

# 注意保留 /sbin：apk 在 /sbin/apk 下
ENV PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

# 直接用 Alpine 仓库里的 nodejs/npm（musl 构建）。
# 不使用官方 node-vXX-linux-x64.tar.gz —— 那是 glibc 二进制，
# 在 Alpine 上会因缺少 /lib64/ld-linux-x86-64.so.2 而报 "node: not found"。
RUN sed -i "s#dl-cdn.alpinelinux.org#${ALPINE_MIRROR_HOST}#g" /etc/apk/repositories \
 && grep -q "${ALPINE_MIRROR_HOST}" /etc/apk/repositories \
 && apk add --no-cache nodejs npm \
 && node --version \
 && npm --version

WORKDIR /src/web

# 先复制依赖清单，命中缓存后可跳过重复安装。
# 注意：Docker 的 COPY 通配符匹配不到文件会直接报错，
# 而仓库里只有 pnpm 的 lock 文件，npm 用不上。
COPY web/package.json ./
RUN npm config set registry "${NPM_REGISTRY}" \
 && npm install --no-audit --no-fund

COPY web/ ./
# 仓库里的 pnpm-lock.yaml 与 npm 不兼容，删掉避免干扰
RUN rm -f pnpm-lock.yaml

# 关键：只清空「产物目录」。
# Vite 的 emptyOutDir 会清 outDir 内的 assets，但 outDir 根下
# 由上次遗留的非 assets 文件不会被清；若不清空，线上会出现
# 新旧两套 hash 文件。注意不能删 web/public —— 那里放着源资源（bg.jpg）。
RUN rm -rf /src/public \
 && mkdir -p /src/public

# 用 build:only 跳过容器内的类型检查（本地/CI 单独跑 vue-tsc 更合适），
# 避免因 TS 版本差异导致部署被阻断；构建后校验产物确实生成。
RUN npm run build:only \
 && { test -f /src/public/index.html || { echo "前端构建产物缺失"; ls -la /src/public; exit 1; }; }

# ---------- 阶段二：后端 ----------
FROM ${ALPINE_BASE} AS backend

ARG GO_VERSION=1.23.4
ARG GO_MIRROR=https://mirrors.aliyun.com/golang
ARG ALPINE_MIRROR_HOST=mirrors.aliyun.com
ARG GOPROXY=https://goproxy.cn,direct

ENV PATH=/usr/local/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
    GOPROXY=${GOPROXY} \
    GOTOOLCHAIN=local \
    CGO_ENABLED=0 \
    GOOS=linux

RUN sed -i "s#dl-cdn.alpinelinux.org#${ALPINE_MIRROR_HOST}#g" /etc/apk/repositories \
 && grep -q "${ALPINE_MIRROR_HOST}" /etc/apk/repositories \
 && apk add --no-cache wget ca-certificates

RUN wget -q -O /tmp/go.tgz "${GO_MIRROR}/go${GO_VERSION}.linux-amd64.tar.gz" \
 && tar -C /usr/local -xzf /tmp/go.tgz \
 && rm -f /tmp/go.tgz \
 && go version

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# 用前端阶段产出的静态文件覆盖 public，保证前后端版本一致
# （Vite 的 outDir 配置为 ../public，即 /public）
RUN rm -rf ./public && mkdir -p ./public
COPY --from=frontend /src/public /src/public

RUN go build -trimpath -ldflags="-s -w" -o /out/downloader ./cmd/server \
 && mkdir -p /out/certs \
 && cp /etc/ssl/certs/ca-certificates.crt /out/certs/ca-certificates.crt

# ---------- 阶段三：运行 ----------
FROM ${ALPINE_BASE}

ENV TZ=Asia/Shanghai \
    SERVER_PORT=3000 \
    SERVER_ENV=production \
    DATA_DIR=/app/data \
    DOWNLOAD_DIR=/app/downloads \
    USER_DIR=/app/data/users \
    TEMP_DIR=/app/temp

WORKDIR /app

COPY --from=backend /out/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=backend /out/downloader /app/downloader
COPY --from=backend /src/public /app/public

RUN mkdir -p /app/data/users /app/downloads /app/temp \
 && chown -R 1000:1000 /app

USER 1000:1000

EXPOSE 3000

VOLUME ["/app/data", "/app/downloads", "/app/temp"]

HEALTHCHECK --interval=30s --timeout=5s --start-period=25s --retries=3 \
    CMD ["/app/downloader", "healthcheck"]

ENTRYPOINT ["/app/downloader"]
