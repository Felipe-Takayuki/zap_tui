package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestModel_TabSwitching_Lines(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	m.state = StateChat
	m.focus = 0 // views.FocusList
	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})

	for i := 0; i < 30; i++ {
		chat := &db.Chat{
			JID:             fmt.Sprintf("551499999%04d@s.whatsapp.net", i),
			Name:            fmt.Sprintf("Chat %d", i),
			IsGroup:         i%2 == 0,
			LastMessage:     "Mensagem de teste",
			LastMessageTime: time.Now(),
		}
		_ = store.UpsertChat(chat)
		m.chats = append(m.chats, chat)
	}

	keys := []string{"1", "2", "3", "4", "right", "right", "left", "left"}
	for step, k := range keys {
		m.Update(mockKey(k))
		view := m.View()
		lines := strings.Split(view, "\n")
		h := lipgloss.Height(view)
		t.Logf("Step %d (key %s) => tab: %d, height: %d, lines: %d", step, k, m.activeTab, h, len(lines))
		if len(lines) != 53 {
			t.Errorf("Step %d (key %s): esperado 53 linhas, obteve %d", step, k, len(lines))
		}
	}
}
