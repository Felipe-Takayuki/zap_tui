package styles

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Palette representa um esquema completo de cores para o tema da interface.
type Palette struct {
	Name       string
	Source     string // "omarchy", "alacritty", "pywal", "gtk", "file", "whatsapp-dark", "whatsapp-light"
	IsLight    bool
	BG         string
	DarkBG     string
	LighterBG  string
	FG         string
	Muted      string
	Accent     string
	Green      string
	Red        string
	Yellow     string
	Blue       string
	Magenta    string
	Cyan       string
	Orange     string
	BrightCyan string
}

// WhatsAppDarkPalette retorna a paleta clássica escura do WhatsApp.
func WhatsAppDarkPalette() Palette {
	return Palette{
		Name:       "WhatsApp Dark",
		Source:     "whatsapp-dark",
		IsLight:    false,
		BG:         "#111B21",
		DarkBG:     "#182229",
		LighterBG:  "#202C33",
		FG:         "#E9EDEF",
		Muted:      "#8696A0",
		Accent:     "#25D366",
		Green:      "#10B981",
		Red:        "#EF4444",
		Yellow:     "#F59E0B",
		Blue:       "#34B7F1",
		Magenta:    "#E542A3",
		Cyan:       "#53BDEB",
		Orange:     "#FFA938",
		BrightCyan: "#53BDEB",
	}
}

// WhatsAppLightPalette retorna a paleta clara inspirada no WhatsApp Web.
func WhatsAppLightPalette() Palette {
	return Palette{
		Name:       "WhatsApp Light",
		Source:     "whatsapp-light",
		IsLight:    true,
		BG:         "#EFEAE2",
		DarkBG:     "#E2DDD5",
		LighterBG:  "#FFFFFF",
		FG:         "#111B21",
		Muted:      "#667781",
		Accent:     "#008069",
		Green:      "#00A884",
		Red:        "#DC2626",
		Yellow:     "#D97706",
		Blue:       "#027EB5",
		Magenta:    "#C026D3",
		Cyan:       "#0284C7",
		Orange:     "#EA580C",
		BrightCyan: "#0369A1",
	}
}

// NormalizeHex aceita "#RRGGBB", "RRGGBB", "0xRRGGBB" ou "#RGB" e retorna "#RRGGBB" uppercase.
func NormalizeHex(s string) (string, bool) {
	v := strings.TrimSpace(s)
	v = strings.Trim(v, `"'`)
	v = strings.TrimSpace(v)
	if v == "" {
		return "", false
	}

	switch {
	case strings.HasPrefix(v, "#"):
		v = v[1:]
	case strings.HasPrefix(v, "0x") || strings.HasPrefix(v, "0X"):
		v = v[2:]
	}

	if len(v) == 3 {
		v = string([]byte{v[0], v[0], v[1], v[1], v[2], v[2]})
	}
	if len(v) != 6 {
		return "", false
	}
	for i := 0; i < 6; i++ {
		c := v[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return "", false
		}
	}
	return "#" + strings.ToUpper(v), true
}

// ParseHexRGB converte uma cor hex para componentes R, G, B (0..255).
func ParseHexRGB(hex string) (uint8, uint8, uint8, bool) {
	norm, ok := NormalizeHex(hex)
	if !ok {
		return 0, 0, 0, false
	}
	r, errR := strconv.ParseUint(norm[1:3], 16, 8)
	g, errG := strconv.ParseUint(norm[3:5], 16, 8)
	b, errB := strconv.ParseUint(norm[5:7], 16, 8)
	if errR != nil || errG != nil || errB != nil {
		return 0, 0, 0, false
	}
	return uint8(r), uint8(g), uint8(b), true
}

// FormatHexRGB formata componentes R, G, B em "#RRGGBB" uppercase.
func FormatHexRGB(r, g, b uint8) string {
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func linearizeChannel(v uint8) float64 {
	s := float64(v) / 255.0
	if s <= 0.03928 {
		return s / 12.92
	}
	return math.Pow((s+0.055)/1.055, 2.4)
}

// RelativeLuminance calcula a luminância relativa sRGB segundo WCAG 2.1.
func RelativeLuminance(hex string) float64 {
	r, g, b, ok := ParseHexRGB(hex)
	if !ok {
		return 0
	}
	rl := linearizeChannel(r)
	gl := linearizeChannel(g)
	bl := linearizeChannel(b)
	return 0.2126*rl + 0.7152*gl + 0.0722*bl
}

// ContrastRatio calcula a razão de contraste WCAG 2.1 entre duas cores hex.
func ContrastRatio(hexA, hexB string) float64 {
	la := RelativeLuminance(hexA)
	lb := RelativeLuminance(hexB)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// IsLightColor informa se a cor possui luminância relativa considerada clara.
func IsLightColor(hex string) bool {
	return RelativeLuminance(hex) > 0.42
}

// BlendHex realiza interpolação linear RGB entre hexA e hexB com ratioB em [0, 1].
func BlendHex(hexA, hexB string, ratioB float64) string {
	ra, ga, ba, okA := ParseHexRGB(hexA)
	rb, gb, bb, okB := ParseHexRGB(hexB)
	if !okA && !okB {
		return "#000000"
	}
	if !okA {
		return FormatHexRGB(rb, gb, bb)
	}
	if !okB {
		return FormatHexRGB(ra, ga, ba)
	}
	if ratioB < 0 {
		ratioB = 0
	}
	if ratioB > 1 {
		ratioB = 1
	}
	ratioA := 1.0 - ratioB
	r := uint8(math.Round(float64(ra)*ratioA + float64(rb)*ratioB))
	g := uint8(math.Round(float64(ga)*ratioA + float64(gb)*ratioB))
	b := uint8(math.Round(float64(ba)*ratioA + float64(bb)*ratioB))
	return FormatHexRGB(r, g, b)
}

// BestContrastForeground retorna o candidato (escuro ou claro) com maior contraste contra bgHex.
func BestContrastForeground(bgHex, darkCandidate, lightCandidate string) string {
	darkNorm, okD := NormalizeHex(darkCandidate)
	lightNorm, okL := NormalizeHex(lightCandidate)
	if !okD {
		darkNorm = "#111B21"
	}
	if !okL {
		lightNorm = "#FFFFFF"
	}
	if ContrastRatio(bgHex, darkNorm) >= ContrastRatio(bgHex, lightNorm) {
		return darkNorm
	}
	return lightNorm
}

// EnsureMinContrast garante uma razão mínima de contraste de fgHex sobre bgHex.
// Caso não atinja minRatio, retorna o melhor entre fallbackHex e "#FFFFFF" se for melhor que fgHex.
func EnsureMinContrast(fgHex, bgHex, fallbackHex string, minRatio float64) string {
	fgNorm, okFG := NormalizeHex(fgHex)
	if okFG && ContrastRatio(fgNorm, bgHex) >= minRatio {
		return fgNorm
	}
	best := BestContrastForeground(bgHex, fallbackHex, "#FFFFFF")
	if !okFG || ContrastRatio(best, bgHex) > ContrastRatio(fgNorm, bgHex) {
		return best
	}
	return fgNorm
}

func normalizeOrDefault(val, fallback string) string {
	if norm, ok := NormalizeHex(val); ok {
		return norm
	}
	return fallback
}

// Normalize valida campos hex e preenche valores ausentes com defaults coerentes.
func (p Palette) Normalize() Palette {
	if p.BG == "" {
		p.BG = "#111B21"
	}
	bgNorm, ok := NormalizeHex(p.BG)
	if !ok {
		bgNorm = "#111B21"
	}
	p.BG = bgNorm
	p.IsLight = IsLightColor(p.BG)

	var base Palette
	if p.IsLight {
		base = WhatsAppLightPalette()
	} else {
		base = WhatsAppDarkPalette()
	}

	if strings.TrimSpace(p.Name) == "" {
		p.Name = base.Name
	}
	if strings.TrimSpace(p.Source) == "" {
		p.Source = base.Source
	}

	p.FG = normalizeOrDefault(p.FG, base.FG)
	p.Accent = normalizeOrDefault(p.Accent, base.Accent)

	if p.IsLight {
		p.DarkBG = normalizeOrDefault(p.DarkBG, BlendHex(p.BG, "#000000", 0.08))
	} else {
		p.DarkBG = normalizeOrDefault(p.DarkBG, BlendHex(p.BG, "#000000", 0.25))
	}
	p.LighterBG = normalizeOrDefault(p.LighterBG, BlendHex(p.BG, p.FG, 0.12))
	p.Muted = normalizeOrDefault(p.Muted, BlendHex(p.BG, p.FG, 0.48))

	p.Green = normalizeOrDefault(p.Green, base.Green)
	p.Red = normalizeOrDefault(p.Red, base.Red)
	p.Yellow = normalizeOrDefault(p.Yellow, base.Yellow)
	p.Blue = normalizeOrDefault(p.Blue, base.Blue)
	p.Magenta = normalizeOrDefault(p.Magenta, base.Magenta)
	p.Cyan = normalizeOrDefault(p.Cyan, base.Cyan)
	p.Orange = normalizeOrDefault(p.Orange, base.Orange)
	p.BrightCyan = normalizeOrDefault(p.BrightCyan, p.Cyan)

	return p
}
