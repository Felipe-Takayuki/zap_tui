package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"zap_tui/internal/clipboard"
	"zap_tui/internal/db"
	"zap_tui/internal/media"
	"zap_tui/internal/ui/components"
	"zap_tui/internal/ui/views"
	"zap_tui/internal/whatsapp"

	tea "github.com/charmbracelet/bubbletea"
	"go.mau.fi/whatsmeow/types"
)

// MsgClipboardImagePasted transporta imagem binária lida da área de transferência via Ctrl+V.
type MsgClipboardImagePasted struct {
	Data     []byte
	MimeType string
}

// PendingMedia representa uma mídia selecionada/colada aguardando confirmação ou legenda opcional.
type PendingMedia struct {
	FilePath   string
	Data       []byte
	SourceName string
	FileSize   uint64
	MediaType  string // db.MediaTypeImage, db.MediaTypeSticker, db.MediaTypeVideo
	AsGIF      bool
	FromClip   bool
}

// MediaSendFunc abstrai o upload e envio de uma mídia preparada (injetável para testes offline).
type MediaSendFunc func(ctx context.Context, to types.JID, prepared *media.PreparedMedia, caption string, replyTo *db.Message) (*db.Message, error)

// SetMediaSender permite injetar uma função customizada de envio de mídia (ex.: em testes).
func (m *Model) SetMediaSender(fn MediaSendFunc) {
	m.mediaSender = fn
}

func (m *Model) effectiveMediaSender() MediaSendFunc {
	if m.mediaSender != nil {
		return m.mediaSender
	}
	if m.client == nil {
		return nil
	}
	client := m.client
	cache := m.mediaCache
	return func(ctx context.Context, to types.JID, prepared *media.PreparedMedia, caption string, replyTo *db.Message) (*db.Message, error) {
		return client.SendMedia(ctx, whatsapp.MediaSendRequest{
			To:       to,
			Prepared: prepared,
			Caption:  caption,
			ReplyTo:  replyTo,
		}, cache)
	}
}

func (m *Model) pendingMediaBannerText() string {
	if m.pendingMedia == nil {
		return ""
	}
	label := mediaTypeDisplayLabel(m.pendingMedia.MediaType, m.pendingMedia.AsGIF)
	name := m.pendingMedia.SourceName
	if name == "" && m.pendingMedia.FilePath != "" {
		name = filepath.Base(m.pendingMedia.FilePath)
	}
	if name == "" {
		name = "midia"
	}
	name = clipboardPreview(name, 28)

	sizePart := ""
	if m.pendingMedia.FileSize > 0 {
		sizePart = " (" + formatPendingSize(m.pendingMedia.FileSize) + ")"
	}

	if m.pendingMedia.MediaType == db.MediaTypeSticker {
		return fmt.Sprintf("📎 Anexo [%s]: %s%s  [Enter enviar • Ctrl+T tipo • Esc cancelar]", label, name, sizePart)
	}
	return fmt.Sprintf("📎 Anexo [%s]: %s%s  [Enter enviar/legenda • Ctrl+T tipo • Esc cancelar]", label, name, sizePart)
}

func (m *Model) bannersText() string {
	reply := m.replyBannerText()
	pending := m.pendingMediaBannerText()
	switch {
	case reply != "" && pending != "":
		return reply + "\n" + pending
	case reply != "":
		return reply
	default:
		return pending
	}
}

func (m *Model) activeBannerCount() int {
	count := 0
	if m.replyingTo != nil {
		count++
	}
	if m.pendingMedia != nil {
		count++
	}
	return count
}

func (m *Model) setPendingMedia(pm *PendingMedia) {
	m.pendingMedia = pm
	m.syncInputHeight()
	m.refreshViewport()
}

func (m *Model) clearPendingMedia() {
	m.pendingMedia = nil
	if strings.HasPrefix(m.status, "📎 ") || strings.HasPrefix(m.status, "📂 ") || strings.HasPrefix(m.status, "Erro ao enviar:") {
		m.status = "Conectado"
	}
	m.syncInputHeight()
	m.refreshViewport()
}

func (m *Model) cyclePendingMediaType() {
	if m.pendingMedia == nil {
		return
	}
	ext := strings.ToLower(filepath.Ext(m.pendingMedia.SourceName))
	if ext == "" && m.pendingMedia.FilePath != "" {
		ext = strings.ToLower(filepath.Ext(m.pendingMedia.FilePath))
	}

	isVideoOrGIFSource := false
	switch ext {
	case ".mp4", ".m4v", ".mov", ".webm", ".mkv", ".3gp", ".avi", ".gif":
		isVideoOrGIFSource = true
	}

	if isVideoOrGIFSource {
		switch {
		case m.pendingMedia.MediaType == db.MediaTypeVideo && !m.pendingMedia.AsGIF:
			m.pendingMedia.AsGIF = true
		case m.pendingMedia.MediaType == db.MediaTypeVideo && m.pendingMedia.AsGIF:
			m.pendingMedia.MediaType = db.MediaTypeSticker
			m.pendingMedia.AsGIF = false
		default:
			m.pendingMedia.MediaType = db.MediaTypeVideo
			m.pendingMedia.AsGIF = false
		}
	} else {
		if m.pendingMedia.MediaType == db.MediaTypeSticker {
			m.pendingMedia.MediaType = db.MediaTypeImage
			m.pendingMedia.AsGIF = false
		} else {
			m.pendingMedia.MediaType = db.MediaTypeSticker
			m.pendingMedia.AsGIF = false
		}
	}

	m.syncInputHeight()
	m.refreshViewport()
}

func mediaTypeDisplayLabel(mediaType string, asGIF bool) string {
	switch mediaType {
	case db.MediaTypeImage:
		return "📷 Foto"
	case db.MediaTypeSticker:
		return "🏷️ Figurinha"
	case db.MediaTypeVideo:
		if asGIF {
			return "🎞️ GIF"
		}
		return "🎥 Vídeo"
	default:
		return "📎 Mídia"
	}
}

func formatPendingSize(size uint64) string {
	switch {
	case size >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	case size >= 1024:
		return fmt.Sprintf("%d KB", (size+512)/1024)
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func (m *Model) openMediaPicker(mode string) tea.Cmd {
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para anexar mídia"
		return nil
	}
	if mode == "" {
		mode = components.PickerModeAuto
	}
	if m.pickerDir == "" {
		m.pickerDir = components.DefaultPickerStartDir()
	}

	entries, err := components.ListPickerEntries(m.pickerDir, mode, m.pickerShowHidden)
	if err != nil {
		// Fallback para diretório padrão se o anterior foi removido
		m.pickerDir = components.DefaultPickerStartDir()
		entries, err = components.ListPickerEntries(m.pickerDir, mode, m.pickerShowHidden)
		if err != nil {
			m.status = fmt.Sprintf("Erro ao abrir seletor de arquivos: %v", err)
			return nil
		}
	}

	m.pickerActive = true
	m.pickerMode = mode
	m.pickerEntries = entries
	m.pickerSelectedIdx = 0
	m.focus = views.FocusPicker
	m.input.Blur()
	m.refreshViewport()
	return nil
}

func (m *Model) reloadPickerEntries() {
	entries, err := components.ListPickerEntries(m.pickerDir, m.pickerMode, m.pickerShowHidden)
	if err != nil {
		m.status = fmt.Sprintf("Erro ao ler pasta %s: %v", m.pickerDir, err)
		return
	}
	m.pickerEntries = entries
	if m.pickerSelectedIdx >= len(entries) {
		m.pickerSelectedIdx = len(entries) - 1
	}
	if m.pickerSelectedIdx < 0 {
		m.pickerSelectedIdx = 0
	}
	m.refreshViewport()
}

func (m *Model) closeMediaPicker() tea.Cmd {
	m.pickerActive = false
	m.focus = views.FocusInput
	focusCmd := m.input.Focus()
	m.refreshViewport()
	return focusCmd
}

func (m *Model) handlePickerKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "q":
		return m.closeMediaPicker()

	case "up", "k":
		if m.pickerSelectedIdx > 0 {
			m.pickerSelectedIdx--
			m.refreshViewport()
		}
		return nil

	case "down", "j":
		if m.pickerSelectedIdx < len(m.pickerEntries)-1 {
			m.pickerSelectedIdx++
			m.refreshViewport()
		}
		return nil

	case "pgup", "ctrl+u":
		step := m.vp.Height - 4
		if step < 1 {
			step = 1
		}
		m.pickerSelectedIdx -= step
		if m.pickerSelectedIdx < 0 {
			m.pickerSelectedIdx = 0
		}
		m.refreshViewport()
		return nil

	case "pgdown", "ctrl+d":
		step := m.vp.Height - 4
		if step < 1 {
			step = 1
		}
		m.pickerSelectedIdx += step
		if m.pickerSelectedIdx >= len(m.pickerEntries) {
			m.pickerSelectedIdx = len(m.pickerEntries) - 1
		}
		if m.pickerSelectedIdx < 0 {
			m.pickerSelectedIdx = 0
		}
		m.refreshViewport()
		return nil

	case "home", "g":
		m.pickerSelectedIdx = 0
		m.refreshViewport()
		return nil

	case "end", "G":
		if len(m.pickerEntries) > 0 {
			m.pickerSelectedIdx = len(m.pickerEntries) - 1
			m.refreshViewport()
		}
		return nil

	case "backspace", "left", "h":
		parent := filepath.Dir(m.pickerDir)
		if parent != "" && parent != m.pickerDir {
			m.pickerDir = parent
			m.pickerSelectedIdx = 0
			m.reloadPickerEntries()
		}
		return nil

	case "t", "ctrl+t":
		m.pickerMode = components.NextPickerMode(m.pickerMode)
		m.pickerSelectedIdx = 0
		m.reloadPickerEntries()
		return nil

	case ".":
		m.pickerShowHidden = !m.pickerShowHidden
		m.pickerSelectedIdx = 0
		m.reloadPickerEntries()
		return nil

	case "right", "l":
		if len(m.pickerEntries) > 0 && m.pickerSelectedIdx >= 0 && m.pickerSelectedIdx < len(m.pickerEntries) {
			entry := m.pickerEntries[m.pickerSelectedIdx]
			if entry.IsDir {
				m.pickerDir = entry.Path
				m.pickerSelectedIdx = 0
				m.reloadPickerEntries()
			}
		}
		return nil

	case "enter":
		if len(m.pickerEntries) == 0 || m.pickerSelectedIdx < 0 || m.pickerSelectedIdx >= len(m.pickerEntries) {
			return nil
		}
		entry := m.pickerEntries[m.pickerSelectedIdx]
		if entry.IsDir {
			m.pickerDir = entry.Path
			m.pickerSelectedIdx = 0
			m.reloadPickerEntries()
			return nil
		}

		mediaType, asGIF := resolvePickerSelectionType(entry.Path, m.pickerMode)
		m.pickerActive = false
		m.focus = views.FocusInput
		focusCmd := m.input.Focus()
		m.setPendingMedia(&PendingMedia{
			FilePath:   entry.Path,
			SourceName: entry.Name,
			FileSize:   uint64(entry.Size),
			MediaType:  mediaType,
			AsGIF:      asGIF,
		})
		return focusCmd
	}
	return nil
}

func resolvePickerSelectionType(path, pickerMode string) (mediaType string, asGIF bool) {
	switch pickerMode {
	case components.PickerModeImage:
		return db.MediaTypeImage, false
	case components.PickerModeSticker:
		return db.MediaTypeSticker, false
	case components.PickerModeVideo:
		if strings.EqualFold(filepath.Ext(path), ".gif") {
			return db.MediaTypeVideo, true
		}
		return db.MediaTypeVideo, false
	case components.PickerModeGIF:
		return db.MediaTypeVideo, true
	default:
		mt, gifFlag, ok := media.ClassifyMediaPath(path)
		if ok {
			return mt, gifFlag
		}
		return db.MediaTypeImage, false
	}
}

func (m *Model) handleSendMediaCommand(inputVal string, forcedMode string) tea.Cmd {
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para enviar mídia"
		return nil
	}

	rawArgs := extractSlashCommandArgs(inputVal)

	// Sem argumentos: abre o seletor interativo no modo correspondente
	if strings.TrimSpace(rawArgs) == "" {
		return m.openMediaPicker(forcedMode)
	}

	filePath, caption, err := media.ParseMediaCommandArgs(rawArgs)
	if err != nil {
		m.status = fmt.Sprintf("Erro nos argumentos: %v", err)
		return nil
	}
	if filePath == "" {
		return m.openMediaPicker(forcedMode)
	}

	// Caso especial: clipboard (--clip / clip)
	if filePath == "--clip" {
		targetType := db.MediaTypeImage
		if forcedMode == components.PickerModeSticker {
			targetType = db.MediaTypeSticker
			if caption != "" {
				m.status = "Figurinhas não suportam legenda — use /sticker --clip sem texto"
				return nil
			}
		} else if forcedMode == components.PickerModeVideo || forcedMode == components.PickerModeGIF {
			m.status = "Área de transferência suporta apenas imagens e figurinhas (use /img --clip ou /sticker --clip)"
			return nil
		}
		return m.sendClipboardMediaCmd(targetType, caption)
	}

	// Caso especial: /sticker [N|r] convertendo mídia da conversa ativa quando não for arquivo local
	if forcedMode == components.PickerModeSticker {
		if _, statErr := os.Stat(filePath); statErr != nil {
			if caption == "" {
				tokLower := strings.ToLower(strings.TrimSpace(rawArgs))
				if tokLower == "r" || tokLower == "recv" || tokLower == "recebida" {
					return m.handleStickerFromChatMessage(tokLower)
				}
				if n, convErr := strconv.Atoi(tokLower); convErr == nil && n >= 1 {
					return m.handleStickerFromChatMessage(tokLower)
				}
			}
		}
		if caption != "" {
			m.status = "Figurinhas não suportam legenda — use /sticker <caminho> (ou /img <caminho> <legenda>)"
			return nil
		}
	}

	targetType := ""
	asGIF := false
	switch forcedMode {
	case components.PickerModeImage:
		targetType = db.MediaTypeImage
	case components.PickerModeSticker:
		targetType = db.MediaTypeSticker
	case components.PickerModeVideo:
		targetType = db.MediaTypeVideo
		asGIF = strings.EqualFold(filepath.Ext(filePath), ".gif")
	case components.PickerModeGIF:
		targetType = db.MediaTypeVideo
		asGIF = true
	default:
		// Auto (/attach, /send, /enviar, /anexar)
		mt, gifFlag, supported := media.ClassifyMediaPath(filePath)
		if supported {
			targetType = mt
			asGIF = gifFlag
			// Se for .webp mas o usuário passou legenda explicitamente, envia como imagem para preservar a legenda
			if targetType == db.MediaTypeSticker && caption != "" {
				targetType = db.MediaTypeImage
			}
		}
	}

	return m.sendMediaFromPathCmd(filePath, targetType, asGIF, caption)
}

func (m *Model) handleClipCommand(inputVal string) tea.Cmd {
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para enviar imagem da área de transferência"
		return nil
	}
	caption := strings.TrimSpace(extractSlashCommandArgs(inputVal))
	return m.sendClipboardMediaCmd(db.MediaTypeImage, caption)
}

func (m *Model) handleStickerFromChatMessage(selector string) tea.Cmd {
	msgs := m.messages[m.activeChat.JID]
	if len(msgs) == 0 {
		m.status = "Nenhuma mensagem carregada nesta conversa"
		return nil
	}

	var target *db.Message
	switch selector {
	case "r", "recv", "recebida":
		for i := len(msgs) - 1; i >= 0; i-- {
			if !msgs[i].IsFromMe && msgs[i].HasMedia() {
				target = msgs[i]
				break
			}
		}
		if target == nil {
			m.status = "Nenhuma mídia recebida carregada nesta conversa para converter em figurinha"
			return nil
		}
	default:
		n, err := strconv.Atoi(selector)
		if err != nil || n < 1 || n > len(msgs) {
			m.status = fmt.Sprintf("Índice inválido: #%s (apenas %d mensagens carregadas)", selector, len(msgs))
			return nil
		}
		target = msgs[len(msgs)-n]
		if !target.HasMedia() {
			m.status = fmt.Sprintf("Mensagem #%d não contém imagem, figurinha ou vídeo", n)
			return nil
		}
	}

	targetJID, err := types.ParseJID(m.activeChat.JID)
	if err != nil {
		m.status = "JID do chat atual inválido"
		return nil
	}
	sender := m.effectiveMediaSender()
	if sender == nil {
		m.status = "Cliente WhatsApp indisponível para enviar figurinha"
		return nil
	}

	cache := m.mediaCache
	if cache == nil {
		cache = media.NewCache("")
		m.mediaCache = cache
	}
	downloader := m.mediaDownloader
	if downloader == nil && m.client != nil {
		downloader = m.client.DownloadMessageMedia
	}

	msgCopy := *target
	replyTarget := m.replyingTo
	if replyTarget != nil {
		m.clearReply()
	}
	m.status = "⏳ Convertendo mídia da conversa em figurinha..."

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		var rawBytes []byte
		sourceName := "midia" + media.ExtensionForMedia(msgCopy.MediaMimeType, msgCopy.MediaType, nil)

		if cachedPath, ok := cache.ResolveCachedPath(&msgCopy); ok {
			data, readErr := os.ReadFile(cachedPath)
			if readErr != nil {
				return MsgSendResult{Err: fmt.Errorf("falha ao ler mídia em cache: %w", readErr)}
			}
			rawBytes = data
			sourceName = filepath.Base(cachedPath)
		} else {
			if !msgCopy.CanDownloadMedia() {
				return MsgSendResult{Err: fmt.Errorf("metadados de mídia indisponíveis para baixar a mensagem")}
			}
			if downloader == nil {
				return MsgSendResult{Err: fmt.Errorf("downloader de mídia indisponível")}
			}
			data, dlErr := downloader(ctx, &msgCopy)
			if dlErr != nil {
				return MsgSendResult{Err: fmt.Errorf("falha ao baixar mídia da conversa: %w", dlErr)}
			}
			rawBytes = data
			sourceName = "midia" + media.ExtensionForMedia(msgCopy.MediaMimeType, msgCopy.MediaType, data)
		}

		prepared, prepErr := media.PrepareMediaBytesForSend(ctx, rawBytes, sourceName, db.MediaTypeSticker, false)
		if prepErr != nil {
			return MsgSendResult{Err: prepErr}
		}

		sentMsg, sendErr := sender(ctx, targetJID, prepared, "", replyTarget)
		if sendErr != nil {
			return MsgSendResult{Err: sendErr}
		}
		if sentMsg != nil && sentMsg.MediaLocalPath == "" && cache != nil {
			if savedPath, saveErr := cache.Save(sentMsg, prepared.Data); saveErr == nil {
				sentMsg.MediaLocalPath = savedPath
			}
		}
		return MsgSendResult{Message: sentMsg}
	}
}

func (m *Model) sendPendingMedia(caption string) tea.Cmd {
	if m.pendingMedia == nil {
		return nil
	}
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para enviar anexo"
		return nil
	}
	if m.pendingMedia.MediaType == db.MediaTypeSticker && strings.TrimSpace(caption) != "" {
		m.status = "Figurinhas não suportam legenda — pressione Enter sem texto ou Ctrl+T para enviar como Foto"
		return nil
	}

	pm := m.pendingMedia
	m.pendingMedia = nil
	m.syncInputHeight()
	m.refreshViewport()

	if len(pm.Data) > 0 {
		return m.sendMediaFromBytesCmd(pm.Data, pm.SourceName, pm.MediaType, pm.AsGIF, caption)
	}
	return m.sendMediaFromPathCmd(pm.FilePath, pm.MediaType, pm.AsGIF, caption)
}

func (m *Model) sendMediaFromPathCmd(filePath, targetType string, asGIF bool, caption string) tea.Cmd {
	targetJID, err := types.ParseJID(m.activeChat.JID)
	if err != nil {
		m.status = "JID do chat atual inválido"
		return nil
	}
	sender := m.effectiveMediaSender()
	if sender == nil {
		m.status = "Cliente WhatsApp indisponível para enviar mídia"
		return nil
	}

	cache := m.mediaCache
	if cache == nil {
		cache = media.NewCache("")
		m.mediaCache = cache
	}

	replyTarget := m.replyingTo
	if replyTarget != nil {
		m.clearReply()
	}

	baseName := filepath.Base(filePath)
	m.status = fmt.Sprintf("⏳ Enviando %s (%s)...", mediaSendingVerbLabel(targetType, asGIF), clipboardPreview(baseName, 24))

	return func() tea.Msg {
		timeout := 90 * time.Second
		if targetType == db.MediaTypeVideo || strings.EqualFold(filepath.Ext(filePath), ".mp4") || strings.EqualFold(filepath.Ext(filePath), ".mov") {
			timeout = 4 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		prepared, prepErr := media.PrepareMediaForSend(ctx, filePath, targetType, asGIF)
		if prepErr != nil {
			return MsgSendResult{Err: prepErr}
		}

		sentMsg, sendErr := sender(ctx, targetJID, prepared, caption, replyTarget)
		if sendErr != nil {
			return MsgSendResult{Err: sendErr}
		}
		if sentMsg != nil && sentMsg.MediaLocalPath == "" && cache != nil {
			if savedPath, saveErr := cache.Save(sentMsg, prepared.Data); saveErr == nil {
				sentMsg.MediaLocalPath = savedPath
			}
		}
		return MsgSendResult{Message: sentMsg}
	}
}

func (m *Model) sendMediaFromBytesCmd(data []byte, sourceName, targetType string, asGIF bool, caption string) tea.Cmd {
	targetJID, err := types.ParseJID(m.activeChat.JID)
	if err != nil {
		m.status = "JID do chat atual inválido"
		return nil
	}
	sender := m.effectiveMediaSender()
	if sender == nil {
		m.status = "Cliente WhatsApp indisponível para enviar mídia"
		return nil
	}

	cache := m.mediaCache
	if cache == nil {
		cache = media.NewCache("")
		m.mediaCache = cache
	}

	replyTarget := m.replyingTo
	if replyTarget != nil {
		m.clearReply()
	}

	m.status = fmt.Sprintf("⏳ Enviando %s (%s)...", mediaSendingVerbLabel(targetType, asGIF), clipboardPreview(sourceName, 24))
	payloadCopy := append([]byte(nil), data...)

	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		prepared, prepErr := media.PrepareMediaBytesForSend(ctx, payloadCopy, sourceName, targetType, asGIF)
		if prepErr != nil {
			return MsgSendResult{Err: prepErr}
		}

		sentMsg, sendErr := sender(ctx, targetJID, prepared, caption, replyTarget)
		if sendErr != nil {
			return MsgSendResult{Err: sendErr}
		}
		if sentMsg != nil && sentMsg.MediaLocalPath == "" && cache != nil {
			if savedPath, saveErr := cache.Save(sentMsg, prepared.Data); saveErr == nil {
				sentMsg.MediaLocalPath = savedPath
			}
		}
		return MsgSendResult{Message: sentMsg}
	}
}

func (m *Model) sendClipboardMediaCmd(targetType, caption string) tea.Cmd {
	targetJID, err := types.ParseJID(m.activeChat.JID)
	if err != nil {
		m.status = "JID do chat atual inválido"
		return nil
	}
	sender := m.effectiveMediaSender()
	if sender == nil {
		m.status = "Cliente WhatsApp indisponível para enviar mídia"
		return nil
	}
	imgProvider, ok := m.clipboard.(clipboard.ImageProvider)
	if !ok || imgProvider == nil {
		m.status = "Leitura de imagens da área de transferência indisponível"
		return nil
	}

	cache := m.mediaCache
	if cache == nil {
		cache = media.NewCache("")
		m.mediaCache = cache
	}

	replyTarget := m.replyingTo
	if replyTarget != nil {
		m.clearReply()
	}

	m.status = fmt.Sprintf("⏳ Lendo e enviando %s da área de transferência...", mediaSendingVerbLabel(targetType, false))

	return func() tea.Msg {
		data, mimeType, clipErr := imgProvider.ReadImage()
		if clipErr != nil {
			return MsgSendResult{Err: clipErr}
		}
		if len(data) == 0 {
			return MsgSendResult{Err: clipboard.ErrNoClipboardImage}
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()

		sourceName := "clipboard" + media.ExtensionForMedia(mimeType, targetType, data)
		prepared, prepErr := media.PrepareMediaBytesForSend(ctx, data, sourceName, targetType, false)
		if prepErr != nil {
			return MsgSendResult{Err: prepErr}
		}

		sentMsg, sendErr := sender(ctx, targetJID, prepared, caption, replyTarget)
		if sendErr != nil {
			return MsgSendResult{Err: sendErr}
		}
		if sentMsg != nil && sentMsg.MediaLocalPath == "" && cache != nil {
			if savedPath, saveErr := cache.Save(sentMsg, prepared.Data); saveErr == nil {
				sentMsg.MediaLocalPath = savedPath
			}
		}
		return MsgSendResult{Message: sentMsg}
	}
}

func mediaSendingVerbLabel(mediaType string, asGIF bool) string {
	switch mediaType {
	case db.MediaTypeImage:
		return "foto"
	case db.MediaTypeSticker:
		return "figurinha"
	case db.MediaTypeVideo:
		if asGIF {
			return "GIF"
		}
		return "vídeo"
	default:
		return "mídia"
	}
}

func extractSlashCommandArgs(inputVal string) string {
	trimmed := strings.TrimSpace(inputVal)
	idx := strings.IndexAny(trimmed, " \t\n\r")
	if idx < 0 {
		return ""
	}
	return strings.TrimLeft(trimmed[idx:], " \t")
}

func matchSlashCommand(inputVal string, aliases ...string) bool {
	trimmed := strings.TrimSpace(inputVal)
	if trimmed == "" {
		return false
	}
	cmd := trimmed
	if idx := strings.IndexAny(trimmed, " \t\n\r"); idx >= 0 {
		cmd = trimmed[:idx]
	}
	cmdLower := strings.ToLower(cmd)
	for _, alias := range aliases {
		if cmdLower == alias {
			return true
		}
	}
	return false
}
