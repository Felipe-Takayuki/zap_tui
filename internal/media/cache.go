package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"zap_tui/internal/db"
)

// Cache gerencia o armazenamento local determinístico de mídias baixadas.
type Cache struct {
	dir string
}

// DefaultDir retorna o diretório padrão de cache de mídias (~/.zap_tui/media).
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "zap_media"
	}
	return filepath.Join(home, ".zap_tui", "media")
}

// NewCache cria um novo Cache usando dir ou DefaultDir() quando vazio.
func NewCache(dir string) *Cache {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return &Cache{dir: filepath.Clean(dir)}
}

// Dir retorna o diretório configurado do cache.
func (c *Cache) Dir() string {
	return c.dir
}

// ExtensionForMedia determina a extensão de arquivo adequada para uma mídia.
func ExtensionForMedia(mimeType, mediaType string, data []byte) string {
	if ext := extFromMime(mimeType); ext != "" {
		return ext
	}

	if len(data) > 0 {
		detected := http.DetectContentType(data)
		if ext := extFromMime(detected); ext != "" {
			return ext
		}
	}

	switch mediaType {
	case db.MediaTypeImage:
		return ".jpg"
	case db.MediaTypeSticker:
		return ".webp"
	case db.MediaTypeVideo:
		return ".mp4"
	default:
		return ".bin"
	}
}

func extFromMime(mime string) string {
	clean := strings.ToLower(strings.TrimSpace(mime))
	if idx := strings.IndexByte(clean, ';'); idx != -1 {
		clean = strings.TrimSpace(clean[:idx])
	}
	switch clean {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "video/webm":
		return ".webm"
	case "video/3gpp":
		return ".3gp"
	default:
		return ""
	}
}

func sanitizeID(id string) string {
	const maxLen = 64
	var b strings.Builder
	b.Grow(len(id))
	for i := 0; i < len(id); i++ {
		ch := id[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_' || ch == '-' {
			b.WriteByte(ch)
		}
	}
	cleaned := b.String()
	if cleaned == "" || len(cleaned) > maxLen {
		sum := sha256.Sum256([]byte(id))
		return hex.EncodeToString(sum[:12])
	}
	return cleaned
}

func fileExistsWithContent(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Size() > 0
}

// ResolveCachedPath verifica se a mídia da mensagem já existe localmente.
func (c *Cache) ResolveCachedPath(msg *db.Message) (string, bool) {
	if msg == nil {
		return "", false
	}
	if fileExistsWithContent(msg.MediaLocalPath) {
		return msg.MediaLocalPath, true
	}

	safeID := sanitizeID(msg.ID)
	ext := ExtensionForMedia(msg.MediaMimeType, msg.MediaType, nil)
	candidate := filepath.Join(c.dir, safeID+ext)
	if fileExistsWithContent(candidate) {
		return candidate, true
	}

	// Caso o MimeType não estivesse disponível na resolução, verifica extensões comuns.
	if strings.TrimSpace(msg.MediaMimeType) == "" {
		for _, alt := range []string{".jpg", ".png", ".webp", ".gif", ".mp4", ".webm", ".3gp"} {
			if alt == ext {
				continue
			}
			altPath := filepath.Join(c.dir, safeID+alt)
			if fileExistsWithContent(altPath) {
				return altPath, true
			}
		}
	}

	return "", false
}

// Save grava os bytes da mídia de forma atômica dentro do diretório de cache.
func (c *Cache) Save(msg *db.Message, data []byte) (string, error) {
	if msg == nil {
		return "", errors.New("mensagem nula")
	}
	if len(data) == 0 {
		return "", errors.New("dados de mídia vazios")
	}

	if err := os.MkdirAll(c.dir, 0o750); err != nil {
		return "", err
	}

	ext := ExtensionForMedia(msg.MediaMimeType, msg.MediaType, data)
	safeID := sanitizeID(msg.ID)
	targetPath := filepath.Join(c.dir, safeID+ext)

	tmp, err := os.CreateTemp(c.dir, ".tmp-*")
	if err != nil {
		return "", err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmpName, targetPath); err != nil {
		return "", err
	}

	cleanup = false
	return targetPath, nil
}
