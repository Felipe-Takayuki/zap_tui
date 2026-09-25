package views

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zap_tui/internal/db"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

func TestChatView_RealGroupsHeight(t *testing.T) {
	home, _ := os.UserHomeDir()
	dbPath := filepath.Join(home, ".zap_tui", "session.db")
	store, err := db.NewStore(dbPath)
	if err != nil {
		t.Skip("session.db unavailable")
	}
	defer store.Close()

	chats, _ := store.GetAllChats()
	w, h := 232, 54
	layout := ComputeLayout(w, h)

	vp := viewport.New(layout.VpWidth, layout.VpHeight)
	ti := textinput.New()
	ti.Width = layout.VpWidth - 4

	for tab := 0; tab < 4; tab++ {
		fullView := RenderChatView(
			w, h,
			chats,
			0,
			chats[0],
			vp,
			ti,
			FocusList,
			"Conectado",
			"Takayuki",
			"551499999999",
			tab,
			100, 50, 150, 20,
		)
		actualH := lipgloss.Height(fullView)
		actualW := lipgloss.Width(fullView)
		lines := strings.Split(fullView, "\n")
		t.Logf("Tab %d: fullView height = %d, lines = %d, width = %d", tab, actualH, len(lines), actualW)
		if actualH != h-1 || len(lines) != h-1 {
			t.Errorf("Tab %d: esperado %d linhas, obteve height=%d, lines=%d", tab, h-1, actualH, len(lines))
		}
		if actualW != w-1 {
			t.Errorf("Tab %d: esperado largura %d, obteve %d", tab, w-1, actualW)
		}
	}
}
