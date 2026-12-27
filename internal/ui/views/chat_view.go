package views

import (
	"strings"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/components"
	"zap_tui/internal/ui/styles"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

// FocusArea representa a área que detém o foco de entrada do usuário
type FocusArea int

const (
	FocusList FocusArea = iota
	FocusMessages
	FocusInput
	FocusSearch
	FocusPicker
)

// RenderChatView renderiza a tela principal com layout dividido (chats à esquerda, histórico e input à direita)
func RenderChatView(
	width, height int,
	chats []*db.Chat,
	selectedChatIdx int,
	activeChat *db.Chat,
	vp viewport.Model,
	inputView string,
	inputHeight int,
	focus FocusArea,
	status string,
	userName string,
	userJID string,
	activeTab int,
	contactCount, groupCount, allCount, archivedCount int,
	searchActive bool,
	searchInputView string,
	searchQuery string,
	replyBannerText string,
) string {
	if width < 40 || height < 10 {
		return "Terminal muito pequeno para exibir a interface do WhatsApp. Por favor, redimensione a janela."
	}

	layout := ComputeLayout(width, height)

	fullWidth := layout.LeftWidth + layout.RightWidth
	header := components.RenderHeader(fullWidth, status, userName, userJID)
	footer := components.RenderFooter(fullWidth)

	// 1. Barra lateral de chats (com abas de Contatos, Grupos, Todos e Arquivados)
	leftView := components.RenderChatList(chats, selectedChatIdx, layout.LeftWidth, layout.BodyHeight, focus == FocusList || focus == FocusSearch, activeTab, contactCount, groupCount, allCount, archivedCount, searchActive, searchInputView, searchQuery)

	// 2. Coluna direita (Chat Ativo)
	activeName := "Nenhuma conversa selecionada"
	activeJID := ""
	if activeChat != nil {
		activeName = activeChat.Name
		if activeName == "" {
			activeName = activeChat.JID
		}
		activeJID = activeChat.JID
	}

	rightHeaderContent := "💬 " + activeName
	if activeChat != nil && activeChat.IsArchived {
		rightHeaderContent += " [Arquivada]"
	}
	if activeJID != "" && activeJID != activeName {
		rightHeaderContent += " (" + activeJID + ")"
	}
	rightHeader := styles.ChatViewHeaderStyle.Width(layout.RightWidth - 4).Height(1).MaxHeight(2).Render(rightHeaderContent)

	// Viewport com as mensagens
	vpView := vp.View()

	// Container do input de texto
	if inputHeight < 1 {
		inputHeight = 1
	}
	inputStyle := styles.InputContainerStyle
	if focus == FocusInput {
		inputStyle = styles.InputContainerFocusStyle
	}
	inputBox := inputStyle.Width(layout.RightWidth - 4).Height(inputHeight).MaxHeight(inputHeight + 2).Render(inputView)

	// Painel direito montado
	rightParts := []string{rightHeader, vpView}
	if strings.TrimSpace(replyBannerText) != "" {
		for _, line := range strings.Split(replyBannerText, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			replyBanner := styles.ReplyBannerStyle.
				Width(layout.RightWidth - 2).
				MaxWidth(layout.RightWidth - 2).
				Height(1).
				MaxHeight(1).
				Render(line)
			rightParts = append(rightParts, replyBanner)
		}
	}
	rightParts = append(rightParts, inputBox)
	rightBodyContent := lipgloss.JoinVertical(lipgloss.Left, rightParts...)
	rightPanelStyle := styles.ChatViewPanelStyle
	if focus == FocusMessages || focus == FocusPicker {
		rightPanelStyle = styles.ChatViewPanelFocusStyle
	}
	rightView := rightPanelStyle.Width(layout.RightWidth - 2).Height(layout.BodyHeight - 2).MaxHeight(layout.BodyHeight).Render(rightBodyContent)

	// Junção de colunas horizontalmente
	body := lipgloss.JoinHorizontal(lipgloss.Top, leftView, rightView)

	// Junção final verticalmente
	return lipgloss.JoinVertical(lipgloss.Left, header, body, footer)
}
