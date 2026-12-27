package components

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"zap_tui/internal/ui/styles"

	"github.com/charmbracelet/lipgloss"
)

const (
	PickerModeAuto    = "auto"
	PickerModeImage   = "image"
	PickerModeSticker = "sticker"
	PickerModeVideo   = "video"
	PickerModeGIF     = "gif"
)

// PickerEntry representa um arquivo ou diretório exibido no seletor de mídias.
type PickerEntry struct {
	Name     string
	Path     string
	IsDir    bool
	IsParent bool
	Size     int64
	Kind     string // "dir", "image", "sticker", "video", "gif"
}

// NextPickerMode cicla os modos de filtro do seletor de mídias.
func NextPickerMode(cur string) string {
	switch cur {
	case PickerModeAuto:
		return PickerModeImage
	case PickerModeImage:
		return PickerModeSticker
	case PickerModeSticker:
		return PickerModeVideo
	case PickerModeVideo:
		return PickerModeGIF
	case PickerModeGIF:
		return PickerModeAuto
	default:
		return PickerModeAuto
	}
}

// PickerModeLabel retorna o rótulo amigável para exibição do modo atual.
func PickerModeLabel(mode string) string {
	switch mode {
	case PickerModeImage:
		return "📷 Foto"
	case PickerModeSticker:
		return "🏷️ Figurinha"
	case PickerModeVideo:
		return "🎥 Vídeo"
	case PickerModeGIF:
		return "🎞️ GIF"
	default:
		return "Auto"
	}
}

// DefaultPickerStartDir retorna a primeira pasta padrão existente para iniciar o seletor.
func DefaultPickerStartDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	candidates := []string{
		filepath.Join(home, "Pictures"),
		filepath.Join(home, "Imagens"),
		filepath.Join(home, "Downloads"),
		home,
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			return c
		}
	}
	return "."
}

var (
	pickerExtAuto = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".bmp": true, ".webp": true,
		".gif": true, ".mp4": true, ".m4v": true, ".mov": true, ".webm": true,
		".mkv": true, ".3gp": true, ".avi": true,
	}
	pickerExtImage = map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".bmp": true, ".webp": true, ".gif": true,
	}
	pickerExtSticker = map[string]bool{
		".webp": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
		".mp4": true, ".webm": true,
	}
	pickerExtVideo = map[string]bool{
		".mp4": true, ".m4v": true, ".mov": true, ".webm": true,
		".mkv": true, ".3gp": true, ".avi": true, ".gif": true,
	}
	pickerExtGIF = map[string]bool{
		".gif": true, ".mp4": true, ".webm": true,
	}
)

func pickerAllowedExts(mode string) map[string]bool {
	switch mode {
	case PickerModeImage:
		return pickerExtImage
	case PickerModeSticker:
		return pickerExtSticker
	case PickerModeVideo:
		return pickerExtVideo
	case PickerModeGIF:
		return pickerExtGIF
	default:
		return pickerExtAuto
	}
}

func classifyPickerExt(ext string) string {
	switch ext {
	case ".webp":
		return "sticker"
	case ".gif":
		return "gif"
	case ".mp4", ".m4v", ".mov", ".webm", ".mkv", ".3gp", ".avi":
		return "video"
	default:
		return "image"
	}
}

// ListPickerEntries lista diretórios e arquivos de mídia compatíveis com o modo escolhido.
func ListPickerEntries(dir, mode string, showHidden bool) ([]PickerEntry, error) {
	dir = filepath.Clean(dir)
	dirEntries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var result []PickerEntry
	if parent := filepath.Dir(dir); parent != dir {
		result = append(result, PickerEntry{
			Name:     "..",
			Path:     parent,
			IsDir:    true,
			IsParent: true,
			Kind:     "dir",
		})
	}

	allowed := pickerAllowedExts(mode)
	var dirs []PickerEntry
	var files []PickerEntry

	for _, de := range dirEntries {
		name := de.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}

		fullPath := filepath.Join(dir, name)
		isDir := de.IsDir()
		var size int64

		if isDir {
			dirs = append(dirs, PickerEntry{
				Name:  name,
				Path:  fullPath,
				IsDir: true,
				Kind:  "dir",
			})
			continue
		}

		// Verifica symlinks que possam apontar para diretório ou arquivo regular.
		if de.Type()&os.ModeSymlink != 0 {
			info, statErr := os.Stat(fullPath)
			if statErr != nil {
				continue
			}
			if info.IsDir() {
				dirs = append(dirs, PickerEntry{
					Name:  name,
					Path:  fullPath,
					IsDir: true,
					Kind:  "dir",
				})
				continue
			}
			size = info.Size()
		}

		ext := strings.ToLower(filepath.Ext(name))
		if !allowed[ext] {
			continue
		}

		if size == 0 {
			if info, infoErr := de.Info(); infoErr == nil {
				size = info.Size()
			}
		}

		files = append(files, PickerEntry{
			Name:  name,
			Path:  fullPath,
			IsDir: false,
			Size:  size,
			Kind:  classifyPickerExt(ext),
		})
	}

	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name)
	})
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})

	result = append(result, dirs...)
	result = append(result, files...)
	return result, nil
}

// RenderMediaPicker renderiza o seletor interativo de mídias respeitando estritamente width e height.
func RenderMediaPicker(dir string, entries []PickerEntry, selectedIdx int, mode string, showHidden bool, width, height int) string {
	if width < 10 {
		width = 10
	}
	if height < 3 {
		height = 3
	}

	// Linha 1: título + chip de modo
	title := styles.ContactHeaderStyle.Render("📎 Anexar Mídia")
	modeChip := styles.ShortcutKeyStyle.Render(fmt.Sprintf("[Modo: %s]", PickerModeLabel(mode)))
	headerLine := title + "  " + modeChip
	if lipgloss.Width(headerLine) > width {
		headerLine = truncateDisplay(fmt.Sprintf("📎 Anexar Mídia [%s]", PickerModeLabel(mode)), width)
		headerLine = styles.ContactHeaderStyle.MaxWidth(width).MaxHeight(1).Render(headerLine)
	} else {
		headerLine = lipgloss.NewStyle().Width(width).MaxWidth(width).MaxHeight(1).Render(headerLine)
	}

	// Linha 2: caminho atual (truncado à esquerda) + contagem de itens
	countLabel := fmt.Sprintf(" (%d)", len(entries))
	if len(entries) == 1 {
		countLabel = " (1 item)"
	} else {
		countLabel = fmt.Sprintf(" (%d itens)", len(entries))
	}
	maxPathW := width - 14
	if maxPathW < 4 {
		maxPathW = width - lipgloss.Width(countLabel)
		if maxPathW < 1 {
			maxPathW = 1
		}
	}
	cleanDir := filepath.Clean(dir)
	pathStr := truncateLeftDisplay(cleanDir, maxPathW)
	pathLineRaw := pathStr + countLabel
	if lipgloss.Width(pathLineRaw) > width {
		pathLineRaw = truncateLeftDisplay(cleanDir, width)
	}
	pathLine := styles.ChatPreviewStyle.MaxWidth(width).MaxHeight(1).Render(pathLineRaw)

	// Linha 3: ajuda compacta
	hiddenHint := "[.] Ocultos"
	if showHidden {
		hiddenHint = "[.] Ocultos: ON"
	}
	helpRaw := fmt.Sprintf("[↑/↓] Nav • [Enter] Abrir/Anexar • [⌫] Subir • [t] Modo • %s • [Esc] Fechar", hiddenHint)
	if lipgloss.Width(helpRaw) > width {
		helpRaw = truncateDisplay(helpRaw, width)
	}
	helpLine := styles.ChatPreviewStyle.MaxWidth(width).MaxHeight(1).Render(helpRaw)

	lines := make([]string, 0, height)
	lines = append(lines, headerLine, pathLine, helpLine)

	listHeight := height - 3
	if listHeight > 0 {
		if len(entries) == 0 {
			emptyText := truncateDisplay("Nenhuma mídia compatível encontrada nesta pasta.", width)
			lines = append(lines, styles.ChatPreviewStyle.MaxWidth(width).MaxHeight(1).Render(emptyText))
		} else {
			if selectedIdx < 0 {
				selectedIdx = 0
			}
			if selectedIdx >= len(entries) {
				selectedIdx = len(entries) - 1
			}

			start := 0
			end := len(entries)
			if len(entries) > listHeight {
				start = selectedIdx - listHeight/2
				if start < 0 {
					start = 0
				}
				end = start + listHeight
				if end > len(entries) {
					end = len(entries)
					start = end - listHeight
				}
			}

			// innerW reserva 2 colunas para o padding horizontal (0, 1) de ChatItemStyle / ChatItemSelectedStyle.
			innerW := width - 2
			if innerW < 1 {
				innerW = 1
			}

			for i := start; i < end; i++ {
				e := entries[i]
				rowContent := formatPickerRow(e, innerW)
				var rendered string
				if i == selectedIdx {
					rendered = styles.ChatItemSelectedStyle.Width(width).MaxWidth(width).MaxHeight(1).Render(rowContent)
				} else {
					rendered = styles.ChatItemStyle.Width(width).MaxWidth(width).MaxHeight(1).Render(rowContent)
				}
				// Garante estritamente 1 linha por entrada.
				if idx := strings.IndexByte(rendered, '\n'); idx >= 0 {
					rendered = rendered[:idx]
				}
				lines = append(lines, rendered)
			}
		}
	}

	if len(lines) > height {
		lines = lines[:height]
	}

	return strings.Join(lines, "\n")
}

func formatPickerRow(e PickerEntry, innerW int) string {
	icon := pickerEntryIcon(e)
	name := e.Name
	right := ""
	if e.IsDir {
		if !e.IsParent && !strings.HasSuffix(name, "/") {
			name += "/"
		}
	} else {
		right = formatPickerSize(e.Size)
	}

	iconW := lipgloss.Width(icon)
	rightW := lipgloss.Width(right)

	// Se não houver espaço para o tamanho à direita, omite-o para priorizar o nome.
	if rightW > 0 && innerW < iconW+rightW+4 {
		right = ""
		rightW = 0
	}

	nameMaxW := innerW - iconW - rightW
	if rightW > 0 {
		nameMaxW -= 1 // espaço mínimo entre nome e tamanho
	}
	if nameMaxW < 1 {
		return truncateDisplay(icon+name, innerW)
	}

	truncName := truncateDisplay(name, nameMaxW)
	left := icon + truncName
	if right == "" {
		return left
	}

	gap := innerW - lipgloss.Width(left) - rightW
	if gap < 1 {
		gap = 1
	}
	return left + strings.Repeat(" ", gap) + right
}

func pickerEntryIcon(e PickerEntry) string {
	if e.IsDir {
		return "📁 "
	}
	switch e.Kind {
	case "sticker":
		return "🏷️ "
	case "video":
		return "🎥 "
	case "gif":
		return "🎞️ "
	default:
		return "📷 "
	}
}

func formatPickerSize(size int64) string {
	if size < 0 {
		size = 0
	}
	const (
		kb = 1024
		mb = 1024 * kb
	)
	switch {
	case size >= mb:
		return fmt.Sprintf("%.1f MB", float64(size)/float64(mb))
	case size >= kb:
		return fmt.Sprintf("%.1f KB", float64(size)/float64(kb))
	default:
		return fmt.Sprintf("%d B", size)
	}
}

// truncateLeftDisplay trunca uma string pela esquerda preservando largura visual.
func truncateLeftDisplay(s string, maxWidth int) string {
	if maxWidth < 1 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	head := "…"
	headW := lipgloss.Width(head)
	targetW := maxWidth - headW
	if targetW < 1 {
		return head
	}
	runes := []rune(s)
	curW := 0
	start := len(runes)
	for i := len(runes) - 1; i >= 0; i-- {
		rw := lipgloss.Width(string(runes[i]))
		if curW+rw > targetW {
			break
		}
		curW += rw
		start = i
	}
	return head + string(runes[start:])
}
