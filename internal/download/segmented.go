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
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 分片下载参数
const (
	// segmentMinSize 小于该值不值得分片
	segmentMinSize = 4 * 1024 * 1024
	// segmentMaxCount 最大分片数
	segmentMaxCount = 8
	// segmentDefaultCount 默认分片数
	segmentDefaultCount = 4
)

// segment 一个分片区间
type segment struct {
	index      int
	start, end int64 // 闭区间
	done       int64
}

// supportsRange 探测服务器是否支持 Range
func supportsRange(ctx context.Context, client *http.Client, rawURL string) (int64, bool) {
	// 用 GET + Range: bytes=0-0 探测：
	// 很多镜像站对 HEAD 返回 302 或不返回 Accept-Ranges，
	// 只有真正发 Range 请求才能确认是否支持分片。
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; downloader)")
	req.Header.Set("Range", "bytes=0-0")
	req.Header.Set("Accept-Encoding", "identity") // 避免压缩导致长度不准

	resp, err := client.Do(req)
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()
	// 只读 1 字节即关闭
	io.CopyN(io.Discard, resp.Body, 1)

	switch resp.StatusCode {
	case http.StatusPartialContent:
		// 支持 Range，从 Content-Range 解析总长度：bytes 0-0/12345
		total := parseContentRangeTotal(resp.Header.Get("Content-Range"))
		if total > 0 {
			return total, true
		}
		return 0, false
	case http.StatusOK:
		// 不支持 Range，但能拿到长度时仍可单连接下载
		return 0, false
	default:
		return 0, false
	}
}

// parseContentRangeTotal 从 "bytes 0-0/12345" 解析总长度
func parseContentRangeTotal(header string) int64 {
	if header == "" {
		return 0
	}
	idx := strings.LastIndex(header, "/")
	if idx < 0 || idx >= len(header)-1 {
		return 0
	}
	total, err := strconv.ParseInt(strings.TrimSpace(header[idx+1:]), 10, 64)
	if err != nil || total <= 0 {
		return 0
	}
	return total
}

// fetchSegmented 多连接分片下载到 tmpPath，返回总字节数与 sha256
func (task *DownloadTask) fetchSegmented(ctx context.Context, client *http.Client, total int64, segmentCount int) (string, error) {
	if segmentCount <= 0 {
		segmentCount = segmentDefaultCount
	}
	if segmentCount > segmentMaxCount {
		segmentCount = segmentMaxCount
	}

	// 分段
	chunk := total / int64(segmentCount)
	segments := make([]segment, 0, segmentCount)
	for i := 0; i < segmentCount; i++ {
		start := int64(i) * chunk
		end := start + chunk - 1
		if i == segmentCount-1 {
			end = total - 1
		}
		segments = append(segments, segment{index: i, start: start, end: end})
	}

	// 预分配文件，避免并发写时反复扩容
	file, err := os.OpenFile(task.tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	if err := file.Truncate(total); err != nil {
		file.Close()
		return "", fmt.Errorf("预分配文件失败: %w", err)
	}
	file.Close()

	var (
		mu       sync.Mutex
		firstErr error
		wg       sync.WaitGroup
	)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	for i := range segments {
		wg.Add(1)
		go func(seg *segment) {
			defer wg.Done()

			if err := task.downloadSegment(ctx, client, seg); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				cancel()
				return
			}

		}(&segments[i])
	}

	// 实时进度：每秒汇总各分片写入量，避免大文件长时间显示 0%
	progressDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		lastBytes := int64(0)
		lastTime := time.Now()

		for {
			select {
			case <-progressDone:
				return
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				var curr int64
				for i := range segments {
					curr += atomic.LoadInt64(&segments[i].done)
				}

				elapsed := now.Sub(lastTime).Seconds()
				speed := 0.0
				if elapsed > 0 {
					speed = float64(curr-lastBytes) / 1024 / 1024 / elapsed
				}
				lastBytes = curr
				lastTime = now

				percent := int(float64(curr) / float64(total) * 100)
				if percent > 99 {
					percent = 99
				}
				task.publish(ProgressInfo{
					Percent:   percent,
					Speed:     round2(speed),
					Total:     total,
					Loaded:    curr,
					Status:    "downloading",
					Resumable: true,
					TaskID:    task.ID,
				})
			}
		}
	}()

	wg.Wait()
	close(progressDone)

	if firstErr != nil {
		return "", firstErr
	}

	// 计算整体 sha256
	sum, err := hashFile(task.tmpPath)
	if err != nil {
		return "", err
	}
	return sum, nil
}

// downloadSegment 下载单个分片
func (task *DownloadTask) downloadSegment(ctx context.Context, client *http.Client, seg *segment) (err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, task.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; downloader)")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", seg.start, seg.end))

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("分片请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusPartialContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("分片下载失败: HTTP %s", resp.Status)
	}

	file, err := os.OpenFile(task.tmpPath, os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer file.Close()

	if _, err := file.Seek(seg.start, io.SeekStart); err != nil {
		return err
	}

	buf := make([]byte, 128*1024)
	var segWritten int64

	for {
		select {
		case <-task.cancelChan:
			return ErrCancelled
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			globalLimiter.wait(n)
			if _, err := file.Write(buf[:n]); err != nil {
				return fmt.Errorf("写入分片失败: %w", err)
			}
			segWritten += int64(n)
			atomic.StoreInt64(&seg.done, segWritten)
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return fmt.Errorf("读取分片失败: %w", readErr)
		}
	}

	if segWritten != seg.end-seg.start+1 {
		log.Printf("[%s] 分片 %d 长度不符: 期望 %d 实际 %d",
			task.ID, seg.index, seg.end-seg.start+1, segWritten)
	}
	return nil
}

// newSHA256 返回 sha256 哈希器
func newSHA256() hash.Hash { return sha256.New() }

// hexSum 返回十六进制摘要
func hexSum(h hash.Hash) string { return hex.EncodeToString(h.Sum(nil)) }

// hashFile 计算文件 sha256
func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := newSHA256()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hexSum(h), nil
}
