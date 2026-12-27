package views

import (
	"fmt"
	"strings"

	"zap_tui/internal/ui/styles"

	"github.com/charmbracelet/lipgloss"
)

// RenderQRView renderiza a tela de boas-vindas e pareamento de QR Code
// adaptando automaticamente o layout à altura/largura do terminal para nunca cortar o QR Code.
func RenderQRView(width, height int, qrAscii string, status string) string {
	usableW := width - 1
	if usableW < 1 {
		usableW = width
	}
	usableH := height - 1
	if usableH < 1 {
		usableH = height
	}
	if usableW <= 0 || usableH <= 0 {
		return ""
	}

	qrDisplay := strings.Trim(qrAscii, "\r\n")
	hasQR := qrDisplay != ""
	if !hasQR {
		qrDisplay = lipgloss.NewStyle().
			Foreground(styles.ColorConnecting).
			Padding(2, 4).
			Render("Gerando QR Code... Aguarde alguns instantes.")
	}

	qrW := lipgloss.Width(qrDisplay)
	qrH := lipgloss.Height(qrDisplay)

	// Nível 1: Layout completo (quando há espaço de sobra no terminal)
	title := styles.QRTitleStyle.Render("🔐 AUTENTICAÇÃO WHATSAPP")
	instructions := styles.QRInstructionStyle.Render(
		"1. Abra o WhatsApp no seu telefone\n" +
			"2. Toque em Mais opções (⋮) ou Configurações\n" +
			"3. Selecione Aparelhos conectados > Conectar um aparelho\n" +
			"4. Aponte a câmera para o QR Code abaixo:",
	)
	statusText := lipgloss.NewStyle().
		Foreground(styles.ColorTextMuted).
		MarginTop(1).
		Render(status + "\n[Pressione Ctrl+R para reconectar/novo QR • Ctrl+C para sair]")

	fullBox := styles.QRBoxStyle.Render(
		lipgloss.JoinVertical(lipgloss.Center, title, instructions, qrDisplay, statusText),
	)
	if lipgloss.Height(fullBox) <= usableH && lipgloss.Width(fullBox) <= usableW {
		return strings.TrimRight(lipgloss.Place(usableW, usableH, lipgloss.Center, lipgloss.Center, fullBox), "\n")
	}

	// Nível 2: Layout compacto (1 linha de instrução + borda sem padding vertical)
	compactTitle := lipgloss.NewStyle().
		Bold(true).
		Foreground(styles.ColorWhatsAppGreen).
		Render("🔐 WhatsApp: Aparelhos conectados > Conectar um aparelho")
	compactStatus := lipgloss.NewStyle().
		Foreground(styles.ColorTextMuted).
		Render(status + " • Ctrl+R novo QR • Ctrl+C sair")
	compactBoxStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(styles.ColorWhatsAppGreen).
		Padding(0, 1).
		Align(lipgloss.Center)

	compactBox := compactBoxStyle.Render(
		lipgloss.JoinVertical(lipgloss.Center, compactTitle, qrDisplay, compactStatus),
	)
	if lipgloss.Height(compactBox) <= usableH && lipgloss.Width(compactBox) <= usableW {
		return strings.TrimRight(lipgloss.Place(usableW, usableH, lipgloss.Center, lipgloss.Center, compactBox), "\n")
	}

	// Nível 3: Layout ultra-compacto sem bordas (prioriza exibir 100% do QR sem cortes)
	if hasQR && qrH <= usableH && qrW <= usableW {
		content := qrDisplay
		if qrH+1 <= usableH {
			hint := lipgloss.NewStyle().
				Foreground(styles.ColorTextMuted).
				Render("WhatsApp > Aparelhos conectados • Ctrl+R novo QR • Ctrl+C sair")
			if lipgloss.Width(hint) <= usableW {
				content = lipgloss.JoinVertical(lipgloss.Center, qrDisplay, hint)
			}
		}
		return strings.TrimRight(lipgloss.Place(usableW, usableH, lipgloss.Center, lipgloss.Center, content), "\n")
	}

	// Nível 4: Terminal fisicamente menor do que o próprio QR Code
	if hasQR {
		msg := lipgloss.NewStyle().
			Foreground(styles.ColorConnecting).
			Bold(true).
			Align(lipgloss.Center).
			Render(fmt.Sprintf(
				"Terminal muito pequeno para exibir o QR Code inteiro (%dx%d).\n"+
					"Necessário ao menos %dx%d.\n\n"+
					"Maximize a janela ou diminua a fonte (Ctrl + -) para escanear.\n"+
					"[Ctrl+R novo QR • Ctrl+C sair]",
				width, height, qrW+2, qrH+2,
			))
		return strings.TrimRight(lipgloss.Place(usableW, usableH, lipgloss.Center, lipgloss.Center, msg), "\n")
	}

	return strings.TrimRight(lipgloss.Place(usableW, usableH, lipgloss.Center, lipgloss.Center, qrDisplay), "\n")
}
