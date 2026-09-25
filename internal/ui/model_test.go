package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/whatsapp"
)

func setupTestModel(t *testing.T) (*Model, *db.Store, func()) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.db")

	store, err := db.NewStore(dbPath)
	if err != nil {
		t.Fatalf("falha ao criar store de teste: %v", err)
	}

	cli, err := whatsapp.NewClient(dbPath, "", store, func(any) {})
	if err != nil {
		t.Fatalf("falha ao criar client whatsmeow: %v", err)
	}
	m := NewModel(cli, store)

	cleanup := func() {
		_ = store.Close()
	}
	return m, store, cleanup
}

func TestModel_Commands(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	// 1. Test /help
	_ = m.handleInputSubmit("/help")
	if !strings.Contains(m.status, "Comandos:") {
		t.Errorf("esperava status com comandos, obteve: %s", m.status)
	}

	// 2. Test /clear
	_ = m.handleInputSubmit("/clear")
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado', obteve: %s", m.status)
	}

	// 3. Test /find sem chat
	_ = m.handleInputSubmit("/find João")
	if !strings.Contains(m.status, "Nenhuma conversa encontrada") {
		t.Errorf("esperava 'Nenhuma conversa encontrada', obteve: %s", m.status)
	}

	// Adicionar chat de teste
	chat1 := &db.Chat{
		JID:             "5511999990001@s.whatsapp.net",
		Name:            "João Silva",
		IsGroup:         false,
		LastMessage:     "Olá",
		LastMessageTime: time.Now(),
	}
	chat2 := &db.Chat{
		JID:             "1234567890@g.us",
		Name:            "Dev Team",
		IsGroup:         true,
		LastMessage:     "Reunião amanhã",
		LastMessageTime: time.Now(),
	}
	_ = store.UpsertChat(chat1)
	_ = store.UpsertChat(chat2)
	m.chats = []*db.Chat{chat1, chat2}

	// 4. Test /find com sucesso (contato)
	cmd := m.handleInputSubmit("/find João")
	if cmd == nil {
		t.Errorf("esperava tea.Cmd não nulo ao selecionar chat encontrado")
	}
	if m.activeChat == nil || m.activeChat.Name != "João Silva" {
		t.Errorf("esperava chat ativo 'João Silva', obteve: %v", m.activeChat)
	}
	if m.activeTab != 0 {
		t.Errorf("esperava aba 0 (Contatos), obteve: %d", m.activeTab)
	}

	// 5. Test /find grupo
	_ = m.handleInputSubmit("/s Dev")
	if m.activeChat == nil || m.activeChat.Name != "Dev Team" {
		t.Errorf("esperava chat ativo 'Dev Team', obteve: %v", m.activeChat)
	}
	if m.activeTab != 1 {
		t.Errorf("esperava aba 1 (Grupos), obteve: %d", m.activeTab)
	}

	// 6. Test /name
	_ = m.handleInputSubmit("/name Devs Brasil")
	if m.activeChat.Name != "Devs Brasil" {
		t.Errorf("esperava nome alterado para 'Devs Brasil', obteve: %s", m.activeChat.Name)
	}

	// 7. Test comando desconhecido
	_ = m.handleInputSubmit("/foo")
	if !strings.Contains(m.status, "Comando desconhecido") {
		t.Errorf("esperava status de comando desconhecido, obteve: %s", m.status)
	}

	// 8. Test /more
	loadCmd := m.handleInputSubmit("/more")
	if loadCmd == nil {
		t.Errorf("esperava tea.Cmd não nulo para carregar mais mensagens")
	}
	if m.status != "Carregando mensagens anteriores..." {
		t.Errorf("esperava status carregando, obteve: %s", m.status)
	}
}
