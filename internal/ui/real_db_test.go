package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zap_tui/internal/db"
	"zap_tui/internal/whatsapp"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestModel_WithRealUserDatabase(t *testing.T) {
	home, _ := os.UserHomeDir()
	dbPath := filepath.Join(home, ".zap_tui", "session.db")
	if _, err := os.Stat(dbPath); os.IsNotExist(err) {
		t.Skip("session.db não existe, pulando")
	}

	store, err := db.NewStore(dbPath)
	if err != nil {
		t.Fatalf("erro ao abrir store real: %v", err)
	}
	defer store.Close()

	cli, err := whatsapp.NewClient(dbPath, "", store, func(any) {})
	if err != nil {
		t.Fatalf("erro ao criar client: %v", err)
	}

	m := NewModel(cli, store)
	m.state = StateChat
	m.userName = "Takayuki"
	m.userJID = "551499999999"
	m.status = "Conectado"
	m.focus = 0 // views.FocusList

	// Aplica tamanho real 232x54
	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})
	m.Init()

	view := m.View()
	lines := strings.Split(view, "\n")
	t.Logf("Initial View - Total lines: %d", len(lines))

	// Test switching tabs: 0, 1, 2, 3 and selecting various chats
	for tab := 0; tab < 4; tab++ {
		m.Update(mockKey(fmt.Sprintf("%d", tab+1)))
		curView := m.View()
		curLines := strings.Split(curView, "\n")
		curH := lipgloss.Height(curView)
		t.Logf("Tab %d: lines=%d, Height=%d, curChats=%d", tab, len(curLines), curH, len(m.currentChats()))
		if len(curLines) != 53 {
			t.Errorf("Tab %d: esperado 53 linhas, obteve %d", tab, len(curLines))
		}
		if curH != 53 {
			t.Errorf("Tab %d: esperado Height 53, obteve %d", tab, curH)
		}

		// Now simulate scrolling through 10 chats in this tab
		for step := 0; step < 10; step++ {
			m.Update(mockKey("down"))
			stepView := m.View()
			stepLines := strings.Split(stepView, "\n")
			if len(stepLines) != 53 {
				t.Fatalf("Tab %d step %d: lines=%d != 53 (selected=%d)", tab, step, len(stepLines), m.selectedChatIdx)
			}
		}
	}
}
