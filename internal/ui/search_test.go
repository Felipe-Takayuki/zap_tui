package ui

import (
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/views"
	"zap_tui/internal/whatsapp"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSearchContactsAndChats_AccentInsensitive(t *testing.T) {
	now := time.Now()
	chats := []*db.Chat{
		{JID: "5511999990001@s.whatsapp.net", Name: "João Silva", LastMessage: "Oi", LastMessageTime: now},
		{JID: "5511999990002@s.whatsapp.net", Name: "Mãe ❤️", LastMessage: "Bjs", LastMessageTime: now},
		{JID: "5511999990003@s.whatsapp.net", Name: "Carlos Souza", LastMessage: "E aí", LastMessageTime: now},
	}

	gotJoao := SearchContactsAndChats("joao", chats, nil)
	if len(gotJoao) != 1 || gotJoao[0].Name != "João Silva" {
		t.Fatalf("esperava ['João Silva'] para 'joao', obteve: %+v", gotJoao)
	}

	gotMae := SearchContactsAndChats("mae", chats, nil)
	if len(gotMae) != 1 || gotMae[0].Name != "Mãe ❤️" {
		t.Fatalf("esperava ['Mãe ❤️'] para 'mae', obteve: %+v", gotMae)
	}
}

func TestSearchContactsAndChats_MultiTokenNonContiguous(t *testing.T) {
	chats := []*db.Chat{
		{JID: "5511999990010@s.whatsapp.net", Name: "João Vítor Magalhães", LastMessageTime: time.Now()},
		{JID: "5511999990011@s.whatsapp.net", Name: "João Pedro", LastMessageTime: time.Now()},
		{JID: "5511999990012@s.whatsapp.net", Name: "Ana Magalhães", LastMessageTime: time.Now()},
	}

	got := SearchContactsAndChats("joao magalhaes", chats, nil)
	if len(got) != 1 || got[0].Name != "João Vítor Magalhães" {
		t.Fatalf("esperava apenas 'João Vítor Magalhães', obteve: %d resultado(s)", len(got))
	}
}

func TestSearchContactsAndChats_DirectoryContactsAndDedup(t *testing.T) {
	now := time.Now()
	chats := []*db.Chat{
		{JID: "5511999990100@s.whatsapp.net", Name: "Lucas Chat", LastMessage: "Olá", LastMessageTime: now},
	}
	contacts := []*db.Contact{
		{JID: "5511999990100@s.whatsapp.net", Name: "Lucas Agenda", FullName: "Lucas Agenda", IsSaved: true},
		{JID: "5511999990200@s.whatsapp.net", Name: "Lucas Novo", FullName: "Lucas Novo", IsSaved: true},
	}

	got := SearchContactsAndChats("lucas", chats, contacts)
	if len(got) != 2 {
		t.Fatalf("esperava 2 resultados deduplicados por JID, obteve %d", len(got))
	}

	var foundExisting, foundDir bool
	for _, r := range got {
		if r.JID == "5511999990100@s.whatsapp.net" {
			foundExisting = true
			if r.IsDirectoryOnly {
				t.Errorf("chat existente não deveria estar marcado como IsDirectoryOnly")
			}
		}
		if r.JID == "5511999990200@s.whatsapp.net" {
			foundDir = true
			if !r.IsDirectoryOnly {
				t.Errorf("contato exclusivo da agenda deveria estar marcado como IsDirectoryOnly")
			}
		}
	}
	if !foundExisting || !foundDir {
		t.Fatalf("esperava ambos os JIDs nos resultados: existing=%v dir=%v", foundExisting, foundDir)
	}
}

func TestSearchContactsAndChats_Ranking(t *testing.T) {
	now := time.Now()
	chats := []*db.Chat{
		// Substring em nome
		{JID: "1@s.whatsapp.net", Name: "SuperAna Silva", LastMessageTime: now},
		// Word prefix (não começa a string)
		{JID: "2@s.whatsapp.net", Name: "Maria Ana", LastMessageTime: now},
		// Prefix
		{JID: "3@s.whatsapp.net", Name: "Ana Beatriz", LastMessageTime: now},
		// Exact arquivado
		{JID: "4@s.whatsapp.net", Name: "Ana", IsArchived: true, LastMessageTime: now},
		// Exact ativo
		{JID: "5@s.whatsapp.net", Name: "Ana", IsArchived: false, LastMessageTime: now},
	}
	contacts := []*db.Contact{
		// Match apenas por pushname (tier 4, não salvo)
		{JID: "6@s.whatsapp.net", Name: "Contato X", PushName: "AnaPush", IsSaved: false},
	}

	got := SearchContactsAndChats("ana", chats, contacts)
	expectedOrder := []string{
		"5@s.whatsapp.net", // exact + ativo (trusted)
		"4@s.whatsapp.net", // exact + arquivado
		"3@s.whatsapp.net", // prefix
		"2@s.whatsapp.net", // word prefix
		"1@s.whatsapp.net", // substring
		"6@s.whatsapp.net", // secondary pushname (tier 4)
	}
	if len(got) != len(expectedOrder) {
		t.Fatalf("esperava %d resultados, obteve %d", len(expectedOrder), len(got))
	}
	for i, wantJID := range expectedOrder {
		if got[i].JID != wantJID {
			t.Errorf("posição %d: esperava JID %s (%s), obteve %s (%s)", i, wantJID, got[i].Name, got[i].JID, got[i].Name)
		}
	}

	// Em empate de tier (exact), salvo/ativo deve vir antes de não-salvo/arquivado
	tieChats := []*db.Chat{
		{JID: "10@s.whatsapp.net", Name: "Pedro", IsArchived: true, LastMessageTime: now},
	}
	tieContacts := []*db.Contact{
		{JID: "11@s.whatsapp.net", Name: "Pedro", IsSaved: true},
		{JID: "12@s.whatsapp.net", Name: "Pedro", PushName: "Pedro", IsSaved: false},
	}
	gotTie := SearchContactsAndChats("pedro", tieChats, tieContacts)
	if len(gotTie) != 3 {
		t.Fatalf("esperava 3 resultados no desempate, obteve %d", len(gotTie))
	}
	if gotTie[0].JID != "11@s.whatsapp.net" {
		t.Errorf("esperava contato salvo ativo em primeiro lugar, obteve JID %s", gotTie[0].JID)
	}
}

func TestModel_InteractiveSearchFlow_EscAndEnter(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	m.state = StateChat
	now := time.Now()
	existingChat := &db.Chat{
		JID:             "5511999990001@s.whatsapp.net",
		Name:            "João Atual",
		LastMessage:     "Oi",
		LastMessageTime: now,
	}
	_ = store.UpsertChat(existingChat)
	m.chats = []*db.Chat{existingChat}
	m.activeChat = existingChat
	m.selectedChatIdx = 0

	dirContact := &db.Contact{
		JID:     "5511999990099@s.whatsapp.net",
		Name:    "João da Agenda",
		IsSaved: true,
	}
	m.contacts = []*db.Contact{dirContact}

	// 1. Ctrl+F abre modo de busca
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	if !m.searchActive || m.focus != views.FocusSearch {
		t.Fatalf("esperava searchActive=true e focus=FocusSearch, obteve searchActive=%v focus=%v", m.searchActive, m.focus)
	}

	// 2. Digitar "joao"
	for _, r := range "joao" {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if len(m.searchResults) != 2 {
		t.Fatalf("esperava 2 resultados para 'joao', obteve %d", len(m.searchResults))
	}

	// 3. Pressionar ↓ para pré-visualizar contato exclusivo da agenda
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.activeChat == nil || m.activeChat.JID != dirContact.JID || !m.activeChat.IsDirectoryOnly {
		t.Fatalf("esperava preview do contato da agenda (%s), obteve %+v", dirContact.JID, m.activeChat)
	}
	if !strings.Contains(m.vp.View(), "Nenhuma mensagem local") {
		t.Errorf("esperava aviso de nenhuma mensagem local no viewport, obteve: %s", m.vp.View())
	}

	// 4. Esc cancela e NÃO materializa contato da agenda
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.searchActive || m.searchInput.Value() != "" {
		t.Errorf("esperava busca encerrada e limpa após Esc")
	}
	if m.focus != views.FocusList {
		t.Errorf("esperava focus=FocusList após Esc, obteve %v", m.focus)
	}
	if m.activeChat == nil || m.activeChat.JID != existingChat.JID {
		t.Errorf("esperava restauração da conversa anterior '%s', obteve %+v", existingChat.JID, m.activeChat)
	}
	if len(m.chats) != 1 {
		t.Fatalf("contato IsDirectoryOnly não deveria ter sido adicionado a m.chats após Esc; len=%d", len(m.chats))
	}
	if ch, _ := store.GetChat(dirContact.JID); ch != nil {
		t.Fatalf("contato IsDirectoryOnly não deveria ter sido persistido no SQLite após Esc")
	}

	// 5. Novo fluxo: Ctrl+F -> "joao" -> ↓ -> Enter materializa contato da agenda
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	for _, r := range "joao" {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})

	if m.searchActive || m.searchInput.Value() != "" || len(m.searchResults) != 0 {
		t.Errorf("esperava estado de busca limpo após Enter")
	}
	if m.focus != views.FocusInput {
		t.Errorf("esperava focus=FocusInput após Enter, obteve %v", m.focus)
	}
	if m.activeChat == nil || m.activeChat.JID != dirContact.JID || m.activeChat.IsDirectoryOnly {
		t.Fatalf("esperava conversa materializada para '%s', obteve %+v", dirContact.JID, m.activeChat)
	}
	if len(m.chats) != 2 {
		t.Fatalf("esperava contato materializado em m.chats (len=2), obteve %d", len(m.chats))
	}
	if ch, err := store.GetChat(dirContact.JID); err != nil || ch == nil {
		t.Fatalf("esperava conversa persistida no SQLite após Enter (err=%v)", err)
	}

	// 6. MsgChatsLoaded sem o chat recém-aberto deve preservá-lo no topo de m.chats
	m.Update(whatsapp.MsgChatsLoaded{Chats: []*db.Chat{existingChat}})
	if len(m.chats) != 2 || m.chats[0].JID != dirContact.JID {
		t.Fatalf("esperava chat ativo recém-criado preservado no topo de m.chats, obteve: %+v", m.chats)
	}
}

func TestModel_FindCommand_Variants(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	m.state = StateChat
	now := time.Now()
	c1 := &db.Chat{JID: "5511999991001@s.whatsapp.net", Name: "Maria Clara", LastMessageTime: now}
	c2 := &db.Chat{JID: "5511999991002@s.whatsapp.net", Name: "Maria Luiza", LastMessageTime: now.Add(-time.Minute)}
	c3 := &db.Chat{JID: "5511999991003@s.whatsapp.net", Name: "Roberto Carlos", LastMessageTime: now.Add(-2 * time.Minute)}
	_ = store.UpsertChat(c1)
	_ = store.UpsertChat(c2)
	_ = store.UpsertChat(c3)
	m.chats = []*db.Chat{c1, c2, c3}

	dirOnly := &db.Contact{JID: "5511999999000@s.whatsapp.net", Name: "Fernanda Agenda", IsSaved: true}
	m.contacts = []*db.Contact{dirOnly}

	// 1. Único resultado existente
	_ = m.handleInputSubmit("/find roberto")
	if m.activeChat == nil || m.activeChat.JID != c3.JID {
		t.Fatalf("esperava selecionar 'Roberto Carlos', obteve %+v", m.activeChat)
	}
	if m.searchActive {
		t.Errorf("único resultado não deveria manter searchActive=true")
	}

	// 2. Múltiplos homônimos -> entra em FocusSearch com searchResults populado
	_ = m.handleInputSubmit("/find maria")
	if !m.searchActive || m.focus != views.FocusSearch {
		t.Fatalf("esperava FocusSearch para múltiplos resultados, obteve searchActive=%v focus=%v", m.searchActive, m.focus)
	}
	if len(m.searchResults) != 2 {
		t.Fatalf("esperava 2 resultados em m.searchResults, obteve %d", len(m.searchResults))
	}
	if m.searchInput.Value() != "maria" {
		t.Errorf("esperava searchInput='maria', obteve %q", m.searchInput.Value())
	}

	// 3. Contato exclusivo da agenda (único resultado)
	_ = m.handleInputSubmit("/find fernanda")
	if m.activeChat == nil || m.activeChat.JID != dirOnly.JID {
		t.Fatalf("esperava materializar 'Fernanda Agenda', obteve %+v", m.activeChat)
	}
	if m.searchActive {
		t.Errorf("esperava searchActive=false após abrir resultado único da agenda")
	}
	if ch, err := store.GetChat(dirOnly.JID); err != nil || ch == nil {
		t.Fatalf("esperava contato exclusivo da agenda persistido via /find (err=%v)", err)
	}
}

func TestModel_LayoutInvariant_WithSearchBar(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	m.state = StateChat
	now := time.Now()
	c := &db.Chat{JID: "5511999990001@s.whatsapp.net", Name: "João Silva", LastMessage: "Tudo bem?", LastMessageTime: now}
	_ = store.UpsertChat(c)
	m.chats = []*db.Chat{c}
	m.activeChat = c

	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})

	// Barra de busca ativa sem filtro
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	viewEmptySearch := m.View()
	linesEmpty := len(strings.Split(viewEmptySearch, "\n"))
	if linesEmpty != 53 {
		t.Errorf("com busca ativa vazia (232x54), esperava 53 linhas, obteve %d", linesEmpty)
	}

	// Barra de busca ativa com texto filtrado
	for _, r := range "joao" {
		m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	viewFiltered := m.View()
	linesFiltered := len(strings.Split(viewFiltered, "\n"))
	if linesFiltered != 53 {
		t.Errorf("com busca ativa filtrada (232x54), esperava 53 linhas, obteve %d", linesFiltered)
	}
}
