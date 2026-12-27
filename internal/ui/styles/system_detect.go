package styles

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// ParseShellPalette lê arquivos de paleta em formato shell (KEY="VALUE" ou KEY=VALUE).
// Retorna ok=true se houver ao menos BG e (FG ou ACCENT).
func ParseShellPalette(content string) (Palette, bool) {
	var p Palette
	lines := strings.Split(content, "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		val = stripShellQuotes(val)

		switch strings.ToUpper(key) {
		case "THEME_NAME":
			p.Name = strings.TrimSpace(val)
		case "BG":
			if norm, ok := NormalizeHex(val); ok {
				p.BG = norm
			}
		case "DARK_BG":
			if norm, ok := NormalizeHex(val); ok {
				p.DarkBG = norm
			}
		case "LIGHTER_BG":
			if norm, ok := NormalizeHex(val); ok {
				p.LighterBG = norm
			}
		case "FG":
			if norm, ok := NormalizeHex(val); ok {
				p.FG = norm
			}
		case "MUTED":
			if norm, ok := NormalizeHex(val); ok {
				p.Muted = norm
			}
		case "ACCENT":
			if norm, ok := NormalizeHex(val); ok {
				p.Accent = norm
			}
		case "RED":
			if norm, ok := NormalizeHex(val); ok {
				p.Red = norm
			}
		case "GREEN":
			if norm, ok := NormalizeHex(val); ok {
				p.Green = norm
			}
		case "YELLOW":
			if norm, ok := NormalizeHex(val); ok {
				p.Yellow = norm
			}
		case "BLUE":
			if norm, ok := NormalizeHex(val); ok {
				p.Blue = norm
			}
		case "MAGENTA":
			if norm, ok := NormalizeHex(val); ok {
				p.Magenta = norm
			}
		case "CYAN":
			if norm, ok := NormalizeHex(val); ok {
				p.Cyan = norm
			}
		case "ORANGE":
			if norm, ok := NormalizeHex(val); ok {
				p.Orange = norm
			}
		case "BRIGHT_CYAN":
			if norm, ok := NormalizeHex(val); ok {
				p.BrightCyan = norm
			}
		}
	}

	if p.BG == "" || (p.FG == "" && p.Accent == "") {
		return Palette{}, false
	}
	return p.Normalize(), true
}

func stripShellQuotes(val string) string {
	val = strings.TrimSpace(val)
	if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
		return val[1 : len(val)-1]
	}
	for i := 1; i < len(val); i++ {
		if val[i] == '#' && (val[i-1] == ' ' || val[i-1] == '\t') {
			val = strings.TrimSpace(val[:i])
			break
		}
	}
	return val
}

// ParseAlacrittyTOML lê cores de arquivos Alacritty TOML, resolvendo imports simples quando necessário.
func ParseAlacrittyTOML(content string, baseDir string) (Palette, bool) {
	home, _ := os.UserHomeDir()
	return parseAlacrittyTOMLWithHome(content, baseDir, home, 0)
}

func parseAlacrittyTOMLWithHome(content, baseDir, homeDir string, depth int) (Palette, bool) {
	if depth > 4 {
		return Palette{}, false
	}

	var section string
	primary := map[string]string{}
	normal := map[string]string{}
	bright := map[string]string{}
	var imports []string
	inImportArray := false

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if inImportArray {
			imports = append(imports, extractQuotedStrings(line)...)
			if strings.Contains(line, "]") {
				inImportArray = false
			}
			continue
		}

		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}

		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(line[:idx]))
		val := strings.TrimSpace(line[idx+1:])

		if (section == "" || section == "general") && (key == "import" || key == "general.import") {
			imports = append(imports, extractQuotedStrings(val)...)
			if strings.Contains(val, "[") && !strings.Contains(val, "]") {
				inImportArray = true
			}
			continue
		}

		val = stripTOMLValue(val)
		norm, ok := NormalizeHex(val)
		if !ok {
			continue
		}
		switch section {
		case "colors.primary":
			primary[key] = norm
		case "colors.normal":
			normal[key] = norm
		case "colors.bright":
			bright[key] = norm
		}
	}

	bg := primary["background"]
	fg := primary["foreground"]
	if bg == "" || fg == "" {
		for _, imp := range imports {
			impPath := resolveImportPath(imp, baseDir, homeDir)
			if impPath == "" {
				continue
			}
			data, err := os.ReadFile(impPath)
			if err != nil {
				continue
			}
			if p, ok := parseAlacrittyTOMLWithHome(string(data), filepath.Dir(impPath), homeDir, depth+1); ok {
				if p.Name == "" || p.Name == "Alacritty" || p.Name == WhatsAppDarkPalette().Name || p.Name == WhatsAppLightPalette().Name {
					base := strings.TrimSuffix(filepath.Base(impPath), filepath.Ext(impPath))
					if base != "" {
						p.Name = base
					}
				}
				return p, true
			}
		}
		return Palette{}, false
	}

	p := Palette{
		Name:       "Alacritty",
		Source:     "alacritty",
		BG:         bg,
		FG:         fg,
		Red:        normal["red"],
		Green:      normal["green"],
		Yellow:     normal["yellow"],
		Blue:       normal["blue"],
		Magenta:    normal["magenta"],
		Cyan:       normal["cyan"],
		BrightCyan: bright["cyan"],
		Accent:     firstNonEmpty(bright["green"], normal["green"], bright["blue"], normal["blue"], bright["cyan"], normal["cyan"]),
		Muted:      firstNonEmpty(bright["black"], normal["white"]),
	}
	if p.BrightCyan == "" {
		p.BrightCyan = p.Cyan
	}
	return p.Normalize(), true
}

func extractQuotedStrings(s string) []string {
	var out []string
	for i := 0; i < len(s); i++ {
		if s[i] == '#' {
			break
		}
		if s[i] == '"' || s[i] == '\'' {
			q := s[i]
			end := strings.IndexByte(s[i+1:], q)
			if end >= 0 {
				item := strings.TrimSpace(s[i+1 : i+1+end])
				if item != "" {
					out = append(out, item)
				}
				i += end + 1
			}
		}
	}
	return out
}

func stripTOMLValue(val string) string {
	val = strings.TrimSpace(val)
	if len(val) >= 2 && (val[0] == '"' || val[0] == '\'') {
		q := val[0]
		if end := strings.IndexByte(val[1:], q); end >= 0 {
			return val[1 : 1+end]
		}
	}
	if idx := strings.IndexByte(val, '#'); idx > 0 {
		if val[idx-1] == ' ' || val[idx-1] == '\t' {
			val = strings.TrimSpace(val[:idx])
		}
	}
	return val
}

func resolveImportPath(imp, baseDir, homeDir string) string {
	imp = strings.TrimSpace(imp)
	if imp == "" {
		return ""
	}
	if strings.HasPrefix(imp, "~/") {
		if homeDir == "" {
			return ""
		}
		return filepath.Join(homeDir, imp[2:])
	}
	if filepath.IsAbs(imp) {
		return imp
	}
	if baseDir == "" {
		return ""
	}
	return filepath.Join(baseDir, imp)
}

// ParsePywalJSON lê o formato ~/.cache/wal/colors.json.
func ParsePywalJSON(data []byte) (Palette, bool) {
	var doc struct {
		Special struct {
			Background string `json:"background"`
			Foreground string `json:"foreground"`
		} `json:"special"`
		Colors map[string]string `json:"colors"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return Palette{}, false
	}

	bg, okBG := NormalizeHex(doc.Special.Background)
	fg, okFG := NormalizeHex(doc.Special.Foreground)
	if !okBG {
		bg, okBG = NormalizeHex(doc.Colors["color0"])
	}
	if !okFG {
		fg, okFG = NormalizeHex(doc.Colors["color15"])
		if !okFG {
			fg, okFG = NormalizeHex(doc.Colors["color7"])
		}
	}
	if !okBG || !okFG {
		return Palette{}, false
	}

	colorOrEmpty := func(k string) string {
		if norm, ok := NormalizeHex(doc.Colors[k]); ok {
			return norm
		}
		return ""
	}

	c1 := colorOrEmpty("color1")
	c2 := colorOrEmpty("color2")
	c3 := colorOrEmpty("color3")
	c4 := colorOrEmpty("color4")
	c5 := colorOrEmpty("color5")
	c6 := colorOrEmpty("color6")
	c8 := colorOrEmpty("color8")
	c14 := colorOrEmpty("color14")

	p := Palette{
		Name:       "Pywal",
		Source:     "pywal",
		BG:         bg,
		FG:         fg,
		Muted:      c8,
		Red:        c1,
		Green:      c2,
		Yellow:     c3,
		Blue:       c4,
		Magenta:    c5,
		Cyan:       c6,
		BrightCyan: firstNonEmpty(c14, c6),
		Accent:     firstNonEmpty(c2, c4, c6, c5),
	}
	return p.Normalize(), true
}

// ParseGTKCSS lê diretivas @define-color de arquivos GTK 4/3 CSS.
func ParseGTKCSS(cssContent, settingsContent string) (Palette, bool) {
	defs := map[string]string{}
	for _, rawLine := range strings.Split(cssContent, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.HasPrefix(line, "@define-color ") {
			continue
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "@define-color "))
		rest = strings.TrimSuffix(rest, ";")
		fields := strings.Fields(rest)
		if len(fields) < 2 {
			continue
		}
		name := strings.ToLower(fields[0])
		if norm, ok := NormalizeHex(fields[1]); ok {
			defs[name] = norm
		}
	}

	bg := firstNonEmpty(defs["window_bg_color"], defs["theme_bg_color"], defs["view_bg_color"])
	fg := firstNonEmpty(defs["window_fg_color"], defs["theme_fg_color"], defs["view_fg_color"])
	accent := firstNonEmpty(defs["accent_color"], defs["accent_bg_color"], defs["theme_selected_bg_color"])
	if bg == "" || (fg == "" && accent == "") {
		return Palette{}, false
	}

	lighterBG := firstNonEmpty(defs["card_bg_color"], defs["view_bg_color"], defs["headerbar_bg_color"])
	p := Palette{
		Name:      "GTK",
		Source:    "gtk",
		BG:        bg,
		LighterBG: lighterBG,
		FG:        fg,
		Accent:    accent,
	}
	_ = settingsContent
	return p.Normalize(), true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func defaultHomeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return h
}

// DetectSystemTheme detecta a paleta ativa do sistema operacional seguindo ordem de prioridade.
func DetectSystemTheme() Palette {
	return detectSystemThemeFrom(defaultHomeDir(), os.Getenv)
}

func detectSystemThemeFrom(homeDir string, getenv func(string) string) Palette {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}

	// 1. Arquivo explícito via ZAP_THEME_FILE
	if themeFile := strings.TrimSpace(getenv("ZAP_THEME_FILE")); themeFile != "" {
		if p, ok := readThemeFile(themeFile, homeDir); ok {
			if p.Source == "" || p.Source == "whatsapp-dark" || p.Source == "whatsapp-light" {
				p.Source = "file"
			}
			return p
		}
	}

	// 2. Omarchy (~/.config/omarchy/current/colors.sh)
	if homeDir != "" {
		omarchyColors := filepath.Join(homeDir, ".config", "omarchy", "current", "colors.sh")
		if data, err := os.ReadFile(omarchyColors); err == nil {
			if p, ok := ParseShellPalette(string(data)); ok {
				p.Source = "omarchy"
				if p.Name == "" || p.Name == "Alacritty" || p.Name == WhatsAppDarkPalette().Name || p.Name == WhatsAppLightPalette().Name {
					nameFile := filepath.Join(homeDir, ".config", "omarchy", "current", "theme.name")
					if nameBytes, err := os.ReadFile(nameFile); err == nil {
						if name := strings.TrimSpace(string(nameBytes)); name != "" {
							p.Name = name
						}
					}
					if p.Name == "" || p.Name == "Alacritty" || p.Name == WhatsAppDarkPalette().Name || p.Name == WhatsAppLightPalette().Name {
						p.Name = "Omarchy"
					}
				}
				return p.Normalize()
			}
		}

		// 3. Alacritty
		for _, rel := range []string{
			filepath.Join(".config", "alacritty", "theme.toml"),
			filepath.Join(".config", "alacritty", "alacritty.toml"),
		} {
			path := filepath.Join(homeDir, rel)
			if data, err := os.ReadFile(path); err == nil {
				if p, ok := parseAlacrittyTOMLWithHome(string(data), filepath.Dir(path), homeDir, 0); ok {
					p.Source = "alacritty"
					return p.Normalize()
				}
			}
		}

		// 4. Pywal
		pywalPath := filepath.Join(homeDir, ".cache", "wal", "colors.json")
		if data, err := os.ReadFile(pywalPath); err == nil {
			if p, ok := ParsePywalJSON(data); ok {
				p.Source = "pywal"
				return p.Normalize()
			}
		}

		// 5. GTK 4/3
		for _, rel := range []string{
			filepath.Join(".config", "gtk-4.0", "gtk.css"),
			filepath.Join(".config", "gtk-3.0", "gtk.css"),
		} {
			path := filepath.Join(homeDir, rel)
			if data, err := os.ReadFile(path); err == nil {
				settingsPath := filepath.Join(filepath.Dir(path), "settings.ini")
				settingsBytes, _ := os.ReadFile(settingsPath)
				if p, ok := ParseGTKCSS(string(data), string(settingsBytes)); ok {
					p.Source = "gtk"
					return p.Normalize()
				}
			}
		}
	}

	// 6. Fallback Dark/Light via COLORFGBG ou lipgloss.HasDarkBackground()
	if colorFGBG := strings.TrimSpace(getenv("COLORFGBG")); colorFGBG != "" {
		parts := strings.Split(colorFGBG, ";")
		if len(parts) >= 2 {
			if bgIdx, err := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1])); err == nil {
				if bgIdx >= 7 {
					return WhatsAppLightPalette()
				}
				return WhatsAppDarkPalette()
			}
		}
	}

	if lipgloss.HasDarkBackground() {
		return WhatsAppDarkPalette()
	}
	return WhatsAppLightPalette()
}

func readThemeFile(path, homeDir string) (Palette, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Palette{}, false
	}
	content := string(data)
	dir := filepath.Dir(path)

	if p, ok := ParseShellPalette(content); ok {
		p.Source = "file"
		return p, true
	}
	if p, ok := parseAlacrittyTOMLWithHome(content, dir, homeDir, 0); ok {
		p.Source = "file"
		return p, true
	}
	if p, ok := ParsePywalJSON(data); ok {
		p.Source = "file"
		return p, true
	}
	if p, ok := ParseGTKCSS(content, ""); ok {
		p.Source = "file"
		return p, true
	}
	return Palette{}, false
}

// ResolveTheme resolve o nome de tema configurado para uma Palette.
func ResolveTheme(mode string) (Palette, error) {
	return resolveThemeFrom(mode, defaultHomeDir(), os.Getenv)
}

func resolveThemeFrom(mode, homeDir string, getenv func(string) string) (Palette, error) {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	switch normalized {
	case "", "system", "auto", "sistema":
		return detectSystemThemeFrom(homeDir, getenv), nil
	case "whatsapp", "whatsapp-dark", "classic", "dark":
		return WhatsAppDarkPalette(), nil
	case "whatsapp-light", "light":
		return WhatsAppLightPalette(), nil
	}

	rawName := strings.TrimSpace(mode)
	if strings.ContainsAny(rawName, `/\`) || rawName == "." || rawName == ".." {
		return Palette{}, fmt.Errorf("invalid theme name %q; valid options: %s", mode, strings.Join(listAvailableThemesFrom(homeDir), ", "))
	}

	if homeDir != "" {
		themesDir := filepath.Clean(filepath.Join(homeDir, ".config", "omarchy", "themes"))
		candidateDir := filepath.Clean(filepath.Join(themesDir, rawName))
		if strings.HasPrefix(candidateDir, themesDir+string(os.PathSeparator)) {
			palettePath := filepath.Join(candidateDir, "palette.env")
			if data, err := os.ReadFile(palettePath); err == nil {
				if p, ok := ParseShellPalette(string(data)); ok {
					p.Source = "omarchy"
					if p.Name == "" || p.Name == "Alacritty" || p.Name == WhatsAppDarkPalette().Name || p.Name == WhatsAppLightPalette().Name {
						p.Name = rawName
					}
					return p.Normalize(), nil
				}
			}
		}
	}

	return Palette{}, fmt.Errorf("theme %q not found; valid options: %s", mode, strings.Join(listAvailableThemesFrom(homeDir), ", "))
}

// ListAvailableThemes lista os temas embutidos seguidos dos temas Omarchy disponíveis com palette.env.
func ListAvailableThemes() []string {
	return listAvailableThemesFrom(defaultHomeDir())
}

func listAvailableThemesFrom(homeDir string) []string {
	themes := []string{"system", "whatsapp", "whatsapp-light"}
	if homeDir == "" {
		return themes
	}

	themesDir := filepath.Join(homeDir, ".config", "omarchy", "themes")
	entries, err := os.ReadDir(themesDir)
	if err != nil {
		return themes
	}

	var extras []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		palettePath := filepath.Join(themesDir, entry.Name(), "palette.env")
		if info, err := os.Stat(palettePath); err == nil && !info.IsDir() {
			extras = append(extras, entry.Name())
		}
	}
	sort.Strings(extras)
	return append(themes, extras...)
}

// SystemThemeFingerprint gera uma impressão digital determinística baseada em stat dos arquivos candidatos.
func SystemThemeFingerprint() string {
	return systemThemeFingerprintFrom(defaultHomeDir(), os.Getenv)
}

func systemThemeFingerprintFrom(homeDir string, getenv func(string) string) string {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}

	var candidates []string
	if themeFile := strings.TrimSpace(getenv("ZAP_THEME_FILE")); themeFile != "" {
		candidates = append(candidates, themeFile)
	}
	if homeDir != "" {
		candidates = append(candidates,
			filepath.Join(homeDir, ".config", "omarchy", "current", "colors.sh"),
			filepath.Join(homeDir, ".config", "omarchy", "current", "theme.name"),
			filepath.Join(homeDir, ".config", "alacritty", "theme.toml"),
			filepath.Join(homeDir, ".cache", "wal", "colors.json"),
			filepath.Join(homeDir, ".config", "gtk-4.0", "gtk.css"),
			filepath.Join(homeDir, ".config", "gtk-3.0", "gtk.css"),
		)
	}

	var parts []string
	for _, path := range candidates {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s|%d|%d", path, info.ModTime().UnixNano(), info.Size()))
	}
	return strings.Join(parts, ";")
}
