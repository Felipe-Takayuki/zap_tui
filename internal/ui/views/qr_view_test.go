package views

import (
	"strings"
	"testing"

	"zap_tui/internal/whatsapp"

	"github.com/charmbracelet/lipgloss"
)

func TestRenderQRView_AdaptiveNoClipping(t *testing.T) {
	// Payload típico de pareamento multi-device do WhatsApp (~220 caracteres)
	sampleCode := "2@AbCdEfGhIjKlMnOpQrStUvWxYz0123456789+/=AbCdEfGhIjKlMnOpQrStUvWxYz0123456789+/=,aBcDeFgHiJkLmNoPqRsTuVwXyZ0123456789+/=1234567890,9876543210abcdefABCDEF0123456789+/=xyz,1,1234567890abcdef"
	qr := whatsapp.GenerateQRAscii(sampleCode)
	qrLines := strings.Split(qr, "\n")
	qrH := lipgloss.Height(qr)
	qrW := lipgloss.Width(qr)

	t.Run("terminal grande usa layout completo sem cortar", func(t *testing.T) {
		w, h := 140, 55
		out := RenderQRView(w, h, qr, "Aguardando leitura do QR Code")
		if gotH := lipgloss.Height(out); gotH > h-1 {
			t.Errorf("altura excedeu %d: obteve %d", h-1, gotH)
		}
		if !strings.Contains(out, "AUTENTICAÇÃO WHATSAPP") {
			t.Errorf("esperava título completo em terminal grande")
		}
		if !strings.Contains(out, qrLines[0]) || !strings.Contains(out, qrLines[len(qrLines)-1]) {
			t.Errorf("esperava primeira e última linha do QR Code intactas")
		}
	})

	t.Run("terminal medio usa layout compacto sem cortar QR", func(t *testing.T) {
		w, h := qrW+12, qrH+6
		out := RenderQRView(w, h, qr, "Aguardando leitura")
		if gotH := lipgloss.Height(out); gotH > h-1 {
			t.Errorf("altura excedeu %d: obteve %d", h-1, gotH)
		}
		if !strings.Contains(out, qrLines[0]) || !strings.Contains(out, qrLines[len(qrLines)-1]) {
			t.Errorf("esperava primeira e última linha do QR Code intactas no modo compacto")
		}
	})

	t.Run("terminal justo usa layout ultra-compacto sem cortar QR", func(t *testing.T) {
		w, h := qrW+2, qrH+2
		out := RenderQRView(w, h, qr, "Aguardando leitura")
		if gotH := lipgloss.Height(out); gotH > h-1 {
			t.Errorf("altura excedeu %d: obteve %d", h-1, gotH)
		}
		if !strings.Contains(out, qrLines[0]) || !strings.Contains(out, qrLines[len(qrLines)-1]) {
			t.Errorf("esperava primeira e última linha do QR Code intactas no modo ultra-compacto")
		}
	})

	t.Run("terminal menor que o QR exibe aviso orientativo", func(t *testing.T) {
		w, h := 60, 20
		out := RenderQRView(w, h, qr, "Aguardando leitura")
		if !strings.Contains(out, "Terminal muito pequeno") {
			t.Errorf("esperava aviso de terminal pequeno, obteve:\n%s", out)
		}
	})
}
