package db

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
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

func TestStore_MostRecentOrdering(t *testing.T) {
	tempDB := "test_ordering.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	t1 := time.Now().Add(-2 * time.Hour).Truncate(time.Second)
	t2 := time.Now().Add(-1 * time.Hour).Truncate(time.Second)
	t3 := time.Now().Truncate(time.Second)

	chat1 := &Chat{JID: "5511911111111@s.whatsapp.net", Name: "Chat Um", LastMessage: "Antigo", LastMessageTime: t1}
	chat2 := &Chat{JID: "5511922222222@s.whatsapp.net", Name: "Chat Dois", LastMessage: "Intermediário", LastMessageTime: t2}
	chat3 := &Chat{JID: "5511933333333@s.whatsapp.net", Name: "Chat Tres", LastMessage: "Mais Recente", LastMessageTime: t3}

	_ = store.UpsertChat(chat1)
	_ = store.UpsertChat(chat2)
	_ = store.UpsertChat(chat3)

	chats, err := store.GetChats()
	if err != nil || len(chats) != 3 {
		t.Fatalf("esperado 3 chats, obtido %d (err: %v)", len(chats), err)
	}
	if chats[0].JID != chat3.JID || chats[1].JID != chat2.JID || chats[2].JID != chat1.JID {
		t.Errorf("ordem incorreta de chats por data mais recente: [0]=%s, [1]=%s, [2]=%s", chats[0].Name, chats[1].Name, chats[2].Name)
	}

	// Enviamos uma mensagem nova no chat1 tornando-o o mais recente de todos
	t4 := time.Now().Add(10 * time.Minute).Truncate(time.Second)
	msgNew := &Message{
		ID:        "M-NEW",
		ChatJID:   chat1.JID,
		SenderJID: chat1.JID,
		Text:      "Nova mensagem agora!",
		Timestamp: t4,
	}
	_ = store.SaveMessage(msgNew)
	_ = store.UpdateChatLastMessage(chat1.JID, chat1.Name, msgNew.Text, msgNew.Timestamp, true, false)

	chats, err = store.GetChats()
	if err != nil || len(chats) != 3 {
		t.Fatalf("esperado 3 chats, obtido %d", len(chats))
	}
	if chats[0].JID != chat1.JID {
		t.Errorf("esperado chat1 no topo após nova mensagem, mas [0]=%s", chats[0].Name)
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
		{"Status WhatsApp", "Maria Fernanda", "status@broadcast", false},
		{"Canal broadcast", "Avisos Gerais", "123456@broadcast", false},
		{"Canal newsletter", "Notícias Tech", "120363243236802715@newsletter", false},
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

	// 5. Chat de status do WhatsApp (não deve aparecer)
	chatStatus := &Chat{
		JID:             "status@broadcast",
		Name:            "Maria Fernanda",
		LastMessage:     "Status recente",
		LastMessageTime: now.Add(3 * time.Minute),
		IsArchived:      false,
	}

	// 6. Chat de newsletter/canal (não deve aparecer)
	chatNewsletter := &Chat{
		JID:             "120363243236802715@newsletter",
		Name:            "Canal Tech",
		LastMessage:     "Novidades de hoje",
		LastMessageTime: now.Add(4 * time.Minute),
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
	if err := store.UpsertChat(chatStatus); err != nil {
		t.Fatalf("falha ao inserir chatStatus: %v", err)
	}
	if err := store.UpsertChat(chatNewsletter); err != nil {
		t.Fatalf("falha ao inserir chatNewsletter: %v", err)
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

	// GetArchivedChats deve retornar APENAS o chatArchived
	archivedChats, err := store.GetArchivedChats()
	if err != nil {
		t.Fatalf("GetArchivedChats falhou: %v", err)
	}
	if len(archivedChats) != 1 {
		t.Fatalf("esperado exatamente 1 chat arquivado, obtido %d", len(archivedChats))
	}
	if archivedChats[0].JID != chatArchived.JID {
		t.Errorf("esperado chat arquivado %s, obtido %s", chatArchived.JID, archivedChats[0].JID)
	}

	// GetAllChats deve retornar chatKnown e chatArchived (ocultando ainda status, newsletter e desconhecidos)
	allChats, err := store.GetAllChats()
	if err != nil {
		t.Fatalf("GetAllChats falhou: %v", err)
	}
	if len(allChats) != 2 {
		t.Fatalf("esperado exatamente 2 chats conhecidos (ativo + arquivado), obtido %d", len(allChats))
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

func TestStore_LIDConsolidation(t *testing.T) {
	tempDB := "test_lid_merge.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	// Simula a tabela whatsmeow_lid_map
	_, err = store.db.Exec(`
		CREATE TABLE IF NOT EXISTS whatsmeow_lid_map (
			lid TEXT PRIMARY KEY,
			pn TEXT UNIQUE NOT NULL
		);
		INSERT INTO whatsmeow_lid_map (lid, pn) VALUES ('67289269428366', '5515996403327');
	`)
	if err != nil {
		t.Fatalf("falha ao criar whatsmeow_lid_map: %v", err)
	}

	now := time.Now()
	// Chat do número de telefone com o nome da agenda
	chatPN := &Chat{
		JID:             "5515996403327@s.whatsapp.net",
		Name:            "Paul Fatec",
		LastMessage:     "Mensagem antiga",
		LastMessageTime: now.Add(-2 * time.Hour),
	}
	// Chat do LID com o PushName "Paulo" e mensagem nova
	chatLID := &Chat{
		JID:             "67289269428366@lid",
		Name:            "Paulo",
		LastMessage:     "oi",
		LastMessageTime: now,
	}

	_ = store.UpsertChat(chatPN)
	// Inserir chatLID diretamente no banco para simular estado antes da consolidação
	_, _ = store.db.Exec(`
		INSERT INTO local_chats (jid, name, last_message, last_message_time, is_group, is_archived, unread_count)
		VALUES (?, ?, ?, ?, 0, 0, 1)
	`, chatLID.JID, chatLID.Name, chatLID.LastMessage, chatLID.LastMessageTime)

	// Mensagem associada ao LID
	msgLID := &Message{
		ID:         "MSG-LID-1",
		ChatJID:    "67289269428366@lid",
		SenderJID:  "67289269428366:77@lid",
		SenderName: "Paulo",
		Text:       "oi",
		Timestamp:  now,
		IsFromMe:   false,
		Status:     "DELIVERED",
	}
	_, _ = store.db.Exec(`
		INSERT INTO local_messages (id, chat_jid, sender_jid, sender_name, text, timestamp, is_from_me, status)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, msgLID.ID, msgLID.ChatJID, msgLID.SenderJID, msgLID.SenderName, msgLID.Text, msgLID.Timestamp, msgLID.IsFromMe, msgLID.Status)

	// Executa a consolidação
	if err := store.ConsolidateLIDChats(); err != nil {
		t.Fatalf("ConsolidateLIDChats falhou: %v", err)
	}

	chats, err := store.GetChats()
	if err != nil {
		t.Fatalf("GetChats falhou: %v", err)
	}

	// Deve haver apenas 1 chat e não 2 duplicados
	if len(chats) != 1 {
		t.Fatalf("esperado apenas 1 chat consolidado, obtido %d", len(chats))
	}
	c := chats[0]
	if c.JID != "5515996403327@s.whatsapp.net" {
		t.Errorf("esperado JID canonical 5515996403327@s.whatsapp.net, obtido %s", c.JID)
	}
	if c.Name != "Paul Fatec" {
		t.Errorf("esperado nome mantido 'Paul Fatec', obtido %s", c.Name)
	}
	if c.LastMessage != "oi" {
		t.Errorf("esperado última mensagem 'oi', obtido %s", c.LastMessage)
	}

	// Verifica se a mensagem foi migrada para o JID do telefone
	msgs, err := store.GetMessages("5515996403327@s.whatsapp.net", 10)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("esperado 1 mensagem migrada no chat de telefone, obtido %d (err: %v)", len(msgs), err)
	}
	if msgs[0].ID != "MSG-LID-1" || msgs[0].Text != "oi" {
		t.Errorf("conteúdo incorreto da mensagem migrada: %+v", msgs[0])
	}
}

func TestNormalizeSearchText(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Mãe Érica", "mae erica"},
		{"João Conceição", "joao conceicao"},
		{"CAFÉ com Açúcar", "cafe com acucar"},
		{"SemAcento123", "semacento123"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := NormalizeSearchText(tt.input); got != tt.expected {
			t.Errorf("NormalizeSearchText(%q) = %q; esperado %q", tt.input, got, tt.expected)
		}
	}
}

func TestFormatPhoneDisplay(t *testing.T) {
	tests := []struct {
		jid      string
		expected string
	}{
		{"5511999998888@s.whatsapp.net", "+55 11 99999-8888"},
		{"551199998888@s.whatsapp.net", "+55 11 9999-8888"},
		{"5511999998888:12@s.whatsapp.net", "+55 11 99999-8888"},
		{"14155550199@s.whatsapp.net", "+14155550199"},
		{"12345@s.whatsapp.net", "Contato da agenda"},
		{"186664060227632@lid", "Contato da agenda"},
		{"1203630283921@g.us", "Contato da agenda"},
		{"", "Contato da agenda"},
	}
	for _, tt := range tests {
		if got := FormatPhoneDisplay(tt.jid); got != tt.expected {
			t.Errorf("FormatPhoneDisplay(%q) = %q; esperado %q", tt.jid, got, tt.expected)
		}
	}
}

func TestStore_GetContacts(t *testing.T) {
	tempDB := "test_contacts.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	// Sem tabela whatsmeow_contacts deve retornar nil, nil
	contacts, err := store.GetContacts()
	if err != nil || contacts != nil {
		t.Fatalf("esperado nil, nil sem whatsmeow_contacts; obtido %v, %v", contacts, err)
	}

	_, err = store.db.Exec(`
		CREATE TABLE whatsmeow_lid_map (
			lid TEXT PRIMARY KEY,
			pn TEXT UNIQUE NOT NULL
		);
		INSERT INTO whatsmeow_lid_map (lid, pn) VALUES ('999000111222', '5511999991111');

		CREATE TABLE whatsmeow_contacts (
			their_jid TEXT PRIMARY KEY,
			full_name TEXT,
			first_name TEXT,
			business_name TEXT,
			push_name TEXT
		);
		INSERT INTO whatsmeow_contacts (their_jid, full_name, first_name, business_name, push_name) VALUES
			('5511999991111@s.whatsapp.net', 'Ana Silva', 'Ana', '', 'Aninha'),
			('999000111222@lid', '', '', 'Ana Store', 'Aninha LID'),
			('5511999992222@s.whatsapp.net', '', '', '', 'Carlos Push'),
			('5511999993333@s.whatsapp.net', '', '', 'Padaria Central', ''),
			('5511999994444@s.whatsapp.net', '', '', '', '5511999994444'),
			('status@broadcast', 'Status User', '', '', ''),
			('120363243236802715@newsletter', 'News Canal', '', '', '');
	`)
	if err != nil {
		t.Fatalf("falha ao popular tabelas de teste: %v", err)
	}

	contacts, err = store.GetContacts()
	if err != nil {
		t.Fatalf("GetContacts falhou: %v", err)
	}
	if len(contacts) != 3 {
		t.Fatalf("esperado 3 contatos válidos, obtido %d: %+v", len(contacts), contacts)
	}

	byJID := make(map[string]*Contact)
	for _, c := range contacts {
		byJID[c.JID] = c
	}

	ana, ok := byJID["5511999991111@s.whatsapp.net"]
	if !ok {
		t.Fatalf("contato Ana não encontrado pelo JID canônico")
	}
	if ana.Name != "Ana Silva" || !ana.IsSaved || ana.BusinessName != "Ana Store" {
		t.Errorf("dados inesperados para Ana após merge: %+v", ana)
	}

	carlos, ok := byJID["5511999992222@s.whatsapp.net"]
	if !ok {
		t.Fatalf("contato Carlos não encontrado")
	}
	if carlos.Name != "Carlos Push" || carlos.IsSaved {
		t.Errorf("dados inesperados para Carlos: %+v", carlos)
	}

	padaria, ok := byJID["5511999993333@s.whatsapp.net"]
	if !ok {
		t.Fatalf("contato Padaria não encontrado")
	}
	if padaria.Name != "Padaria Central" || padaria.IsSaved {
		t.Errorf("dados inesperados para Padaria: %+v", padaria)
	}
}

func TestStore_UpdateChatLastMessage_PreservesKnownName(t *testing.T) {
	tempDB := "test_preserve_name.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	t1 := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	t2 := time.Now().Truncate(time.Second)

	// Grupo com nome conhecido
	groupJID := "1203630283921@g.us"
	if err := store.UpsertChat(&Chat{
		JID:             groupJID,
		Name:            "Grupo Família",
		LastMessage:     "Bom dia",
		LastMessageTime: t1,
		IsGroup:         true,
	}); err != nil {
		t.Fatalf("UpsertChat grupo falhou: %v", err)
	}

	// Atualiza com nome do remetente — não deve sobrescrever nome do grupo
	if err := store.UpdateChatLastMessage(groupJID, "João", "Tudo bem?", t2, true, false); err != nil {
		t.Fatalf("UpdateChatLastMessage grupo falhou: %v", err)
	}
	gotGroup, err := store.GetChat(groupJID)
	if err != nil {
		t.Fatalf("GetChat grupo falhou: %v", err)
	}
	if gotGroup.Name != "Grupo Família" {
		t.Errorf("nome do grupo foi sobrescrito: obtido %q, esperado %q", gotGroup.Name, "Grupo Família")
	}
	if !gotGroup.IsGroup {
		t.Errorf("esperado IsGroup = true")
	}

	// Contato com nome conhecido
	contactJID := "5511999998888@s.whatsapp.net"
	if err := store.UpsertChat(&Chat{
		JID:             contactJID,
		Name:            "Maria Salva",
		LastMessage:     "Oi",
		LastMessageTime: t1,
		IsGroup:         false,
	}); err != nil {
		t.Fatalf("UpsertChat contato falhou: %v", err)
	}

	// Não deve sobrescrever com "Você" ou número bruto
	_ = store.UpdateChatLastMessage(contactJID, "Você", "Resposta", t2, false, true)
	gotContact, _ := store.GetChat(contactJID)
	if gotContact.Name != "Maria Salva" {
		t.Errorf("nome do contato foi sobrescrito por 'Você': obtido %q", gotContact.Name)
	}

	_ = store.UpdateChatLastMessage(contactJID, "5511999998888", "Nova msg", t2.Add(time.Second), true, false)
	gotContact, _ = store.GetChat(contactJID)
	if gotContact.Name != "Maria Salva" {
		t.Errorf("nome do contato foi sobrescrito por número bruto: obtido %q", gotContact.Name)
	}

	// Inserção de novo grupo inexistente deve marcar is_group = true
	newGroupJID := "1203639999999@g.us"
	if err := store.UpdateChatLastMessage(newGroupJID, "Novo Grupo", "Olá", t2, true, false); err != nil {
		t.Fatalf("UpdateChatLastMessage novo grupo falhou: %v", err)
	}
	newGroup, err := store.GetChat(newGroupJID)
	if err != nil {
		t.Fatalf("GetChat novo grupo falhou: %v", err)
	}
	if !newGroup.IsGroup || newGroup.Name != "Novo Grupo" {
		t.Errorf("novo grupo com campos inesperados: %+v", newGroup)
	}
}

func TestStore_GetOldestMessage(t *testing.T) {
	tempDB := "test_oldest_message.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	chatJID := "5511999998888@s.whatsapp.net"

	// Chat sem mensagens deve retornar erro
	if msg, err := store.GetOldestMessage(chatJID); err == nil || msg != nil {
		t.Fatalf("esperado erro para chat sem mensagens, obtido msg=%+v err=%v", msg, err)
	}

	now := time.Now().Truncate(time.Second)
	msgs := []*Message{
		{
			ID:        "MSG-NEW",
			ChatJID:   chatJID,
			SenderJID: chatJID,
			Text:      "Mais recente",
			Timestamp: now,
			Status:    "DELIVERED",
		},
		{
			ID:        "MSG-OLDEST",
			ChatJID:   chatJID,
			SenderJID: chatJID,
			Text:      "Mais antiga",
			Timestamp: now.Add(-2 * time.Hour),
			Status:    "DELIVERED",
		},
		{
			ID:        "MSG-MID",
			ChatJID:   chatJID,
			SenderJID: chatJID,
			Text:      "Intermediária",
			Timestamp: now.Add(-1 * time.Hour),
			Status:    "DELIVERED",
		},
	}
	if err := store.SaveMessagesBatch(msgs); err != nil {
		t.Fatalf("SaveMessagesBatch falhou: %v", err)
	}

	oldest, err := store.GetOldestMessage(chatJID)
	if err != nil {
		t.Fatalf("GetOldestMessage falhou: %v", err)
	}
	if oldest.ID != "MSG-OLDEST" || oldest.Text != "Mais antiga" {
		t.Errorf("mensagem mais antiga inesperada: %+v", oldest)
	}
}

func TestStore_ReplyMetadataAndGetMessageByID(t *testing.T) {
	tempDB := "test_reply_metadata.sqlite"
	defer os.Remove(tempDB)
	defer os.Remove(tempDB + "-wal")
	defer os.Remove(tempDB + "-shm")

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao criar banco de teste: %v", err)
	}
	defer store.Close()

	chatJID := "5511999998888@s.whatsapp.net"
	now := time.Now().Truncate(time.Second)

	// SaveMessage com metadados de resposta (também será a mensagem mais antiga)
	msg1 := &Message{
		ID:            "MSG-REPLY-1",
		ChatJID:       chatJID,
		SenderJID:     chatJID,
		SenderName:    "Alice",
		Text:          "Respondendo via SaveMessage",
		Timestamp:     now.Add(-2 * time.Minute),
		IsFromMe:      false,
		Status:        "DELIVERED",
		ReplyToID:     "ORIG-1",
		ReplyToSender: "Bob",
		ReplyToText:   "Mensagem original 1",
	}
	if err := store.SaveMessage(msg1); err != nil {
		t.Fatalf("SaveMessage falhou: %v", err)
	}

	// SaveMessagesBatch com metadados de resposta
	batch := []*Message{
		{
			ID:            "MSG-REPLY-2",
			ChatJID:       chatJID,
			SenderJID:     "eu@s.whatsapp.net",
			SenderName:    "Você",
			Text:          "Respondendo via Batch",
			Timestamp:     now.Add(-1 * time.Minute),
			IsFromMe:      true,
			Status:        "SENT",
			ReplyToID:     "MSG-REPLY-1",
			ReplyToSender: "Alice",
			ReplyToText:   "Respondendo via SaveMessage",
		},
	}
	if err := store.SaveMessagesBatch(batch); err != nil {
		t.Fatalf("SaveMessagesBatch falhou: %v", err)
	}

	// GetMessages recupera os campos de resposta
	msgs, err := store.GetMessages(chatJID, 10)
	if err != nil {
		t.Fatalf("GetMessages falhou: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("esperado 2 mensagens, obtido %d", len(msgs))
	}
	if msgs[0].ReplyToID != "ORIG-1" || msgs[0].ReplyToSender != "Bob" || msgs[0].ReplyToText != "Mensagem original 1" {
		t.Errorf("GetMessages[0] perdeu metadados de resposta: %+v", msgs[0])
	}
	if msgs[1].ReplyToID != "MSG-REPLY-1" || msgs[1].ReplyToSender != "Alice" || msgs[1].ReplyToText != "Respondendo via SaveMessage" {
		t.Errorf("GetMessages[1] perdeu metadados de resposta: %+v", msgs[1])
	}

	// GetOldestMessage recupera os campos de resposta
	oldest, err := store.GetOldestMessage(chatJID)
	if err != nil {
		t.Fatalf("GetOldestMessage falhou: %v", err)
	}
	if oldest.ID != "MSG-REPLY-1" || oldest.ReplyToID != "ORIG-1" || oldest.ReplyToSender != "Bob" || oldest.ReplyToText != "Mensagem original 1" {
		t.Errorf("GetOldestMessage perdeu metadados de resposta: %+v", oldest)
	}

	// GetMessageByID recupera os campos de resposta
	byID, err := store.GetMessageByID("MSG-REPLY-2")
	if err != nil {
		t.Fatalf("GetMessageByID falhou: %v", err)
	}
	if byID.ID != "MSG-REPLY-2" || byID.ReplyToID != "MSG-REPLY-1" || byID.ReplyToSender != "Alice" || byID.ReplyToText != "Respondendo via SaveMessage" {
		t.Errorf("GetMessageByID retornou metadados inesperados: %+v", byID)
	}

	// Re-gravação via SaveMessage sem ReplyTo* deve preservar metadados existentes e atualizar demais campos
	updated1 := &Message{
		ID:         "MSG-REPLY-1",
		ChatJID:    chatJID,
		SenderJID:  chatJID,
		SenderName: "Alice",
		Text:       "Texto atualizado",
		Timestamp:  msg1.Timestamp,
		IsFromMe:   false,
		Status:     "READ",
	}
	if err := store.SaveMessage(updated1); err != nil {
		t.Fatalf("SaveMessage (update) falhou: %v", err)
	}
	got1, err := store.GetMessageByID("MSG-REPLY-1")
	if err != nil {
		t.Fatalf("GetMessageByID após update falhou: %v", err)
	}
	if got1.Text != "Texto atualizado" || got1.Status != "READ" {
		t.Errorf("demais campos não foram atualizados: %+v", got1)
	}
	if got1.ReplyToID != "ORIG-1" || got1.ReplyToSender != "Bob" || got1.ReplyToText != "Mensagem original 1" {
		t.Errorf("SaveMessage sem ReplyTo* não preservou metadados: %+v", got1)
	}

	// Re-gravação via SaveMessagesBatch sem ReplyTo* deve preservar metadados existentes e atualizar demais campos
	updated2 := []*Message{
		{
			ID:         "MSG-REPLY-2",
			ChatJID:    chatJID,
			SenderJID:  "eu@s.whatsapp.net",
			SenderName: "Você",
			Text:       "Batch atualizado",
			Timestamp:  batch[0].Timestamp,
			IsFromMe:   true,
			Status:     "READ",
		},
	}
	if err := store.SaveMessagesBatch(updated2); err != nil {
		t.Fatalf("SaveMessagesBatch (update) falhou: %v", err)
	}
	got2, err := store.GetMessageByID("MSG-REPLY-2")
	if err != nil {
		t.Fatalf("GetMessageByID após batch update falhou: %v", err)
	}
	if got2.Text != "Batch atualizado" || got2.Status != "READ" {
		t.Errorf("demais campos do batch não foram atualizados: %+v", got2)
	}
	if got2.ReplyToID != "MSG-REPLY-1" || got2.ReplyToSender != "Alice" || got2.ReplyToText != "Respondendo via SaveMessage" {
		t.Errorf("SaveMessagesBatch sem ReplyTo* não preservou metadados: %+v", got2)
	}
}

func TestStore_MediaMetadataAndCache(t *testing.T) {
	tempDB := filepath.Join(t.TempDir(), "test_media.sqlite")

	// 1. Cria um banco legado sem as colunas media_* para validar migração retrocompatível
	legacyDB, err := sql.Open("sqlite", fmt.Sprintf("file:%s", tempDB))
	if err != nil {
		t.Fatalf("falha ao criar banco legado: %v", err)
	}
	_, err = legacyDB.Exec(`
		CREATE TABLE local_messages (
			id TEXT PRIMARY KEY,
			chat_jid TEXT NOT NULL,
			sender_jid TEXT NOT NULL,
			sender_name TEXT,
			text TEXT NOT NULL,
			timestamp DATETIME NOT NULL,
			is_from_me BOOLEAN NOT NULL DEFAULT 0,
			status TEXT NOT NULL DEFAULT 'SENT',
			reply_to_id TEXT NOT NULL DEFAULT '',
			reply_to_sender TEXT NOT NULL DEFAULT '',
			reply_to_text TEXT NOT NULL DEFAULT ''
		);
		INSERT INTO local_messages (id, chat_jid, sender_jid, sender_name, text, timestamp, is_from_me, status)
		VALUES ('LEGACY-1', '5511999998888@s.whatsapp.net', '5511999998888@s.whatsapp.net', 'Alice', 'Antiga', '2026-01-01 10:00:00+00:00', 0, 'DELIVERED');
	`)
	if err != nil {
		_ = legacyDB.Close()
		t.Fatalf("falha ao popular banco legado: %v", err)
	}
	_ = legacyDB.Close()

	store, err := NewStore(tempDB)
	if err != nil {
		t.Fatalf("falha ao abrir/migrar banco legado: %v", err)
	}
	defer store.Close()

	legacyMsg, err := store.GetMessageByID("LEGACY-1")
	if err != nil {
		t.Fatalf("GetMessageByID legado falhou: %v", err)
	}
	if legacyMsg.HasMedia() || legacyMsg.CanDownloadMedia() {
		t.Errorf("mensagem legada não deveria ter mídia: %+v", legacyMsg)
	}

	// 2. SaveMessage e SaveMessagesBatch com todos os campos de mídia (incluindo BLOBs)
	chatJID := "5511999998888@s.whatsapp.net"
	now := time.Now().Truncate(time.Second)

	imgKey := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	imgSHA := []byte{10, 20, 30, 40}
	imgEncSHA := []byte{50, 60, 70, 80}
	imgThumb := []byte{0xFF, 0xD8, 0xFF, 0xE0}

	imgMsg := &Message{
		ID:                 "MEDIA-IMG-1",
		ChatJID:            chatJID,
		SenderJID:          chatJID,
		SenderName:         "Alice",
		Text:               "Foto da viagem",
		Timestamp:          now.Add(-2 * time.Minute),
		IsFromMe:           false,
		Status:             "DELIVERED",
		MediaType:          MediaTypeImage,
		MediaMimeType:      "image/jpeg",
		MediaDirectPath:    "/v/t62.7118-24/img1",
		MediaURL:           "https://mmg.whatsapp.net/img1",
		MediaKey:           imgKey,
		MediaFileSHA256:    imgSHA,
		MediaFileEncSHA256: imgEncSHA,
		MediaFileLength:    123456,
		MediaWidth:         1280,
		MediaHeight:        720,
		MediaSeconds:       0,
		MediaIsAnimated:    false,
		MediaThumbnail:     imgThumb,
		MediaLocalPath:     "/tmp/cache/img1.jpg",
	}
	if err := store.SaveMessage(imgMsg); err != nil {
		t.Fatalf("SaveMessage mídia falhou: %v", err)
	}

	vidKey := []byte{9, 8, 7, 6, 5, 4, 3, 2}
	vidThumb := []byte{0x89, 0x50, 0x4E, 0x47}
	stickerKey := []byte{11, 22, 33, 44}

	batch := []*Message{
		{
			ID:                 "MEDIA-VID-1",
			ChatJID:            chatJID,
			SenderJID:          "eu@s.whatsapp.net",
			SenderName:         "Você",
			Text:               "Vídeo curto",
			Timestamp:          now.Add(-1 * time.Minute),
			IsFromMe:           true,
			Status:             "SENT",
			MediaType:          MediaTypeVideo,
			MediaMimeType:      "video/mp4",
			MediaDirectPath:    "/v/t62.7161-24/vid1",
			MediaURL:           "https://mmg.whatsapp.net/vid1",
			MediaKey:           vidKey,
			MediaFileSHA256:    []byte{1, 1, 1},
			MediaFileEncSHA256: []byte{2, 2, 2},
			MediaFileLength:    987654321,
			MediaWidth:         1920,
			MediaHeight:        1080,
			MediaSeconds:       15,
			MediaIsAnimated:    true,
			MediaThumbnail:     vidThumb,
		},
		{
			ID:              "MEDIA-STK-1",
			ChatJID:         chatJID,
			SenderJID:       chatJID,
			SenderName:      "Alice",
			Text:            "",
			Timestamp:       now,
			IsFromMe:        false,
			Status:          "DELIVERED",
			MediaType:       MediaTypeSticker,
			MediaMimeType:   "image/webp",
			MediaDirectPath: "/v/t62.15575-24/stk1",
			MediaKey:        stickerKey,
			MediaWidth:      512,
			MediaHeight:     512,
			MediaIsAnimated: true,
		},
	}
	if err := store.SaveMessagesBatch(batch); err != nil {
		t.Fatalf("SaveMessagesBatch mídia falhou: %v", err)
	}

	// GetMessages verifica todos os campos
	msgs, err := store.GetMessages(chatJID, 10)
	if err != nil {
		t.Fatalf("GetMessages falhou: %v", err)
	}
	if len(msgs) != 4 {
		t.Fatalf("esperado 4 mensagens, obtido %d", len(msgs))
	}

	gotImg := msgs[1]
	if gotImg.ID != "MEDIA-IMG-1" || gotImg.MediaType != MediaTypeImage || gotImg.MediaMimeType != "image/jpeg" ||
		gotImg.MediaDirectPath != "/v/t62.7118-24/img1" || gotImg.MediaURL != "https://mmg.whatsapp.net/img1" ||
		!bytes.Equal(gotImg.MediaKey, imgKey) || !bytes.Equal(gotImg.MediaFileSHA256, imgSHA) ||
		!bytes.Equal(gotImg.MediaFileEncSHA256, imgEncSHA) || gotImg.MediaFileLength != 123456 ||
		gotImg.MediaWidth != 1280 || gotImg.MediaHeight != 720 ||
		!bytes.Equal(gotImg.MediaThumbnail, imgThumb) || gotImg.MediaLocalPath != "/tmp/cache/img1.jpg" {
		t.Errorf("GetMessages retornou campos de imagem inesperados: %+v", gotImg)
	}
	if !gotImg.HasMedia() || !gotImg.CanDownloadMedia() {
		t.Errorf("esperado HasMedia=true e CanDownloadMedia=true para imagem")
	}

	gotVid := msgs[2]
	if gotVid.ID != "MEDIA-VID-1" || gotVid.MediaType != MediaTypeVideo || gotVid.MediaFileLength != 987654321 ||
		gotVid.MediaSeconds != 15 || !gotVid.MediaIsAnimated || !bytes.Equal(gotVid.MediaThumbnail, vidThumb) {
		t.Errorf("GetMessages retornou campos de vídeo inesperados: %+v", gotVid)
	}

	// GetOldestMessage com mídia (torna MEDIA-OLDEST a mais antiga)
	oldestMedia := &Message{
		ID:              "MEDIA-OLDEST",
		ChatJID:         chatJID,
		SenderJID:       chatJID,
		Text:            "Mais antiga com figurinha",
		Timestamp:       time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
		Status:          "DELIVERED",
		MediaType:       MediaTypeSticker,
		MediaMimeType:   "image/webp",
		MediaKey:        stickerKey,
		MediaFileLength: 4242,
		MediaIsAnimated: true,
	}
	if err := store.SaveMessage(oldestMedia); err != nil {
		t.Fatalf("SaveMessage oldestMedia falhou: %v", err)
	}
	gotOldest, err := store.GetOldestMessage(chatJID)
	if err != nil {
		t.Fatalf("GetOldestMessage falhou: %v", err)
	}
	if gotOldest.ID != "MEDIA-OLDEST" || gotOldest.MediaType != MediaTypeSticker ||
		!bytes.Equal(gotOldest.MediaKey, stickerKey) || gotOldest.MediaFileLength != 4242 || !gotOldest.MediaIsAnimated {
		t.Errorf("GetOldestMessage retornou campos de mídia inesperados: %+v", gotOldest)
	}

	// 3. ON CONFLICT(id) DO UPDATE deve preservar MediaLocalPath, MediaThumbnail e demais metadados
	syncOverwrite := &Message{
		ID:        "MEDIA-IMG-1",
		ChatJID:   chatJID,
		SenderJID: chatJID,
		Text:      "Foto da viagem (sync)",
		Timestamp: imgMsg.Timestamp,
		Status:    "READ",
		MediaType: MediaTypeImage,
	}
	if err := store.SaveMessage(syncOverwrite); err != nil {
		t.Fatalf("SaveMessage syncOverwrite falhou: %v", err)
	}
	afterOverwrite, err := store.GetMessageByID("MEDIA-IMG-1")
	if err != nil {
		t.Fatalf("GetMessageByID após syncOverwrite falhou: %v", err)
	}
	if afterOverwrite.Text != "Foto da viagem (sync)" || afterOverwrite.Status != "READ" {
		t.Errorf("texto/status não atualizados: %+v", afterOverwrite)
	}
	if afterOverwrite.MediaLocalPath != "/tmp/cache/img1.jpg" || !bytes.Equal(afterOverwrite.MediaThumbnail, imgThumb) ||
		!bytes.Equal(afterOverwrite.MediaKey, imgKey) || afterOverwrite.MediaFileLength != 123456 {
		t.Errorf("upsert sem mídia não preservou cache/metadados: %+v", afterOverwrite)
	}

	// Mesmo teste via SaveMessagesBatch
	batchOverwrite := []*Message{
		{
			ID:        "MEDIA-VID-1",
			ChatJID:   chatJID,
			SenderJID: "eu@s.whatsapp.net",
			Text:      "Vídeo curto (batch sync)",
			Timestamp: batch[0].Timestamp,
			IsFromMe:  true,
			Status:    "READ",
		},
	}
	if err := store.SaveMessagesBatch(batchOverwrite); err != nil {
		t.Fatalf("SaveMessagesBatch batchOverwrite falhou: %v", err)
	}
	afterBatch, err := store.GetMessageByID("MEDIA-VID-1")
	if err != nil {
		t.Fatalf("GetMessageByID após batchOverwrite falhou: %v", err)
	}
	if afterBatch.MediaType != MediaTypeVideo || !bytes.Equal(afterBatch.MediaThumbnail, vidThumb) ||
		!bytes.Equal(afterBatch.MediaKey, vidKey) || !afterBatch.MediaIsAnimated || afterBatch.MediaFileLength != 987654321 {
		t.Errorf("batch upsert sem mídia não preservou metadados: %+v", afterBatch)
	}

	// 4. UpdateMessageMediaCache atualiza caminho local e thumbnail sem apagar quando vazio
	newThumb := []byte{1, 2, 3, 4}
	if err := store.UpdateMessageMediaCache("MEDIA-STK-1", "/tmp/cache/stk1.webp", newThumb); err != nil {
		t.Fatalf("UpdateMessageMediaCache falhou: %v", err)
	}
	gotStk, err := store.GetMessageByID("MEDIA-STK-1")
	if err != nil {
		t.Fatalf("GetMessageByID MEDIA-STK-1 falhou: %v", err)
	}
	if gotStk.MediaLocalPath != "/tmp/cache/stk1.webp" || !bytes.Equal(gotStk.MediaThumbnail, newThumb) {
		t.Errorf("UpdateMessageMediaCache não persistiu valores: %+v", gotStk)
	}

	// Atualizar somente o path não deve apagar thumbnail existente
	if err := store.UpdateMessageMediaCache("MEDIA-STK-1", "/tmp/cache/stk1_v2.webp", nil); err != nil {
		t.Fatalf("UpdateMessageMediaCache (apenas path) falhou: %v", err)
	}
	gotStk2, _ := store.GetMessageByID("MEDIA-STK-1")
	if gotStk2.MediaLocalPath != "/tmp/cache/stk1_v2.webp" || !bytes.Equal(gotStk2.MediaThumbnail, newThumb) {
		t.Errorf("UpdateMessageMediaCache (apenas path) apagou thumbnail: %+v", gotStk2)
	}
}
