package media

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"zap_tui/internal/db"
)

type mediaCommandSpec struct {
	prefix string
	filter string
}

var mediaCommandSpecs = []mediaCommandSpec{
	{prefix: "/figurinha ", filter: db.MediaTypeSticker},
	{prefix: "/sticker ", filter: db.MediaTypeSticker},
	{prefix: "/fig ", filter: db.MediaTypeSticker},
	{prefix: "/stk ", filter: db.MediaTypeSticker},
	{prefix: "/image ", filter: db.MediaTypeImage},
	{prefix: "/photo ", filter: db.MediaTypeImage},
	{prefix: "/foto ", filter: db.MediaTypeImage},
	{prefix: "/img ", filter: db.MediaTypeImage},
	{prefix: "/video ", filter: db.MediaTypeVideo},
	{prefix: "/vid ", filter: db.MediaTypeVideo},
	{prefix: "/gif ", filter: "gif"},
	{prefix: "/attach ", filter: "auto"},
	{prefix: "/enviar ", filter: "auto"},
	{prefix: "/anexar ", filter: "auto"},
	{prefix: "/send ", filter: "auto"},
	{prefix: "/file ", filter: "auto"},
}

// ExpandMediaPath normaliza caminhos de mídia, aceitando atalho clip/--clip, URIs file:// e til (~).
func ExpandMediaPath(rawPath string) (string, error) {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return "", nil
	}

	if strings.EqualFold(p, "clip") || strings.EqualFold(p, "--clip") {
		return "--clip", nil
	}

	if len(p) >= 7 && strings.EqualFold(p[:7], "file://") {
		u, err := url.Parse(p)
		if err != nil {
			return "", fmt.Errorf("URI file:// inválida: %w", err)
		}
		path := u.Path
		if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
			path = "/" + u.Host + u.Path
		}
		if path == "" {
			return "", errors.New("URI file:// sem caminho de arquivo")
		}
		return filepath.Clean(path), nil
	}

	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, "~\\") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", fmt.Errorf("não foi possível expandir o diretório home (~): %w", err)
		}
		if p == "~" {
			return filepath.Clean(home), nil
		}
		p = filepath.Join(home, p[2:])
	}

	return filepath.Clean(p), nil
}

// ParseMediaCommandArgs extrai caminho de arquivo (ou --clip) e legenda opcional de um comando de mídia.
func ParseMediaCommandArgs(rawArgs string) (filePath string, caption string, err error) {
	if strings.TrimSpace(rawArgs) == "" {
		return "", "", nil
	}

	s := strings.TrimLeft(rawArgs, " \t")

	// Caso 1 — Caminho entre aspas simples ou duplas.
	if s[0] == '"' || s[0] == '\'' {
		quote := s[0]
		var b strings.Builder
		closeIdx := -1
		for i := 1; i < len(s); i++ {
			ch := s[i]
			if quote == '"' && ch == '\\' && i+1 < len(s) && s[i+1] == '"' {
				b.WriteByte('"')
				i++
				continue
			}
			if ch == quote {
				closeIdx = i
				break
			}
			b.WriteByte(ch)
		}
		if closeIdx == -1 {
			return "", "", errors.New("aspas não fechadas no caminho do arquivo")
		}
		expanded, expErr := ExpandMediaPath(b.String())
		if expErr != nil {
			return "", "", expErr
		}
		rest := strings.TrimSpace(s[closeIdx+1:])
		return expanded, rest, nil
	}

	// Caso 2a — Caminho sem aspas contendo espaço escapado (\ ).
	if hasEscapedSpaceInFirstToken(s) {
		var b strings.Builder
		endIdx := len(s)
		for i := 0; i < len(s); i++ {
			ch := s[i]
			if ch == '\\' && i+1 < len(s) && s[i+1] == ' ' {
				b.WriteByte(' ')
				i++
				continue
			}
			if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
				endIdx = i
				break
			}
			b.WriteByte(ch)
		}
		expanded, expErr := ExpandMediaPath(b.String())
		if expErr != nil {
			return "", "", expErr
		}
		rest := strings.TrimSpace(s[endIdx:])
		return expanded, rest, nil
	}

	// Caso 2b — Caminho sem aspas: tenta primeiro token e depois prefixos progressivos em disco.
	firstLine, tailLines := splitFirstLine(s)
	tok1, restOnFirst := splitFirstWord(firstLine)
	restAll := restOnFirst + tailLines

	cand1, expErr := ExpandMediaPath(tok1)
	if expErr != nil {
		return "", "", expErr
	}
	if cand1 == "--clip" {
		return cand1, strings.TrimSpace(restAll), nil
	}
	if cand1 != "" {
		if _, statErr := os.Stat(cand1); statErr == nil {
			return cand1, strings.TrimSpace(restAll), nil
		}
	}

	// Se cand1 não existe e há mais tokens na primeira linha, testa prefixos do mais longo para o mais curto.
	if strings.TrimSpace(restOnFirst) != "" {
		boundaries := wordEndBoundaries(firstLine, len(tok1))
		for i := len(boundaries) - 1; i >= 0; i-- {
			endIdx := boundaries[i]
			prefix := firstLine[:endIdx]
			cand, candErr := ExpandMediaPath(prefix)
			if candErr != nil || cand == "" {
				continue
			}
			if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
				return cand, strings.TrimSpace(firstLine[endIdx:] + tailLines), nil
			}
		}
	}

	return cand1, strings.TrimSpace(restAll), nil
}

func hasEscapedSpaceInFirstToken(s string) bool {
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && i+1 < len(s) && s[i+1] == ' ' {
			return true
		}
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			return false
		}
	}
	return false
}

func splitFirstLine(s string) (firstLine, tail string) {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i], s[i:]
		}
		if s[i] == '\r' {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

func splitFirstWord(line string) (word, rest string) {
	for i := 0; i < len(line); i++ {
		if line[i] == ' ' || line[i] == '\t' {
			return line[:i], line[i:]
		}
	}
	return line, ""
}

func wordEndBoundaries(line string, minEnd int) []int {
	var ends []int
	inSpace := false
	for i := minEnd; i < len(line); i++ {
		isWS := line[i] == ' ' || line[i] == '\t'
		if isWS {
			if !inSpace && i > minEnd {
				ends = append(ends, i)
			}
			inSpace = true
		} else {
			inSpace = false
		}
	}
	trimmedLen := len(strings.TrimRight(line, " \t"))
	if trimmedLen > minEnd {
		if len(ends) == 0 || ends[len(ends)-1] != trimmedLen {
			ends = append(ends, trimmedLen)
		}
	}
	return ends
}

// ClassifyMediaPath classifica o tipo de mídia com base na extensão do arquivo.
func ClassifyMediaPath(path string) (mediaType string, asGIF bool, supported bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".bmp":
		return db.MediaTypeImage, false, true
	case ".webp":
		return db.MediaTypeSticker, false, true
	case ".gif":
		return db.MediaTypeVideo, true, true
	case ".mp4", ".m4v", ".mov", ".webm", ".mkv", ".3gp", ".avi":
		return db.MediaTypeVideo, false, true
	default:
		return "", false, false
	}
}

// IsSupportedMediaExt verifica se uma extensão é aceita para um determinado filtro de tipo de mídia.
func IsSupportedMediaExt(ext string, filterType string) bool {
	ext = strings.ToLower(ext)
	switch filterType {
	case "", "auto":
		switch ext {
		case ".jpg", ".jpeg", ".png", ".bmp", ".webp", ".gif",
			".mp4", ".m4v", ".mov", ".webm", ".mkv", ".3gp", ".avi":
			return true
		}
	case db.MediaTypeImage:
		switch ext {
		case ".jpg", ".jpeg", ".png", ".bmp", ".webp", ".gif":
			return true
		}
	case db.MediaTypeSticker:
		switch ext {
		case ".webp", ".png", ".jpg", ".jpeg", ".gif", ".mp4", ".webm":
			return true
		}
	case db.MediaTypeVideo:
		switch ext {
		case ".mp4", ".m4v", ".mov", ".webm", ".mkv", ".3gp", ".avi", ".gif":
			return true
		}
	case "gif":
		switch ext {
		case ".gif", ".mp4", ".webm":
			return true
		}
	}
	return false
}

// CompleteMediaInput realiza autocomplete de caminhos de arquivo para comandos de mídia no input do TUI.
func CompleteMediaInput(inputVal string) (completed string, suggestions []string, handled bool) {
	if strings.ContainsAny(inputVal, "\n\r") {
		return "", nil, false
	}

	cmdPrefix, filterForCmd, ok := matchMediaCommandPrefix(inputVal)
	if !ok {
		return "", nil, false
	}

	argPart := inputVal[len(cmdPrefix):]
	quoted := false
	quoteChar := byte('"')
	rawPartial := argPart

	if len(argPart) > 0 && (argPart[0] == '"' || argPart[0] == '\'') {
		quoted = true
		quoteChar = argPart[0]
		for i := 1; i < len(argPart); i++ {
			if quoteChar == '"' && argPart[i] == '\\' && i+1 < len(argPart) && argPart[i+1] == '"' {
				i++
				continue
			}
			if argPart[i] == quoteChar {
				// Aspa já fechada: usuário já está na legenda ou terminou o caminho.
				return "", nil, false
			}
		}
		rawPartial = argPart[1:]
	} else if strings.Contains(rawPartial, " ") {
		// Se o primeiro token antes do espaço já for um arquivo regular existente, o usuário está na legenda.
		tok, _ := splitFirstWord(rawPartial)
		if cand, err := ExpandMediaPath(tok); err == nil && cand != "" && cand != "--clip" {
			if info, statErr := os.Stat(cand); statErr == nil && !info.IsDir() {
				return "", nil, false
			}
		}
	}

	// Expande ~/ apenas para consulta em disco, preservando o prefixo original na saída.
	dirPart := ""
	basePrefix := rawPartial
	if strings.HasSuffix(rawPartial, "/") {
		dirPart = rawPartial
		basePrefix = ""
	} else if idx := strings.LastIndexByte(rawPartial, '/'); idx != -1 {
		dirPart = rawPartial[:idx+1]
		basePrefix = rawPartial[idx+1:]
	}

	fsDir := dirPart
	if fsDir == "" {
		fsDir = "."
	} else if fsDir == "~" || strings.HasPrefix(fsDir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return inputVal, nil, true
		}
		if fsDir == "~" {
			fsDir = home
		} else {
			fsDir = filepath.Join(home, fsDir[2:])
		}
	}

	entries, err := os.ReadDir(fsDir)
	if err != nil {
		return inputVal, nil, true
	}

	showHidden := strings.HasPrefix(basePrefix, ".")
	var matches []string
	for _, entry := range entries {
		name := entry.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.HasPrefix(name, basePrefix) {
			continue
		}

		isDir := entry.IsDir()
		if !isDir && entry.Type()&os.ModeSymlink != 0 {
			if info, statErr := os.Stat(filepath.Join(fsDir, name)); statErr == nil && info.IsDir() {
				isDir = true
			}
		}

		if isDir {
			matches = append(matches, name+"/")
		} else if IsSupportedMediaExt(filepath.Ext(name), filterForCmd) {
			matches = append(matches, name)
		}
	}

	if len(matches) == 0 {
		return inputVal, nil, true
	}

	q := string(quoteChar)
	if len(matches) == 1 {
		match := matches[0]
		fullPath := dirPart + match
		isDir := strings.HasSuffix(match, "/")
		var formatted string
		if quoted || strings.Contains(fullPath, " ") {
			if isDir {
				formatted = q + fullPath
			} else {
				formatted = q + fullPath + q
			}
		} else {
			formatted = fullPath
		}
		return cmdPrefix + formatted, matches, true
	}

	lcp := longestCommonPrefix(matches)
	fullPath := dirPart + lcp
	var formatted string
	if quoted || strings.Contains(fullPath, " ") {
		formatted = q + fullPath
	} else {
		formatted = fullPath
	}
	return cmdPrefix + formatted, matches, true
}

func matchMediaCommandPrefix(inputVal string) (cmdPrefix string, filterType string, ok bool) {
	lower := strings.ToLower(inputVal)
	for _, spec := range mediaCommandSpecs {
		if strings.HasPrefix(lower, spec.prefix) {
			return inputVal[:len(spec.prefix)], spec.filter, true
		}
	}
	return "", "", false
}

func longestCommonPrefix(items []string) string {
	if len(items) == 0 {
		return ""
	}
	prefix := items[0]
	for _, s := range items[1:] {
		for !strings.HasPrefix(s, prefix) {
			if len(prefix) == 0 {
				return ""
			}
			prefix = prefix[:len(prefix)-1]
		}
	}
	return prefix
}
