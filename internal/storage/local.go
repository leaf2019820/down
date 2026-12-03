package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LocalProvider 本地磁盘存储
type LocalProvider struct {
	root string
}

// NewLocal 创建本地存储，root 为根目录
func NewLocal(root string) (*LocalProvider, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &LocalProvider{root: abs}, nil
}

// Name 后端名称
func (p *LocalProvider) Name() string { return "local" }

// resolve 把相对键转换为绝对路径，并阻断路径穿越
func (p *LocalProvider) resolve(key string) (string, error) {
	key = filepath.ToSlash(strings.TrimPrefix(key, "/"))
	cleaned := filepath.Clean(key)
	if cleaned == "." || strings.HasPrefix(cleaned, "..") || strings.Contains(cleaned, "../") {
		return "", fmt.Errorf("非法的存储键: %s", key)
	}
	full := filepath.Join(p.root, cleaned)
	if !strings.HasPrefix(full, p.root) {
		return "", fmt.Errorf("非法的存储键: %s", key)
	}
	return full, nil
}

// Put 写入文件
func (p *LocalProvider) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	full, err := p.resolve(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}

	tmp := full + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}

	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}

	return os.Rename(tmp, full)
}

// Open 打开文件，支持 Range
func (p *LocalProvider) Open(ctx context.Context, key string, offset, limit int64) (io.ReadCloser, error) {
	full, err := p.resolve(key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			f.Close()
			return nil, err
		}
	}
	if limit > 0 {
		return &limitedReadCloser{Reader: io.LimitReader(f, limit), closer: f}, nil
	}
	return f, nil
}

// Stat 获取文件信息
func (p *LocalProvider) Stat(ctx context.Context, key string) (*Object, error) {
	full, err := p.resolve(key)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &Object{Key: key, Size: info.Size(), ModTime: info.ModTime()}, nil
}

// Delete 删除文件
func (p *LocalProvider) Delete(ctx context.Context, key string) error {
	full, err := p.resolve(key)
	if err != nil {
		return err
	}
	err = os.Remove(full)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Exists 判断文件是否存在
func (p *LocalProvider) Exists(ctx context.Context, key string) bool {
	full, err := p.resolve(key)
	if err != nil {
		return false
	}
	_, err = os.Stat(full)
	return err == nil
}

// Health 健康检查
func (p *LocalProvider) Health(ctx context.Context) error {
	_, err := os.Stat(p.root)
	return err
}

type limitedReadCloser struct {
	io.Reader
	closer io.Closer
}

func (l *limitedReadCloser) Close() error { return l.closer.Close() }

// 确保实现了接口
var _ Provider = (*LocalProvider)(nil)

// 避免 time 未使用
var _ = time.Now
