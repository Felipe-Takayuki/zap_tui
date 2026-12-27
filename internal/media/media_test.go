package media

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"zap_tui/internal/db"
)

func TestCacheSaveResolveAndSanitization(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "media-cache")
	cache := NewCache(dir)

	msg := &db.Message{
		ID:            "MSG_123-abc",
		MediaType:     db.MediaTypeImage,
		MediaMimeType: "image/png",
	}
	payload := makeTestPNG(t, 4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	saved, err := cache.Save(msg, payload)
	if err != nil {
		t.Fatalf("Save falhou: %v", err)
	}
	if !strings.HasSuffix(saved, ".png") {
		t.Fatalf("esperava extensão .png, obteve %q", saved)
	}

	resolved, ok := cache.ResolveCachedPath(msg)
	if !ok || resolved != saved {
		t.Fatalf("ResolveCachedPath = (%q, %v), esperava (%q, true)", resolved, ok, saved)
	}

	// Sanitização contra path traversal
	traversal := &db.Message{
		ID:            "../../../etc/passwd",
		MediaType:     db.MediaTypeImage,
		MediaMimeType: "image/jpeg",
	}
	travSaved, err := cache.Save(traversal, []byte("jpeg-bytes"))
	if err != nil {
		t.Fatalf("Save com traversal falhou: %v", err)
	}
	if filepath.Dir(travSaved) != filepath.Clean(dir) {
		t.Fatalf("arquivo escapou do diretório de cache: %q (dir=%q)", travSaved, dir)
	}
	if strings.Contains(filepath.Base(travSaved), "..") {
		t.Fatalf("nome do arquivo não foi sanitizado: %q", travSaved)
	}
	if !strings.HasPrefix(travSaved, filepath.Clean(dir)+string(filepath.Separator)) {
		t.Fatalf("caminho fora do cache: %q", travSaved)
	}

	// MediaLocalPath existente tem prioridade
	direct := filepath.Join(t.TempDir(), "direct.png")
	if err := os.WriteFile(direct, payload, 0o600); err != nil {
		t.Fatalf("erro ao criar arquivo direto: %v", err)
	}
	msgDirect := &db.Message{
		ID:             "OTHER_ID",
		MediaLocalPath: direct,
	}
	if got, ok := cache.ResolveCachedPath(msgDirect); !ok || got != direct {
		t.Fatalf("esperava MediaLocalPath %q, obteve (%q, %v)", direct, got, ok)
	}
}

func TestIsAnimatedWebP(t *testing.T) {
	staticWebP := buildWebPContainer(chunk("VP8X", []byte{0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0}))
	if IsAnimatedWebP(staticWebP) {
		t.Fatalf("WebP estático foi identificado incorretamente como animado")
	}

	animFlagWebP := buildWebPContainer(chunk("VP8X", []byte{0x02, 0, 0, 0, 0, 0, 0, 0, 0, 0}))
	if !IsAnimatedWebP(animFlagWebP) {
		t.Fatalf("WebP com flag VP8X 0x02 deveria ser animado")
	}

	animChunkWebP := buildWebPContainer(chunk("ANIM", []byte{0, 0, 0, 0, 0, 0}))
	if !IsAnimatedWebP(animChunkWebP) {
		t.Fatalf("WebP com chunk ANIM deveria ser animado")
	}

	anmfChunkWebP := buildWebPContainer(chunk("ANMF", make([]byte, 16)))
	if !IsAnimatedWebP(anmfChunkWebP) {
		t.Fatalf("WebP com chunk ANMF deveria ser animado")
	}

	if IsAnimatedWebP([]byte("not a webp")) {
		t.Fatalf("bytes inválidos não deveriam ser WebP animado")
	}
}

func TestRenderInlineANSIAlphaAndWidth(t *testing.T) {
	ClearThumbnailCache("")
	transparentPNG := makeTestPNG(t, 12, 8, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
	msg := &db.Message{
		ID:             "IMG_ALPHA_1",
		MediaType:      db.MediaTypeImage,
		MediaThumbnail: transparentPNG,
	}

	lines := RenderInlineANSI(msg, "#005C4B", 10, 6)
	if len(lines) == 0 {
		t.Fatalf("esperava linhas ANSI não vazias")
	}

	// #005C4B = RGB(0, 92, 75)
	if !strings.Contains(lines[0], "38;2;0;92;75m") || !strings.Contains(lines[0], "48;2;0;92;75m") {
		t.Fatalf("transparência alpha deveria compor sobre #005C4B (0;92;75), linha: %q", lines[0])
	}

	wantWidth := lipgloss.Width(lines[0])
	if wantWidth == 0 {
		t.Fatalf("largura esperada > 0")
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w != wantWidth {
			t.Fatalf("linha %d com largura %d != %d", i, w, wantWidth)
		}
		if !strings.HasSuffix(line, "\x1b[0m") {
			t.Fatalf("linha %d deveria terminar com reset ANSI", i)
		}
	}
}

func TestRenderInlineANSIVideoOverlay(t *testing.T) {
	ClearThumbnailCache("")
	thumb := makeTestPNG(t, 16, 12, color.NRGBA{R: 40, G: 80, B: 120, A: 255})
	msg := &db.Message{
		ID:             "VID_1",
		MediaType:      db.MediaTypeVideo,
		MediaThumbnail: thumb,
	}

	lines := RenderInlineANSI(msg, "#202C33", 10, 5)
	if len(lines) < 3 {
		t.Fatalf("esperava ao menos 3 linhas para overlay de vídeo, obteve %d", len(lines))
	}

	center := lines[len(lines)/2]
	if !strings.Contains(center, "▶") {
		t.Fatalf("linha central de vídeo deveria conter ▶, obteve %q", center)
	}

	wantWidth := lipgloss.Width(lines[0])
	for i, line := range lines {
		if w := lipgloss.Width(line); w != wantWidth {
			t.Fatalf("linha %d do vídeo com largura %d != %d", i, w, wantWidth)
		}
	}
}

func TestFormatMediaBadgeAndCaption(t *testing.T) {
	imgMsg := &db.Message{
		MediaType:       db.MediaTypeImage,
		MediaWidth:      1280,
		MediaHeight:     720,
		MediaFileLength: 2048,
	}
	if got := FormatMediaBadge(imgMsg, false, true); got != "⏳ Baixando foto..." {
		t.Fatalf("badge downloading inesperado: %q", got)
	}
	badge := FormatMediaBadge(imgMsg, true, false)
	for _, want := range []string{"📷 Foto", "✓", "1280×720", "2 KB", "[o /ver]"} {
		if !strings.Contains(badge, want) {
			t.Fatalf("badge de imagem %q deveria conter %q", badge, want)
		}
	}

	stickerMsg := &db.Message{
		MediaType:       db.MediaTypeSticker,
		MediaIsAnimated: true,
		MediaFileLength: 512,
	}
	if got := FormatMediaBadge(stickerMsg, false, false); !strings.Contains(got, "🏷️ Figurinha animada") {
		t.Fatalf("badge de figurinha animada inesperado: %q", got)
	}

	videoMsg := &db.Message{
		MediaType:       db.MediaTypeVideo,
		MediaSeconds:    75,
		MediaFileLength: 2 * 1024 * 1024,
	}
	vBadge := FormatMediaBadge(videoMsg, true, false)
	for _, want := range []string{"🎥 Vídeo", "✓", "1:15", "2.0 MB"} {
		if !strings.Contains(vBadge, want) {
			t.Fatalf("badge de vídeo %q deveria conter %q", vBadge, want)
		}
	}

	gifMsg := &db.Message{MediaType: db.MediaTypeVideo, MediaIsAnimated: true}
	if got := FormatMediaBadge(gifMsg, false, false); !strings.Contains(got, "🎞️ GIF") {
		t.Fatalf("badge de GIF inesperado: %q", got)
	}

	// ExtractMediaCaption
	if got := ExtractMediaCaption(&db.Message{Text: "📷 [Foto]"}); got != "" {
		t.Fatalf("placeholder deveria virar string vazia, obteve %q", got)
	}
	if got := ExtractMediaCaption(&db.Message{Text: "🎥 [Vídeo]"}); got != "" {
		t.Fatalf("placeholder deveria virar string vazia, obteve %q", got)
	}
	if got := ExtractMediaCaption(&db.Message{Text: "🏷️ [Figurinha]"}); got != "" {
		t.Fatalf("placeholder deveria virar string vazia, obteve %q", got)
	}
	if got := ExtractMediaCaption(&db.Message{Text: "📷 Olha essa foto!"}); got != "Olha essa foto!" {
		t.Fatalf("legenda com prefixo inesperada: %q", got)
	}
}

func TestResolveOpenCommand(t *testing.T) {
	noEnv := func(string) string { return "" }

	// Foto no Linux: feh deve vencer xdg-open
	lookPhoto := func(bin string) (string, error) {
		switch bin {
		case "feh", "xdg-open":
			return "/usr/bin/" + bin, nil
		default:
			return "", errors.New("not found")
		}
	}
	name, args, display, err := resolveOpenCommand("linux", "/tmp/foto.jpg", db.MediaTypeImage, false, lookPhoto, noEnv)
	if err != nil {
		t.Fatalf("resolveOpenCommand falhou: %v", err)
	}
	if name != "/usr/bin/feh" || display != "feh" {
		t.Fatalf("esperava feh, obteve (%q, %q)", name, display)
	}
	wantFehArgs := []string{"--scale-down", "--auto-zoom", "/tmp/foto.jpg"}
	if !reflect.DeepEqual(args, wantFehArgs) {
		t.Fatalf("args feh = %v, esperava %v", args, wantFehArgs)
	}

	// Figurinha animada no Linux: mpv --loop-file=inf
	lookVideo := func(bin string) (string, error) {
		switch bin {
		case "mpv", "vlc", "xdg-open":
			return "/usr/bin/" + bin, nil
		default:
			return "", errors.New("not found")
		}
	}
	name, args, display, err = resolveOpenCommand("linux", "/tmp/sticker.webp", db.MediaTypeSticker, true, lookVideo, noEnv)
	if err != nil {
		t.Fatalf("resolveOpenCommand animado falhou: %v", err)
	}
	if name != "/usr/bin/mpv" || display != "mpv" {
		t.Fatalf("esperava mpv, obteve (%q, %q)", name, display)
	}
	wantMpvArgs := []string{"--no-terminal", "--force-window=immediate", "--loop-file=inf", "--keep-open=yes", "/tmp/sticker.webp"}
	if !reflect.DeepEqual(args, wantMpvArgs) {
		t.Fatalf("args mpv = %v, esperava %v", args, wantMpvArgs)
	}

	// Override por variável de ambiente
	customEnv := func(k string) string {
		if k == "ZAP_IMAGE_VIEWER" {
			return "myviewer --flag"
		}
		return ""
	}
	lookCustom := func(bin string) (string, error) {
		if bin == "myviewer" {
			return "/opt/bin/myviewer", nil
		}
		return "", errors.New("not found")
	}
	name, args, display, err = resolveOpenCommand("linux", "/tmp/a.png", db.MediaTypeImage, false, lookCustom, customEnv)
	if err != nil {
		t.Fatalf("resolveOpenCommand override falhou: %v", err)
	}
	if name != "/opt/bin/myviewer" || display != "myviewer" || !reflect.DeepEqual(args, []string{"--flag", "/tmp/a.png"}) {
		t.Fatalf("override inesperado: name=%q args=%v display=%q", name, args, display)
	}
}

func TestMockOpener(t *testing.T) {
	m := NewMockOpener("feh", nil)
	v, err := m.Open("/tmp/x.png", db.MediaTypeImage, false)
	if err != nil || v != "feh" {
		t.Fatalf("Open = (%q, %v), esperava (\"feh\", nil)", v, err)
	}
	if m.CallCount != 1 || m.LastPath != "/tmp/x.png" || m.LastMediaType != db.MediaTypeImage || m.LastAnimated {
		t.Fatalf("estado inesperado do MockOpener: %+v", m)
	}
}

func makeTestPNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("erro ao codificar PNG de teste: %v", err)
	}
	return buf.Bytes()
}

func chunk(fourCC string, payload []byte) []byte {
	var b bytes.Buffer
	b.WriteString(fourCC)
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(payload)))
	b.Write(size[:])
	b.Write(payload)
	if len(payload)%2 != 0 {
		b.WriteByte(0)
	}
	return b.Bytes()
}

func buildWebPContainer(chunks ...[]byte) []byte {
	var body bytes.Buffer
	body.WriteString("WEBP")
	for _, c := range chunks {
		body.Write(c)
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(body.Len()))
	out.Write(size[:])
	out.Write(body.Bytes())
	return out.Bytes()
}
