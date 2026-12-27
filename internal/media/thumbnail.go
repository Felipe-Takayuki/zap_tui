package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"zap_tui/internal/db"
)

const maxThumbCacheEntries = 512

var (
	thumbCacheMu sync.RWMutex
	thumbCache   = make(map[string][]string)
)

// ClearThumbnailCache remove do cache em memória as entradas de uma mensagem (ou tudo se msgID == "").
func ClearThumbnailCache(msgID string) {
	thumbCacheMu.Lock()
	defer thumbCacheMu.Unlock()

	if msgID == "" {
		thumbCache = make(map[string][]string)
		return
	}
	prefix := msgID + "|"
	for k := range thumbCache {
		if strings.HasPrefix(k, prefix) {
			delete(thumbCache, k)
		}
	}
}

// DecodeImageBytes decodifica bytes de imagem (JPEG, PNG, GIF ou WebP inclusive animado).
func DecodeImageBytes(data []byte) (image.Image, error) {
	if len(data) == 0 {
		return nil, errors.New("dados de imagem vazios")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err == nil {
		return img, nil
	}
	if isRIFFWebP(data) {
		return DecodeWebPFirstFrame(data)
	}
	return nil, err
}

// GenerateThumbnailPNG gera uma miniatura PNG de até 96x96 a partir dos bytes ou de um frame do vídeo via ffmpeg.
func GenerateThumbnailPNG(data []byte, mediaType, localPath string) []byte {
	img, err := DecodeImageBytes(data)
	if (err != nil || img == nil) && mediaType == db.MediaTypeVideo && localPath != "" {
		if ffmpegPath, lookErr := exec.LookPath("ffmpeg"); lookErr == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			cmd := exec.CommandContext(
				ctx,
				ffmpegPath,
				"-nostdin",
				"-v", "error",
				"-i", localPath,
				"-frames:v", "1",
				"-vf", "scale=160:-1",
				"-f", "image2pipe",
				"-vcodec", "png",
				"-",
			)
			if out, cmdErr := cmd.Output(); cmdErr == nil && len(out) > 0 {
				img, _, err = image.Decode(bytes.NewReader(out))
			}
		}
	}

	if err != nil || img == nil {
		return nil
	}

	srcBounds := img.Bounds()
	srcW, srcH := srcBounds.Dx(), srcBounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil
	}

	dstW, dstH := fitDimensions(srcW, srcH, 96, 96)
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, srcBounds, draw.Over, nil)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil
	}
	return buf.Bytes()
}

// RenderInlineANSI renderiza uma prévia da mídia em meio-blocos ANSI ('▀') sobre bgHex.
func RenderInlineANSI(msg *db.Message, bgHex string, maxCols, maxRows int) []string {
	if msg == nil || maxCols <= 0 || maxRows <= 0 {
		return nil
	}

	cacheKey := ""
	if msg.ID != "" {
		cacheKey = msg.ID + "|" + bgHex + "|" + strconv.Itoa(maxCols) + "x" + strconv.Itoa(maxRows) + "|" + msg.MediaLocalPath + "|" + strconv.Itoa(len(msg.MediaThumbnail))
		thumbCacheMu.RLock()
		if cached, ok := thumbCache[cacheKey]; ok {
			thumbCacheMu.RUnlock()
			out := make([]string, len(cached))
			copy(out, cached)
			return out
		}
		thumbCacheMu.RUnlock()
	}

	var img image.Image
	if msg.MediaLocalPath != "" && msg.MediaType != db.MediaTypeVideo {
		if raw, err := os.ReadFile(msg.MediaLocalPath); err == nil {
			if decoded, decErr := DecodeImageBytes(raw); decErr == nil {
				img = decoded
			}
		}
	}
	if img == nil && len(msg.MediaThumbnail) > 0 {
		if decoded, err := DecodeImageBytes(msg.MediaThumbnail); err == nil {
			img = decoded
		}
	}
	if img == nil {
		return nil
	}

	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil
	}

	maxPxH := maxRows * 2
	dstW, dstH := fitDimensions(srcW, srcH, maxCols, maxPxH)
	if dstH < 2 {
		dstH = 2
	}
	if dstH%2 != 0 {
		if dstH+1 <= maxPxH {
			dstH++
		} else {
			dstH--
		}
	}
	if dstH < 2 {
		dstH = 2
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, bounds, draw.Over, nil)

	bgR, bgG, bgB := parseHexColor(bgHex)
	rows := dstH / 2
	lines := make([]string, rows)

	showPlayBadge := msg.MediaType == db.MediaTypeVideo && !msg.MediaIsAnimated && dstW >= 5 && rows >= 3
	centerRow := rows / 2
	badgeStart := (dstW - 3) / 2
	badgeRunes := [3]rune{' ', '▶', ' '}

	var line strings.Builder
	for r := 0; r < rows; r++ {
		line.Reset()
		line.Grow(dstW * 42)
		topY := r * 2
		botY := topY + 1

		for x := 0; x < dstW; x++ {
			if showPlayBadge && r == centerRow && x >= badgeStart && x < badgeStart+3 {
				line.WriteString("\x1b[48;2;17;27;33m\x1b[38;2;233;237;239m")
				line.WriteRune(badgeRunes[x-badgeStart])
				continue
			}

			pr1, pg1, pb1, pa1 := dst.At(x, topY).RGBA()
			tr, tg, tb := blendOverBG(pr1, pg1, pb1, pa1, bgR, bgG, bgB)
			pr2, pg2, pb2, pa2 := dst.At(x, botY).RGBA()
			br, bg, bb := blendOverBG(pr2, pg2, pb2, pa2, bgR, bgG, bgB)
			fmt.Fprintf(&line, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀", tr, tg, tb, br, bg, bb)
		}
		line.WriteString("\x1b[0m")
		lines[r] = line.String()
	}

	if cacheKey != "" {
		thumbCacheMu.Lock()
		if len(thumbCache) >= maxThumbCacheEntries {
			thumbCache = make(map[string][]string)
		}
		stored := make([]string, len(lines))
		copy(stored, lines)
		thumbCache[cacheKey] = stored
		thumbCacheMu.Unlock()
	}

	return lines
}

// FormatMediaBadge retorna um selo conciso descrevendo a mídia e seu estado de cache/download.
func FormatMediaBadge(msg *db.Message, cached, downloading bool) string {
	if msg == nil {
		return ""
	}
	if downloading {
		switch msg.MediaType {
		case db.MediaTypeImage:
			return "⏳ Baixando foto..."
		case db.MediaTypeSticker:
			return "⏳ Baixando figurinha..."
		case db.MediaTypeVideo:
			return "⏳ Baixando vídeo..."
		default:
			return "⏳ Baixando mídia..."
		}
	}

	var b strings.Builder
	switch msg.MediaType {
	case db.MediaTypeImage:
		b.WriteString("📷 Foto")
	case db.MediaTypeSticker:
		if msg.MediaIsAnimated {
			b.WriteString("🏷️ Figurinha animada")
		} else {
			b.WriteString("🏷️ Figurinha")
		}
	case db.MediaTypeVideo:
		if msg.MediaIsAnimated {
			b.WriteString("🎞️ GIF")
		} else {
			b.WriteString("🎥 Vídeo")
		}
	default:
		b.WriteString("📎 Mídia")
	}

	if cached {
		b.WriteString(" ✓")
	}

	if msg.MediaType == db.MediaTypeImage && msg.MediaWidth > 0 && msg.MediaHeight > 0 {
		fmt.Fprintf(&b, " %d×%d", msg.MediaWidth, msg.MediaHeight)
	}
	if msg.MediaType == db.MediaTypeVideo && msg.MediaSeconds > 0 {
		fmt.Fprintf(&b, " %d:%02d", msg.MediaSeconds/60, msg.MediaSeconds%60)
	}
	if msg.MediaFileLength > 0 {
		b.WriteByte(' ')
		b.WriteString(formatFileSize(msg.MediaFileLength))
	}

	b.WriteString("  [o /ver]")
	return b.String()
}

// ExtractMediaCaption extrai a legenda real da mídia, removendo placeholders ou prefixos duplicados.
func ExtractMediaCaption(msg *db.Message) string {
	if msg == nil {
		return ""
	}
	text := strings.TrimSpace(msg.Text)
	switch text {
	case "", "📷 [Foto]", "🎥 [Vídeo]", "🏷️ [Figurinha]":
		return ""
	}
	for _, prefix := range []string{"📷 ", "🎥 ", "🏷️ "} {
		if strings.HasPrefix(text, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(text, prefix))
		}
	}
	return text
}

func fitDimensions(srcW, srcH, maxW, maxH int) (int, int) {
	if srcW <= 0 || srcH <= 0 {
		return 1, 1
	}
	scaleW := float64(maxW) / float64(srcW)
	scaleH := float64(maxH) / float64(srcH)
	scale := scaleW
	if scaleH < scale {
		scale = scaleH
	}
	w := int(math.Round(float64(srcW) * scale))
	h := int(math.Round(float64(srcH) * scale))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > maxW {
		w = maxW
	}
	if h > maxH {
		h = maxH
	}
	return w, h
}

func parseHexColor(hex string) (uint8, uint8, uint8) {
	s := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(s) != 6 {
		return 0x20, 0x2C, 0x33
	}
	r, err1 := strconv.ParseUint(s[0:2], 16, 8)
	g, err2 := strconv.ParseUint(s[2:4], 16, 8)
	b, err3 := strconv.ParseUint(s[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0x20, 0x2C, 0x33
	}
	return uint8(r), uint8(g), uint8(b)
}

func blendOverBG(pr, pg, pb, pa uint32, bgR, bgG, bgB uint8) (uint8, uint8, uint8) {
	inv := 65535 - pa
	outR := uint8((pr + uint32(bgR)*inv/255) >> 8)
	outG := uint8((pg + uint32(bgG)*inv/255) >> 8)
	outB := uint8((pb + uint32(bgB)*inv/255) >> 8)
	return outR, outG, outB
}

func formatFileSize(size uint64) string {
	switch {
	case size >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	case size >= 1024:
		return fmt.Sprintf("%d KB", (size+512)/1024)
	default:
		return fmt.Sprintf("%d B", size)
	}
}
