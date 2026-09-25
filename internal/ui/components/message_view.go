package components

import (
	"strings"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/styles"

	"github.com/charmbracelet/lipgloss"
)

var groupSenderColors = []lipgloss.Color{
	lipgloss.Color("#25D366"), // Verde WhatsApp
	lipgloss.Color("#00A884"), // Teal
	lipgloss.Color("#34B7F1"), // Azul
	lipgloss.Color("#FFA938"), // Laranja
	lipgloss.Color("#FF7B54"), // Coral
	lipgloss.Color("#E542A3"), // Rosa
	lipgloss.Color("#9B59B6"), // Roxo
	lipgloss.Color("#F1C40F"), // Dourado
}

func getSenderColor(senderJID, senderName string) lipgloss.Color {
	key := senderJID
	if key == "" {
		key = senderName
	}
	hash := 0
	for _, r := range key {
		hash = int(r) + ((hash << 5) - hash)
	}
	if hash < 0 {
		hash = -hash
	}
	return groupSenderColors[hash%len(groupSenderColors)]
}

type messageCluster struct {
	senderJID  string
	senderName string
	isFromMe   bool
	dateStr    string
	messages   []*db.Message
}

// RenderMessageHistory renderiza o histórico com layout e balões idênticos ao WhatsApp Web
func RenderMessageHistory(messages []*db.Message, width int, isGroup bool) string {
	if len(messages) == 0 {
		return lipgloss.NewStyle().
			Foreground(styles.ColorTextMuted).
			Padding(2, 2).
			Render("Nenhuma mensagem nesta conversa ainda.\nEnvie uma mensagem abaixo para começar a conversar!")
	}

	innerW := width - 2
	if innerW < 20 {
		innerW = 20
	}

	// Largura máxima do balão (70% da viewport ou até 56 caracteres)
	maxBubbleWidth := innerW * 72 / 100
	if maxBubbleWidth < 22 {
		maxBubbleWidth = innerW - 2
	}
	if maxBubbleWidth > 56 {
		maxBubbleWidth = 56
	}

	// 1. Agrupar mensagens consecutivas do mesmo remetente (turnos/clusters)
	var clusters []*messageCluster
	for _, msg := range messages {
		dateStr := msg.Timestamp.Format("2006-01-02")
		senderID := msg.SenderJID
		if msg.IsFromMe {
			senderID = "me"
		}

		if len(clusters) == 0 {
			clusters = append(clusters, &messageCluster{
				senderJID:  senderID,
				senderName: msg.SenderName,
				isFromMe:   msg.IsFromMe,
				dateStr:    dateStr,
				messages:   []*db.Message{msg},
			})
			continue
		}

		lastCluster := clusters[len(clusters)-1]
		lastMsg := lastCluster.messages[len(lastCluster.messages)-1]

		// Condições de agrupamento: mesmo remetente, mesma data e até 5 minutos de intervalo
		if lastCluster.isFromMe == msg.IsFromMe &&
			lastCluster.senderJID == senderID &&
			lastCluster.dateStr == dateStr &&
			msg.Timestamp.Sub(lastMsg.Timestamp) < 5*time.Minute {
			lastCluster.messages = append(lastCluster.messages, msg)
			if lastCluster.senderName == "" && msg.SenderName != "" {
				lastCluster.senderName = msg.SenderName
			}
		} else {
			clusters = append(clusters, &messageCluster{
				senderJID:  senderID,
				senderName: msg.SenderName,
				isFromMe:   msg.IsFromMe,
				dateStr:    dateStr,
				messages:   []*db.Message{msg},
			})
		}
	}

	var sb strings.Builder
	sb.Grow(len(messages) * 160)

	todayStr := time.Now().Format("2006-01-02")
	yesterdayStr := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	var lastRenderedDate string

	// 2. Renderizar cada cluster e mensagem
	for _, cluster := range clusters {
		// Separador de Data estilo chip WhatsApp
		if cluster.dateStr != lastRenderedDate {
			lastRenderedDate = cluster.dateStr
			displayDate := ""
			switch cluster.dateStr {
			case todayStr:
				displayDate = "Hoje"
			case yesterdayStr:
				displayDate = "Ontem"
			default:
				if t, err := time.Parse("2006-01-02", cluster.dateStr); err == nil {
					displayDate = t.Format("02/01/2006")
				} else {
					displayDate = cluster.dateStr
				}
			}

			dateChip := styles.DateChipStyle.Render(displayDate)
			sb.WriteString(lipgloss.PlaceHorizontal(innerW, lipgloss.Center, dateChip))
			sb.WriteString("\n\n")
		}

		// Renderizar cada mensagem do cluster
		for i, msg := range cluster.messages {
			isFirst := (i == 0)
			isLast := (i == len(cluster.messages)-1)

			bubble := renderSingleBubble(msg, cluster.isFromMe, isGroup, isFirst, maxBubbleWidth)
			bWidth := lipgloss.Width(bubble)

			if cluster.isFromMe {
				pad := innerW - bWidth
				if pad > 0 {
					prefix := strings.Repeat(" ", pad)
					lines := strings.Split(bubble, "\n")
					for _, line := range lines {
						sb.WriteString(prefix)
						sb.WriteString(line)
						sb.WriteByte('\n')
					}
				} else {
					sb.WriteString(bubble)
					sb.WriteByte('\n')
				}
			} else {
				lines := strings.Split(bubble, "\n")
				for _, line := range lines {
					sb.WriteString(line)
					sb.WriteByte('\n')
				}
			}

			// Se for a última mensagem do turno, adiciona um espaço antes do próximo participante
			if isLast {
				sb.WriteByte('\n')
			}
		}
	}

	return sb.String()
}

func renderSingleBubble(msg *db.Message, isFromMe bool, isGroup bool, isFirstInCluster bool, maxBubbleWidth int) string {
	timeStr := msg.Timestamp.Format("15:04")
	var timeMeta string
	if isFromMe {
		var statusMark string
		switch msg.Status {
		case "READ":
			statusMark = " " + styles.TickReadStyle.Render("✓✓")
		case "DELIVERED":
			statusMark = " " + styles.TickDeliveredStyle.Render("✓✓")
		case "SENT":
			statusMark = " " + styles.TickSentStyle.Render("✓")
		default:
			statusMark = " " + styles.TickPendingStyle.Render("◌")
		}
		timeMeta = styles.MessageMetaStyle.Render(timeStr) + statusMark
	} else {
		timeMeta = styles.MessageMetaStyle.Render(timeStr)
	}

	contentW := maxBubbleWidth - 2
	if contentW < 12 {
		contentW = 12
	}

	var senderHeader string
	if isGroup && !isFromMe && isFirstInCluster {
		sender := msg.SenderName
		if sender == "" {
			sender = msg.SenderJID
		}
		senderHeader = lipgloss.NewStyle().
			Bold(true).
			Foreground(getSenderColor(msg.SenderJID, sender)).
			Render(sender)
	}

	timeW := lipgloss.Width(timeMeta)

	// Quebra o texto respeitando a largura máxima do balão
	rawParagraphs := strings.Split(msg.Text, "\n")
	var textLines []string
	for _, p := range rawParagraphs {
		if p == "" {
			textLines = append(textLines, "")
			continue
		}
		wrapped := wrapText(p, contentW)
		textLines = append(textLines, wrapped...)
	}

	var allLines []string
	if senderHeader != "" {
		allLines = append(allLines, senderHeader)
	}

	// Caso especial: mensagem curta de 1 linha sem cabeçalho -> coloca hora na mesma linha
	if len(textLines) == 1 && senderHeader == "" {
		line := textLines[0]
		lineW := lipgloss.Width(line)
		if lineW+2+timeW <= contentW {
			combined := line + "  " + timeMeta
			if isFromMe {
				return styles.SentMessageBubble.Render(combined)
			}
			return styles.RecvMessageBubble.Render(combined)
		}
	}

	// Multilinha ou com cabeçalho de grupo
	allLines = append(allLines, textLines...)

	// Determina a largura máxima necessária entre as linhas de conteúdo
	maxLineW := timeW
	for _, l := range allLines {
		w := lipgloss.Width(l)
		if w > maxLineW {
			maxLineW = w
		}
	}
	if maxLineW > contentW {
		maxLineW = contentW
	}

	// Tenta encaixar timeMeta no final da última linha
	lastIdx := len(allLines) - 1
	lastLine := allLines[lastIdx]
	lastLineW := lipgloss.Width(lastLine)

	if lastLineW+2+timeW <= maxLineW {
		pad := maxLineW - lastLineW - timeW
		allLines[lastIdx] = lastLine + strings.Repeat(" ", pad) + timeMeta
	} else if lastLineW+2+timeW <= contentW {
		// Pode expandir até contentW
		newMax := lastLineW + 2 + timeW
		pad := newMax - lastLineW - timeW
		allLines[lastIdx] = lastLine + strings.Repeat(" ", pad) + timeMeta
		maxLineW = newMax
	} else {
		// Não cabe na mesma linha: adiciona uma linha exclusiva para o timestamp alinhado à direita
		pad := maxLineW - timeW
		if pad < 0 {
			pad = 0
		}
		allLines = append(allLines, strings.Repeat(" ", pad)+timeMeta)
	}

	joined := strings.Join(allLines, "\n")
	if isFromMe {
		return styles.SentMessageBubble.Render(joined)
	}
	return styles.RecvMessageBubble.Render(joined)
}

func wrapText(text string, maxW int) []string {
	if lipgloss.Width(text) <= maxW {
		return []string{text}
	}

	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{text}
	}

	var lines []string
	var curLine strings.Builder

	for _, w := range words {
		wordW := lipgloss.Width(w)
		if curLine.Len() == 0 {
			if wordW > maxW {
				// Palavra maior que a linha inteira: força quebra por caracteres
				runes := []rune(w)
				for len(runes) > 0 {
					take := maxW
					if take > len(runes) {
						take = len(runes)
					}
					lines = append(lines, string(runes[:take]))
					runes = runes[take:]
				}
			} else {
				curLine.WriteString(w)
			}
		} else {
			if lipgloss.Width(curLine.String())+1+wordW <= maxW {
				curLine.WriteByte(' ')
				curLine.WriteString(w)
			} else {
				lines = append(lines, curLine.String())
				curLine.Reset()
				curLine.WriteString(w)
			}
		}
	}

	if curLine.Len() > 0 {
		lines = append(lines, curLine.String())
	}

	return lines
}
