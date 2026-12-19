package components

import (
	"fmt"
	"strings"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/styles"

	"github.com/charmbracelet/lipgloss"
)

// RenderChatList renderiza a coluna lateral esquerda com as abas de Contatos, Grupos, Todos e Arquivados
func RenderChatList(
	chats []*db.Chat,
	selectedIdx int,
	width, height int,
	focused bool,
	activeTab int,
	contactCount, groupCount, allCount, archivedCount int,
	searchActive bool,
	searchInputView string,
	searchQuery string,
) string {
	innerW := width - 2
	innerH := height - 2
	if innerW < 10 {
		innerW = 10
	}
	if innerH < 4 {
		innerH = 4
	}

	tab0Text := "Contatos"
	tab1Text := "Grupos"
	tab2Text := "Todos"
	tab3Text := "Arquivados"

	if innerW >= 48 {
		tab0Text = fmt.Sprintf("Contatos (%d)", contactCount)
		tab1Text = fmt.Sprintf("Grupos (%d)", groupCount)
		tab2Text = fmt.Sprintf("Todos (%d)", allCount)
		tab3Text = fmt.Sprintf("Arq. (%d)", archivedCount)
	} else if innerW < 36 {
		tab0Text = "Cont."
		tab1Text = "Grup."
		tab2Text = "Todos"
		tab3Text = "Arq."
	} else if innerW < 40 {
		tab3Text = "Arq."
	}

	var tab0, tab1, tab2, tab3 string
	if activeTab == 0 {
		tab0 = styles.TabActiveStyle.Render(tab0Text)
		tab1 = styles.TabInactiveStyle.Render(tab1Text)
		tab2 = styles.TabInactiveStyle.Render(tab2Text)
		tab3 = styles.TabInactiveStyle.Render(tab3Text)
	} else if activeTab == 1 {
		tab0 = styles.TabInactiveStyle.Render(tab0Text)
		tab1 = styles.TabActiveStyle.Render(tab1Text)
		tab2 = styles.TabInactiveStyle.Render(tab2Text)
		tab3 = styles.TabInactiveStyle.Render(tab3Text)
	} else if activeTab == 2 {
		tab0 = styles.TabInactiveStyle.Render(tab0Text)
		tab1 = styles.TabInactiveStyle.Render(tab1Text)
		tab2 = styles.TabActiveStyle.Render(tab2Text)
		tab3 = styles.TabInactiveStyle.Render(tab3Text)
	} else {
		tab0 = styles.TabInactiveStyle.Render(tab0Text)
		tab1 = styles.TabInactiveStyle.Render(tab1Text)
		tab2 = styles.TabInactiveStyle.Render(tab2Text)
		tab3 = styles.TabActiveStyle.Render(tab3Text)
	}

	tabBar := lipgloss.JoinHorizontal(lipgloss.Top, tab0, " ", tab1, " ", tab2, " ", tab3)
	tabBarDivider := styles.TabDividerStyle.Render(strings.Repeat("─", innerW))
	header := lipgloss.JoinVertical(lipgloss.Left, tabBar, tabBarDivider)
	if searchActive || searchQuery != "" {
		countBadge := ""
		if searchQuery != "" {
			countBadge = styles.SearchCountStyle.Render(fmt.Sprintf(" %d", len(chats)))
		}
		barStyle := styles.SearchBarInactiveStyle
		if searchActive {
			barStyle = styles.SearchBarActiveStyle
		}
		barContent := strings.ReplaceAll(searchInputView, "\n", " ")
		if countBadge != "" {
			availW := innerW - 2 - lipgloss.Width(countBadge)
			if availW < 1 {
				availW = 1
			}
			barContent = lipgloss.NewStyle().MaxWidth(availW).MaxHeight(1).Render(barContent)
			gap := availW - lipgloss.Width(barContent)
			if gap < 0 {
				gap = 0
			}
			barContent = barContent + strings.Repeat(" ", gap) + countBadge
		}
		searchRow := barStyle.Width(innerW).MaxWidth(innerW).MaxHeight(1).Render(barContent)
		header = lipgloss.JoinVertical(lipgloss.Left, tabBar, searchRow, tabBarDivider)
	}

	if len(chats) == 0 {
		emptyMsgText := "Nenhum contato com mensagem."
		if searchQuery != "" {
			maxQ := innerW - 24
			if maxQ < 4 {
				maxQ = innerW - 4
			}
			emptyMsgText = fmt.Sprintf("Nenhum contato para \"%s\".", truncateDisplay(searchQuery, maxQ))
		} else if activeTab == 1 {
			emptyMsgText = "Nenhum grupo ativo."
		} else if activeTab == 2 {
			emptyMsgText = "Nenhuma conversa ativa."
		} else if activeTab == 3 {
			emptyMsgText = "Nenhuma conversa arquivada."
		}
		emptySub := "Use:\n/to <numero> <msg>\npara iniciar um chat."
		if searchQuery != "" {
			emptySub = "Pressione Esc para\nlimpar a busca."
		} else if activeTab == 3 {
			emptySub = "Conversas e grupos\narquivados no WhatsApp\naparecerão aqui."
		}
		emptyMsg := lipgloss.NewStyle().
			Foreground(styles.ColorTextMuted).
			Padding(1, 1).
			Render(emptyMsgText + "\n\n" + emptySub)

		content := lipgloss.JoinVertical(lipgloss.Left, header, emptyMsg)
		style := styles.ChatListPanelStyle
		if focused {
			style = styles.ChatListPanelFocusStyle
		}
		return style.Width(innerW).Height(innerH).MaxHeight(height).Render(content)
	}

	headerHeight := lipgloss.Height(header)
	availableListH := innerH - headerHeight
	if availableListH < 2 {
		style := styles.ChatListPanelStyle
		if focused {
			style = styles.ChatListPanelFocusStyle
		}
		return style.Width(innerW).Height(innerH).MaxHeight(height).Render(header)
	}
	// Cada item de chat consome 2 linhas na interface
	itemsPerPage := availableListH / 2

	// Cálculo da janela de rolagem para manter o item selecionado visível
	startIdx := 0
	if selectedIdx >= itemsPerPage {
		startIdx = selectedIdx - itemsPerPage + 1
	}
	endIdx := startIdx + itemsPerPage
	if endIdx > len(chats) {
		endIdx = len(chats)
	}

	var chatLines []string
	for i := startIdx; i < endIdx; i++ {
		chat := chats[i]
		isSelected := (i == selectedIdx)

		name := chat.Name
		if name == "" {
			name = chat.JID
		}
		if chat.IsGroup && (activeTab == 2 || activeTab == 3 || searchActive || searchQuery != "") {
			name = "👥 " + name
		}
		if chat.IsArchived && (searchActive || searchQuery != "") {
			name = name + " [Arq]"
		}

		timeStr := ""
		if !chat.LastMessageTime.IsZero() {
			if chat.LastMessageTime.Day() == time.Now().Day() {
				timeStr = chat.LastMessageTime.Format("15:04")
			} else {
				timeStr = chat.LastMessageTime.Format("02/01")
			}
		}

		// Linha 1: Nome + Horário
		name = strings.ReplaceAll(name, "\n", " ")
		timeW := lipgloss.Width(timeStr)
		maxNameLen := innerW - timeW - 4
		if maxNameLen < 4 {
			maxNameLen = 4
		}
		name = truncateDisplay(name, maxNameLen)
		
		nameW := lipgloss.Width(name)
		line1Space := innerW - nameW - timeW - 2
		if line1Space < 1 {
			line1Space = 1
		}
		row1 := styles.ChatNameStyle.Render(name) + strings.Repeat(" ", line1Space) + styles.ChatTimeStyle.Render(timeStr)

		// Linha 2: Prévia da última mensagem + Contador de não lidos
		preview := chat.LastMessage
		if preview == "" && chat.IsDirectoryOnly {
			preview = "📱 " + db.FormatPhoneDisplay(chat.JID)
		} else if preview == "" {
			preview = "(sem mensagens)"
		}
		preview = strings.ReplaceAll(preview, "\n", " ")
		badge := ""
		if chat.UnreadCount > 0 {
			badge = styles.BadgeStyle.Render(fmt.Sprintf("%d", chat.UnreadCount))
		}

		badgeW := lipgloss.Width(badge)
		maxPrevLen := innerW - badgeW - 4
		if maxPrevLen < 4 {
			maxPrevLen = 4
		}
		preview = truncateDisplay(preview, maxPrevLen)

		prevW := lipgloss.Width(preview)
		line2Space := innerW - prevW - badgeW - 2
		if line2Space < 1 {
			line2Space = 1
		}
		row2 := styles.ChatPreviewStyle.Render(preview) + strings.Repeat(" ", line2Space) + badge

		itemBlock := lipgloss.JoinVertical(lipgloss.Left, row1, row2)
		if isSelected {
			itemBlock = styles.ChatItemSelectedStyle.Width(innerW - 1).Render(itemBlock)
		} else {
			itemBlock = styles.ChatItemStyle.Width(innerW - 1).Render(itemBlock)
		}

		chatLines = append(chatLines, itemBlock)
	}

	body := lipgloss.JoinVertical(lipgloss.Left, chatLines...)
	content := lipgloss.JoinVertical(lipgloss.Left, header, body)

	style := styles.ChatListPanelStyle
	if focused {
		style = styles.ChatListPanelFocusStyle
	}
	return style.Width(innerW).Height(innerH).MaxHeight(height).Render(content)
}

// truncateDisplay trunca uma string preservando largura visual e caracteres multibyte/emojis
func truncateDisplay(s string, maxWidth int) string {
	if maxWidth < 1 {
		return ""
	}
	if lipgloss.Width(s) <= maxWidth {
		return s
	}
	tail := "…"
	tailW := lipgloss.Width(tail)
	targetW := maxWidth - tailW
	if targetW < 1 {
		return tail
	}
	var b strings.Builder
	curW := 0
	for _, r := range s {
		rw := lipgloss.Width(string(r))
		if curW+rw > targetW {
			break
		}
		b.WriteRune(r)
		curW += rw
	}
	b.WriteString(tail)
	return b.String()
}

