#!/bin/bash

# 文件下载器快速启动脚本
# 适用于开发环境

echo "🚀 文件下载器快速启动"

# 检查 Go 是否安装
if ! command -v go &> /dev/null; then
    echo "❌ Go 未安装，请先安装 Go 1.23+"
    exit 1
fi

# 检查 MySQL 是否运行
if ! mysql -u root -p123456 -e "SELECT 1;" &> /dev/null; then
    echo "⚠️  MySQL 连接失败，请确保 MySQL 服务正在运行"
    echo "   Ubuntu: sudo systemctl start mysql"
    echo "   macOS: brew services start mysql"
    echo "   Windows: net start mysql"
    exit 1
fi

# 创建必要目录
mkdir -p downloads data/users temp logs

# 安装依赖
echo "📦 安装依赖..."
go mod download

# 检查数据库
echo "🗄️  检查数据库..."
if ! mysql -u root -p123456 -e "USE down;" &> /dev/null; then
    echo "📊 初始化数据库..."
    mysql -u root -p123456 -e "CREATE DATABASE down CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
    mysql -u root -p123456 down < down.sql
fi

# 启动应用
echo "🚀 启动应用..."
go run ./cmd/server/main.go 