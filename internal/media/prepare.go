package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"

	"zap_tui/internal/db"
)

const (
	MaxImageUploadBytes   = 16 * 1024 * 1024 // 16 MB
	MaxStickerUploadBytes = 1 * 1024 * 1024  // 1 MB (WebP final)
	MaxStickerSourceBytes = 20 * 1024 * 1024 // 20 MB (arquivo de origem)
	MaxVideoUploadBytes   = 64 * 1024 * 1024 // 64 MB
)

// PreparedMedia contém os bytes normalizados e metadados prontos para upload/envio.
type PreparedMedia struct {
	MediaType     string
	MimeType      string
	Data          []byte
	FileLength    uint64
	Width         int
	Height        int
	Seconds       int
	IsAnimated    bool
	JPEGThumbnail []byte
	PNGThumbnail  []byte
	SourceName    string
}

// execLookPath permite simular ausência de binários externos nos testes.
var execLookPath = exec.LookPath

// GenerateThumbnailJPEG gera uma miniatura JPEG compondo sobre fundo escuro #202C33.
func GenerateThumbnailJPEG(img image.Image, maxDim int, quality int) []byte {
	if img == nil {
		return nil
	}
	if maxDim <= 0 {
		maxDim = 96
	}
	if quality <= 0 {
		quality = 72
	}

	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil
	}

	dstW, dstH := fitDimensions(srcW, srcH, maxDim, maxDim)
	dst := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	bg := color.RGBA{R: 0x20, G: 0x2C, B: 0x33, A: 0xFF}
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)
	draw.BiLinear.Scale(dst, dst.Bounds(), img, bounds, draw.Over, nil)

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: quality}); err != nil {
		return nil
	}
	return buf.Bytes()
}

// RenderCenteredSquareNRGBA redimensiona a imagem preservando proporção e centraliza em um canvas quadrado transparente.
func RenderCenteredSquareNRGBA(img image.Image, size int) *image.NRGBA {
	if size <= 0 {
		size = 512
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	if img == nil {
		return dst
	}

	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return dst
	}

	dstW, dstH := fitDimensions(srcW, srcH, size, size)
	offsetX := (size - dstW) / 2
	offsetY := (size - dstH) / 2
	targetRect := image.Rect(offsetX, offsetY, offsetX+dstW, offsetY+dstH)
	draw.BiLinear.Scale(dst, targetRect, img, bounds, draw.Over, nil)
	return dst
}

// PrepareMediaForSend lê um arquivo local, valida e prepara os dados para envio no WhatsApp.
func PrepareMediaForSend(ctx context.Context, filePath string, targetType string, asGIF bool) (*PreparedMedia, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("arquivo não encontrado: %s", filePath)
		}
		return nil, fmt.Errorf("não foi possível acessar o arquivo %s: %w", filePath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s é um diretório, informe um arquivo de mídia", filePath)
	}
	if info.Size() == 0 {
		return nil, fmt.Errorf("arquivo vazio: %s", filePath)
	}

	checkType := targetType
	if checkType == "" {
		if t, _, ok := ClassifyMediaPath(filePath); ok {
			checkType = t
		}
	}
	if err := checkFileSizeLimit(info.Size(), checkType); err != nil {
		return nil, err
	}

	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("erro ao ler o arquivo %s: %w", filePath, err)
	}

	return prepareMediaInternal(ctx, raw, filePath, filepath.Base(filePath), targetType, asGIF)
}

// PrepareMediaBytesForSend valida e prepara bytes já em memória para envio no WhatsApp.
func PrepareMediaBytesForSend(ctx context.Context, data []byte, sourceName string, targetType string, asGIF bool) (*PreparedMedia, error) {
	if len(data) == 0 {
		return nil, errors.New("dados de mídia vazios")
	}
	return prepareMediaInternal(ctx, data, "", sourceName, targetType, asGIF)
}

func checkFileSizeLimit(size int64, mediaType string) error {
	switch mediaType {
	case db.MediaTypeImage:
		if size > MaxImageUploadBytes {
			return fmt.Errorf("imagem excede o limite máximo de %d MB", MaxImageUploadBytes/(1024*1024))
		}
	case db.MediaTypeSticker:
		if size > MaxStickerSourceBytes {
			return fmt.Errorf("arquivo de origem da figurinha excede o limite máximo de %d MB", MaxStickerSourceBytes/(1024*1024))
		}
	case db.MediaTypeVideo:
		if size > MaxVideoUploadBytes {
			return fmt.Errorf("vídeo excede o limite máximo de %d MB", MaxVideoUploadBytes/(1024*1024))
		}
	}
	return nil
}

func prepareMediaInternal(ctx context.Context, data []byte, filePath string, sourceName string, targetType string, asGIF bool) (*PreparedMedia, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	resolvedType := targetType
	resolvedGIF := asGIF
	if resolvedType == "" {
		if t, g, ok := ClassifyMediaPath(sourceName); ok {
			resolvedType = t
			resolvedGIF = resolvedGIF || g
		} else if isRIFFWebP(data) {
			resolvedType = db.MediaTypeSticker
		} else {
			detected := strings.ToLower(strings.TrimSpace(http.DetectContentType(data)))
			if idx := strings.IndexByte(detected, ';'); idx != -1 {
				detected = strings.TrimSpace(detected[:idx])
			}
			switch {
			case detected == "image/gif":
				resolvedType = db.MediaTypeVideo
				resolvedGIF = true
			case detected == "image/jpeg", detected == "image/png", detected == "image/bmp":
				resolvedType = db.MediaTypeImage
			case strings.HasPrefix(detected, "video/"):
				resolvedType = db.MediaTypeVideo
			default:
				return nil, fmt.Errorf("formato de arquivo não suportado para envio de mídia: %s", sourceName)
			}
		}
	}

	switch resolvedType {
	case db.MediaTypeImage:
		return prepareImage(data, sourceName)
	case db.MediaTypeSticker:
		return prepareSticker(ctx, data, filePath, sourceName)
	case db.MediaTypeVideo:
		return prepareVideo(ctx, data, filePath, sourceName, resolvedGIF)
	default:
		return nil, fmt.Errorf("formato de arquivo não suportado para envio de mídia: %s", sourceName)
	}
}

func prepareImage(data []byte, sourceName string) (*PreparedMedia, error) {
	img, err := DecodeImageBytes(data)
	if err != nil {
		return nil, fmt.Errorf("arquivo de imagem inválido ou corrompido: %w", err)
	}

	var (
		finalData []byte
		mimeType  string
	)
	switch {
	case isJPEGData(data):
		finalData = data
		mimeType = "image/jpeg"
	case isPNGData(data):
		finalData = data
		mimeType = "image/png"
	default:
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, fmt.Errorf("falha ao converter imagem para PNG: %w", err)
		}
		finalData = buf.Bytes()
		mimeType = "image/png"
	}

	if len(finalData) > MaxImageUploadBytes {
		return nil, fmt.Errorf("imagem excede o limite máximo de %d MB", MaxImageUploadBytes/(1024*1024))
	}

	bounds := img.Bounds()
	return &PreparedMedia{
		MediaType:     db.MediaTypeImage,
		MimeType:      mimeType,
		Data:          finalData,
		FileLength:    uint64(len(finalData)),
		Width:         bounds.Dx(),
		Height:        bounds.Dy(),
		JPEGThumbnail: GenerateThumbnailJPEG(img, 96, 72),
		PNGThumbnail:  GenerateThumbnailPNG(finalData, db.MediaTypeImage, ""),
		SourceName:    sourceName,
	}, nil
}

func prepareSticker(ctx context.Context, data []byte, filePath string, sourceName string) (*PreparedMedia, error) {
	if isRIFFWebP(data) {
		isAnim := IsAnimatedWebP(data)
		img, err := DecodeWebPFirstFrame(data)
		if err != nil {
			return nil, fmt.Errorf("figurinha WebP inválida ou corrompida: %w", err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if (w == 512 && h == 512 && len(data) <= MaxStickerUploadBytes) || !hasAnyStickerConverter() {
			if len(data) > MaxStickerUploadBytes {
				return nil, errors.New("figurinha WebP excede o limite de 1 MB")
			}
			return &PreparedMedia{
				MediaType:    db.MediaTypeSticker,
				MimeType:     "image/webp",
				Data:         data,
				FileLength:   uint64(len(data)),
				Width:        w,
				Height:       h,
				IsAnimated:   isAnim,
				PNGThumbnail: encodeThumbnailPNG(img, 96),
				SourceName:   sourceName,
			}, nil
		}
	}

	if len(data) > MaxStickerSourceBytes {
		return nil, fmt.Errorf("arquivo de origem da figurinha excede o limite máximo de %d MB", MaxStickerSourceBytes/(1024*1024))
	}

	isAnimSource := isAnimatedStickerSource(sourceName, data)
	var (
		outWebP []byte
		err     error
	)
	if isAnimSource {
		outWebP, err = convertAnimatedStickerWebP(ctx, data, filePath, sourceName)
	} else {
		outWebP, err = convertStaticStickerWebP(ctx, data)
	}
	if err != nil {
		return nil, err
	}

	if len(outWebP) == 0 {
		return nil, errors.New("conversão para figurinha WebP gerou um arquivo vazio")
	}
	if len(outWebP) > MaxStickerUploadBytes {
		return nil, errors.New("figurinha WebP excede o limite de 1 MB")
	}

	var pngThumb []byte
	if firstFrame, decErr := DecodeWebPFirstFrame(outWebP); decErr == nil && firstFrame != nil {
		pngThumb = encodeThumbnailPNG(firstFrame, 96)
	}

	return &PreparedMedia{
		MediaType:    db.MediaTypeSticker,
		MimeType:     "image/webp",
		Data:         outWebP,
		FileLength:   uint64(len(outWebP)),
		Width:        512,
		Height:       512,
		IsAnimated:   IsAnimatedWebP(outWebP),
		PNGThumbnail: pngThumb,
		SourceName:   sourceName,
	}, nil
}

func hasAnyStickerConverter() bool {
	for _, bin := range []string{"ffmpeg", "cwebp", "magick", "convert"} {
		if _, err := execLookPath(bin); err == nil {
			return true
		}
	}
	return false
}

func isAnimatedStickerSource(sourceName string, data []byte) bool {
	switch strings.ToLower(filepath.Ext(sourceName)) {
	case ".mp4", ".webm", ".mov", ".mkv", ".3gp", ".avi":
		return true
	}
	if isRIFFWebP(data) && IsAnimatedWebP(data) {
		return true
	}
	if isGIFData(data) {
		if g, err := gif.DecodeAll(bytes.NewReader(data)); err == nil && len(g.Image) > 1 {
			return true
		}
	}
	return false
}

func convertStaticStickerWebP(ctx context.Context, data []byte) ([]byte, error) {
	img, err := DecodeImageBytes(data)
	if err != nil {
		return nil, fmt.Errorf("arquivo de imagem inválido ou corrompido: %w", err)
	}

	sq := RenderCenteredSquareNRGBA(img, 512)
	inFile, err := os.CreateTemp("", "zap-stk-*.png")
	if err != nil {
		return nil, fmt.Errorf("erro ao criar arquivo temporário de figurinha: %w", err)
	}
	inPath := inFile.Name()
	defer os.Remove(inPath)

	if err := png.Encode(inFile, sq); err != nil {
		_ = inFile.Close()
		return nil, fmt.Errorf("erro ao gravar PNG temporário da figurinha: %w", err)
	}
	if err := inFile.Close(); err != nil {
		return nil, fmt.Errorf("erro ao finalizar PNG temporário da figurinha: %w", err)
	}

	outFile, err := os.CreateTemp("", "zap-stk-out-*.webp")
	if err != nil {
		return nil, fmt.Errorf("erro ao criar arquivo WebP temporário: %w", err)
	}
	outPath := outFile.Name()
	_ = outFile.Close()
	defer os.Remove(outPath)

	type converter struct {
		bin  string
		args []string
	}
	converters := []converter{
		{
			bin: "ffmpeg",
			args: []string{
				"-nostdin", "-y", "-v", "error",
				"-i", inPath,
				"-vcodec", "libwebp",
				"-lossless", "0",
				"-compression_level", "4",
				"-q:v", "80",
				outPath,
			},
		},
		{
			bin:  "cwebp",
			args: []string{"-quiet", "-q", "80", inPath, "-o", outPath},
		},
		{
			bin:  "magick",
			args: []string{inPath, "-quality", "80", outPath},
		},
		{
			bin:  "convert",
			args: []string{inPath, "-quality", "80", outPath},
		},
	}

	foundAny := false
	var lastErr error
	for _, conv := range converters {
		binPath, lookErr := execLookPath(conv.bin)
		if lookErr != nil {
			continue
		}
		foundAny = true
		cmd := exec.CommandContext(ctx, binPath, conv.args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				lastErr = fmt.Errorf("%s: %s", conv.bin, msg)
			} else {
				lastErr = fmt.Errorf("%s: %w", conv.bin, runErr)
			}
			continue
		}
		outData, readErr := os.ReadFile(outPath)
		if readErr == nil && len(outData) > 0 {
			return outData, nil
		}
		lastErr = readErr
	}

	if !foundAny {
		return nil, errors.New("conversão para figurinha WebP requer ffmpeg, cwebp ou imagemagick instalado (ou envie um arquivo .webp diretamente)")
	}
	return nil, fmt.Errorf("falha ao converter imagem para figurinha WebP: %w", lastErr)
}

func convertAnimatedStickerWebP(ctx context.Context, data []byte, filePath string, sourceName string) ([]byte, error) {
	ffmpegPath, err := execLookPath("ffmpeg")
	if err != nil {
		return nil, errors.New("conversão para figurinha animada WebP requer ffmpeg instalado")
	}

	inPath := filePath
	if inPath == "" {
		ext := strings.ToLower(filepath.Ext(sourceName))
		if ext == "" {
			ext = ".bin"
		}
		tmpIn, tmpErr := os.CreateTemp("", "zap-anim-stk-*"+ext)
		if tmpErr != nil {
			return nil, fmt.Errorf("erro ao criar arquivo temporário de entrada: %w", tmpErr)
		}
		inPath = tmpIn.Name()
		defer os.Remove(inPath)
		if _, writeErr := tmpIn.Write(data); writeErr != nil {
			_ = tmpIn.Close()
			return nil, fmt.Errorf("erro ao gravar arquivo temporário de entrada: %w", writeErr)
		}
		if closeErr := tmpIn.Close(); closeErr != nil {
			return nil, fmt.Errorf("erro ao finalizar arquivo temporário de entrada: %w", closeErr)
		}
	}

	tmpOut, err := os.CreateTemp("", "zap-anim-stk-out-*.webp")
	if err != nil {
		return nil, fmt.Errorf("erro ao criar arquivo WebP temporário: %w", err)
	}
	outPath := tmpOut.Name()
	_ = tmpOut.Close()
	defer os.Remove(outPath)

	passes := []struct {
		duration string
		fps      string
		quality  string
	}{
		{duration: "8", fps: "15", quality: "65"},
		{duration: "6", fps: "10", quality: "38"},
	}

	var lastOut []byte
	for _, pass := range passes {
		vf := fmt.Sprintf("fps=%s,scale=512:512:force_original_aspect_ratio=decrease,pad=512:512:(ow-iw)/2:(oh-ih)/2:color=0x00000000,format=rgba", pass.fps)
		cmd := exec.CommandContext(
			ctx,
			ffmpegPath,
			"-nostdin", "-y", "-v", "error",
			"-t", pass.duration,
			"-i", inPath,
			"-vf", vf,
			"-vcodec", "libwebp",
			"-lossless", "0",
			"-compression_level", "4",
			"-q:v", pass.quality,
			"-loop", "0",
			"-an",
			"-vsync", "0",
			outPath,
		)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				return nil, fmt.Errorf("falha ao converter figurinha animada via ffmpeg: %s", msg)
			}
			return nil, fmt.Errorf("falha ao converter figurinha animada via ffmpeg: %w", runErr)
		}
		outData, readErr := os.ReadFile(outPath)
		if readErr != nil {
			return nil, fmt.Errorf("erro ao ler figurinha WebP convertida: %w", readErr)
		}
		lastOut = outData
		if len(outData) > 0 && len(outData) <= MaxStickerUploadBytes {
			return outData, nil
		}
	}

	return lastOut, nil
}

func prepareVideo(ctx context.Context, data []byte, filePath string, sourceName string, asGIF bool) (*PreparedMedia, error) {
	isGIF := strings.EqualFold(filepath.Ext(sourceName), ".gif") || isGIFData(data)
	videoData := data
	probePath := filePath
	mimeType := videoMimeForPath(sourceName)

	if isGIF {
		asGIF = true
		converted, convPath, cleanup, err := convertGIFToMP4(ctx, data, filePath)
		if err != nil {
			return nil, err
		}
		if cleanup != nil {
			defer cleanup()
		}
		videoData = converted
		probePath = convPath
		mimeType = "video/mp4"
	}

	if len(videoData) > MaxVideoUploadBytes {
		return nil, fmt.Errorf("vídeo excede o limite máximo de %d MB", MaxVideoUploadBytes/(1024*1024))
	}

	// Se não temos caminho em disco, grava temporário para extrair metadados e thumbnail.
	if probePath == "" && len(videoData) > 0 {
		ext := strings.ToLower(filepath.Ext(sourceName))
		if isGIF || ext == "" {
			ext = ".mp4"
		}
		if tmpFile, err := os.CreateTemp("", "zap-vid-*"+ext); err == nil {
			tmpPath := tmpFile.Name()
			if _, wErr := tmpFile.Write(videoData); wErr == nil && tmpFile.Close() == nil {
				probePath = tmpPath
				defer os.Remove(tmpPath)
			} else {
				_ = tmpFile.Close()
				_ = os.Remove(tmpPath)
			}
		}
	}

	width, height, seconds := probeVideoMetadata(ctx, probePath)

	var (
		pngThumb  []byte
		jpegThumb []byte
	)
	if probePath != "" {
		if _, err := execLookPath("ffmpeg"); err == nil {
			pngThumb = GenerateThumbnailPNG(nil, db.MediaTypeVideo, probePath)
			if len(pngThumb) > 0 {
				if frameImg, decErr := DecodeImageBytes(pngThumb); decErr == nil && frameImg != nil {
					jpegThumb = GenerateThumbnailJPEG(frameImg, 96, 72)
				}
			}
		}
	}

	return &PreparedMedia{
		MediaType:     db.MediaTypeVideo,
		MimeType:      mimeType,
		Data:          videoData,
		FileLength:    uint64(len(videoData)),
		Width:         width,
		Height:        height,
		Seconds:       seconds,
		IsAnimated:    asGIF,
		JPEGThumbnail: jpegThumb,
		PNGThumbnail:  pngThumb,
		SourceName:    sourceName,
	}, nil
}

func convertGIFToMP4(ctx context.Context, data []byte, filePath string) ([]byte, string, func(), error) {
	ffmpegPath, err := execLookPath("ffmpeg")
	if err != nil {
		return nil, "", nil, errors.New("envio de GIF requer ffmpeg instalado para converter para MP4 compatível com WhatsApp")
	}

	var cleanups []func()
	runCleanups := func() {
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}

	inPath := filePath
	if inPath == "" {
		tmpIn, tmpErr := os.CreateTemp("", "zap-gif-*.gif")
		if tmpErr != nil {
			return nil, "", nil, fmt.Errorf("erro ao criar arquivo temporário para GIF: %w", tmpErr)
		}
		inPath = tmpIn.Name()
		cleanups = append(cleanups, func() { _ = os.Remove(inPath) })
		if _, wErr := tmpIn.Write(data); wErr != nil {
			_ = tmpIn.Close()
			runCleanups()
			return nil, "", nil, fmt.Errorf("erro ao gravar GIF temporário: %w", wErr)
		}
		if cErr := tmpIn.Close(); cErr != nil {
			runCleanups()
			return nil, "", nil, fmt.Errorf("erro ao finalizar GIF temporário: %w", cErr)
		}
	}

	tmpOut, err := os.CreateTemp("", "zap-gif-out-*.mp4")
	if err != nil {
		runCleanups()
		return nil, "", nil, fmt.Errorf("erro ao criar arquivo MP4 temporário: %w", err)
	}
	outPath := tmpOut.Name()
	_ = tmpOut.Close()
	cleanups = append(cleanups, func() { _ = os.Remove(outPath) })

	codecArgsList := [][]string{
		{"-c:v", "libx264", "-preset", "veryfast", "-crf", "25"},
		{"-c:v", "mpeg4", "-q:v", "5"},
	}

	var lastErr error
	for _, codecArgs := range codecArgsList {
		args := []string{"-nostdin", "-y", "-v", "error", "-i", inPath}
		args = append(args, codecArgs...)
		args = append(args,
			"-movflags", "+faststart",
			"-pix_fmt", "yuv420p",
			"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2",
			"-an",
			outPath,
		)
		cmd := exec.CommandContext(ctx, ffmpegPath, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if runErr := cmd.Run(); runErr != nil {
			msg := strings.TrimSpace(stderr.String())
			if msg != "" {
				lastErr = errors.New(msg)
			} else {
				lastErr = runErr
			}
			continue
		}
		outData, readErr := os.ReadFile(outPath)
		if readErr == nil && len(outData) > 0 {
			return outData, outPath, runCleanups, nil
		}
		lastErr = readErr
	}

	runCleanups()
	return nil, "", nil, fmt.Errorf("falha ao converter GIF para MP4: %w", lastErr)
}

func probeVideoMetadata(ctx context.Context, path string) (width, height, seconds int) {
	if path == "" {
		return 0, 0, 0
	}
	ffprobePath, err := execLookPath("ffprobe")
	if err != nil {
		return 0, 0, 0
	}

	probeCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	cmd := exec.CommandContext(
		probeCtx,
		ffprobePath,
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height:format=duration",
		"-of", "json",
		path,
	)
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return 0, 0, 0
	}

	var parsed struct {
		Streams []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		return 0, 0, 0
	}
	if len(parsed.Streams) > 0 {
		width = parsed.Streams[0].Width
		height = parsed.Streams[0].Height
	}
	if parsed.Format.Duration != "" {
		var dur float64
		if _, scanErr := fmt.Sscanf(parsed.Format.Duration, "%f", &dur); scanErr == nil && dur > 0 {
			seconds = int(dur + 0.5)
		}
	}
	return width, height, seconds
}

func videoMimeForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".3gp":
		return "video/3gpp"
	case ".mov":
		return "video/quicktime"
	case ".mkv":
		return "video/x-matroska"
	case ".avi":
		return "video/x-msvideo"
	default:
		return "video/mp4"
	}
}

func encodeThumbnailPNG(img image.Image, maxDim int) []byte {
	if img == nil {
		return nil
	}
	if maxDim <= 0 {
		maxDim = 96
	}
	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil
	}
	dstW, dstH := fitDimensions(srcW, srcH, maxDim, maxDim)
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, bounds, draw.Over, nil)

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil
	}
	return buf.Bytes()
}

func isJPEGData(data []byte) bool {
	return len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF
}

func isPNGData(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'})
}

func isGIFData(data []byte) bool {
	return bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a"))
}
