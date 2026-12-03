package safeurl

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var (
	// ErrInvalidScheme 仅允许 http/https
	ErrInvalidScheme = errors.New("仅支持 http/https 协议的下载地址")
	// ErrMissingHost 地址缺少主机
	ErrMissingHost = errors.New("下载地址缺少主机名")
	// ErrPrivateAddress 目标地址位于内网/保留网段
	ErrPrivateAddress = errors.New("不允许访问内网或保留地址")
	// ErrHostNotAllowed ALLOWED_HOSTS 白名单限制
	ErrHostNotAllowed = errors.New("该域名不在允许下载的范围内")
)

// Policy URL 访问策略
type Policy struct {
	// AllowPrivateAddress 是否允许访问内网地址（默认关闭，防 SSRF）
	AllowPrivateAddress bool
	// AllowedHosts 为空表示不限制；支持 example.com 与其子域
	AllowedHosts []string
	// Timeout 单个请求超时
	Timeout time.Duration
	// MaxRedirects 最大重定向次数
	MaxRedirects int
}

// 需要拦截的网段（SSRF 防护）
var blockedCIDRs = mustParseCIDRs([]string{
	"0.0.0.0/8",
	"10.0.0.0/8",
	"100.64.0.0/10",
	"127.0.0.0/8",
	"169.254.0.0/16", // 云厂商元数据服务
	"172.16.0.0/12",
	"192.0.0.0/24",
	"192.168.0.0/16",
	"198.18.0.0/15",
	"224.0.0.0/4",
	"240.0.0.0/4",
	"::1/128",
	"fc00::/7",
	"fe80::/10",
	"ff00::/8",
})

func mustParseCIDRs(list []string) []*net.IPNet {
	nets := make([]*net.IPNet, 0, len(list))
	for _, item := range list {
		if _, network, err := net.ParseCIDR(item); err == nil {
			nets = append(nets, network)
		}
	}
	return nets
}

// IsPrivateIP 判断 IP 是否为内网/保留地址
func IsPrivateIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return true
	}
	for _, network := range blockedCIDRs {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// Normalize 校验并规范化用户输入的 URL
func Normalize(raw string, policy Policy) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, fmt.Errorf("下载地址不能为空")
	}
	if len(raw) > 4096 {
		return nil, fmt.Errorf("下载地址过长")
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("下载地址格式不正确")
	}

	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, ErrInvalidScheme
	}
	if parsed.Host == "" {
		return nil, ErrMissingHost
	}

	host := parsed.Hostname()
	if host == "" || strings.EqualFold(host, "localhost") {
		return nil, ErrPrivateAddress
	}

	if !hostAllowed(host, policy.AllowedHosts) {
		return nil, fmt.Errorf("%w: %s", ErrHostNotAllowed, host)
	}

	// 如果直接写了 IP，先做地址校验
	if ip := net.ParseIP(host); ip != nil && !policy.AllowPrivateAddress && IsPrivateIP(ip) {
		return nil, ErrPrivateAddress
	}

	return parsed, nil
}

// hostAllowed 校验域名白名单
func hostAllowed(host string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for _, item := range allowed {
		item = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(item, ".")))
		if item == "" {
			continue
		}
		if host == item || strings.HasSuffix(host, "."+item) {
			return true
		}
	}
	return false
}

// NewHTTPClient 构造带 SSRF 防护的 HTTP 客户端：
// 在 DNS 解析结果上做内网过滤，并限制重定向次数与目标地址。
func NewHTTPClient(policy Policy) *http.Client {
	timeout := policy.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Minute
	}
	maxRedirects := policy.MaxRedirects
	if maxRedirects <= 0 {
		maxRedirects = 5
	}

	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(network, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return fmt.Errorf("无法解析目标地址: %s", host)
			}
			if !policy.AllowPrivateAddress && IsPrivateIP(ip) {
				return fmt.Errorf("%w: %s", ErrPrivateAddress, ip.String())
			}
			return nil
		},
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   8,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 10 * time.Second,
		ForceAttemptHTTP2:     true,
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("重定向次数过多")
			}
			target := req.URL
			if target.Scheme != "http" && target.Scheme != "https" {
				return ErrInvalidScheme
			}
			if !hostAllowed(target.Hostname(), policy.AllowedHosts) {
				return fmt.Errorf("%w: %s", ErrHostNotAllowed, target.Hostname())
			}
			if ip := net.ParseIP(target.Hostname()); ip != nil && !policy.AllowPrivateAddress && IsPrivateIP(ip) {
				return ErrPrivateAddress
			}
			// 重定向时丢弃敏感请求头
			req.Header.Del("Authorization")
			req.Header.Del("Cookie")
			return nil
		},
	}
}

// ContextWithTimeout 便捷封装
func ContextWithTimeout(parent context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		d = 30 * time.Minute
	}
	return context.WithTimeout(parent, d)
}
