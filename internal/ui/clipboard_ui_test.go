package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/clipboard"
	"zap_tui/internal/db"
	"zap_tui/internal/ui/views"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func execCmds(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if msg == nil {
		return
	}
	switch msg := msg.(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			execCmds(m, c)
		}
	case MsgClipboardPasted, MsgClipboardCopied:
		_, next := m.Update(msg)
		execCmds(m, next)
	}
}

func seedClipboardChat(t *testing.T, m *Model, store *db.Store) *db.Chat {
	t.Helper()
	chat := &db.Chat{
		JID:             "5511999990001@s.whatsapp.net",
		Name:            "Maria Souza",
		IsGroup:         false,
		LastMessage:     "Última msg",
		LastMessageTime: time.Now(),
	}
	if err := store.UpsertChat(chat); err != nil {
		t.Fatalf("falha ao salvar chat: %v", err)
	}
	m.chats = []*db.Chat{chat}
	m.activeChat = chat
	m.state = StateChat

	now := time.Now()
	m.messages[chat.JID] = []*db.Message{
		{
			ID:        "1",
			ChatJID:   chat.JID,
			Text:      "Primeira recebida\ncom segunda linha",
			IsFromMe:  false,
			Timestamp: now.Add(-3 * time.Minute),
		},
		{
			ID:        "2",
			ChatJID:   chat.JID,
			Text:      "Resposta enviada com mais de quarenta caracteres para testar o truncamento do preview",
			IsFromMe:  true,
			Timestamp: now.Add(-2 * time.Minute),
		},
		{
			ID:        "3",
			ChatJID:   chat.JID,
			Text:      "Última msg enviada",
			IsFromMe:  true,
			Timestamp: now.Add(-1 * time.Minute),
		},
	}
	return chat
}

func TestModel_CopyCommand(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	mem := clipboard.NewMemoryProvider("")
	m.SetClipboard(mem)

	// Sem chat selecionado
	if cmd := m.handleInputSubmit("/copy"); cmd != nil {
		t.Errorf("esperava cmd nil sem chat ativo")
	}
	if !strings.Contains(m.status, "Nenhuma conversa selecionada") {
		t.Errorf("status inesperado sem chat: %q", m.status)
	}

	// Chat selecionado sem mensagens
	emptyChat := &db.Chat{
		JID:             "5511888880000@s.whatsapp.net",
		Name:            "Vazio",
		LastMessageTime: time.Now(),
	}
	m.activeChat = emptyChat
	if cmd := m.handleInputSubmit("/copy"); cmd != nil {
		t.Errorf("esperava cmd nil sem mensagens")
	}
	if !strings.Contains(m.status, "Nenhuma mensagem carregada") {
		t.Errorf("status inesperado sem mensagens: %q", m.status)
	}

	// Popular chat com mensagens
	chat := seedClipboardChat(t, m, store)

	// /copy (última mensagem, #1)
	cmd := m.handleInputSubmit("/copy")
	if cmd == nil {
		t.Fatalf("esperava cmd não nil para /copy")
	}
	execCmds(m, cmd)
	if got := mem.Content(); got != "Última msg enviada" {
		t.Errorf("esperava 'Última msg enviada', obteve %q", got)
	}
	if !strings.Contains(m.status, "Mensagem #1 copiada") {
		t.Errorf("status inesperado para /copy: %q", m.status)
	}

	// /copy 2 (penúltima mensagem) + truncamento de preview em 40 runas
	cmd = m.handleInputSubmit("/copy 2")
	execCmds(m, cmd)
	want2 := "Resposta enviada com mais de quarenta caracteres para testar o truncamento do preview"
	if got := mem.Content(); got != want2 {
		t.Errorf("esperava %q, obteve %q", want2, got)
	}
	if !strings.Contains(m.status, "Mensagem #2 copiada") || !strings.Contains(m.status, "...") {
		t.Errorf("esperava preview truncado para /copy 2, obteve %q", m.status)
	}

	// /copy r (última recebida, multilinha limpa sem horários)
	for _, alias := range []string{"/copy r", "/cp recv", "/copiar recebida"} {
		mem.WriteAll("")
		cmd = m.handleInputSubmit(alias)
		if cmd == nil {
			t.Fatalf("esperava cmd não nil para %q", alias)
		}
		execCmds(m, cmd)
		wantRecv := "Primeira recebida\ncom segunda linha"
		if got := mem.Content(); got != wantRecv {
			t.Errorf("%q: esperava %q, obteve %q", alias, wantRecv, got)
		}
		if !strings.Contains(m.status, "Última recebida copiada") {
			t.Errorf("%q: status inesperado: %q", alias, m.status)
		}
	}

	// Erros de índice fora de faixa e inválido
	if cmd := m.handleInputSubmit("/copy 0"); cmd != nil {
		t.Errorf("esperava cmd nil para /copy 0")
	}
	if !strings.Contains(m.status, ">= 1") {
		t.Errorf("status inesperado para /copy 0: %q", m.status)
	}

	if cmd := m.handleInputSubmit("/copy 99"); cmd != nil {
		t.Errorf("esperava cmd nil para /copy 99")
	}
	if !strings.Contains(m.status, "Índice inválido") {
		t.Errorf("status inesperado para /copy 99: %q", m.status)
	}

	// Sem mensagem recebida
	m.messages[chat.JID] = []*db.Message{
		{ID: "10", ChatJID: chat.JID, Text: "Só enviada", IsFromMe: true},
	}
	if cmd := m.handleInputSubmit("/copy r"); cmd != nil {
		t.Errorf("esperava cmd nil quando não há recebida")
	}
	if !strings.Contains(m.status, "Nenhuma mensagem recebida") {
		t.Errorf("status inesperado sem recebida: %q", m.status)
	}

	// Erro no provider de clipboard
	mem.SetWriteError(errors.New("falha de permissão"))
	cmd = m.handleInputSubmit("/cp")
	execCmds(m, cmd)
	if !strings.Contains(m.status, "Erro ao copiar") {
		t.Errorf("status inesperado em erro de cópia: %q", m.status)
	}

	// /help deve mencionar /copy [N|r]
	_ = m.handleInputSubmit("/help")
	if !strings.Contains(m.status, "/copy [N|r]") {
		t.Errorf("esperava /copy [N|r] no /help, obteve %q", m.status)
	}
}

func TestModel_CtrlVPaste(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	mem := clipboard.NewMemoryProvider("linha 1\r\nlinha 2\nlinha 3")
	m.SetClipboard(mem)
	m.state = StateChat
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})

	chat := &db.Chat{
		JID:             "5511999990002@s.whatsapp.net",
		Name:            "Carlos Pereira",
		LastMessageTime: time.Now(),
	}
	_ = store.UpsertChat(chat)
	m.chats = []*db.Chat{chat}

	// Ctrl+V a partir de FocusList, FocusMessages e FocusInput
	for _, tc := range []struct {
		name  string
		focus views.FocusArea
	}{
		{"FocusList", views.FocusList},
		{"FocusMessages", views.FocusMessages},
		{"FocusInput", views.FocusInput},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m.input.Reset()
			m.syncInputHeight()
			m.focus = tc.focus
			if tc.focus != views.FocusInput {
				m.input.Blur()
			}

			_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
			if m.focus != views.FocusInput {
				t.Errorf("esperava auto-foco em FocusInput, obteve %v", m.focus)
			}
			execCmds(m, cmd)

			want := "linha 1\nlinha 2\nlinha 3"
			if got := m.input.Value(); got != want {
				t.Errorf("esperava %q, obteve %q", want, got)
			}
			if got := m.input.Height(); got != 3 {
				t.Errorf("esperava altura do input 3, obteve %d", got)
			}
		})
	}

	// Ctrl+V em FocusSearch achata quebras de linha e filtra contatos
	memSearch := clipboard.NewMemoryProvider("Carlos\r\nPereira")
	m.SetClipboard(memSearch)
	m.enterSearchMode("")
	if m.focus != views.FocusSearch {
		t.Fatalf("esperava FocusSearch, obteve %v", m.focus)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
	execCmds(m, cmd)
	if got := m.searchInput.Value(); got != "Carlos Pereira" {
		t.Errorf("esperava 'Carlos Pereira' na busca, obteve %q", got)
	}
	if len(m.searchResults) != 1 || m.searchResults[0].Name != "Carlos Pereira" {
		t.Errorf("esperava filtrar Carlos Pereira, obteve %v", m.searchResults)
	}

	// Erro ao colar e clipboard vazio
	m.focus = views.FocusInput
	m.SetClipboard(clipboard.NewMemoryProvider(""))
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
	execCmds(m, cmd)
	if !strings.Contains(m.status, "vazia") {
		t.Errorf("esperava status de área de transferência vazia, obteve %q", m.status)
	}

	errMem := clipboard.NewMemoryProvider("")
	errMem.SetReadError(errors.New("sem xclip"))
	m.SetClipboard(errMem)
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
	execCmds(m, cmd)
	if !strings.Contains(m.status, "Erro ao colar") {
		t.Errorf("esperava status de erro ao colar, obteve %q", m.status)
	}
}

func TestModel_BracketedPasteAndAltEnter(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	m.state = StateChat
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	chat := &db.Chat{
		JID:             "5511999990003@s.whatsapp.net",
		Name:            "Ana Costa",
		LastMessageTime: time.Now(),
	}
	_ = store.UpsertChat(chat)
	m.chats = []*db.Chat{chat}
	m.activeChat = chat

	// Bracketed paste a partir de FocusList deve auto-focar FocusInput e preservar \n
	m.focus = views.FocusList
	m.input.Blur()
	pasteMsg := tea.KeyMsg{
		Type:  tea.KeyRunes,
		Paste: true,
		Runes: []rune("linha 1\r\nlinha 2\nlinha 3"),
	}
	_, _ = m.Update(pasteMsg)
	if m.focus != views.FocusInput {
		t.Errorf("esperava FocusInput após bracketed paste, obteve %v", m.focus)
	}
	if got := m.input.Value(); got != "linha 1\nlinha 2\nlinha 3" {
		t.Errorf("esperava 'linha 1\\nlinha 2\\nlinha 3', obteve %q", got)
	}
	if got := m.input.Height(); got != 3 {
		t.Errorf("esperava altura 3 após colar 3 linhas, obteve %d", got)
	}

	// Após Enter, input reseta para altura 1 (não executamos sendCmd de rede)
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if got := m.input.Value(); got != "" {
		t.Errorf("esperava input limpo após Enter, obteve %q", got)
	}
	if got := m.input.Height(); got != 1 {
		t.Errorf("esperava altura 1 após Enter, obteve %d", got)
	}

	// Alt+Enter insere quebra de linha manual sem enviar
	m.input.InsertString("topo")
	_, sendCmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	if sendCmd != nil {
		// cursor blink cmd pode ser retornado, mas não deve limpar o texto
	}
	if !strings.Contains(m.input.Value(), "\n") {
		t.Errorf("esperava quebra de linha após Alt+Enter, obteve %q", m.input.Value())
	}
	if got := m.input.Height(); got != 2 {
		t.Errorf("esperava altura 2 após Alt+Enter, obteve %d", got)
	}
	m.input.InsertString("base")
	if got := m.input.Value(); got != "topo\nbase" {
		t.Errorf("esperava 'topo\\nbase', obteve %q", got)
	}

	// Bracketed paste em FocusSearch achata newlines e filtra contatos
	m.enterSearchMode("")
	_, _ = m.Update(tea.KeyMsg{
		Type:  tea.KeyRunes,
		Paste: true,
		Runes: []rune("Ana\r\nCosta"),
	})
	if got := m.searchInput.Value(); got != "Ana Costa" {
		t.Errorf("esperava 'Ana Costa' no searchInput, obteve %q", got)
	}
	if len(m.searchResults) != 1 || m.searchResults[0].Name != "Ana Costa" {
		t.Errorf("esperava encontrar Ana Costa, obteve %v", m.searchResults)
	}
}

func TestModel_MultilineLayoutInvariant(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	m.state = StateChat
	m.focus = views.FocusInput
	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})

	chat := &db.Chat{
		JID:             "5511999990004@s.whatsapp.net",
		Name:            "Layout Test",
		LastMessageTime: time.Now(),
	}
	_ = store.UpsertChat(chat)
	m.chats = []*db.Chat{chat}
	m.activeChat = chat

	cases := []struct {
		name       string
		text       string
		wantHeight int
	}{
		{"1 linha", "mensagem simples", 1},
		{"3 linhas", "l1\nl2\nl3", 3},
		{"10 linhas", "1\n2\n3\n4\n5\n6\n7\n8\n9\n10", 4},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m.input.Reset()
			m.input.InsertString(tc.text)
			m.syncInputHeight()

			if got := m.input.Height(); got != tc.wantHeight {
				t.Errorf("altura do input: esperava %d, obteve %d", tc.wantHeight, got)
			}
			// Buffer não deve truncar texto grande colado
			if got := m.input.Value(); got != tc.text {
				t.Errorf("conteúdo truncado ou alterado: esperava %q, obteve %q", tc.text, got)
			}

			view := m.View()
			lines := strings.Split(view, "\n")
			if len(lines) != 53 {
				t.Errorf("esperava 53 linhas em 232x54, obteve %d", len(lines))
			}
			for i, line := range lines {
				w := lipgloss.Width(line)
				if w > 231 {
					t.Errorf("linha %d excedeu 231 colunas: obteve %d", i, w)
				}
			}
			maxW := lipgloss.Width(view)
			if maxW != 231 {
				t.Errorf("largura total esperada 231 colunas, obteve %d", maxW)
			}
		})
	}
}
