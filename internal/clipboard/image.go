package clipboard

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// ErrNoClipboardImage indica que não há imagem disponível na área de transferência.
var ErrNoClipboardImage = errors.New("nenhuma imagem encontrada na área de transferência")

var preferredImageMIMEs = []string{
	"image/png",
	"image/webp",
	"image/jpeg",
	"image/gif",
}

const clipboardImageCmdTimeout = 3 * time.Second

// ReadImage lê uma imagem da área de transferência do sistema quando suportado.
func (p *SystemProvider) ReadImage() ([]byte, string, error) {
	return readSystemClipboardImage(runtime.GOOS, os.Getenv, exec.LookPath, runClipboardCommand)
}

func runClipboardCommand(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), clipboardImageCmdTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = nil
	cmd.Stderr = nil
	return cmd.Output()
}

func pickPreferredImageMIME(listOutput string) string {
	available := make(map[string]struct{})
	for _, line := range strings.Split(listOutput, "\n") {
		mime := strings.ToLower(strings.TrimSpace(line))
		if mime != "" {
			available[mime] = struct{}{}
		}
	}
	for _, preferred := range preferredImageMIMEs {
		if _, ok := available[preferred]; ok {
			return preferred
		}
	}
	return ""
}

func readSystemClipboardImage(
	goos string,
	getenv func(string) string,
	lookPath func(string) (string, error),
	runCmd func(name string, args ...string) ([]byte, error),
) ([]byte, string, error) {
	if getenv("WAYLAND_DISPLAY") != "" {
		if _, err := lookPath("wl-paste"); err == nil {
			if typesOut, err := runCmd("wl-paste", "--list-types"); err == nil {
				if mime := pickPreferredImageMIME(string(typesOut)); mime != "" {
					if data, err := runCmd("wl-paste", "--type", mime); err == nil && len(data) > 0 {
						return data, mime, nil
					}
				}
			}
		}
	}

	if getenv("DISPLAY") != "" {
		if _, err := lookPath("xclip"); err == nil {
			if targetsOut, err := runCmd("xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"); err == nil {
				if mime := pickPreferredImageMIME(string(targetsOut)); mime != "" {
					if data, err := runCmd("xclip", "-selection", "clipboard", "-t", mime, "-o"); err == nil && len(data) > 0 {
						return data, mime, nil
					}
				}
			}
		}
	}

	if goos == "darwin" {
		if _, err := lookPath("pngpaste"); err == nil {
			if data, err := runCmd("pngpaste", "-"); err == nil && len(data) > 0 {
				return data, "image/png", nil
			}
		}
	}

	return nil, "", ErrNoClipboardImage
}
