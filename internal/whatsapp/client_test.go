package whatsapp

import (
	"testing"

	"zap_tui/internal/db"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

func TestParseTargetJID(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantUser string
		wantErr  bool
	}{
		{
			name:     "Número com DDI e DDD simples",
			input:    "5511999998888",
			wantUser: "5511999998888",
			wantErr:  false,
		},
		{
			name:     "Número formatado com símbolos",
			input:    "+55 (11) 99999-8888",
			wantUser: "5511999998888",
			wantErr:  false,
		},
		{
			name:     "JID completo de usuário",
			input:    "5511999998888@s.whatsapp.net",
			wantUser: "5511999998888",
			wantErr:  false,
		},
		{
			name:     "JID de grupo",
			input:    "1203630283921@g.us",
			wantUser: "1203630283921",
			wantErr:  false,
		},
		{
			name:    "Número muito curto",
			input:   "1234",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseTargetJID(tt.input)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ParseTargetJID() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				if got.User != tt.wantUser {
					t.Errorf("got user = %s, want %s", got.User, tt.wantUser)
				}
				if got.Server != types.DefaultUserServer && got.Server != types.GroupServer {
					t.Errorf("unexpected server: %s", got.Server)
				}
			}
		})
	}
}

func TestBuildOutgoingWhatsAppMessage(t *testing.T) {
	myIDWithDevice := types.JID{User: "5511999990000", Device: 12, Server: types.DefaultUserServer}
	peerJID := types.NewJID("5511888887777", types.DefaultUserServer)
	groupJID := types.NewJID("1203630283921", types.GroupServer)
	memberJID := types.NewJID("5511777776666", types.DefaultUserServer)

	t.Run("mensagem normal sem replyTo", func(t *testing.T) {
		msg := BuildOutgoingWhatsAppMessage("olá", peerJID, &myIDWithDevice, nil)
		if msg.GetConversation() != "olá" {
			t.Errorf("got Conversation = %q, want %q", msg.GetConversation(), "olá")
		}
		if msg.GetExtendedTextMessage() != nil {
			t.Errorf("expected ExtendedTextMessage to be nil for normal message")
		}
	})

	t.Run("mensagem normal com replyTo de ID vazio", func(t *testing.T) {
		msg := BuildOutgoingWhatsAppMessage("olá", peerJID, &myIDWithDevice, &db.Message{ID: "   ", Text: "x"})
		if msg.GetConversation() != "olá" {
			t.Errorf("got Conversation = %q, want %q", msg.GetConversation(), "olá")
		}
		if msg.GetExtendedTextMessage() != nil {
			t.Errorf("expected ExtendedTextMessage to be nil when replyTo.ID is blank")
		}
	})

	t.Run("reply 1:1", func(t *testing.T) {
		replyTo := &db.Message{
			ID:        "MSG_1",
			SenderJID: peerJID.String(),
			Text:      "tudo bem?",
			IsFromMe:  false,
		}
		msg := BuildOutgoingWhatsAppMessage("tudo ótimo!", peerJID, &myIDWithDevice, replyTo)
		ext := msg.GetExtendedTextMessage()
		if ext == nil {
			t.Fatalf("expected ExtendedTextMessage to be non-nil")
		}
		if ext.GetText() != "tudo ótimo!" {
			t.Errorf("got Text = %q, want %q", ext.GetText(), "tudo ótimo!")
		}
		ci := ext.GetContextInfo()
		if ci == nil {
			t.Fatalf("expected ContextInfo to be non-nil")
		}
		if ci.GetStanzaID() != "MSG_1" {
			t.Errorf("got StanzaID = %q, want %q", ci.GetStanzaID(), "MSG_1")
		}
		if ci.GetParticipant() != peerJID.ToNonAD().String() {
			t.Errorf("got Participant = %q, want %q", ci.GetParticipant(), peerJID.ToNonAD().String())
		}
		if ci.GetQuotedMessage().GetConversation() != "tudo bem?" {
			t.Errorf("got QuotedMessage = %q, want %q", ci.GetQuotedMessage().GetConversation(), "tudo bem?")
		}
	})

	t.Run("reply em grupo", func(t *testing.T) {
		replyTo := &db.Message{
			ID:        "MSG_GRP_1",
			SenderJID: memberJID.String(),
			Text:      "reunião às 15h",
			IsFromMe:  false,
		}
		msg := BuildOutgoingWhatsAppMessage("estarei lá", groupJID, &myIDWithDevice, replyTo)
		ext := msg.GetExtendedTextMessage()
		if ext == nil {
			t.Fatalf("expected ExtendedTextMessage to be non-nil")
		}
		ci := ext.GetContextInfo()
		if ci == nil {
			t.Fatalf("expected ContextInfo to be non-nil")
		}
		if ci.GetStanzaID() != "MSG_GRP_1" {
			t.Errorf("got StanzaID = %q, want %q", ci.GetStanzaID(), "MSG_GRP_1")
		}
		if ci.GetParticipant() != memberJID.ToNonAD().String() {
			t.Errorf("got Participant = %q, want %q", ci.GetParticipant(), memberJID.ToNonAD().String())
		}
		if ci.GetQuotedMessage().GetConversation() != "reunião às 15h" {
			t.Errorf("got QuotedMessage = %q, want %q", ci.GetQuotedMessage().GetConversation(), "reunião às 15h")
		}
	})

	t.Run("reply à própria mensagem remove device de myID", func(t *testing.T) {
		replyTo := &db.Message{
			ID:       "MSG_ME_1",
			Text:     "minha msg",
			IsFromMe: true,
		}
		msg := BuildOutgoingWhatsAppMessage("complementando", peerJID, &myIDWithDevice, replyTo)
		ext := msg.GetExtendedTextMessage()
		if ext == nil {
			t.Fatalf("expected ExtendedTextMessage to be non-nil")
		}
		ci := ext.GetContextInfo()
		if ci == nil {
			t.Fatalf("expected ContextInfo to be non-nil")
		}
		wantParticipant := "5511999990000@s.whatsapp.net"
		if ci.GetParticipant() != wantParticipant {
			t.Errorf("got Participant = %q, want %q", ci.GetParticipant(), wantParticipant)
		}
	})
}

func TestGetContextInfo(t *testing.T) {
	t.Run("nil e sem ContextInfo", func(t *testing.T) {
		if got := getContextInfo(nil); got != nil {
			t.Errorf("expected nil for nil message, got %v", got)
		}
		plain := &waE2E.Message{Conversation: proto.String("oi")}
		if got := getContextInfo(plain); got != nil {
			t.Errorf("expected nil for plain message, got %v", got)
		}
	})

	t.Run("texto citado em ExtendedTextMessage", func(t *testing.T) {
		msg := &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String("resposta"),
				ContextInfo: &waE2E.ContextInfo{
					StanzaID: proto.String("STANZA_TXT"),
					QuotedMessage: &waE2E.Message{
						Conversation: proto.String("original"),
					},
				},
			},
		}
		ci := getContextInfo(msg)
		if ci == nil {
			t.Fatalf("expected non-nil ContextInfo")
		}
		if ci.GetStanzaID() != "STANZA_TXT" {
			t.Errorf("got StanzaID = %q, want %q", ci.GetStanzaID(), "STANZA_TXT")
		}
		if ci.GetQuotedMessage().GetConversation() != "original" {
			t.Errorf("got QuotedMessage = %q, want %q", ci.GetQuotedMessage().GetConversation(), "original")
		}
	})

	t.Run("imagem citada em ImageMessage", func(t *testing.T) {
		msg := &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{
				Caption: proto.String("olha essa"),
				ContextInfo: &waE2E.ContextInfo{
					StanzaID: proto.String("STANZA_IMG"),
					QuotedMessage: &waE2E.Message{
						ImageMessage: &waE2E.ImageMessage{
							Caption: proto.String("foto antiga"),
						},
					},
				},
			},
		}
		ci := getContextInfo(msg)
		if ci == nil {
			t.Fatalf("expected non-nil ContextInfo")
		}
		if ci.GetStanzaID() != "STANZA_IMG" {
			t.Errorf("got StanzaID = %q, want %q", ci.GetStanzaID(), "STANZA_IMG")
		}
		if ci.GetQuotedMessage().GetImageMessage().GetCaption() != "foto antiga" {
			t.Errorf("got quoted caption = %q, want %q", ci.GetQuotedMessage().GetImageMessage().GetCaption(), "foto antiga")
		}
	})
}
