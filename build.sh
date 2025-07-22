#!/bin/bash

echo "开始构建文件下载器服务..."

# 确保目录存在
mkdir -p bin

# 构建服务器
go build -o bin/downloader cmd/server/main.go

if [ $? -eq 0 ]; then
    echo "构建成功，生成的可执行文件位于 bin/downloader"
    echo "使用以下命令启动服务："
    echo "./bin/downloader"
else
    echo "构建失败"
fi 