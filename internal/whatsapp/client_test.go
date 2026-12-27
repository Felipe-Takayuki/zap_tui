package whatsapp

import (
	"bytes"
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

func TestUnwrapMessage(t *testing.T) {
	inner := &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{
			Caption: proto.String("foto temporária"),
		},
	}

	wrapped := &waE2E.Message{
		EphemeralMessage: &waE2E.FutureProofMessage{
			Message: &waE2E.Message{
				ViewOnceMessageV2: &waE2E.FutureProofMessage{
					Message: inner,
				},
			},
		},
	}

	got := unwrapMessage(wrapped)
	if got.GetImageMessage() == nil {
		t.Fatalf("expected unwrapped ImageMessage, got nil")
	}
	if got.GetImageMessage().GetCaption() != "foto temporária" {
		t.Errorf("got Caption = %q, want %q", got.GetImageMessage().GetCaption(), "foto temporária")
	}
	if extractText(wrapped) != "📷 foto temporária" {
		t.Errorf("extractText(wrapped) = %q, want %q", extractText(wrapped), "📷 foto temporária")
	}
	if unwrapMessage(nil) != nil {
		t.Errorf("expected nil for nil message")
	}
}

func TestPopulateMediaMetadata(t *testing.T) {
	mediaKey := []byte{1, 2, 3, 4}
	sha := []byte{5, 6, 7, 8}
	encSHA := []byte{9, 10, 11, 12}
	thumb := []byte{0xff, 0xd8, 0xff}

	t.Run("ImageMessage", func(t *testing.T) {
		dst := &db.Message{}
		raw := &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{
				URL:           proto.String("https://mmg.whatsapp.net/img"),
				DirectPath:    proto.String("/o1/v/img"),
				MediaKey:      mediaKey,
				FileSHA256:    sha,
				FileEncSHA256: encSHA,
				FileLength:    proto.Uint64(12345),
				Width:         proto.Uint32(800),
				Height:        proto.Uint32(600),
				JPEGThumbnail: thumb,
			},
		}
		populateMediaMetadata(dst, raw)
		if dst.MediaType != db.MediaTypeImage {
			t.Errorf("got MediaType = %q, want %q", dst.MediaType, db.MediaTypeImage)
		}
		if dst.MediaMimeType != "image/jpeg" {
			t.Errorf("got MediaMimeType = %q, want fallback %q", dst.MediaMimeType, "image/jpeg")
		}
		if dst.MediaDirectPath != "/o1/v/img" || dst.MediaURL != "https://mmg.whatsapp.net/img" {
			t.Errorf("unexpected paths: direct=%q url=%q", dst.MediaDirectPath, dst.MediaURL)
		}
		if !bytes.Equal(dst.MediaKey, mediaKey) || !bytes.Equal(dst.MediaFileSHA256, sha) || !bytes.Equal(dst.MediaFileEncSHA256, encSHA) {
			t.Errorf("unexpected byte slices in metadata")
		}
		if dst.MediaFileLength != 12345 || dst.MediaWidth != 800 || dst.MediaHeight != 600 {
			t.Errorf("unexpected dimensions/length: len=%d w=%d h=%d", dst.MediaFileLength, dst.MediaWidth, dst.MediaHeight)
		}
		if !bytes.Equal(dst.MediaThumbnail, thumb) {
			t.Errorf("unexpected thumbnail")
		}
	})

	t.Run("StickerMessage com IsAnimated e PngThumbnail", func(t *testing.T) {
		pngThumb := []byte{0x89, 0x50, 0x4e, 0x47}
		dst := &db.Message{}
		raw := &waE2E.Message{
			StickerMessage: &waE2E.StickerMessage{
				URL:           proto.String("https://mmg.whatsapp.net/stk"),
				DirectPath:    proto.String("/o1/v/stk"),
				MediaKey:      mediaKey,
				FileSHA256:    sha,
				FileEncSHA256: encSHA,
				FileLength:    proto.Uint64(5432),
				Width:         proto.Uint32(512),
				Height:        proto.Uint32(512),
				IsAnimated:    proto.Bool(true),
				PngThumbnail:  pngThumb,
			},
		}
		populateMediaMetadata(dst, raw)
		if dst.MediaType != db.MediaTypeSticker {
			t.Errorf("got MediaType = %q, want %q", dst.MediaType, db.MediaTypeSticker)
		}
		if dst.MediaMimeType != "image/webp" {
			t.Errorf("got MediaMimeType = %q, want fallback %q", dst.MediaMimeType, "image/webp")
		}
		if !dst.MediaIsAnimated {
			t.Errorf("expected MediaIsAnimated = true")
		}
		if !bytes.Equal(dst.MediaThumbnail, pngThumb) {
			t.Errorf("unexpected PngThumbnail")
		}
		if dst.MediaWidth != 512 || dst.MediaHeight != 512 || dst.MediaFileLength != 5432 {
			t.Errorf("unexpected dimensions/length")
		}
	})

	t.Run("VideoMessage com Seconds, GifPlayback e JPEGThumbnail", func(t *testing.T) {
		dst := &db.Message{}
		raw := &waE2E.Message{
			VideoMessage: &waE2E.VideoMessage{
				URL:           proto.String("https://mmg.whatsapp.net/vid"),
				DirectPath:    proto.String("/o1/v/vid"),
				MediaKey:      mediaKey,
				FileSHA256:    sha,
				FileEncSHA256: encSHA,
				FileLength:    proto.Uint64(987654),
				Width:         proto.Uint32(1280),
				Height:        proto.Uint32(720),
				Seconds:       proto.Uint32(15),
				GifPlayback:   proto.Bool(true),
				JPEGThumbnail: thumb,
			},
		}
		populateMediaMetadata(dst, raw)
		if dst.MediaType != db.MediaTypeVideo {
			t.Errorf("got MediaType = %q, want %q", dst.MediaType, db.MediaTypeVideo)
		}
		if dst.MediaMimeType != "video/mp4" {
			t.Errorf("got MediaMimeType = %q, want fallback %q", dst.MediaMimeType, "video/mp4")
		}
		if dst.MediaSeconds != 15 {
			t.Errorf("got MediaSeconds = %d, want 15", dst.MediaSeconds)
		}
		if !dst.MediaIsAnimated {
			t.Errorf("expected MediaIsAnimated = true for GifPlayback")
		}
		if !bytes.Equal(dst.MediaThumbnail, thumb) {
			t.Errorf("unexpected JPEGThumbnail")
		}
	})

	t.Run("ImageMessage dentro de EphemeralMessage", func(t *testing.T) {
		dst := &db.Message{}
		raw := &waE2E.Message{
			EphemeralMessage: &waE2E.FutureProofMessage{
				Message: &waE2E.Message{
					ImageMessage: &waE2E.ImageMessage{
						Mimetype:   proto.String("image/png"),
						DirectPath: proto.String("/o1/v/eph-img"),
						MediaKey:   mediaKey,
						FileLength: proto.Uint64(777),
					},
				},
			},
		}
		populateMediaMetadata(dst, raw)
		if dst.MediaType != db.MediaTypeImage {
			t.Errorf("got MediaType = %q, want %q", dst.MediaType, db.MediaTypeImage)
		}
		if dst.MediaMimeType != "image/png" {
			t.Errorf("got MediaMimeType = %q, want %q", dst.MediaMimeType, "image/png")
		}
		if dst.MediaDirectPath != "/o1/v/eph-img" || dst.MediaFileLength != 777 {
			t.Errorf("unexpected ephemeral image metadata: path=%q len=%d", dst.MediaDirectPath, dst.MediaFileLength)
		}
	})
}

func TestBuildDownloadableMessage(t *testing.T) {
	baseKey := []byte{1, 2, 3, 4}
	baseSHA := []byte{5, 6, 7, 8}
	baseEncSHA := []byte{9, 10, 11, 12}

	t.Run("ImageMessage", func(t *testing.T) {
		msg := &db.Message{
			MediaType:          db.MediaTypeImage,
			MediaMimeType:      "image/jpeg",
			MediaURL:           "https://mmg.whatsapp.net/img",
			MediaDirectPath:    "/o1/v/img",
			MediaKey:           baseKey,
			MediaFileSHA256:    baseSHA,
			MediaFileEncSHA256: baseEncSHA,
			MediaFileLength:    100,
		}
		dl, err := BuildDownloadableMessage(msg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		img, ok := dl.(*waE2E.ImageMessage)
		if !ok {
			t.Fatalf("expected *waE2E.ImageMessage, got %T", dl)
		}
		if img.GetDirectPath() != "/o1/v/img" || img.GetMimetype() != "image/jpeg" || img.GetFileLength() != 100 {
			t.Errorf("unexpected ImageMessage fields")
		}
	})

	t.Run("StickerMessage", func(t *testing.T) {
		msg := &db.Message{
			MediaType:          db.MediaTypeSticker,
			MediaMimeType:      "image/webp",
			MediaURL:           "https://mmg.whatsapp.net/stk",
			MediaDirectPath:    "/o1/v/stk",
			MediaKey:           baseKey,
			MediaFileSHA256:    baseSHA,
			MediaFileEncSHA256: baseEncSHA,
			MediaFileLength:    200,
		}
		dl, err := BuildDownloadableMessage(msg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		stk, ok := dl.(*waE2E.StickerMessage)
		if !ok {
			t.Fatalf("expected *waE2E.StickerMessage, got %T", dl)
		}
		if stk.GetDirectPath() != "/o1/v/stk" || stk.GetMimetype() != "image/webp" || stk.GetFileLength() != 200 {
			t.Errorf("unexpected StickerMessage fields")
		}
	})

	t.Run("VideoMessage", func(t *testing.T) {
		msg := &db.Message{
			MediaType:          db.MediaTypeVideo,
			MediaMimeType:      "video/mp4",
			MediaURL:           "https://mmg.whatsapp.net/vid",
			MediaDirectPath:    "/o1/v/vid",
			MediaKey:           baseKey,
			MediaFileSHA256:    baseSHA,
			MediaFileEncSHA256: baseEncSHA,
			MediaFileLength:    300,
		}
		dl, err := BuildDownloadableMessage(msg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		vid, ok := dl.(*waE2E.VideoMessage)
		if !ok {
			t.Fatalf("expected *waE2E.VideoMessage, got %T", dl)
		}
		if vid.GetDirectPath() != "/o1/v/vid" || vid.GetMimetype() != "video/mp4" || vid.GetFileLength() != 300 {
			t.Errorf("unexpected VideoMessage fields")
		}
	})

	t.Run("erro sem mídia", func(t *testing.T) {
		if _, err := BuildDownloadableMessage(&db.Message{Text: "oi"}); err == nil {
			t.Fatalf("expected error for non-media message")
		}
		if _, err := BuildDownloadableMessage(nil); err == nil {
			t.Fatalf("expected error for nil message")
		}
	})

	t.Run("erro sem DirectPath ou MediaKey", func(t *testing.T) {
		_, err := BuildDownloadableMessage(&db.Message{
			MediaType: db.MediaTypeImage,
			MediaKey:  baseKey,
		})
		if err == nil {
			t.Fatalf("expected error when MediaDirectPath is empty")
		}
		_, err = BuildDownloadableMessage(&db.Message{
			MediaType:       db.MediaTypeImage,
			MediaDirectPath: "/o1/v/img",
		})
		if err == nil {
			t.Fatalf("expected error when MediaKey is empty")
		}
	})
}
