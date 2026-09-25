package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"zap_tui/internal/db"
	"zap_tui/internal/ui/components"
	"zap_tui/internal/ui/views"
	"zap_tui/internal/whatsapp"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"go.mau.fi/whatsmeow/types"
)

const initialMessageLimit = 35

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
	ChatJID  string
	Messages []*db.Message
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
	activeTab       int // 0: Contatos (1 a 1), 1: Grupos, 2: Todos, 3: Arquivados
	selectedChatIdx int
	activeChat      *db.Chat
	messages        map[string][]*db.Message
	renderedCache   map[string]string

	vp    viewport.Model
	input textinput.Model

	width  int
	height int

	client *whatsapp.Client
	store  *db.Store
}

// NewModel inicializa o modelo da interface
func NewModel(client *whatsapp.Client, store *db.Store) *Model {
	ti := textinput.New()
	ti.Placeholder = "Digite uma mensagem ou /help, /to, /find..."
	ti.CharLimit = 2048
	ti.Prompt = "💬 "

	vp := viewport.New(60, 20)

	initialState := StateChat
	status := "Verificando sessão..."
	if !client.HasSavedSession() {
		initialState = StateLogin
		status = "Aguardando geração do QR Code..."
	}

	m := &Model{
		state:         initialState,
		focus:         views.FocusInput,
		status:        status,
		messages:      make(map[string][]*db.Message),
		renderedCache: make(map[string]string),
		vp:            vp,
		input:         ti,
		client:        client,
		store:         store,
		width:         80,
		height:        24,
	}

	ti.Focus()
	return m
}

// Init inicializa os comandos iniciais do Bubble Tea
func (m *Model) Init() tea.Cmd {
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
		return tea.Batch(m.selectChat(0, false), textinput.Blink)
	}

	return textinput.Blink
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

	case whatsapp.MsgQR:
		m.state = StateLogin
		m.qrAscii = msg.AsciiView
		m.status = "Aguardando leitura do QR Code"

	case whatsapp.MsgConnected:
		m.state = StateChat
		m.status = "Conectado"
		m.userJID = msg.UserJID.User
		m.userName = msg.PushName

	case whatsapp.MsgDisconnected:
		m.status = "Desconectado: " + msg.Reason

	case whatsapp.MsgLoggedOut:
		m.state = StateLogin
		m.status = "Sessão desconectada: " + msg.Reason
		m.qrAscii = ""

	case whatsapp.MsgChatsLoaded:
		m.chats = msg.Chats
		sort.SliceStable(m.chats, func(i, j int) bool {
			return m.chats[i].LastMessageTime.After(m.chats[j].LastMessageTime)
		})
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

	case MsgLoadedMessages:
		oldCount := len(m.messages[msg.ChatJID])
		m.messages[msg.ChatJID] = msg.Messages
		m.clearChatCache(msg.ChatJID)
		if m.activeChat != nil && m.activeChat.JID == msg.ChatJID {
			m.refreshViewport()
			if oldCount == 0 {
				m.vp.GotoBottom()
			}
			newCount := len(msg.Messages)
			if newCount > oldCount && oldCount > 0 {
				m.status = fmt.Sprintf("Carregadas %d mensagens no total", newCount)
			} else if newCount == oldCount && oldCount > 0 {
				m.status = "Início da conversa alcançado (não há mensagens anteriores)"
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
		found := false
		for _, c := range m.chats {
			if c.JID == msg.JID {
				c.Name = msg.Name
				found = true
				break
			}
		}
		if m.activeChat != nil && m.activeChat.JID == msg.JID {
			m.activeChat.Name = msg.Name
		}
		// Se não estava na lista (número desconhecido que agora ganhou um nome conhecido)
		if !found && db.HasKnownName(msg.Name, msg.JID) {
			if chat, err := m.store.GetChat(msg.JID); err == nil && chat != nil && !chat.IsArchived {
				chat.Name = msg.Name
				m.chats = append([]*db.Chat{chat}, m.chats...)
			}
		}

	case MsgSendResult:
		if msg.Err != nil {
			m.status = fmt.Sprintf("Erro ao enviar: %v", msg.Err)
		} else {
			m.handleOutgoingMessage(msg.Message)
		}

	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit

		case "tab":
			m.cycleFocus(1)
			return m, nil

		case "shift+tab":
			m.cycleFocus(-1)
			return m, nil

		case "esc":
			m.focus = views.FocusList
			m.input.Blur()
			return m, nil
		}

		switch m.focus {
		case views.FocusList:
			switch msg.String() {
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
				}
			case "up", "k":
				if m.selectedChatIdx > 0 {
					m.selectedChatIdx--
					loadCmd := m.selectChat(m.selectedChatIdx, false)
					if loadCmd != nil {
						cmds = append(cmds, loadCmd)
					}
				}
			case "down", "j":
				curChats := m.currentChats()
				if m.selectedChatIdx < len(curChats)-1 {
					m.selectedChatIdx++
					loadCmd := m.selectChat(m.selectedChatIdx, false)
					if loadCmd != nil {
						cmds = append(cmds, loadCmd)
					}
				}
			case "enter":
				curChats := m.currentChats()
				if len(curChats) > 0 {
					loadCmd := m.selectChat(m.selectedChatIdx, true)
					if loadCmd != nil {
						cmds = append(cmds, loadCmd)
					}
					m.focus = views.FocusInput
					cmds = append(cmds, m.input.Focus())
				}
			}

		case views.FocusMessages:
			m.vp, cmd = m.vp.Update(msg)
			cmds = append(cmds, cmd)

		case views.FocusInput:
			if msg.String() == "enter" {
				val := strings.TrimSpace(m.input.Value())
				if val != "" {
					sendCmd := m.handleInputSubmit(val)
					m.input.Reset()
					if sendCmd != nil {
						cmds = append(cmds, sendCmd)
					}
				}
			} else {
				m.input, cmd = m.input.Update(msg)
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
	return views.RenderChatView(
		m.width,
		m.height,
		m.currentChats(),
		m.selectedChatIdx,
		m.activeChat,
		m.vp,
		m.input,
		m.focus,
		m.status,
		m.userName,
		m.userJID,
		m.activeTab,
		contactCount,
		groupCount,
		allCount,
		archivedCount,
	)
}

func (m *Model) cycleFocus(delta int) {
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
}

func (m *Model) updateDimensions() {
	headerHeight := 2
	footerHeight := 2
	bodyHeight := m.height - headerHeight - footerHeight
	if bodyHeight < 6 {
		bodyHeight = 6
	}

	leftWidth := m.width * 28 / 100
	if leftWidth < 26 {
		leftWidth = 26
	}
	if leftWidth > 40 {
		leftWidth = 40
	}
	rightWidth := m.width - leftWidth

	vpHeight := bodyHeight - 6
	if vpHeight < 2 {
		vpHeight = 2
	}
	vpWidth := rightWidth - 4
	if vpWidth < 10 {
		vpWidth = 10
	}

	m.vp.Width = vpWidth
	m.vp.Height = vpHeight
	m.input.Width = vpWidth - 4

	m.refreshViewport()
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
	m.selectedChatIdx = idx
	m.activeChat = curChats[idx]
	chatJID := m.activeChat.JID

	if enterChat {
		m.client.SetActiveChat(chatJID)
		m.activeChat.UnreadCount = 0
		go func(target string) {
			_ = m.store.ResetUnread(target)
		}(chatJID)
	}

	// Se as mensagens já estiverem carregadas em memória, renderiza instantaneamente
	if _, ok := m.messages[chatJID]; ok {
		m.refreshViewport()
		m.vp.GotoBottom()
		return nil
	}

	// Se não estiver em memória, carrega em background sem travar a navegação
	m.vp.SetContent("Carregando mensagens...")
	return m.loadMessagesCmd(chatJID, initialMessageLimit)
}

func (m *Model) loadMessagesCmd(chatJID string, limit int) tea.Cmd {
	return func() tea.Msg {
		msgs, err := m.store.GetMessages(chatJID, limit)
		if err != nil {
			return MsgLoadedMessages{ChatJID: chatJID, Messages: nil}
		}
		return MsgLoadedMessages{ChatJID: chatJID, Messages: msgs}
	}
}

func (m *Model) refreshViewport() {
	if m.activeChat == nil {
		m.vp.SetContent("Selecione uma conversa na barra lateral ou use /to <número> <mensagem>.")
		return
	}

	cacheKey := fmt.Sprintf("%s:%d", m.activeChat.JID, m.vp.Width)
	if cached, ok := m.renderedCache[cacheKey]; ok {
		m.vp.SetContent(cached)
		return
	}

	msgs := m.messages[m.activeChat.JID]
	rendered := components.RenderMessageHistory(msgs, m.vp.Width, m.activeChat.IsGroup)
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

	if strings.HasPrefix(inputVal, "/find ") || strings.HasPrefix(inputVal, "/search ") || strings.HasPrefix(inputVal, "/s ") {
		query := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(inputVal, "/find "), "/search "), "/s "))
		if query == "" {
			m.status = "Uso: /find <nome ou número>"
			return nil
		}
		queryLower := strings.ToLower(query)
		var foundChat *db.Chat
		for _, c := range m.chats {
			if strings.Contains(strings.ToLower(c.Name), queryLower) || strings.Contains(strings.ToLower(c.JID), queryLower) {
				foundChat = c
				break
			}
		}
		if foundChat == nil {
			m.status = fmt.Sprintf("Nenhuma conversa encontrada para '%s'", query)
			return nil
		}

		if foundChat.IsArchived {
			m.activeTab = 3
		} else if foundChat.IsGroup && m.activeTab == 0 {
			m.activeTab = 1
		} else if !foundChat.IsGroup && m.activeTab == 1 {
			m.activeTab = 0
		}

		curChats := m.currentChats()
		for i, c := range curChats {
			if c.JID == foundChat.JID {
				m.selectedChatIdx = i
				m.status = fmt.Sprintf("Conversa selecionada: %s", foundChat.Name)
				return m.selectChat(i, true)
			}
		}
		if foundChat.IsArchived {
			m.activeTab = 3
		} else {
			m.activeTab = 2
		}
		curChats = m.currentChats()
		for i, c := range curChats {
			if c.JID == foundChat.JID {
				m.selectedChatIdx = i
				m.status = fmt.Sprintf("Conversa selecionada: %s", foundChat.Name)
				return m.selectChat(i, true)
			}
		}
		return nil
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

	if inputVal == "/more" || inputVal == "/load" {
		if m.activeChat == nil {
			m.status = "Nenhuma conversa selecionada para carregar histórico"
			return nil
		}
		curLimit := len(m.messages[m.activeChat.JID])
		newLimit := curLimit + 35
		m.status = "Carregando mensagens anteriores..."
		return m.loadMessagesCmd(m.activeChat.JID, newLimit)
	}

	if inputVal == "/help" || inputVal == "/ajuda" || inputVal == "/?" {
		m.status = "Comandos: /to <núm> <msg> | /find <termo> | /archive | /unarchive | /name <novo nome> | /more | /new <núm> | /clear"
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

	return m.sendMessageCmd(targetJID, inputVal)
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
