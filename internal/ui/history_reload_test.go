package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/views"
	"zap_tui/internal/whatsapp"

	tea "github.com/charmbracelet/bubbletea"
)

func collectMsgs(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	msg := cmd()
	if msg == nil {
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, sub := range batch {
			out = append(out, collectMsgs(sub)...)
		}
		return out
	}
	return []tea.Msg{msg}
}

func seedMessages(t *testing.T, store *db.Store, chatJID string, count int, baseTime time.Time, prefix string) {
	t.Helper()
	msgs := make([]*db.Message, 0, count)
	for i := 0; i < count; i++ {
		msgs = append(msgs, &db.Message{
			ID:         fmt.Sprintf("%s-%03d", prefix, i),
			ChatJID:    chatJID,
			SenderJID:  chatJID,
			SenderName: "Contato",
			Text:       fmt.Sprintf("%s mensagem %d", prefix, i),
			Timestamp:  baseTime.Add(time.Duration(i) * time.Minute),
			IsFromMe:   i%2 == 0,
			Status:     "DELIVERED",
		})
	}
	if err := store.SaveMessagesBatch(msgs); err != nil {
		t.Fatalf("falha ao salvar lote de mensagens: %v", err)
	}
}

func TestModel_LoadOlderMessages_SQLiteAndOnDemand(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat := &db.Chat{
		JID:             "5511999990010@s.whatsapp.net",
		Name:            "Alice",
		IsGroup:         false,
		LastMessage:     "ultima",
		LastMessageTime: time.Now(),
	}
	if err := store.UpsertChat(chat); err != nil {
		t.Fatalf("falha ao criar chat: %v", err)
	}
	m.chats = []*db.Chat{chat}

	base := time.Now().Add(-100 * time.Minute)
	seedMessages(t, store, chat.JID, 80, base, "msg")

	// Seleciona o chat: carrega initialMessageLimit (35) mensagens
	selCmd := m.selectChat(0, true)
	if selCmd == nil {
		t.Fatalf("esperava comando de carregamento inicial")
	}
	selMsgs := collectMsgs(selCmd)
	if len(selMsgs) != 1 {
		t.Fatalf("esperava 1 mensagem carregada, obteve %d", len(selMsgs))
	}
	if _, ok := selMsgs[0].(MsgLoadedMessages); !ok {
		t.Fatalf("esperava MsgLoadedMessages, obteve %T", selMsgs[0])
	}
	_, _ = m.Update(selMsgs[0])
	if got := len(m.messages[chat.JID]); got != initialMessageLimit {
		t.Fatalf("esperava %d mensagens iniciais, obteve %d", initialMessageLimit, got)
	}

	// Posiciona viewport no topo para validar preservação do YOffset com delta positivo
	m.vp.GotoTop()
	prevYOffset := m.vp.YOffset
	prevTotalLines := m.vp.TotalLineCount()

	// Executa /reload -> curCount (35) + 50 = 85 -> carrega todas as 80 mensagens do SQLite
	reloadCmd := m.handleInputSubmit("/reload")
	if reloadCmd == nil {
		t.Fatalf("esperava comando não nulo para /reload")
	}
	reloadMsgs := collectMsgs(reloadCmd)
	if len(reloadMsgs) != 1 {
		t.Fatalf("esperava 1 resultado de /reload, obteve %d", len(reloadMsgs))
	}
	loaded, ok := reloadMsgs[0].(MsgLoadedMessages)
	if !ok {
		t.Fatalf("esperava MsgLoadedMessages, obteve %T", reloadMsgs[0])
	}
	if !loaded.RequestedMore {
		t.Errorf("esperava RequestedMore=true para /reload")
	}
	_, cmdAfterReload := m.Update(loaded)
	if got := len(m.messages[chat.JID]); got != 80 {
		t.Fatalf("esperava 80 mensagens após /reload, obteve %d", got)
	}
	expectedDelta := m.vp.TotalLineCount() - prevTotalLines
	if expectedDelta <= 0 {
		t.Fatalf("esperava crescimento positivo de linhas, obtido %d", expectedDelta)
	}
	if m.vp.YOffset != prevYOffset+expectedDelta {
		t.Errorf("esperava YOffset=%d (prev=%d + delta=%d), obteve %d",
			prevYOffset+expectedDelta, prevYOffset, expectedDelta, m.vp.YOffset)
	}
	if !strings.Contains(m.status, "Carregadas 80 mensagens (+45 anteriores)") {
		t.Errorf("status inesperado após /reload: %q", m.status)
	}
	if cmdAfterReload != nil {
		t.Errorf("não esperava pedido ON_DEMAND quando SQLite ainda retornou mais mensagens")
	}

	// Executa /more novamente: SQLite esgotou (80 == 80) -> dispara pedido ON_DEMAND
	moreCmd := m.handleInputSubmit("/more")
	if moreCmd == nil {
		t.Fatalf("esperava comando não nulo para /more")
	}
	moreMsgs := collectMsgs(moreCmd)
	if len(moreMsgs) != 1 {
		t.Fatalf("esperava 1 resultado de /more, obteve %d", len(moreMsgs))
	}
	_, reqCmd := m.Update(moreMsgs[0])
	if !m.historyRequestInFlight[chat.JID] {
		t.Errorf("esperava historyRequestInFlight[%s] = true", chat.JID)
	}
	if reqCmd == nil {
		t.Fatalf("esperava comando ON_DEMAND quando SQLite local esgota")
	}
	if !strings.Contains(m.status, "Solicitando mensagens anteriores") {
		t.Errorf("status inesperado ao solicitar histórico: %q", m.status)
	}

	// Executa o comando ON_DEMAND estando desconectado -> retorna erro, limpa flag e atualiza status
	reqResults := collectMsgs(reqCmd)
	if len(reqResults) != 1 {
		t.Fatalf("esperava 1 resultado de pedido ON_DEMAND, obteve %d", len(reqResults))
	}
	syncReqMsg, ok := reqResults[0].(MsgHistorySyncRequested)
	if !ok {
		t.Fatalf("esperava MsgHistorySyncRequested, obteve %T", reqResults[0])
	}
	if syncReqMsg.Err == nil {
		t.Fatalf("esperava erro ao solicitar histórico com cliente desconectado")
	}
	_, _ = m.Update(syncReqMsg)
	if m.historyRequestInFlight[chat.JID] {
		t.Errorf("esperava historyRequestInFlight[%s] limpo após erro", chat.JID)
	}
	if !strings.Contains(m.status, "Início do histórico local alcançado") {
		t.Errorf("status inesperado após erro ON_DEMAND: %q", m.status)
	}
}

func TestModel_HistorySynced_ReloadsActiveAndInvalidatesOther(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chatA := &db.Chat{
		JID:             "5511999990021@s.whatsapp.net",
		Name:            "Chat A",
		LastMessage:     "A",
		LastMessageTime: time.Now(),
	}
	chatB := &db.Chat{
		JID:             "5511999990022@s.whatsapp.net",
		Name:            "Chat B",
		LastMessage:     "B",
		LastMessageTime: time.Now(),
	}
	_ = store.UpsertChat(chatA)
	_ = store.UpsertChat(chatB)
	m.chats = []*db.Chat{chatA, chatB}

	now := time.Now()
	seedMessages(t, store, chatA.JID, 10, now.Add(-15*time.Minute), "a-new")
	seedMessages(t, store, chatB.JID, 10, now.Add(-15*time.Minute), "b-new")

	// Carrega chat A (ativo) e coloca chat B em cache
	msgsA, _ := store.GetMessages(chatA.JID, 50)
	msgsB, _ := store.GetMessages(chatB.JID, 50)
	m.activeChat = chatA
	m.messages[chatA.JID] = msgsA
	m.messages[chatB.JID] = msgsB
	m.historyRequestInFlight[chatA.JID] = true
	m.historyRequestInFlight[chatB.JID] = true
	m.refreshViewport()

	// Simula chegada de mensagens mais antigas via HistorySync para ambos
	seedMessages(t, store, chatA.JID, 15, now.Add(-120*time.Minute), "a-old")
	seedMessages(t, store, chatB.JID, 15, now.Add(-120*time.Minute), "b-old")

	_, syncCmd := m.Update(whatsapp.MsgHistorySynced{
		ChatJIDs:   []string{chatA.JID, chatB.JID},
		IsOnDemand: true,
	})
	if m.historyRequestInFlight[chatA.JID] || m.historyRequestInFlight[chatB.JID] {
		t.Errorf("esperava flags historyRequestInFlight limpas para A e B")
	}
	if _, exists := m.messages[chatB.JID]; exists {
		t.Errorf("esperava cache do chat B invalidado em m.messages")
	}
	if syncCmd == nil {
		t.Fatalf("esperava comando para recarregar chat ativo A")
	}

	reloadedMsgs := collectMsgs(syncCmd)
	if len(reloadedMsgs) != 1 {
		t.Fatalf("esperava 1 mensagem de reload para chat A, obteve %d", len(reloadedMsgs))
	}
	loadedA, ok := reloadedMsgs[0].(MsgLoadedMessages)
	if !ok {
		t.Fatalf("esperava MsgLoadedMessages, obteve %T", reloadedMsgs[0])
	}
	if loadedA.ChatJID != chatA.JID {
		t.Fatalf("esperava reload de %s, obteve %s", chatA.JID, loadedA.ChatJID)
	}
	_, _ = m.Update(loadedA)
	if got := len(m.messages[chatA.JID]); got != 25 {
		t.Fatalf("esperava 25 mensagens (10 novas + 15 antigas) no chat A, obteve %d", got)
	}
	if m.messages[chatA.JID][0].ID != "a-old-000" {
		t.Errorf("esperava primeira mensagem mais antiga 'a-old-000', obteve %q", m.messages[chatA.JID][0].ID)
	}
}

func TestModel_FocusMessages_ScrollTopAndRKeyReload(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat := &db.Chat{
		JID:             "5511999990030@s.whatsapp.net",
		Name:            "Bob",
		LastMessage:     "Bob msg",
		LastMessageTime: time.Now(),
	}
	_ = store.UpsertChat(chat)
	m.chats = []*db.Chat{chat}
	m.activeChat = chat
	m.focus = views.FocusMessages
	m.state = StateChat

	seedMessages(t, store, chat.JID, 60, time.Now().Add(-90*time.Minute), "bob")
	initial, _ := store.GetMessages(chat.JID, initialMessageLimit)
	m.messages[chat.JID] = initial
	m.refreshViewport()
	m.vp.GotoTop()

	if !m.vp.AtTop() {
		t.Fatalf("esperava viewport no topo")
	}

	keys := []tea.KeyMsg{
		{Type: tea.KeyUp},
		{Type: tea.KeyRunes, Runes: []rune{'k'}},
		{Type: tea.KeyRunes, Runes: []rune{'r'}},
	}

	for _, k := range keys {
		m.status = ""
		m.vp.GotoTop()
		_, cmd := m.Update(k)
		if cmd == nil {
			t.Fatalf("esperava comando de recarregamento para tecla %q no topo", k.String())
		}
		msgs := collectMsgs(cmd)
		foundLoaded := false
		for _, msg := range msgs {
			if lm, ok := msg.(MsgLoadedMessages); ok {
				foundLoaded = true
				if !lm.RequestedMore {
					t.Errorf("tecla %q: esperava RequestedMore=true", k.String())
				}
				if lm.ChatJID != chat.JID {
					t.Errorf("tecla %q: esperava ChatJID=%s, obteve %s", k.String(), chat.JID, lm.ChatJID)
				}
			}
		}
		if !foundLoaded {
			t.Errorf("tecla %q: esperava MsgLoadedMessages ao executar comando", k.String())
		}
		if m.status != "Carregando mensagens anteriores..." {
			t.Errorf("tecla %q: status inesperado %q", k.String(), m.status)
		}
	}
}
