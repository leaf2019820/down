package task

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/downloader/internal/config"
)

// StartCleanupTask 启动定时清理任务：每天凌晨 3 点（UTC+8）清理过期临时文件
func StartCleanupTask(ctx context.Context, cfg *config.Config) {
	go func() {
		for {
			delay := durationUntilNextRun(time.Now())
			timer := time.NewTimer(delay)

			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				cleanupTempFiles(cfg.Paths.TempDir)
			}
		}
	}()
}

// durationUntilNextRun 计算距离下一个凌晨 3 点的时间
func durationUntilNextRun(now time.Time) time.Duration {
	cst := time.FixedZone("CST", 8*3600)
	local := now.In(cst)

	next := time.Date(local.Year(), local.Month(), local.Day(), 3, 0, 0, 0, cst)
	if !local.Before(next) {
		next = next.Add(24 * time.Hour)
	}
	return next.Sub(local)
}

// cleanupTempFiles 清理临时目录中超过 24 小时的文件
func cleanupTempFiles(tempDir string) {
	log.Println("开始执行定时清理任务...")

	entries, err := os.ReadDir(tempDir)
	if err != nil {
		log.Printf("读取临时目录失败: %v", err)
		return
	}

	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if time.Since(info.ModTime()) < 24*time.Hour {
			continue
		}
		path := filepath.Join(tempDir, entry.Name())
		if err := os.Remove(path); err != nil {
			log.Printf("删除临时文件失败 %s: %v", path, err)
			continue
		}
		removed++
	}

	log.Printf("定时清理任务完成，共删除 %d 个文件", removed)
}
