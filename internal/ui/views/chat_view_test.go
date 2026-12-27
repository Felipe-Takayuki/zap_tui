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
	if len(chats) == 0 {
		t.Skip("session.db has no chats yet")
	}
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
			ti.View(),
			1,
			FocusList,
			"Conectado",
			"Takayuki",
			"551499999999",
			tab,
			100, 50, 150, 20,
			false, "", "",
			"",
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

	searchView := RenderChatView(
		w, h,
		chats,
		0,
		chats[0],
		vp,
		ti.View(),
		1,
		FocusSearch,
		"Conectado",
		"Takayuki",
		"551499999999",
		0,
		100, 50, 150, 20,
		true, "🔍 joao", "joao",
		"",
	)
	actualH := lipgloss.Height(searchView)
	actualW := lipgloss.Width(searchView)
	lines := strings.Split(searchView, "\n")
	t.Logf("Search: fullView height = %d, lines = %d, width = %d", actualH, len(lines), actualW)
	if actualH != h-1 || len(lines) != h-1 {
		t.Errorf("Search: esperado %d linhas, obteve height=%d, lines=%d", h-1, actualH, len(lines))
	}
	if actualW != w-1 {
		t.Errorf("Search: esperado largura %d, obteve %d", w-1, actualW)
	}

	vpMulti := viewport.New(layout.VpWidth, layout.VpHeight-2)
	multiView := RenderChatView(
		w, h,
		chats,
		0,
		chats[0],
		vpMulti,
		"💬 Linha 1\n   Linha 2\n   Linha 3",
		3,
		FocusInput,
		"Conectado",
		"Takayuki",
		"551499999999",
		0,
		100, 50, 150, 20,
		false, "", "",
		"",
	)
	actualH = lipgloss.Height(multiView)
	actualW = lipgloss.Width(multiView)
	lines = strings.Split(multiView, "\n")
	t.Logf("Multiline: fullView height = %d, lines = %d, width = %d", actualH, len(lines), actualW)
	if actualH != h-1 || len(lines) != h-1 {
		t.Errorf("Multiline: esperado %d linhas, obteve height=%d, lines=%d", h-1, actualH, len(lines))
	}
	if actualW != w-1 {
		t.Errorf("Multiline: esperado largura %d, obteve %d", w-1, actualW)
	}

	vpReply := viewport.New(layout.VpWidth, layout.VpHeight-1)
	replyView := RenderChatView(
		w, h,
		chats,
		0,
		chats[0],
		vpReply,
		ti.View(),
		1,
		FocusInput,
		"Conectado",
		"Takayuki",
		"551499999999",
		0,
		100, 50, 150, 20,
		false, "", "",
		"↩ Respondendo a Alice: Oi, tudo bem?",
	)
	actualH = lipgloss.Height(replyView)
	actualW = lipgloss.Width(replyView)
	lines = strings.Split(replyView, "\n")
	t.Logf("ReplyBanner: fullView height = %d, lines = %d, width = %d", actualH, len(lines), actualW)
	if actualH != h-1 || len(lines) != h-1 {
		t.Errorf("ReplyBanner: esperado %d linhas, obteve height=%d, lines=%d", h-1, actualH, len(lines))
	}
	if actualW != w-1 {
		t.Errorf("ReplyBanner: esperado largura %d, obteve %d", w-1, actualW)
	}

	vpReplyMulti := viewport.New(layout.VpWidth, layout.VpHeight-3)
	replyMultiView := RenderChatView(
		w, h,
		chats,
		0,
		chats[0],
		vpReplyMulti,
		"💬 Linha 1\n   Linha 2\n   Linha 3",
		3,
		FocusInput,
		"Conectado",
		"Takayuki",
		"551499999999",
		0,
		100, 50, 150, 20,
		false, "", "",
		"↩ Respondendo a Alice: Oi, tudo bem?",
	)
	actualH = lipgloss.Height(replyMultiView)
	actualW = lipgloss.Width(replyMultiView)
	lines = strings.Split(replyMultiView, "\n")
	t.Logf("ReplyBanner + Multiline: fullView height = %d, lines = %d, width = %d", actualH, len(lines), actualW)
	if actualH != h-1 || len(lines) != h-1 {
		t.Errorf("ReplyBanner + Multiline: esperado %d linhas, obteve height=%d, lines=%d", h-1, actualH, len(lines))
	}
	if actualW != w-1 {
		t.Errorf("ReplyBanner + Multiline: esperado largura %d, obteve %d", w-1, actualW)
	}
}
