package monitor

import (
	"fmt"
	"log"
	"runtime"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/location"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/disk"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
	"github.com/shirou/gopsutil/v3/net"
)

// SystemStatus 系统状态结构
type SystemStatus struct {
	Hostname string `json:"hostname"`
	Platform string `json:"platform"`
	Uptime   int64  `json:"uptime"`

	CPUUsage float64 `json:"cpu_usage"`
	CPUCores int     `json:"cpu_cores"`

	MemoryTotal uint64  `json:"memory_total"`
	MemoryUsed  uint64  `json:"memory_used"`
	MemoryFree  uint64  `json:"memory_free"`
	MemoryUsage float64 `json:"memory_usage"`

	DiskTotal uint64  `json:"disk_total"`
	DiskUsed  uint64  `json:"disk_used"`
	DiskFree  uint64  `json:"disk_free"`
	DiskUsage float64 `json:"disk_usage"`

	AppUptime   int64 `json:"app_uptime"`
	ActiveTasks int   `json:"active_tasks"`
	TotalTasks  int64 `json:"total_tasks"`
	GoRoutines  int   `json:"goroutines"`

	NetworkIn  uint64 `json:"network_in"`
	NetworkOut uint64 `json:"network_out"`

	Location *location.ServerLocation `json:"location,omitempty"`

	Timestamp time.Time `json:"timestamp"`
}

var startTime = time.Now()

// 缓存，减少高频轮询时的采集开销
var (
	cachedStatus   *SystemStatus
	cachedAt       time.Time
	statusCacheTTL = 2 * time.Second
)

// GetSystemStatus 获取系统状态信息
func GetSystemStatus() (*SystemStatus, error) {
	if cachedStatus != nil && time.Since(cachedAt) < statusCacheTTL {
		snapshot := *cachedStatus
		snapshot.Timestamp = time.Now()
		return &snapshot, nil
	}

	status := &SystemStatus{
		Timestamp:   time.Now(),
		AppUptime:   int64(time.Since(startTime).Seconds()),
		GoRoutines:  runtime.NumGoroutine(),
		ActiveTasks: download.ActiveTaskCount(),
	}

	if hostInfo, err := host.Info(); err == nil {
		status.Hostname = hostInfo.Hostname
		status.Platform = hostInfo.Platform
		status.Uptime = int64(hostInfo.Uptime)
	}

	// 使用零间隔采样，避免阻塞 HTTP 请求 1 秒
	if percents, err := cpu.Percent(0, false); err == nil && len(percents) > 0 {
		status.CPUUsage = percents[0]
	}
	if counts, err := cpu.Counts(true); err == nil {
		status.CPUCores = counts
	}

	if memInfo, err := mem.VirtualMemory(); err == nil {
		status.MemoryTotal = memInfo.Total
		status.MemoryUsed = memInfo.Used
		status.MemoryFree = memInfo.Available
		status.MemoryUsage = memInfo.UsedPercent
	}

	if diskInfo, err := disk.Usage("."); err == nil {
		status.DiskTotal = diskInfo.Total
		status.DiskUsed = diskInfo.Used
		status.DiskFree = diskInfo.Free
		status.DiskUsage = diskInfo.UsedPercent
	}

	if netStats, err := net.IOCounters(false); err == nil && len(netStats) > 0 {
		status.NetworkIn = netStats[0].BytesRecv
		status.NetworkOut = netStats[0].BytesSent
	}

	status.TotalTasks = getTotalTasksCount()
	status.Location = location.GetServerLocation()

	cachedStatus = status
	cachedAt = time.Now()

	snapshot := *status
	return &snapshot, nil
}

func getTotalTasksCount() int64 {
	var count int64
	if err := db.DB.Model(&db.DownloadTask{}).Count(&count).Error; err != nil {
		log.Printf("获取总任务数失败: %v", err)
		return 0
	}
	return count
}

// FormatBytes 格式化字节数为人类可读格式
func FormatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
