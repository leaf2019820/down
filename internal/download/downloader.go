package download

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
	"github.com/google/uuid"
)

// 进度信息
type ProgressInfo struct {
	Percent     int       `json:"percent"`
	Speed       float64   `json:"speed"` // MB/s
	Total       int64     `json:"total"`
	Loaded      int64     `json:"loaded"`
	Status      string    `json:"status"`
	LastUpdated time.Time `json:"last_updated"`
}

// 任务管理器
type TaskManager struct {
	Tasks     map[string]*DownloadTask
	mutex     sync.RWMutex
	config    *config.Config
	callbacks map[string][]chan ProgressInfo
	stopChan  chan struct{} // 用于停止监控
}

// 下载任务
type DownloadTask struct {
	ID           string
	URL          string
	TempFilePath string
	FinalPath    string
	FileName     string
	UserID       *uint
	Progress     *ProgressInfo
	cancelChan   chan struct{}
	finished     bool
	startTime    time.Time // 任务开始时间
	processing   bool      // 是否正在处理完成
}

var (
	manager *TaskManager
)

// InitDownloader 初始化下载管理器
func InitDownloader(cfg *config.Config) {
	manager = &TaskManager{
		Tasks:     make(map[string]*DownloadTask),
		config:    cfg,
		callbacks: make(map[string][]chan ProgressInfo),
		stopChan:  make(chan struct{}),
	}

	// 清理临时文件
	go cleanupTempFiles(cfg.Paths.TempDir)
	
	// 启动任务监控
	go manager.monitorTasks()
}

// StartDownload 开始一个下载任务
func StartDownload(url string, userID *uint) (string, string, error) {
	// 生成唯一任务ID
	taskID := uuid.New().String()
	
	// 记录开始创建任务的详细信息
	if userID == nil {
		log.Printf("开始创建下载任务 [%s]: 匿名用户, URL=%s", taskID, url)
	} else {
		log.Printf("开始创建下载任务 [%s]: 用户ID=%v (类型=%T, 地址=%p), URL=%s", 
			taskID, *userID, *userID, userID, url)
	}
	
	// 从URL中提取文件名
	originalFilename := getFilenameFromURL(url)
	if originalFilename == "" {
		originalFilename = fmt.Sprintf("file-%s", taskID[:8])
	}
	
	// 创建临时文件路径
	tempFilePath := filepath.Join(manager.config.Paths.TempDir, taskID)
	
	// 确定最终文件存储位置
	var finalPath, finalDir, uniqueFilename string
	if userID != nil {
		// 已登录用户
		var user db.User
		if result := db.DB.First(&user, *userID); result.Error != nil {
			log.Printf("用户查询失败: ID=%v, 错误=%v", *userID, result.Error)
			return "", "", fmt.Errorf("用户不存在")
		}
		
		log.Printf("查找到用户: ID=%v, Email=%v, Username=%v", user.ID, user.Email, user.Username)
		
		// 用户目录
		finalDir = filepath.Join(manager.config.Paths.UserDir, user.Username)
		os.MkdirAll(finalDir, 0755)
		
		// 生成唯一文件名
		uniqueFilename = getUniqueFilename(finalDir, originalFilename, taskID)
		finalPath = filepath.Join(finalDir, uniqueFilename)
		
		log.Printf("已登录用户下载: 用户=%v, 存储目录=%s, 文件名=%s, 完整路径=%s", 
			user.Username, finalDir, uniqueFilename, finalPath)
	} else {
		// 未登录用户
		finalDir = manager.config.Paths.DownloadDir
		uniqueFilename = getUniqueFilename(finalDir, originalFilename, "")
		finalPath = filepath.Join(finalDir, uniqueFilename)
		
		log.Printf("匿名用户下载: 存储目录=%s, 文件名=%s, 完整路径=%s", 
			finalDir, uniqueFilename, finalPath)
	}
	
	// 创建任务记录
	task := &DownloadTask{
		ID:           taskID,
		URL:          url,
		TempFilePath: tempFilePath,
		FinalPath:    finalPath,
		FileName:     uniqueFilename,
		UserID:       userID,
		Progress: &ProgressInfo{
			Percent:     0,
			Speed:       0,
			Status:      "下载中",
			LastUpdated: time.Now(),
		},
		cancelChan: make(chan struct{}),
		startTime:  time.Now(),
	}
	
	// 添加到管理器
	manager.mutex.Lock()
	manager.Tasks[taskID] = task
	manager.callbacks[taskID] = []chan ProgressInfo{}
	manager.mutex.Unlock()
	
	// 创建数据库记录
	downloadTask := db.DownloadTask{
		ID:               taskID,
		URL:              url,
		Filename:         uniqueFilename,
		FilePath:         finalPath,
		OriginalFilename: originalFilename,
		Status:           "下载中",
		Progress:         0,
	}
	
	if userID != nil {
		downloadTask.UserID = userID
		log.Printf("设置下载任务UserID: 值=%v, 指针地址=%p", *userID, userID)
	} else {
		log.Printf("下载任务未关联用户ID")
	}
	
	if err := db.DB.Create(&downloadTask).Error; err != nil {
		log.Printf("创建下载记录失败: %v", err)
		return "", "", fmt.Errorf("创建下载记录失败")
	}
	
	// 查询创建的任务以确认用户ID设置是否成功
	var createdTask db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&createdTask).Error; err != nil {
		log.Printf("警告: 无法查询刚创建的任务: %v", err)
	} else {
		if createdTask.UserID == nil {
			log.Printf("警告: 创建的任务UserID为nil")
		} else {
			log.Printf("已成功创建关联用户的任务: ID=%s, UserID=%v", taskID, *createdTask.UserID)
		}
	}
	
	// 开始下载任务
	go task.download()
	
	return taskID, uniqueFilename, nil
}

// GetTaskProgress 获取任务进度
func GetTaskProgress(taskID string) (*ProgressInfo, error) {
	manager.mutex.RLock()
	task, exists := manager.Tasks[taskID]
	manager.mutex.RUnlock()
	
	if !exists {
		// 尝试从数据库获取
		var downloadTask db.DownloadTask
		if err := db.DB.Where("id = ?", taskID).First(&downloadTask).Error; err != nil {
			return nil, fmt.Errorf("任务不存在")
		}
		
		// 状态映射：数据库状态(中文) -> 前端状态(英文)
		status := "downloading"
		switch downloadTask.Status {
		case "已完成":
			status = "completed"
		case "下载失败":
			status = "failed"
		case "已取消":
			status = "cancelled"
		}
		
		return &ProgressInfo{
			Percent: downloadTask.Progress,
			Speed:   0,
			Total:   downloadTask.FileSize,
			Loaded:  int64(float64(downloadTask.FileSize) * float64(downloadTask.Progress) / 100),
			Status:  status,
		}, nil
	}
	
	return task.Progress, nil
}

// CancelDownload 取消下载任务
func CancelDownload(taskID string) error {
	manager.mutex.Lock()
	task, exists := manager.Tasks[taskID]
	manager.mutex.Unlock()
	
	if !exists {
		return fmt.Errorf("任务不存在")
	}
	
	// 发送取消信号
	close(task.cancelChan)
	
	// 更新数据库状态
	db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
		"status":   "已取消",
		"progress": 0,
	})
	
	// 删除临时文件
	if _, err := os.Stat(task.TempFilePath); err == nil {
		os.Remove(task.TempFilePath)
	}
	
	// 从管理器中移除任务
	manager.mutex.Lock()
	delete(manager.Tasks, taskID)
	delete(manager.callbacks, taskID)
	manager.mutex.Unlock()
	
	return nil
}

// DeleteTaskFiles 删除任务相关文件
func DeleteTaskFiles(basePath string, taskID string) {
	// 查找并删除相关文件
	patterns := []string{
		filepath.Join(basePath, "**", "*"+taskID+"*"),
		filepath.Join(basePath, "**", "*"+taskID[:8]+"*"),
	}
	
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			log.Printf("查找文件失败 %s: %v", pattern, err)
			continue
		}
		
		for _, match := range matches {
			if err := os.Remove(match); err != nil {
				log.Printf("删除文件失败 %s: %v", match, err)
			} else {
				log.Printf("已删除文件: %s", match)
			}
		}
	}
}

// RegisterProgressCallback 注册进度回调
func RegisterProgressCallback(taskID string) chan ProgressInfo {
	callback := make(chan ProgressInfo, 10)
	
	manager.mutex.Lock()
	manager.callbacks[taskID] = append(manager.callbacks[taskID], callback)
	manager.mutex.Unlock()
	
	return callback
}

// UnregisterProgressCallback 注销进度回调
func UnregisterProgressCallback(taskID string, callback chan ProgressInfo) {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	
	callbacks := manager.callbacks[taskID]
	for i, cb := range callbacks {
		if cb == callback {
			manager.callbacks[taskID] = append(callbacks[:i], callbacks[i+1:]...)
			close(callback)
			break
		}
	}
}

// 简化的下载方法 - 重构版本
func (task *DownloadTask) download() {
	log.Printf("开始任务 [%s]: 下载URL=%s, 文件路径=%s", task.ID, task.URL, task.FinalPath)
	
	// 创建临时目录
	tempDir := filepath.Dir(task.TempFilePath)
	if err := os.MkdirAll(tempDir, 0755); err != nil {
		log.Printf("无法创建临时目录 %s: %v", tempDir, err)
		task.updateProgress(&ProgressInfo{
			Percent: 0,
			Speed:   0,
			Status:  fmt.Sprintf("创建临时目录失败: %v", err),
		})
		return
	}
	
	// 创建简单的HTTP客户端
	client := &http.Client{
		Timeout: 30 * time.Minute, // 30分钟超时
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 10 * time.Second,
		},
	}
	
	// 创建请求
	req, err := http.NewRequest("GET", task.URL, nil)
	if err != nil {
		log.Printf("[%s] 创建请求失败: %v", task.ID, err)
		task.updateProgress(&ProgressInfo{
			Percent: 0,
			Speed:   0,
			Status:  fmt.Sprintf("创建请求失败: %v", err),
		})
		return
	}
	
	// 设置请求头
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Connection", "keep-alive")
	
	// 发起请求
	log.Printf("[%s] 开始下载: %s", task.ID, task.URL)
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("[%s] 请求失败: %v", task.ID, err)
		task.updateProgress(&ProgressInfo{
			Percent: 0,
			Speed:   0,
			Status:  fmt.Sprintf("请求失败: %v", err),
		})
		return
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		log.Printf("[%s] 请求返回非200状态码: %s", task.ID, resp.Status)
		task.updateProgress(&ProgressInfo{
			Percent: 0,
			Speed:   0,
			Status:  fmt.Sprintf("下载失败: HTTP %s", resp.Status),
		})
		return
	}
	
	// 创建临时文件
	tempFile, err := os.Create(task.TempFilePath)
	if err != nil {
		log.Printf("[%s] 无法创建临时文件: %v", task.ID, err)
		task.updateProgress(&ProgressInfo{
			Percent: 0,
			Speed:   0,
			Status:  fmt.Sprintf("创建临时文件失败: %v", err),
		})
		return
	}
	defer tempFile.Close()
	
	// 创建带缓冲的写入器
	bufWriter := bufio.NewWriterSize(tempFile, 1*1024*1024) // 1MB 缓冲区
	defer bufWriter.Flush()
	
	// 下载变量
	total := resp.ContentLength
	var downloaded int64
	var lastTime = time.Now()
	var lastDownloaded int64
	var speed float64
	
	// 创建缓冲区
	buf := make([]byte, 64*1024) // 64KB 缓冲区
	
	log.Printf("[%s] 开始读取数据，总大小: %d 字节", task.ID, total)
	
	// 下载循环
	eofReached := false
	readCount := 0
	maxReads := 1000000 // 防止无限循环，最多读取100万次
	consecutiveEOF := 0 // 连续EOF计数
	
	for !eofReached && readCount < maxReads {
		readCount++
		
		select {
		case <-task.cancelChan:
			log.Printf("[%s] 用户取消下载", task.ID)
			return
		default:
			// 读取数据
			n, err := resp.Body.Read(buf)
			
			if n > 0 {
				consecutiveEOF = 0 // 重置连续EOF计数
				
				// 写入文件
				_, writeErr := bufWriter.Write(buf[:n])
				if writeErr != nil {
					log.Printf("[%s] 写入失败: %v", task.ID, writeErr)
					task.updateProgress(&ProgressInfo{
						Percent: int(float64(downloaded) / float64(total) * 100),
						Speed:   0,
						Status:  fmt.Sprintf("写入失败: %v", writeErr),
					})
					return
				}
				
				// 更新下载量
				downloaded += int64(n)
				
				// 每1秒更新一次进度
				now := time.Now()
				if now.Sub(lastTime).Seconds() >= 1.0 {
					speed = float64(downloaded-lastDownloaded) / 1024 / 1024 / now.Sub(lastTime).Seconds()
					lastTime = now
					lastDownloaded = downloaded
					
					percent := 0
					if total > 0 {
						percent = int(float64(downloaded) / float64(total) * 100)
						
						// 关键进度点日志
						if percent%10 == 0 || percent >= 80 {
							log.Printf("[%s] 下载进度: %d%%, 已下载: %d/%d 字节, 速度: %.2f MB/s", 
								task.ID, percent, downloaded, total, speed)
						}
					}
					
					task.updateProgress(&ProgressInfo{
						Percent: percent,
						Speed:   math.Round(speed * 100) / 100,
						Total:   total,
						Loaded:  downloaded,
						Status:  "下载中",
					})
				}
			}
			
			// 处理错误（包括EOF）
			if err != nil {
				if err == io.EOF {
					consecutiveEOF++
					if !eofReached {
						log.Printf("[%s] 到达文件末尾，下载完成，准备调用finishDownload (读取次数: %d, 连续EOF: %d)", task.ID, readCount, consecutiveEOF)
						eofReached = true
					} else {
						log.Printf("[%s] 警告：重复的EOF，忽略 (读取次数: %d, 连续EOF: %d)", task.ID, readCount, consecutiveEOF)
						eofReached = true
					}
					
					// 如果连续遇到多次EOF，强制退出
					if consecutiveEOF > 5 {
						log.Printf("[%s] 连续遇到 %d 次EOF，强制退出循环", task.ID, consecutiveEOF)
						eofReached = true
					}
				} else {
					log.Printf("[%s] 读取错误: %v (读取次数: %d)", task.ID, err, readCount)
					task.updateProgress(&ProgressInfo{
						Percent: int(float64(downloaded) / float64(total) * 100),
						Speed:   0,
						Status:  fmt.Sprintf("读取失败: %v", err),
					})
					return
				}
			} else {
				consecutiveEOF = 0 // 重置连续EOF计数
			}
		}
	}
	
	if readCount >= maxReads {
		log.Printf("[%s] 警告：达到最大读取次数限制 (%d)，强制结束下载", task.ID, maxReads)
	}
	
	log.Printf("[%s] 跳出下载循环，开始最终处理 (总读取次数: %d, 连续EOF: %d)", task.ID, readCount, consecutiveEOF)
	
	// 最终刷新
	if err := bufWriter.Flush(); err != nil {
		log.Printf("[%s] 最后刷新缓冲区失败: %v", task.ID, err)
		return
	}
	
	// 同步到磁盘
	if err := tempFile.Sync(); err != nil {
		log.Printf("[%s] 同步到磁盘失败: %v", task.ID, err)
	}
	
	log.Printf("[%s] 下载完成，开始处理文件，调用finishDownload", task.ID)
	
	// 完成文件处理
	task.finishDownload(total, downloaded)
	
	log.Printf("[%s] finishDownload调用完成", task.ID)
}

// 重构的文件完成处理 - 更强大的版本
func (task *DownloadTask) finishDownload(total, downloaded int64) {
	log.Printf("[%s] ===== 开始处理下载完成 =====", task.ID)
	
	// 防止重复处理
	if task.processing {
		log.Printf("[%s] 警告：任务已在处理中，跳过重复处理", task.ID)
		return
	}
	
	task.processing = true
	defer func() {
		task.processing = false
	}()
	
	// 添加超时机制
	done := make(chan bool, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[%s] finishDownload发生panic: %v", task.ID, r)
				done <- false
			}
		}()
		
		task.processDownloadCompletion(total, downloaded)
		done <- true
	}()
	
	// 等待处理完成或超时
	select {
	case success := <-done:
		if success {
			log.Printf("[%s] finishDownload正常完成", task.ID)
		} else {
			log.Printf("[%s] finishDownload异常完成", task.ID)
		}
	case <-time.After(2 * time.Minute): // 2分钟超时
		log.Printf("[%s] finishDownload超时，强制处理", task.ID)
		task.handleFinalError("文件处理超时", total, downloaded)
	}
}

// 实际的文件完成处理逻辑
func (task *DownloadTask) processDownloadCompletion(total, downloaded int64) {
	log.Printf("[%s] 总大小: %d, 已下载: %d", task.ID, total, downloaded)
	
	// 1. 首先更新进度为99%，表示正在处理
	log.Printf("[%s] 步骤1: 更新进度为99%", task.ID)
	task.updateProgress(&ProgressInfo{
		Percent: 99,
		Speed:   0,
		Total:   total,
		Loaded:  downloaded,
		Status:  "正在处理文件",
	})
	
	// 2. 验证临时文件
	log.Printf("[%s] 步骤2: 验证临时文件", task.ID)
	if err := task.validateTempFile(); err != nil {
		log.Printf("[%s] 临时文件验证失败: %v", task.ID, err)
		task.handleFinalError(fmt.Sprintf("临时文件验证失败: %v", err), total, downloaded)
		return
	}
	
	// 3. 确保目标目录存在
	log.Printf("[%s] 步骤3: 确保目标目录存在", task.ID)
	if err := task.ensureTargetDirectory(); err != nil {
		log.Printf("[%s] 创建目标目录失败: %v", task.ID, err)
		task.handleFinalError(fmt.Sprintf("创建目标目录失败: %v", err), total, downloaded)
		return
	}
	
	// 4. 移动文件到最终位置
	log.Printf("[%s] 步骤4: 移动文件到最终位置", task.ID)
	if err := task.moveFileToFinalLocation(); err != nil {
		log.Printf("[%s] 移动文件失败: %v", task.ID, err)
		task.handleFinalError(fmt.Sprintf("移动文件失败: %v", err), total, downloaded)
		return
	}
	
	// 5. 验证最终文件
	log.Printf("[%s] 步骤5: 验证最终文件", task.ID)
	if err := task.validateFinalFile(); err != nil {
		log.Printf("[%s] 最终文件验证失败: %v", task.ID, err)
		task.handleFinalError(fmt.Sprintf("最终文件验证失败: %v", err), total, downloaded)
		return
	}
	
	// 6. 清理临时文件
	log.Printf("[%s] 步骤6: 清理临时文件", task.ID)
	task.cleanupTempFile()
	
	// 7. 更新数据库和状态
	log.Printf("[%s] 步骤7: 更新数据库和状态", task.ID)
	task.updateFinalStatus(total, downloaded)
	
	log.Printf("[%s] ===== 下载任务完全完成 =====", task.ID)
}

// 验证临时文件
func (task *DownloadTask) validateTempFile() error {
	// 检查文件是否存在
	info, err := os.Stat(task.TempFilePath)
	if err != nil {
		return fmt.Errorf("临时文件不存在: %w", err)
	}
	
	// 检查文件大小
	if info.Size() == 0 {
		return fmt.Errorf("临时文件为空")
	}
	
	// 检查文件权限
	if info.Mode().Perm()&0400 == 0 {
		return fmt.Errorf("临时文件无读取权限")
	}
	
	log.Printf("[%s] 临时文件验证通过，大小: %d 字节", task.ID, info.Size())
	return nil
}

// 确保目标目录存在
func (task *DownloadTask) ensureTargetDirectory() error {
	finalDir := filepath.Dir(task.FinalPath)
	
	// 检查目录是否已存在
	if _, err := os.Stat(finalDir); err == nil {
		log.Printf("[%s] 目标目录已存在: %s", task.ID, finalDir)
		return nil
	}
	
	// 创建目录
	if err := os.MkdirAll(finalDir, 0755); err != nil {
		return fmt.Errorf("创建目录失败: %w", err)
	}
	
	log.Printf("[%s] 成功创建目标目录: %s", task.ID, finalDir)
	return nil
}

// 移动文件到最终位置
func (task *DownloadTask) moveFileToFinalLocation() error {
	log.Printf("[%s] 开始移动文件: %s -> %s", task.ID, task.TempFilePath, task.FinalPath)
	
	// 检查目标文件是否已存在
	if _, err := os.Stat(task.FinalPath); err == nil {
		log.Printf("[%s] 目标文件已存在，先删除: %s", task.ID, task.FinalPath)
		if err := os.Remove(task.FinalPath); err != nil {
			return fmt.Errorf("删除已存在的目标文件失败: %w", err)
		}
	}
	
	// 尝试重命名（最快的方式）
	err := os.Rename(task.TempFilePath, task.FinalPath)
	if err == nil {
		log.Printf("[%s] 文件重命名成功", task.ID)
		return nil
	}
	
	log.Printf("[%s] 重命名失败: %v，尝试复制", task.ID, err)
	
	// 重命名失败，尝试复制
	if err := task.copyFileWithRetry(); err != nil {
		return fmt.Errorf("复制文件失败: %w", err)
	}
	
	log.Printf("[%s] 文件复制成功", task.ID)
	return nil
}

// 带重试的文件复制
func (task *DownloadTask) copyFileWithRetry() error {
	maxRetries := 3
	var lastErr error
	
	for attempt := 1; attempt <= maxRetries; attempt++ {
		log.Printf("[%s] 复制尝试 %d/%d", task.ID, attempt, maxRetries)
		
		if err := task.copyFile(); err != nil {
			lastErr = err
			log.Printf("[%s] 复制尝试 %d 失败: %v", task.ID, attempt, err)
			
			if attempt < maxRetries {
				// 等待一段时间后重试
				time.Sleep(time.Duration(attempt) * time.Second)
				continue
			}
		} else {
			// 复制成功
			return nil
		}
	}
	
	return fmt.Errorf("所有复制尝试都失败，最后错误: %w", lastErr)
}

// 执行文件复制
func (task *DownloadTask) copyFile() error {
	// 打开源文件
	sourceFile, err := os.Open(task.TempFilePath)
	if err != nil {
		return fmt.Errorf("打开源文件失败: %w", err)
	}
	defer sourceFile.Close()
	
	// 创建目标文件
	destFile, err := os.Create(task.FinalPath)
	if err != nil {
		return fmt.Errorf("创建目标文件失败: %w", err)
	}
	defer destFile.Close()
	
	// 使用带缓冲的复制
	buf := make([]byte, 64*1024) // 64KB 缓冲区
	bytesWritten, err := io.CopyBuffer(destFile, sourceFile, buf)
	if err != nil {
		return fmt.Errorf("复制数据失败: %w", err)
	}
	
	log.Printf("[%s] 成功复制 %d 字节数据", task.ID, bytesWritten)
	
	// 同步到磁盘
	if err := destFile.Sync(); err != nil {
		return fmt.Errorf("同步文件失败: %w", err)
	}
	
	return nil
}

// 验证最终文件
func (task *DownloadTask) validateFinalFile() error {
	// 检查文件是否存在
	info, err := os.Stat(task.FinalPath)
	if err != nil {
		return fmt.Errorf("最终文件不存在: %w", err)
	}
	
	// 检查文件大小
	if info.Size() == 0 {
		return fmt.Errorf("最终文件为空")
	}
	
	// 检查文件权限
	if info.Mode().Perm()&0400 == 0 {
		return fmt.Errorf("最终文件无读取权限")
	}
	
	// 如果知道原始大小，验证文件大小
	if info.Size() != 0 {
		log.Printf("[%s] 最终文件验证通过，大小: %d 字节", task.ID, info.Size())
	}
	
	return nil
}

// 清理临时文件
func (task *DownloadTask) cleanupTempFile() {
	// 检查临时文件是否还存在
	if _, err := os.Stat(task.TempFilePath); err != nil {
		log.Printf("[%s] 临时文件已不存在，无需清理", task.ID)
		return
	}
	
	// 删除临时文件
	if err := os.Remove(task.TempFilePath); err != nil {
		log.Printf("[%s] 警告：删除临时文件失败: %v", task.ID, err)
	} else {
		log.Printf("[%s] 成功删除临时文件", task.ID)
	}
}

// 处理最终错误
func (task *DownloadTask) handleFinalError(errorMsg string, total, downloaded int64) {
	// 更新数据库状态为失败
	db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
		"status":    "下载失败",
		"progress":  0,
		"file_size": downloaded,
	})
	
	// 更新进度状态
	task.updateProgress(&ProgressInfo{
		Percent: 0,
		Speed:   0,
		Total:   total,
		Loaded:  downloaded,
		Status:  errorMsg,
	})
	
	// 清理临时文件
	task.cleanupTempFile()
	
	// 标记任务完成（即使是失败的）
	task.finished = true
	
	// 延迟清理任务（给前端一些时间获取最终状态）
	go func() {
		time.Sleep(5 * time.Second) // 等待5秒
		task.cleanupFromManager()
	}()
}

// 更新最终状态
func (task *DownloadTask) updateFinalStatus(total, downloaded int64) {
	// 获取最终文件大小
	var finalSize int64
	if info, err := os.Stat(task.FinalPath); err == nil {
		finalSize = info.Size()
	} else {
		finalSize = downloaded
		log.Printf("[%s] 警告：无法获取最终文件大小，使用下载大小: %d", task.ID, downloaded)
	}
	
	// 更新数据库记录
	if err := db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
		"status":    "已完成",
		"progress":  100,
		"file_size": finalSize,
	}).Error; err != nil {
		log.Printf("[%s] 警告：更新数据库失败: %v", task.ID, err)
	}
	
	// 更新最终进度状态
	task.updateProgress(&ProgressInfo{
		Percent: 100,
		Speed:   0,
		Total:   finalSize,
		Loaded:  finalSize,
		Status:  "已完成",
	})
	
	// 标记任务完成
	task.finished = true
	
	// 延迟清理任务（给前端一些时间获取最终状态）
	go func() {
		time.Sleep(5 * time.Second) // 等待5秒
		task.cleanupFromManager()
	}()
	
	log.Printf("[%s] 下载任务成功完成，最终文件大小: %d 字节", task.ID, finalSize)
}

// 从管理器中清理任务
func (task *DownloadTask) cleanupFromManager() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	
	// 移除任务
	if _, exists := manager.Tasks[task.ID]; exists {
		delete(manager.Tasks, task.ID)
		log.Printf("[%s] 已从任务管理器中移除", task.ID)
	}
	
	// 清理回调
	if callbacks, exists := manager.callbacks[task.ID]; exists {
		for _, callback := range callbacks {
			close(callback)
		}
		delete(manager.callbacks, task.ID)
		log.Printf("[%s] 已清理所有回调", task.ID)
	}
}

// 更新进度并通知回调
func (task *DownloadTask) updateProgress(progress *ProgressInfo) {
	// 设置更新时间
	progress.LastUpdated = time.Now()
	task.Progress = progress
	
	// 更新数据库
	if progress.Percent > 0 {
		db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
			"progress": progress.Percent,
		})
	}
	
	// 通知回调
	manager.mutex.RLock()
	callbacks := manager.callbacks[task.ID]
	manager.mutex.RUnlock()
	
	for _, callback := range callbacks {
		select {
		case callback <- *progress:
		default:
			// 通道已满，跳过
		}
	}
}

// 清理临时文件
func cleanupTempFiles(tempDir string) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			files, err := os.ReadDir(tempDir)
			if err != nil {
				log.Printf("读取临时目录失败: %v", err)
				continue
			}
			
			for _, file := range files {
				if file.IsDir() {
					continue
				}
				
				filePath := filepath.Join(tempDir, file.Name())
				info, err := file.Info()
				if err != nil {
					continue
				}
				
				// 删除超过24小时的临时文件
				if time.Since(info.ModTime()) > 24*time.Hour {
					if err := os.Remove(filePath); err != nil {
						log.Printf("删除临时文件失败 %s: %v", filePath, err)
					} else {
						log.Printf("已删除临时文件: %s", filePath)
					}
				}
			}
		}
	}
}

// 从URL中提取文件名
func getFilenameFromURL(urlStr string) string {
	parsedURL, err := url.Parse(urlStr)
	if err != nil {
		return ""
	}
	
	// 从路径中提取文件名
	path := parsedURL.Path
	if path == "" || path == "/" {
		return ""
	}
	
	// 获取路径的最后一部分
	parts := strings.Split(path, "/")
	if len(parts) == 0 {
		return ""
	}
	
	filename := parts[len(parts)-1]
	if filename == "" {
		return ""
	}
	
	// 清理文件名
	return sanitizeFilename(filename)
}

// 清理文件名
func sanitizeFilename(filename string) string {
	// 移除或替换不安全的字符
	unsafeChars := []string{"<", ">", ":", "\"", "|", "?", "*", "\\", "/"}
	result := filename
	
	for _, char := range unsafeChars {
		result = strings.ReplaceAll(result, char, "_")
	}
	
	// 限制长度
	if len(result) > 200 {
		ext := filepath.Ext(result)
		name := result[:200-len(ext)]
		result = name + ext
	}
	
	return result
}

// 生成唯一文件名 - 改进版本
func getUniqueFilename(dir, originalFilename string, excludeTaskID string) string {
	baseName := strings.TrimSuffix(originalFilename, filepath.Ext(originalFilename))
	ext := filepath.Ext(originalFilename)
	
	filename := originalFilename
	counter := 1
	
	for {
		// 检查文件系统中是否存在
		filePath := filepath.Join(dir, filename)
		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			// 检查当前下载任务中是否有同名文件
			if !isFilenameInUseByTasks(filename, excludeTaskID) {
				// 检查数据库记录中是否有同名文件
				if !isFilenameInDatabase(filename, excludeTaskID) {
					return filename
				}
			}
		}
		
		filename = fmt.Sprintf("%s_%d%s", baseName, counter, ext)
		counter++
		
		if counter > 1000 {
			// 防止无限循环，使用时间戳
			filename = fmt.Sprintf("%s_%d%s", baseName, time.Now().Unix(), ext)
			break
		}
	}
	
	return filename
}

// 检查文件名是否被当前下载任务使用
func isFilenameInUseByTasks(filename, excludeTaskID string) bool {
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()
	
	for taskID, task := range manager.Tasks {
		if taskID != excludeTaskID && task.FileName == filename {
			log.Printf("文件名冲突：%s 已被任务 %s 使用", filename, taskID)
			return true
		}
	}
	return false
}

// 检查文件名是否在数据库记录中存在
func isFilenameInDatabase(filename, excludeTaskID string) bool {
	var count int64
	query := db.DB.Model(&db.DownloadTask{}).Where("filename = ?", filename)
	
	if excludeTaskID != "" {
		query = query.Where("id != ?", excludeTaskID)
	}
	
	// 只检查有效的下载记录（已完成或下载中的任务）
	query = query.Where("status IN ?", []string{"下载中", "已完成"})
	
	if err := query.Count(&count).Error; err != nil {
		log.Printf("检查数据库文件名冲突失败: %v", err)
		return false
	}
	
	if count > 0 {
		log.Printf("文件名冲突：%s 在数据库中有 %d 条有效记录", filename, count)
		return true
	}
	
	return false
}

// 任务监控
func (manager *TaskManager) monitorTasks() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()
	
	log.Println("任务监控已启动")
	
	for {
		select {
		case <-ticker.C:
			manager.checkStuckTasks()
		case <-manager.stopChan:
			log.Println("任务监控停止")
			return
		}
	}
}

// 检查卡住的任务
func (manager *TaskManager) checkStuckTasks() {
	manager.mutex.Lock()
	defer manager.mutex.Unlock()
	
	now := time.Now()
	stuckTasks := []string{}
	
	for taskID, task := range manager.Tasks {
		// 检查任务是否超时（超过30分钟）
		if now.Sub(task.startTime) > 30*time.Minute {
			log.Printf("[%s] 任务超时，自动清理", taskID)
			stuckTasks = append(stuckTasks, taskID)
			continue
		}
		
		// 检查进度是否长时间未更新（超过5分钟）
		if now.Sub(task.Progress.LastUpdated) > 5*time.Minute {
			log.Printf("[%s] 任务进度长时间未更新，可能卡住", taskID)
			
			// 如果任务已完成但还在管理器中，强制清理
			if task.finished {
				log.Printf("[%s] 任务已完成但未清理，强制移除", taskID)
				stuckTasks = append(stuckTasks, taskID)
			}
		}
	}
	
	// 清理卡住的任务
	for _, taskID := range stuckTasks {
		if task, exists := manager.Tasks[taskID]; exists {
			// 更新数据库状态
			db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
				"status": "下载失败",
			})
			
			// 清理临时文件
			if _, err := os.Stat(task.TempFilePath); err == nil {
				os.Remove(task.TempFilePath)
			}
			
			// 从管理器中移除
			delete(manager.Tasks, taskID)
			
			// 清理回调
			if callbacks, exists := manager.callbacks[taskID]; exists {
				for _, callback := range callbacks {
					close(callback)
				}
				delete(manager.callbacks, taskID)
			}
			
			log.Printf("[%s] 已清理卡住的任务", taskID)
		}
	}
}

// ShutdownDownloader 优雅关闭下载管理器
func ShutdownDownloader() {
	if manager == nil {
		return
	}
	
	log.Println("正在关闭下载管理器...")
	
	// 停止监控
	close(manager.stopChan)
	
	// 等待所有任务完成或超时
	timeout := time.After(30 * time.Second)
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			manager.mutex.RLock()
			activeTasks := len(manager.Tasks)
			manager.mutex.RUnlock()
			
			if activeTasks == 0 {
				log.Println("所有下载任务已完成，下载管理器已关闭")
				return
			}
			
			log.Printf("等待 %d 个活动任务完成...", activeTasks)
			
		case <-timeout:
			log.Println("等待超时，强制关闭下载管理器")
			
			// 强制取消所有任务
			manager.mutex.Lock()
			for taskID, task := range manager.Tasks {
				log.Printf("强制取消任务: %s", taskID)
				close(task.cancelChan)
				
				// 清理临时文件
				if _, err := os.Stat(task.TempFilePath); err == nil {
					os.Remove(task.TempFilePath)
				}
			}
			manager.mutex.Unlock()
			
			return
		}
	}
}

// GetDownloadLocation 获取下载文件的存储位置信息
func GetDownloadLocation(taskID string) (string, error) {
	// 先从内存中查找
	manager.mutex.RLock()
	if task, exists := manager.Tasks[taskID]; exists {
		manager.mutex.RUnlock()
		return task.FinalPath, nil
	}
	manager.mutex.RUnlock()
	
	// 从数据库查找
	var downloadTask db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&downloadTask).Error; err != nil {
		return "", fmt.Errorf("任务不存在")
	}
	
	return downloadTask.FilePath, nil
}

// GetDownloadInfo 获取下载任务的详细信息
func GetDownloadInfo(taskID string) (*DownloadTask, error) {
	// 先从内存中查找
	manager.mutex.RLock()
	if task, exists := manager.Tasks[taskID]; exists {
		manager.mutex.RUnlock()
		return task, nil
	}
	manager.mutex.RUnlock()
	
	// 从数据库查找
	var downloadTask db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&downloadTask).Error; err != nil {
		return nil, fmt.Errorf("任务不存在")
	}
	
	// 转换为DownloadTask结构
	task := &DownloadTask{
		ID:           downloadTask.ID,
		URL:          downloadTask.URL,
		FinalPath:    downloadTask.FilePath,
		FileName:     downloadTask.Filename,
		UserID:       downloadTask.UserID,
		Progress: &ProgressInfo{
			Percent: downloadTask.Progress,
			Status:  downloadTask.Status,
		},
	}
	
	return task, nil
} 