package task

import (
	"log"
	"os"
	"time"
)

// StartCleanupTask 启动定时清理任务
func StartCleanupTask() {
	go func() {
		for {
			// 获取当前北京时间
			now := time.Now().In(time.FixedZone("CST", 8*3600))
			
			// 计算下一个凌晨3点
			next := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, time.FixedZone("CST", 8*3600))
			if now.After(next) {
				next = next.Add(24 * time.Hour)
			}
			
			// 等待到下一个凌晨3点
			time.Sleep(next.Sub(now))
			
			// 执行清理
			cleanupTempFiles()
		}
	}()
}

// cleanupTempFiles 清理临时文件
func cleanupTempFiles() {
	log.Println("开始执行定时清理任务...")
	
	// 获取当前北京时间
	now := time.Now().In(time.FixedZone("CST", 8*3600))
	log.Printf("清理时间: %s", now.Format("2006-01-02 15:04:05"))
	
	// 清理temp目录
	tempDir := "temp"
	if err := os.RemoveAll(tempDir); err != nil {
		log.Printf("清理temp目录失败: %v", err)
		return
	}
	
	// 重新创建temp目录
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		log.Printf("重新创建temp目录失败: %v", err)
		return
	}
	
	log.Println("定时清理任务完成")
} 