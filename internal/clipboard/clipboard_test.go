package clipboard

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestNormalizeLineEndings(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "vazio", in: "", want: ""},
		{name: "lf", in: "linha1\nlinha2\nlinha3", want: "linha1\nlinha2\nlinha3"},
		{name: "crlf", in: "linha1\r\nlinha2\r\nlinha3", want: "linha1\nlinha2\nlinha3"},
		{name: "cr puro", in: "linha1\rlinha2\rlinha3", want: "linha1\nlinha2\nlinha3"},
		{name: "misto multilinha", in: "a\r\nb\rc\nd\r\n\re\n", want: "a\nb\nc\nd\n\ne\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeLineEndings(tc.in); got != tc.want {
				t.Fatalf("NormalizeLineEndings(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestMemoryProvider(t *testing.T) {
	p := NewMemoryProvider("inicial")

	if got := p.Content(); got != "inicial" {
		t.Fatalf("Content() = %q, want %q", got, "inicial")
	}

	got, err := p.ReadAll()
	if err != nil {
		t.Fatalf("ReadAll() erro inesperado: %v", err)
	}
	if got != "inicial" {
		t.Fatalf("ReadAll() = %q, want %q", got, "inicial")
	}

	if err := p.WriteAll("novo texto"); err != nil {
		t.Fatalf("WriteAll() erro inesperado: %v", err)
	}
	if got := p.Content(); got != "novo texto" {
		t.Fatalf("Content() após WriteAll = %q, want %q", got, "novo texto")
	}

	readErr := errors.New("falha leitura")
	p.SetReadError(readErr)
	if _, err := p.ReadAll(); !errors.Is(err, readErr) {
		t.Fatalf("ReadAll() erro = %v, want %v", err, readErr)
	}
	p.SetReadError(nil)

	writeErr := errors.New("falha escrita")
	p.SetWriteError(writeErr)
	if err := p.WriteAll("nao deve gravar"); !errors.Is(err, writeErr) {
		t.Fatalf("WriteAll() erro = %v, want %v", err, writeErr)
	}
	if got := p.Content(); got != "novo texto" {
		t.Fatalf("Content() foi alterado em erro: %q", got)
	}
	p.SetWriteError(nil)
}

func TestMemoryProviderConcurrency(t *testing.T) {
	p := NewMemoryProvider("")

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if err := p.WriteAll(fmt.Sprintf("g%d-%d", id, j)); err != nil {
					t.Errorf("WriteAll() erro: %v", err)
				}
				if _, err := p.ReadAll(); err != nil {
					t.Errorf("ReadAll() erro: %v", err)
				}
				_ = p.Content()
			}
		}(i)
	}
	wg.Wait()
}

func TestMemoryProviderImage(t *testing.T) {
	var _ ImageProvider = (*MemoryProvider)(nil)
	var _ ImageProvider = (*SystemProvider)(nil)

	p := NewMemoryProvider("")

	if _, _, err := p.ReadImage(); !errors.Is(err, ErrNoClipboardImage) {
		t.Fatalf("ReadImage() vazio erro = %v, want %v", err, ErrNoClipboardImage)
	}

	orig := []byte{0x89, 0x50, 0x4e, 0x47}
	p.SetImage(orig, "  ")
	orig[0] = 0x00 // mutação externa não deve afetar o conteúdo armazenado

	got, mime, err := p.ReadImage()
	if err != nil {
		t.Fatalf("ReadImage() erro inesperado: %v", err)
	}
	if mime != "image/png" {
		t.Fatalf("ReadImage() mime = %q, want %q", mime, "image/png")
	}
	want := []byte{0x89, 0x50, 0x4e, 0x47}
	if !bytes.Equal(got, want) {
		t.Fatalf("ReadImage() data = %v, want %v", got, want)
	}

	got[1] = 0xff // mutação no retorno não deve afetar o estado interno
	got2, mime2, err := p.ReadImage()
	if err != nil {
		t.Fatalf("ReadImage() segunda leitura erro: %v", err)
	}
	if mime2 != "image/png" || !bytes.Equal(got2, want) {
		t.Fatalf("ReadImage() segunda leitura = (%v, %q), want (%v, %q)", got2, mime2, want, "image/png")
	}

	readErr := errors.New("falha ao ler imagem")
	p.SetImageReadError(readErr)
	if _, _, err := p.ReadImage(); !errors.Is(err, readErr) {
		t.Fatalf("ReadImage() erro = %v, want %v", err, readErr)
	}
	p.SetImageReadError(nil)

	p.SetImage(nil, "image/webp")
	if _, _, err := p.ReadImage(); !errors.Is(err, ErrNoClipboardImage) {
		t.Fatalf("ReadImage() após limpar erro = %v, want %v", err, ErrNoClipboardImage)
	}
}

func TestMemoryProviderImageConcurrency(t *testing.T) {
	p := NewMemoryProvider("")

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if j%3 == 0 {
					p.SetImage(nil, "")
				} else {
					p.SetImage([]byte{byte(id), byte(j)}, "image/png")
				}
				_, _, err := p.ReadImage()
				if err != nil && !errors.Is(err, ErrNoClipboardImage) {
					t.Errorf("ReadImage() erro inesperado: %v", err)
				}
			}
		}(i)
	}
	wg.Wait()
}

func TestReadSystemClipboardImage(t *testing.T) {
	pngBytes := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a}
	webpBytes := []byte{'R', 'I', 'F', 'F', 0x01, 0x02}

	t.Run("wayland image/png preferido", func(t *testing.T) {
		env := map[string]string{"WAYLAND_DISPLAY": "wayland-0"}
		data, mime, err := readSystemClipboardImage(
			"linux",
			func(k string) string { return env[k] },
			func(bin string) (string, error) {
				if bin == "wl-paste" {
					return "/usr/bin/wl-paste", nil
				}
				return "", errors.New("not found")
			},
			func(name string, args ...string) ([]byte, error) {
				call := name + " " + strings.Join(args, " ")
				switch call {
				case "wl-paste --list-types":
					return []byte("text/plain\nimage/jpeg\nIMAGE/PNG \n"), nil
				case "wl-paste --type image/png":
					return pngBytes, nil
				default:
					return nil, fmt.Errorf("comando inesperado: %s", call)
				}
			},
		)
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if mime != "image/png" || !bytes.Equal(data, pngBytes) {
			t.Fatalf("resultado = (%v, %q), want (%v, %q)", data, mime, pngBytes, "image/png")
		}
	})

	t.Run("x11 image/webp", func(t *testing.T) {
		env := map[string]string{"DISPLAY": ":0"}
		data, mime, err := readSystemClipboardImage(
			"linux",
			func(k string) string { return env[k] },
			func(bin string) (string, error) {
				if bin == "xclip" {
					return "/usr/bin/xclip", nil
				}
				return "", errors.New("not found")
			},
			func(name string, args ...string) ([]byte, error) {
				call := name + " " + strings.Join(args, " ")
				switch call {
				case "xclip -selection clipboard -t TARGETS -o":
					return []byte("UTF8_STRING\nimage/webp\nimage/gif\n"), nil
				case "xclip -selection clipboard -t image/webp -o":
					return webpBytes, nil
				default:
					return nil, fmt.Errorf("comando inesperado: %s", call)
				}
			},
		)
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if mime != "image/webp" || !bytes.Equal(data, webpBytes) {
			t.Fatalf("resultado = (%v, %q), want (%v, %q)", data, mime, webpBytes, "image/webp")
		}
	})

	t.Run("x11 image/png preferido sobre webp", func(t *testing.T) {
		env := map[string]string{"DISPLAY": ":0"}
		data, mime, err := readSystemClipboardImage(
			"linux",
			func(k string) string { return env[k] },
			func(bin string) (string, error) {
				if bin == "xclip" {
					return "/usr/bin/xclip", nil
				}
				return "", errors.New("not found")
			},
			func(name string, args ...string) ([]byte, error) {
				call := name + " " + strings.Join(args, " ")
				switch call {
				case "xclip -selection clipboard -t TARGETS -o":
					return []byte("image/webp\nimage/png\n"), nil
				case "xclip -selection clipboard -t image/png -o":
					return pngBytes, nil
				default:
					return nil, fmt.Errorf("comando inesperado: %s", call)
				}
			},
		)
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if mime != "image/png" || !bytes.Equal(data, pngBytes) {
			t.Fatalf("resultado = (%v, %q), want (%v, %q)", data, mime, pngBytes, "image/png")
		}
	})

	t.Run("apenas texto retorna ErrNoClipboardImage", func(t *testing.T) {
		env := map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}
		_, _, err := readSystemClipboardImage(
			"linux",
			func(k string) string { return env[k] },
			func(bin string) (string, error) { return "/usr/bin/" + bin, nil },
			func(name string, args ...string) ([]byte, error) {
				call := name + " " + strings.Join(args, " ")
				switch call {
				case "wl-paste --list-types":
					return []byte("text/plain;charset=utf-8\nUTF8_STRING\n"), nil
				case "xclip -selection clipboard -t TARGETS -o":
					return []byte("UTF8_STRING\ntext/plain\n"), nil
				default:
					return nil, fmt.Errorf("comando inesperado: %s", call)
				}
			},
		)
		if !errors.Is(err, ErrNoClipboardImage) {
			t.Fatalf("erro = %v, want %v", err, ErrNoClipboardImage)
		}
	})

	t.Run("utilitarios ausentes retornam ErrNoClipboardImage", func(t *testing.T) {
		env := map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}
		_, _, err := readSystemClipboardImage(
			"linux",
			func(k string) string { return env[k] },
			func(string) (string, error) { return "", errors.New("not found") },
			func(name string, args ...string) ([]byte, error) {
				t.Fatalf("não deveria executar comando %s %v", name, args)
				return nil, nil
			},
		)
		if !errors.Is(err, ErrNoClipboardImage) {
			t.Fatalf("erro = %v, want %v", err, ErrNoClipboardImage)
		}
	})

	t.Run("macOS pngpaste", func(t *testing.T) {
		data, mime, err := readSystemClipboardImage(
			"darwin",
			func(string) string { return "" },
			func(bin string) (string, error) {
				if bin == "pngpaste" {
					return "/opt/homebrew/bin/pngpaste", nil
				}
				return "", errors.New("not found")
			},
			func(name string, args ...string) ([]byte, error) {
				if name == "pngpaste" && len(args) == 1 && args[0] == "-" {
					return pngBytes, nil
				}
				return nil, fmt.Errorf("comando inesperado: %s %v", name, args)
			},
		)
		if err != nil {
			t.Fatalf("erro inesperado: %v", err)
		}
		if mime != "image/png" || !bytes.Equal(data, pngBytes) {
			t.Fatalf("resultado = (%v, %q), want (%v, %q)", data, mime, pngBytes, "image/png")
		}
	})
}
