package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrNotFound 文件不存在
var ErrNotFound = errors.New("文件不存在")

// Object 存储对象元信息
type Object struct {
	Key         string // 存储后端内部键（本地为相对路径）
	Size        int64
	ContentType string
	ModTime     time.Time
}

// Provider 存储后端抽象：本地磁盘、S3 兼容服务（阿里云 OSS / MinIO / AWS S3）
type Provider interface {
	// Name 后端名称
	Name() string
	// Put 写入对象，返回可回读的键
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	// Open 打开对象，offset/limit 用于 Range 请求（limit <= 0 表示读到结尾）
	Open(ctx context.Context, key string, offset, limit int64) (io.ReadCloser, error)
	// Stat 获取对象信息
	Stat(ctx context.Context, key string) (*Object, error)
	// Delete 删除对象
	Delete(ctx context.Context, key string) error
	// Exists 判断对象是否存在
	Exists(ctx context.Context, key string) bool
	// Health 健康检查（管理后台展示）
	Health(ctx context.Context) error
}
