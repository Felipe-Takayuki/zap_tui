package components

import (
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
)

func TestRenderMessageHistory_Empty(t *testing.T) {
	out := RenderMessageHistory(nil, 80, false)
	if !strings.Contains(out, "Nenhuma mensagem") {
		t.Errorf("esperava mensagem de conversa vazia, recebeu: %s", out)
	}
}

func TestRenderMessageHistory_OneOnOne(t *testing.T) {
	now := time.Now()
	msgs := []*db.Message{
		{
			ID:         "1",
			ChatJID:    "alice@s.whatsapp.net",
			SenderJID:  "alice@s.whatsapp.net",
			SenderName: "Alice",
			Text:       "Oi!",
			Timestamp:  now.Add(-5 * time.Minute),
			IsFromMe:   false,
		},
		{
			ID:         "2",
			ChatJID:    "alice@s.whatsapp.net",
			SenderJID:  "alice@s.whatsapp.net",
			SenderName: "Alice",
			Text:       "Tudo bem?",
			Timestamp:  now.Add(-4 * time.Minute),
			IsFromMe:   false,
		},
		{
			ID:         "3",
			ChatJID:    "alice@s.whatsapp.net",
			SenderJID:  "me",
			SenderName: "Você",
			Text:       "Tudo ótimo por aqui!",
			Timestamp:  now.Add(-2 * time.Minute),
			IsFromMe:   true,
			Status:     "READ",
		},
	}

	rendered := RenderMessageHistory(msgs, 80, false)

	// Em chat 1 a 1, estilo WhatsApp: não deve poluir os balões com "Alice" nem com "Você"
	if strings.Contains(rendered, "Alice") {
		t.Errorf("em chat 1 a 1, o nome do contato não deve aparecer dentro do balão, obteve:\n%s", rendered)
	}
	if strings.Contains(rendered, "Você") {
		t.Errorf("em chat 1 a 1, 'Você' não deve aparecer dentro do balão, obteve:\n%s", rendered)
	}

	// Verifica se os textos e ticks estão presentes
	if !strings.Contains(rendered, "Oi!") || !strings.Contains(rendered, "Tudo bem?") || !strings.Contains(rendered, "Tudo ótimo por aqui!") {
		t.Errorf("esperava que os textos das mensagens estivessem presentes")
	}

	// Verifica separador de data (Hoje)
	if !strings.Contains(rendered, "Hoje") {
		t.Errorf("esperava separador de data 'Hoje', obteve:\n%s", rendered)
	}

	// Verifica ticks azuis (READ)
	if !strings.Contains(rendered, "✓✓") {
		t.Errorf("esperava confirmação de leitura '✓✓'")
	}
}

func TestRenderMessageHistory_Group(t *testing.T) {
	now := time.Now()
	msgs := []*db.Message{
		{
			ID:         "1",
			ChatJID:    "group@g.us",
			SenderJID:  "alice@s.whatsapp.net",
			SenderName: "Alice",
			Text:       "Oi grupo!",
			Timestamp:  now.Add(-5 * time.Minute),
			IsFromMe:   false,
		},
		{
			ID:         "2",
			ChatJID:    "group@g.us",
			SenderJID:  "alice@s.whatsapp.net",
			SenderName: "Alice",
			Text:       "Reunião hoje?",
			Timestamp:  now.Add(-4 * time.Minute),
			IsFromMe:   false,
		},
		{
			ID:         "3",
			ChatJID:    "group@g.us",
			SenderJID:  "me",
			SenderName: "Você",
			Text:       "Sim, às 15h!",
			Timestamp:  now.Add(-2 * time.Minute),
			IsFromMe:   true,
			Status:     "DELIVERED",
		},
	}

	rendered := RenderMessageHistory(msgs, 80, true)

	// Em grupo: mensagens de outros exibem o nome do remetente (apenas uma vez por turno de mensagens)
	if !strings.Contains(rendered, "Alice") {
		t.Errorf("esperava nome de Alice no grupo")
	}
	if strings.Count(rendered, "Alice") != 1 {
		t.Errorf("esperava Alice apenas 1 vez no cabeçalho do bloco, apareceu %d vezes", strings.Count(rendered, "Alice"))
	}

	// Suas próprias mensagens não devem exibir "Você"
	if strings.Contains(rendered, "Você") {
		t.Errorf("mensagens próprias no grupo não devem exibir 'Você'")
	}
}

func TestRenderChatList(t *testing.T) {
	chats := []*db.Chat{
		{
			JID:         "alice@s.whatsapp.net",
			Name:        "Alice",
			LastMessage: "Oi!",
			IsGroup:     false,
		},
	}

	out := RenderChatList(chats, 0, 40, 20, true, 0, 1, 0, 1, 0, false, "", "")
	if !strings.Contains(out, "Contatos") {
		t.Errorf("esperava aba Contatos na renderização da lista, obteve: %s", out)
	}
	if !strings.Contains(out, "Grupos") {
		t.Errorf("esperava aba Grupos na renderização da lista, obteve: %s", out)
	}
	if !strings.Contains(out, "Todos") {
		t.Errorf("esperava aba Todos na renderização da lista, obteve: %s", out)
	}
	if !strings.Contains(out, "Arq") {
		t.Errorf("esperava aba Arquivados/Arq na renderização da lista, obteve: %s", out)
	}
	if !strings.Contains(out, "Alice") {
		t.Errorf("esperava contato Alice na lista, obteve: %s", out)
	}
}

func TestRenderMessageHistory_QuotedMessages(t *testing.T) {
	now := time.Now()
	msgs := []*db.Message{
		{
			ID:            "1",
			ChatJID:       "alice@s.whatsapp.net",
			SenderJID:     "alice@s.whatsapp.net",
			SenderName:    "Alice",
			Text:          "Faz sentido sim!",
			Timestamp:     now.Add(-2 * time.Minute),
			IsFromMe:      false,
			ReplyToID:     "0",
			ReplyToSender: "Você",
			ReplyToText:   "Vamos almoçar às 12h hoje?",
		},
		{
			ID:            "2",
			ChatJID:       "alice@s.whatsapp.net",
			SenderJID:     "me",
			SenderName:    "Você",
			Text:          "Fechado!",
			Timestamp:     now.Add(-1 * time.Minute),
			IsFromMe:      true,
			Status:        "READ",
			ReplyToID:     "1",
			ReplyToSender: "Alice",
			ReplyToText:   "Faz sentido sim!",
		},
		{
			ID:        "3",
			ChatJID:   "alice@s.whatsapp.net",
			SenderJID: "me",
			Text:      "Respondendo mensagem sem texto",
			Timestamp: now,
			IsFromMe:  true,
			Status:    "SENT",
			ReplyToID: "orig-empty",
		},
	}

	rendered := RenderMessageHistory(msgs, 80, false)

	if strings.Count(rendered, "▎") < 3 {
		t.Errorf("esperava ao menos 3 ocorrências da barra de citação '▎', obteve:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Você") || !strings.Contains(rendered, "Vamos almoçar às 12h hoje?") {
		t.Errorf("esperava autor e texto da citação no balão recebido, obteve:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Alice") || !strings.Contains(rendered, "Faz sentido sim!") {
		t.Errorf("esperava autor e texto da citação no balão enviado, obteve:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Mensagem") || !strings.Contains(rendered, "[Mensagem citada]") {
		t.Errorf("esperava fallback 'Mensagem' e '[Mensagem citada]' para citação sem autor/texto, obteve:\n%s", rendered)
	}
}

func TestRenderMessageHistoryWithSelection(t *testing.T) {
	now := time.Now()
	msgs := []*db.Message{
		{
			ID:         "1",
			ChatJID:    "alice@s.whatsapp.net",
			SenderJID:  "alice@s.whatsapp.net",
			SenderName: "Alice",
			Text:       "Primeira mensagem",
			Timestamp:  now.Add(-3 * time.Minute),
			IsFromMe:   false,
		},
		{
			ID:         "2",
			ChatJID:    "alice@s.whatsapp.net",
			SenderJID:  "me",
			SenderName: "Você",
			Text:       "Segunda mensagem",
			Timestamp:  now.Add(-2 * time.Minute),
			IsFromMe:   true,
			Status:     "DELIVERED",
		},
		{
			ID:         "3",
			ChatJID:    "alice@s.whatsapp.net",
			SenderJID:  "alice@s.whatsapp.net",
			SenderName: "Alice",
			Text:       "Última mensagem",
			Timestamp:  now.Add(-1 * time.Minute),
			IsFromMe:   false,
		},
	}

	noneOut, noneStart, noneEnd := RenderMessageHistoryWithSelection(msgs, 80, false, -1)
	if noneStart != -1 || noneEnd != -1 {
		t.Errorf("esperava (-1, -1) para selectedIdx=-1, obteve (%d, %d)", noneStart, noneEnd)
	}
	if strings.Contains(noneOut, "▶") {
		t.Errorf("não esperava marcador '▶' sem seleção")
	}

	firstOut, firstStart, firstEnd := RenderMessageHistoryWithSelection(msgs, 80, false, 0)
	if firstStart < 0 || firstEnd < firstStart {
		t.Errorf("intervalo inválido para primeira mensagem: (%d, %d)", firstStart, firstEnd)
	}
	if !strings.Contains(firstOut, "▶") {
		t.Errorf("esperava marcador '▶' ao selecionar primeira mensagem")
	}

	sentOut, sentStart, sentEnd := RenderMessageHistoryWithSelection(msgs, 80, false, 1)
	if sentStart < 0 || sentEnd < sentStart {
		t.Errorf("intervalo inválido para mensagem enviada: (%d, %d)", sentStart, sentEnd)
	}
	if !strings.Contains(sentOut, "▶") {
		t.Errorf("esperava marcador '▶' ao selecionar mensagem enviada")
	}

	lastOut, lastStart, lastEnd := RenderMessageHistoryWithSelection(msgs, 80, false, len(msgs)-1)
	if lastStart < 0 || lastEnd < lastStart {
		t.Errorf("intervalo inválido para última mensagem: (%d, %d)", lastStart, lastEnd)
	}
	if !strings.Contains(lastOut, "▶") {
		t.Errorf("esperava marcador '▶' ao selecionar última mensagem")
	}
	if lastStart <= firstStart {
		t.Errorf("esperava selStartLine da última mensagem (%d) > primeira (%d)", lastStart, firstStart)
	}
}
