package ui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"zap_tui/internal/whatsapp"

	tea "github.com/charmbracelet/bubbletea"
	"go.mau.fi/whatsmeow/types"
)

func TestModel_Reconnect_CtrlR_ChatAndLoginAndDebounce(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state ScreenState
	}{
		{name: "StateChat", state: StateChat},
		{name: "StateLogin", state: StateLogin},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, _, cleanup := setupTestModel(t)
			defer cleanup()

			m.state = tc.state
			var calls atomic.Int32
			m.reconnectFn = func(ctx context.Context) error {
				calls.Add(1)
				if _, ok := ctx.Deadline(); !ok {
					t.Errorf("esperava contexto com timeout em reconnectFn")
				}
				return nil
			}

			_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
			if cmd == nil {
				t.Fatalf("esperava tea.Cmd não-nulo ao pressionar Ctrl+R em %s", tc.name)
			}
			if !m.reconnecting {
				t.Fatalf("esperava m.reconnecting=true após Ctrl+R em %s", tc.name)
			}
			if m.status != "Reconectando..." {
				t.Fatalf("esperava status 'Reconectando...', obteve %q", m.status)
			}

			// Segunda chamada simultânea deve ser bloqueada enquanto reconnecting == true
			_, secondCmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlR})
			if secondCmd != nil {
				t.Fatalf("esperava cmd nil durante reconexão em andamento")
			}
			if m.status != "Reconectando..." {
				t.Fatalf("esperava status 'Reconectando...' mantido, obteve %q", m.status)
			}

			// Executa o comando assíncrono e valida o resultado
			msg := cmd()
			res, ok := msg.(MsgReconnectResult)
			if !ok {
				t.Fatalf("esperava MsgReconnectResult, obteve %T", msg)
			}
			if res.Err != nil {
				t.Fatalf("esperava erro nil, obteve %v", res.Err)
			}
			if calls.Load() != 1 {
				t.Fatalf("esperava exatamente 1 chamada a reconnectFn, obteve %d", calls.Load())
			}

			_, _ = m.Update(res)
			if m.reconnecting {
				t.Fatalf("esperava m.reconnecting=false após MsgReconnectResult")
			}
		})
	}
}

func TestModel_Reconnect_SlashCommands(t *testing.T) {
	commands := []string{"/reconnect", "/reconectar", "/connect"}

	for _, slash := range commands {
		t.Run(slash, func(t *testing.T) {
			m, _, cleanup := setupTestModel(t)
			defer cleanup()

			m.state = StateChat
			var calls atomic.Int32
			m.reconnectFn = func(ctx context.Context) error {
				calls.Add(1)
				return nil
			}

			cmd := m.handleInputSubmit(slash)
			if cmd == nil {
				t.Fatalf("esperava tea.Cmd não-nulo para comando %q", slash)
			}
			if !m.reconnecting {
				t.Fatalf("esperava m.reconnecting=true para comando %q", slash)
			}
			if m.status != "Reconectando..." {
				t.Fatalf("esperava status 'Reconectando...' para %q, obteve %q", slash, m.status)
			}

			msg := cmd()
			if calls.Load() != 1 {
				t.Fatalf("esperava 1 chamada a reconnectFn para %q, obteve %d", slash, calls.Load())
			}
			_, _ = m.Update(msg)
			if m.reconnecting {
				t.Fatalf("esperava m.reconnecting=false após resultado de %q", slash)
			}
		})
	}
}

func TestModel_Reconnect_ResultError(t *testing.T) {
	m, _, cleanup := setupTestModel(t)
	defer cleanup()

	m.reconnecting = true
	boom := errors.New("websocket offline")

	_, _ = m.Update(MsgReconnectResult{Err: boom})
	if m.reconnecting {
		t.Fatalf("esperava m.reconnecting=false após MsgReconnectResult com erro")
	}
	if !strings.Contains(m.status, "Falha ao reconectar") {
		t.Errorf("esperava 'Falha ao reconectar' no status, obteve %q", m.status)
	}
	if !strings.Contains(m.status, "Ctrl+R") {
		t.Errorf("esperava 'Ctrl+R' no status, obteve %q", m.status)
	}
	if !strings.Contains(m.status, boom.Error()) {
		t.Errorf("esperava detalhe do erro %q no status, obteve %q", boom.Error(), m.status)
	}
}

func TestModel_Reconnect_WhatsAppStatusMessages(t *testing.T) {
	m, _, cleanup := setupTestModel(t)
	defer cleanup()

	// MsgDisconnected com motivo
	m.reconnecting = true
	_, _ = m.Update(whatsapp.MsgDisconnected{Reason: "EOF"})
	if m.reconnecting {
		t.Errorf("esperava m.reconnecting=false após MsgDisconnected")
	}
	if !strings.Contains(m.status, "EOF") || !strings.Contains(m.status, "Ctrl+R") || !strings.Contains(m.status, "/reconnect") {
		t.Errorf("status inesperado para MsgDisconnected com motivo: %q", m.status)
	}

	// MsgDisconnected sem motivo
	m.reconnecting = true
	_, _ = m.Update(whatsapp.MsgDisconnected{})
	if m.reconnecting {
		t.Errorf("esperava m.reconnecting=false após MsgDisconnected sem motivo")
	}
	if m.status != "Desconectado — Ctrl+R ou /reconnect" {
		t.Errorf("status inesperado para MsgDisconnected sem motivo: %q", m.status)
	}

	// MsgError
	m.reconnecting = true
	_, _ = m.Update(whatsapp.MsgError{Err: errors.New("falha de rede")})
	if m.reconnecting {
		t.Errorf("esperava m.reconnecting=false após MsgError")
	}
	if !strings.Contains(m.status, "Erro WhatsApp:") || !strings.Contains(m.status, "falha de rede") || !strings.Contains(m.status, "Ctrl+R") {
		t.Errorf("status inesperado para MsgError: %q", m.status)
	}

	// MsgLoggedOut
	m.reconnecting = true
	_, _ = m.Update(whatsapp.MsgLoggedOut{Reason: "logged out"})
	if m.reconnecting {
		t.Errorf("esperava m.reconnecting=false após MsgLoggedOut")
	}
	if m.state != StateLogin {
		t.Errorf("esperava StateLogin após MsgLoggedOut, obteve %v", m.state)
	}
	if !strings.Contains(m.status, "Ctrl+R para novo QR") {
		t.Errorf("status inesperado para MsgLoggedOut: %q", m.status)
	}

	// MsgConnected
	m.reconnecting = true
	_, _ = m.Update(whatsapp.MsgConnected{
		UserJID:  types.NewJID("5511999990000", types.DefaultUserServer),
		PushName: "Tester",
	})
	if m.reconnecting {
		t.Errorf("esperava m.reconnecting=false após MsgConnected")
	}
	if m.state != StateChat || m.status != "Conectado" {
		t.Errorf("estado/status inesperado após MsgConnected: state=%v status=%q", m.state, m.status)
	}
}

func TestModel_Reconnect_NilErrorWhenDisconnectedDoesNotFakeConnected(t *testing.T) {
	t.Run("StateChat", func(t *testing.T) {
		m, _, cleanup := setupTestModel(t)
		defer cleanup()

		m.state = StateChat
		m.reconnecting = true
		m.status = "Reconectando..."

		if m.client == nil || m.client.IsConnected() {
			t.Fatalf("esperava cliente de teste desconectado")
		}

		_, _ = m.Update(MsgReconnectResult{Err: nil})
		if m.reconnecting {
			t.Fatalf("esperava m.reconnecting=false após MsgReconnectResult")
		}
		if m.status == "Conectado" {
			t.Fatalf("não deveria marcar status como 'Conectado' quando client.IsConnected() é false")
		}
	})

	t.Run("StateLogin", func(t *testing.T) {
		m, _, cleanup := setupTestModel(t)
		defer cleanup()

		m.state = StateLogin
		m.reconnecting = true
		m.status = "Aguardando leitura do QR Code"

		_, _ = m.Update(MsgReconnectResult{Err: nil})
		if m.reconnecting {
			t.Fatalf("esperava m.reconnecting=false após MsgReconnectResult")
		}
		if m.status != "Aguardando leitura do QR Code" {
			t.Fatalf("esperava status de QR Code preservado, obteve %q", m.status)
		}
	})
}

func TestModel_Reconnect_HelpAndUnavailableClient(t *testing.T) {
	m, _, cleanup := setupTestModel(t)
	defer cleanup()

	_ = m.handleInputSubmit("/help")
	if !strings.Contains(m.status, "Ctrl+R") || !strings.Contains(m.status, "/reconnect") {
		t.Errorf("esperava /help citar Ctrl+R e /reconnect, obteve %q", m.status)
	}

	m.reconnectFn = nil
	m.client = nil
	cmd := m.triggerReconnect()
	if cmd != nil {
		t.Fatalf("esperava cmd nil sem client e reconnectFn")
	}
	if m.status != "Cliente WhatsApp indisponível para reconectar" {
		t.Errorf("status inesperado: %q", m.status)
	}
}
