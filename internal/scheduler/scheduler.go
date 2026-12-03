package scheduler

import (
	"context"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
)

// Scheduler 定时下载调度器（5 段 cron 的简化实现）
type Scheduler struct {
	mu       sync.RWMutex
	stop     chan struct{}
	stopOnce sync.Once
	lastRun  map[uint]string // 记录上次触发的分钟，避免同一分钟重复执行
}

var defaultScheduler *Scheduler

// Start 启动调度器
func Start(ctx context.Context) {
	s := &Scheduler{
		stop:    make(chan struct{}),
		lastRun: make(map[uint]string),
	}
	defaultScheduler = s
	go s.loop(ctx)
	log.Println("定时任务调度器已启动")
}

// Stop 停止调度器
func Stop() {
	if defaultScheduler == nil {
		return
	}
	defaultScheduler.stopOnce.Do(func() { close(defaultScheduler.stop) })
}

func (s *Scheduler) loop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.stop:
			return
		case <-ticker.C:
			s.tick()
		}
	}
}

func (s *Scheduler) tick() {
	now := time.Now()
	marker := now.Format("200601021504")

	var tasks []db.ScheduledTask
	if err := db.DB.Where("enabled = ?", true).Find(&tasks).Error; err != nil {
		return
	}

	for _, task := range tasks {
		if !matchCron(task.Cron, now) {
			continue
		}

		s.mu.Lock()
		if s.lastRun[task.ID] == marker {
			s.mu.Unlock()
			continue
		}
		s.lastRun[task.ID] = marker
		s.mu.Unlock()

		log.Printf("触发定时下载任务 #%d %s: %s", task.ID, task.Name, task.URL)

		// 定时任务没有真实请求方，标记来源便于区分
		_, _, err := download.StartDownload(task.URL, task.UserID,
			download.SourceInfo{IP: "scheduler", UA: "scheduled-task"})
		updates := map[string]interface{}{
			"last_run_at": now,
			"run_count":   task.RunCount + 1,
		}
		if err != nil {
			updates["last_error"] = err.Error()
			log.Printf("定时任务 #%d 执行失败: %v", task.ID, err)
		} else {
			updates["last_error"] = ""
		}
		db.DB.Model(&db.ScheduledTask{}).Where("id = ?", task.ID).Updates(updates)
	}
}

// matchCron 判断当前时间是否匹配 5 段 cron（分 时 日 月 周）
func matchCron(expr string, now time.Time) bool {
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return false
	}

	values := []int{now.Minute(), now.Hour(), now.Day(), int(now.Month()), int(now.Weekday())}
	for i, field := range fields {
		if !matchField(field, values[i]) {
			return false
		}
	}
	return true
}

// matchField 支持 *、*/n、a-b、a-b/n、逗号列表
func matchField(field string, value int) bool {
	for _, part := range strings.Split(field, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		step := 1
		if idx := strings.Index(part, "/"); idx >= 0 {
			parsed, err := strconv.Atoi(part[idx+1:])
			if err != nil || parsed <= 0 {
				continue
			}
			step = parsed
			part = part[:idx]
		}

		low, high := 0, 0
		switch {
		case part == "*":
			low, high = 0, 1<<31-1
		case strings.Contains(part, "-"):
			bounds := strings.SplitN(part, "-", 2)
			lo, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			hi, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil {
				continue
			}
			low, high = lo, hi
		default:
			v, err := strconv.Atoi(part)
			if err != nil {
				continue
			}
			low, high = v, v
		}

		if value >= low && value <= high && (value-low)%step == 0 {
			return true
		}
	}
	return false
}
