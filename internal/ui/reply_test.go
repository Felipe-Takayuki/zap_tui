package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/views"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func seedReplyChat(t *testing.T, m *Model, store *db.Store) *db.Chat {
	t.Helper()
	chat := &db.Chat{
		JID:             "5511999990011@s.whatsapp.net",
		Name:            "Carlos Pereira",
		IsGroup:         false,
		LastMessage:     "Fechado então!",
		LastMessageTime: time.Now(),
	}
	if err := store.UpsertChat(chat); err != nil {
		t.Fatalf("falha ao salvar chat: %v", err)
	}
	m.chats = []*db.Chat{chat}
	m.activeChat = chat
	m.state = StateChat
	m.focus = views.FocusInput

	now := time.Now()
	m.messages[chat.JID] = []*db.Message{
		{
			ID:         "msg-1",
			ChatJID:    chat.JID,
			SenderJID:  chat.JID,
			SenderName: "Carlos",
			Text:       "Oi, tudo bem?",
			IsFromMe:   false,
			Timestamp:  now.Add(-4 * time.Minute),
			Status:     "READ",
		},
		{
			ID:         "msg-2",
			ChatJID:    chat.JID,
			SenderJID:  chat.JID,
			SenderName: "Carlos",
			Text:       "Pode revisar o PR hoje?",
			IsFromMe:   false,
			Timestamp:  now.Add(-3 * time.Minute),
			Status:     "READ",
		},
		{
			ID:         "msg-3",
			ChatJID:    chat.JID,
			SenderJID:  "me",
			SenderName: "Você",
			Text:       "Sim, já estou olhando!",
			IsFromMe:   true,
			Timestamp:  now.Add(-2 * time.Minute),
			Status:     "DELIVERED",
		},
		{
			ID:         "msg-4",
			ChatJID:    chat.JID,
			SenderJID:  "me",
			SenderName: "Você",
			Text:       "Fechado então!",
			IsFromMe:   true,
			Timestamp:  now.Add(-1 * time.Minute),
			Status:     "SENT",
		},
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return chat
}

func TestModel_Reply_FocusMessagesSelectionAndEnter(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat := seedReplyChat(t, m, store)
	msgs := m.messages[chat.JID]

	// Tab de FocusInput -> FocusMessages seleciona última mensagem
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != views.FocusMessages {
		t.Fatalf("esperava FocusMessages após Tab, obteve %v", m.focus)
	}
	if m.selectedMsgIdx != len(msgs)-1 {
		t.Fatalf("esperava selectedMsgIdx=%d, obteve %d", len(msgs)-1, m.selectedMsgIdx)
	}
	if !strings.Contains(m.vp.View(), "▶") {
		t.Errorf("esperava marcador '▶' no viewport ao entrar em FocusMessages")
	}

	// Seta para cima seleciona penúltima mensagem
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.selectedMsgIdx != len(msgs)-2 {
		t.Fatalf("esperava selectedMsgIdx=%d após Up, obteve %d", len(msgs)-2, m.selectedMsgIdx)
	}

	// Seta para cima novamente seleciona a mensagem recebida msg-2 ("Carlos")
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.selectedMsgIdx != 1 {
		t.Fatalf("esperava selectedMsgIdx=1 após segundo Up, obteve %d", m.selectedMsgIdx)
	}

	// Enter ativa replyingTo, muda foco para FocusInput e exibe banner na View
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.focus != views.FocusInput {
		t.Fatalf("esperava FocusInput após Enter, obteve %v", m.focus)
	}
	if m.replyingTo == nil || m.replyingTo.ID != "msg-2" {
		t.Fatalf("esperava replyingTo msg-2, obteve %+v", m.replyingTo)
	}
	view := m.View()
	if !strings.Contains(view, "↩ Respondendo a") {
		t.Errorf("esperava banner '↩ Respondendo a' na View, mas não encontrou")
	}
	if !strings.Contains(view, "Carlos") {
		t.Errorf("esperava nome 'Carlos' no banner de resposta")
	}
}

func TestModel_Reply_CommandsAndValidation(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	// Sem chat selecionado
	if cmd := m.handleInputSubmit("/r"); cmd != nil {
		t.Errorf("esperava cmd nil sem chat ativo")
	}
	if !strings.Contains(m.status, "Nenhuma conversa selecionada") {
		t.Errorf("status inesperado sem chat: %q", m.status)
	}

	// /cancel sem resposta ativa
	if cmd := m.handleInputSubmit("/cancel"); cmd != nil {
		t.Errorf("esperava cmd nil para /cancel sem resposta ativa")
	}
	if !strings.Contains(m.status, "Nenhuma resposta ativa") {
		t.Errorf("status inesperado para /cancel: %q", m.status)
	}

	// Chat sem mensagens
	emptyChat := &db.Chat{
		JID:             "5511888880000@s.whatsapp.net",
		Name:            "Vazio",
		LastMessageTime: time.Now(),
	}
	m.activeChat = emptyChat
	if cmd := m.handleInputSubmit("/r"); cmd != nil {
		t.Errorf("esperava cmd nil sem mensagens")
	}
	if !strings.Contains(m.status, "Nenhuma mensagem carregada") {
		t.Errorf("status inesperado sem mensagens: %q", m.status)
	}

	chat := seedReplyChat(t, m, store)
	m.status = "Conectado"

	// /r sem argumento -> seleciona última mensagem (#1 = msg-4)
	if cmd := m.handleInputSubmit("/r"); cmd != nil {
		t.Errorf("esperava cmd nil ao entrar no modo banner com /r")
	}
	if m.replyingTo == nil || m.replyingTo.ID != "msg-4" {
		t.Fatalf("esperava replyingTo msg-4, obteve %+v", m.replyingTo)
	}
	if !strings.Contains(m.replyBannerText(), "Você") {
		t.Errorf("esperava autor 'Você' no replyBannerText, obteve %q", m.replyBannerText())
	}
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' ao entrar em modo resposta, obteve %q", m.status)
	}

	// /cancel limpa resposta ativa e mantém status Conectado
	if cmd := m.handleInputSubmit("/cancel"); cmd != nil {
		t.Errorf("esperava cmd nil ao cancelar")
	}
	if m.replyingTo != nil {
		t.Fatalf("esperava replyingTo nil após /cancel")
	}
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' após /cancel, obteve %q", m.status)
	}

	// /r 2 -> penúltima (#2 = msg-3) em modo banner
	if cmd := m.handleInputSubmit("/r 2"); cmd != nil {
		t.Errorf("esperava cmd nil ao entrar no modo banner com /r 2")
	}
	if m.replyingTo == nil || m.replyingTo.ID != "msg-3" {
		t.Fatalf("esperava replyingTo msg-3 para /r 2, obteve %+v", m.replyingTo)
	}

	// /r r -> última recebida (msg-2) em modo banner
	if cmd := m.handleInputSubmit("/r r"); cmd != nil {
		t.Errorf("esperava cmd nil ao entrar no modo banner com /r r")
	}
	if m.replyingTo == nil || m.replyingTo.ID != "msg-2" {
		t.Fatalf("esperava replyingTo msg-2 para /r r, obteve %+v", m.replyingTo)
	}

	// /cancelar alias
	_ = m.handleInputSubmit("/cancelar")
	if m.replyingTo != nil {
		t.Fatalf("esperava replyingTo nil após /cancelar")
	}
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' após /cancelar, obteve %q", m.status)
	}

	// MsgSendResult com sucesso restaura status Conectado se estava com '↩ ' ou 'Erro ao enviar:'
	m.status = "↩ Respondendo a Carlos"
	_, _ = m.Update(MsgSendResult{
		Message: &db.Message{
			ID:         "msg-5",
			ChatJID:    chat.JID,
			SenderJID:  "me",
			SenderName: "Você",
			Text:       "Resposta enviada!",
			IsFromMe:   true,
			Timestamp:  time.Now(),
			Status:     "SENT",
		},
	})
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' após MsgSendResult sem erro, obteve %q", m.status)
	}

	m.status = "Erro ao enviar: falha temporária"
	_, _ = m.Update(MsgSendResult{
		Message: &db.Message{
			ID:         "msg-6",
			ChatJID:    chat.JID,
			SenderJID:  "me",
			SenderName: "Você",
			Text:       "Resposta reenviada!",
			IsFromMe:   true,
			Timestamp:  time.Now(),
			Status:     "SENT",
		},
	})
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' após MsgSendResult limpar erro, obteve %q", m.status)
	}

	// /r 2 Obrigado! -> envio direto retorna tea.Cmd sem deixar banner aberto
	sendCmd := m.handleInputSubmit("/r 2 Obrigado!")
	if sendCmd == nil {
		t.Fatalf("esperava tea.Cmd não nil para envio direto '/r 2 Obrigado!'")
	}
	if m.replyingTo != nil {
		t.Fatalf("esperava replyingTo nil após envio direto '/r 2 Obrigado!'")
	}
	resMsg := sendCmd()
	sendRes, ok := resMsg.(MsgSendResult)
	if !ok {
		t.Fatalf("esperava MsgSendResult, obteve %T", resMsg)
	}
	// Desconectado no teste, mas confirma que passou pelo fluxo SendReply
	if sendRes.Err == nil {
		t.Logf("SendReply retornou sem erro (inesperado em teste offline, mas válido)")
	}

	// Erros de validação
	invalidCmds := []struct {
		input string
		want  string
	}{
		{"/r 0", "Uso: /r"},
		{"/r -1", "Uso: /r"},
		{"/r abc", "Uso: /r"},
		{"/r 99", "Índice inválido"},
	}
	for _, tc := range invalidCmds {
		if cmd := m.handleInputSubmit(tc.input); cmd != nil {
			t.Errorf("%q: esperava cmd nil", tc.input)
		}
		if !strings.Contains(m.status, tc.want) {
			t.Errorf("%q: esperava status contendo %q, obteve %q", tc.input, tc.want, m.status)
		}
	}

	// /r r sem nenhuma mensagem recebida
	onlySentChat := &db.Chat{
		JID:             "5511777770000@s.whatsapp.net",
		Name:            "Só Enviadas",
		LastMessageTime: time.Now(),
	}
	m.activeChat = onlySentChat
	m.messages[onlySentChat.JID] = []*db.Message{
		{ID: "s1", ChatJID: onlySentChat.JID, Text: "Oi", IsFromMe: true, Timestamp: time.Now()},
	}
	if cmd := m.handleInputSubmit("/r r"); cmd != nil {
		t.Errorf("esperava cmd nil sem recebidas")
	}
	if !strings.Contains(m.status, "Nenhuma mensagem recebida") {
		t.Errorf("status inesperado sem recebidas: %q", m.status)
	}

	// /help menciona /r
	m.activeChat = chat
	_ = m.handleInputSubmit("/help")
	if !strings.Contains(m.status, "/r") {
		t.Errorf("esperava /help mencionar /r, obteve %q", m.status)
	}
}

func TestModel_Reply_EscCancellationTwoSteps(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat := seedReplyChat(t, m, store)
	m.status = "Conectado"
	m.setReplyingTo(m.messages[chat.JID][1])
	m.focus = views.FocusInput

	// Primeiro Esc: cancela reply, mantém FocusInput e status Conectado
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.replyingTo != nil {
		t.Fatalf("esperava replyingTo nil após primeiro Esc")
	}
	if m.focus != views.FocusInput {
		t.Fatalf("esperava permanecer em FocusInput após primeiro Esc, obteve %v", m.focus)
	}
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' após primeiro Esc, obteve %q", m.status)
	}

	// Segundo Esc: sai de FocusInput para FocusList
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.focus != views.FocusList {
		t.Fatalf("esperava FocusList após segundo Esc, obteve %v", m.focus)
	}
}

func TestModel_Reply_ChatSwitchClearsReply(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat1 := seedReplyChat(t, m, store)
	chat2 := &db.Chat{
		JID:             "5511999990022@s.whatsapp.net",
		Name:            "Ana Costa",
		IsGroup:         false,
		LastMessage:     "Olá!",
		LastMessageTime: time.Now().Add(-1 * time.Minute),
	}
	_ = store.UpsertChat(chat2)
	m.chats = []*db.Chat{chat1, chat2}
	m.messages[chat2.JID] = []*db.Message{
		{ID: "ana-1", ChatJID: chat2.JID, SenderName: "Ana", Text: "Olá!", IsFromMe: false, Timestamp: time.Now()},
	}

	m.setReplyingTo(m.messages[chat1.JID][1])
	if m.replyingTo == nil {
		t.Fatalf("esperava replyingTo ativo antes de trocar chat")
	}

	// Trocar para chat2 via selectChat limpa replyingTo
	_ = m.selectChat(1, true)
	if m.replyingTo != nil {
		t.Fatalf("esperava replyingTo nil após trocar de chat via selectChat")
	}

	// Reativa reply em chat2 e troca via openOrMaterializeChat para chat1
	m.setReplyingTo(m.messages[chat2.JID][0])
	_ = m.openOrMaterializeChat(chat1)
	if m.replyingTo != nil {
		t.Fatalf("esperava replyingTo nil após trocar de chat via openOrMaterializeChat")
	}
}

func TestModel_Reply_LayoutInvariant(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat := seedReplyChat(t, m, store)
	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})

	// Preencher mais chats para estressar layout lateral
	for i := 0; i < 20; i++ {
		c := &db.Chat{
			JID:             fmt.Sprintf("551488888%04d@s.whatsapp.net", i),
			Name:            fmt.Sprintf("Contato %d", i),
			LastMessage:     "Oi",
			LastMessageTime: time.Now(),
		}
		_ = store.UpsertChat(c)
		m.chats = append(m.chats, c)
	}

	// Ativar banner de reply com texto longo para testar truncamento / altura fixa
	longMsg := &db.Message{
		ID:         "long-1",
		ChatJID:    chat.JID,
		SenderName: "Carlos Pereira da Silva",
		Text:       strings.Repeat("Texto muito longo para testar banner de resposta sem quebrar o layout do terminal. ", 5),
		IsFromMe:   false,
		Timestamp:  time.Now(),
	}
	m.setReplyingTo(longMsg)

	checkLayout := func(label string) {
		t.Helper()
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) != 53 {
			t.Errorf("%s: esperado 53 linhas, obteve %d", label, len(lines))
		}
		if w := lipgloss.Width(view); w != 231 {
			t.Errorf("%s: esperado largura 231, obteve %d", label, w)
		}
		for i, line := range lines {
			if lw := lipgloss.Width(line); lw > 231 {
				t.Errorf("%s: linha %d excede 231 colunas (%d)", label, i, lw)
			}
		}
		if !strings.Contains(view, "↩ Respondendo a") {
			t.Errorf("%s: banner de resposta ausente na view", label)
		}
	}

	// 1 linha no input
	checkLayout("reply + input 1 linha")

	// 3 linhas coladas no textarea
	_, _ = m.Update(tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune("linha 1\nlinha 2\nlinha 3"),
		Paste: true,
	})
	if got := m.input.Height(); got != 3 {
		t.Errorf("esperava input com height=3, obteve %d", got)
	}
	checkLayout("reply + input 3 linhas")
}
