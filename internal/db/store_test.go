package db

import (
	"fmt"
	"os"
	"testing"
	"time"
)

func TestStore_ChatsAndMessages(t *testing.T) {
	tempDB := "test_db.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	// 1. Inserir conversa
	now := time.Now().Truncate(time.Second)
	chat := &Chat{
		JID:             "5511999998888@s.whatsapp.net",
		Name:            "Contato Teste",
		LastMessage:     "Olá!",
		LastMessageTime: now,
		IsGroup:         false,
		UnreadCount:     1,
	}
	if err := store.UpsertChat(chat); err != nil {
		t.Fatalf("UpsertChat falhou: %v", err)
	}

	// 2. Recuperar conversas
	chats, err := store.GetChats()
	if err != nil {
		t.Fatalf("GetChats falhou: %v", err)
	}
	if len(chats) != 1 {
		t.Fatalf("esperado 1 chat, obtido %d", len(chats))
	}
	if chats[0].Name != "Contato Teste" {
		t.Errorf("esperado nome 'Contato Teste', obtido '%s'", chats[0].Name)
	}

	// 3. Inserir mensagens
	msg1 := &Message{
		ID:         "MSG-01",
		ChatJID:    chat.JID,
		SenderJID:  chat.JID,
		SenderName: "Contato Teste",
		Text:       "Mensagem 1",
		Timestamp:  now.Add(-1 * time.Minute),
		IsFromMe:   false,
		Status:     "DELIVERED",
	}
	msg2 := &Message{
		ID:         "MSG-02",
		ChatJID:    chat.JID,
		SenderJID:  "eu@s.whatsapp.net",
		SenderName: "Você",
		Text:       "Mensagem 2 de resposta",
		Timestamp:  now,
		IsFromMe:   true,
		Status:     "SENT",
	}

	if err := store.SaveMessage(msg1); err != nil {
		t.Fatalf("SaveMessage 1 falhou: %v", err)
	}
	if err := store.SaveMessage(msg2); err != nil {
		t.Fatalf("SaveMessage 2 falhou: %v", err)
	}

	// 4. Recuperar mensagens em ordem cronológica crescente
	msgs, err := store.GetMessages(chat.JID, 10)
	if err != nil {
		t.Fatalf("GetMessages falhou: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("esperado 2 mensagens, obtido %d", len(msgs))
	}
	if msgs[0].ID != "MSG-01" || msgs[1].ID != "MSG-02" {
		t.Errorf("ordem incorreta de mensagens: %+v", msgs)
	}

	// 5. Resetar contagem de não lidos
	if err := store.ResetUnread(chat.JID); err != nil {
		t.Fatalf("ResetUnread falhou: %v", err)
	}
	chats, _ = store.GetChats()
	if chats[0].UnreadCount != 0 {
		t.Errorf("esperado unread_count = 0, obtido %d", chats[0].UnreadCount)
	}
}

func TestStore_Batches(t *testing.T) {
	tempDB := "test_batch.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	var chats []*Chat
	for i := 0; i < 50; i++ {
		chats = append(chats, &Chat{
			JID:             fmt.Sprintf("chat-%d@s.whatsapp.net", i),
			Name:            fmt.Sprintf("Contato %d", i),
			LastMessage:     "Última msg",
			LastMessageTime: time.Now(),
		})
	}
	if err := store.UpsertChatsBatch(chats); err != nil {
		t.Fatalf("UpsertChatsBatch falhou: %v", err)
	}

	loadedChats, err := store.GetChats()
	if err != nil || len(loadedChats) != 50 {
		t.Fatalf("esperado 50 chats, obtido %d (err: %v)", len(loadedChats), err)
	}

	var msgs []*Message
	for i := 0; i < 100; i++ {
		msgs = append(msgs, &Message{
			ID:        fmt.Sprintf("M-%d", i),
			ChatJID:   "chat-0@s.whatsapp.net",
			SenderJID: "sender@s.whatsapp.net",
			Text:      fmt.Sprintf("Mensagem em lote %d", i),
			Timestamp: time.Now().Add(time.Duration(i) * time.Second),
			Status:    "DELIVERED",
		})
	}
	if err := store.SaveMessagesBatch(msgs); err != nil {
		t.Fatalf("SaveMessagesBatch falhou: %v", err)
	}

	loadedMsgs, err := store.GetMessages("chat-0@s.whatsapp.net", 35)
	if err != nil || len(loadedMsgs) != 35 {
		t.Fatalf("esperado 35 mensagens carregadas com limite, obtido %d", len(loadedMsgs))
	}
}

func TestHasKnownName(t *testing.T) {
	tests := []struct {
		name     string
		chatName string
		jid      string
		expected bool
	}{
		{"Nome com acento", "Mãe Érica", "5514999998888@s.whatsapp.net", true},
		{"Nome com emoji", "Ehdward 🧐", "5514999998888@s.whatsapp.net", true},
		{"Grupo com nome", "Grupo de Estudos 🚀", "1203630283921@g.us", true},
		{"Nome alfanumérico", "Padaria 24h", "5514999998888@s.whatsapp.net", true},
		{"Número puro", "5514999998888", "5514999998888@s.whatsapp.net", false},
		{"Número formatado", "+55 (14) 99999-8888", "5514999998888@s.whatsapp.net", false},
		{"LID numérico", "186664060227632", "186664060227632@lid", false},
		{"JID completo de usuário", "5514999998888@s.whatsapp.net", "5514999998888@s.whatsapp.net", false},
		{"JID completo de LID", "186664060227632@lid", "186664060227632@lid", false},
		{"JID de grupo sem nome", "120363418134402959@g.us", "120363418134402959@g.us", false},
		{"ID de grupo com hífen", "5514997386636-1460164132", "5514997386636-1460164132@g.us", false},
		{"Nome vazio", "", "5514999998888@s.whatsapp.net", false},
		{"Nome apenas espaços", "   ", "5514999998888@s.whatsapp.net", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := HasKnownName(tt.chatName, tt.jid)
			if got != tt.expected {
				t.Errorf("HasKnownName(%q, %q) = %v; esperado %v", tt.chatName, tt.jid, got, tt.expected)
			}
		})
	}
}

func TestStore_ArchivedAndUnknownNumbers(t *testing.T) {
	tempDB := "test_archived_filter.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	now := time.Now()

	// 1. Chat normal com nome conhecido e mensagem ativa
	chatKnown := &Chat{
		JID:             "5514999991111@s.whatsapp.net",
		Name:            "Amigo Conhecido",
		LastMessage:     "E aí!",
		LastMessageTime: now,
		IsArchived:      false,
	}

	// 2. Chat arquivado com nome conhecido e mensagem ativa
	chatArchived := &Chat{
		JID:             "5514999992222@s.whatsapp.net",
		Name:            "Grupo Arquivado",
		LastMessage:     "Silêncio...",
		LastMessageTime: now.Add(1 * time.Minute),
		IsArchived:      true,
	}

	// 3. Chat com número desconhecido (sem nome conhecido)
	chatUnknown := &Chat{
		JID:             "5514999993333@s.whatsapp.net",
		Name:            "5514999993333",
		LastMessage:     "Oferta imperdível!",
		LastMessageTime: now.Add(2 * time.Minute),
		IsArchived:      false,
	}

	// 4. Chat fantasma sem mensagens (não deve aparecer)
	chatEmpty := &Chat{
		JID:             "5514999994444@s.whatsapp.net",
		Name:            "Contato Sem Mensagem",
		LastMessage:     "",
		LastMessageTime: time.Time{},
		IsArchived:      false,
	}

	if err := store.UpsertChat(chatKnown); err != nil {
		t.Fatalf("falha ao inserir chatKnown: %v", err)
	}
	if err := store.UpsertChat(chatArchived); err != nil {
		t.Fatalf("falha ao inserir chatArchived: %v", err)
	}
	if err := store.UpsertChat(chatUnknown); err != nil {
		t.Fatalf("falha ao inserir chatUnknown: %v", err)
	}
	if err := store.UpsertChat(chatEmpty); err != nil {
		t.Fatalf("falha ao inserir chatEmpty: %v", err)
	}

	// GetChats deve retornar APENAS o chatKnown
	chats, err := store.GetChats()
	if err != nil {
		t.Fatalf("GetChats falhou: %v", err)
	}
	if len(chats) != 1 {
		t.Fatalf("esperado exatamente 1 chat visível, obtido %d", len(chats))
	}
	if chats[0].JID != chatKnown.JID {
		t.Errorf("esperado chat %s, obtido %s", chatKnown.JID, chats[0].JID)
	}

	// Ao desarquivar chatArchived, ele deve passar a aparecer
	if err := store.UpdateChatArchived(chatArchived.JID, false); err != nil {
		t.Fatalf("falha ao desarquivar: %v", err)
	}
	chats, _ = store.GetChats()
	if len(chats) != 2 {
		t.Fatalf("esperado 2 chats após desarquivar, obtido %d", len(chats))
	}

	// Ao renomear chatUnknown para um nome conhecido, ele passa a aparecer
	if err := store.UpdateChatName(chatUnknown.JID, "Novo Contato Salvo"); err != nil {
		t.Fatalf("falha ao renomear: %v", err)
	}
	chats, _ = store.GetChats()
	if len(chats) != 3 {
		t.Fatalf("esperado 3 chats após renomear contato, obtido %d", len(chats))
	}
}
