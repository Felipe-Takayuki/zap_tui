package media

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"zap_tui/internal/db"
)

// Opener abre um arquivo de mídia em um visualizador externo.
type Opener interface {
	Open(path string, mediaType string, isAnimated bool) (viewerName string, err error)
}

// SystemOpener abre mídias usando o visualizador gráfico disponível no sistema operacional.
type SystemOpener struct{}

// NewSystemOpener cria um Opener real baseado no sistema operacional.
func NewSystemOpener() Opener {
	return &SystemOpener{}
}

// Open inicia o visualizador adequado em background sem bloquear a TUI.
func (o *SystemOpener) Open(path string, mediaType string, isAnimated bool) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("caminho do arquivo vazio")
	}

	if mediaType == db.MediaTypeSticker && !isAnimated {
		if isFileAnimatedWebP(path) {
			isAnimated = true
		}
	}

	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return "", fmt.Errorf("ambiente gráfico indisponível (DISPLAY/WAYLAND_DISPLAY não definidos); arquivo salvo em %s", path)
	}

	name, args, displayName, err := resolveOpenCommand(runtime.GOOS, path, mediaType, isAnimated, exec.LookPath, os.Getenv)
	if err != nil {
		return "", err
	}

	cmd := exec.Command(name, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { _ = cmd.Wait() }()

	return displayName, nil
}

func isFileAnimatedWebP(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	header, err := io.ReadAll(io.LimitReader(f, 64*1024))
	if err != nil {
		return false
	}
	return IsAnimatedWebP(header)
}

type viewerCandidate struct {
	bin  string
	args []string
}

func resolveOpenCommand(
	goos, path, mediaType string,
	isAnimated bool,
	lookPath func(string) (string, error),
	getenv func(string) string,
) (name string, args []string, displayName string, err error) {
	useVideo := mediaType == db.MediaTypeVideo || isAnimated

	if getenv != nil {
		envVar := "ZAP_IMAGE_VIEWER"
		if useVideo {
			envVar = "ZAP_VIDEO_PLAYER"
		}
		if override := strings.TrimSpace(getenv(envVar)); override != "" {
			parts := strings.Fields(override)
			resolved, lookErr := lookPath(parts[0])
			if lookErr != nil {
				return "", nil, "", fmt.Errorf("%s configurado como %q, mas não foi encontrado no PATH", envVar, parts[0])
			}
			cmdArgs := append(append([]string{}, parts[1:]...), path)
			return resolved, cmdArgs, filepath.Base(parts[0]), nil
		}
	}

	var candidates []viewerCandidate
	switch goos {
	case "linux":
		if useVideo {
			mpvArgs := []string{"--no-terminal", "--force-window=immediate"}
			if isAnimated {
				mpvArgs = append(mpvArgs, "--loop-file=inf", "--keep-open=yes")
			}
			mpvArgs = append(mpvArgs, path)

			ffplayArgs := []string{"-loglevel", "quiet"}
			if isAnimated {
				ffplayArgs = append(ffplayArgs, "-loop", "0")
			}
			ffplayArgs = append(ffplayArgs, path)

			candidates = []viewerCandidate{
				{bin: "mpv", args: mpvArgs},
				{bin: "vlc", args: []string{path}},
				{bin: "celluloid", args: []string{path}},
				{bin: "ffplay", args: ffplayArgs},
				{bin: "xdg-open", args: []string{path}},
			}
		} else {
			candidates = []viewerCandidate{
				{bin: "imv", args: []string{path}},
				{bin: "feh", args: []string{"--scale-down", "--auto-zoom", path}},
				{bin: "nsxiv", args: []string{path}},
				{bin: "sxiv", args: []string{path}},
				{bin: "loupe", args: []string{path}},
				{bin: "eog", args: []string{path}},
				{bin: "gwenview", args: []string{path}},
				{bin: "mpv", args: []string{"--no-terminal", "--force-window=immediate", "--keep-open=yes", path}},
				{bin: "xdg-open", args: []string{path}},
			}
		}
	case "darwin":
		candidates = []viewerCandidate{
			{bin: "open", args: []string{path}},
		}
	case "windows":
		return "cmd", []string{"/c", "start", "", path}, "start", nil
	default:
		candidates = []viewerCandidate{
			{bin: "xdg-open", args: []string{path}},
		}
	}

	for _, c := range candidates {
		resolved, lookErr := lookPath(c.bin)
		if lookErr == nil {
			return resolved, c.args, c.bin, nil
		}
	}

	return "", nil, "", errors.New("nenhum visualizador de mídia encontrado no sistema")
}

// MockOpener é uma implementação thread-safe de Opener para testes.
type MockOpener struct {
	mu            sync.Mutex
	LastPath      string
	LastMediaType string
	LastAnimated  bool
	CallCount     int
	ViewerName    string
	Err           error
}

// NewMockOpener cria um MockOpener retornando viewer e err configurados.
func NewMockOpener(viewer string, err error) *MockOpener {
	return &MockOpener{
		ViewerName: viewer,
		Err:        err,
	}
}

// Open registra os parâmetros da chamada e retorna o resultado configurado.
func (m *MockOpener) Open(path string, mediaType string, isAnimated bool) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.LastPath = path
	m.LastMediaType = mediaType
	m.LastAnimated = isAnimated
	m.CallCount++
	return m.ViewerName, m.Err
}
