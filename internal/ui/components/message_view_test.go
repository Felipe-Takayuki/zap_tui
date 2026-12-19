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
