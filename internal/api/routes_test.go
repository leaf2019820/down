package api

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/downloader/internal/config"
	"github.com/gin-gonic/gin"
)

func chdirProjectRoot(t *testing.T) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..")
	old, err := os.Getwd()
	if err != nil {
		t.Fatalf("获取工作目录失败: %v", err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatalf("切换目录失败: %v", err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

// buildRouter 构建路由（不启动监听）
func buildRouter(t *testing.T) *gin.Engine {
	t.Helper()
	chdirProjectRoot(t)
	gin.SetMode(gin.TestMode)

	cfg := &config.Config{}
	cfg.Security.RateLimitPerMinute = 0

	router := gin.New()
	SetupRoutes(router, cfg)
	return router
}

// 关键路由必须全部注册
func TestRoutesRegistered(t *testing.T) {
	router := buildRouter(t)

	required := []struct{ method, path string }{
		{"GET", "/api/health"},
		{"POST", "/api/auth/login"},
		{"POST", "/api/auth/register"},
		{"POST", "/api/download"},
		{"GET", "/api/history"},
		{"GET", "/api/events"},
		{"POST", "/api/tasks/:taskId/pause"},
		{"POST", "/api/tasks/:taskId/resume"},
		{"POST", "/api/tasks/:taskId/retry"},
		{"GET", "/api/files/:id/preview"},
		{"GET", "/api/files/:id/download"},
		{"POST", "/api/shares"},
		{"GET", "/api/shares/public/:token"},
		{"GET", "/api/scheduled"},
		{"GET", "/api/admin/overview"},
		{"PUT", "/api/admin/settings"},
		{"GET", "/api/admin/users"},
		{"GET", "/api/keys"},
		{"PROPFIND", "/dav/*path"},

		// 验证码与账号
		{"POST", "/api/auth/send-code"},
		{"POST", "/api/auth/reset-password"},
		{"POST", "/api/auth/change-password"},
		{"POST", "/api/auth/change-email"},
		{"GET", "/api/auth/config"},

		// 文件与回收站
		{"GET", "/api/files"},
		{"GET", "/api/files/:id/thumbnail"},
		{"GET", "/api/trash"},
		{"POST", "/api/trash/delete"},
		{"POST", "/api/trash/restore"},
		{"DELETE", "/api/trash"},

		// 团队
		{"GET", "/api/teams"},
		{"POST", "/api/teams"},
		{"GET", "/api/teams/:id/members"},
		{"POST", "/api/teams/:id/members"},
		{"DELETE", "/api/teams/:id/members/:userId"},

		// 统计
		{"GET", "/api/stats/summary"},
		{"GET", "/api/admin/stats/trend"},

		// 插件与磁力
		{"GET", "/api/ext/ping"},
		{"POST", "/api/ext/submit"},
		{"GET", "/api/torrent/info"},

		// 前端页面
		{"GET", "/reset"},
		{"GET", "/account"},
		{"GET", "/trash"},
		{"GET", "/teams"},
		{"GET", "/stats"},
	}

	registered := map[string]bool{}
	for _, r := range router.Routes() {
		registered[r.Method+" "+r.Path] = true
	}

	for _, r := range required {
		key := r.method + " " + r.path
		if !registered[key] {
			t.Errorf("缺少路由: %s", key)
		}
	}
}

// 前端构建产物必须存在（否则页面打不开）
func TestFrontendBuilt(t *testing.T) {
	chdirProjectRoot(t)

	if _, err := os.Stat("./public/index.html"); err != nil {
		t.Fatalf("缺少前端入口 public/index.html，请先执行 pnpm build")
	}

	entries, err := os.ReadDir("./public/assets")
	if err != nil {
		t.Fatalf("缺少前端资源目录: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("前端资源目录为空")
	}

	// index.html 引用的资源必须真实存在
	html, err := os.ReadFile("./public/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range extractRefs(string(html)) {
		local := filepath.Join("public", strings.TrimPrefix(ref, "/"))
		if _, err := os.Stat(local); err != nil {
			t.Errorf("index.html 引用了不存在的资源: %s", ref)
		}
	}
}

func extractRefs(html string) []string {
	var refs []string
	for _, marker := range []string{"src=\"", "href=\""} {
		rest := html
		for {
			idx := strings.Index(rest, marker)
			if idx < 0 {
				break
			}
			rest = rest[idx+len(marker):]
			end := strings.Index(rest, "\"")
			if end < 0 {
				break
			}
			ref := rest[:end]
			if strings.HasPrefix(ref, "/") {
				refs = append(refs, ref)
			}
			rest = rest[end:]
		}
	}
	return refs
}

// 路径穿越清理逻辑
func TestCleanStaticPath(t *testing.T) {
	cases := map[string]string{
		"/../go.mod":     "/go.mod",
		"/assets/app.js": "/assets/app.js",
		"/a/../../etc":   "/etc",
		"/normal":        "/normal",
	}
	for input, want := range cases {
		if got := cleanStaticPath(input); got != want {
			t.Errorf("cleanStaticPath(%q)=%q，期望 %q", input, got, want)
		}
	}
}
