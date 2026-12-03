package download

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/downloader/internal/config"
	"github.com/downloader/internal/db"
	"github.com/downloader/internal/safeurl"
	"github.com/downloader/internal/storage"
	"github.com/google/uuid"
)

var (
	ErrTaskNotFound = errors.New("任务不存在")
	ErrCancelled    = errors.New("任务已取消")
	ErrPaused       = errors.New("任务已暂停")
	ErrTooLarge     = errors.New("文件超过最大允许大小")
	ErrQueueFull    = errors.New("等待队列已满，请稍后再试")
)

// ProgressInfo 进度信息
type ProgressInfo struct {
	Percent     int       `json:"percent"`
	Speed       float64   `json:"speed"`
	Total       int64     `json:"total"`
	Loaded      int64     `json:"loaded"`
	Status      string    `json:"status"`
	Error       string    `json:"error,omitempty"`
	LastUpdated time.Time `json:"last_updated"`

	// 断点续传可见性
	Resumable  bool   `json:"resumable"`   // 该任务支持续传
	ResumeFrom int64  `json:"resume_from"` // 本次恢复的起始字节
	TaskID     string `json:"task_id,omitempty"`
}

// DownloadTask 运行中的任务
type DownloadTask struct {
	ID       string
	URL      string
	FileName string
	UserID   *uint

	progressMu sync.RWMutex
	progress   ProgressInfo

	pauseChan  chan struct{}
	resumeChan chan struct{}
	cancelChan chan struct{}
	stateOnce  sync.Once
	stateMu    sync.Mutex
	state      string // running | paused | cancelled

	finished   bool
	finishOnce sync.Once

	startTime time.Time

	// 断点续传
	resumeFrom int64
	tmpPath    string

	// 进度落库节流
	lastPersist time.Time
}

// TaskManager 任务管理器
type TaskManager struct {
	Tasks    map[string]*DownloadTask
	mutex    sync.RWMutex
	config   *config.Config
	policy   safeurl.Policy
	client   *http.Client
	stopChan chan struct{}
	stopOnce sync.Once

	// 调度
	sem     chan struct{} // 全局并发信号量
	queueMu sync.Mutex
	queue   []string // 排队中的任务 ID

	// 进度事件订阅（SSE）
	subMu sync.RWMutex
	subs  map[int]chan ProgressInfo
	subID int

	// 预留的文件名（本地存储时防止并发覆盖）
	reserved  map[string]string
	reserveMu sync.Mutex
}

var manager *TaskManager

// InitDownloader 初始化下载管理器
func InitDownloader(cfg *config.Config) {
	policy := safeurl.Policy{
		AllowPrivateAddress: cfg.Security.AllowPrivateIPDownload,
		AllowedHosts:        cfg.Security.AllowedHosts,
		Timeout:             30 * time.Minute,
		MaxRedirects:        5,
	}

	maxGlobal := db.GetSettingInt("max_global_downloads", 10)
	if maxGlobal <= 0 {
		maxGlobal = 10
	}

	manager = &TaskManager{
		Tasks:    make(map[string]*DownloadTask),
		config:   cfg,
		policy:   policy,
		client:   safeurl.NewHTTPClient(policy),
		stopChan: make(chan struct{}),
		sem:      make(chan struct{}, maxGlobal),
		queue:    make([]string, 0),
		subs:     make(map[int]chan ProgressInfo),
		reserved: make(map[string]string),
	}

	// 应用全局限速设置
	SetGlobalSpeed(db.GetSettingInt("max_speed_mbps", 0))

	go cleanupTempFiles(cfg.Paths.TempDir)
	go manager.monitorTasks()
	go manager.recoverInterrupted()
}

// Policy 对外暴露 URL 策略
func Policy() safeurl.Policy {
	if manager == nil {
		return safeurl.Policy{Timeout: 30 * time.Minute, MaxRedirects: 5}
	}
	return manager.policy
}

// AllowAnonymous 是否允许匿名下载
func AllowAnonymous() bool {
	if manager == nil {
		return true
	}
	return manager.config.Security.AllowAnonymousDownload
}

// ActiveTaskCount 运行中任务数
func ActiveTaskCount() int {
	if manager == nil {
		return 0
	}
	manager.mutex.RLock()
	defer manager.mutex.RUnlock()
	count := 0
	for _, t := range manager.Tasks {
		t.stateMu.Lock()
		if t.state == "running" {
			count++
		}
		t.stateMu.Unlock()
	}
	return count
}

// QueuedCount 排队任务数
func QueuedCount() int {
	if manager == nil {
		return 0
	}
	manager.queueMu.Lock()
	defer manager.queueMu.Unlock()
	return len(manager.queue)
}

// ==================== 事件订阅（SSE） ====================

// Subscribe 订阅进度事件
func Subscribe() (int, chan ProgressInfo) {
	if manager == nil {
		return 0, nil
	}
	manager.subMu.Lock()
	defer manager.subMu.Unlock()
	manager.subID++
	id := manager.subID
	ch := make(chan ProgressInfo, 32)
	manager.subs[id] = ch
	return id, ch
}

// Unsubscribe 取消订阅
func Unsubscribe(id int) {
	if manager == nil {
		return
	}
	manager.subMu.Lock()
	defer manager.subMu.Unlock()
	if ch, ok := manager.subs[id]; ok {
		close(ch)
		delete(manager.subs, id)
	}
}

func (task *DownloadTask) publish(progress ProgressInfo) {
	progress.LastUpdated = time.Now()
	task.progressMu.Lock()
	task.progress = progress
	task.progressMu.Unlock()

	// 节流写库：SSE 推送是实时的，但数据库只需每秒落一次，
	// 否则前端刷新页面后看到的进度永远是 0。
	task.persistProgress(progress)

	manager.subMu.RLock()
	subs := make([]chan ProgressInfo, 0, len(manager.subs))
	for _, ch := range manager.subs {
		subs = append(subs, ch)
	}
	manager.subMu.RUnlock()

	event := progress
	event.Error = progress.Error
	for _, ch := range subs {
		select {
		case ch <- event:
		default:
		}
	}
}

// persistProgress 把进度写入数据库，最多每秒一次
func (task *DownloadTask) persistProgress(p ProgressInfo) {
	now := time.Now()
	if now.Sub(task.lastPersist) < time.Second && p.Percent < 100 {
		return
	}
	task.lastPersist = now

	updates := map[string]interface{}{
		"progress":   p.Percent,
		"speed":      p.Speed,
		"file_size":  p.Total,
		"downloaded": p.Loaded,
	}
	// p.Status 是 SSE 用的英文码（queued/downloading/...），
	// 数据库存的是中文常量，必须转换后再写，否则状态会变成英文，
	// 导致 mapStatus 匹配不上、前端全部显示成"下载中"。
	if dbStatus := toDBStatus(p.Status); dbStatus != "" {
		updates["status"] = dbStatus
	}
	if p.Error != "" {
		updates["error_message"] = p.Error
	}
	if err := db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(updates).Error; err != nil {
		log.Printf("[%s] 写入进度失败: %v", task.ID, err)
	}
}

func (task *DownloadTask) snapshot() ProgressInfo {
	task.progressMu.RLock()
	defer task.progressMu.RUnlock()
	return task.progress
}

// ==================== 任务创建 ====================

// SourceInfo 记录下载请求的来源（审计用）
type SourceInfo struct {
	IP      string
	UA      string
	Referer string
}

// StartDownload 创建并调度一个下载任务
func StartDownload(rawURL string, userID *uint, sources ...SourceInfo) (string, string, error) {
	if manager == nil {
		return "", "", errors.New("下载器未初始化")
	}

	parsed, err := safeurl.Normalize(rawURL, manager.policy)
	if err != nil {
		return "", "", err
	}
	normalizedURL := parsed.String()

	taskID := uuid.New().String()
	filename := getFilenameFromURL(normalizedURL)
	if filename == "" {
		filename = fmt.Sprintf("download-%s", taskID[:8])
	}

	// 配额检查
	if userID != nil && !withinQuota(*userID) {
		return "", "", errors.New("存储空间已用尽，请删除部分文件后重试")
	}

	task := &DownloadTask{
		ID:         taskID,
		URL:        normalizedURL,
		FileName:   filename,
		UserID:     userID,
		pauseChan:  make(chan struct{}, 1),
		resumeChan: make(chan struct{}, 1),
		cancelChan: make(chan struct{}),
		state:      "queued",
		startTime:  time.Now(),
		tmpPath:    TempFilePath(taskID),
		progress:   ProgressInfo{Status: "queued", LastUpdated: time.Now()},
	}

	manager.mutex.Lock()
	manager.Tasks[taskID] = task
	manager.mutex.Unlock()

	var src SourceInfo
	if len(sources) > 0 {
		src = sources[0]
	}

	record := db.DownloadTask{
		ID:        taskID,
		UserID:    userID,
		URL:       normalizedURL,
		Filename:  filename,
		Status:    db.StatusQueued,
		ClientIP:  truncate(src.IP, 64),
		UserAgent: truncate(src.UA, 255),
		Referer:   truncate(src.Referer, 255),
	}
	if err := db.DB.Create(&record).Error; err != nil {
		manager.mutex.Lock()
		delete(manager.Tasks, taskID)
		manager.mutex.Unlock()
		return "", "", fmt.Errorf("创建下载记录失败: %w", err)
	}

	manager.enqueue(taskID)
	return taskID, filename, nil
}

// toDBStatus 把 SSE 的英文状态码转成数据库使用的中文常量。
// 空字符串表示不更新状态（未知值时不覆盖）。
func toDBStatus(code string) string {
	switch code {
	case "queued":
		return db.StatusQueued
	case "downloading":
		return db.StatusDownloading
	case "paused":
		return db.StatusPaused
	case "completed":
		return db.StatusCompleted
	case "failed":
		return db.StatusFailed
	case "cancelled":
		return db.StatusCancelled
	}
	return ""
}

// truncate 按字节安全截断，避免超出列宽导致插入失败
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	// 按 rune 边界回退，避免截断出半个汉字
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

// withinQuota 检查用户存储配额
func withinQuota(userID uint) bool {
	var user db.User
	if err := db.DB.First(&user, userID).Error; err != nil {
		return true
	}
	quotaMB := user.StorageQuota
	if quotaMB <= 0 {
		quotaMB = int64(db.GetSettingInt("default_storage_quota_mb", 0))
	}
	if quotaMB <= 0 {
		return true // 不限
	}

	var used int64
	db.DB.Model(&db.File{}).Where("user_id = ?", userID).
		Select("COALESCE(SUM(size),0)").Scan(&used)

	return used < quotaMB*1024*1024
}

// enqueue 加入调度队列
func (m *TaskManager) enqueue(taskID string) {
	m.queueMu.Lock()
	m.queue = append(m.queue, taskID)
	m.queueMu.Unlock()
	m.dispatch()
}

// dispatch 尝试启动排队中的任务
func (m *TaskManager) dispatch() {
	for {
		select {
		case m.sem <- struct{}{}:
		default:
			return // 并发已满
		}

		m.queueMu.Lock()
		if len(m.queue) == 0 {
			m.queueMu.Unlock()
			<-m.sem // 归还令牌
			return
		}
		taskID := m.queue[0]
		m.queue = m.queue[1:]
		m.queueMu.Unlock()

		m.mutex.RLock()
		task, ok := m.Tasks[taskID]
		m.mutex.RUnlock()

		if !ok {
			<-m.sem
			continue
		}

		task.stateMu.Lock()
		task.state = "running"
		task.stateMu.Unlock()

		go m.runTask(task)
	}
}

// runTask 执行任务并在结束后释放信号量
func (m *TaskManager) runTask(task *DownloadTask) {
	defer func() {
		<-m.sem
		m.dispatch()
	}()

	task.download()
}

// ==================== 控制 ====================

// PauseDownload 暂停任务
func PauseDownload(taskID string) error {
	manager.mutex.RLock()
	task, exists := manager.Tasks[taskID]
	manager.mutex.RUnlock()

	if !exists {
		var record db.DownloadTask
		if err := db.DB.Where("id = ?", taskID).First(&record).Error; err != nil {
			return ErrTaskNotFound
		}
		if record.Status == db.StatusQueued {
			db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).Update("status", db.StatusPaused)
			return nil
		}
		return errors.New("任务不在运行状态")
	}

	task.stateMu.Lock()
	if task.state == "paused" {
		task.stateMu.Unlock()
		return nil
	}
	task.state = "paused"
	task.stateMu.Unlock()

	select {
	case task.pauseChan <- struct{}{}:
	default:
	}

	db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).Update("status", db.StatusPaused)
	return nil
}

// ResumeDownload 恢复任务
func ResumeDownload(taskID string) error {
	manager.mutex.RLock()
	task, exists := manager.Tasks[taskID]
	manager.mutex.RUnlock()

	var record db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&record).Error; err != nil {
		return ErrTaskNotFound
	}

	if !exists {
		// 进程重启后的任务：从已下载字节续传
		record.Status = db.StatusQueued
		db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).
			Updates(map[string]interface{}{"status": db.StatusQueued})
		newTask := &DownloadTask{
			ID:         record.ID,
			URL:        record.URL,
			FileName:   record.Filename,
			UserID:     record.UserID,
			pauseChan:  make(chan struct{}, 1),
			resumeChan: make(chan struct{}, 1),
			cancelChan: make(chan struct{}),
			state:      "queued",
			startTime:  time.Now(),
			resumeFrom: record.Downloaded,
			tmpPath:    TempFilePath(record.ID),
			progress:   ProgressInfo{Status: "queued", LastUpdated: time.Now()},
		}
		manager.mutex.Lock()
		manager.Tasks[taskID] = newTask
		manager.mutex.Unlock()
		manager.enqueue(taskID)
		return nil
	}

	task.stateMu.Lock()
	task.state = "running"
	task.stateMu.Unlock()

	select {
	case task.resumeChan <- struct{}{}:
	default:
	}

	db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).Update("status", db.StatusDownloading)
	return nil
}

// RetryDownload 重试失败任务
func RetryDownload(taskID string) (string, error) {
	var record db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&record).Error; err != nil {
		return "", ErrTaskNotFound
	}
	if record.Status != db.StatusFailed && record.Status != db.StatusCancelled {
		return "", errors.New("只有失败或已取消的任务可以重试")
	}

	// 清理旧记录，创建新任务
	db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
		"status":        db.StatusCancelled,
		"error_message": "",
	})

	newID, _, err := StartDownload(record.URL, record.UserID)
	return newID, err
}

// CancelDownload 取消任务（幂等）
func CancelDownload(taskID string) error {
	manager.mutex.RLock()
	task, exists := manager.Tasks[taskID]
	manager.mutex.RUnlock()

	if !exists {
		var record db.DownloadTask
		if err := db.DB.Where("id = ?", taskID).First(&record).Error; err != nil {
			return ErrTaskNotFound
		}
		if record.Status == db.StatusQueued || record.Status == db.StatusDownloading || record.Status == db.StatusPaused {
			db.DB.Model(&db.DownloadTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
				"status": db.StatusCancelled,
			})
		}
		return nil
	}

	task.cancel()
	return nil
}

func (task *DownloadTask) cancel() {
	task.stateOnce.Do(func() {
		close(task.cancelChan)
	})
}

// ==================== 下载执行 ====================

func (task *DownloadTask) download() {
	log.Printf("[%s] 开始: %s", task.ID, task.URL)

	if err := task.fetch(); err != nil {
		switch {
		case errors.Is(err, ErrCancelled):
			task.finishAs(db.StatusCancelled, "任务已取消", 0)
		case errors.Is(err, ErrPaused):
			task.finishAs(db.StatusPaused, "", 0)
		default:
			task.finishAs(db.StatusFailed, err.Error(), 0)
		}
		return
	}
}

// fetch 下载到临时文件（支持 Range 续传）
func (task *DownloadTask) fetch() error {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()

	// 取消与暂停的监听
	go func() {
		select {
		case <-task.cancelChan:
			cancel()
		case <-ctx.Done():
		}
	}()

	// 多线程分片下载：服务器支持 Range 且文件足够大时启用
	if task.resumeFrom == 0 {
		segmentCount := db.GetSettingInt("segment_count", 4)
		if segmentCount > 1 {
			if size, ok := supportsRange(ctx, manager.client, task.URL); ok && size >= segmentMinSize {
				if err := os.MkdirAll(filepath.Dir(task.tmpPath), 0o755); err != nil {
					return fmt.Errorf("创建临时目录失败: %w", err)
				}
				log.Printf("[%s] 启用 %d 线程分片下载，总大小 %d 字节", task.ID, segmentCount, size)

				sum, err := task.fetchSegmented(ctx, manager.client, size, segmentCount)
				if err == nil {
					info, statErr := os.Stat(task.tmpPath)
					if statErr != nil {
						return fmt.Errorf("临时文件不存在: %w", statErr)
					}
					task.publish(ProgressInfo{
						Percent: 99, Status: "processing",
						Total: info.Size(), Loaded: info.Size(),
						TaskID: task.ID,
					})
					return task.saveResult(info.Size(), sum, "")
				}

				// 分片失败则回落到单连接
				log.Printf("[%s] 分片下载失败，回落到单连接: %v", task.ID, err)
				os.Remove(task.tmpPath)
			}
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, task.URL, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Chrome/120.0 Safari/537.36")
	req.Header.Set("Accept", "*/*")

	// 断点续传
	offset := task.resumeFrom
	if info, statErr := os.Stat(task.tmpPath); statErr == nil && info.Size() > 0 {
		offset = info.Size()
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}

	resp, err := manager.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return task.interrupted()
		}
		return fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	appendMode := false
	if offset > 0 {
		if resp.StatusCode == http.StatusPartialContent {
			appendMode = true
		} else if resp.StatusCode == http.StatusOK {
			offset = 0 // 服务器不支持 Range，从头开始
		}
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("下载失败: HTTP %s", resp.Status)
	}

	maxBytes := int64(manager.config.Security.MaxFileSizeMB) * 1024 * 1024
	if maxBytes <= 0 {
		maxBytes = int64(db.GetSettingInt("max_file_size_mb", 2048)) * 1024 * 1024
	}
	if resp.ContentLength > 0 && offset+resp.ContentLength > maxBytes {
		return fmt.Errorf("%w: 超过 %d MB", ErrTooLarge, maxBytes/1024/1024)
	}

	if err := os.MkdirAll(filepath.Dir(task.tmpPath), 0o755); err != nil {
		return fmt.Errorf("创建临时目录失败: %w", err)
	}

	flags := os.O_CREATE | os.O_WRONLY
	if appendMode {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		offset = 0
	}

	file, err := os.OpenFile(task.tmpPath, flags, 0o644)
	if err != nil {
		return fmt.Errorf("打开临时文件失败: %w", err)
	}

	hasher := sha256.New()
	if appendMode && offset > 0 {
		// 续传时需要重新计算已有部分的哈希
		if err := hashExisting(task.tmpPath, hasher); err != nil {
			log.Printf("[%s] 计算已有片段哈希失败: %v", task.ID, err)
		}
	}

	total := offset + resp.ContentLength
	downloaded := offset
	buf := make([]byte, 128*1024)

	lastUpdate := time.Now()
	lastBytes := downloaded
	var speed float64

	// 暂停检测
	paused := false
	checkPause := func() bool {
		select {
		case <-task.pauseChan:
			paused = true
		default:
		}
		return paused
	}

	for {
		select {
		case <-task.cancelChan:
			file.Close()
			return ErrCancelled
		default:
		}

		if paused {
			// 等待恢复或取消
			select {
			case <-task.cancelChan:
				file.Close()
				return ErrCancelled
			case <-task.resumeChan:
				paused = false
			case <-ctx.Done():
				file.Close()
				return ErrPaused
			}
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			downloaded += int64(n)
			if maxBytes > 0 && downloaded > maxBytes {
				file.Close()
				return fmt.Errorf("%w: 已超过 %d MB", ErrTooLarge, maxBytes/1024/1024)
			}

			globalLimiter.wait(n)

			if _, err := file.Write(buf[:n]); err != nil {
				file.Close()
				return fmt.Errorf("写入失败: %w", err)
			}
			hasher.Write(buf[:n])

			now := time.Now()
			if elapsed := now.Sub(lastUpdate).Seconds(); elapsed >= 1 {
				speed = float64(downloaded-lastBytes) / 1024 / 1024 / elapsed
				lastUpdate = now
				lastBytes = downloaded

				percent := 0
				if total > 0 {
					percent = int(float64(downloaded) / float64(total) * 100)
					if percent > 99 {
						percent = 99
					}
				}

				task.publish(ProgressInfo{
					Percent:    percent,
					Speed:      round2(speed),
					Total:      total,
					Loaded:     downloaded,
					Status:     "downloading",
					Resumable:  true,
					ResumeFrom: offset,
					TaskID:     task.ID,
				})

				db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
					"progress":   percent,
					"speed":      round2(speed),
					"downloaded": downloaded,
					"file_size":  downloaded,
				})
			}

			checkPause()
		}

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			if ctx.Err() != nil {
				file.Close()
				return task.interrupted()
			}
			file.Close()
			return fmt.Errorf("读取失败: %w", readErr)
		}
	}

	if err := file.Sync(); err != nil {
		log.Printf("[%s] 同步磁盘失败: %v", task.ID, err)
	}
	file.Close()

	info, err := os.Stat(task.tmpPath)
	if err != nil || info.Size() == 0 {
		return errors.New("下载内容为空")
	}

	task.publish(ProgressInfo{
		Percent:    99,
		Status:     "processing",
		Total:      info.Size(),
		Loaded:     info.Size(),
		Resumable:  true,
		ResumeFrom: offset,
		TaskID:     task.ID,
	})

	return task.saveResult(info.Size(), hex.EncodeToString(hasher.Sum(nil)), resp.Header.Get("Content-Type"))
}

// interrupted 区分取消与暂停
func (task *DownloadTask) interrupted() error {
	task.stateMu.Lock()
	state := task.state
	task.stateMu.Unlock()
	if state == "paused" {
		return ErrPaused
	}
	return ErrCancelled
}

func hashExisting(path string, h hash.Hash) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(h, f)
	return err
}

// saveResult 落盘到存储后端并创建文件记录
func (task *DownloadTask) saveResult(size int64, sum, contentType string) error {
	// 服务器未返回或返回通用类型时，按文件名与内容推断，保证预览能识别
	contentType = normalizeContentType(contentType, task.FileName)
	if contentType == "application/octet-stream" {
		contentType = sniffContentType(task.tmpPath, contentType)
	}

	// 秒传：同一用户已有相同内容则直接复用
	if existing := findDuplicate(task.UserID, sum, size); existing != nil {
		os.Remove(task.tmpPath)
		db.DB.Model(&db.File{}).Where("id = ?", existing.ID).
			Update("ref_count", existing.RefCount+1)

		now := time.Now()
		db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
			"status":       db.StatusCompleted,
			"progress":     100,
			"speed":        0,
			"file_size":    size,
			"file_id":      existing.ID,
			"dedup_of":     existing.ID,
			"filename":     existing.Filename,
			"completed_at": now,
			"started_at":   task.startTime,
		})

		task.publish(ProgressInfo{Percent: 100, Status: "completed", Total: size, Loaded: size})
		log.Printf("[%s] 秒传命中文件 #%d", task.ID, existing.ID)
		task.finish()
		return nil
	}

	provider := storage.Default().Provider()
	if provider == nil {
		return errors.New("存储后端不可用")
	}

	storageKey := buildStorageKey(task.UserID, task.FileName)
	src, err := os.Open(task.tmpPath)
	if err != nil {
		return fmt.Errorf("打开临时文件失败: %w", err)
	}
	defer src.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	if err := provider.Put(ctx, storageKey, src, size, contentType); err != nil {
		return fmt.Errorf("保存到存储后端失败: %w", err)
	}

	// 图片生成缩略图（必须在删除临时文件之前）
	thumbKey := ""
	if strings.HasPrefix(contentType, "image/") {
		thumbKey = generateThumbnail(ctx, task.tmpPath, storageKey)
	}
	os.Remove(task.tmpPath)

	now := time.Now()
	expiresAt := expiryTime()

	file := db.File{
		UserID:       task.UserID,
		Filename:     task.FileName,
		StorageKey:   storageKey,
		Provider:     provider.Name(),
		Size:         size,
		ContentType:  contentType,
		SHA256:       sum,
		RefCount:     1,
		ExpiresAt:    expiresAt,
		ThumbnailKey: thumbKey,
	}
	if err := db.DB.Create(&file).Error; err != nil {
		provider.Delete(ctx, storageKey)
		return fmt.Errorf("创建文件记录失败: %w", err)
	}

	db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(map[string]interface{}{
		"status":       db.StatusCompleted,
		"progress":     100,
		"speed":        0,
		"file_size":    size,
		"file_id":      file.ID,
		"completed_at": now,
		"started_at":   task.startTime,
	})

	task.publish(ProgressInfo{Percent: 100, Status: "completed", Total: size, Loaded: size})
	log.Printf("[%s] 完成，文件 #%d，%d 字节", task.ID, file.ID, size)
	task.finish()
	return nil
}

// findDuplicate 查找可秒传的文件
func findDuplicate(userID *uint, sum string, size int64) *db.File {
	if sum == "" || size == 0 {
		return nil
	}
	var file db.File
	query := db.DB.Where("sha256 = ? AND size = ?", sum, size)
	if userID != nil {
		query = query.Where("user_id = ?", userID)
	} else {
		query = query.Where("user_id IS NULL")
	}
	if err := query.Order("id ASC").First(&file).Error; err != nil {
		return nil
	}
	return &file
}

// buildStorageKey 生成存储键
func buildStorageKey(userID *uint, filename string) string {
	owner := "anonymous"
	if userID != nil {
		owner = fmt.Sprintf("u%d", *userID)
	}
	now := time.Now()
	return fmt.Sprintf("%s/%d/%02d/%s", owner, now.Year(), now.Month(), filename)
}

// expiryTime 计算过期时间
func expiryTime() *time.Time {
	hours := db.GetSettingInt("file_retention_hours", 24)
	if hours <= 0 {
		return nil
	}
	t := time.Now().Add(time.Duration(hours) * time.Hour)
	return &t
}

// finishAs 收尾
func (task *DownloadTask) finishAs(status, errMsg string, size int64) {
	updates := map[string]interface{}{"status": status, "speed": 0}
	if errMsg != "" {
		updates["error_message"] = errMsg
	}
	if status == db.StatusFailed || status == db.StatusCancelled {
		updates["progress"] = 0
	}

	db.DB.Model(&db.DownloadTask{}).Where("id = ?", task.ID).Updates(updates)

	progressStatus := "failed"
	switch status {
	case db.StatusCancelled:
		progressStatus = "cancelled"
	case db.StatusPaused:
		progressStatus = "paused"
	}

	snap := task.snapshot()
	task.publish(ProgressInfo{
		Percent:    snap.Percent,
		Total:      snap.Total,
		Loaded:     snap.Loaded,
		Status:     progressStatus,
		Error:      errMsg,
		Resumable:  progressStatus == "paused",
		ResumeFrom: snap.Loaded,
		TaskID:     task.ID,
	})

	if status == db.StatusFailed || status == db.StatusCancelled {
		os.Remove(task.tmpPath)
	}

	log.Printf("[%s] 结束: %s %s", task.ID, status, errMsg)
	task.finish()
}

// finish 从内存移除任务
func (task *DownloadTask) finish() {
	task.finishOnce.Do(func() {
		manager.mutex.Lock()
		task.finished = true
		manager.mutex.Unlock()

		go func() {
			time.Sleep(10 * time.Second)
			manager.mutex.Lock()
			delete(manager.Tasks, task.ID)
			manager.mutex.Unlock()
		}()
	})
}

// ==================== 查询 ====================

// GetTaskProgress 获取进度
func GetTaskProgress(taskID string) (*ProgressInfo, error) {
	manager.mutex.RLock()
	task, exists := manager.Tasks[taskID]
	manager.mutex.RUnlock()

	if exists {
		p := task.snapshot()
		return &p, nil
	}

	var record db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&record).Error; err != nil {
		return nil, ErrTaskNotFound
	}

	return &ProgressInfo{
		Percent: record.Progress,
		Speed:   0,
		Total:   record.FileSize,
		Loaded:  record.Downloaded,
		Status:  mapStatus(record.Status),
		Error:   record.ErrorMessage,
	}, nil
}

func mapStatus(status string) string {
	switch status {
	case db.StatusCompleted:
		return "completed"
	case db.StatusFailed:
		return "failed"
	case db.StatusCancelled:
		return "cancelled"
	case db.StatusPaused:
		return "paused"
	case db.StatusQueued:
		return "queued"
	case db.StatusDeleted:
		return "deleted"
	default:
		return "downloading"
	}
}

// ==================== 恢复与监控 ====================

// recoverInterrupted 进程重启后把中断的下载任务标记为可恢复
func (m *TaskManager) recoverInterrupted() {
	var tasks []db.DownloadTask
	db.DB.Where("status IN ?", []string{db.StatusDownloading, db.StatusQueued}).
		Find(&tasks)

	for _, t := range tasks {
		m.mutex.RLock()
		_, running := m.Tasks[t.ID]
		m.mutex.RUnlock()
		if running {
			continue
		}
		db.DB.Model(&db.DownloadTask{}).Where("id = ?", t.ID).
			Updates(map[string]interface{}{
				"status":        db.StatusFailed,
				"error_message": "服务重启导致中断，可点击重试",
			})
	}
	if len(tasks) > 0 {
		log.Printf("已标记 %d 个中断任务等待重试", len(tasks))
	}
}

// monitorTasks 监控卡住的任务
func (m *TaskManager) monitorTasks() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	log.Println("下载任务监控已启动")

	for {
		select {
		case <-m.stopChan:
			return
		case <-ticker.C:
			m.checkStuck()
		}
	}
}

func (m *TaskManager) checkStuck() {
	type stuck struct {
		task   *DownloadTask
		reason string
	}
	var candidates []stuck

	m.mutex.RLock()
	for _, task := range m.Tasks {
		if task.finished {
			continue
		}
		task.stateMu.Lock()
		paused := task.state == "paused"
		task.stateMu.Unlock()
		if paused {
			continue
		}
		if time.Since(task.startTime) > 6*time.Hour {
			candidates = append(candidates, stuck{task, "任务超时"})
			continue
		}
		if time.Since(task.snapshot().LastUpdated) > 10*time.Minute {
			candidates = append(candidates, stuck{task, "进度长时间未更新"})
		}
	}
	m.mutex.RUnlock()

	for _, item := range candidates {
		log.Printf("[%s] %s，自动终止", item.task.ID, item.reason)
		item.task.cancel()
	}
}

// ShutdownDownloader 优雅关闭
func ShutdownDownloader(ctx context.Context) {
	if manager == nil {
		return
	}

	log.Printf("正在关闭下载管理器，运行中: %d", ActiveTaskCount())
	manager.stopOnce.Do(func() { close(manager.stopChan) })

	manager.mutex.RLock()
	tasks := make([]*DownloadTask, 0, len(manager.Tasks))
	for _, task := range manager.Tasks {
		tasks = append(tasks, task)
	}
	manager.mutex.RUnlock()

	for _, task := range tasks {
		task.cancel()
	}

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("等待下载任务退出超时")
			return
		case <-ticker.C:
			if ActiveTaskCount() == 0 {
				log.Println("所有下载任务已结束")
				return
			}
		}
	}
}

// ==================== 工具函数 ====================

// rateLimiter 简单令牌桶限速器（全局共享）
type rateLimiter struct {
	mu          sync.Mutex
	bytesPerSec int64
	allowance   float64
	last        time.Time
}

var globalLimiter = &rateLimiter{last: time.Now()}

// SetGlobalSpeed 设置全局限速（MB/s，0 表示不限）
func SetGlobalSpeed(mbps int) {
	globalLimiter.mu.Lock()
	defer globalLimiter.mu.Unlock()
	globalLimiter.bytesPerSec = int64(mbps) * 1024 * 1024
}

// wait 阻塞直到允许写入 n 字节
func (r *rateLimiter) wait(n int) {
	r.mu.Lock()
	limit := r.bytesPerSec
	if limit <= 0 {
		r.mu.Unlock()
		return
	}

	now := time.Now()
	elapsed := now.Sub(r.last).Seconds()
	r.last = now
	r.allowance += elapsed * float64(limit)

	// 允许 1 秒的突发
	if r.allowance > float64(limit) {
		r.allowance = float64(limit)
	}

	r.allowance -= float64(n)
	var sleep time.Duration
	if r.allowance < 0 {
		sleep = time.Duration(-r.allowance / float64(limit) * float64(time.Second))
	}
	r.mu.Unlock()

	if sleep > 0 {
		time.Sleep(sleep)
	}
}

// normalizeContentType 服务器未给出明确类型时按扩展名补全
func normalizeContentType(raw, filename string) string {
	ct := strings.ToLower(strings.TrimSpace(raw))
	// 明确且非通用的类型直接采用
	if ct != "" && ct != "application/octet-stream" && ct != "binary/octet-stream" &&
		ct != "application/unknown" && ct != "text/plain; charset=utf-8" {
		return raw
	}

	ext := ""
	if idx := strings.LastIndex(filename, "."); idx >= 0 && idx < len(filename)-1 {
		ext = strings.ToLower(filename[idx+1:])
	}

	switch ext {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "svg":
		return "image/svg+xml"
	case "bmp":
		return "image/bmp"
	case "avif":
		return "image/avif"
	case "mp4":
		return "video/mp4"
	case "webm":
		return "video/webm"
	case "ogg":
		return "video/ogg"
	case "mp3":
		return "audio/mpeg"
	case "wav":
		return "audio/wav"
	case "m4a":
		return "audio/mp4"
	case "pdf":
		return "application/pdf"
	case "txt", "log", "sum":
		return "text/plain; charset=utf-8"
	case "md":
		return "text/markdown; charset=utf-8"
	case "json":
		return "application/json"
	case "csv":
		return "text/csv; charset=utf-8"
	case "xml":
		return "application/xml"
	case "yml", "yaml":
		return "text/yaml; charset=utf-8"
	case "html", "htm":
		return "text/html; charset=utf-8"
	case "css":
		return "text/css; charset=utf-8"
	case "js":
		return "text/javascript; charset=utf-8"
	}

	// 无扩展名的纯文本类（如 SHA256SUMS、LICENSE、README）
	if ext == "" && looksLikeText(filename) {
		return "text/plain; charset=utf-8"
	}

	if ct == "" {
		return "application/octet-stream"
	}
	return raw
}

// sniffContentType 读取文件头部判断是否为文本
func sniffContentType(path, fallback string) string {
	f, err := os.Open(path)
	if err != nil {
		return fallback
	}
	defer f.Close()

	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	if n == 0 {
		return fallback
	}
	buf = buf[:n]

	// 含 NUL 视为二进制
	for _, b := range buf {
		if b == 0 {
			return fallback
		}
	}
	// 控制字符过多也视为二进制
	control := 0
	for _, b := range buf {
		if b < 0x09 || (b > 0x0D && b < 0x20) {
			control++
		}
	}
	if control*10 > len(buf) {
		return fallback
	}
	return "text/plain; charset=utf-8"
}

// looksLikeText 按常见无扩展名文本文件判断
func looksLikeText(filename string) bool {
	base := strings.ToUpper(filename)
	switch base {
	case "SHA256SUMS", "SHA1SUMS", "MD5SUMS", "LICENSE", "README", "CHANGELOG", "AUTHORS", "COPYING", "NOTICE", "VERSION", "MAKEFILE":
		return true
	}
	return false
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// TempFilePath 临时文件路径
func TempFilePath(taskID string) string {
	dir := "temp"
	if manager != nil {
		dir = manager.config.Paths.TempDir
	}
	return filepath.Join(dir, taskID+".part")
}

func getFilenameFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	path := strings.TrimSuffix(parsed.Path, "/")
	if path == "" {
		return ""
	}
	parts := strings.Split(path, "/")
	return sanitizeFilename(parts[len(parts)-1])
}

// sanitizeFilename 清理文件名
func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	name = filepath.Base(filepath.Clean("/" + strings.ReplaceAll(name, "\\", "/")))
	name = strings.Trim(name, ".")
	if name == "" || name == "/" {
		return ""
	}

	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '<' || r == '>' || r == ':' || r == '"' || r == '|' || r == '?' ||
			r == '*' || r == '/' || r == '\\':
			b.WriteRune('_')
		case unicode.IsControl(r):
		default:
			b.WriteRune(r)
		}
	}

	result := strings.TrimSpace(b.String())
	result = strings.Trim(result, ".")
	if result == "" {
		return ""
	}
	if len(result) > 180 {
		ext := filepath.Ext(result)
		if len(ext) > 20 {
			ext = ""
		}
		keep := 180 - len(ext)
		if keep < 1 {
			keep = 1
		}
		for keep > 0 && !utf8.RuneStart(result[keep]) {
			keep--
		}
		result = result[:keep] + ext
	}
	return result
}

// SanitizeFilename 供外部包使用
func SanitizeFilename(name string) string { return sanitizeFilename(name) }

func cleanupTempFiles(tempDir string) {
	ticker := time.NewTicker(1 * time.Hour)
	defer ticker.Stop()

	for {
		select {
		case <-manager.stopChan:
			return
		case <-ticker.C:
			entries, err := os.ReadDir(tempDir)
			if err != nil {
				continue
			}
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
				taskID := strings.TrimSuffix(entry.Name(), ".part")
				manager.mutex.RLock()
				_, active := manager.Tasks[taskID]
				manager.mutex.RUnlock()
				if active {
					continue
				}
				if err := os.Remove(path); err == nil {
					log.Printf("已清理临时文件: %s", path)
				}
			}
		}
	}
}
