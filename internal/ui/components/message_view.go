package components

import (
	"strings"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/media"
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
	rendered, _, _ := RenderMessageHistoryWithSelection(messages, width, isGroup, -1)
	return rendered
}

// RenderMessageHistoryWithSelection renderiza o histórico destacando a mensagem selecionada
// e retornando as linhas inicial e final (0-indexed) do balão selecionado.
func RenderMessageHistoryWithSelection(messages []*db.Message, width int, isGroup bool, selectedIdx int) (string, int, int) {
	return RenderMessageHistoryWithMediaState(messages, width, isGroup, selectedIdx, nil)
}

// RenderMessageHistoryWithMediaState renderiza o histórico com destaque opcional e estado de download de mídia.
func RenderMessageHistoryWithMediaState(messages []*db.Message, width int, isGroup bool, selectedIdx int, downloading map[string]bool) (string, int, int) {
	if len(messages) == 0 {
		empty := lipgloss.NewStyle().
			Foreground(styles.ColorTextMuted).
			Padding(2, 2).
			Render("Nenhuma mensagem nesta conversa ainda.\nEnvie uma mensagem abaixo para começar a conversar!")
		return empty, -1, -1
	}

	innerW := width - 2
	if innerW < 20 {
		innerW = 20
	}

	// Largura máxima do balão (72% da viewport ou até 56 caracteres)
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

	curLine := 0
	msgIdx := 0
	selStartLine := -1
	selEndLine := -1
	marker := styles.SelectedBubbleMarkerStyle.Render("▶")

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
			chipLine := lipgloss.PlaceHorizontal(innerW, lipgloss.Center, dateChip)
			sb.WriteString(chipLine)
			sb.WriteString("\n\n")
			curLine += strings.Count(chipLine, "\n") + 2
		}

		// Renderizar cada mensagem do cluster
		for i, msg := range cluster.messages {
			isFirst := (i == 0)
			isLast := (i == len(cluster.messages)-1)
			isSelected := (msgIdx == selectedIdx)

			bubbleMaxW := maxBubbleWidth
			if isSelected && bubbleMaxW > 16 {
				bubbleMaxW -= 2
			}

			isDownloading := downloading != nil && downloading[msg.ID]
			bubble := renderSingleBubble(msg, cluster.isFromMe, isGroup, isFirst, bubbleMaxW, isDownloading)
			bWidth := lipgloss.Width(bubble)
			lines := strings.Split(bubble, "\n")

			if isSelected {
				selStartLine = curLine
				selEndLine = curLine + len(lines) - 1
			}

			if cluster.isFromMe {
				pad := innerW - bWidth
				for li, line := range lines {
					if isSelected && pad >= 2 {
						if li == 0 {
							sb.WriteString(strings.Repeat(" ", pad-2))
							sb.WriteString(marker)
							sb.WriteByte(' ')
						} else {
							sb.WriteString(strings.Repeat(" ", pad))
						}
					} else if pad > 0 {
						sb.WriteString(strings.Repeat(" ", pad))
					}
					sb.WriteString(line)
					sb.WriteByte('\n')
				}
			} else {
				for li, line := range lines {
					if isSelected {
						if li == 0 {
							sb.WriteString(marker)
							sb.WriteByte(' ')
						} else {
							sb.WriteString("  ")
						}
					}
					sb.WriteString(line)
					sb.WriteByte('\n')
				}
			}

			curLine += len(lines)
			msgIdx++

			// Se for a última mensagem do turno, adiciona um espaço antes do próximo participante
			if isLast {
				sb.WriteByte('\n')
				curLine++
			}
		}
	}

	return sb.String(), selStartLine, selEndLine
}

func truncateWithEllipsis(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxW {
		return s
	}
	runes := []rune(s)
	if maxW == 1 {
		return "…"
	}
	var b strings.Builder
	curW := 0
	for _, r := range runes {
		rw := lipgloss.Width(string(r))
		if curW+rw > maxW-1 {
			break
		}
		b.WriteRune(r)
		curW += rw
	}
	b.WriteRune('…')
	return b.String()
}

func buildQuoteBlock(msg *db.Message, isFromMe bool, contentW int) (rawLines []struct {
	text     string
	isAuthor bool
}, quoteBg lipgloss.Color) {
	author := strings.TrimSpace(msg.ReplyToSender)
	if author == "" {
		author = "Mensagem"
	}

	quoteText := strings.ReplaceAll(msg.ReplyToText, "\r\n", " ")
	quoteText = strings.ReplaceAll(quoteText, "\n", " ")
	quoteText = strings.TrimSpace(quoteText)
	if quoteText == "" {
		quoteText = "[Mensagem citada]"
	}

	quoteTextW := contentW - 2
	if quoteTextW < 8 {
		quoteTextW = 8
	}

	author = truncateWithEllipsis(author, quoteTextW)
	wrappedQuote := wrapText(quoteText, quoteTextW)
	if len(wrappedQuote) > 2 {
		line2 := truncateWithEllipsis(wrappedQuote[1]+" "+strings.Join(wrappedQuote[2:], " "), quoteTextW)
		wrappedQuote = []string{wrappedQuote[0], line2}
	}

	quoteBg = styles.ColorRecvQuoteBg
	if isFromMe {
		quoteBg = styles.ColorSentQuoteBg
	}

	rawLines = append(rawLines, struct {
		text     string
		isAuthor bool
	}{text: author, isAuthor: true})

	for _, ql := range wrappedQuote {
		rawLines = append(rawLines, struct {
			text     string
			isAuthor bool
		}{text: ql, isAuthor: false})
	}
	return rawLines, quoteBg
}

func renderSingleBubble(msg *db.Message, isFromMe bool, isGroup bool, isFirstInCluster bool, maxBubbleWidth int, isDownloading bool) string {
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

	hasQuote := msg.ReplyToText != "" || msg.ReplyToID != ""
	var quoteRaw []struct {
		text     string
		isAuthor bool
	}
	var quoteBg lipgloss.Color
	if hasQuote {
		quoteRaw, quoteBg = buildQuoteBlock(msg, isFromMe, contentW)
	}

	timeW := lipgloss.Width(timeMeta)

	// Renderização especial para mensagens com mídia (imagem, figurinha ou vídeo)
	if msg.HasMedia() {
		bubbleBg := styles.ColorRecvBubble
		bgHex := "#202C33"
		if isFromMe {
			bubbleBg = styles.ColorSentBubble
			bgHex = "#005C4B"
		}

		maxThumbCols := 28
		maxThumbRows := 10
		if msg.MediaType == db.MediaTypeSticker {
			maxThumbCols = 18
			maxThumbRows = 9
		}
		if maxThumbCols > contentW {
			maxThumbCols = contentW
		}

		thumbLines := media.RenderInlineANSI(msg, bgHex, maxThumbCols, maxThumbRows)
		thumbW := 0
		if len(thumbLines) > 0 {
			thumbW = lipgloss.Width(thumbLines[0])
		}

		badgeText := media.FormatMediaBadge(msg, msg.MediaLocalPath != "", isDownloading)
		badgeLines := wrapText(badgeText, contentW)

		caption := media.ExtractMediaCaption(msg)
		var captionLines []string
		if caption != "" {
			for _, p := range strings.Split(caption, "\n") {
				if p == "" {
					captionLines = append(captionLines, "")
					continue
				}
				captionLines = append(captionLines, wrapText(p, contentW)...)
			}
		}

		maxLineW := timeW
		if senderHeader != "" {
			if w := lipgloss.Width(senderHeader); w > maxLineW {
				maxLineW = w
			}
		}
		if hasQuote {
			for _, qr := range quoteRaw {
				if w := 2 + lipgloss.Width(qr.text); w > maxLineW {
					maxLineW = w
				}
			}
		}
		if thumbW > maxLineW {
			maxLineW = thumbW
		}
		for _, bl := range badgeLines {
			if w := lipgloss.Width(bl); w > maxLineW {
				maxLineW = w
			}
		}
		for _, cl := range captionLines {
			if w := lipgloss.Width(cl); w > maxLineW {
				maxLineW = w
			}
		}
		if maxLineW > contentW {
			maxLineW = contentW
		}

		bubblePadStyle := lipgloss.NewStyle().Background(bubbleBg)
		badgeStyle := styles.MediaMetaStyle.Background(bubbleBg)

		var allLines []string
		if senderHeader != "" {
			allLines = append(allLines, senderHeader)
		}
		if hasQuote {
			barStyle := styles.QuoteBarStyle.Background(quoteBg)
			authorStyle := styles.QuoteAuthorStyle.Background(quoteBg)
			textStyle := styles.QuoteTextStyle.Background(quoteBg)
			padStyle := lipgloss.NewStyle().Background(quoteBg)
			bar := barStyle.Render("▎ ")
			for _, qr := range quoteRaw {
				curW := 2 + lipgloss.Width(qr.text)
				pad := maxLineW - curW
				if pad < 0 {
					pad = 0
				}
				var body string
				if qr.isAuthor {
					body = authorStyle.Render(qr.text)
				} else {
					body = textStyle.Render(qr.text)
				}
				if pad > 0 {
					body += padStyle.Render(strings.Repeat(" ", pad))
				}
				allLines = append(allLines, bar+body)
			}
		}

		for _, tl := range thumbLines {
			pad := maxLineW - thumbW
			if pad > 0 {
				allLines = append(allLines, tl+bubblePadStyle.Render(strings.Repeat(" ", pad)))
			} else {
				allLines = append(allLines, tl)
			}
		}

		extraTimeLine := ""
		if len(captionLines) > 0 {
			for _, bl := range badgeLines {
				pad := maxLineW - lipgloss.Width(bl)
				if pad < 0 {
					pad = 0
				}
				line := badgeStyle.Render(bl)
				if pad > 0 {
					line += bubblePadStyle.Render(strings.Repeat(" ", pad))
				}
				allLines = append(allLines, line)
			}

			lastIdx := len(captionLines) - 1
			lastLine := captionLines[lastIdx]
			lastLineW := lipgloss.Width(lastLine)
			if lastLineW+2+timeW <= maxLineW {
				pad := maxLineW - lastLineW - timeW
				captionLines[lastIdx] = lastLine + strings.Repeat(" ", pad) + timeMeta
			} else if lastLineW+2+timeW <= contentW {
				newMax := lastLineW + 2 + timeW
				pad := newMax - lastLineW - timeW
				captionLines[lastIdx] = lastLine + strings.Repeat(" ", pad) + timeMeta
				maxLineW = newMax
			} else {
				pad := maxLineW - timeW
				if pad < 0 {
					pad = 0
				}
				extraTimeLine = strings.Repeat(" ", pad) + timeMeta
			}
			allLines = append(allLines, captionLines...)
		} else if len(badgeLines) > 0 {
			for i, bl := range badgeLines {
				blW := lipgloss.Width(bl)
				if i == len(badgeLines)-1 {
					if blW+2+timeW <= maxLineW {
						pad := maxLineW - blW - timeW
						allLines = append(allLines, badgeStyle.Render(bl)+bubblePadStyle.Render(strings.Repeat(" ", pad))+timeMeta)
					} else if blW+2+timeW <= contentW {
						newMax := blW + 2 + timeW
						pad := newMax - blW - timeW
						allLines = append(allLines, badgeStyle.Render(bl)+bubblePadStyle.Render(strings.Repeat(" ", pad))+timeMeta)
						maxLineW = newMax
					} else {
						pad := maxLineW - blW
						if pad < 0 {
							pad = 0
						}
						line := badgeStyle.Render(bl)
						if pad > 0 {
							line += bubblePadStyle.Render(strings.Repeat(" ", pad))
						}
						allLines = append(allLines, line)
						tPad := maxLineW - timeW
						if tPad < 0 {
							tPad = 0
						}
						extraTimeLine = strings.Repeat(" ", tPad) + timeMeta
					}
				} else {
					pad := maxLineW - blW
					if pad < 0 {
						pad = 0
					}
					line := badgeStyle.Render(bl)
					if pad > 0 {
						line += bubblePadStyle.Render(strings.Repeat(" ", pad))
					}
					allLines = append(allLines, line)
				}
			}
		} else {
			tPad := maxLineW - timeW
			if tPad < 0 {
				tPad = 0
			}
			extraTimeLine = strings.Repeat(" ", tPad) + timeMeta
		}

		if extraTimeLine != "" {
			allLines = append(allLines, extraTimeLine)
		}

		joined := strings.Join(allLines, "\n")
		if isFromMe {
			return styles.SentMessageBubble.Render(joined)
		}
		return styles.RecvMessageBubble.Render(joined)
	}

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

	// Caso especial: mensagem curta de 1 linha sem cabeçalho nem citação -> coloca hora na mesma linha
	if len(textLines) == 1 && senderHeader == "" && !hasQuote {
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

	// Determina a largura máxima necessária entre todas as linhas de conteúdo
	maxLineW := timeW
	if senderHeader != "" {
		if w := lipgloss.Width(senderHeader); w > maxLineW {
			maxLineW = w
		}
	}
	if hasQuote {
		for _, qr := range quoteRaw {
			if w := 2 + lipgloss.Width(qr.text); w > maxLineW {
				maxLineW = w
			}
		}
	}
	for _, l := range textLines {
		if w := lipgloss.Width(l); w > maxLineW {
			maxLineW = w
		}
	}
	if maxLineW > contentW {
		maxLineW = contentW
	}

	// Tenta encaixar timeMeta no final da última linha de texto
	lastIdx := len(textLines) - 1
	lastLine := textLines[lastIdx]
	lastLineW := lipgloss.Width(lastLine)
	extraTimeLine := ""

	if lastLineW+2+timeW <= maxLineW {
		pad := maxLineW - lastLineW - timeW
		textLines[lastIdx] = lastLine + strings.Repeat(" ", pad) + timeMeta
	} else if lastLineW+2+timeW <= contentW {
		// Pode expandir até contentW
		newMax := lastLineW + 2 + timeW
		pad := newMax - lastLineW - timeW
		textLines[lastIdx] = lastLine + strings.Repeat(" ", pad) + timeMeta
		maxLineW = newMax
	} else {
		// Não cabe na mesma linha: adiciona uma linha exclusiva para o timestamp alinhado à direita
		pad := maxLineW - timeW
		if pad < 0 {
			pad = 0
		}
		extraTimeLine = strings.Repeat(" ", pad) + timeMeta
	}

	var allLines []string
	if senderHeader != "" {
		allLines = append(allLines, senderHeader)
	}
	if hasQuote {
		barStyle := styles.QuoteBarStyle.Background(quoteBg)
		authorStyle := styles.QuoteAuthorStyle.Background(quoteBg)
		textStyle := styles.QuoteTextStyle.Background(quoteBg)
		padStyle := lipgloss.NewStyle().Background(quoteBg)
		bar := barStyle.Render("▎ ")
		for _, qr := range quoteRaw {
			curW := 2 + lipgloss.Width(qr.text)
			pad := maxLineW - curW
			if pad < 0 {
				pad = 0
			}
			var body string
			if qr.isAuthor {
				body = authorStyle.Render(qr.text)
			} else {
				body = textStyle.Render(qr.text)
			}
			if pad > 0 {
				body += padStyle.Render(strings.Repeat(" ", pad))
			}
			allLines = append(allLines, bar+body)
		}
	}
	allLines = append(allLines, textLines...)
	if extraTimeLine != "" {
		allLines = append(allLines, extraTimeLine)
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
