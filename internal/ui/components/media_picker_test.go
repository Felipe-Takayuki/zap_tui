package components

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestNextPickerModeAndLabel(t *testing.T) {
	sequence := []string{
		PickerModeAuto,
		PickerModeImage,
		PickerModeSticker,
		PickerModeVideo,
		PickerModeGIF,
		PickerModeAuto,
	}
	for i := 0; i < len(sequence)-1; i++ {
		got := NextPickerMode(sequence[i])
		if got != sequence[i+1] {
			t.Errorf("NextPickerMode(%q) = %q, esperado %q", sequence[i], got, sequence[i+1])
		}
	}
	if got := NextPickerMode("desconhecido"); got != PickerModeAuto {
		t.Errorf("NextPickerMode(desconhecido) = %q, esperado %q", got, PickerModeAuto)
	}

	labels := map[string]string{
		PickerModeAuto:    "Auto",
		PickerModeImage:   "📷 Foto",
		PickerModeSticker: "🏷️ Figurinha",
		PickerModeVideo:   "🎥 Vídeo",
		PickerModeGIF:     "🎞️ GIF",
		"invalido":        "Auto",
	}
	for mode, want := range labels {
		if got := PickerModeLabel(mode); got != want {
			t.Errorf("PickerModeLabel(%q) = %q, esperado %q", mode, got, want)
		}
	}
}

func TestListPickerEntries(t *testing.T) {
	dir := t.TempDir()

	if err := os.Mkdir(filepath.Join(dir, "SubPasta"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".oculta"), 0o755); err != nil {
		t.Fatal(err)
	}

	files := []struct {
		name string
		data []byte
	}{
		{"foto.png", make([]byte, 1200)},
		{"fig.webp", make([]byte, 500)},
		{"anim.gif", make([]byte, 2048)},
		{"clip.mp4", make([]byte, 3*1024*1024)},
		{"notas.txt", []byte("ignorar")},
		{".secret.png", []byte("oculto")},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), f.data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Auto sem ocultos
	entries, err := ListPickerEntries(dir, PickerModeAuto, false)
	if err != nil {
		t.Fatalf("ListPickerEntries erro: %v", err)
	}
	wantAuto := []string{"..", "SubPasta", "anim.gif", "clip.mp4", "fig.webp", "foto.png"}
	assertEntryNames(t, "auto/hidden=false", entries, wantAuto)

	// Verifica Kind
	kindMap := map[string]string{}
	for _, e := range entries {
		kindMap[e.Name] = e.Kind
	}
	if kindMap[".."] != "dir" || kindMap["SubPasta"] != "dir" {
		t.Errorf("esperado Kind=dir para pastas, obteve ..=%q SubPasta=%q", kindMap[".."], kindMap["SubPasta"])
	}
	if kindMap["foto.png"] != "image" {
		t.Errorf("foto.png Kind = %q, esperado image", kindMap["foto.png"])
	}
	if kindMap["fig.webp"] != "sticker" {
		t.Errorf("fig.webp Kind = %q, esperado sticker", kindMap["fig.webp"])
	}
	if kindMap["anim.gif"] != "gif" {
		t.Errorf("anim.gif Kind = %q, esperado gif", kindMap["anim.gif"])
	}
	if kindMap["clip.mp4"] != "video" {
		t.Errorf("clip.mp4 Kind = %q, esperado video", kindMap["clip.mp4"])
	}

	// Auto com ocultos
	entriesHidden, err := ListPickerEntries(dir, PickerModeAuto, true)
	if err != nil {
		t.Fatalf("ListPickerEntries hidden erro: %v", err)
	}
	wantAutoHidden := []string{"..", ".oculta", "SubPasta", ".secret.png", "anim.gif", "clip.mp4", "fig.webp", "foto.png"}
	assertEntryNames(t, "auto/hidden=true", entriesHidden, wantAutoHidden)

	// Filtros por modo
	cases := []struct {
		mode string
		want []string
	}{
		{PickerModeImage, []string{"..", "SubPasta", "anim.gif", "fig.webp", "foto.png"}},
		{PickerModeSticker, []string{"..", "SubPasta", "anim.gif", "clip.mp4", "fig.webp", "foto.png"}},
		{PickerModeVideo, []string{"..", "SubPasta", "anim.gif", "clip.mp4"}},
		{PickerModeGIF, []string{"..", "SubPasta", "anim.gif", "clip.mp4"}},
	}
	for _, tc := range cases {
		got, err := ListPickerEntries(dir, tc.mode, false)
		if err != nil {
			t.Fatalf("ListPickerEntries(%q) erro: %v", tc.mode, err)
		}
		assertEntryNames(t, tc.mode, got, tc.want)
	}
}

func assertEntryNames(t *testing.T, label string, entries []PickerEntry, want []string) {
	t.Helper()
	if len(entries) != len(want) {
		gotNames := make([]string, len(entries))
		for i, e := range entries {
			gotNames[i] = e.Name
		}
		t.Fatalf("%s: quantidade = %d (%v), esperado %d (%v)", label, len(entries), gotNames, len(want), want)
	}
	for i, w := range want {
		if entries[i].Name != w {
			t.Errorf("%s: entries[%d].Name = %q, esperado %q", label, i, entries[i].Name, w)
		}
	}
}

func TestRenderMediaPicker_Bounds(t *testing.T) {
	longDir := "/home/usuario/documentos/muito/profundo/pasta_com_nome_extremamente_longo_para_testar_truncamento_a_esquerda/imagens"
	entries := []PickerEntry{
		{Name: "..", Path: "/parent", IsDir: true, IsParent: true, Kind: "dir"},
		{Name: "subpasta_com_nome_gigante_demais_para_qualquer_terminal_pequeno", Path: "/parent/sub", IsDir: true, Kind: "dir"},
		{Name: "arquivo_de_imagem_com_nome_absurdamente_longo_para_estressar_a_largura_1234567890.png", Path: "/a.png", Size: 512, Kind: "image"},
		{Name: "figurinha_animada_muito_legal_do_grupo_da_familia.webp", Path: "/b.webp", Size: 12 * 1024, Kind: "sticker"},
		{Name: "video_ferias_2026_resolucao_4k_final_v2.mp4", Path: "/c.mp4", Size: 25 * 1024 * 1024, Kind: "video"},
		{Name: "reacao_engracada.gif", Path: "/d.gif", Size: 800 * 1024, Kind: "gif"},
	}

	sizes := []struct {
		w, h int
	}{
		{40, 10},
		{80, 20},
		{140, 30},
	}
	for _, sz := range sizes {
		for _, sel := range []int{0, 2, len(entries) - 1} {
			out := RenderMediaPicker(longDir, entries, sel, PickerModeAuto, false, sz.w, sz.h)
			lines := strings.Split(out, "\n")
			if len(lines) > sz.h {
				t.Errorf("%dx%d sel=%d: len(lines)=%d > height=%d", sz.w, sz.h, sel, len(lines), sz.h)
			}
			for i, line := range lines {
				if lw := lipgloss.Width(line); lw > sz.w {
					t.Errorf("%dx%d sel=%d linha %d: lipgloss.Width=%d > width=%d (%q)", sz.w, sz.h, sel, i, lw, sz.w, line)
				}
			}
		}

		// Estado vazio
		emptyOut := RenderMediaPicker(longDir, nil, 0, PickerModeImage, true, sz.w, sz.h)
		emptyLines := strings.Split(emptyOut, "\n")
		if len(emptyLines) > sz.h {
			t.Errorf("empty %dx%d: len(lines)=%d > height=%d", sz.w, sz.h, len(emptyLines), sz.h)
		}
		for i, line := range emptyLines {
			if lw := lipgloss.Width(line); lw > sz.w {
				t.Errorf("empty %dx%d linha %d: lipgloss.Width=%d > width=%d", sz.w, sz.h, i, lw, sz.w)
			}
		}
	}
}

func TestRenderFooter_SingleLineAt135And160(t *testing.T) {
	for _, w := range []int{135, 160, 200} {
		out := RenderFooter(w)
		if strings.Contains(out, "\n") && lipgloss.Height(out) > 2 {
			t.Errorf("RenderFooter(%d) quebrou além de 2 linhas (borda+texto): height=%d", w, lipgloss.Height(out))
		}
		lines := strings.Split(out, "\n")
		if len(lines) != 2 {
			t.Errorf("RenderFooter(%d): esperado 2 linhas (borda superior + atalhos), obteve %d", w, len(lines))
		}
	}
}
