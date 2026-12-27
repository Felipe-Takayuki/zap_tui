package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/styles"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func makeTransparentStickerPNG8x8(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("falha ao codificar sticker PNG transparente 8x8: %v", err)
	}
	return buf.Bytes()
}

func TestModel_Theme_SlashCommands(t *testing.T) {
	t.Cleanup(func() {
		styles.ApplyPalette(styles.WhatsAppDarkPalette())
	})

	m, _, cleanup := setupTestModel(t)
	defer cleanup()

	// 1. /theme sem argumentos
	if cmd := m.handleInputSubmit("/theme"); cmd != nil {
		t.Errorf("esperava cmd nil para /theme sem argumentos")
	}
	if !strings.Contains(m.status, "🎨 Tema:") {
		t.Errorf("esperava status contendo '🎨 Tema:', obteve: %q", m.status)
	}

	// 2. /theme list e /tema lista
	for _, input := range []string{"/theme list", "/tema lista"} {
		if cmd := m.handleInputSubmit(input); cmd != nil {
			t.Errorf("esperava cmd nil para %q", input)
		}
		for _, expected := range []string{"system", "whatsapp", "whatsapp-light"} {
			if !strings.Contains(m.status, expected) {
				t.Errorf("%q: esperava status contendo %q, obteve: %q", input, expected, m.status)
			}
		}
	}

	// 3. /theme whatsapp-light
	if cmd := m.handleInputSubmit("/theme whatsapp-light"); cmd == nil {
		t.Fatalf("esperava cmd != nil para /theme whatsapp-light")
	}
	if styles.CurrentPalette.Source != "whatsapp-light" {
		t.Errorf("esperava Source 'whatsapp-light', obteve %q", styles.CurrentPalette.Source)
	}
	if m.themeWatchEnabled {
		t.Errorf("esperava m.themeWatchEnabled == false em tema manual")
	}
	if styles.ColorSentBubble != lipgloss.Color("#D9FDD3") {
		t.Errorf("esperava ColorSentBubble '#D9FDD3', obteve %q", styles.ColorSentBubble)
	}

	// 4. /theme whatsapp
	if cmd := m.handleInputSubmit("/theme whatsapp"); cmd == nil {
		t.Fatalf("esperava cmd != nil para /theme whatsapp")
	}
	if styles.CurrentPalette.Source != "whatsapp-dark" {
		t.Errorf("esperava Source 'whatsapp-dark', obteve %q", styles.CurrentPalette.Source)
	}
	if styles.ColorSentBubble != lipgloss.Color("#005C4B") {
		t.Errorf("esperava ColorSentBubble '#005C4B', obteve %q", styles.ColorSentBubble)
	}

	// 5. /theme tema-inexistente-xyz
	if cmd := m.handleInputSubmit("/theme tema-inexistente-xyz"); cmd != nil {
		t.Errorf("esperava cmd nil para tema inexistente")
	}
	if !strings.Contains(m.status, "Erro ao aplicar tema") {
		t.Errorf("esperava status contendo 'Erro ao aplicar tema', obteve: %q", m.status)
	}

	// 6. /theme system com ZAP_THEME_FILE estilo Omarchy
	themeFile := filepath.Join(t.TempDir(), "colors.sh")
	content := strings.Join([]string{
		`THEME_NAME="Catppuccin Mocha"`,
		`BG="#1e1e2e"`,
		`LIGHTER_BG="#313244"`,
		`FG="#cdd6f4"`,
		`ACCENT="#cba6f7"`,
	}, "\n") + "\n"
	if err := os.WriteFile(themeFile, []byte(content), 0o600); err != nil {
		t.Fatalf("falha ao escrever colors.sh temporário: %v", err)
	}
	t.Setenv("ZAP_THEME_FILE", themeFile)

	if cmd := m.handleInputSubmit("/theme system"); cmd == nil {
		t.Fatalf("esperava cmd != nil para /theme system")
	}
	if m.themeMode != "system" {
		t.Errorf("esperava m.themeMode == 'system', obteve %q", m.themeMode)
	}
	if !m.themeWatchEnabled {
		t.Errorf("esperava m.themeWatchEnabled == true em modo system")
	}
	if styles.CurrentPalette.Name != "Catppuccin Mocha" {
		t.Errorf("esperava CurrentPalette.Name 'Catppuccin Mocha', obteve %q", styles.CurrentPalette.Name)
	}
	if styles.ColorBorderFocus != lipgloss.Color("#CBA6F7") {
		t.Errorf("esperava ColorBorderFocus '#CBA6F7', obteve %q", styles.ColorBorderFocus)
	}

	// 7. /help menciona /theme
	if cmd := m.handleInputSubmit("/help"); cmd != nil {
		t.Errorf("esperava cmd nil para /help")
	}
	if !strings.Contains(m.status, "/theme") {
		t.Errorf("esperava /help mencionar '/theme', obteve: %q", m.status)
	}
}

func TestModel_Theme_HotReloadUpdatesBubblesAndStickers(t *testing.T) {
	t.Cleanup(func() {
		styles.ApplyPalette(styles.WhatsAppDarkPalette())
	})

	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	stickerPNG := makeTransparentStickerPNG8x8(t)
	now := time.Now()
	seedMediaChat(t, m, store, []*db.Message{
		{
			ID:             "theme-sticker-1",
			MediaType:      db.MediaTypeSticker,
			MediaMimeType:  "image/png",
			MediaThumbnail: stickerPNG,
			Text:           "Sticker",
			IsFromMe:       false,
			Timestamp:      now.Add(-2 * time.Minute),
		},
		{
			ID:        "theme-text-1",
			Text:      "Olá, testando hot-reload de tema!",
			IsFromMe:  true,
			Timestamp: now.Add(-1 * time.Minute),
		},
	})

	m.themeMode = "system"
	m.themeWatchEnabled = true
	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})

	// Aplica paleta inicial e renderiza para popular m.renderedCache
	m.applyPalette(styles.WhatsAppDarkPalette())
	_ = m.View()

	// Dispara hot-reload para Gruvbox Material
	gruvboxPalette := styles.Palette{
		Name:      "Gruvbox Material",
		Source:    "omarchy",
		BG:        "#1D2021",
		LighterBG: "#32302F",
		FG:        "#EBDBB2",
		Accent:    "#D8A657",
	}
	_, _ = m.Update(MsgSystemThemeChanged{
		Palette:     gruvboxPalette,
		Fingerprint: "fp-2",
	})

	if m.themeFingerprint != "fp-2" {
		t.Errorf("esperava m.themeFingerprint == 'fp-2', obteve %q", m.themeFingerprint)
	}
	if styles.CurrentPalette.Name != "Gruvbox Material" {
		t.Errorf("esperava CurrentPalette.Name 'Gruvbox Material', obteve %q", styles.CurrentPalette.Name)
	}
	if styles.ColorRecvBubble != lipgloss.Color("#32302F") {
		t.Errorf("esperava ColorRecvBubble '#32302F', obteve %q", styles.ColorRecvBubble)
	}

	view := m.View()
	lines := strings.Split(view, "\n")
	if len(lines) != 53 {
		t.Errorf("esperava 53 linhas após hot-reload, obteve %d", len(lines))
	}
	if w := lipgloss.Width(view); w != 231 {
		t.Errorf("esperava largura 231 após hot-reload, obteve %d", w)
	}
	for i, line := range lines {
		if lw := lipgloss.Width(line); lw > 231 {
			t.Errorf("linha %d excede 231 colunas (%d)", i, lw)
		}
	}

	// Modo manual deve ignorar MsgSystemThemeChanged
	if err := m.SetThemeMode("whatsapp"); err != nil {
		t.Fatalf("falha ao definir tema manual whatsapp: %v", err)
	}
	_, _ = m.Update(MsgSystemThemeChanged{
		Palette:     gruvboxPalette,
		Fingerprint: "fp-3",
	})
	if styles.CurrentPalette.Source != "whatsapp-dark" {
		t.Errorf("esperava que tema manual ignorasse MsgSystemThemeChanged, obteve Source %q", styles.CurrentPalette.Source)
	}
	if m.themeFingerprint == "fp-3" {
		t.Errorf("esperava que m.themeFingerprint não fosse atualizado em modo manual")
	}
}
