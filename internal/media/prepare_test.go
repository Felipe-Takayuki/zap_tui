package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"zap_tui/internal/db"
)

func withMockLookPath(t *testing.T, fn func(string) (string, error)) {
	t.Helper()
	prev := execLookPath
	execLookPath = fn
	t.Cleanup(func() {
		execLookPath = prev
	})
}

func makeTestJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatalf("erro ao codificar JPEG de teste: %v", err)
	}
	return buf.Bytes()
}

func makeTestWebPViaConverter(t *testing.T, w, h int) []byte {
	t.Helper()
	pngBytes := makeTestPNG(t, w, h, color.NRGBA{R: 12, G: 180, B: 90, A: 255})
	tmpDir := t.TempDir()
	inPath := filepath.Join(tmpDir, "in.png")
	outPath := filepath.Join(tmpDir, "out.webp")
	if err := os.WriteFile(inPath, pngBytes, 0o600); err != nil {
		t.Fatalf("erro ao gravar PNG temp: %v", err)
	}

	if ffmpeg, err := exec.LookPath("ffmpeg"); err == nil {
		cmd := exec.Command(ffmpeg, "-nostdin", "-y", "-v", "error", "-i", inPath, "-vcodec", "libwebp", "-q:v", "80", outPath)
		if err := cmd.Run(); err == nil {
			if data, rErr := os.ReadFile(outPath); rErr == nil && len(data) > 0 {
				return data
			}
		}
	}
	if magick, err := exec.LookPath("magick"); err == nil {
		cmd := exec.Command(magick, inPath, "-quality", "80", outPath)
		if err := cmd.Run(); err == nil {
			if data, rErr := os.ReadFile(outPath); rErr == nil && len(data) > 0 {
				return data
			}
		}
	}
	t.Skip("nenhum conversor WebP (ffmpeg/magick) disponível para gerar fixture WebP")
	return nil
}

func TestExpandMediaPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("os.UserHomeDir falhou: %v", err)
	}

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "clip", in: "clip", want: "--clip"},
		{name: "clip uppercase", in: "  CLIP  ", want: "--clip"},
		{name: "double dash clip", in: "--clip", want: "--clip"},
		{name: "file URI with space", in: "file:///tmp/minha%20foto.png", want: "/tmp/minha foto.png"},
		{name: "file URI localhost", in: "FILE://localhost/tmp/a.jpg", want: "/tmp/a.jpg"},
		{name: "tilde root", in: "~", want: filepath.Clean(home)},
		{name: "tilde subpath", in: "~/imagens/foto.png", want: filepath.Join(home, "imagens", "foto.png")},
		{name: "clean relative", in: "./a/../b/foto.png", want: filepath.Clean("b/foto.png")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExpandMediaPath(tc.in)
			if err != nil {
				t.Fatalf("ExpandMediaPath(%q) retornou erro: %v", tc.in, err)
			}
			if got != tc.want {
				t.Fatalf("ExpandMediaPath(%q) = %q, esperava %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestParseMediaCommandArgs(t *testing.T) {
	// Vazio
	p, capStr, err := ParseMediaCommandArgs("   \t  ")
	if err != nil || p != "" || capStr != "" {
		t.Fatalf("vazio = (%q, %q, %v), esperava (\"\", \"\", nil)", p, capStr, err)
	}

	// Aspas duplas com espaço + legenda multilinha
	p, capStr, err = ParseMediaCommandArgs(`  "/tmp/minha foto.png"  linha 1
linha 2  `)
	if err != nil {
		t.Fatalf("aspas duplas falhou: %v", err)
	}
	if p != "/tmp/minha foto.png" || capStr != "linha 1\nlinha 2" {
		t.Fatalf("aspas duplas = (%q, %q), esperava (\"/tmp/minha foto.png\", \"linha 1\\nlinha 2\")", p, capStr)
	}

	// Aspas duplas com escape de aspa interna
	p, capStr, err = ParseMediaCommandArgs(`"/tmp/a\"b.png" legenda`)
	if err != nil || p != `/tmp/a"b.png` || capStr != "legenda" {
		t.Fatalf("escape de aspa = (%q, %q, %v)", p, capStr, err)
	}

	// Aspas simples
	p, capStr, err = ParseMediaCommandArgs(`'/tmp/foto legal.jpg' olá`)
	if err != nil || p != "/tmp/foto legal.jpg" || capStr != "olá" {
		t.Fatalf("aspas simples = (%q, %q, %v)", p, capStr, err)
	}

	// Aspa não fechada
	if _, _, err := ParseMediaCommandArgs(`"/tmp/sem fechar.png`); err == nil {
		t.Fatalf("esperava erro para aspas não fechadas")
	} else if !strings.Contains(err.Error(), "aspas não fechadas") {
		t.Fatalf("mensagem de erro inesperada: %v", err)
	}

	// Espaço escapado com barra invertida
	p, capStr, err = ParseMediaCommandArgs(`/tmp/minha\ foto\ 1.png minha legenda`)
	if err != nil || p != "/tmp/minha foto 1.png" || capStr != "minha legenda" {
		t.Fatalf("espaço escapado = (%q, %q, %v)", p, capStr, err)
	}

	// Caminho sem aspas com espaço existente em disco + legenda
	tmpDir := t.TempDir()
	spacedFile := filepath.Join(tmpDir, "foto de ferias.png")
	if err := os.WriteFile(spacedFile, []byte("png"), 0o600); err != nil {
		t.Fatalf("erro ao criar arquivo com espaço: %v", err)
	}
	p, capStr, err = ParseMediaCommandArgs(spacedFile + " legenda da foto\nsegunda linha")
	if err != nil {
		t.Fatalf("caminho sem aspas com espaço falhou: %v", err)
	}
	if p != spacedFile || capStr != "legenda da foto\nsegunda linha" {
		t.Fatalf("sem aspas existente = (%q, %q), esperava (%q, \"legenda da foto\\nsegunda linha\")", p, capStr, spacedFile)
	}

	// Atalho clip
	p, capStr, err = ParseMediaCommandArgs("clip olha isso")
	if err != nil || p != "--clip" || capStr != "olha isso" {
		t.Fatalf("clip = (%q, %q, %v)", p, capStr, err)
	}
}

func TestClassifyAndSupportedExt(t *testing.T) {
	if mt, gif, ok := ClassifyMediaPath("foto.JPG"); !ok || mt != db.MediaTypeImage || gif {
		t.Fatalf("JPG = (%q, %v, %v)", mt, gif, ok)
	}
	if mt, gif, ok := ClassifyMediaPath("fig.webp"); !ok || mt != db.MediaTypeSticker || gif {
		t.Fatalf("webp = (%q, %v, %v)", mt, gif, ok)
	}
	if mt, gif, ok := ClassifyMediaPath("meme.gif"); !ok || mt != db.MediaTypeVideo || !gif {
		t.Fatalf("gif = (%q, %v, %v)", mt, gif, ok)
	}
	if mt, gif, ok := ClassifyMediaPath("clip.mp4"); !ok || mt != db.MediaTypeVideo || gif {
		t.Fatalf("mp4 = (%q, %v, %v)", mt, gif, ok)
	}
	if _, _, ok := ClassifyMediaPath("doc.pdf"); ok {
		t.Fatalf("pdf não deveria ser suportado")
	}

	if !IsSupportedMediaExt(".WEBP", db.MediaTypeSticker) {
		t.Fatalf(".WEBP deveria ser suportado em sticker")
	}
	if IsSupportedMediaExt(".mp4", db.MediaTypeImage) {
		t.Fatalf(".mp4 não deveria ser suportado em image")
	}
	if !IsSupportedMediaExt(".mp4", "gif") {
		t.Fatalf(".mp4 deveria ser suportado em gif")
	}
}

func TestCompleteMediaInput(t *testing.T) {
	// Comando não-mídia -> handled=false
	if comp, sugg, handled := CompleteMediaInput("ola mundo"); handled || comp != "" || sugg != nil {
		t.Fatalf("não-mídia deveria retornar handled=false, obteve (%q, %v, %v)", comp, sugg, handled)
	}
	if _, _, handled := CompleteMediaInput("/img a\nb"); handled {
		t.Fatalf("entrada multilinha deveria retornar handled=false")
	}

	root := t.TempDir()
	subDir := filepath.Join(root, "minhas fotos")
	if err := os.Mkdir(subDir, 0o750); err != nil {
		t.Fatalf("erro ao criar subpasta: %v", err)
	}
	mustTouch := func(p string) {
		t.Helper()
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatalf("erro ao criar %s: %v", p, err)
		}
	}
	mustTouch(filepath.Join(root, "unica foto.png"))
	mustTouch(filepath.Join(root, "alpha_one.jpg"))
	mustTouch(filepath.Join(root, "alpha_two.png"))
	mustTouch(filepath.Join(root, "ignorar.txt"))
	mustTouch(filepath.Join(root, ".oculta.png"))

	// Match único com espaço -> envolve com aspas fechadas
	comp, sugg, handled := CompleteMediaInput("/img " + filepath.Join(root, "uni"))
	if !handled {
		t.Fatalf("esperava handled=true para /img")
	}
	wantUnique := `/img "` + filepath.Join(root, "unica foto.png") + `"`
	if comp != wantUnique || len(sugg) != 1 || sugg[0] != "unica foto.png" {
		t.Fatalf("match único = (%q, %v), esperava (%q, [unica foto.png])", comp, sugg, wantUnique)
	}

	// Pasta com espaço -> termina com "/" e mantém aspa aberta para continuar navegando
	comp, sugg, handled = CompleteMediaInput("/img " + filepath.Join(root, "min"))
	if !handled {
		t.Fatalf("esperava handled=true para pasta")
	}
	wantDir := `/img "` + subDir + "/"
	if comp != wantDir || len(sugg) != 1 || sugg[0] != "minhas fotos/" {
		t.Fatalf("pasta = (%q, %v), esperava (%q, [minhas fotos/])", comp, sugg, wantDir)
	}

	// Múltiplos matches com prefixo comum (LCP)
	comp, sugg, handled = CompleteMediaInput("/img " + filepath.Join(root, "al"))
	if !handled {
		t.Fatalf("esperava handled=true para múltiplos matches")
	}
	wantLCP := "/img " + filepath.Join(root, "alpha_")
	if comp != wantLCP || len(sugg) != 2 {
		t.Fatalf("múltiplos matches = (%q, %v), esperava (%q, 2 itens)", comp, sugg, wantLCP)
	}

	// Usuário já fechou aspa -> está na legenda
	if _, _, handled := CompleteMediaInput(`/img "` + filepath.Join(root, "unica foto.png") + `" legenda`); handled {
		t.Fatalf("após fechar aspa deveria retornar handled=false")
	}

	// Usuário já passou arquivo existente antes do espaço -> está na legenda
	if _, _, handled := CompleteMediaInput("/img " + filepath.Join(root, "alpha_one.jpg") + " legenda"); handled {
		t.Fatalf("após arquivo existente + espaço deveria retornar handled=false")
	}
}

func TestPrepareMediaForSendErrors(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()

	// Arquivo inexistente
	if _, err := PrepareMediaForSend(ctx, filepath.Join(tmpDir, "nao_existe.png"), "", false); err == nil || !strings.Contains(err.Error(), "arquivo não encontrado") {
		t.Fatalf("esperava erro de arquivo não encontrado, obteve %v", err)
	}

	// Diretório
	if _, err := PrepareMediaForSend(ctx, tmpDir, "", false); err == nil || !strings.Contains(err.Error(), "diretório") {
		t.Fatalf("esperava erro de diretório, obteve %v", err)
	}

	// Arquivo vazio
	emptyPath := filepath.Join(tmpDir, "vazio.png")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatalf("erro ao criar arquivo vazio: %v", err)
	}
	if _, err := PrepareMediaForSend(ctx, emptyPath, "", false); err == nil || !strings.Contains(err.Error(), "arquivo vazio") {
		t.Fatalf("esperava erro de arquivo vazio, obteve %v", err)
	}

	// Formato desconhecido
	if _, err := PrepareMediaBytesForSend(ctx, []byte("conteudo-aleatorio-bin"), "arquivo.xyz", "", false); err == nil || !strings.Contains(err.Error(), "não suportado") {
		t.Fatalf("esperava erro de formato não suportado, obteve %v", err)
	}
}

func TestPrepareImagesAndWebPToPNG(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()

	// PNG válido
	pngData := makeTestPNG(t, 120, 80, color.NRGBA{R: 10, G: 120, B: 220, A: 255})
	pngPath := filepath.Join(tmpDir, "foto.png")
	if err := os.WriteFile(pngPath, pngData, 0o600); err != nil {
		t.Fatalf("erro ao salvar PNG: %v", err)
	}
	prepPNG, err := PrepareMediaForSend(ctx, pngPath, db.MediaTypeImage, false)
	if err != nil {
		t.Fatalf("PrepareMediaForSend PNG falhou: %v", err)
	}
	if prepPNG.MediaType != db.MediaTypeImage || prepPNG.MimeType != "image/png" || prepPNG.Width != 120 || prepPNG.Height != 80 {
		t.Fatalf("metadados PNG inesperados: type=%q mime=%q %dx%d", prepPNG.MediaType, prepPNG.MimeType, prepPNG.Width, prepPNG.Height)
	}
	if _, err := jpeg.Decode(bytes.NewReader(prepPNG.JPEGThumbnail)); err != nil {
		t.Fatalf("JPEGThumbnail do PNG inválido: %v", err)
	}
	if _, err := png.Decode(bytes.NewReader(prepPNG.PNGThumbnail)); err != nil {
		t.Fatalf("PNGThumbnail do PNG inválido: %v", err)
	}

	// JPEG válido
	jpgData := makeTestJPEG(t, 64, 48, color.RGBA{R: 200, G: 40, B: 40, A: 255})
	prepJPG, err := PrepareMediaBytesForSend(ctx, jpgData, "foto.jpg", db.MediaTypeImage, false)
	if err != nil {
		t.Fatalf("PrepareMediaBytesForSend JPEG falhou: %v", err)
	}
	if prepJPG.MimeType != "image/jpeg" || prepJPG.Width != 64 || prepJPG.Height != 48 || prepJPG.FileLength != uint64(len(jpgData)) {
		t.Fatalf("metadados JPEG inesperados: mime=%q %dx%d len=%d", prepJPG.MimeType, prepJPG.Width, prepJPG.Height, prepJPG.FileLength)
	}
	if _, err := jpeg.Decode(bytes.NewReader(prepJPG.JPEGThumbnail)); err != nil {
		t.Fatalf("JPEGThumbnail do JPEG inválido: %v", err)
	}

	// WebP enviado como imagem -> re-codificado para PNG
	webpData := makeTestWebPViaConverter(t, 80, 60)
	prepWebPAsImg, err := PrepareMediaBytesForSend(ctx, webpData, "entrada.webp", db.MediaTypeImage, false)
	if err != nil {
		t.Fatalf("WebP como imagem falhou: %v", err)
	}
	if prepWebPAsImg.MimeType != "image/png" || !isPNGData(prepWebPAsImg.Data) {
		t.Fatalf("WebP como imagem deveria ser re-codificado para PNG, mime=%q", prepWebPAsImg.MimeType)
	}
	if _, err := png.Decode(bytes.NewReader(prepWebPAsImg.Data)); err != nil {
		t.Fatalf("PNG re-codificado inválido: %v", err)
	}
}

func TestPrepareStickerWebPAndConversion(t *testing.T) {
	ctx := context.Background()

	// WebP sem conversor externo (mockando execLookPath)
	webpData := makeTestWebPViaConverter(t, 128, 128)
	t.Run("webp sem conversores", func(t *testing.T) {
		withMockLookPath(t, func(string) (string, error) {
			return "", errors.New("binário ausente")
		})
		prep, err := PrepareMediaBytesForSend(ctx, webpData, "sticker.webp", db.MediaTypeSticker, false)
		if err != nil {
			t.Fatalf("figurinha WebP sem conversor deveria funcionar: %v", err)
		}
		if prep.MediaType != db.MediaTypeSticker || prep.MimeType != "image/webp" || !bytes.Equal(prep.Data, webpData) {
			t.Fatalf("resultado inesperado: type=%q mime=%q", prep.MediaType, prep.MimeType)
		}
		if len(prep.PNGThumbnail) == 0 {
			t.Fatalf("esperava PNGThumbnail preenchido para figurinha WebP")
		}
	})

	// PNG -> figurinha WebP sem conversores deve retornar erro amigável
	pngData := makeTestPNG(t, 100, 50, color.NRGBA{R: 50, G: 200, B: 100, A: 255})
	t.Run("png sem conversores retorna erro amigavel", func(t *testing.T) {
		withMockLookPath(t, func(string) (string, error) {
			return "", errors.New("binário ausente")
		})
		_, err := PrepareMediaBytesForSend(ctx, pngData, "foto.png", db.MediaTypeSticker, false)
		if err == nil || !strings.Contains(err.Error(), "ffmpeg, cwebp ou imagemagick") {
			t.Fatalf("esperava erro amigável de conversor ausente, obteve: %v", err)
		}
	})

	// PNG -> figurinha WebP 512x512 usando conversor real se existir no ambiente
	t.Run("png convertido para webp 512x512", func(t *testing.T) {
		_, errFF := exec.LookPath("ffmpeg")
		_, errCW := exec.LookPath("cwebp")
		_, errMG := exec.LookPath("magick")
		if errFF != nil && errCW != nil && errMG != nil {
			t.Skip("nenhum conversor WebP disponível no ambiente")
		}
		prep, err := PrepareMediaBytesForSend(ctx, pngData, "foto.png", db.MediaTypeSticker, false)
		if err != nil {
			t.Fatalf("conversão PNG->sticker falhou: %v", err)
		}
		if prep.MimeType != "image/webp" || prep.Width != 512 || prep.Height != 512 || !isRIFFWebP(prep.Data) {
			t.Fatalf("figurinha convertida inesperada: mime=%q %dx%d riff=%v", prep.MimeType, prep.Width, prep.Height, isRIFFWebP(prep.Data))
		}
		if _, err := png.Decode(bytes.NewReader(prep.PNGThumbnail)); err != nil {
			t.Fatalf("PNGThumbnail da figurinha inválido: %v", err)
		}
	})
}

func TestPrepareVideoFallbackWithoutTools(t *testing.T) {
	ctx := context.Background()
	withMockLookPath(t, func(string) (string, error) {
		return "", errors.New("binário ausente")
	})

	tmpDir := t.TempDir()
	mp4Path := filepath.Join(tmpDir, "video.mp4")
	fakeMP4 := []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0, 0, 0, 0}
	if err := os.WriteFile(mp4Path, fakeMP4, 0o600); err != nil {
		t.Fatalf("erro ao criar mp4 fake: %v", err)
	}

	prep, err := PrepareMediaForSend(ctx, mp4Path, db.MediaTypeVideo, false)
	if err != nil {
		t.Fatalf("PrepareMediaForSend vídeo sem ffprobe/ffmpeg deveria ter fallback gracioso: %v", err)
	}
	if prep.MediaType != db.MediaTypeVideo || prep.MimeType != "video/mp4" || prep.FileLength != uint64(len(fakeMP4)) {
		t.Fatalf("metadados de vídeo inesperados: type=%q mime=%q len=%d", prep.MediaType, prep.MimeType, prep.FileLength)
	}
	if prep.Width != 0 || prep.Height != 0 || prep.Seconds != 0 {
		t.Fatalf("sem ffprobe esperava 0x0 0s, obteve %dx%d %ds", prep.Width, prep.Height, prep.Seconds)
	}

	// GIF sem ffmpeg deve retornar erro claro
	fakeGIF := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	if _, err := PrepareMediaBytesForSend(ctx, fakeGIF, "anim.gif", db.MediaTypeVideo, true); err == nil || !strings.Contains(err.Error(), "ffmpeg") {
		t.Fatalf("esperava erro exigindo ffmpeg para GIF, obteve: %v", err)
	}
}
