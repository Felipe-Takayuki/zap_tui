package components

import (
	"fmt"
	"strings"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/styles"

	"github.com/charmbracelet/lipgloss"
)

type messageCluster struct {
	senderJID  string
	senderName string
	isFromMe   bool
	dateStr    string
	messages   []*db.Message
}

// RenderMessageHistory renderiza a lista de mensagens separada e agrupada por contato
func RenderMessageHistory(messages []*db.Message, width int) string {
	if len(messages) == 0 {
		return lipgloss.NewStyle().
			Foreground(styles.ColorTextMuted).
			Padding(2, 2).
			Render("Nenhuma mensagem nesta conversa ainda.\nDigite algo abaixo para começar a conversar!")
	}

	innerW := width - 2
	if innerW < 20 {
		innerW = 20
	}

	// Largura máxima do balão (70% da viewport ou até 58 caracteres)
	maxBubbleWidth := innerW * 72 / 100
	if maxBubbleWidth < 22 {
		maxBubbleWidth = innerW - 2
	}
	if maxBubbleWidth > 58 {
		maxBubbleWidth = 58
	}

	// 1. Agrupar mensagens consecutivas por contato (clusterização por remetente)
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

		// Condições para agrupar no mesmo bloco do contato:
		// - Mesmo remetente (isFromMe e senderJID iguais)
		// - Mesma data
		// - Intervalo de tempo menor que 10 minutos
		if lastCluster.isFromMe == msg.IsFromMe &&
			lastCluster.senderJID == senderID &&
			lastCluster.dateStr == dateStr &&
			msg.Timestamp.Sub(lastMsg.Timestamp) < 10*time.Minute {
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

	contentStyle := lipgloss.NewStyle().
		Width(maxBubbleWidth - 2).
		Foreground(styles.ColorTextPrimary)

	// 2. Renderizar cada cluster por contato
	for _, cluster := range clusters {
		// Separador de Data quando o dia muda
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

			dividerText := fmt.Sprintf("── %s ──", displayDate)
			dividerPill := styles.DateDividerStyle.Width(innerW).Render(dividerText)
			sb.WriteString(dividerPill)
			sb.WriteByte('\n')
		}

		// Cabeçalho do contato para este bloco de mensagens
		var header string
		if cluster.isFromMe {
			header = styles.YouHeaderStyle.Render("Você")
		} else {
			sender := cluster.senderName
			if sender == "" {
				sender = cluster.senderJID
			}
			header = styles.ContactHeaderStyle.Render(sender)
		}

		// Monta as mensagens deste bloco
		var msgItems []string
		msgItems = append(msgItems, header)

		for _, msg := range cluster.messages {
			timeStr := msg.Timestamp.Format("15:04")
			statusMark := ""
			if msg.IsFromMe {
				switch msg.Status {
				case "DELIVERED", "READ":
					statusMark = " ✓✓"
				case "SENT":
					statusMark = " ✓"
				default:
					statusMark = " ◌"
				}
			}

			timeMeta := styles.MessageMetaStyle.Render(timeStr + statusMark)
			bodyText := contentStyle.Render(msg.Text)

			msgBlock := lipgloss.JoinVertical(lipgloss.Left, bodyText, lipgloss.NewStyle().Align(lipgloss.Right).Width(maxBubbleWidth-2).Render(timeMeta))
			msgItems = append(msgItems, msgBlock)
		}

		blockContent := lipgloss.JoinVertical(lipgloss.Left, msgItems...)

		if cluster.isFromMe {
			bubble := styles.SentMessageBubble.Width(maxBubbleWidth).Render(blockContent)
			bWidth := lipgloss.Width(bubble)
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
			bubble := styles.RecvMessageBubble.Width(maxBubbleWidth).Render(blockContent)
			sb.WriteString(bubble)
			sb.WriteByte('\n')
		}
	}

	return sb.String()
}
