#!/bin/bash
set -euo pipefail

echo "开始构建文件下载器服务..."

mkdir -p bin

CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/downloader ./cmd/server

echo "构建成功: bin/downloader"
echo "启动: ./bin/downloader"
