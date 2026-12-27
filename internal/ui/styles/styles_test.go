package styles

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestColorMathHelpers(t *testing.T) {
	hexCases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"#1a2b3c", "#1A2B3C", true},
		{"1a2b3c", "#1A2B3C", true},
		{"0x1a2b3c", "#1A2B3C", true},
		{"0Xff00aa", "#FF00AA", true},
		{"#0f8", "#00FF88", true},
		{"#12345", "", false},
		{"nope", "", false},
	}
	for _, tc := range hexCases {
		got, ok := NormalizeHex(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizeHex(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	r, g, b, ok := ParseHexRGB("#25D366")
	if !ok || r != 0x25 || g != 0xD3 || b != 0x66 {
		t.Fatalf("ParseHexRGB(#25D366) = (%d,%d,%d,%v)", r, g, b, ok)
	}
	if got := FormatHexRGB(r, g, b); got != "#25D366" {
		t.Errorf("FormatHexRGB = %q, want #25D366", got)
	}

	if got := ContrastRatio("#000000", "#FFFFFF"); got < 20.9 || got > 21.1 {
		t.Errorf("ContrastRatio(black, white) = %.2f, want ~21.0", got)
	}
	if !IsLightColor("#FFFFFF") || IsLightColor("#111B21") {
		t.Errorf("IsLightColor returned unexpected values")
	}
	if got := BlendHex("#000000", "#FFFFFF", 0.5); got != "#808080" {
		t.Errorf("BlendHex = %q, want #808080", got)
	}
	if got := BlendHex("#102030", "#AABBCC", -1); got != "#102030" {
		t.Errorf("BlendHex clamp low = %q, want #102030", got)
	}
	if got := BlendHex("#102030", "#AABBCC", 2); got != "#AABBCC" {
		t.Errorf("BlendHex clamp high = %q, want #AABBCC", got)
	}

	// Pastel accents must prefer dark foreground over white.
	if fg := BestContrastForeground("#CBA6F7", "#11111B", "#FFFFFF"); fg != "#11111B" {
		t.Errorf("BestContrastForeground(Catppuccin mauve) = %q, want #11111B", fg)
	}
	if fg := BestContrastForeground("#D8A657", "#1D2021", "#FFFFFF"); fg != "#1D2021" {
		t.Errorf("BestContrastForeground(Gruvbox yellow) = %q, want #1D2021", fg)
	}

	// EnsureMinContrast replaces low-contrast foreground.
	if fg := EnsureMinContrast("#222222", "#111B21", "#E9EDEF", 3.0); ContrastRatio(fg, "#111B21") < 3.0 {
		t.Errorf("EnsureMinContrast did not improve contrast: %q (ratio %.2f)", fg, ContrastRatio(fg, "#111B21"))
	}
}

func TestParseShellPaletteOmarchyThemes(t *testing.T) {
	themes := []struct {
		name    string
		content string
		wantBG  string
		wantAcc string
	}{
		{
			name: "Taiko Shishimai",
			content: `
THEME_NAME="Taiko Shishimai"
BG="#181212"
DARK_BG="#100B0B"
LIGHTER_BG="#271E1E"
FG="#F4E9E1"
MUTED="#A9968F"
ACCENT="#D85A4A"
RED="#E06C75"
GREEN="#7FB069"
YELLOW="#E5C07B"
BLUE="#61AFEF"
MAGENTA="#C678DD"
CYAN="#56B6C2"
ORANGE="#D19A66"
BRIGHT_CYAN="#7CD4DE"
`,
			wantBG:  "#181212",
			wantAcc: "#D85A4A",
		},
		{
			name: "Catppuccin Mocha",
			content: `
export THEME_NAME="Catppuccin Mocha"
export BG="#1e1e2e"
export FG="#cdd6f4"
export ACCENT="#cba6f7"
export GREEN="#a6e3a1"
export RED="#f38ba8"
`,
			wantBG:  "#1E1E2E",
			wantAcc: "#CBA6F7",
		},
		{
			name: "Gruvbox",
			content: `
THEME_NAME=Gruvbox
BG=#282828 # background
FG=#ebdbb2
ACCENT=#d8a657
CYAN=#89b482
`,
			wantBG:  "#282828",
			wantAcc: "#D8A657",
		},
	}

	for _, tc := range themes {
		t.Run(tc.name, func(t *testing.T) {
			p, ok := ParseShellPalette(tc.content)
			if !ok {
				t.Fatalf("ParseShellPalette failed for %s", tc.name)
			}
			if p.BG != tc.wantBG || p.Accent != tc.wantAcc {
				t.Errorf("got BG=%s Accent=%s, want BG=%s Accent=%s", p.BG, p.Accent, tc.wantBG, tc.wantAcc)
			}
			if p.Name != tc.name {
				t.Errorf("got Name=%q, want %q", p.Name, tc.name)
			}
			if p.DarkBG == "" || p.LighterBG == "" || p.Muted == "" || p.BrightCyan == "" {
				t.Errorf("expected Normalize to fill derived fields, got %+v", p)
			}
		})
	}
}

func TestParseAlacrittyTOML(t *testing.T) {
	tomlDirect := `
[colors.primary]
background = "#1e1e2e"
foreground = "#cdd6f4"

[colors.normal]
black = "#45475a"
red = "#f38ba8"
green = "#a6e3a1"
yellow = "#f9e2af"
blue = "#89b4fa"
magenta = "#f5c2e7"
cyan = "#94e2d5"
white = "#bac2de"

[colors.bright]
black = "#585b70"
cyan = "#89dceb"
`
	p, ok := ParseAlacrittyTOML(tomlDirect, "")
	if !ok {
		t.Fatalf("ParseAlacrittyTOML direct failed")
	}
	if p.BG != "#1E1E2E" || p.FG != "#CDD6F4" || p.BrightCyan != "#89DCEB" {
		t.Errorf("unexpected palette: %+v", p)
	}

	// Test import resolution
	tmp := t.TempDir()
	imported := filepath.Join(tmp, "theme.toml")
	if err := os.WriteFile(imported, []byte(tomlDirect), 0o644); err != nil {
		t.Fatal(err)
	}
	mainTOML := `
[general]
import = [
  "theme.toml",
]
`
	pImp, ok := ParseAlacrittyTOML(mainTOML, tmp)
	if !ok {
		t.Fatalf("ParseAlacrittyTOML import failed")
	}
	if pImp.BG != "#1E1E2E" || pImp.Name != "theme" {
		t.Errorf("unexpected imported palette: %+v", pImp)
	}
}

func TestParsePywalJSON(t *testing.T) {
	data := []byte(`{
		"special": {
			"background": "#0f111a",
			"foreground": "#a6accd"
		},
		"colors": {
			"color0": "#0f111a",
			"color1": "#ff5370",
			"color2": "#c3e88d",
			"color3": "#ffcb6b",
			"color4": "#82aaff",
			"color5": "#c792ea",
			"color6": "#89ddff",
			"color8": "#464b5d",
			"color14": "#9ef0ff"
		}
	}`)
	p, ok := ParsePywalJSON(data)
	if !ok {
		t.Fatalf("ParsePywalJSON failed")
	}
	if p.BG != "#0F111A" || p.FG != "#A6ACCD" || p.Accent != "#C3E88D" || p.BrightCyan != "#9EF0FF" {
		t.Errorf("unexpected pywal palette: %+v", p)
	}
}

func TestParseGTKCSS(t *testing.T) {
	css := `
@define-color accent_color #3584e4;
@define-color window_bg_color #fafafa;
@define-color window_fg_color #1e1e1e;
@define-color card_bg_color #ffffff;
`
	p, ok := ParseGTKCSS(css, "")
	if !ok {
		t.Fatalf("ParseGTKCSS failed")
	}
	if !p.IsLight || p.BG != "#FAFAFA" || p.FG != "#1E1E1E" || p.Accent != "#3584E4" || p.LighterBG != "#FFFFFF" {
		t.Errorf("unexpected GTK palette: %+v", p)
	}
}

func TestApplyPaletteContrast(t *testing.T) {
	t.Cleanup(func() {
		ApplyPalette(WhatsAppDarkPalette())
	})

	cases := []struct {
		name string
		p    Palette
	}{
		{"whatsapp-dark", WhatsAppDarkPalette()},
		{"whatsapp-light", WhatsAppLightPalette()},
		{
			"catppuccin-pastel",
			Palette{
				Name:   "Catppuccin Mocha",
				Source: "omarchy",
				BG:     "#1E1E2E",
				FG:     "#CDD6F4",
				Accent: "#CBA6F7",
				Cyan:   "#94E2D5",
			},
		},
		{
			"gruvbox-pastel",
			Palette{
				Name:   "Gruvbox",
				Source: "omarchy",
				BG:     "#282828",
				FG:     "#EBDBB2",
				Accent: "#D8A657",
				Cyan:   "#89B482",
			},
		},
		{
			"light-system",
			Palette{
				Name:   "Light System",
				Source: "gtk",
				BG:     "#F5F5F5",
				FG:     "#1A1A1A",
				Accent: "#2E7D32",
				Cyan:   "#0288D1",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ApplyPalette(tc.p)
			if len(GroupSenderColors) < 8 {
				t.Errorf("expected at least 8 GroupSenderColors, got %d", len(GroupSenderColors))
			}

			if fg, ok := colorString(TabActiveStyle.GetForeground()); ok {
				if bg, okBG := colorString(TabActiveStyle.GetBackground()); okBG {
					if ratio := ContrastRatio(fg, bg); ratio < 4.5 {
						t.Errorf("TabActiveStyle low contrast %.2f (fg=%s bg=%s)", ratio, fg, bg)
					}
				}
			}
			if fg, ok := colorString(BadgeStyle.GetForeground()); ok {
				if bg, okBG := colorString(BadgeStyle.GetBackground()); okBG {
					if ratio := ContrastRatio(fg, bg); ratio < 4.5 {
						t.Errorf("BadgeStyle low contrast %.2f (fg=%s bg=%s)", ratio, fg, bg)
					}
				}
			}
			if fg, ok := colorString(TickReadStyle.GetForeground()); ok {
				if bg, okBG := colorString(SentMessageBubble.GetBackground()); okBG {
					if ratio := ContrastRatio(fg, bg); ratio < 3.0 {
						t.Errorf("TickReadStyle low contrast %.2f (fg=%s bg=%s)", ratio, fg, bg)
					}
				}
			}
		})
	}
}

func colorString(c interface{}) (string, bool) {
	if c == nil {
		return "", false
	}
	s := reflect.ValueOf(c)
	if s.Kind() != reflect.String {
		return "", false
	}
	val := s.String()
	return val, val != ""
}

func TestDetectSystemThemePriorityAndFingerprint(t *testing.T) {
	home := t.TempDir()
	env := map[string]string{}
	getenv := func(k string) string { return env[k] }

	write := func(rel, content string) string {
		full := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return full
	}

	// Only GTK present
	gtkPath := write(".config/gtk-4.0/gtk.css", "@define-color window_bg_color #fafafa;\n@define-color window_fg_color #111111;\n@define-color accent_color #3584e4;\n")
	if p := detectSystemThemeFrom(home, getenv); p.Source != "gtk" || !p.IsLight {
		t.Fatalf("expected gtk theme, got %+v", p)
	}

	// Add Pywal -> beats GTK
	write(".cache/wal/colors.json", `{"special":{"background":"#111122","foreground":"#eeeeff"},"colors":{"color2":"#44aa88"}}`)
	if p := detectSystemThemeFrom(home, getenv); p.Source != "pywal" || p.BG != "#111122" {
		t.Fatalf("expected pywal theme, got %+v", p)
	}

	// Add Alacritty -> beats Pywal
	write(".config/alacritty/theme.toml", "[colors.primary]\nbackground = \"#221122\"\nforeground = \"#ffeedd\"\n")
	if p := detectSystemThemeFrom(home, getenv); p.Source != "alacritty" || p.BG != "#221122" {
		t.Fatalf("expected alacritty theme, got %+v", p)
	}

	// Add Omarchy -> beats Alacritty
	colorsPath := write(".config/omarchy/current/colors.sh", "BG=\"#181212\"\nFG=\"#F4E9E1\"\nACCENT=\"#D85A4A\"\n")
	write(".config/omarchy/current/theme.name", "Taiko Shishimai\n")
	if p := detectSystemThemeFrom(home, getenv); p.Source != "omarchy" || p.Name != "Taiko Shishimai" {
		t.Fatalf("expected omarchy theme, got %+v", p)
	}

	// Add ZAP_THEME_FILE -> beats Omarchy
	customFile := write("custom.env", "THEME_NAME=\"Custom\"\nBG=\"#010203\"\nFG=\"#FFFFFF\"\nACCENT=\"#00FF00\"\n")
	env["ZAP_THEME_FILE"] = customFile
	if p := detectSystemThemeFrom(home, getenv); p.Source != "file" || p.Name != "Custom" {
		t.Fatalf("expected file theme, got %+v", p)
	}

	// Fingerprint detects file modification
	fp1 := systemThemeFingerprintFrom(home, getenv)
	if !strings.Contains(fp1, customFile) || !strings.Contains(fp1, colorsPath) || !strings.Contains(fp1, gtkPath) {
		t.Fatalf("fingerprint missing expected paths: %q", fp1)
	}
	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(colorsPath, []byte("BG=\"#181212\"\nFG=\"#F4E9E1\"\nACCENT=\"#E07060\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fp2 := systemThemeFingerprintFrom(home, getenv)
	if fp1 == fp2 {
		t.Fatalf("expected fingerprint to change after file update")
	}

	// ResolveTheme and ListAvailableThemes
	write(".config/omarchy/themes/nord/palette.env", "BG=\"#2E3440\"\nFG=\"#ECEFF4\"\nACCENT=\"#88C0D0\"\n")
	avail := listAvailableThemesFrom(home)
	wantAvail := []string{"system", "whatsapp", "whatsapp-light", "nord"}
	if !reflect.DeepEqual(avail, wantAvail) {
		t.Errorf("listAvailableThemesFrom = %v, want %v", avail, wantAvail)
	}
	if p, err := resolveThemeFrom("nord", home, getenv); err != nil || p.BG != "#2E3440" {
		t.Errorf("resolveThemeFrom(nord) = (%+v, %v)", p, err)
	}
	if _, err := resolveThemeFrom("../evil", home, getenv); err == nil {
		t.Errorf("expected error for path traversal theme name")
	}
}
