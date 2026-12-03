package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// S3Provider S3 兼容存储（阿里云 OSS / MinIO / AWS S3 / 腾讯云 COS）
// 使用 V4 签名，无需引入额外 SDK，保持二进制体积可控。
type S3Provider struct {
	Endpoint  string // 例如 oss-cn-hangzhou.aliyuncs.com
	Region    string
	Bucket    string
	AccessKey string
	SecretKey string
	UseSSL    bool
	PathStyle bool
	client    *http.Client
}

// NewS3 创建 S3 兼容存储
func NewS3(endpoint, region, bucket, accessKey, secretKey string, useSSL, pathStyle bool) (*S3Provider, error) {
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("S3 配置不完整")
	}
	if region == "" {
		region = "us-east-1"
	}
	return &S3Provider{
		Endpoint:  strings.TrimPrefix(strings.TrimPrefix(endpoint, "https://"), "http://"),
		Region:    region,
		Bucket:    bucket,
		AccessKey: accessKey,
		SecretKey: secretKey,
		UseSSL:    useSSL,
		PathStyle: pathStyle,
		client:    &http.Client{Timeout: 30 * time.Minute},
	}, nil
}

// Name 后端名称
func (p *S3Provider) Name() string { return "s3" }

// host 返回访问主机
func (p *S3Provider) host() string {
	if p.PathStyle {
		return p.Endpoint
	}
	return p.Bucket + "." + p.Endpoint
}

// objectURL 构造对象访问地址
func (p *S3Provider) objectURL(key string) *url.URL {
	scheme := "http"
	if p.UseSSL {
		scheme = "https"
	}
	u := &url.URL{Scheme: scheme, Host: p.host()}
	if p.PathStyle {
		u.Path = "/" + p.Bucket + "/" + strings.TrimPrefix(key, "/")
	} else {
		u.Path = "/" + strings.TrimPrefix(key, "/")
	}
	return u
}

// sign 生成 V4 签名请求
func (p *S3Provider) sign(ctx context.Context, method, key string, body []byte, headers map[string]string, offset, limit int64) (*http.Request, error) {
	u := p.objectURL(key)
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, u.String(), reader)
	if err != nil {
		return nil, err
	}

	payloadHash := hex.EncodeToString(sha256Sum(body))
	req.Header.Set("x-amz-date", amzDate)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	if offset > 0 || limit > 0 {
		if limit > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, offset+limit-1))
		} else {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	// 规范请求
	canonicalHeaders := map[string]string{
		"host":                 u.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	for k, v := range headers {
		canonicalHeaders[strings.ToLower(k)] = v
	}
	headerKeys := make([]string, 0, len(canonicalHeaders))
	for k := range canonicalHeaders {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	var canonicalHeadersStr strings.Builder
	for _, k := range headerKeys {
		canonicalHeadersStr.WriteString(k + ":" + strings.TrimSpace(canonicalHeaders[k]) + "\n")
	}
	signedHeaders := strings.Join(headerKeys, ";")

	canonicalRequest := strings.Join([]string{
		method,
		u.EscapedPath(),
		u.RawQuery,
		canonicalHeadersStr.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := strings.Join([]string{dateStamp, p.Region, "s3", "aws4_request"}, "/")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		hex.EncodeToString(sha256Sum([]byte(canonicalRequest))),
	}, "\n")

	signingKey := p.signingKey(dateStamp)
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		p.AccessKey, credentialScope, signedHeaders, signature,
	))

	return req, nil
}

func (p *S3Provider) signingKey(dateStamp string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+p.SecretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(p.Region))
	kService := hmacSHA256(kRegion, []byte("s3"))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func sha256Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

func hmacSHA256(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(data)
	return h.Sum(nil)
}

// Put 上传对象
func (p *S3Provider) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	headers := map[string]string{"content-type": contentType}
	req, err := p.sign(ctx, http.MethodPut, key, data, headers, 0, 0)
	if err != nil {
		return err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("S3 上传失败: %s %s", resp.Status, string(body))
	}
	return nil
}

// Open 下载对象，支持 Range
func (p *S3Provider) Open(ctx context.Context, key string, offset, limit int64) (io.ReadCloser, error) {
	req, err := p.sign(ctx, http.MethodGet, key, nil, nil, offset, limit)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 300 {
		resp.Body.Close()
		return nil, fmt.Errorf("S3 下载失败: %s", resp.Status)
	}
	return resp.Body, nil
}

// Stat 获取对象信息
func (p *S3Provider) Stat(ctx context.Context, key string) (*Object, error) {
	req, err := p.sign(ctx, http.MethodHead, key, nil, nil, 0, 0)
	if err != nil {
		return nil, err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("S3 查询失败: %s", resp.Status)
	}

	return &Object{
		Key:         key,
		Size:        resp.ContentLength,
		ContentType: resp.Header.Get("Content-Type"),
	}, nil
}

// Delete 删除对象
func (p *S3Provider) Delete(ctx context.Context, key string) error {
	req, err := p.sign(ctx, http.MethodDelete, key, nil, nil, 0, 0)
	if err != nil {
		return err
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("S3 删除失败: %s", resp.Status)
	}
	return nil
}

// Exists 判断对象是否存在
func (p *S3Provider) Exists(ctx context.Context, key string) bool {
	_, err := p.Stat(ctx, key)
	return err == nil
}

// Health 健康检查
func (p *S3Provider) Health(ctx context.Context) error {
	_, err := p.Stat(ctx, ".healthcheck")
	if err == ErrNotFound {
		return nil
	}
	return err
}

var _ Provider = (*S3Provider)(nil)
