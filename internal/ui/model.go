package ui

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"zap_tui/internal/clipboard"
	"zap_tui/internal/db"
	"zap_tui/internal/media"
	"zap_tui/internal/ui/components"
	"zap_tui/internal/ui/styles"
	"zap_tui/internal/ui/views"
	"zap_tui/internal/whatsapp"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"go.mau.fi/whatsmeow/types"
)

const (
	initialMessageLimit = 35
	themeWatchInterval  = 2 * time.Second
)

// ScreenState define a tela atual sendo renderizada
type ScreenState int

const (
	StateLogin ScreenState = iota
	StateChat
)

// MsgSendResult indica o resultado assíncrono do envio de mensagem
type MsgSendResult struct {
	Message *db.Message
	Err     error
}

// MsgLoadedMessages transporta mensagens lidas do SQLite em segundo plano
type MsgLoadedMessages struct {
	ChatJID       string
	Messages      []*db.Message
	RequestedMore bool
}

// MsgHistorySyncRequested indica o resultado do pedido de histórico anterior ao celular
type MsgHistorySyncRequested struct {
	ChatJID string
	Err     error
}

// MsgClipboardPasted transporta texto lido da área de transferência
type MsgClipboardPasted struct {
	Text      string
	ForSearch bool
	Err       error
}

// MsgClipboardCopied transporta o resultado da cópia para a área de transferência
type MsgClipboardCopied struct {
	Preview string
	Label   string
	Err     error
}

// MsgReconnectResult indica o resultado assíncrono de uma tentativa manual de reconexão
type MsgReconnectResult struct {
	Err error
}

// MsgMediaOpened transporta o resultado assíncrono do download e abertura de uma mídia
type MsgMediaOpened struct {
	MessageID  string
	ChatJID    string
	LocalPath  string
	Thumbnail  []byte
	ViewerName string
	FromCache  bool
	Err        error
}

// MsgThemeWatchTick dispara a checagem periódica de alteração no tema do sistema
type MsgThemeWatchTick struct{}

// MsgSystemThemeChanged transporta uma nova paleta detectada automaticamente no sistema
type MsgSystemThemeChanged struct {
	Palette     styles.Palette
	Fingerprint string
}

// Model é o modelo raiz do Bubble Tea
type Model struct {
	state   ScreenState
	focus   views.FocusArea
	status  string
	qrAscii string

	userName string
	userJID  string

	chats           []*db.Chat
	contacts        []*db.Contact
	activeTab       int // 0: Contatos (1 a 1), 1: Grupos, 2: Todos, 3: Arquivados
	selectedChatIdx        int
	activeChat             *db.Chat
	messages               map[string][]*db.Message
	renderedCache          map[string]string
	historyRequestInFlight map[string]bool
	selectedMsgIdx         int
	replyingTo             *db.Message

	searchInput   textinput.Model
	searchActive  bool
	searchResults []*db.Chat
	preSearchChat *db.Chat

	vp    viewport.Model
	input textarea.Model

	width  int
	height int

	clipboard         clipboard.Provider
	mediaCache        *media.Cache
	mediaOpener       media.Opener
	mediaDownloader   func(context.Context, *db.Message) ([]byte, error)
	mediaSender       MediaSendFunc
	mediaDownloading  map[string]bool
	pendingMedia      *PendingMedia
	pickerActive      bool
	pickerDir         string
	pickerMode        string
	pickerShowHidden  bool
	pickerEntries     []components.PickerEntry
	pickerSelectedIdx int
	themeMode         string
	themeFingerprint  string
	themeWatchEnabled bool
	client            *whatsapp.Client
	store             *db.Store
	reconnecting      bool
	reconnectFn       func(context.Context) error
}

// SetClipboard permite injetar um Provider de área de transferência (ex.: em testes)
func (m *Model) SetClipboard(p clipboard.Provider) {
	m.clipboard = p
}

// SetMediaDir configura o diretório de cache local de mídias
func (m *Model) SetMediaDir(dir string) {
	m.mediaCache = media.NewCache(dir)
}

// SetMediaOpener permite injetar um Opener de mídia (ex.: em testes)
func (m *Model) SetMediaOpener(o media.Opener) {
	m.mediaOpener = o
}

// SetMediaDownloader permite injetar a função de download de mídia (ex.: em testes)
func (m *Model) SetMediaDownloader(fn func(context.Context, *db.Message) ([]byte, error)) {
	m.mediaDownloader = fn
}

// SetThemeMode resolve e aplica o tema configurado ("system", "whatsapp", "whatsapp-light" ou tema Omarchy).
func (m *Model) SetThemeMode(mode string) error {
	normalized := strings.ToLower(strings.TrimSpace(mode))
	if normalized == "" || normalized == "auto" || normalized == "sistema" {
		normalized = "system"
	}
	p, err := styles.ResolveTheme(normalized)
	if err != nil {
		return err
	}
	m.themeMode = normalized
	m.applyPalette(p)
	if m.themeMode == "system" {
		m.themeFingerprint = styles.SystemThemeFingerprint()
		m.themeWatchEnabled = true
	} else {
		m.themeFingerprint = ""
		m.themeWatchEnabled = false
	}
	return nil
}

func (m *Model) applyPalette(p styles.Palette) {
	styles.ApplyPalette(p)
	m.syncInputStyles()
	clear(m.renderedCache)
	media.ClearThumbnailCache("")
	m.refreshViewport()
}

func (m *Model) syncInputStyles() {
	m.input.FocusedStyle.Text = lipgloss.NewStyle().Foreground(styles.ColorTextPrimary)
	m.input.BlurredStyle.Text = lipgloss.NewStyle().Foreground(styles.ColorTextPrimary)
	m.input.FocusedStyle.Placeholder = lipgloss.NewStyle().Foreground(styles.ColorTextMuted)
	m.input.BlurredStyle.Placeholder = lipgloss.NewStyle().Foreground(styles.ColorTextMuted)
	m.input.FocusedStyle.Prompt = lipgloss.NewStyle().Foreground(styles.ColorWhatsAppGreen)
	m.input.BlurredStyle.Prompt = lipgloss.NewStyle().Foreground(styles.ColorTextMuted)

	m.searchInput.TextStyle = lipgloss.NewStyle().Foreground(styles.ColorTextPrimary)
	m.searchInput.PlaceholderStyle = lipgloss.NewStyle().Foreground(styles.ColorTextMuted)
	m.searchInput.PromptStyle = lipgloss.NewStyle().Foreground(styles.ColorWhatsAppGreen)
}

func (m *Model) scheduleThemeWatchCmd() tea.Cmd {
	return tea.Tick(themeWatchInterval, func(time.Time) tea.Msg {
		return MsgThemeWatchTick{}
	})
}

func checkSystemThemeCmd(lastFingerprint string) tea.Cmd {
	return func() tea.Msg {
		fp := styles.SystemThemeFingerprint()
		if fp == "" || fp == lastFingerprint {
			return nil
		}
		return MsgSystemThemeChanged{
			Palette:     styles.DetectSystemTheme(),
			Fingerprint: fp,
		}
	}
}

// NewModel inicializa o modelo da interface
func NewModel(client *whatsapp.Client, store *db.Store) *Model {
	ta := textarea.New()
	ta.Placeholder = "Digite uma mensagem, Ctrl+V colar, Ctrl+F buscar, ou /help..."
	ta.CharLimit = 4096
	ta.ShowLineNumbers = false
	ta.EndOfBufferCharacter = ' '
	ta.MaxHeight = 0
	ta.MaxWidth = 0
	ta.SetPromptFunc(3, func(lineIdx int) string {
		if lineIdx == 0 {
			return "💬 "
		}
		return "   "
	})
	ta.FocusedStyle.CursorLine = lipgloss.NewStyle()
	ta.BlurredStyle.CursorLine = lipgloss.NewStyle()
	ta.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("alt+enter", "ctrl+j"))
	ta.KeyMap.CharacterForward = key.NewBinding(key.WithKeys("right"))
	ta.KeyMap.Paste.SetEnabled(false)
	ta.SetHeight(1)
	ta.SetWidth(54)
	ta.Focus()

	si := textinput.New()
	si.Placeholder = "Pesquisar contato..."
	si.CharLimit = 128
	si.Prompt = "🔍 "

	vp := viewport.New(60, 20)

	initialState := StateChat
	status := "Verificando sessão..."
	if !client.HasSavedSession() {
		initialState = StateLogin
		status = "Aguardando geração do QR Code..."
	}

	var reconnectFn func(context.Context) error
	var mediaDownloader func(context.Context, *db.Message) ([]byte, error)
	if client != nil {
		reconnectFn = client.Reconnect
		mediaDownloader = client.DownloadMessageMedia
	}

	m := &Model{
		state:                  initialState,
		focus:                  views.FocusInput,
		status:                 status,
		messages:               make(map[string][]*db.Message),
		renderedCache:          make(map[string]string),
		historyRequestInFlight: make(map[string]bool),
		searchInput:            si,
		vp:                     vp,
		input:                  ta,
		clipboard:              clipboard.NewSystemProvider(),
		mediaCache:             media.NewCache(""),
		mediaOpener:            media.NewSystemOpener(),
		mediaDownloader:        mediaDownloader,
		mediaDownloading:       make(map[string]bool),
		themeMode:              "system",
		client:                 client,
		store:                  store,
		reconnectFn:            reconnectFn,
		width:                  80,
		height:                 24,
	}

	return m
}

// Init inicializa os comandos iniciais do Bubble Tea
func (m *Model) Init() tea.Cmd {
	if contacts, err := m.store.GetContacts(); err == nil {
		m.contacts = contacts
	}

	chats, err := m.store.GetAllChats()
	if err == nil && len(chats) > 0 {
		m.chats = chats
		sort.SliceStable(m.chats, func(i, j int) bool {
			return m.chats[i].LastMessageTime.After(m.chats[j].LastMessageTime)
		})
		m.selectedChatIdx = 0
		curChats := m.currentChats()
		if len(curChats) == 0 {
			contacts, groups, all, archived := m.tabCounts()
			if contacts == 0 && groups > 0 {
				m.activeTab = 1
			} else if all > 0 {
				m.activeTab = 2
			} else if archived > 0 {
				m.activeTab = 3
			}
		}
		initCmds := []tea.Cmd{m.selectChat(0, false), textarea.Blink}
		if m.themeWatchEnabled && m.themeMode == "system" {
			initCmds = append(initCmds, m.scheduleThemeWatchCmd())
		}
		return tea.Batch(initCmds...)
	}

	if m.themeWatchEnabled && m.themeMode == "system" {
		return tea.Batch(textarea.Blink, m.scheduleThemeWatchCmd())
	}
	return textarea.Blink
}

// Update processa todos os eventos e mensagens no loop do Bubble Tea
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var (
		cmd  tea.Cmd
		cmds []tea.Cmd
	)

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		clear(m.renderedCache) // Limpa o cache ao redimensionar
		m.updateDimensions()
		cmds = append(cmds, tea.ClearScreen)

	case whatsapp.MsgQR:
		m.state = StateLogin
		m.qrAscii = msg.AsciiView
		m.status = "Aguardando leitura do QR Code"

	case whatsapp.MsgConnected:
		m.reconnecting = false
		m.state = StateChat
		m.status = "Conectado"
		m.userJID = msg.UserJID.User
		m.userName = msg.PushName

	case whatsapp.MsgDisconnected:
		m.reconnecting = false
		if msg.Reason != "" {
			m.status = fmt.Sprintf("Desconectado (%s) — Ctrl+R ou /reconnect", msg.Reason)
		} else {
			m.status = "Desconectado — Ctrl+R ou /reconnect"
		}

	case whatsapp.MsgLoggedOut:
		m.reconnecting = false
		m.state = StateLogin
		m.status = "Sessão desconectada: " + msg.Reason + " (Ctrl+R para novo QR)"
		m.qrAscii = ""

	case whatsapp.MsgError:
		m.reconnecting = false
		if msg.Err != nil {
			m.status = fmt.Sprintf("Erro WhatsApp: %v (Ctrl+R ou /reconnect)", msg.Err)
		}

	case MsgReconnectResult:
		m.reconnecting = false
		if msg.Err != nil {
			m.status = fmt.Sprintf("Falha ao reconectar: %v (Ctrl+R)", msg.Err)
		} else if m.state != StateLogin && m.client != nil && m.client.IsConnected() {
			m.status = "Conectado"
		}

	case whatsapp.MsgChatsLoaded:
		m.chats = msg.Chats
		sort.SliceStable(m.chats, func(i, j int) bool {
			return m.chats[i].LastMessageTime.After(m.chats[j].LastMessageTime)
		})
		if m.activeChat != nil && !m.activeChat.IsDirectoryOnly {
			found := false
			for _, c := range m.chats {
				if c.JID == m.activeChat.JID {
					found = true
					break
				}
			}
			if !found {
				m.chats = append([]*db.Chat{m.activeChat}, m.chats...)
			}
		}
		if m.isSearchFiltering() {
			m.updateSearchResults()
		}
		if m.activeChat == nil && len(m.chats) > 0 {
			curChats := m.currentChats()
			if len(curChats) == 0 {
				contacts, groups, all, archived := m.tabCounts()
				if contacts == 0 && groups > 0 {
					m.activeTab = 1
				} else if all > 0 {
					m.activeTab = 2
				} else if archived > 0 {
					m.activeTab = 3
				}
			}
			cmds = append(cmds, m.selectChat(0, false))
		}

	case whatsapp.MsgContactsLoaded:
		m.contacts = msg.Contacts
		if m.isSearchFiltering() {
			m.updateSearchResults()
		}

	case MsgLoadedMessages:
		oldCount := len(m.messages[msg.ChatJID])
		prevTotalLines := m.vp.TotalLineCount()
		prevYOffset := m.vp.YOffset
		m.messages[msg.ChatJID] = msg.Messages
		m.clearChatCache(msg.ChatJID)
		if m.activeChat != nil && m.activeChat.JID == msg.ChatJID {
			newCount := len(msg.Messages)
			if oldCount == 0 && newCount > 0 {
				m.selectedMsgIdx = newCount - 1
			} else if oldCount > 0 && newCount > oldCount {
				m.selectedMsgIdx += (newCount - oldCount)
			}
			m.refreshViewport()
			if oldCount == 0 {
				m.vp.GotoBottom()
			} else if newCount > oldCount {
				delta := m.vp.TotalLineCount() - prevTotalLines
				if delta > 0 {
					m.vp.SetYOffset(prevYOffset + delta)
				}
				m.status = fmt.Sprintf("Carregadas %d mensagens (+%d anteriores)", newCount, newCount-oldCount)
				delete(m.historyRequestInFlight, msg.ChatJID)
			} else if msg.RequestedMore {
				if newCount > 0 && !m.historyRequestInFlight[msg.ChatJID] {
					m.historyRequestInFlight[msg.ChatJID] = true
					m.status = "Solicitando mensagens anteriores ao celular (WhatsApp)..."
					cmds = append(cmds, m.requestOlderHistoryCmd(msg.ChatJID, msg.Messages[0], 50))
				} else if newCount == 0 {
					m.status = "Nenhuma mensagem anterior encontrada para esta conversa"
				} else {
					m.status = "Aguardando resposta do celular com mensagens anteriores..."
				}
			}
		}

	case MsgHistorySyncRequested:
		if msg.Err != nil {
			delete(m.historyRequestInFlight, msg.ChatJID)
			if m.activeChat != nil && m.activeChat.JID == msg.ChatJID {
				m.status = fmt.Sprintf("Início do histórico local alcançado (%v)", msg.Err)
			}
		} else {
			if m.activeChat != nil && m.activeChat.JID == msg.ChatJID {
				m.status = "Pedido de histórico enviado ao celular — aguardando mensagens..."
			}
		}

	case whatsapp.MsgHistorySynced:
		for _, jid := range msg.ChatJIDs {
			canon := m.store.CanonicalizeJID(jid)
			delete(m.historyRequestInFlight, canon)
			m.clearChatCache(canon)
			if m.activeChat != nil && m.store.CanonicalizeJID(m.activeChat.JID) == canon {
				limit := len(m.messages[canon]) + 50
				if limit < initialMessageLimit {
					limit = initialMessageLimit
				}
				cmds = append(cmds, m.loadMessagesCmd(canon, limit, false))
			} else {
				delete(m.messages, canon)
			}
		}

	case whatsapp.MsgNewMessage:
		m.handleIncomingMessage(msg.Message)

	case whatsapp.MsgChatArchived:
		found := false
		for _, c := range m.chats {
			if c.JID == msg.JID {
				c.IsArchived = msg.Archived
				found = true
				break
			}
		}
		if !found {
			if chat, err := m.store.GetChat(msg.JID); err == nil && chat != nil {
				chat.IsArchived = msg.Archived
				if db.HasKnownName(chat.Name, chat.JID) {
					m.chats = append([]*db.Chat{chat}, m.chats...)
				}
			}
		}

		curChats := m.currentChats()
		if m.selectedChatIdx >= len(curChats) && len(curChats) > 0 {
			m.selectedChatIdx = len(curChats) - 1
		}
		if m.activeChat != nil && m.activeChat.JID == msg.JID {
			stillInView := false
			for _, c := range curChats {
				if c.JID == msg.JID {
					stillInView = true
					break
				}
			}
			if !stillInView {
				if len(curChats) > 0 {
					cmds = append(cmds, m.selectChat(m.selectedChatIdx, false))
				} else {
					m.activeChat = nil
					m.refreshViewport()
				}
			}
		}

	case whatsapp.MsgContactUpdated:
		if db.IsBroadcastOrStatus(msg.JID) {
			break
		}
		canonJID := m.store.CanonicalizeJID(msg.JID)
		found := false
		for _, c := range m.chats {
			if c.JID == msg.JID || c.JID == canonJID {
				c.Name = msg.Name
				found = true
				break
			}
		}
		if m.activeChat != nil && (m.activeChat.JID == msg.JID || m.activeChat.JID == canonJID) {
			m.activeChat.Name = msg.Name
		}
		// Se não estava na lista (número desconhecido que agora ganhou um nome conhecido)
		if !found && db.HasKnownName(msg.Name, canonJID) {
			if chat, err := m.store.GetChat(canonJID); err == nil && chat != nil && !chat.IsArchived {
				chat.Name = msg.Name
				m.chats = append([]*db.Chat{chat}, m.chats...)
			}
		}
		if db.HasKnownName(msg.Name, canonJID) {
			contactFound := false
			for _, ct := range m.contacts {
				if ct != nil && ct.JID == canonJID {
					ct.Name = msg.Name
					contactFound = true
					break
				}
			}
			if !contactFound {
				m.contacts = append(m.contacts, &db.Contact{
					JID:  canonJID,
					Name: msg.Name,
				})
			}
		}
		if m.isSearchFiltering() {
			m.updateSearchResults()
		}

	case MsgSendResult:
		if msg.Err != nil {
			m.status = fmt.Sprintf("Erro ao enviar: %v", msg.Err)
		} else {
			if strings.HasPrefix(m.status, "↩ ") ||
				strings.HasPrefix(m.status, "Erro ao enviar:") ||
				strings.HasPrefix(m.status, "⏳ ") ||
				strings.HasPrefix(m.status, "📎 ") ||
				strings.HasPrefix(m.status, "📂 ") {
				m.status = "Conectado"
			}
			if msg.Message != nil {
				m.handleOutgoingMessage(msg.Message)
			}
		}

	case MsgClipboardImagePasted:
		if len(msg.Data) == 0 {
			m.status = "Área de transferência vazia"
		} else if m.activeChat == nil {
			m.status = "Nenhuma conversa selecionada para anexar imagem da área de transferência"
		} else {
			ext := media.ExtensionForMedia(msg.MimeType, db.MediaTypeImage, msg.Data)
			m.pickerActive = false
			m.focus = views.FocusInput
			cmds = append(cmds, m.input.Focus())
			m.setPendingMedia(&PendingMedia{
				Data:       msg.Data,
				SourceName: "clipboard" + ext,
				FileSize:   uint64(len(msg.Data)),
				MediaType:  db.MediaTypeImage,
				FromClip:   true,
			})
		}

	case MsgClipboardPasted:
		if msg.Err != nil {
			m.status = fmt.Sprintf("Erro ao colar: %v", msg.Err)
		} else if msg.Text == "" {
			m.status = "Área de transferência vazia"
		} else {
			clean := clipboard.NormalizeLineEndings(msg.Text)
			if msg.ForSearch && m.focus == views.FocusSearch {
				flat := strings.ReplaceAll(clean, "\n", " ")
				m.searchInput.SetValue(m.searchInput.Value() + flat)
				m.searchInput.CursorEnd()
				m.updateSearchResults()
				if prevCmd := m.previewSelectedSearchChat(); prevCmd != nil {
					cmds = append(cmds, prevCmd)
				}
			} else {
				m.focus = views.FocusInput
				cmds = append(cmds, m.input.Focus())
				m.input.InsertString(clean)
				m.syncInputHeight()
			}
		}

	case MsgClipboardCopied:
		if msg.Err != nil {
			m.status = fmt.Sprintf("Erro ao copiar: %v", msg.Err)
		} else {
			m.status = fmt.Sprintf("📋 %s copiada: %q", msg.Label, msg.Preview)
		}

	case MsgThemeWatchTick:
		if m.themeWatchEnabled && m.themeMode == "system" {
			cmds = append(cmds, checkSystemThemeCmd(m.themeFingerprint), m.scheduleThemeWatchCmd())
		}

	case MsgSystemThemeChanged:
		if m.themeMode == "system" {
			m.themeFingerprint = msg.Fingerprint
			m.applyPalette(msg.Palette)
			cmds = append(cmds, tea.ClearScreen)
		}

	case MsgMediaOpened:
		delete(m.mediaDownloading, msg.MessageID)
		canonChat := m.store.CanonicalizeJID(msg.ChatJID)
		if msg.Err != nil {
			m.status = fmt.Sprintf("Erro ao abrir mídia: %v", msg.Err)
			if m.activeChat != nil && m.store.CanonicalizeJID(m.activeChat.JID) == canonChat {
				m.clearChatCache(m.activeChat.JID)
				m.refreshViewport()
			}
		} else {
			for _, candidate := range m.messages[canonChat] {
				if candidate.ID == msg.MessageID {
					if msg.LocalPath != "" {
						candidate.MediaLocalPath = msg.LocalPath
					}
					if len(msg.Thumbnail) > 0 && len(candidate.MediaThumbnail) == 0 {
						candidate.MediaThumbnail = msg.Thumbnail
					}
					break
				}
			}
			if m.activeChat != nil && m.activeChat.JID != canonChat {
				for _, candidate := range m.messages[m.activeChat.JID] {
					if candidate.ID == msg.MessageID {
						if msg.LocalPath != "" {
							candidate.MediaLocalPath = msg.LocalPath
						}
						if len(msg.Thumbnail) > 0 && len(candidate.MediaThumbnail) == 0 {
							candidate.MediaThumbnail = msg.Thumbnail
						}
						break
					}
				}
			}
			media.ClearThumbnailCache(msg.MessageID)
			m.clearChatCache(canonChat)
			if m.activeChat != nil && m.store.CanonicalizeJID(m.activeChat.JID) == canonChat {
				m.clearChatCache(m.activeChat.JID)
				m.refreshViewport()
			}
			viewer := msg.ViewerName
			if viewer == "" {
				viewer = "visualizador externo"
			}
			if msg.FromCache {
				m.status = fmt.Sprintf("🖼️ Mídia aberta no %s (cache local)", viewer)
			} else {
				m.status = fmt.Sprintf("🖼️ Mídia baixada e aberta no %s", viewer)
			}
		}

	case tea.KeyMsg:
		if msg.Paste && m.state == StateChat {
			clean := clipboard.NormalizeLineEndings(string(msg.Runes))
			if m.focus == views.FocusSearch {
				flat := strings.ReplaceAll(clean, "\n", " ")
				m.searchInput.SetValue(m.searchInput.Value() + flat)
				m.searchInput.CursorEnd()
				m.updateSearchResults()
				if prevCmd := m.previewSelectedSearchChat(); prevCmd != nil {
					return m, prevCmd
				}
				return m, nil
			}
			m.focus = views.FocusInput
			focusCmd := m.input.Focus()
			m.input.InsertString(clean)
			m.syncInputHeight()
			return m, focusCmd
		}

		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit

		case "ctrl+r":
			return m, m.triggerReconnect()

		case "ctrl+v":
			if m.state == StateChat {
				if m.focus == views.FocusSearch {
					return m, m.pasteClipboardCmd(true)
				}
				m.focus = views.FocusInput
				return m, tea.Batch(m.input.Focus(), m.pasteClipboardCmd(false))
			}

		case "ctrl+f":
			if m.state == StateChat {
				return m, m.enterSearchMode("")
			}

		case "ctrl+o":
			if m.state == StateChat {
				if m.pickerActive {
					return m, m.closeMediaPicker()
				}
				return m, m.openMediaPicker(components.PickerModeAuto)
			}

		case "ctrl+t":
			if m.state == StateChat && m.focus == views.FocusInput && m.pendingMedia != nil {
				m.cyclePendingMediaType()
				return m, nil
			}

		case "tab":
			if m.focus == views.FocusSearch {
				m.searchInput.Blur()
				m.focus = views.FocusList
				return m, nil
			}
			if m.pickerActive {
				return m, nil
			}
			if m.focus == views.FocusInput {
				if completed, suggestions, handled := media.CompleteMediaInput(m.input.Value()); handled {
					m.input.SetValue(completed)
					m.input.CursorEnd()
					m.syncInputHeight()
					if len(suggestions) > 1 {
						preview := suggestions
						if len(preview) > 5 {
							preview = append(append([]string{}, suggestions[:5]...), fmt.Sprintf("+%d", len(suggestions)-5))
						}
						m.status = "📂 Sugestões: " + strings.Join(preview, ", ")
					}
					return m, nil
				}
			}
			m.cycleFocus(1)
			return m, nil

		case "shift+tab":
			if m.focus == views.FocusSearch {
				m.searchInput.Blur()
				m.focus = views.FocusList
				return m, nil
			}
			if m.pickerActive {
				return m, nil
			}
			m.cycleFocus(-1)
			return m, nil

		case "esc":
			if m.pickerActive {
				return m, m.closeMediaPicker()
			}
			if m.searchActive || m.isSearchFiltering() {
				return m, m.exitSearchMode(true)
			}
			if m.pendingMedia != nil && m.focus == views.FocusInput {
				m.clearPendingMedia()
				if m.status != "Conectado" && !strings.HasPrefix(m.status, "Erro") && !strings.HasPrefix(m.status, "Desconectado") && !strings.HasPrefix(m.status, "Falha") {
					m.status = "Conectado"
				}
				return m, nil
			}
			if m.replyingTo != nil && m.focus == views.FocusInput {
				m.clearReply()
				if m.status != "Conectado" && !strings.HasPrefix(m.status, "Erro") && !strings.HasPrefix(m.status, "Desconectado") && !strings.HasPrefix(m.status, "Falha") {
					m.status = "Conectado"
				}
				return m, nil
			}
			wasMessages := m.focus == views.FocusMessages
			m.focus = views.FocusList
			m.input.Blur()
			if wasMessages {
				m.refreshViewport()
			}
			return m, nil
		}

		switch m.focus {
		case views.FocusSearch:
			switch msg.String() {
			case "up", "ctrl+p":
				if m.selectedChatIdx > 0 {
					m.selectedChatIdx--
					if prevCmd := m.previewSelectedSearchChat(); prevCmd != nil {
						cmds = append(cmds, prevCmd)
					}
				}
			case "down", "ctrl+n":
				if m.selectedChatIdx < len(m.visibleChats())-1 {
					m.selectedChatIdx++
					if prevCmd := m.previewSelectedSearchChat(); prevCmd != nil {
						cmds = append(cmds, prevCmd)
					}
				}
			case "enter":
				list := m.visibleChats()
				if len(list) > 0 && m.selectedChatIdx >= 0 && m.selectedChatIdx < len(list) {
					return m, m.openOrMaterializeChat(list[m.selectedChatIdx])
				}
			default:
				prevVal := m.searchInput.Value()
				m.searchInput, cmd = m.searchInput.Update(msg)
				cmds = append(cmds, cmd)
				if m.searchInput.Value() != prevVal {
					m.updateSearchResults()
					if prevCmd := m.previewSelectedSearchChat(); prevCmd != nil {
						cmds = append(cmds, prevCmd)
					}
				}
			}

		case views.FocusList:
			switch msg.String() {
			case "/":
				return m, m.enterSearchMode("")
			case "left", "h":
				m.activeTab = (m.activeTab + 3) % 4
				m.selectedChatIdx = 0
				curChats := m.currentChats()
				if len(curChats) > 0 {
					cmds = append(cmds, m.selectChat(0, false))
				} else {
					m.activeChat = nil
					m.refreshViewport()
				}
				cmds = append(cmds, tea.ClearScreen)
			case "right", "l":
				m.activeTab = (m.activeTab + 1) % 4
				m.selectedChatIdx = 0
				curChats := m.currentChats()
				if len(curChats) > 0 {
					cmds = append(cmds, m.selectChat(0, false))
				} else {
					m.activeChat = nil
					m.refreshViewport()
				}
				cmds = append(cmds, tea.ClearScreen)
			case "1":
				if m.activeTab != 0 {
					m.activeTab = 0
					m.selectedChatIdx = 0
					curChats := m.currentChats()
					if len(curChats) > 0 {
						cmds = append(cmds, m.selectChat(0, false))
					} else {
						m.activeChat = nil
						m.refreshViewport()
					}
					cmds = append(cmds, tea.ClearScreen)
				}
			case "2":
				if m.activeTab != 1 {
					m.activeTab = 1
					m.selectedChatIdx = 0
					curChats := m.currentChats()
					if len(curChats) > 0 {
						cmds = append(cmds, m.selectChat(0, false))
					} else {
						m.activeChat = nil
						m.refreshViewport()
					}
					cmds = append(cmds, tea.ClearScreen)
				}
			case "3":
				if m.activeTab != 2 {
					m.activeTab = 2
					m.selectedChatIdx = 0
					curChats := m.currentChats()
					if len(curChats) > 0 {
						cmds = append(cmds, m.selectChat(0, false))
					} else {
						m.activeChat = nil
						m.refreshViewport()
					}
					cmds = append(cmds, tea.ClearScreen)
				}
			case "4":
				if m.activeTab != 3 {
					m.activeTab = 3
					m.selectedChatIdx = 0
					curChats := m.currentChats()
					if len(curChats) > 0 {
						cmds = append(cmds, m.selectChat(0, false))
					} else {
						m.activeChat = nil
						m.refreshViewport()
					}
					cmds = append(cmds, tea.ClearScreen)
				}
			case "up", "k":
				if m.selectedChatIdx > 0 {
					m.selectedChatIdx--
					var loadCmd tea.Cmd
					if m.isSearchFiltering() {
						loadCmd = m.previewSelectedSearchChat()
					} else {
						loadCmd = m.selectChat(m.selectedChatIdx, false)
					}
					if loadCmd != nil {
						cmds = append(cmds, loadCmd)
					}
				}
			case "down", "j":
				visChats := m.visibleChats()
				if m.selectedChatIdx < len(visChats)-1 {
					m.selectedChatIdx++
					var loadCmd tea.Cmd
					if m.isSearchFiltering() {
						loadCmd = m.previewSelectedSearchChat()
					} else {
						loadCmd = m.selectChat(m.selectedChatIdx, false)
					}
					if loadCmd != nil {
						cmds = append(cmds, loadCmd)
					}
				}
			case "enter":
				visChats := m.visibleChats()
				if len(visChats) > 0 && m.selectedChatIdx >= 0 && m.selectedChatIdx < len(visChats) {
					if m.isSearchFiltering() {
						return m, m.openOrMaterializeChat(visChats[m.selectedChatIdx])
					}
					loadCmd := m.selectChat(m.selectedChatIdx, true)
					if loadCmd != nil {
						cmds = append(cmds, loadCmd)
					}
					m.focus = views.FocusInput
					cmds = append(cmds, m.input.Focus())
				}
			}

		case views.FocusMessages:
			switch msg.String() {
			case "/":
				return m, m.enterSearchMode("")
			case "r":
				return m, m.triggerLoadOlderMessages()
			case "up", "k":
				if m.activeChat != nil && m.selectedMsgIdx > 0 {
					m.selectedMsgIdx--
					m.refreshViewport()
				} else {
					if loadCmd := m.triggerLoadOlderMessages(); loadCmd != nil {
						cmds = append(cmds, loadCmd)
					}
				}
			case "down", "j":
				if m.activeChat != nil {
					msgs := m.messages[m.activeChat.JID]
					if m.selectedMsgIdx < len(msgs)-1 {
						m.selectedMsgIdx++
						m.refreshViewport()
					}
				}
			case "o", "v", " ":
				if m.activeChat != nil {
					msgs := m.messages[m.activeChat.JID]
					if len(msgs) > 0 && m.selectedMsgIdx >= 0 && m.selectedMsgIdx < len(msgs) {
						return m, m.openMediaMessage(msgs[m.selectedMsgIdx])
					}
				}
			case "enter":
				if m.activeChat != nil {
					msgs := m.messages[m.activeChat.JID]
					if len(msgs) > 0 && m.selectedMsgIdx >= 0 && m.selectedMsgIdx < len(msgs) {
						target := msgs[m.selectedMsgIdx]
						m.focus = views.FocusInput
						m.setReplyingTo(target)
						return m, m.input.Focus()
					}
				}
			default:
				wasAtTop := m.vp.AtTop()
				m.vp, cmd = m.vp.Update(msg)
				cmds = append(cmds, cmd)
				if wasAtTop {
					switch msg.String() {
					case "pgup", "ctrl+u":
						if loadCmd := m.triggerLoadOlderMessages(); loadCmd != nil {
							cmds = append(cmds, loadCmd)
						}
					}
				}
			}

		case views.FocusPicker:
			if pickerCmd := m.handlePickerKey(msg); pickerCmd != nil {
				cmds = append(cmds, pickerCmd)
			}

		case views.FocusInput:
			if msg.Type == tea.KeyEnter && !msg.Alt {
				rawVal := m.input.Value()
				trimmed := strings.TrimSpace(rawVal)
				if trimmed != "" && strings.HasPrefix(trimmed, "/") && !strings.HasPrefix(trimmed, "//") {
					sendCmd := m.handleInputSubmit(trimmed)
					m.input.Reset()
					m.syncInputHeight()
					if sendCmd != nil {
						cmds = append(cmds, sendCmd)
					}
				} else if m.pendingMedia != nil {
					caption := strings.TrimRight(rawVal, " \t\r\n")
					if strings.HasPrefix(caption, "//") {
						caption = strings.TrimPrefix(caption, "/")
					}
					if m.pendingMedia.MediaType == db.MediaTypeSticker && strings.TrimSpace(caption) != "" {
						m.status = "Figurinhas não suportam legenda — pressione Enter sem texto ou Ctrl+T para enviar como Foto"
					} else {
						sendCmd := m.sendPendingMedia(caption)
						m.input.Reset()
						m.syncInputHeight()
						if sendCmd != nil {
							cmds = append(cmds, sendCmd)
						}
					}
				} else if trimmed != "" {
					val := strings.TrimRight(rawVal, " \t\r\n")
					sendCmd := m.handleInputSubmit(val)
					m.input.Reset()
					m.syncInputHeight()
					if sendCmd != nil {
						cmds = append(cmds, sendCmd)
					}
				} else {
					m.input.Reset()
					m.syncInputHeight()
				}
			} else {
				m.input, cmd = m.input.Update(msg)
				m.syncInputHeight()
				cmds = append(cmds, cmd)
			}
		}

	default:
		if m.state == StateChat {
			switch m.focus {
			case views.FocusInput:
				m.input, cmd = m.input.Update(msg)
				cmds = append(cmds, cmd)
			case views.FocusSearch:
				m.searchInput, cmd = m.searchInput.Update(msg)
				cmds = append(cmds, cmd)
			}
		}
	}

	return m, tea.Batch(cmds...)
}

// View renderiza a interface no terminal
func (m *Model) View() string {
	if m.state == StateLogin {
		return views.RenderQRView(m.width, m.height, m.qrAscii, m.status)
	}

	contactCount, groupCount, allCount, archivedCount := m.tabCounts()
	view := views.RenderChatView(
		m.width,
		m.height,
		m.visibleChats(),
		m.selectedChatIdx,
		m.activeChat,
		m.vp,
		m.input.View(),
		m.input.Height(),
		m.focus,
		m.status,
		m.userName,
		m.userJID,
		m.activeTab,
		contactCount,
		groupCount,
		allCount,
		archivedCount,
		m.searchActive,
		m.searchInput.View(),
		strings.TrimSpace(m.searchInput.Value()),
		m.bannersText(),
	)
	return strings.TrimRight(view, "\n")
}

func (m *Model) cycleFocus(delta int) {
	prevFocus := m.focus
	if delta > 0 {
		switch m.focus {
		case views.FocusList:
			m.focus = views.FocusInput
			m.input.Focus()
		case views.FocusInput:
			m.focus = views.FocusMessages
			m.input.Blur()
		case views.FocusMessages:
			m.focus = views.FocusList
			m.input.Blur()
		}
	} else {
		switch m.focus {
		case views.FocusList:
			m.focus = views.FocusMessages
			m.input.Blur()
		case views.FocusMessages:
			m.focus = views.FocusInput
			m.input.Focus()
		case views.FocusInput:
			m.focus = views.FocusList
			m.input.Blur()
		}
	}
	if m.focus == views.FocusMessages && prevFocus != views.FocusMessages {
		if m.activeChat != nil {
			msgs := m.messages[m.activeChat.JID]
			if len(msgs) > 0 {
				m.selectedMsgIdx = len(msgs) - 1
			} else {
				m.selectedMsgIdx = 0
			}
		} else {
			m.selectedMsgIdx = 0
		}
		m.refreshViewport()
	} else if prevFocus == views.FocusMessages && m.focus != views.FocusMessages {
		m.refreshViewport()
	}
}

func replyAuthorLabel(msg *db.Message) string {
	if msg == nil {
		return "Mensagem"
	}
	if msg.IsFromMe {
		return "Você"
	}
	name := strings.TrimSpace(msg.SenderName)
	if name == "" {
		return "Mensagem"
	}
	return name
}

func (m *Model) replyBannerText() string {
	if m.replyingTo == nil {
		return ""
	}
	return fmt.Sprintf("↩ Respondendo a %s: %q  [Esc cancelar]", replyAuthorLabel(m.replyingTo), clipboardPreview(m.replyingTo.Text, 50))
}

func (m *Model) setReplyingTo(msg *db.Message) {
	m.replyingTo = msg
	m.syncInputHeight()
	m.refreshViewport()
}

func (m *Model) clearReply() {
	m.replyingTo = nil
	if strings.HasPrefix(m.status, "↩ ") || strings.HasPrefix(m.status, "Erro ao enviar:") {
		m.status = "Conectado"
	}
	m.syncInputHeight()
	m.refreshViewport()
}

func (m *Model) syncInputHeight() {
	layout := views.ComputeLayout(m.width, m.height)
	lines := m.input.LineCount()
	if lines < 1 {
		lines = 1
	}
	if lines > 4 {
		lines = 4
	}
	bannerLines := m.activeBannerCount()
	maxExtra := layout.VpHeight - 2 - bannerLines
	if maxExtra < 0 {
		maxExtra = 0
	}
	if lines-1 > maxExtra {
		lines = 1 + maxExtra
	}
	m.input.SetHeight(lines)
	m.vp.Height = layout.VpHeight - (lines - 1) - bannerLines
	if m.vp.Height < 1 {
		m.vp.Height = 1
	}
}

func (m *Model) updateDimensions() {
	layout := views.ComputeLayout(m.width, m.height)

	m.vp.Width = layout.VpWidth
	inputW := layout.VpWidth - 2
	if inputW < 10 {
		inputW = 10
	}
	m.input.SetWidth(inputW)
	m.syncInputHeight()

	searchW := layout.LeftWidth - 10
	if searchW < 8 {
		searchW = 8
	}
	m.searchInput.Width = searchW

	m.refreshViewport()
}

func (m *Model) isSearchFiltering() bool {
	return strings.TrimSpace(m.searchInput.Value()) != ""
}

func (m *Model) visibleChats() []*db.Chat {
	if m.isSearchFiltering() {
		return m.searchResults
	}
	return m.currentChats()
}

func (m *Model) enterSearchMode(initialQuery string) tea.Cmd {
	if !m.searchActive {
		m.preSearchChat = m.activeChat
	}
	m.searchActive = true
	m.focus = views.FocusSearch
	m.input.Blur()
	if initialQuery != "" {
		m.searchInput.SetValue(initialQuery)
		m.searchInput.CursorEnd()
	}
	m.updateSearchResults()
	return tea.Batch(m.searchInput.Focus(), m.previewSelectedSearchChat())
}

func (m *Model) exitSearchMode(restoreChat bool) tea.Cmd {
	prev := m.preSearchChat
	m.searchActive = false
	m.searchResults = nil
	m.searchInput.Reset()
	m.searchInput.Blur()
	m.preSearchChat = nil
	m.focus = views.FocusList

	curChats := m.currentChats()
	if restoreChat && prev != nil {
		m.activeChat = prev
		for i, c := range curChats {
			if c.JID == prev.JID {
				m.selectedChatIdx = i
				break
			}
		}
		if len(curChats) == 0 {
			m.selectedChatIdx = 0
		} else if m.selectedChatIdx >= len(curChats) {
			m.selectedChatIdx = len(curChats) - 1
		}
		m.refreshViewport()
	} else {
		if len(curChats) == 0 {
			m.selectedChatIdx = 0
		} else if m.selectedChatIdx >= len(curChats) {
			m.selectedChatIdx = len(curChats) - 1
		} else if m.selectedChatIdx < 0 {
			m.selectedChatIdx = 0
		}
	}
	return nil
}

func (m *Model) updateSearchResults() {
	q := strings.TrimSpace(m.searchInput.Value())
	if q == "" {
		m.searchResults = nil
		m.selectedChatIdx = 0
		return
	}
	m.searchResults = SearchContactsAndChats(q, m.chats, m.contacts)
	m.selectedChatIdx = 0
}

func (m *Model) previewSelectedSearchChat() tea.Cmd {
	list := m.visibleChats()
	if len(list) == 0 {
		m.activeChat = nil
		m.refreshViewport()
		return nil
	}
	if m.selectedChatIdx < 0 {
		m.selectedChatIdx = 0
	} else if m.selectedChatIdx >= len(list) {
		m.selectedChatIdx = len(list) - 1
	}
	target := list[m.selectedChatIdx]
	if target.IsDirectoryOnly {
		m.activeChat = target
		m.vp.SetContent(fmt.Sprintf("Nenhuma mensagem local com %s (%s).\n\nPressione Enter para iniciar a conversa e enviar uma mensagem.", target.Name, db.FormatPhoneDisplay(target.JID)))
		return nil
	}
	m.activeChat = target
	if _, ok := m.messages[target.JID]; ok {
		m.refreshViewport()
		m.vp.GotoBottom()
		return nil
	}
	m.vp.SetContent("Carregando mensagens...")
	return m.loadMessagesCmd(target.JID, initialMessageLimit, false)
}

func (m *Model) openOrMaterializeChat(target *db.Chat) tea.Cmd {
	if target == nil {
		return nil
	}

	var existing *db.Chat
	for _, c := range m.chats {
		if c.JID == target.JID {
			existing = c
			break
		}
	}
	if existing == nil {
		newChat := &db.Chat{
			JID:             target.JID,
			Name:            target.Name,
			IsGroup:         target.IsGroup,
			LastMessage:     "",
			LastMessageTime: time.Now(),
		}
		_ = m.store.UpsertChat(newChat)
		m.chats = append([]*db.Chat{newChat}, m.chats...)
		existing = newChat
	}

	m.searchActive = false
	m.searchResults = nil
	m.searchInput.Reset()
	m.searchInput.Blur()
	m.preSearchChat = nil

	if existing.IsArchived {
		m.activeTab = 3
	} else if existing.IsGroup && m.activeTab == 0 {
		m.activeTab = 1
	} else if !existing.IsGroup && m.activeTab == 1 {
		m.activeTab = 0
	}

	curChats := m.currentChats()
	idx := -1
	for i, c := range curChats {
		if c.JID == existing.JID {
			idx = i
			break
		}
	}
	if idx == -1 {
		if existing.IsArchived {
			m.activeTab = 3
		} else {
			m.activeTab = 2
		}
		curChats = m.currentChats()
		for i, c := range curChats {
			if c.JID == existing.JID {
				idx = i
				break
			}
		}
	}

	var prevJID string
	if m.activeChat != nil {
		prevJID = m.activeChat.JID
	}
	var loadCmd tea.Cmd
	if idx >= 0 {
		loadCmd = m.selectChat(idx, true)
	} else if prevJID != existing.JID && (m.replyingTo != nil || m.pendingMedia != nil || m.pickerActive) {
		m.replyingTo = nil
		m.pendingMedia = nil
		m.pickerActive = false
		m.syncInputHeight()
	}
	m.focus = views.FocusInput
	focusCmd := m.input.Focus()
	return tea.Batch(loadCmd, focusCmd)
}

// currentChats retorna a lista filtrada de chats com base na aba ativa (0: Contatos, 1: Grupos, 2: Todos, 3: Arquivados)
func (m *Model) currentChats() []*db.Chat {
	filtered := make([]*db.Chat, 0, len(m.chats))
	for _, c := range m.chats {
		switch m.activeTab {
		case 0:
			if !c.IsArchived && !c.IsGroup {
				filtered = append(filtered, c)
			}
		case 1:
			if !c.IsArchived && c.IsGroup {
				filtered = append(filtered, c)
			}
		case 2:
			if !c.IsArchived {
				filtered = append(filtered, c)
			}
		case 3:
			if c.IsArchived {
				filtered = append(filtered, c)
			}
		}
	}
	return filtered
}

// tabCounts retorna a contagem de chats individuais ativos, grupos ativos, total ativo e arquivados
func (m *Model) tabCounts() (int, int, int, int) {
	contactCount := 0
	groupCount := 0
	allCount := 0
	archivedCount := 0
	for _, c := range m.chats {
		if c.IsArchived {
			archivedCount++
		} else {
			allCount++
			if c.IsGroup {
				groupCount++
			} else {
				contactCount++
			}
		}
	}
	return contactCount, groupCount, allCount, archivedCount
}

// selectChat seleciona uma conversa da lista e carrega as mensagens de forma assíncrona se necessário
func (m *Model) selectChat(idx int, enterChat bool) tea.Cmd {
	curChats := m.currentChats()
	if idx < 0 || idx >= len(curChats) {
		return nil
	}
	var prevJID string
	if m.activeChat != nil {
		prevJID = m.activeChat.JID
	}
	m.selectedChatIdx = idx
	m.activeChat = curChats[idx]
	chatJID := m.activeChat.JID

	if prevJID != chatJID && (m.replyingTo != nil || m.pendingMedia != nil || m.pickerActive) {
		m.replyingTo = nil
		m.pendingMedia = nil
		m.pickerActive = false
		m.syncInputHeight()
	}

	if enterChat {
		m.client.SetActiveChat(chatJID)
		m.activeChat.UnreadCount = 0
		go func(target string) {
			_ = m.store.ResetUnread(target)
		}(chatJID)
	}

	// Se as mensagens já estiverem carregadas em memória, renderiza instantaneamente
	if msgs, ok := m.messages[chatJID]; ok {
		if len(msgs) > 0 {
			m.selectedMsgIdx = len(msgs) - 1
		} else {
			m.selectedMsgIdx = 0
		}
		m.refreshViewport()
		m.vp.GotoBottom()
		return nil
	}

	// Se não estiver em memória, carrega em background sem travar a navegação
	m.vp.SetContent("Carregando mensagens...")
	return m.loadMessagesCmd(chatJID, initialMessageLimit, false)
}

func (m *Model) loadMessagesCmd(chatJID string, limit int, requestedMore bool) tea.Cmd {
	return func() tea.Msg {
		msgs, err := m.store.GetMessages(chatJID, limit)
		if err != nil {
			return MsgLoadedMessages{ChatJID: chatJID, Messages: nil, RequestedMore: requestedMore}
		}
		return MsgLoadedMessages{ChatJID: chatJID, Messages: msgs, RequestedMore: requestedMore}
	}
}

func (m *Model) requestOlderHistoryCmd(chatJID string, oldest *db.Message, count int) tea.Cmd {
	return func() tea.Msg {
		err := m.client.RequestOlderMessages(chatJID, oldest, count)
		return MsgHistorySyncRequested{ChatJID: chatJID, Err: err}
	}
}

func (m *Model) triggerLoadOlderMessages() tea.Cmd {
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para carregar histórico"
		return nil
	}
	chatJID := m.activeChat.JID
	curCount := len(m.messages[chatJID])
	newLimit := curCount + 50
	if curCount == 0 {
		newLimit = initialMessageLimit + 50
	}
	m.status = "Carregando mensagens anteriores..."
	return m.loadMessagesCmd(chatJID, newLimit, true)
}

func (m *Model) refreshViewport() {
	if m.pickerActive {
		rendered := components.RenderMediaPicker(
			m.pickerDir,
			m.pickerEntries,
			m.pickerSelectedIdx,
			m.pickerMode,
			m.pickerShowHidden,
			m.vp.Width,
			m.vp.Height,
		)
		m.vp.SetContent(rendered)
		m.vp.GotoTop()
		return
	}

	if m.activeChat == nil {
		m.vp.SetContent("Selecione uma conversa na barra lateral ou use /to <número> <mensagem>.")
		return
	}

	msgs := m.messages[m.activeChat.JID]
	effectiveSelIdx := -1
	if m.focus == views.FocusMessages && len(msgs) > 0 {
		if m.selectedMsgIdx < 0 {
			m.selectedMsgIdx = 0
		} else if m.selectedMsgIdx >= len(msgs) {
			m.selectedMsgIdx = len(msgs) - 1
		}
		effectiveSelIdx = m.selectedMsgIdx
	}

	if effectiveSelIdx >= 0 {
		rendered, selStart, selEnd := components.RenderMessageHistoryWithMediaState(msgs, m.vp.Width, m.activeChat.IsGroup, effectiveSelIdx, m.mediaDownloading)
		m.vp.SetContent(rendered)
		if selStart >= 0 {
			if selStart < m.vp.YOffset {
				y := selStart - 1
				if y < 0 {
					y = 0
				}
				m.vp.SetYOffset(y)
			} else if selEnd >= m.vp.YOffset+m.vp.Height {
				m.vp.SetYOffset(selEnd - m.vp.Height + 1)
			}
		}
		return
	}

	hasActiveDownload := false
	for _, msg := range msgs {
		if m.mediaDownloading[msg.ID] {
			hasActiveDownload = true
			break
		}
	}
	if hasActiveDownload {
		rendered, _, _ := components.RenderMessageHistoryWithMediaState(msgs, m.vp.Width, m.activeChat.IsGroup, -1, m.mediaDownloading)
		m.vp.SetContent(rendered)
		return
	}

	cacheKey := fmt.Sprintf("%s:%d", m.activeChat.JID, m.vp.Width)
	if cached, ok := m.renderedCache[cacheKey]; ok {
		m.vp.SetContent(cached)
		return
	}

	rendered, _, _ := components.RenderMessageHistoryWithMediaState(msgs, m.vp.Width, m.activeChat.IsGroup, -1, nil)
	m.renderedCache[cacheKey] = rendered
	m.vp.SetContent(rendered)
}

func (m *Model) clearChatCache(chatJID string) {
	prefix := chatJID + ":"
	for k := range m.renderedCache {
		if strings.HasPrefix(k, prefix) || k == chatJID {
			delete(m.renderedCache, k)
		}
	}
}

func (m *Model) handleIncomingMessage(msg *db.Message) {
	if db.IsBroadcastOrStatus(msg.ChatJID) {
		return
	}
	msg.ChatJID = m.store.CanonicalizeJID(msg.ChatJID)
	msg.SenderJID = m.store.CanonicalizeJID(msg.SenderJID)
	m.messages[msg.ChatJID] = append(m.messages[msg.ChatJID], msg)
	m.clearChatCache(msg.ChatJID)

	if m.activeChat != nil && m.store.CanonicalizeJID(m.activeChat.JID) == msg.ChatJID {
		m.refreshViewport()
		m.vp.GotoBottom()
	}

	m.updateChatInMemory(msg.ChatJID, msg.SenderName, msg.Text, msg.Timestamp, !msg.IsFromMe)
}

func (m *Model) handleOutgoingMessage(msg *db.Message) {
	if db.IsBroadcastOrStatus(msg.ChatJID) {
		return
	}
	msg.ChatJID = m.store.CanonicalizeJID(msg.ChatJID)
	msg.SenderJID = m.store.CanonicalizeJID(msg.SenderJID)
	m.messages[msg.ChatJID] = append(m.messages[msg.ChatJID], msg)
	m.clearChatCache(msg.ChatJID)

	if m.activeChat != nil && m.store.CanonicalizeJID(m.activeChat.JID) == msg.ChatJID {
		m.refreshViewport()
		m.vp.GotoBottom()
	}

	m.updateChatInMemory(msg.ChatJID, "Você", msg.Text, msg.Timestamp, false)
}

// updateChatInMemory atualiza a barra lateral instantaneamente na memória sem fazer queries pesadas no SQLite
func (m *Model) updateChatInMemory(chatJID, name, text string, t time.Time, isIncoming bool) {
	if db.IsBroadcastOrStatus(chatJID) {
		return
	}
	chatJID = m.store.CanonicalizeJID(chatJID)
	for i, c := range m.chats {
		if c.JID == chatJID {
			c.LastMessage = text
			c.LastMessageTime = t
			if isIncoming && (m.activeChat == nil || m.activeChat.JID != chatJID) {
				c.UnreadCount++
			}

			// Move conversa para o topo da lista
			if i > 0 {
				target := m.chats[i]
				copy(m.chats[1:i+1], m.chats[0:i])
				m.chats[0] = target
				if m.selectedChatIdx == i {
					m.selectedChatIdx = 0
				} else if m.selectedChatIdx < i {
					m.selectedChatIdx++
				}
			}
			return
		}
	}

	// Chat novo que ainda não estava na lista em memória
	// Se for número desconhecido sem nome, NÃO adiciona à lista
	isGroup := strings.HasSuffix(chatJID, "@g.us")
	isArchived := false
	if chat, err := m.store.GetChat(chatJID); err == nil && chat != nil {
		if name == "" || name == "Você" {
			name = chat.Name
		}
		isGroup = chat.IsGroup
		isArchived = chat.IsArchived
	}
	if !db.HasKnownName(name, chatJID) {
		return
	}

	newChat := &db.Chat{
		JID:             chatJID,
		Name:            name,
		IsGroup:         isGroup,
		IsArchived:      isArchived,
		LastMessage:     text,
		LastMessageTime: t,
	}
	if isIncoming {
		newChat.UnreadCount = 1
	}
	m.chats = append([]*db.Chat{newChat}, m.chats...)
	m.selectedChatIdx++
}

// handleInputSubmit processa envio normal ou comandos via slash (ex: /to, /new)
func (m *Model) handleInputSubmit(inputVal string) tea.Cmd {
	if strings.HasPrefix(inputVal, "/to ") {
		parts := strings.SplitN(strings.TrimPrefix(inputVal, "/to "), " ", 2)
		if len(parts) < 2 {
			m.status = "Uso: /to <número> <mensagem>"
			return nil
		}
		targetPhone := parts[0]
		text := parts[1]

		targetJID, err := whatsapp.ParseTargetJID(targetPhone)
		if err != nil {
			m.status = "Número inválido: " + err.Error()
			return nil
		}

		return m.sendMessageCmd(targetJID, text)
	}

	if strings.HasPrefix(inputVal, "/new ") {
		args := strings.TrimSpace(strings.TrimPrefix(inputVal, "/new "))
		parts := strings.SplitN(args, " ", 2)
		phone := parts[0]
		targetJID, err := whatsapp.ParseTargetJID(phone)
		if err != nil {
			m.status = "Número inválido: " + err.Error()
			return nil
		}

		chatName := targetJID.User
		if len(parts) > 1 && strings.TrimSpace(parts[1]) != "" {
			chatName = strings.TrimSpace(parts[1])
		}

		isGroup := strings.HasSuffix(targetJID.String(), "@g.us")
		newChat := &db.Chat{
			JID:             targetJID.String(),
			Name:            chatName,
			IsGroup:         isGroup,
			LastMessage:     "",
			LastMessageTime: time.Now(),
		}
		_ = m.store.UpsertChat(newChat)
		m.chats = append([]*db.Chat{newChat}, m.chats...)
		if isGroup && m.activeTab == 0 {
			m.activeTab = 1
		} else if !isGroup && m.activeTab == 1 {
			m.activeTab = 0
		}
		m.selectedChatIdx = 0
		return m.selectChat(0, true)
	}

	if strings.HasPrefix(inputVal, "/name ") || strings.HasPrefix(inputVal, "/rename ") {
		newName := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(inputVal, "/name "), "/rename "))
		if newName == "" {
			m.status = "Uso: /name <novo nome>"
			return nil
		}
		if m.activeChat == nil {
			m.status = "Nenhuma conversa selecionada para renomear"
			return nil
		}
		_ = m.store.UpdateChatName(m.activeChat.JID, newName)
		m.activeChat.Name = newName
		found := false
		for _, c := range m.chats {
			if c.JID == m.activeChat.JID {
				c.Name = newName
				found = true
				break
			}
		}
		if !found && db.HasKnownName(newName, m.activeChat.JID) {
			m.chats = append([]*db.Chat{m.activeChat}, m.chats...)
		}
		m.status = "Contato renomeado para: " + newName
		return nil
	}

	if inputVal == "/find" || inputVal == "/search" || inputVal == "/s" {
		return m.enterSearchMode("")
	}

	if strings.HasPrefix(inputVal, "/find ") || strings.HasPrefix(inputVal, "/search ") || strings.HasPrefix(inputVal, "/s ") {
		query := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(inputVal, "/find "), "/search "), "/s "))
		if query == "" {
			return m.enterSearchMode("")
		}
		matches := SearchContactsAndChats(query, m.chats, m.contacts)
		if len(matches) == 0 {
			m.status = fmt.Sprintf("Nenhuma conversa encontrada para '%s'", query)
			return nil
		}
		if len(matches) == 1 {
			m.status = fmt.Sprintf("Conversa selecionada: %s", matches[0].Name)
			return m.openOrMaterializeChat(matches[0])
		}
		m.status = fmt.Sprintf("%d contatos encontrados para '%s' — use ↑/↓ e Enter", len(matches), query)
		return m.enterSearchMode(query)
	}

	if inputVal == "/archive" || inputVal == "/arquivar" {
		if m.activeChat == nil {
			m.status = "Nenhuma conversa selecionada para arquivar"
			return nil
		}
		if m.activeChat.IsArchived {
			m.status = "Esta conversa já está arquivada"
			return nil
		}
		targetJID, err := types.ParseJID(m.activeChat.JID)
		if err != nil {
			m.status = "JID inválido: " + err.Error()
			return nil
		}
		chatName := m.activeChat.Name
		m.activeChat.IsArchived = true
		for _, c := range m.chats {
			if c.JID == m.activeChat.JID {
				c.IsArchived = true
				break
			}
		}
		if err := m.client.SetChatArchived(targetJID, true); err != nil {
			m.status = fmt.Sprintf("Erro ao arquivar %s: %v", chatName, err)
		} else {
			m.status = fmt.Sprintf("Conversa '%s' arquivada", chatName)
		}
		return nil
	}

	if inputVal == "/unarchive" || inputVal == "/desarquivar" {
		if m.activeChat == nil {
			m.status = "Nenhuma conversa selecionada para desarquivar"
			return nil
		}
		if !m.activeChat.IsArchived {
			m.status = "Esta conversa não está arquivada"
			return nil
		}
		targetJID, err := types.ParseJID(m.activeChat.JID)
		if err != nil {
			m.status = "JID inválido: " + err.Error()
			return nil
		}
		chatName := m.activeChat.Name
		m.activeChat.IsArchived = false
		for _, c := range m.chats {
			if c.JID == m.activeChat.JID {
				c.IsArchived = false
				break
			}
		}
		if err := m.client.SetChatArchived(targetJID, false); err != nil {
			m.status = fmt.Sprintf("Erro ao desarquivar %s: %v", chatName, err)
		} else {
			m.status = fmt.Sprintf("Conversa '%s' desarquivada", chatName)
		}
		return nil
	}

	if inputVal == "/reconnect" || inputVal == "/reconectar" || inputVal == "/connect" {
		return m.triggerReconnect()
	}

	if inputVal == "/more" || inputVal == "/load" || inputVal == "/reload" || inputVal == "/sync" {
		return m.triggerLoadOlderMessages()
	}

	if inputVal == "/cancel" || inputVal == "/cancelar" {
		cancelled := false
		if m.pendingMedia != nil {
			m.clearPendingMedia()
			cancelled = true
		}
		if m.replyingTo != nil {
			m.clearReply()
			cancelled = true
		}
		if cancelled {
			if m.status != "Conectado" && !strings.HasPrefix(m.status, "Erro") && !strings.HasPrefix(m.status, "Desconectado") && !strings.HasPrefix(m.status, "Falha") {
				m.status = "Conectado"
			}
		} else {
			m.status = "Nenhuma resposta ativa ou anexo pendente para cancelar"
		}
		return nil
	}

	if matchSlashCommand(inputVal, "/img", "/image", "/foto", "/photo") {
		return m.handleSendMediaCommand(inputVal, components.PickerModeImage)
	}

	if matchSlashCommand(inputVal, "/sticker", "/fig", "/figurinha", "/stk") {
		return m.handleSendMediaCommand(inputVal, components.PickerModeSticker)
	}

	if matchSlashCommand(inputVal, "/video", "/vid") {
		return m.handleSendMediaCommand(inputVal, components.PickerModeVideo)
	}

	if matchSlashCommand(inputVal, "/gif") {
		return m.handleSendMediaCommand(inputVal, components.PickerModeGIF)
	}

	if matchSlashCommand(inputVal, "/attach", "/send", "/enviar", "/anexar") {
		return m.handleSendMediaCommand(inputVal, components.PickerModeAuto)
	}

	if matchSlashCommand(inputVal, "/clip", "/colar-midia") {
		return m.handleClipCommand(inputVal)
	}

	if inputVal == "/r" || inputVal == "/reply" || inputVal == "/responder" ||
		strings.HasPrefix(inputVal, "/r ") ||
		strings.HasPrefix(inputVal, "/reply ") ||
		strings.HasPrefix(inputVal, "/responder ") {
		return m.handleReplyCommand(inputVal)
	}

	if inputVal == "/copy" || inputVal == "/cp" || inputVal == "/copiar" ||
		strings.HasPrefix(inputVal, "/copy ") ||
		strings.HasPrefix(inputVal, "/cp ") ||
		strings.HasPrefix(inputVal, "/copiar ") {
		return m.handleCopyCommand(inputVal)
	}

	if inputVal == "/ver" || inputVal == "/open" || inputVal == "/abrir" || inputVal == "/view" || inputVal == "/media" ||
		strings.HasPrefix(inputVal, "/ver ") ||
		strings.HasPrefix(inputVal, "/open ") ||
		strings.HasPrefix(inputVal, "/abrir ") ||
		strings.HasPrefix(inputVal, "/view ") ||
		strings.HasPrefix(inputVal, "/media ") {
		return m.handleOpenMediaCommand(inputVal)
	}

	if inputVal == "/theme" || inputVal == "/tema" ||
		strings.HasPrefix(inputVal, "/theme ") ||
		strings.HasPrefix(inputVal, "/tema ") {
		return m.handleThemeCommand(inputVal)
	}

	if inputVal == "/help" || inputVal == "/ajuda" || inputVal == "/?" {
		m.status = "Comandos: Ctrl+O ou /attach (/img <arq> [leg] | /sticker <arq|N|r> | /video <arq> [leg] | /gif <arq> | /clip) | Ctrl+R reconectar (/reconnect) | Ctrl+F buscar | /theme [system|whatsapp|list|<nome>] | /ver [N|r] (/open) ou 'o' no histórico | /r [N|r] [msg] | /cancel | /copy [N|r] | /to <núm> <msg> | /find <termo> | /archive | /unarchive | /name <novo nome> | /more (/reload) | /new <núm> | /clear"
		return nil
	}

	if inputVal == "/clear" || inputVal == "/limpar" {
		m.status = "Conectado"
		return nil
	}

	if strings.HasPrefix(inputVal, "/") && !strings.HasPrefix(inputVal, "//") {
		m.status = fmt.Sprintf("Comando desconhecido: %s. Use /help para ver os comandos ou // para enviar com barra.", inputVal)
		return nil
	}
	if strings.HasPrefix(inputVal, "//") {
		inputVal = strings.TrimPrefix(inputVal, "/")
	}

	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada. Use /to <número> <mensagem>."
		return nil
	}

	targetJID, err := types.ParseJID(m.activeChat.JID)
	if err != nil {
		m.status = "JID do chat atual inválido"
		return nil
	}

	replyTarget := m.replyingTo
	if replyTarget != nil {
		m.clearReply()
	}
	return m.sendReplyCmd(targetJID, inputVal, replyTarget)
}

func (m *Model) handleReplyCommand(inputVal string) tea.Cmd {
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para responder"
		return nil
	}
	msgs := m.messages[m.activeChat.JID]
	if len(msgs) == 0 {
		m.status = "Nenhuma mensagem carregada nesta conversa"
		return nil
	}

	trimmed := strings.TrimSpace(inputVal)
	afterPrefix := ""
	for _, pfx := range []string{"/responder", "/reply", "/r"} {
		if trimmed == pfx {
			afterPrefix = ""
			break
		}
		if strings.HasPrefix(trimmed, pfx+" ") || strings.HasPrefix(trimmed, pfx+"\t") || strings.HasPrefix(trimmed, pfx+"\n") {
			afterPrefix = strings.TrimLeft(strings.TrimPrefix(trimmed, pfx), " \t")
			break
		}
	}
	afterPrefix = strings.TrimSpace(afterPrefix)

	var target *db.Message
	var rest string

	if afterPrefix == "" {
		target = msgs[len(msgs)-1]
	} else {
		splitIdx := strings.IndexAny(afterPrefix, " \t\n\r")
		var token string
		if splitIdx < 0 {
			token = afterPrefix
		} else {
			token = afterPrefix[:splitIdx]
			rest = strings.TrimSpace(afterPrefix[splitIdx:])
		}

		tokLower := strings.ToLower(token)
		switch tokLower {
		case "r", "recv", "recebida":
			for i := len(msgs) - 1; i >= 0; i-- {
				if !msgs[i].IsFromMe {
					target = msgs[i]
					break
				}
			}
			if target == nil {
				m.status = "Nenhuma mensagem recebida nesta conversa"
				return nil
			}
		default:
			n, err := strconv.Atoi(tokLower)
			if err != nil || n < 1 {
				m.status = "Uso: /r [N|r] [mensagem] (ex: /r, /r 2, /r r Obrigado!)"
				return nil
			}
			if n > len(msgs) {
				m.status = fmt.Sprintf("Índice inválido: #%d (apenas %d mensagens carregadas)", n, len(msgs))
				return nil
			}
			target = msgs[len(msgs)-n]
		}
	}

	if rest != "" {
		targetJID, err := types.ParseJID(m.activeChat.JID)
		if err != nil {
			m.status = "JID do chat atual inválido"
			return nil
		}
		return m.sendReplyCmd(targetJID, rest, target)
	}

	m.setReplyingTo(target)
	return nil
}

func (m *Model) handleCopyCommand(inputVal string) tea.Cmd {
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para copiar"
		return nil
	}
	msgs := m.messages[m.activeChat.JID]
	if len(msgs) == 0 {
		m.status = "Nenhuma mensagem carregada nesta conversa"
		return nil
	}

	fields := strings.Fields(inputVal)
	arg := ""
	if len(fields) > 1 {
		arg = strings.ToLower(fields[1])
	}

	var target *db.Message
	var label string

	switch arg {
	case "":
		target = msgs[len(msgs)-1]
		label = "Mensagem #1"
	case "r", "recv", "recebida":
		for i := len(msgs) - 1; i >= 0; i-- {
			if !msgs[i].IsFromMe {
				target = msgs[i]
				break
			}
		}
		if target == nil {
			m.status = "Nenhuma mensagem recebida nesta conversa"
			return nil
		}
		label = "Última recebida"
	default:
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 {
			m.status = fmt.Sprintf("Uso: /copy [N|r] (N deve ser >= 1, recebido: %q)", fields[1])
			return nil
		}
		if n > len(msgs) {
			m.status = fmt.Sprintf("Índice inválido: #%d (apenas %d mensagens carregadas)", n, len(msgs))
			return nil
		}
		target = msgs[len(msgs)-n]
		label = fmt.Sprintf("Mensagem #%d", n)
	}

	return m.copyClipboardCmd(target.Text, label)
}

func (m *Model) handleThemeCommand(inputVal string) tea.Cmd {
	fields := strings.Fields(inputVal)
	if len(fields) <= 1 {
		cur := styles.CurrentPalette
		m.status = fmt.Sprintf("🎨 Tema: %s (modo: %s • fonte: %s) | /theme list | system | whatsapp | whatsapp-light | <nome>", cur.Name, m.themeMode, cur.Source)
		return nil
	}

	arg := strings.ToLower(strings.TrimSpace(fields[1]))
	if arg == "list" || arg == "lista" || arg == "ls" {
		available := styles.ListAvailableThemes()
		m.status = fmt.Sprintf("🎨 Temas disponíveis: %s", strings.Join(available, ", "))
		return nil
	}

	wasWatching := m.themeWatchEnabled
	if err := m.SetThemeMode(arg); err != nil {
		m.status = fmt.Sprintf("Erro ao aplicar tema: %v", err)
		return nil
	}

	cur := styles.CurrentPalette
	m.status = fmt.Sprintf("🎨 Tema aplicado: %s (%s)", cur.Name, cur.Source)
	if m.themeWatchEnabled && !wasWatching {
		return tea.Batch(tea.ClearScreen, m.scheduleThemeWatchCmd())
	}
	return tea.ClearScreen
}

func (m *Model) handleOpenMediaCommand(inputVal string) tea.Cmd {
	if m.activeChat == nil {
		m.status = "Nenhuma conversa selecionada para visualizar mídia"
		return nil
	}
	msgs := m.messages[m.activeChat.JID]
	if len(msgs) == 0 {
		m.status = "Nenhuma mensagem carregada nesta conversa"
		return nil
	}

	fields := strings.Fields(inputVal)
	arg := ""
	if len(fields) > 1 {
		arg = strings.ToLower(fields[1])
	}

	var target *db.Message
	switch arg {
	case "":
		for i := len(msgs) - 1; i >= 0; i-- {
			if msgs[i].HasMedia() {
				target = msgs[i]
				break
			}
		}
		if target == nil {
			m.status = "Nenhuma mídia (imagem, figurinha ou vídeo) carregada nesta conversa"
			return nil
		}
	case "r", "recv", "recebida":
		for i := len(msgs) - 1; i >= 0; i-- {
			if !msgs[i].IsFromMe && msgs[i].HasMedia() {
				target = msgs[i]
				break
			}
		}
		if target == nil {
			m.status = "Nenhuma mídia recebida carregada nesta conversa"
			return nil
		}
	default:
		n, err := strconv.Atoi(arg)
		if err != nil || n < 1 {
			m.status = fmt.Sprintf("Uso: /ver [N|r] (N deve ser >= 1, recebido: %q)", fields[1])
			return nil
		}
		if n > len(msgs) {
			m.status = fmt.Sprintf("Índice inválido: #%d (apenas %d mensagens carregadas)", n, len(msgs))
			return nil
		}
		target = msgs[len(msgs)-n]
		if !target.HasMedia() {
			m.status = fmt.Sprintf("Mensagem #%d não contém imagem, figurinha ou vídeo", n)
			return nil
		}
	}

	return m.openMediaMessage(target)
}

func (m *Model) openMediaMessage(target *db.Message) tea.Cmd {
	if target == nil || !target.HasMedia() {
		m.status = "A mensagem selecionada não contém imagem, figurinha ou vídeo"
		return nil
	}
	if m.mediaDownloading[target.ID] {
		m.status = "⏳ Download desta mídia já está em andamento..."
		return nil
	}

	cache := m.mediaCache
	if cache == nil {
		cache = media.NewCache("")
		m.mediaCache = cache
	}
	opener := m.mediaOpener
	if opener == nil {
		opener = media.NewSystemOpener()
		m.mediaOpener = opener
	}

	msgCopy := *target
	chatJID := msgCopy.ChatJID
	if chatJID == "" && m.activeChat != nil {
		chatJID = m.activeChat.JID
	}

	// 1. Verifica cache local primeiro
	if cachedPath, ok := cache.ResolveCachedPath(&msgCopy); ok {
		m.status = "🖼️ Abrindo mídia do cache local..."
		store := m.store
		return func() tea.Msg {
			var thumb []byte
			if len(msgCopy.MediaThumbnail) == 0 {
				if data, err := os.ReadFile(cachedPath); err == nil {
					thumb = media.GenerateThumbnailPNG(data, msgCopy.MediaType, cachedPath)
				}
			}
			if store != nil && (msgCopy.MediaLocalPath != cachedPath || len(thumb) > 0) {
				_ = store.UpdateMessageMediaCache(msgCopy.ID, cachedPath, thumb)
			}
			viewer, err := opener.Open(cachedPath, msgCopy.MediaType, msgCopy.MediaIsAnimated)
			return MsgMediaOpened{
				MessageID:  msgCopy.ID,
				ChatJID:    chatJID,
				LocalPath:  cachedPath,
				Thumbnail:  thumb,
				ViewerName: viewer,
				FromCache:  true,
				Err:        err,
			}
		}
	}

	// 2. Download sob demanda via WhatsApp
	if !msgCopy.CanDownloadMedia() {
		m.status = "Metadados de mídia indisponíveis (mensagem antiga sincronizada antes do suporte a mídias)"
		return nil
	}

	downloader := m.mediaDownloader
	if downloader == nil && m.client != nil {
		downloader = m.client.DownloadMessageMedia
	}
	if downloader == nil {
		m.status = "Cliente WhatsApp indisponível para baixar mídia"
		return nil
	}

	m.mediaDownloading[msgCopy.ID] = true
	switch msgCopy.MediaType {
	case db.MediaTypeImage:
		m.status = "⏳ Baixando foto..."
	case db.MediaTypeSticker:
		m.status = "⏳ Baixando figurinha..."
	case db.MediaTypeVideo:
		m.status = "⏳ Baixando vídeo..."
	default:
		m.status = "⏳ Baixando mídia..."
	}
	if m.activeChat != nil {
		m.clearChatCache(m.activeChat.JID)
		m.refreshViewport()
	}

	store := m.store
	return func() tea.Msg {
		timeout := 60 * time.Second
		if msgCopy.MediaType == db.MediaTypeVideo {
			timeout = 3 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		data, err := downloader(ctx, &msgCopy)
		if err != nil {
			return MsgMediaOpened{
				MessageID: msgCopy.ID,
				ChatJID:   chatJID,
				Err:       err,
			}
		}

		localPath, err := cache.Save(&msgCopy, data)
		if err != nil {
			return MsgMediaOpened{
				MessageID: msgCopy.ID,
				ChatJID:   chatJID,
				Err:       fmt.Errorf("falha ao salvar mídia no cache local: %w", err),
			}
		}

		var thumb []byte
		if len(msgCopy.MediaThumbnail) == 0 {
			thumb = media.GenerateThumbnailPNG(data, msgCopy.MediaType, localPath)
		}
		if store != nil {
			_ = store.UpdateMessageMediaCache(msgCopy.ID, localPath, thumb)
		}

		viewer, err := opener.Open(localPath, msgCopy.MediaType, msgCopy.MediaIsAnimated)
		return MsgMediaOpened{
			MessageID:  msgCopy.ID,
			ChatJID:    chatJID,
			LocalPath:  localPath,
			Thumbnail:  thumb,
			ViewerName: viewer,
			FromCache:  false,
			Err:        err,
		}
	}
}

func (m *Model) pasteClipboardCmd(forSearch bool) tea.Cmd {
	provider := m.clipboard
	return func() tea.Msg {
		if provider == nil {
			return MsgClipboardPasted{ForSearch: forSearch, Err: fmt.Errorf("área de transferência indisponível")}
		}
		text, err := provider.ReadAll()
		if !forSearch && (err != nil || text == "") {
			if imgProvider, ok := provider.(clipboard.ImageProvider); ok {
				if imgData, imgMime, imgErr := imgProvider.ReadImage(); imgErr == nil && len(imgData) > 0 {
					return MsgClipboardImagePasted{
						Data:     imgData,
						MimeType: imgMime,
					}
				}
			}
		}
		return MsgClipboardPasted{
			Text:      text,
			ForSearch: forSearch,
			Err:       err,
		}
	}
}

func (m *Model) copyClipboardCmd(text, label string) tea.Cmd {
	provider := m.clipboard
	preview := clipboardPreview(text, 40)
	return func() tea.Msg {
		if provider == nil {
			return MsgClipboardCopied{Label: label, Preview: preview, Err: fmt.Errorf("área de transferência indisponível")}
		}
		err := provider.WriteAll(text)
		return MsgClipboardCopied{
			Preview: preview,
			Label:   label,
			Err:     err,
		}
	}
}

func clipboardPreview(text string, maxRunes int) string {
	single := strings.ReplaceAll(clipboard.NormalizeLineEndings(text), "\n", " ")
	single = strings.Join(strings.Fields(single), " ")
	runes := []rune(single)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes]) + "..."
	}
	return single
}

func (m *Model) triggerReconnect() tea.Cmd {
	if m.reconnecting {
		m.status = "Reconectando..."
		return nil
	}
	fn := m.reconnectFn
	if fn == nil && m.client != nil {
		fn = m.client.Reconnect
	}
	if fn == nil {
		m.status = "Cliente WhatsApp indisponível para reconectar"
		return nil
	}
	m.reconnecting = true
	m.status = "Reconectando..."
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		return MsgReconnectResult{Err: fn(ctx)}
	}
}

func (m *Model) sendMessageCmd(targetJID types.JID, text string) tea.Cmd {
	return func() tea.Msg {
		msg, err := m.client.SendMessage(targetJID, text)
		return MsgSendResult{
			Message: msg,
			Err:     err,
		}
	}
}

func (m *Model) sendReplyCmd(targetJID types.JID, text string, replyTo *db.Message) tea.Cmd {
	return func() tea.Msg {
		msg, err := m.client.SendReply(targetJID, text, replyTo)
		return MsgSendResult{
			Message: msg,
			Err:     err,
		}
	}
}
