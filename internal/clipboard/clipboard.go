package clipboard

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"

	atotto "github.com/atotto/clipboard"
	"github.com/aymanbagabas/go-osc52/v2"
)

// Provider define a interface para leitura e escrita na área de transferência.
type Provider interface {
	ReadAll() (string, error)
	WriteAll(text string) error
}

// ImageProvider estende Provider com suporte opcional à leitura de imagens da área de transferência.
type ImageProvider interface {
	ReadImage() (data []byte, mimeType string, err error)
}

// NormalizeLineEndings substitui CRLF (\r\n) e CR (\r) por LF (\n).
func NormalizeLineEndings(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// SystemProvider implementa Provider usando utilitários do sistema operacional.
type SystemProvider struct{}

// NewSystemProvider retorna um Provider conectado à área de transferência do sistema.
func NewSystemProvider() Provider {
	return &SystemProvider{}
}

// ReadAll lê o texto da área de transferência e normaliza as quebras de linha.
func (p *SystemProvider) ReadAll() (string, error) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("wl-paste"); err == nil {
			cmd := exec.Command("wl-paste", "--no-newline")
			cmd.Stderr = nil
			out, err := cmd.Output()
			if err != nil {
				return "", fmt.Errorf("área de transferência vazia ou sem texto: %w", err)
			}
			return NormalizeLineEndings(string(out)), nil
		}
	}

	text, err := atotto.ReadAll()
	if err != nil {
		return "", err
	}
	return NormalizeLineEndings(text), nil
}

// WriteAll grava o texto na área de transferência, com fallback para OSC52 quando não há utilitário local.
func (p *SystemProvider) WriteAll(text string) error {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd := exec.Command("wl-copy")
			cmd.Stdin = strings.NewReader(text)
			cmd.Stdout = nil
			cmd.Stderr = nil
			return cmd.Run()
		}
	}

	err := atotto.WriteAll(text)
	if err == nil {
		return nil
	}

	if atotto.Unsupported || isMissingUtilityErr(err) {
		_, oscErr := osc52.New(text).WriteTo(os.Stderr)
		return oscErr
	}

	return err
}

func isMissingUtilityErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no clipboard utilities available") ||
		strings.Contains(msg, "executable file not found") ||
		strings.Contains(msg, "not installed")
}

// MemoryProvider implementa Provider em memória para testes unitários isolados.
type MemoryProvider struct {
	mu           sync.RWMutex
	content      string
	readErr      error
	writeErr     error
	imageData    []byte
	imageMime    string
	imageReadErr error
}

// NewMemoryProvider cria um MemoryProvider com o conteúdo inicial informado.
func NewMemoryProvider(initial string) *MemoryProvider {
	return &MemoryProvider{content: initial}
}

// ReadAll retorna o conteúdo em memória ou o erro configurado.
func (m *MemoryProvider) ReadAll() (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.readErr != nil {
		return "", m.readErr
	}
	return m.content, nil
}

// WriteAll grava o texto em memória ou retorna o erro configurado.
func (m *MemoryProvider) WriteAll(text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeErr != nil {
		return m.writeErr
	}
	m.content = text
	return nil
}

// SetReadError configura o erro a ser retornado por ReadAll.
func (m *MemoryProvider) SetReadError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.readErr = err
}

// SetWriteError configura o erro a ser retornado por WriteAll.
func (m *MemoryProvider) SetWriteError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.writeErr = err
}

// Content retorna o conteúdo atual armazenado em memória.
func (m *MemoryProvider) Content() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.content
}

// SetImage armazena uma cópia da imagem e do MIME type em memória.
func (m *MemoryProvider) SetImage(data []byte, mimeType string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(data) == 0 {
		m.imageData = nil
		m.imageMime = ""
		return
	}
	copied := make([]byte, len(data))
	copy(copied, data)
	m.imageData = copied
	if strings.TrimSpace(mimeType) == "" {
		m.imageMime = "image/png"
	} else {
		m.imageMime = mimeType
	}
}

// SetImageReadError configura o erro a ser retornado por ReadImage.
func (m *MemoryProvider) SetImageReadError(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.imageReadErr = err
}

// ReadImage retorna uma cópia da imagem em memória, ErrNoClipboardImage ou o erro configurado.
func (m *MemoryProvider) ReadImage() ([]byte, string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.imageReadErr != nil {
		return nil, "", m.imageReadErr
	}
	if len(m.imageData) == 0 {
		return nil, "", ErrNoClipboardImage
	}
	copied := make([]byte, len(m.imageData))
	copy(copied, m.imageData)
	return copied, m.imageMime, nil
}
