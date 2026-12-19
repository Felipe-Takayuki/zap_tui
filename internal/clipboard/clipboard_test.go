package clipboard

import (
	"errors"
	"fmt"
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
