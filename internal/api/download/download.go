package download

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/download"
	"github.com/downloader/internal/middleware"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// compareUserIDs 安全地比较用户ID
// 解决各种可能的类型转换问题
func compareUserIDs(taskUserID *uint, currentUserID uint) bool {
	if taskUserID == nil {
		return false
	}
	
	// 安全转换为uint确保类型一致
	taskID := uint(*taskUserID)
	currID := uint(currentUserID)
	
	log.Printf("安全比较用户ID: 任务用户ID=%v (uint=%v), 当前用户ID=%v (uint=%v)", 
		*taskUserID, taskID, currentUserID, currID)
	
	return taskID == currID
}

// StartDownload 开始下载
func StartDownload(c *gin.Context) {
	var req struct {
		URL string `json:"url" binding:"required"`
	}
	
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "缺少下载链接",
		})
		return
	}
	
	// 从JWT获取用户信息
	user := middleware.GetCurrentUser(c)
	var userID *uint
	if user != nil {
		userID = &user.ID
		log.Printf("创建下载任务: 用户已登录, ID=%d (%T), Email=%s", user.ID, user.ID, user.Email)
		
		// 打印更详细的用户ID信息
		log.Printf("当前用户ID详情: 值=%v, 类型=%T, 地址=%p", user.ID, user.ID, &user.ID)
		
		// 也打印userID指针信息
		log.Printf("用户ID指针: 地址=%p, 指向值=%v, 指向类型=%T", userID, *userID, *userID)
	} else {
		log.Printf("创建下载任务: 匿名用户")
	}
	
	// 打印用户ID信息（调试用）
	if userID == nil {
		log.Printf("用户ID为nil")
	} else {
		log.Printf("用户ID值=%d, 类型=%T, 地址=%p", *userID, userID, userID)
	}
	
	// 如果用户已登录，检查并发下载限制
	if user != nil {
		// 获取用户已存在的任务数量
		var count int64
		db.DB.Model(&db.DownloadTask{}).Where("user_id = ? AND status = ?", userID, "下载中").Count(&count)
		log.Printf("当前用户正在下载的任务数: %d", count)
		
		// 获取系统设置的并发下载限制
		var maxDownloads string
		var setting db.Setting
		if err := db.DB.Where("setting_key = ?", "max_concurrent_downloads").First(&setting).Error; err == nil {
			maxDownloads = setting.SettingValue
		} else {
			maxDownloads = "5" // 默认值
		}
		
		// 转换为整数
		max, err := strconv.Atoi(maxDownloads)
		if err != nil {
			max = 5
		}
		log.Printf("系统设置的最大并发下载数: %d", max)
		
		// 检查是否超出限制
		if count >= int64(max) {
			c.JSON(http.StatusTooManyRequests, gin.H{
				"error": fmt.Sprintf("您当前已有 %d 个正在下载的任务，请等待完成后再下载", count),
			})
			return
		}
	}
	
	// 开始下载任务
	taskID, filename, err := download.StartDownload(req.URL, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": err.Error(),
		})
		return
	}
	
	log.Printf("成功创建下载任务: ID=%s, 文件名=%s", taskID, filename)
	
	// 检查任务是否成功创建并关联了用户ID
	var createdTask db.DownloadTask
	if err := db.DB.Where("id = ?", taskID).First(&createdTask).Error; err == nil {
		if createdTask.UserID == nil {
			log.Printf("警告: 创建的任务未关联用户ID，任务ID=%s", taskID)
		} else {
			log.Printf("任务已成功关联用户: 任务ID=%s, 用户ID=%d", taskID, *createdTask.UserID)
		}
	} else {
		log.Printf("警告: 无法查询创建的任务: %v", err)
	}
	
	// 修改返回结构，同时包含id和taskId两个字段以兼容前端
	c.JSON(http.StatusOK, gin.H{
		"id":       taskID,
		"taskId":   taskID,  // 添加taskId字段供前端使用
		"filename": filename,
		"status":   "下载中",
	})
}

// GetProgress 获取下载进度
func GetProgress(c *gin.Context) {
	taskID := c.Param("taskId")
	if taskID == "" || taskID == "undefined" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "任务ID不能为空或undefined",
			"status": "not_found",
		})
		return
	}
	
	// 获取当前用户
	user := middleware.GetCurrentUser(c)
	
	// 查找任务记录
	var task db.DownloadTask
	query := db.DB.Where("id = ?", taskID)
	
	// 权限检查：只允许用户查看自己任务的进度
	if user != nil {
		log.Printf("登录用户查询进度: 用户ID=%d, Email=%s, 任务ID=%s", user.ID, user.Email, taskID)
		// 只允许查看自己的任务进度，不允许查看匿名任务
		query = query.Where("user_id = ?", user.ID)
	} else {
		log.Printf("匿名用户查询进度: 任务ID=%s", taskID)
		// 匿名用户只能查看匿名任务进度
		query = query.Where("user_id IS NULL")
	}
	
	// 执行查询
	if err := query.First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("任务不存在或无权限查看: ID=%s, 用户=%v, 错误=%v", taskID, user, err)
			c.JSON(http.StatusOK, gin.H{
				"status": "not_found",
				"error": "任务不存在或您无权限查看",
				"percent": 0,
				"speed": 0,
			})
		} else {
			log.Printf("查询任务失败: %v", err)
			c.JSON(http.StatusOK, gin.H{
				"status": "error",
				"error": "查询失败",
				"percent": 0,
				"speed": 0,
			})
		}
		return
	}
	
	// 额外的安全检查
	if user != nil {
		if task.UserID == nil {
			log.Printf("错误：登录用户试图查看匿名任务进度: ID=%s", task.ID)
			c.JSON(http.StatusOK, gin.H{
				"status": "forbidden",
				"error": "您只能查看自己的下载任务进度",
				"percent": 0,
				"speed": 0,
			})
			return
		}
		if *task.UserID != user.ID {
			log.Printf("错误：用户试图查看其他用户的任务进度: ID=%s, 任务用户ID=%d, 当前用户ID=%d", 
				task.ID, *task.UserID, user.ID)
			c.JSON(http.StatusOK, gin.H{
				"status": "forbidden",
				"error": "您只能查看自己的下载任务进度",
				"percent": 0,
				"speed": 0,
			})
			return
		}
	} else {
		if task.UserID != nil {
			log.Printf("错误：匿名用户试图查看用户任务进度: ID=%s, 用户ID=%d", task.ID, *task.UserID)
			c.JSON(http.StatusOK, gin.H{
				"status": "forbidden",
				"error": "您只能查看匿名下载任务进度",
				"percent": 0,
				"speed": 0,
			})
			return
		}
	}
	
	log.Printf("找到任务: ID=%s, 文件名=%s, 用户ID=%v, 状态=%s", task.ID, task.Filename, task.UserID, task.Status)
	
	// 如果任务已被取消，直接返回取消状态
	if task.Status == "已取消" {
		log.Printf("任务已被取消: taskID=%s", taskID)
		c.JSON(http.StatusOK, gin.H{
			"status": "cancelled",
			"percent": 0,
			"speed": 0,
			"error": "任务已被取消",
		})
		return
	}
	
	// 尝试获取任务进度
	progress, err := download.GetTaskProgress(taskID)
	if err != nil {
		log.Printf("获取任务进度失败: taskID=%s, error=%v", taskID, err)
		// 即使获取进度失败，仍返回一个有效的JSON响应
		c.JSON(http.StatusOK, gin.H{
			"status": "error",
			"error": "无法获取进度信息",
			"percent": 0,
			"speed": 0,
		})
		return
	}
	
	// 确保进度对象有所有必要字段
	if progress.Status == "" {
		progress.Status = "downloading"
	}
	
	if user != nil {
		log.Printf("用户 %s 获取进度成功: taskID=%s, status=%s, percent=%d", 
			user.Email, taskID, progress.Status, progress.Percent)
	} else {
		log.Printf("匿名用户获取进度成功: taskID=%s, status=%s, percent=%d", 
			taskID, progress.Status, progress.Percent)
	}
	
	c.JSON(http.StatusOK, progress)
}

// CancelDownload 取消下载
func CancelDownload(c *gin.Context) {
	taskID := c.Param("taskId")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "任务ID不能为空",
		})
		return
	}
	
	// 获取当前用户
	user := middleware.GetCurrentUser(c)
	
	// 查找任务记录
	var task db.DownloadTask
	query := db.DB.Where("id = ?", taskID)
	
	// 权限检查：只允许用户取消自己的任务
	if user != nil {
		log.Printf("登录用户取消任务: 用户ID=%d, Email=%s, 任务ID=%s", user.ID, user.Email, taskID)
		// 只允许取消自己的任务，不允许取消匿名任务
		query = query.Where("user_id = ?", user.ID)
	} else {
		log.Printf("匿名用户取消任务: 任务ID=%s", taskID)
		// 匿名用户只能取消匿名任务
		query = query.Where("user_id IS NULL")
	}
	
	// 执行查询
	if err := query.First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("任务不存在或无权限取消: ID=%s, 用户=%v, 错误=%v", taskID, user, err)
			c.JSON(http.StatusNotFound, gin.H{
				"error": "任务不存在或您无权限取消",
			})
		} else {
			log.Printf("查询任务失败: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "查询失败",
			})
		}
		return
	}
	
	// 额外的安全检查
	if user != nil {
		if task.UserID == nil {
			log.Printf("错误：登录用户试图取消匿名任务: ID=%s", task.ID)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "您只能取消自己的下载任务",
			})
			return
		}
		if *task.UserID != user.ID {
			log.Printf("错误：用户试图取消其他用户的任务: ID=%s, 任务用户ID=%d, 当前用户ID=%d", 
				task.ID, *task.UserID, user.ID)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "您只能取消自己的下载任务",
			})
			return
		}
	} else {
		if task.UserID != nil {
			log.Printf("错误：匿名用户试图取消用户任务: ID=%s, 用户ID=%d", task.ID, *task.UserID)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "您只能取消匿名下载任务",
			})
			return
		}
	}
	
	log.Printf("找到任务: ID=%s, 文件名=%s, 用户ID=%v", task.ID, task.Filename, task.UserID)
	
	// 1. 尝试取消下载任务
	cancelErr := download.CancelDownload(taskID)
	if cancelErr != nil {
		log.Printf("取消下载任务失败: %v, 继续尝试更新记录状态", cancelErr)
		// 即使取消失败，我们仍然尝试更新记录
	} else {
		log.Printf("已取消下载任务: ID=%s", taskID)
	}
	
	// 2. 删除临时文件
	if task.FilePath != "" {
		// 删除可能存在的临时文件
		tmpPath := task.FilePath + ".tmp"
		if _, err := os.Stat(tmpPath); err == nil {
			if err := os.Remove(tmpPath); err != nil {
				log.Printf("删除临时文件失败: %v", err)
			} else {
				log.Printf("删除临时文件成功: %s", tmpPath)
			}
		}
		
		// 删除可能存在的部分下载文件
		partPath := task.FilePath + ".part"
		if _, err := os.Stat(partPath); err == nil {
			if err := os.Remove(partPath); err != nil {
				log.Printf("删除部分下载文件失败: %v", err)
			} else {
				log.Printf("删除部分下载文件成功: %s", partPath)
			}
		}
		
		// 删除其他可能的临时文件格式
		downloadingPath := task.FilePath + ".downloading"
		if _, err := os.Stat(downloadingPath); err == nil {
			if err := os.Remove(downloadingPath); err != nil {
				log.Printf("删除downloading文件失败: %v", err)
			} else {
				log.Printf("删除downloading文件成功: %s", downloadingPath)
			}
		}
	}
	
	// 3. 记录清理日志
	cleanupLog := db.CleanupLog{
		FilePath: task.FilePath,
		FileSize: task.FileSize,
		TaskID:   task.ID,
		Reason:   "取消下载",
	}
	
	if err := db.DB.Create(&cleanupLog).Error; err != nil {
		log.Printf("创建清理日志失败: %v", err)
	}
	
	// 4. 更新记录状态为"已取消"
	if err := db.DB.Model(&task).Update("status", "已取消").Error; err != nil {
		log.Printf("更新记录状态失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "无法更新记录状态",
		})
		return
	}
	
	if user != nil {
		log.Printf("用户 %s 成功取消任务: ID=%s", user.Email, taskID)
	} else {
		log.Printf("匿名用户成功取消任务: ID=%s", taskID)
	}
	
	c.JSON(http.StatusOK, gin.H{
		"message": "任务已取消",
		"taskId":  taskID,
	})
}

// GetHistory 获取下载历史
func GetHistory(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	
	var downloadTasks []db.DownloadTask
	var err error
	
	// 添加基础查询条件：不显示已取消的记录
	baseQuery := db.DB.Where("status != ?", "已取消")
	
	if user != nil {
		// 已登录用户：只获取用户特定的历史记录
		log.Printf("GetHistory: 查询用户特定记录 - 用户ID=%d, Email=%s", user.ID, user.Email)
		err = baseQuery.Where("user_id = ?", user.ID).Order("created_at desc").Find(&downloadTasks).Error
		log.Printf("获取用户历史记录: 用户=%s, 记录数=%d", user.Email, len(downloadTasks))
		
		// 验证查询结果：确保所有记录都属于当前用户
		for i, task := range downloadTasks {
			if task.UserID == nil {
				log.Printf("警告：用户记录中发现匿名记录 [%d]: ID=%s", i, task.ID)
			} else if *task.UserID != user.ID {
				log.Printf("警告：用户记录中发现其他用户记录 [%d]: ID=%s, 记录用户ID=%d, 当前用户ID=%d", 
					i, task.ID, *task.UserID, user.ID)
			}
		}
	} else {
		// 未登录用户：只获取匿名历史记录
		log.Printf("GetHistory: 查询匿名记录 - 只查询user_id为NULL的记录")
		err = baseQuery.Where("user_id IS NULL").Order("created_at desc").Find(&downloadTasks).Error
		log.Printf("获取匿名历史记录: 记录数=%d", len(downloadTasks))
		
		// 验证查询结果：确保所有记录都是匿名的
		for i, task := range downloadTasks {
			if task.UserID != nil {
				log.Printf("警告：匿名记录中发现用户记录 [%d]: ID=%s, 用户ID=%d", i, task.ID, *task.UserID)
			}
		}
	}
	
	if err != nil {
		log.Printf("获取历史记录失败: %v", err)
		c.JSON(http.StatusOK, gin.H{
			"error": "获取历史记录失败: " + err.Error(),
			"records": []interface{}{},
		})
		return
	}
	
	// 如果没有记录，返回空数组
	if len(downloadTasks) == 0 {
		if user != nil {
			log.Printf("用户 %s 没有下载记录", user.Email)
		} else {
			log.Printf("没有匿名下载记录")
		}
		c.JSON(http.StatusOK, []interface{}{})
		return
	}
	
	// 过滤那些不在磁盘上的文件，并转换为前端期望的格式
	var historyItems []gin.H
	for _, task := range downloadTasks {
		// 额外的安全检查：确保记录属于正确的用户
		if user != nil {
			if task.UserID == nil || *task.UserID != user.ID {
				log.Printf("跳过不属于当前用户的记录: ID=%s, 记录用户ID=%v, 当前用户ID=%d", 
					task.ID, task.UserID, user.ID)
				continue
			}
		} else {
			if task.UserID != nil {
				log.Printf("跳过用户记录: ID=%s, 用户ID=%d", task.ID, *task.UserID)
				continue
			}
		}
		
		if task.Status == "已完成" {
			// 检查文件是否存在
			if _, err := os.Stat(task.FilePath); err != nil {
				// 文件不存在，记录日志但仍然显示记录
				log.Printf("历史记录文件不存在: ID=%s, 路径=%s, 错误=%v", 
					task.ID, task.FilePath, err)
			}
		}
		
		// 状态映射：数据库状态(中文) -> 前端状态(英文)
		status := "downloading"
		switch task.Status {
		case "已完成":
			status = "completed"
		case "下载失败":
			status = "failed"
		case "已取消":
			status = "cancelled"
		default:
			status = "downloading"
		}
		
		// 计算文件大小（MB）
		fileSizeMB := float64(task.FileSize) / 1024 / 1024
		
		// 创建符合前端期望的记录格式
		historyItem := gin.H{
			"id":        task.ID,
			"url":       task.URL,
			"filename":  task.Filename,
			"size":      fmt.Sprintf("%.2f", fileSizeMB), // 文件大小，MB，保留2位小数
			"status":    status,
			"timestamp": task.CreatedAt.Format(time.RFC3339),
		}
		
		historyItems = append(historyItems, historyItem)
	}
	
	if user != nil {
		log.Printf("成功处理用户历史记录, 用户=%s, 返回 %d 条记录", user.Email, len(historyItems))
	} else {
		log.Printf("成功处理匿名历史记录, 返回 %d 条记录", len(historyItems))
	}
	c.JSON(http.StatusOK, historyItems)
}

// DeleteHistory 删除下载历史
func DeleteHistory(c *gin.Context) {
	id := c.Param("id")
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "记录ID不能为空",
		})
		return
	}
	
	log.Printf("开始删除记录: ID=%s", id)
	
	// 获取当前用户
	user := middleware.GetCurrentUser(c)
	
	// 查找记录
	var task db.DownloadTask
	query := db.DB.Where("id = ?", id)
	
	// 严格的权限检查：只允许用户删除自己的记录
	if user != nil {
		log.Printf("登录用户删除记录: 用户ID=%d, Email=%s", user.ID, user.Email)
		// 只允许删除自己的记录，不允许删除匿名记录
		query = query.Where("user_id = ?", user.ID)
	} else {
		log.Printf("匿名用户删除记录")
		// 匿名用户只能删除匿名记录
		query = query.Where("user_id IS NULL")
	}
	
	// 执行查询
	if err := query.First(&task).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			log.Printf("记录不存在或无权限删除: ID=%s, 用户=%v, 错误=%v", id, user, err)
			c.JSON(http.StatusNotFound, gin.H{
				"error": "记录不存在或您无权限删除",
			})
		} else {
			log.Printf("查询记录失败: %v", err)
			c.JSON(http.StatusInternalServerError, gin.H{
				"error": "查询失败",
			})
		}
		return
	}
	
	// 额外的安全检查
	if user != nil {
		if task.UserID == nil {
			log.Printf("错误：登录用户试图删除匿名记录: ID=%s", task.ID)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "您只能删除自己的下载记录",
			})
			return
		}
		if *task.UserID != user.ID {
			log.Printf("错误：用户试图删除其他用户的记录: ID=%s, 记录用户ID=%d, 当前用户ID=%d", 
				task.ID, *task.UserID, user.ID)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "您只能删除自己的下载记录",
			})
			return
		}
	} else {
		if task.UserID != nil {
			log.Printf("错误：匿名用户试图删除用户记录: ID=%s, 用户ID=%d", task.ID, *task.UserID)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "您只能删除匿名下载记录",
			})
			return
		}
	}
	
	log.Printf("找到记录: ID=%s, 文件名=%s, 用户ID=%v", task.ID, task.Filename, task.UserID)
	
	// 1. 先删除文件
	var fileDeleted bool
	if task.FilePath != "" {
		if _, err := os.Stat(task.FilePath); err == nil {
			if err := os.Remove(task.FilePath); err != nil {
				log.Printf("删除文件失败: %v, 仍将删除记录", err)
			} else {
				log.Printf("成功删除文件: %s", task.FilePath)
				fileDeleted = true
			}
		} else {
			log.Printf("文件不存在: %s", task.FilePath)
		}
	}
	
	// 2. 记录清理日志
	cleanupLog := db.CleanupLog{
		FilePath: task.FilePath,
		FileSize: task.FileSize,
		TaskID:   task.ID,
		Reason:   "用户删除",
	}
	
	if err := db.DB.Create(&cleanupLog).Error; err != nil {
		log.Printf("创建清理日志失败: %v, 继续删除记录", err)
	}
	
	// 3. 删除记录
	if err := db.DB.Delete(&task).Error; err != nil {
		log.Printf("删除记录失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "无法删除记录",
		})
		return
	}
	
	// 构建响应
	response := gin.H{
		"message": "删除成功",
		"deleted": true,
		"id":      task.ID,
	}
	
	if fileDeleted {
		response["fileDeleted"] = true
		response["filePath"] = task.FilePath
	}
	
	if user != nil {
		log.Printf("用户 %s 成功删除记录: ID=%s", user.Email, id)
	} else {
		log.Printf("匿名用户成功删除记录: ID=%s", id)
	}
	c.JSON(http.StatusOK, response)
}

// DownloadFile 下载文件到客户端
func DownloadFile(c *gin.Context) {
	filename := c.Param("filename")
	if filename == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "文件名不能为空",
		})
		return
	}
	
	// 获取当前用户
	user := middleware.GetCurrentUser(c)
	
	// 构建文件完整路径
	var filePath string
	if user != nil {
		// 已登录用户：先检查用户目录
		userDir := filepath.Join("data", "users", user.Username)
		filePath = filepath.Join(userDir, filename)
		
		// 如果用户目录中不存在，检查公共目录
		if _, err := os.Stat(filePath); os.IsNotExist(err) {
			filePath = filepath.Join("downloads", filename)
		}
	} else {
		// 匿名用户：只能访问公共目录
		filePath = filepath.Join("downloads", filename)
	}
	
	// 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "文件不存在或已被删除",
		})
		return
	}
	
	// 权限检查
	if user != nil {
		// 已登录用户：检查文件是否属于该用户或是匿名文件
		var task db.DownloadTask
		result := db.DB.Where("file_path = ? AND user_id = ?", filePath, user.ID).First(&task)
		if result.Error != nil {
			// 不是用户文件，检查是否是匿名文件
			var publicTask db.DownloadTask
			publicResult := db.DB.Where("file_path = ? AND user_id IS NULL", filePath).First(&publicTask)
			if publicResult.Error != nil {
				log.Printf("用户 %s 试图下载无权限文件: %s", user.Email, filePath)
				c.JSON(http.StatusForbidden, gin.H{
					"error": "您没有权限下载此文件",
				})
				return
			}
			log.Printf("用户 %s 下载匿名文件: %s", user.Email, filePath)
		} else {
			log.Printf("用户 %s 下载自己的文件: %s", user.Email, filePath)
		}
	} else {
		// 匿名用户：只能下载匿名文件
		var task db.DownloadTask
		result := db.DB.Where("file_path = ? AND user_id IS NULL", filePath).First(&task)
		if result.Error != nil {
			log.Printf("匿名用户试图下载用户文件: %s", filePath)
			c.JSON(http.StatusForbidden, gin.H{
				"error": "您没有权限下载此文件",
			})
			return
		}
		log.Printf("匿名用户下载文件: %s", filePath)
	}
	
	// 提供文件下载
	c.FileAttachment(filePath, filename)
} 