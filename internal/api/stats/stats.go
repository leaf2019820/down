package stats

import (
	"net/http"
	"strconv"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/middleware"
	"github.com/gin-gonic/gin"
)

// Record 记录一次下载（内部调用）
func Record(bytes int64) {
	today := time.Now().Format("2006-01-02")

	var stat db.StatDaily
	err := db.DB.Where("date = ?", today).First(&stat).Error
	if err != nil {
		db.DB.Create(&db.StatDaily{
			Date:      today,
			Downloads: 1,
			BytesIn:   bytes,
		})
		return
	}

	db.DB.Model(&db.StatDaily{}).Where("id = ?", stat.ID).Updates(map[string]interface{}{
		"downloads": stat.Downloads + 1,
		"bytes_in":  stat.BytesIn + bytes,
	})
}

// RecordNewUser 记录新注册用户
func RecordNewUser() {
	today := time.Now().Format("2006-01-02")
	var stat db.StatDaily
	if err := db.DB.Where("date = ?", today).First(&stat).Error; err != nil {
		db.DB.Create(&db.StatDaily{Date: today, NewUsers: 1})
		return
	}
	db.DB.Model(&db.StatDaily{}).Where("id = ?", stat.ID).Update("new_users", stat.NewUsers+1)
}

// Summary 返回仪表盘统计数据
func Summary(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	days, _ := strconv.Atoi(c.DefaultQuery("days", "14"))
	if days < 1 || days > 90 {
		days = 14
	}

	since := time.Now().AddDate(0, 0, -days).Format("2006-01-02")

	var stats []db.StatDaily
	db.DB.Where("date >= ?", since).Order("date ASC").Find(&stats)

	// 用户维度
	var fileCount, totalBytes int64
	fileQuery := db.DB.Model(&db.File{}).Where("deleted_at IS NULL")
	if !user.IsAdmin {
		fileQuery = fileQuery.Where("user_id = ?", user.ID)
	}
	fileQuery.Count(&fileCount)

	var sizeRow struct{ Total int64 }
	sizeQuery := db.DB.Model(&db.File{}).Where("deleted_at IS NULL").Select("COALESCE(SUM(size),0) as total")
	if !user.IsAdmin {
		sizeQuery = sizeQuery.Where("user_id = ?", user.ID)
	}
	sizeQuery.Scan(&sizeRow)
	totalBytes = sizeRow.Total

	var taskCount int64
	taskQuery := db.DB.Model(&db.DownloadTask{}).Where("status = ?", db.StatusCompleted)
	if !user.IsAdmin {
		taskQuery = taskQuery.Where("user_id = ?", user.ID)
	}
	taskQuery.Count(&taskCount)

	// 热门文件（按引用次数）
	var hotFiles []db.File
	hotQuery := db.DB.Model(&db.File{}).Where("deleted_at IS NULL").Order("ref_count DESC, size DESC").Limit(10)
	if !user.IsAdmin {
		hotQuery = hotQuery.Where("user_id = ?", user.ID)
	}
	hotQuery.Find(&hotFiles)

	hot := make([]gin.H, 0, len(hotFiles))
	for _, f := range hotFiles {
		hot = append(hot, gin.H{
			"id":         f.ID,
			"filename":   f.Filename,
			"size":       f.Size,
			"ref_count":  f.RefCount,
			"created_at": f.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"file_count":  fileCount,
		"total_bytes": totalBytes,
		"total_tasks": taskCount,
		"trend":       stats,
		"hot_files":   hot,
	})
}

// AdminTrend 管理员全局趋势
func AdminTrend(c *gin.Context) {
	days, _ := strconv.Atoi(c.DefaultQuery("days", "30"))
	if days < 1 || days > 180 {
		days = 30
	}
	since := time.Now().AddDate(0, 0, -days).Format("2006-01-02")

	var stats []db.StatDaily
	db.DB.Where("date >= ?", since).Order("date ASC").Find(&stats)

	c.JSON(http.StatusOK, gin.H{"trend": stats})
}
