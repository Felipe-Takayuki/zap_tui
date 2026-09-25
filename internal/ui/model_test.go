package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/whatsapp"

	tea "github.com/charmbracelet/bubbletea"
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

func TestModel_ArchivedTabAndCommands(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	cActive := &db.Chat{
		JID:             "5511999990001@s.whatsapp.net",
		Name:            "Alice",
		IsGroup:         false,
		IsArchived:      false,
		LastMessage:     "Oi!",
		LastMessageTime: time.Now(),
	}
	gActive := &db.Chat{
		JID:             "1234567890@g.us",
		Name:            "Dev Team",
		IsGroup:         true,
		IsArchived:      false,
		LastMessage:     "Reunião",
		LastMessageTime: time.Now().Add(-1 * time.Minute),
	}
	gArchived := &db.Chat{
		JID:             "9876543210@g.us",
		Name:            "Old Project",
		IsGroup:         true,
		IsArchived:      true,
		LastMessage:     "Projeto finalizado",
		LastMessageTime: time.Now().Add(-2 * time.Minute),
	}
	cArchived := &db.Chat{
		JID:             "5511999990002@s.whatsapp.net",
		Name:            "Bob Former",
		IsGroup:         false,
		IsArchived:      true,
		LastMessage:     "Até logo",
		LastMessageTime: time.Now().Add(-3 * time.Minute),
	}

	_ = store.UpsertChat(cActive)
	_ = store.UpsertChat(gActive)
	_ = store.UpsertChat(gArchived)
	_ = store.UpsertChat(cArchived)

	m.chats = []*db.Chat{cActive, gActive, gArchived, cArchived}

	// 1. Verificar contagem de abas
	contacts, groups, all, archived := m.tabCounts()
	if contacts != 1 || groups != 1 || all != 2 || archived != 2 {
		t.Fatalf("contagens incorretas: contacts=%d, groups=%d, all=%d, archived=%d", contacts, groups, all, archived)
	}

	// 2. Verificar filtragem de currentChats por aba
	m.activeTab = 0 // Contatos
	if chats := m.currentChats(); len(chats) != 1 || chats[0].Name != "Alice" {
		t.Errorf("aba Contatos esperava apenas Alice, obteve %d chats", len(chats))
	}

	m.activeTab = 1 // Grupos
	if chats := m.currentChats(); len(chats) != 1 || chats[0].Name != "Dev Team" {
		t.Errorf("aba Grupos esperava apenas Dev Team, obteve %d chats", len(chats))
	}

	m.activeTab = 2 // Todos ativos
	if chats := m.currentChats(); len(chats) != 2 {
		t.Errorf("aba Todos esperava 2 chats ativos, obteve %d", len(chats))
	}

	m.activeTab = 3 // Arquivados
	if chats := m.currentChats(); len(chats) != 2 {
		t.Errorf("aba Arquivados esperava 2 chats arquivados, obteve %d", len(chats))
	}

	// 3. Testar comando /find para chat arquivado -> deve mudar automaticamente para aba 3
	_ = m.handleInputSubmit("/find Bob")
	if m.activeChat == nil || m.activeChat.Name != "Bob Former" {
		t.Fatalf("esperava selecionar 'Bob Former', obteve %v", m.activeChat)
	}
	if m.activeTab != 3 {
		t.Errorf("esperava que a busca por chat arquivado selecionasse a aba 3, obteve %d", m.activeTab)
	}

	// 4. Testar /unarchive
	_ = m.handleInputSubmit("/unarchive")
	if m.activeChat.IsArchived {
		t.Errorf("esperava que chat estivesse desarquivado")
	}
	if !strings.Contains(m.status, "desarquivada") {
		t.Errorf("status inesperado após desarquivar: %s", m.status)
	}

	// 5. Testar /archive
	_ = m.handleInputSubmit("/archive")
	if !m.activeChat.IsArchived {
		t.Errorf("esperava que chat estivesse arquivado")
	}
	if !strings.Contains(m.status, "arquivada") {
		t.Errorf("status inesperado após arquivar: %s", m.status)
	}

	// 6. Testar navegação de abas no teclado
	m.focus = 0 // FocusList
	// Pressionar tecla 4
	m.Update(mockKey("4"))
	if m.activeTab != 3 {
		t.Errorf("tecla '4' esperava aba 3, obteve %d", m.activeTab)
	}

	// Navegar para a direita com 'right': 3 -> 0
	m.Update(mockKey("right"))
	if m.activeTab != 0 {
		t.Errorf("seta direita a partir da aba 3 esperava aba 0, obteve %d", m.activeTab)
	}

	// Navegar para a esquerda com 'left': 0 -> 3
	m.Update(mockKey("left"))
	if m.activeTab != 3 {
		t.Errorf("seta esquerda a partir da aba 0 esperava aba 3, obteve %d", m.activeTab)
	}
}

func mockKey(s string) tea.KeyMsg {
	switch s {
	case "right":
		return tea.KeyMsg{Type: tea.KeyRight}
	case "left":
		return tea.KeyMsg{Type: tea.KeyLeft}
	case "up":
		return tea.KeyMsg{Type: tea.KeyUp}
	case "down":
		return tea.KeyMsg{Type: tea.KeyDown}
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}
