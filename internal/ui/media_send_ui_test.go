package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"zap_tui/internal/clipboard"
	"zap_tui/internal/db"
	"zap_tui/internal/media"
	"zap_tui/internal/ui/components"
	"zap_tui/internal/ui/views"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"go.mau.fi/whatsmeow/types"
)

type capturedMediaSend struct {
	to       types.JID
	prepared *media.PreparedMedia
	caption  string
	replyTo  *db.Message
}

func newMockMediaSender(t *testing.T, chatJID string, captures *[]capturedMediaSend) MediaSendFunc {
	t.Helper()
	seq := 0
	return func(_ context.Context, to types.JID, prepared *media.PreparedMedia, caption string, replyTo *db.Message) (*db.Message, error) {
		seq++
		var replyCopy *db.Message
		if replyTo != nil {
			rc := *replyTo
			replyCopy = &rc
		}
		*captures = append(*captures, capturedMediaSend{
			to:       to,
			prepared: prepared,
			caption:  caption,
			replyTo:  replyCopy,
		})
		return &db.Message{
			ID:            fmt.Sprintf("sent-media-%d", seq),
			ChatJID:       chatJID,
			SenderJID:     "me",
			SenderName:    "Você",
			Text:          caption,
			MediaType:     prepared.MediaType,
			MediaMimeType: prepared.MimeType,
			IsFromMe:      true,
			Timestamp:     time.Now(),
			Status:        "SENT",
		}, nil
	}
}

func makeTestMP4Header() []byte {
	return []byte{
		0, 0, 0, 24, 'f', 't', 'y', 'p', 'm', 'p', '4', '2',
		0, 0, 0, 0, 'm', 'p', '4', '2', 'i', 's', 'o', 'm',
	}
}

func makeTestWebPBytes(t *testing.T, pngBytes []byte) []byte {
	t.Helper()
	prepared, err := media.PrepareMediaBytesForSend(context.Background(), pngBytes, "base.png", db.MediaTypeSticker, false)
	if err != nil {
		t.Skipf("conversor WebP indisponível neste ambiente: %v", err)
	}
	return prepared.Data
}

func runMediaCmd(t *testing.T, m *Model, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatalf("esperava cmd não nil")
	}
	res := cmd()
	if res == nil {
		t.Fatalf("cmd retornou mensagem nil")
	}
	if batch, ok := res.(tea.BatchMsg); ok {
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			msg := sub()
			if msg != nil {
				_, _ = m.Update(msg)
			}
		}
		return
	}
	_, _ = m.Update(res)
}

func TestModel_MediaSend_SlashCommands(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat := seedMediaChat(t, m, store, []*db.Message{
		{
			ID:        "init-1",
			Text:      "Olá",
			IsFromMe:  false,
			Timestamp: time.Now().Add(-1 * time.Minute),
		},
	})
	m.status = "Conectado"
	m.SetMediaDir(t.TempDir())

	var captures []capturedMediaSend
	m.SetMediaSender(newMockMediaSender(t, chat.JID, &captures))

	tmpDir := t.TempDir()
	pngBytes := makeTestPNG16x16(t)
	pngPath := filepath.Join(tmpDir, "foto.png")
	if err := os.WriteFile(pngPath, pngBytes, 0o600); err != nil {
		t.Fatalf("falha ao gravar PNG de teste: %v", err)
	}

	spacedDir := filepath.Join(tmpDir, "pasta com espaco")
	if err := os.MkdirAll(spacedDir, 0o755); err != nil {
		t.Fatalf("falha ao criar pasta com espaço: %v", err)
	}
	spacedPNG := filepath.Join(spacedDir, "minha foto.png")
	if err := os.WriteFile(spacedPNG, pngBytes, 0o600); err != nil {
		t.Fatalf("falha ao gravar PNG com espaço: %v", err)
	}

	mp4Path := filepath.Join(tmpDir, "clipe.mp4")
	if err := os.WriteFile(mp4Path, makeTestMP4Header(), 0o600); err != nil {
		t.Fatalf("falha ao gravar MP4 de teste: %v", err)
	}

	webpBytes := makeTestWebPBytes(t, pngBytes)
	webpPath := filepath.Join(tmpDir, "fig.webp")
	if err := os.WriteFile(webpPath, webpBytes, 0o600); err != nil {
		t.Fatalf("falha ao gravar WebP de teste: %v", err)
	}

	// 1. /img <png> Legenda da foto
	prevCount := len(m.messages[chat.JID])
	cmd := m.handleInputSubmit(fmt.Sprintf("%s %s %s", "/img", pngPath, "Legenda da foto"))
	runMediaCmd(t, m, cmd)

	if len(captures) != 1 {
		t.Fatalf("esperava 1 envio, obteve %d", len(captures))
	}
	got := captures[0]
	if got.prepared.MediaType != db.MediaTypeImage {
		t.Errorf("/img: esperava MediaTypeImage, obteve %q", got.prepared.MediaType)
	}
	if got.caption != "Legenda da foto" {
		t.Errorf("/img: esperava legenda 'Legenda da foto', obteve %q", got.caption)
	}
	if len(m.messages[chat.JID]) != prevCount+1 {
		t.Fatalf("/img: esperava %d mensagens no histórico, obteve %d", prevCount+1, len(m.messages[chat.JID]))
	}
	savedMsg := m.messages[chat.JID][len(m.messages[chat.JID])-1]
	if savedMsg.MediaLocalPath == "" {
		t.Errorf("/img: esperava MediaLocalPath salvo no cache")
	} else if _, err := os.Stat(savedMsg.MediaLocalPath); err != nil {
		t.Errorf("/img: arquivo em cache não existe (%s): %v", savedMsg.MediaLocalPath, err)
	}
	if m.status != "Conectado" {
		t.Errorf("/img: esperava m.status == 'Conectado', obteve %q", m.status)
	}

	// 2. /sticker <webp>
	cmd = m.handleInputSubmit(fmt.Sprintf("/sticker %s", webpPath))
	runMediaCmd(t, m, cmd)
	if len(captures) != 2 {
		t.Fatalf("/sticker webp: esperava 2 envios, obteve %d", len(captures))
	}
	got = captures[1]
	if got.prepared.MediaType != db.MediaTypeSticker {
		t.Errorf("/sticker webp: esperava MediaTypeSticker, obteve %q", got.prepared.MediaType)
	}
	if got.prepared.MimeType != "image/webp" {
		t.Errorf("/sticker webp: esperava MimeType 'image/webp', obteve %q", got.prepared.MimeType)
	}

	// 3. /video <mp4> Legenda do vídeo
	cmd = m.handleInputSubmit(fmt.Sprintf("/video %s Legenda do vídeo", mp4Path))
	runMediaCmd(t, m, cmd)
	if len(captures) != 3 {
		t.Fatalf("/video: esperava 3 envios, obteve %d", len(captures))
	}
	got = captures[2]
	if got.prepared.MediaType != db.MediaTypeVideo {
		t.Errorf("/video: esperava MediaTypeVideo, obteve %q", got.prepared.MediaType)
	}
	if got.caption != "Legenda do vídeo" {
		t.Errorf("/video: esperava legenda 'Legenda do vídeo', obteve %q", got.caption)
	}

	// 4. /attach auto-detecção
	attachCases := []struct {
		name     string
		input    string
		wantType string
		wantCap  string
	}{
		{"PNG", "/attach " + pngPath, db.MediaTypeImage, ""},
		{"MP4", "/attach " + mp4Path, db.MediaTypeVideo, ""},
		{"WebP sem legenda", "/attach " + webpPath, db.MediaTypeSticker, ""},
		{"WebP com legenda", "/attach " + webpPath + " Texto no webp", db.MediaTypeImage, "Texto no webp"},
	}
	for _, tc := range attachCases {
		before := len(captures)
		cmd = m.handleInputSubmit(tc.input)
		runMediaCmd(t, m, cmd)
		if len(captures) != before+1 {
			t.Fatalf("/attach %s: esperava envio registrado", tc.name)
		}
		g := captures[len(captures)-1]
		if g.prepared.MediaType != tc.wantType {
			t.Errorf("/attach %s: esperava %q, obteve %q", tc.name, tc.wantType, g.prepared.MediaType)
		}
		if g.caption != tc.wantCap {
			t.Errorf("/attach %s: esperava legenda %q, obteve %q", tc.name, tc.wantCap, g.caption)
		}
	}

	// 5. /clip Legenda clip
	mem := clipboard.NewMemoryProvider("")
	mem.SetImage(pngBytes, "image/png")
	m.SetClipboard(mem)

	before := len(captures)
	cmd = m.handleInputSubmit("/clip Legenda clip")
	runMediaCmd(t, m, cmd)
	if len(captures) != before+1 {
		t.Fatalf("/clip: esperava envio registrado")
	}
	got = captures[len(captures)-1]
	if got.prepared.MediaType != db.MediaTypeImage {
		t.Errorf("/clip: esperava MediaTypeImage, obteve %q", got.prepared.MediaType)
	}
	if got.caption != "Legenda clip" {
		t.Errorf("/clip: esperava legenda 'Legenda clip', obteve %q", got.caption)
	}

	// 6. Caminho com espaços entre aspas
	before = len(captures)
	cmd = m.handleInputSubmit(fmt.Sprintf(`/img "%s" Legenda`, spacedPNG))
	runMediaCmd(t, m, cmd)
	if len(captures) != before+1 {
		t.Fatalf("caminho entre aspas: esperava envio registrado")
	}
	got = captures[len(captures)-1]
	if got.prepared.MediaType != db.MediaTypeImage || got.caption != "Legenda" {
		t.Errorf("caminho entre aspas: tipo=%q legenda=%q", got.prepared.MediaType, got.caption)
	}

	// 7. URI file:// com %20
	fileURI := "file://" + strings.ReplaceAll(spacedPNG, " ", "%20")
	before = len(captures)
	cmd = m.handleInputSubmit(fmt.Sprintf("/img %s URI", fileURI))
	runMediaCmd(t, m, cmd)
	if len(captures) != before+1 {
		t.Fatalf("file:// URI: esperava envio registrado")
	}
	got = captures[len(captures)-1]
	if got.prepared.MediaType != db.MediaTypeImage || got.caption != "URI" {
		t.Errorf("file:// URI: tipo=%q legenda=%q", got.prepared.MediaType, got.caption)
	}

	// 8. Rejeição amigável de legenda em /sticker
	before = len(captures)
	cmd = m.handleInputSubmit(fmt.Sprintf("/sticker %s legenda proibida", webpPath))
	if cmd != nil {
		t.Errorf("/sticker com legenda: esperava cmd nil")
	}
	if !strings.Contains(m.status, "não suportam legenda") {
		t.Errorf("/sticker com legenda: esperava status contendo 'não suportam legenda', obteve %q", m.status)
	}
	if len(captures) != before {
		t.Errorf("/sticker com legenda: não deveria ter enviado mídia")
	}
}

func TestModel_MediaSend_StickerFromChatMessage(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	pngBytes := makeTestPNG16x16(t)
	_ = makeTestWebPBytes(t, pngBytes) // garante skip limpo se não houver conversor WebP

	now := time.Now()
	recvPhoto := &db.Message{
		ID:              "recv-photo-stk",
		MediaType:       db.MediaTypeImage,
		MediaMimeType:   "image/png",
		MediaDirectPath: "/v/t62.7118-24/recv-stk.enc",
		MediaKey:        []byte{1, 2, 3, 4},
		Text:            "📷 Foto recebida",
		IsFromMe:        false,
		Timestamp:       now.Add(-2 * time.Minute),
	}
	otherMsg := &db.Message{
		ID:        "other-msg-stk",
		Text:      "Transforma essa em figurinha",
		IsFromMe:  true,
		Timestamp: now.Add(-1 * time.Minute),
	}
	chat := seedMediaChat(t, m, store, []*db.Message{recvPhoto, otherMsg})
	m.SetMediaDir(t.TempDir())

	downloadCalls := 0
	m.SetMediaDownloader(func(_ context.Context, msg *db.Message) ([]byte, error) {
		downloadCalls++
		if msg.ID != recvPhoto.ID {
			t.Errorf("downloader chamado com mensagem inesperada: %s", msg.ID)
		}
		return pngBytes, nil
	})

	var captures []capturedMediaSend
	m.SetMediaSender(newMockMediaSender(t, chat.JID, &captures))

	// /sticker r -> baixa foto recebida, converte em figurinha WebP e envia
	cmd := m.handleInputSubmit("/sticker r")
	runMediaCmd(t, m, cmd)

	if downloadCalls != 1 {
		t.Errorf("esperava downloadCalls=1, obteve %d", downloadCalls)
	}
	if len(captures) != 1 {
		t.Fatalf("esperava 1 envio via MediaSendFunc, obteve %d", len(captures))
	}
	if captures[0].prepared.MediaType != db.MediaTypeSticker {
		t.Errorf("esperava MediaTypeSticker, obteve %q", captures[0].prepared.MediaType)
	}
	if captures[0].prepared.MimeType != "image/webp" {
		t.Errorf("esperava MimeType 'image/webp', obteve %q", captures[0].prepared.MimeType)
	}

	// /sticker 99 -> erro amigável de índice inválido
	if cmd = m.handleInputSubmit("/sticker 99"); cmd != nil {
		t.Errorf("esperava cmd nil para /sticker 99")
	}
	if !strings.Contains(m.status, "Índice inválido") {
		t.Errorf("esperava status contendo 'Índice inválido', obteve %q", m.status)
	}
}

func TestModel_MediaSend_ClipboardCtrlVAndPendingBanner(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	pngBytes := makeTestPNG16x16(t)
	_ = makeTestWebPBytes(t, pngBytes) // garante skip limpo se não houver conversor WebP

	chat := seedMediaChat(t, m, store, []*db.Message{
		{
			ID:        "clip-msg-1",
			Text:      "Manda o print aí",
			IsFromMe:  false,
			Timestamp: time.Now().Add(-1 * time.Minute),
		},
	})
	m.status = "Conectado"
	m.SetMediaDir(t.TempDir())

	mem := clipboard.NewMemoryProvider("")
	mem.SetImage(pngBytes, "image/png")
	m.SetClipboard(mem)

	var captures []capturedMediaSend
	m.SetMediaSender(newMockMediaSender(t, chat.JID, &captures))

	// Ctrl+V aciona pasteClipboardCmd -> MsgClipboardImagePasted -> preenche pendingMedia e exibe banner
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
	runMediaCmd(t, m, cmd)

	if m.pendingMedia == nil {
		t.Fatalf("esperava m.pendingMedia preenchido após Ctrl+V com imagem")
	}
	if m.pendingMedia.MediaType != db.MediaTypeImage {
		t.Fatalf("esperava MediaTypeImage inicialmente, obteve %q", m.pendingMedia.MediaType)
	}
	if !strings.Contains(m.View(), "📎 Anexo") {
		t.Errorf("esperava banner '📎 Anexo' na View()")
	}

	// Ctrl+T alterna image -> sticker -> image
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if m.pendingMedia.MediaType != db.MediaTypeSticker {
		t.Fatalf("esperava MediaTypeSticker após 1º Ctrl+T, obteve %q", m.pendingMedia.MediaType)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if m.pendingMedia.MediaType != db.MediaTypeImage {
		t.Fatalf("esperava MediaTypeImage após 2º Ctrl+T, obteve %q", m.pendingMedia.MediaType)
	}

	// Volta para sticker, digita legenda e aperta Enter -> deve rejeitar mantendo pendingMedia
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlT})
	if m.pendingMedia.MediaType != db.MediaTypeSticker {
		t.Fatalf("esperava MediaTypeSticker, obteve %q", m.pendingMedia.MediaType)
	}
	m.input.SetValue("legenda inválida")
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Errorf("esperava cmd nil ao enviar sticker com legenda")
	}
	if !strings.Contains(m.status, "não suportam legenda") {
		t.Errorf("esperava status contendo 'não suportam legenda', obteve %q", m.status)
	}
	if m.pendingMedia == nil {
		t.Fatalf("esperava m.pendingMedia mantido após rejeição de legenda")
	}

	// Limpa texto e aperta Enter no modo sticker -> envia via MediaSendFunc e limpa pendingMedia
	m.input.Reset()
	m.syncInputHeight()
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	runMediaCmd(t, m, cmd)

	if m.pendingMedia != nil {
		t.Errorf("esperava m.pendingMedia limpo após envio de figurinha")
	}
	if len(captures) != 1 || captures[0].prepared.MediaType != db.MediaTypeSticker {
		t.Fatalf("esperava 1 envio de figurinha, obteve %+v", captures)
	}

	// Novo Ctrl+V -> cancelamento em 2 etapas com Esc
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
	runMediaCmd(t, m, cmd)
	if m.pendingMedia == nil {
		t.Fatalf("esperava pendingMedia preenchido antes do Esc")
	}
	m.status = "Conectado"

	// 1º Esc: limpa pendingMedia mantendo FocusInput e status Conectado
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.pendingMedia != nil {
		t.Fatalf("esperava pendingMedia nil após 1º Esc")
	}
	if m.focus != views.FocusInput {
		t.Fatalf("esperava FocusInput após 1º Esc, obteve %v", m.focus)
	}
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' após 1º Esc, obteve %q", m.status)
	}

	// 2º Esc: volta para FocusList
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.focus != views.FocusList {
		t.Fatalf("esperava FocusList após 2º Esc, obteve %v", m.focus)
	}

	// Novo Ctrl+V -> /cancel limpa pendingMedia
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlV})
	runMediaCmd(t, m, cmd)
	if m.pendingMedia == nil {
		t.Fatalf("esperava pendingMedia preenchido antes do /cancel")
	}
	if cmd = m.handleInputSubmit("/cancel"); cmd != nil {
		t.Errorf("esperava cmd nil para /cancel")
	}
	if m.pendingMedia != nil {
		t.Fatalf("esperava pendingMedia nil após /cancel")
	}
	if m.status != "Conectado" {
		t.Errorf("esperava status 'Conectado' após /cancel, obteve %q", m.status)
	}
}

func TestModel_MediaSend_InteractivePickerAndChatSwitch(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	chat1 := seedMediaChat(t, m, store, []*db.Message{
		{ID: "p-1", Text: "Oi", IsFromMe: false, Timestamp: time.Now().Add(-2 * time.Minute)},
	})
	chat2 := &db.Chat{
		JID:             "5511999990044@s.whatsapp.net",
		Name:            "Pedro Lima",
		IsGroup:         false,
		LastMessage:     "Tudo certo!",
		LastMessageTime: time.Now().Add(-1 * time.Minute),
	}
	if err := store.UpsertChat(chat2); err != nil {
		t.Fatalf("falha ao salvar chat2: %v", err)
	}
	m.chats = []*db.Chat{chat1, chat2}
	m.messages[chat2.JID] = []*db.Message{
		{ID: "p-2", ChatJID: chat2.JID, SenderName: "Pedro", Text: "Tudo certo!", IsFromMe: false, Timestamp: time.Now()},
	}

	rootDir := t.TempDir()
	subDir := filepath.Join(rootDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("falha ao criar sub/: %v", err)
	}
	fotoPath := filepath.Join(subDir, "foto.png")
	if err := os.WriteFile(fotoPath, makeTestPNG16x16(t), 0o600); err != nil {
		t.Fatalf("falha ao criar foto.png: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "video.mp4"), makeTestMP4Header(), 0o600); err != nil {
		t.Fatalf("falha ao criar video.mp4: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "doc.txt"), []byte("texto"), 0o600); err != nil {
		t.Fatalf("falha ao criar doc.txt: %v", err)
	}

	m.pickerDir = rootDir

	// Ctrl+O abre seletor em FocusPicker
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	if m.focus != views.FocusPicker {
		t.Fatalf("esperava FocusPicker após Ctrl+O, obteve %v", m.focus)
	}
	if !m.pickerActive {
		t.Fatalf("esperava m.pickerActive == true após Ctrl+O")
	}
	view := m.View()
	if !strings.Contains(view, "Anexar Mídia") {
		t.Errorf("esperava m.View() conter 'Anexar Mídia'")
	}
	if strings.Contains(view, "doc.txt") {
		t.Errorf("não esperava 'doc.txt' visível no seletor de mídia")
	}

	// Navega até sub/ e entra com Enter
	foundSub := false
	for i, e := range m.pickerEntries {
		if e.IsDir && e.Name == "sub" {
			m.pickerSelectedIdx = i
			foundSub = true
			break
		}
	}
	if !foundSub {
		t.Fatalf("pasta 'sub' não encontrada em pickerEntries: %+v", m.pickerEntries)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if filepath.Clean(m.pickerDir) != filepath.Clean(subDir) {
		t.Fatalf("esperava entrar em %s, obteve %s", subDir, m.pickerDir)
	}

	// Seleciona foto.png e aperta Enter -> fecha picker, foca input e cria pendingMedia
	foundFoto := false
	for i, e := range m.pickerEntries {
		if !e.IsDir && e.Name == "foto.png" {
			m.pickerSelectedIdx = i
			foundFoto = true
			break
		}
	}
	if !foundFoto {
		t.Fatalf("arquivo 'foto.png' não encontrado em pickerEntries: %+v", m.pickerEntries)
	}
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.pickerActive {
		t.Fatalf("esperava picker fechado após selecionar foto.png")
	}
	if m.focus != views.FocusInput {
		t.Fatalf("esperava FocusInput após selecionar foto.png, obteve %v", m.focus)
	}
	if m.pendingMedia == nil || filepath.Clean(m.pendingMedia.FilePath) != filepath.Clean(fotoPath) {
		t.Fatalf("esperava pendingMedia apontando para %s, obteve %+v", fotoPath, m.pendingMedia)
	}

	// /img sem argumentos abre picker em modo image
	_ = m.handleInputSubmit("/img")
	if !m.pickerActive || m.focus != views.FocusPicker {
		t.Fatalf("esperava picker aberto após '/img' sem argumentos")
	}
	if m.pickerMode != components.PickerModeImage {
		t.Errorf("esperava pickerMode=%q, obteve %q", components.PickerModeImage, m.pickerMode)
	}

	// Esc no picker fecha picker e retorna FocusInput
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.pickerActive {
		t.Fatalf("esperava picker fechado após Esc")
	}
	if m.focus != views.FocusInput {
		t.Fatalf("esperava FocusInput após fechar picker com Esc, obteve %v", m.focus)
	}

	// Trocar de chat via selectChat limpa pendingMedia e fecha pickerActive
	m.setPendingMedia(&PendingMedia{
		FilePath:   fotoPath,
		SourceName: "foto.png",
		MediaType:  db.MediaTypeImage,
	})
	m.pickerActive = true
	_ = m.selectChat(1, true)
	if m.pendingMedia != nil {
		t.Errorf("esperava pendingMedia nil após selectChat")
	}
	if m.pickerActive {
		t.Errorf("esperava pickerActive false após selectChat")
	}
}

func TestModel_MediaSend_TabAutocomplete(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	seedMediaChat(t, m, store, []*db.Message{
		{ID: "tab-1", Text: "Oi", IsFromMe: false, Timestamp: time.Now()},
	})

	dir := t.TempDir()
	fotoPath := filepath.Join(dir, "foto.png")
	if err := os.WriteFile(fotoPath, makeTestPNG16x16(t), 0o600); err != nil {
		t.Fatalf("falha ao criar foto.png: %v", err)
	}

	// Com prefixo "/img <dir>/fo", Tab autocompleta para foto.png e mantém FocusInput
	m.focus = views.FocusInput
	m.input.SetValue("/img " + filepath.Join(dir, "fo"))
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != views.FocusInput {
		t.Fatalf("esperava permanecer em FocusInput após autocomplete, obteve %v", m.focus)
	}
	if !strings.Contains(m.input.Value(), "foto.png") {
		t.Errorf("esperava input autocompletado com 'foto.png', obteve %q", m.input.Value())
	}

	// Com texto vazio "", Tab continua alternando foco para FocusMessages
	m.input.Reset()
	m.syncInputHeight()
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.focus != views.FocusMessages {
		t.Fatalf("esperava FocusMessages após Tab com input vazio, obteve %v", m.focus)
	}
}

func TestModel_MediaSend_WithQuotedReply(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	origMsg := &db.Message{
		ID:         "orig-quote-1",
		Text:       "Olha essa ideia!",
		SenderName: "Marina",
		IsFromMe:   false,
		Timestamp:  time.Now().Add(-1 * time.Minute),
	}
	chat := seedMediaChat(t, m, store, []*db.Message{origMsg})
	m.SetMediaDir(t.TempDir())

	var captures []capturedMediaSend
	m.SetMediaSender(newMockMediaSender(t, chat.JID, &captures))

	pngPath := filepath.Join(t.TempDir(), "resposta.png")
	if err := os.WriteFile(pngPath, makeTestPNG16x16(t), 0o600); err != nil {
		t.Fatalf("falha ao criar PNG de resposta: %v", err)
	}

	m.setReplyingTo(origMsg)
	cmd := m.handleInputSubmit(fmt.Sprintf("/img %s Respondendo com foto", pngPath))
	runMediaCmd(t, m, cmd)

	if m.replyingTo != nil {
		t.Errorf("esperava m.replyingTo limpo após envio de mídia com resposta")
	}
	if len(captures) != 1 {
		t.Fatalf("esperava 1 envio, obteve %d", len(captures))
	}
	if captures[0].replyTo == nil || captures[0].replyTo.ID != origMsg.ID {
		t.Fatalf("esperava replyTo.ID == %q, obteve %+v", origMsg.ID, captures[0].replyTo)
	}
	if captures[0].caption != "Respondendo com foto" {
		t.Errorf("esperava legenda 'Respondendo com foto', obteve %q", captures[0].caption)
	}
}

func TestModel_MediaSend_LayoutInvariant232x54(t *testing.T) {
	m, store, cleanup := setupTestModel(t)
	defer cleanup()

	origMsg := &db.Message{
		ID:         "layout-orig-1",
		Text:       "Mensagem original para testar dois banners simultâneos sem estourar o layout do terminal.",
		SenderName: "Marina Souza",
		IsFromMe:   false,
		Timestamp:  time.Now().Add(-1 * time.Minute),
	}
	seedMediaChat(t, m, store, []*db.Message{origMsg})
	m.Update(tea.WindowSizeMsg{Width: 232, Height: 54})

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "foto_layout_com_nome_bem_longo_para_truncamento.png")
	if err := os.WriteFile(pngPath, makeTestPNG16x16(t), 0o600); err != nil {
		t.Fatalf("falha ao criar PNG de layout: %v", err)
	}
	m.pickerDir = dir

	checkLayout := func(label string) {
		t.Helper()
		view := m.View()
		lines := strings.Split(view, "\n")
		if len(lines) != 53 {
			t.Errorf("%s: esperado 53 linhas, obteve %d", label, len(lines))
		}
		if w := lipgloss.Width(view); w != 231 {
			t.Errorf("%s: esperado largura 231, obteve %d", label, w)
		}
		for i, line := range lines {
			if lw := lipgloss.Width(line); lw > 231 {
				t.Errorf("%s: linha %d excede 231 colunas (%d)", label, i, lw)
			}
		}
	}

	// a) Seletor FocusPicker aberto
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlO})
	if !m.pickerActive || m.focus != views.FocusPicker {
		t.Fatalf("esperava FocusPicker aberto no cenário (a)")
	}
	checkLayout("a) FocusPicker aberto")

	// Fecha picker para os próximos cenários
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// b) pendingMedia ativo + input multilinha (3 linhas)
	m.setPendingMedia(&PendingMedia{
		FilePath:   pngPath,
		SourceName: filepath.Base(pngPath),
		FileSize:   4096,
		MediaType:  db.MediaTypeImage,
	})
	m.input.Reset()
	_, _ = m.Update(tea.KeyMsg{
		Type:  tea.KeyRunes,
		Runes: []rune("linha 1\nlinha 2\nlinha 3"),
		Paste: true,
	})
	if got := m.input.Height(); got != 3 {
		t.Errorf("cenário (b): esperava input height=3, obteve %d", got)
	}
	checkLayout("b) pendingMedia + input 3 linhas")

	// c) replyingTo + pendingMedia ativos simultaneamente + input multilinha (3 linhas)
	m.setReplyingTo(origMsg)
	if m.replyingTo == nil || m.pendingMedia == nil {
		t.Fatalf("cenário (c): esperava replyingTo e pendingMedia ativos simultaneamente")
	}
	if got := m.input.Height(); got != 3 {
		t.Errorf("cenário (c): esperava input height=3, obteve %d", got)
	}
	checkLayout("c) replyingTo + pendingMedia + input 3 linhas")
}
