package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/media"
	"zap_tui/internal/ui/views"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func makeTestPNG16x16(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 16),
				B: 180,
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("falha ao codificar PNG de teste: %v", err)
	}
	return buf.Bytes()
}

func seedMediaChat(t *testing.T, m *Model, store *db.Store, msgs []*db.Message) *db.Chat {
	t.Helper()
	chat := &db.Chat{
		JID:             "5511999990033@s.whatsapp.net",
		Name:            "Marina Souza",
		IsGroup:         false,
		LastMessage:     "Última mensagem",
		LastMessageTime: time.Now(),
	}
	if len(msgs) > 0 {
		chat.LastMessage = msgs[len(msgs)-1].Text
	}
	if err := store.UpsertChat(chat); err != nil {
		t.Fatalf("falha ao salvar chat: %v", err)
	}
	for _, msg := range msgs {
		msg.ChatJID = chat.JID
		if msg.SenderJID == "" {
			if msg.IsFromMe {
				msg.SenderJID = "me"
			} else {
				msg.SenderJID = chat.JID
			}
		}
		if msg.SenderName == "" {
			if msg.IsFromMe {
				msg.SenderName = "Você"
			} else {
				msg.SenderName = "Marina"
			}
		}
		if msg.Status == "" {
			msg.Status = "READ"
		}
		if err := store.SaveMessage(msg); err != nil {
			t.Fatalf("falha ao salvar mensagem %s: %v", msg.ID, err)
		}
	}
	m.chats = []*db.Chat{chat}
	m.activeChat = chat
	m.state = StateChat
	m.focus = views.FocusInput
	m.messages[chat.JID] = msgs
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	return chat
}

func TestModel_Media_InlineThumbnailAndLayoutInvariant(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	pngBytes := makeTestPNG16x16(t)
	now := time.Now()
	seedMediaChat(t, m, store, []*db.Message{
		{
			ID:              "media-layout-photo",
			MediaType:       db.MediaTypeImage,
			MediaThumbnail:  pngBytes,
			MediaWidth:      1280,
			MediaHeight:     720,
			MediaFileLength: 245000,
			Text:            "📷 Vista incrível",
			IsFromMe:        false,
			Timestamp:       now.Add(-3 * time.Minute),
		},
		{
			ID:              "media-layout-sticker",
			MediaType:       db.MediaTypeSticker,
			MediaIsAnimated: true,
			MediaThumbnail:  pngBytes,
			Text:            "🏷️ [Figurinha]",
			IsFromMe:        false,
			Timestamp:       now.Add(-2 * time.Minute),
		},
		{
			ID:              "media-layout-video",
			MediaType:       db.MediaTypeVideo,
			MediaSeconds:    15,
			MediaFileLength: 4200000,
			MediaThumbnail:  pngBytes,
			Text:            "🎥 [Vídeo]",
			IsFromMe:        true,
			Timestamp:       now.Add(-1 * time.Minute),
		},
	})

	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})
	view := m.View()

	wantSubstrings := []string{
		"▀",
		"Foto",
		"Figurinha animada",
		"Vídeo",
		"0:15",
		"[o /ver]",
		"Vista incrível",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(view, want) {
			t.Errorf("esperava que m.View() contivesse %q, mas não encontrou", want)
		}
	}

	lines := strings.Split(view, "\n")
	if len(lines) != 53 {
		t.Errorf("esperado 53 linhas, obteve %d", len(lines))
	}
	if w := lipgloss.Width(view); w != 231 {
		t.Errorf("esperado largura 231, obteve %d", w)
	}
	for i, line := range lines {
		if lw := lipgloss.Width(line); lw > 231 {
			t.Errorf("linha %d excede 231 colunas (%d)", i, lw)
		}
	}
}

func TestModel_Media_FocusMessagesKeyOAndSpace(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	pngBytes := makeTestPNG16x16(t)
	m.SetMediaDir(t.TempDir())
	mockOpener := media.NewMockOpener("feh", nil)
	m.SetMediaOpener(mockOpener)

	downloadCalls := 0
	m.SetMediaDownloader(func(_ context.Context, _ *db.Message) ([]byte, error) {
		downloadCalls++
		return pngBytes, nil
	})

	now := time.Now()
	photoMsg := &db.Message{
		ID:              "media-key-photo",
		MediaType:       db.MediaTypeImage,
		MediaMimeType:   "image/png",
		MediaDirectPath: "/v/t62.7118-24/photo.enc",
		MediaKey:        []byte{1, 2, 3, 4},
		Text:            "📷 Foto da viagem",
		IsFromMe:        false,
		Timestamp:       now.Add(-2 * time.Minute),
	}
	textMsg := &db.Message{
		ID:        "media-key-text",
		Text:      "Apenas texto puro",
		IsFromMe:  false,
		Timestamp: now.Add(-1 * time.Minute),
	}
	seedMediaChat(t, m, store, []*db.Message{photoMsg, textMsg})

	// Entra em FocusMessages (seleciona última mensagem: textMsg)
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != views.FocusMessages {
		t.Fatalf("esperava FocusMessages após Tab, obteve %v", m.focus)
	}
	if m.selectedMsgIdx != 1 {
		t.Fatalf("esperava selectedMsgIdx=1 (texto), obteve %d", m.selectedMsgIdx)
	}

	// Aperta 'o' em mensagem de texto puro
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if cmd != nil {
		t.Errorf("esperava cmd nil ao pressionar 'o' em mensagem de texto")
	}
	if !strings.Contains(m.status, "não contém imagem") {
		t.Errorf("esperava status contendo 'não contém imagem', obteve %q", m.status)
	}

	// Sobe para a foto e aperta 'o'
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	if m.selectedMsgIdx != 0 {
		t.Fatalf("esperava selectedMsgIdx=0 (foto), obteve %d", m.selectedMsgIdx)
	}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	if cmd == nil {
		t.Fatalf("esperava cmd não nil ao pressionar 'o' na foto")
	}
	if !m.mediaDownloading[photoMsg.ID] {
		t.Errorf("esperava m.mediaDownloading[%q] == true após iniciar download", photoMsg.ID)
	}

	res := cmd()
	_, _ = m.Update(res)
	if downloadCalls != 1 {
		t.Errorf("esperava downloadCalls=1, obteve %d", downloadCalls)
	}
	if mockOpener.CallCount != 1 {
		t.Errorf("esperava mockOpener.CallCount=1, obteve %d", mockOpener.CallCount)
	}
	if photoMsg.MediaLocalPath == "" {
		t.Fatalf("esperava photoMsg.MediaLocalPath preenchido após download")
	}
	if _, err := os.Stat(photoMsg.MediaLocalPath); err != nil {
		t.Errorf("esperava arquivo salvo em disco (%s): %v", photoMsg.MediaLocalPath, err)
	}
	if !strings.Contains(m.status, "feh") {
		t.Errorf("esperava m.status contendo 'feh', obteve %q", m.status)
	}

	// Aperta Espaço na mesma foto -> deve usar cache local (sem novo download)
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	if cmd == nil {
		t.Fatalf("esperava cmd não nil ao pressionar Espaço na foto em cache")
	}
	res = cmd()
	_, _ = m.Update(res)
	if downloadCalls != 1 {
		t.Errorf("esperava downloadCalls=1 (cache hit), obteve %d", downloadCalls)
	}
	if mockOpener.CallCount != 2 {
		t.Errorf("esperava mockOpener.CallCount=2 após cache hit, obteve %d", mockOpener.CallCount)
	}
	if !strings.Contains(m.status, "cache local") {
		t.Errorf("esperava m.status contendo 'cache local', obteve %q", m.status)
	}

	// Enter na mesma mensagem de mídia continua iniciando resposta citada
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.replyingTo == nil || m.replyingTo.ID != photoMsg.ID {
		t.Fatalf("esperava replyingTo=%s após Enter na mídia, obteve %+v", photoMsg.ID, m.replyingTo)
	}
	if m.focus != views.FocusInput {
		t.Fatalf("esperava FocusInput após Enter na mídia, obteve %v", m.focus)
	}
}

func TestModel_Media_SlashCommandsAndValidation(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	pngBytes := makeTestPNG16x16(t)
	m.SetMediaDir(t.TempDir())
	mockOpener := media.NewMockOpener("imv", nil)
	m.SetMediaOpener(mockOpener)

	var downloadedIDs []string
	m.SetMediaDownloader(func(_ context.Context, msg *db.Message) ([]byte, error) {
		downloadedIDs = append(downloadedIDs, msg.ID)
		return pngBytes, nil
	})

	now := time.Now()
	legacyMedia := &db.Message{
		ID:        "media-cmd-legacy",
		MediaType: db.MediaTypeImage,
		Text:      "📷 [Imagem antiga]",
		IsFromMe:  false,
		Timestamp: now.Add(-5 * time.Minute),
	}
	recvPhoto := &db.Message{
		ID:              "media-cmd-recv-photo",
		MediaType:       db.MediaTypeImage,
		MediaMimeType:   "image/png",
		MediaDirectPath: "/v/t62.7118-24/recv.enc",
		MediaKey:        []byte{5, 6, 7, 8},
		Text:            "📷 Foto recebida",
		IsFromMe:        false,
		Timestamp:       now.Add(-4 * time.Minute),
	}
	sentVideo := &db.Message{
		ID:              "media-cmd-sent-video",
		MediaType:       db.MediaTypeVideo,
		MediaMimeType:   "video/mp4",
		MediaDirectPath: "/v/t62.7118-24/sent.enc",
		MediaKey:        []byte{9, 10, 11, 12},
		Text:            "🎥 Vídeo enviado",
		IsFromMe:        true,
		Timestamp:       now.Add(-3 * time.Minute),
	}
	lastPhoto := &db.Message{
		ID:              "media-cmd-last-photo",
		MediaType:       db.MediaTypeImage,
		MediaMimeType:   "image/png",
		MediaDirectPath: "/v/t62.7118-24/last.enc",
		MediaKey:        []byte{13, 14, 15, 16},
		Text:            "📷 Última foto",
		IsFromMe:        true,
		Timestamp:       now.Add(-2 * time.Minute),
	}
	lastText := &db.Message{
		ID:        "media-cmd-last-text",
		Text:      "Olha essa foto aí em cima!",
		IsFromMe:  false,
		Timestamp: now.Add(-1 * time.Minute),
	}

	seedMediaChat(t, m, store, []*db.Message{
		legacyMedia, // #5
		recvPhoto,   // #4
		sentVideo,   // #3
		lastPhoto,   // #2
		lastText,    // #1
	})

	// /ver sem argumentos quando #1 é texto e #2 é foto -> abre automaticamente lastPhoto
	cmd := m.handleInputSubmit("/ver")
	if cmd == nil {
		t.Fatalf("esperava cmd não nil para /ver")
	}
	res := cmd()
	_, _ = m.Update(res)
	if len(downloadedIDs) != 1 || downloadedIDs[0] != lastPhoto.ID {
		t.Fatalf("esperava /ver abrir %s, baixados=%v", lastPhoto.ID, downloadedIDs)
	}

	// /ver r -> abre última mídia recebida (recvPhoto), ignorando mídias enviadas (lastPhoto e sentVideo)
	cmd = m.handleInputSubmit("/ver r")
	if cmd == nil {
		t.Fatalf("esperava cmd não nil para /ver r")
	}
	res = cmd()
	_, _ = m.Update(res)
	if len(downloadedIDs) != 2 || downloadedIDs[1] != recvPhoto.ID {
		t.Fatalf("esperava /ver r abrir %s, baixados=%v", recvPhoto.ID, downloadedIDs)
	}

	// /open 1 quando #1 é texto puro
	if cmd = m.handleInputSubmit("/open 1"); cmd != nil {
		t.Errorf("esperava cmd nil para /open 1 em texto puro")
	}
	if !strings.Contains(m.status, "não contém") {
		t.Errorf("esperava status contendo 'não contém', obteve %q", m.status)
	}

	// /ver 99 -> índice fora do limite
	if cmd = m.handleInputSubmit("/ver 99"); cmd != nil {
		t.Errorf("esperava cmd nil para /ver 99")
	}
	if !strings.Contains(m.status, "Índice inválido") {
		t.Errorf("esperava status contendo 'Índice inválido', obteve %q", m.status)
	}

	// /ver abc -> uso inválido
	if cmd = m.handleInputSubmit("/ver abc"); cmd != nil {
		t.Errorf("esperava cmd nil para /ver abc")
	}
	if !strings.Contains(m.status, "Uso: /ver") {
		t.Errorf("esperava status contendo 'Uso: /ver', obteve %q", m.status)
	}

	// Mídia legada (#5) sem MediaDirectPath/MediaKey
	if cmd = m.handleInputSubmit("/ver 5"); cmd != nil {
		t.Errorf("esperava cmd nil para mídia legada sem metadados")
	}
	if !strings.Contains(m.status, "Metadados de mídia indisponíveis") {
		t.Errorf("esperava status contendo 'Metadados de mídia indisponíveis', obteve %q", m.status)
	}

	// Proteção contra download duplicado simultâneo
	m.mediaDownloading[sentVideo.ID] = true
	if cmd = m.handleInputSubmit("/ver 3"); cmd != nil {
		t.Errorf("esperava cmd nil quando download já está em andamento")
	}
	if !strings.Contains(m.status, "já está em andamento") {
		t.Errorf("esperava status contendo 'já está em andamento', obteve %q", m.status)
	}
	delete(m.mediaDownloading, sentVideo.ID)

	// /help menciona /ver
	_ = m.handleInputSubmit("/help")
	if !strings.Contains(m.status, "/ver") {
		t.Errorf("esperava /help mencionar /ver, obteve %q", m.status)
	}
}
