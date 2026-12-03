package team

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/middleware"
	"github.com/gin-gonic/gin"
)

// List 我的团队
func List(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var memberships []db.TeamMember
	db.DB.Where("user_id = ?", user.ID).Find(&memberships)

	teamIDs := make([]uint, 0, len(memberships))
	for _, m := range memberships {
		teamIDs = append(teamIDs, m.TeamID)
	}

	var teams []db.Team
	if len(teamIDs) > 0 {
		db.DB.Where("id IN ?", teamIDs).Order("id DESC").Find(&teams)
	}

	roleOf := map[uint]string{}
	for _, m := range memberships {
		roleOf[m.TeamID] = m.Role
	}

	items := make([]gin.H, 0, len(teams))
	for _, t := range teams {
		var memberCount, fileCount int64
		db.DB.Model(&db.TeamMember{}).Where("team_id = ?", t.ID).Count(&memberCount)
		db.DB.Model(&db.File{}).Where("team_id = ? AND deleted_at IS NULL", t.ID).Count(&fileCount)

		items = append(items, gin.H{
			"id":           t.ID,
			"name":         t.Name,
			"description":  t.Description,
			"owner_id":     t.OwnerID,
			"role":         roleOf[t.ID],
			"member_count": memberCount,
			"file_count":   fileCount,
			"created_at":   t.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, items)
}

// Create 创建团队
func Create(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "团队名称不能为空"})
		return
	}

	team := db.Team{
		Name:        strings.TrimSpace(req.Name),
		Description: req.Description,
		OwnerID:     user.ID,
	}

	tx := db.DB.Begin()
	if err := tx.Create(&team).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}
	if err := tx.Create(&db.TeamMember{TeamID: team.ID, UserID: user.ID, Role: "owner"}).Error; err != nil {
		tx.Rollback()
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建失败"})
		return
	}
	tx.Commit()

	c.JSON(http.StatusOK, team)
}

// AddMember 添加成员（仅拥有者）
func AddMember(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	teamID, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不正确"})
		return
	}

	var req struct {
		Email string `json:"email"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Email) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入成员邮箱"})
		return
	}

	var team db.Team
	if err := db.DB.First(&team, teamID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "团队不存在"})
		return
	}
	if team.OwnerID != user.ID && !user.IsAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "只有团队创建者可以添加成员"})
		return
	}

	var target db.User
	if err := db.DB.Where("email = ?", strings.ToLower(strings.TrimSpace(req.Email))).First(&target).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "该邮箱未注册"})
		return
	}

	var existing int64
	db.DB.Model(&db.TeamMember{}).Where("team_id = ? AND user_id = ?", team.ID, target.ID).Count(&existing)
	if existing > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "该用户已在团队中"})
		return
	}

	maxMembers := db.GetSettingInt("max_team_members", 50)
	var count int64
	db.DB.Model(&db.TeamMember{}).Where("team_id = ?", team.ID).Count(&count)
	if count >= int64(maxMembers) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "团队成员已达上限"})
		return
	}

	if err := db.DB.Create(&db.TeamMember{TeamID: team.ID, UserID: target.ID, Role: "member"}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "添加失败"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "已添加成员", "user": target.Username})
}

// RemoveMember 移除成员
func RemoveMember(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	teamID, _ := strconv.ParseUint(c.Param("id"), 10, 32)
	memberID, _ := strconv.ParseUint(c.Param("userId"), 10, 32)

	var team db.Team
	if err := db.DB.First(&team, teamID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "团队不存在"})
		return
	}

	// 拥有者可以移除任何成员，成员可以自己退出
	if team.OwnerID != user.ID && uint(memberID) != user.ID && !user.IsAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "无权操作"})
		return
	}
	if uint(memberID) == team.OwnerID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "不能移除团队创建者"})
		return
	}

	db.DB.Where("team_id = ? AND user_id = ?", team.ID, memberID).Delete(&db.TeamMember{})
	c.JSON(http.StatusOK, gin.H{"message": "已移除"})
}

// Members 成员列表
func Members(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	teamID, _ := strconv.ParseUint(c.Param("id"), 10, 32)

	// 校验成员身份
	var mine int64
	db.DB.Model(&db.TeamMember{}).Where("team_id = ? AND user_id = ?", teamID, user.ID).Count(&mine)
	if mine == 0 && !user.IsAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "你不是该团队成员"})
		return
	}

	var members []db.TeamMember
	db.DB.Where("team_id = ?", teamID).Find(&members)

	userIDs := make([]uint, 0, len(members))
	for _, m := range members {
		userIDs = append(userIDs, m.UserID)
	}

	var users []db.User
	if len(userIDs) > 0 {
		db.DB.Where("id IN ?", userIDs).Find(&users)
	}
	userMap := map[uint]db.User{}
	for _, u := range users {
		userMap[u.ID] = u
	}

	items := make([]gin.H, 0, len(members))
	for _, m := range members {
		u := userMap[m.UserID]
		items = append(items, gin.H{
			"user_id":   m.UserID,
			"username":  u.Username,
			"email":     u.Email,
			"role":      m.Role,
			"joined_at": m.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, items)
}

// Delete 删除团队
func Delete(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "请先登录"})
		return
	}

	teamID, _ := strconv.ParseUint(c.Param("id"), 10, 32)

	var team db.Team
	if err := db.DB.First(&team, teamID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "团队不存在"})
		return
	}
	if team.OwnerID != user.ID && !user.IsAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "只有创建者可以删除团队"})
		return
	}

	db.DB.Delete(&db.Team{}, team.ID)
	db.DB.Where("team_id = ?", team.ID).Delete(&db.TeamMember{})
	// 团队文件夹回到个人空间
	db.DB.Model(&db.File{}).Where("team_id = ?", team.ID).Update("team_id", nil)

	c.JSON(http.StatusOK, gin.H{"message": "团队已删除", "at": time.Now()})
}
