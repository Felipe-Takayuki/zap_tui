package components

import (
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
)

func TestRenderMessageHistory_Empty(t *testing.T) {
	out := RenderMessageHistory(nil, 80)
	if !strings.Contains(out, "Nenhuma mensagem") {
		t.Errorf("esperava mensagem de conversa vazia, recebeu: %s", out)
	}
}

func TestRenderMessageHistory_Clusters(t *testing.T) {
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
		},
	}

	rendered := RenderMessageHistory(msgs, 80)

	// Verifica se o nome Alice e Você aparecem
	if !strings.Contains(rendered, "Alice") {
		t.Errorf("esperava encontrar cabeçalho 'Alice' no render, obteve:\n%s", rendered)
	}
	if !strings.Contains(rendered, "Você") {
		t.Errorf("esperava encontrar cabeçalho 'Você' no render, obteve:\n%s", rendered)
	}

	// Como as 2 primeiras mensagens são de Alice dentro de 5 minutos, o nome dela deve aparecer apenas 1 vez
	if strings.Count(rendered, "Alice") != 1 {
		t.Errorf("esperava que Alice aparecesse exatamente 1 vez devido ao agrupamento, apareceu %d vezes", strings.Count(rendered, "Alice"))
	}

	// Verifica se os textos estão presentes
	if !strings.Contains(rendered, "Oi!") || !strings.Contains(rendered, "Tudo bem?") || !strings.Contains(rendered, "Tudo ótimo por aqui!") {
		t.Errorf("esperava que os textos das mensagens estivessem presentes")
	}

	// Verifica separador de data (Hoje)
	if !strings.Contains(rendered, "Hoje") {
		t.Errorf("esperava separador de data 'Hoje', obteve:\n%s", rendered)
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

	out := RenderChatList(chats, 0, 40, 20, true, 0, 1, 0)
	if !strings.Contains(out, "Contatos") {
		t.Errorf("esperava aba Contatos na renderização da lista, obteve: %s", out)
	}
	if !strings.Contains(out, "Grupos") {
		t.Errorf("esperava aba Grupos na renderização da lista, obteve: %s", out)
	}
	if !strings.Contains(out, "Alice") {
		t.Errorf("esperava contato Alice na lista, obteve: %s", out)
	}
}
