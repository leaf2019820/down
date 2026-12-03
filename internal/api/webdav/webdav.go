package webdav

import (
	"fmt"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/downloader/internal/db"
	"github.com/downloader/internal/middleware"
	"github.com/downloader/internal/storage"
	"github.com/gin-gonic/gin"
)

// Handler 提供只读 WebDAV：可浏览与下载自己的文件
// 客户端可用 http://user:api-key@host/dav/ 直接挂载
func Handler(c *gin.Context) {
	user := middleware.GetCurrentUser(c)
	if user == nil {
		c.Header("WWW-Authenticate", `Basic realm="WebDAV"`)
		c.JSON(http.StatusUnauthorized, gin.H{"error": "需要认证"})
		return
	}

	reqPath := strings.TrimPrefix(c.Param("path"), "/")
	method := c.Request.Method

	switch method {
	case http.MethodOptions:
		c.Header("DAV", "1")
		c.Header("Allow", "OPTIONS, GET, HEAD, PROPFIND")
		c.Status(http.StatusOK)

	case "PROPFIND":
		propfind(c, user, reqPath)

	case http.MethodGet, http.MethodHead:
		davGet(c, user, reqPath)

	default:
		c.Header("Allow", "OPTIONS, GET, HEAD, PROPFIND")
		c.Status(http.StatusMethodNotAllowed)
	}
}

// davGet 下载文件
func davGet(c *gin.Context, user *middleware.CurrentUser, reqPath string) {
	file, err := findFileByName(user, reqPath)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	manager := storage.Default()
	if manager == nil || manager.Provider() == nil {
		c.Status(http.StatusInternalServerError)
		return
	}

	reader, err := manager.Provider().Open(c.Request.Context(), file.StorageKey, 0, 0)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	defer reader.Close()

	c.Header("Content-Type", file.ContentType)
	c.Header("Content-Length", strconv.FormatInt(file.Size, 10))
	c.Header("Content-Disposition", "attachment; filename*=UTF-8''"+escape(file.Filename))
	c.Status(http.StatusOK)
	if c.Request.Method == http.MethodHead {
		return
	}
	http.ServeContent(c.Writer, c.Request, file.Filename, file.CreatedAt, readerAt(reader, file.Size))
}

// propfind 列出目录
func propfind(c *gin.Context, user *middleware.CurrentUser, reqPath string) {
	var files []db.File
	query := db.DB.Model(&db.File{}).Order("filename ASC")
	if user.IsAdmin {
		// 管理员看到全部
	} else {
		query = query.Where("user_id = ?", user.ID)
	}
	query.Find(&files)

	// 目录 = 文件名第一段
	if reqPath == "" || reqPath == "/" {
		dirs := map[string]bool{}
		for _, f := range files {
			dirs[firstSegment(f.Filename)] = true
		}
		names := make([]string, 0, len(dirs))
		for d := range dirs {
			names = append(names, d)
		}
		sort.Strings(names)
		c.Header("Content-Type", "application/xml; charset=utf-8")
		c.Status(http.StatusMultiStatus)
		var sb strings.Builder
		sb.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
		for _, d := range names {
			sb.WriteString(fmt.Sprintf(`<D:response><D:href>/dav/%s</D:href><D:propstat><D:prop><D:resourcetype><D:collection/></D:resourcetype><D:displayname>%s</D:displayname></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response>`, d, d))
		}
		sb.WriteString("</D:multistatus>")
		c.Writer.WriteString(sb.String())
		return
	}

	file, err := findFileByName(user, reqPath)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.Status(http.StatusMultiStatus)
	c.Writer.WriteString(fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:"><D:response><D:href>/dav/%s</D:href><D:propstat><D:prop><D:displayname>%s</D:displayname><D:getcontentlength>%d</D:getcontentlength><D:getcontenttype>%s</D:getcontenttype><D:getlastmodified>%s</D:getlastmodified><D:resourcetype/></D:prop><D:status>HTTP/1.1 200 OK</D:status></D:propstat></D:response></D:multistatus>`,
		file.Filename, file.Filename, file.Size, file.ContentType,
		file.UpdatedAt.Format(time.RFC1123)))
}

func findFileByName(user *middleware.CurrentUser, name string) (*db.File, error) {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	var file db.File
	query := db.DB.Where("filename = ?", name)
	if !user.IsAdmin {
		query = query.Where("user_id = ?", user.ID)
	}
	if err := query.Order("id DESC").First(&file).Error; err != nil {
		return nil, err
	}
	return &file, nil
}

func firstSegment(name string) string {
	if idx := strings.IndexAny(name, "-_."); idx > 0 {
		return name[:idx]
	}
	return name
}

func escape(name string) string {
	var b strings.Builder
	for _, c := range []byte(name) {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c), 16)))
		}
	}
	return b.String()
}

// readerAt 把顺序读取包装成 io.ReadSeeker（WebDAV 只做整体下载）
type readSeeker struct {
	r      interface{ Read([]byte) (int, error) }
	size   int64
	offset int64
}

func (r *readSeeker) Read(p []byte) (int, error) { return r.r.Read(p) }
func (r *readSeeker) Seek(offset int64, whence int) (int64, error) {
	if whence == 0 {
		r.offset = offset
	}
	return r.offset, nil
}

func readerAt(r interface{ Read([]byte) (int, error) }, size int64) *readSeeker {
	return &readSeeker{r: r, size: size}
}
