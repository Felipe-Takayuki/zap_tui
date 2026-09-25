package views

import (
	"fmt"
	"testing"
	"time"

	"zap_tui/internal/db"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

func TestChatView_ExactHeight(t *testing.T) {
	sizes := []struct {
		w, h int
	}{
		{80, 24},
		{100, 30},
		{120, 35},
		{150, 40},
		{180, 45},
		{200, 50},
		{250, 60},
	}

	for _, s := range sizes {
		w, h := s.w, s.h
		layout := ComputeLayout(w, h)

		vp := viewport.New(layout.VpWidth, layout.VpHeight)
		vp.SetContent("Mensagem 1\nMensagem 2\nMensagem 3")

		ti := textinput.New()
		ti.Width = layout.VpWidth - 4

		var chats []*db.Chat
		for i := 0; i < 20; i++ {
			chats = append(chats, &db.Chat{
				JID:             fmt.Sprintf("user%d@s.whatsapp.net", i),
				Name:            fmt.Sprintf("Contato %d", i),
				LastMessage:     "Mensagem de teste",
				LastMessageTime: time.Now(),
			})
		}

		fullView := RenderChatView(
			w, h,
			chats,
			0,
			chats[0],
			vp,
			ti,
			FocusInput,
			"Conectado",
			"Usuário",
			"5511999998888",
			0,
			10, 5, 15, 5,
		)

		actualH := lipgloss.Height(fullView)
		t.Logf("Tamanho %dx%d => RenderChatView H: %d (esperado %d)", w, h, actualH, h)
		if actualH != h {
			t.Errorf("Para %dx%d: RenderChatView gerou %d linhas (esperado exatamente %d)", w, h, actualH, h)
		}
	}
}
