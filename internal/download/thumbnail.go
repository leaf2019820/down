package download

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/downloader/internal/storage"
)

// thumbMaxSize 缩略图最长边
const thumbMaxSize = 320

// generateThumbnail 为图片文件生成缩略图，返回存储键；失败或不需要时返回空串。
// 仅使用标准库，避免引入额外图像依赖。
func generateThumbnail(ctx context.Context, srcPath, storageKey string) string {
	ext := strings.ToLower(filepath.Ext(srcPath))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif":
	default:
		return ""
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return ""
	}
	defer f.Close()

	var img image.Image
	switch ext {
	case ".png":
		img, err = png.Decode(f)
	case ".gif":
		img, err = gif.Decode(f)
	default:
		img, err = jpeg.Decode(f)
	}
	if err != nil || img == nil {
		return ""
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return ""
	}
	// 原图本来就小，不必生成缩略图
	if w <= thumbMaxSize && h <= thumbMaxSize {
		return ""
	}

	scale := float64(thumbMaxSize) / float64(w)
	if h > w {
		scale = float64(thumbMaxSize) / float64(h)
	}
	nw, nh := int(float64(w)*scale), int(float64(h)*scale)
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}

	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	// 面积平均采样，标准库实现，效果足够用于列表缩略图
	scaleImage(dst, img, bounds)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 78}); err != nil {
		return ""
	}

	provider := storage.Default().Provider()
	if provider == nil {
		return ""
	}

	thumbKey := strings.TrimSuffix(storageKey, filepath.Ext(storageKey)) + "_thumb.jpg"
	if err := provider.Put(ctx, thumbKey, bytes.NewReader(buf.Bytes()), int64(buf.Len()), "image/jpeg"); err != nil {
		return ""
	}
	return thumbKey
}

// scaleImage 使用最近邻 + 区域采样缩放，避免引入第三方图像库
func scaleImage(dst *image.RGBA, src image.Image, srcBounds image.Rectangle) {
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	sw, sh := srcBounds.Dx(), srcBounds.Dy()
	if dw == 0 || dh == 0 {
		return
	}

	for y := 0; y < dh; y++ {
		sy0 := srcBounds.Min.Y + y*sh/dh
		sy1 := srcBounds.Min.Y + (y+1)*sh/dh
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < dw; x++ {
			sx0 := srcBounds.Min.X + x*sw/dw
			sx1 := srcBounds.Min.X + (x+1)*sw/dw
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}

			var rSum, gSum, bSum, aSum, count uint64
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					r, g, b, a := src.At(sx, sy).RGBA()
					rSum += uint64(r)
					gSum += uint64(g)
					bSum += uint64(b)
					aSum += uint64(a)
					count++
				}
			}
			if count == 0 {
				continue
			}
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(rSum / count >> 8),
				G: uint8(gSum / count >> 8),
				B: uint8(bSum / count >> 8),
				A: uint8(aSum / count >> 8),
			})
		}
	}
}
