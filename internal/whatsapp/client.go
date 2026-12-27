package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"zap_tui/internal/db"

	_ "modernc.org/sqlite"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waHistorySync"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

// Client encapsula a conexão com o WhatsApp e a sincronização local
type Client struct {
	cli           *whatsmeow.Client
	container     *sqlstore.Container
	store         *db.Store
	dispatcher    func(any)
	logger        waLog.Logger
	loggerCleanup func()

	mu            sync.RWMutex
	activeChatJID string
	connected     bool
	connectWaitCh chan error
}

// NewClient cria e configura uma instância do cliente whatsmeow integrada ao SQLite
func NewClient(dbPath, logFile string, storeDB *db.Store, dispatcher func(any)) (*Client, error) {
	logger, cleanup, err := NewLogger(logFile, "WhatsApp")
	if err != nil {
		return nil, fmt.Errorf("falha ao inicializar logger: %w", err)
	}

	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", dbPath)
	container, err := sqlstore.New(context.Background(), "sqlite", dsn, logger)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("falha ao inicializar armazenamento whatsmeow: %w", err)
	}

	deviceStore, err := container.GetFirstDevice(context.Background())
	if err != nil {
		_ = container.Close()
		cleanup()
		return nil, fmt.Errorf("falha ao buscar dispositivo no banco: %w", err)
	}

	if deviceStore == nil {
		deviceStore = container.NewDevice()
	}

	cli := whatsmeow.NewClient(deviceStore, logger)
	cli.EnableAutoReconnect = true
	cli.InitialAutoReconnect = true

	c := &Client{
		cli:           cli,
		container:     container,
		store:         storeDB,
		dispatcher:    dispatcher,
		logger:        logger,
		loggerCleanup: cleanup,
	}

	cli.AddEventHandler(c.handleEvent)

	return c, nil
}

// HasSavedSession verifica se já existe uma sessão pareada previamente
func (c *Client) HasSavedSession() bool {
	return c.cli.Store.ID != nil
}

func (c *Client) notifyConnectWait(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.connectWaitCh != nil {
		select {
		case c.connectWaitCh <- err:
		default:
		}
		c.connectWaitCh = nil
	}
}

// IsConnected informa se o socket do whatsmeow está conectado e autenticado no momento
func (c *Client) IsConnected() bool {
	c.mu.RLock()
	cli := c.cli
	c.mu.RUnlock()
	return cli != nil && cli.IsConnected() && cli.IsLoggedIn()
}

// Reconnect fecha qualquer socket antigo/travado e inicia uma nova conexão com o WhatsApp
func (c *Client) Reconnect(ctx context.Context) error {
	c.mu.RLock()
	cli := c.cli
	c.mu.RUnlock()
	if cli == nil {
		return fmt.Errorf("cliente WhatsApp não inicializado")
	}

	cli.Disconnect()
	c.mu.Lock()
	c.connected = false
	c.mu.Unlock()

	if cli.Store == nil || cli.Store.Deleted {
		if c.container == nil {
			return fmt.Errorf("armazenamento WhatsApp não inicializado")
		}
		deviceStore := c.container.NewDevice()
		newCli := whatsmeow.NewClient(deviceStore, c.logger)
		newCli.EnableAutoReconnect = true
		newCli.InitialAutoReconnect = true
		newCli.AddEventHandler(c.handleEvent)
		c.mu.Lock()
		c.cli = newCli
		c.mu.Unlock()
		cli = newCli
	}

	if cli.Store.ID == nil {
		return c.Connect(context.Background())
	}

	waitCh := make(chan error, 1)
	c.mu.Lock()
	c.connectWaitCh = waitCh
	c.mu.Unlock()

	cli.InitialAutoReconnect = false
	defer func() {
		cli.InitialAutoReconnect = true
	}()

	if err := cli.Connect(); err != nil && !errors.Is(err, whatsmeow.ErrAlreadyConnected) {
		c.mu.Lock()
		if c.connectWaitCh == waitCh {
			c.connectWaitCh = nil
		}
		c.mu.Unlock()
		return fmt.Errorf("falha ao reconectar sessão salva: %w", err)
	}

	if cli.IsLoggedIn() {
		c.mu.Lock()
		if c.connectWaitCh == waitCh {
			c.connectWaitCh = nil
		}
		c.mu.Unlock()
		return nil
	}

	select {
	case err := <-waitCh:
		return err
	case <-ctx.Done():
		c.mu.Lock()
		if c.connectWaitCh == waitCh {
			c.connectWaitCh = nil
		}
		c.mu.Unlock()
		return fmt.Errorf("tempo limite aguardando confirmação do servidor WhatsApp")
	}
}

// SetActiveChat define qual chat está visualizado no momento para evitar notificações indevidas
func (c *Client) SetActiveChat(chatJID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activeChatJID = chatJID
	if c.store != nil && chatJID != "" {
		_ = c.store.ResetUnread(chatJID)
	}
}

// Connect inicia a conexão com o WhatsApp. Se não houver sessão, escuta o canal de QR Code
func (c *Client) Connect(ctx context.Context) error {
	if c.cli.Store.ID == nil {
		// Não pareado: precisa exibir o QR Code
		qrChan, err := c.cli.GetQRChannel(ctx)
		if err != nil {
			return fmt.Errorf("falha ao obter canal de qr code: %w", err)
		}

		err = c.cli.Connect()
		if err != nil {
			return fmt.Errorf("falha ao conectar cliente whatsapp: %w", err)
		}

		go func() {
			for item := range qrChan {
				switch item.Event {
				case "code":
					ascii := GenerateQRAscii(item.Code)
					c.dispatch(MsgQR{
						Code:      item.Code,
						AsciiView: ascii,
					})
				case "success":
					// Sucesso tratado automaticamente no evento Connected
				case "timeout":
					c.dispatch(MsgError{Err: fmt.Errorf("tempo limite do QR code expirado")})
				case "error":
					c.dispatch(MsgError{Err: item.Error})
				}
			}
		}()
	} else {
		// Já pareado: conectar diretamente
		if err := c.cli.Connect(); err != nil {
			return fmt.Errorf("falha ao reconectar sessão salva: %w", err)
		}
	}

	return nil
}

func (c *Client) dispatch(msg any) {
	if c.dispatcher != nil {
		c.dispatcher(msg)
	}
}

func (c *Client) dispatchContacts() {
	if c.store == nil {
		return
	}
	contacts, err := c.store.GetContacts()
	if err == nil && len(contacts) > 0 {
		c.dispatch(MsgContactsLoaded{Contacts: contacts})
	}
}

// handleEvent intercepta todos os eventos de rede do whatsmeow
func (c *Client) handleEvent(rawEvt any) {
	switch evt := rawEvt.(type) {
	case *events.Connected:
		c.mu.Lock()
		c.connected = true
		c.mu.Unlock()
		c.notifyConnectWait(nil)

		userJID := types.EmptyJID
		if c.cli.Store.ID != nil {
			userJID = *c.cli.Store.ID
		}

		c.dispatch(MsgConnected{
			UserJID:  userJID,
			PushName: c.cli.Store.PushName,
		})

		// Sincronizar contatos e grupos iniciais em background
		go c.syncInitialData()

	case *events.PushName:
		if evt.NewPushName != "" && !db.IsBroadcastOrStatus(evt.JID.String()) {
			_, _, _ = c.cli.Store.Contacts.PutPushName(context.Background(), evt.JID, evt.NewPushName)
			_ = c.store.UpdateChatName(evt.JID.String(), evt.NewPushName)
			c.dispatch(MsgContactUpdated{JID: evt.JID.String(), Name: evt.NewPushName})
		}

	case *events.Contact:
		if evt.Action != nil && !db.IsBroadcastOrStatus(evt.JID.String()) {
			name := evt.Action.GetFullName()
			if name == "" {
				name = evt.Action.GetFirstName()
			}
			if name != "" {
				_ = c.cli.Store.Contacts.PutContactName(context.Background(), evt.JID, name, evt.Action.GetFirstName())
				_ = c.store.UpdateChatName(evt.JID.String(), name)
				c.dispatch(MsgContactUpdated{JID: evt.JID.String(), Name: name})
			}
		}

	case *events.Disconnected:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		c.notifyConnectWait(fmt.Errorf("servidor fechou a conexão WebSocket"))
		c.dispatch(MsgDisconnected{Reason: "Conexão perdida com os servidores do WhatsApp"})

	case *events.StreamReplaced:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		c.notifyConnectWait(fmt.Errorf("sessão substituída em outro acesso"))
		c.dispatch(MsgDisconnected{Reason: "Sessão substituída em outro acesso"})

	case *events.KeepAliveTimeout:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		c.dispatch(MsgDisconnected{Reason: "Tempo limite de conexão (keep-alive)"})

	case *events.KeepAliveRestored:
		c.mu.Lock()
		c.connected = true
		c.mu.Unlock()
		c.notifyConnectWait(nil)

		userJID := types.EmptyJID
		pushName := ""
		if c.cli != nil && c.cli.Store != nil {
			if c.cli.Store.ID != nil {
				userJID = *c.cli.Store.ID
			}
			pushName = c.cli.Store.PushName
		}

		c.dispatch(MsgConnected{
			UserJID:  userJID,
			PushName: pushName,
		})

	case *events.ConnectFailure:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		desc := evt.PermanentDisconnectDescription()
		c.notifyConnectWait(fmt.Errorf("falha de autenticação (%s)", desc))
		c.dispatch(MsgDisconnected{Reason: desc})

	case *events.ClientOutdated:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		c.notifyConnectWait(fmt.Errorf("versão do WhatsApp desatualizada (ClientOutdated — atualize o whatsmeow)"))
		c.dispatch(MsgDisconnected{Reason: "Cliente WhatsApp desatualizado (ClientOutdated)"})

	case *events.StreamError:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		c.notifyConnectWait(fmt.Errorf("erro de stream WhatsApp (código %s)", evt.Code))
		c.dispatch(MsgDisconnected{Reason: fmt.Sprintf("Erro de stream (%s)", evt.Code)})

	case *events.TemporaryBan:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		c.notifyConnectWait(fmt.Errorf("conta temporariamente suspensa (%s)", evt.String()))
		c.dispatch(MsgDisconnected{Reason: "Conta temporariamente suspensa"})

	case *events.LoggedOut:
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
		desc := evt.PermanentDisconnectDescription()
		c.notifyConnectWait(fmt.Errorf("sessão desconectada (%s)", desc))
		c.dispatch(MsgLoggedOut{Reason: desc})

	case *events.HistorySync:
		go c.handleHistorySync(evt.Data)

	case *events.Archive:
		if evt.Action != nil && !db.IsBroadcastOrStatus(evt.JID.String()) {
			archived := evt.Action.GetArchived()
			_ = c.store.UpdateChatArchived(evt.JID.String(), archived)
			c.dispatch(MsgChatArchived{JID: evt.JID.String(), Archived: archived})
		}

	case *events.Message:
		if !db.IsBroadcastOrStatus(evt.Info.Chat.String()) {
			c.handleIncomingMessage(evt)
		}
	}
}

// syncInitialData carrega contatos e grupos salvos e emite a lista para a TUI
func (c *Client) syncInitialData() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// 0. Sincroniza status arquivado do whatsmeow_chat_settings se disponível
	_ = c.store.SyncArchivedFromSettings()

	// Inicia a sincronização de patches de AppState (onde a agenda e contatos são sincronizados)
	go func() {
		ctxSync, cancelSync := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancelSync()
		for _, patch := range appstate.AllPatchNames {
			_ = c.cli.FetchAppState(ctxSync, patch, false, false)
		}
		if syncedContacts, err := c.cli.Store.Contacts.GetAllContacts(ctxSync); err == nil {
			for jid, info := range syncedContacts {
				name := info.FullName
				if name == "" {
					name = info.BusinessName
				}
				if name == "" {
					name = info.PushName
				}
				if name == "" {
					name = info.FirstName
				}
				if name != "" && db.HasKnownName(name, jid.String()) {
					_ = c.store.UpdateChatName(jid.String(), name)
				}
			}
		}
		c.dispatchContacts()
	}()

	// 0. Mescla contatos e mensagens duplicados de @lid para números @s.whatsapp.net
	_ = c.store.ConsolidateLIDChats()

	var chatsBatch []*db.Chat

	// 1. Carregar grupos conhecidos (apenas os que possuem nome legível conhecido)
	groups, err := c.cli.GetJoinedGroups(ctx)
	if err == nil {
		for _, g := range groups {
			if g.Name != "" && db.HasKnownName(g.Name, g.JID.String()) {
				chatsBatch = append(chatsBatch, &db.Chat{
					JID:             g.JID.String(),
					Name:            g.Name,
					LastMessageTime: g.GroupCreated,
					IsGroup:         true,
				})
			}
		}
	}

	if len(chatsBatch) > 0 {
		_ = c.store.UpsertChatsBatch(chatsBatch)
	}

	// 2. Atualizar nomes dos contatos conhecidos nas conversas locais existentes
	contacts, err := c.cli.Store.Contacts.GetAllContacts(ctx)
	if err == nil {
		for jid, info := range contacts {
			name := info.FullName
			if name == "" {
				name = info.BusinessName
			}
			if name == "" {
				name = info.PushName
			}
			if name == "" {
				name = info.FirstName
			}
			// Atualiza o nome somente se for um nome legível conhecido
			if name != "" && db.HasKnownName(name, jid.String()) {
				_ = c.store.UpdateChatName(jid.String(), name)
			}
		}
	}

	// 3. Re-consolida e emite lista atualizada de conversas locais filtradas e ordenadas
	_ = c.store.ConsolidateLIDChats()
	_ = c.store.SyncChatTimestamps()
	chats, err := c.store.GetAllChats()
	if err == nil && len(chats) > 0 {
		c.dispatch(MsgChatsLoaded{Chats: chats})
	}
	c.dispatchContacts()
}

// handleHistorySync processa blocos de sincronização de histórico do WhatsApp
func (c *Client) handleHistorySync(sync *waHistorySync.HistorySync) {
	if sync == nil {
		return
	}

	// 1. Processar nomes da agenda de contatos sincronizados pelo celular
	for _, ic := range sync.GetInlineContacts() {
		pnJIDStr := ic.GetPnJID()
		if pnJIDStr == "" {
			continue
		}
		jid, err := types.ParseJID(pnJIDStr)
		if err != nil {
			continue
		}
		name := ic.GetFullName()
		if name == "" {
			name = ic.GetFirstName()
		}
		if name != "" {
			_ = c.cli.Store.Contacts.PutContactName(context.Background(), jid, name, ic.GetFirstName())
			_ = c.store.UpdateChatName(jid.String(), name)
			c.dispatch(MsgContactUpdated{JID: jid.String(), Name: name})
		}
	}

	// 2. Processar nomes de perfil (Pushnames) recebidos
	for _, pn := range sync.GetPushnames() {
		idStr := pn.GetID()
		pushName := pn.GetPushname()
		if idStr == "" || pushName == "" {
			continue
		}
		jid, err := types.ParseJID(idStr)
		if err != nil {
			continue
		}
		_, _, _ = c.cli.Store.Contacts.PutPushName(context.Background(), jid, pushName)
		_ = c.store.UpdateChatName(jid.String(), pushName)
		c.dispatch(MsgContactUpdated{JID: jid.String(), Name: pushName})
	}

	var msgsBatch []*db.Message
	var chatsBatch []*db.Chat
	syncedChats := make(map[string]struct{})

	for _, conv := range sync.GetConversations() {
		chatJIDStr := conv.GetID()
		if db.IsBroadcastOrStatus(chatJIDStr) {
			continue
		}
		chatJID, err := types.ParseJID(chatJIDStr)
		if err != nil {
			continue
		}

		chatName := conv.GetName()
		if chatName == "" {
			chatName = c.ResolveContactName(chatJID)
		}

		var lastMsgText string
		var lastMsgTime time.Time

		for _, historyMsg := range conv.GetMessages() {
			webMsg := historyMsg.GetMessage()
			if webMsg == nil {
				continue
			}

			evtMsg, err := c.cli.ParseWebMessage(chatJID, webMsg)
			if err != nil || evtMsg == nil {
				continue
			}

			text := extractText(evtMsg.Message)
			if text == "" {
				continue
			}

			ts := evtMsg.Info.Timestamp
			if ts.After(lastMsgTime) {
				lastMsgTime = ts
				lastMsgText = text
			}

			senderName := evtMsg.Info.PushName
			if senderName == "" {
				senderName = c.ResolveContactName(evtMsg.Info.Sender)
			}
			if evtMsg.Info.IsFromMe {
				senderName = "Você"
			}

			replyID, replySender, replyText := c.extractReplyMetadata(evtMsg.Message)

			msg := &db.Message{
				ID:            evtMsg.Info.ID,
				ChatJID:       chatJID.String(),
				SenderJID:     evtMsg.Info.Sender.String(),
				SenderName:    senderName,
				Text:          text,
				Timestamp:     ts,
				IsFromMe:      evtMsg.Info.IsFromMe,
				Status:        "DELIVERED",
				ReplyToID:     replyID,
				ReplyToSender: replySender,
				ReplyToText:   replyText,
			}
			populateMediaMetadata(msg, evtMsg.Message)
			msgsBatch = append(msgsBatch, msg)
			syncedChats[c.store.CanonicalizeJID(chatJID.String())] = struct{}{}
		}

		if lastMsgTime.IsZero() {
			if conv.GetConversationTimestamp() > 0 {
				lastMsgTime = time.Unix(int64(conv.GetConversationTimestamp()), 0)
			}
		}

		chatsBatch = append(chatsBatch, &db.Chat{
			JID:             chatJID.String(),
			Name:            chatName,
			LastMessage:     lastMsgText,
			LastMessageTime: lastMsgTime,
			IsGroup:         chatJID.Server == types.GroupServer,
			IsArchived:      conv.GetArchived(),
		})
	}

	// Grava mensagens e conversas em batch único
	if len(msgsBatch) > 0 {
		_ = c.store.SaveMessagesBatch(msgsBatch)
	}
	if len(chatsBatch) > 0 {
		_ = c.store.UpsertChatsBatch(chatsBatch)
	}

	// Sincroniza timestamps com as mensagens reais para ordenar pelos mais recentes
	_ = c.store.SyncChatTimestamps()

	if len(syncedChats) > 0 {
		chatJIDs := make([]string, 0, len(syncedChats))
		for jid := range syncedChats {
			chatJIDs = append(chatJIDs, jid)
		}
		c.dispatch(MsgHistorySynced{
			ChatJIDs:   chatJIDs,
			IsOnDemand: sync.GetSyncType() == waHistorySync.HistorySync_ON_DEMAND,
		})
	}

	// Recarrega conversas para a UI
	chats, err := c.store.GetAllChats()
	if err == nil {
		c.dispatch(MsgChatsLoaded{Chats: chats})
	}
	c.dispatchContacts()
}

// handleIncomingMessage trata mensagens em tempo real recebidas de outros ou de seus próprios dispositivos
func (c *Client) handleIncomingMessage(evt *events.Message) {
	if db.IsBroadcastOrStatus(evt.Info.Chat.String()) {
		return
	}
	text := extractText(evt.Message)
	if text == "" {
		return
	}

	chatJID := c.store.CanonicalizeJID(evt.Info.Chat.String())
	senderJID := c.store.CanonicalizeJID(evt.Info.Sender.String())

	senderName := evt.Info.PushName
	if senderName != "" {
		_, _, _ = c.cli.Store.Contacts.PutPushName(context.Background(), evt.Info.Sender, senderName)
		if !evt.Info.IsGroup && !evt.Info.IsFromMe {
			_ = c.store.UpdateChatName(chatJID, senderName)
			c.dispatch(MsgContactUpdated{JID: chatJID, Name: senderName})
		}
	} else {
		senderName = c.ResolveContactName(evt.Info.Sender)
	}
	if evt.Info.IsFromMe {
		senderName = "Você"
	}

	c.mu.RLock()
	isCurrentChat := (c.activeChatJID == chatJID || c.store.CanonicalizeJID(c.activeChatJID) == chatJID)
	c.mu.RUnlock()

	replyID, replySender, replyText := c.extractReplyMetadata(evt.Message)

	msg := &db.Message{
		ID:            evt.Info.ID,
		ChatJID:       chatJID,
		SenderJID:     senderJID,
		SenderName:    senderName,
		Text:          text,
		Timestamp:     evt.Info.Timestamp,
		IsFromMe:      evt.Info.IsFromMe,
		Status:        "DELIVERED",
		ReplyToID:     replyID,
		ReplyToSender: replySender,
		ReplyToText:   replyText,
	}
	populateMediaMetadata(msg, evt.Message)

	_ = c.store.SaveMessage(msg)
	_ = c.store.UpdateChatLastMessage(chatJID, senderName, text, evt.Info.Timestamp, !evt.Info.IsFromMe, isCurrentChat)

	c.dispatch(MsgNewMessage{Message: msg})
}

// BuildReplyContextInfo constrói o ContextInfo para responder citando replyTo (retorna nil se replyTo for nil ou sem ID).
func BuildReplyContextInfo(to types.JID, myID *types.JID, replyTo *db.Message) *waE2E.ContextInfo {
	if replyTo == nil || strings.TrimSpace(replyTo.ID) == "" {
		return nil
	}

	participantJID := ""
	if replyTo.IsFromMe {
		if myID != nil && !myID.IsEmpty() {
			participantJID = myID.ToNonAD().String()
		}
	} else {
		if replyTo.SenderJID != "" {
			if parsed, err := types.ParseJID(replyTo.SenderJID); err == nil && parsed.Server != types.GroupServer {
				participantJID = parsed.ToNonAD().String()
			}
		}
		if participantJID == "" && to.Server != types.GroupServer {
			participantJID = to.ToNonAD().String()
		}
	}

	ctxInfo := &waE2E.ContextInfo{
		StanzaID: proto.String(replyTo.ID),
		QuotedMessage: &waE2E.Message{
			Conversation: proto.String(replyTo.Text),
		},
	}
	if participantJID != "" {
		ctxInfo.Participant = proto.String(participantJID)
	}

	return ctxInfo
}

// BuildOutgoingWhatsAppMessage constrói o payload waE2E.Message para envio normal ou resposta citada.
func BuildOutgoingWhatsAppMessage(text string, to types.JID, myID *types.JID, replyTo *db.Message) *waE2E.Message {
	ctxInfo := BuildReplyContextInfo(to, myID, replyTo)
	if ctxInfo == nil {
		return &waE2E.Message{
			Conversation: proto.String(text),
		}
	}

	return &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:        proto.String(text),
			ContextInfo: ctxInfo,
		},
	}
}

// SendMessage envia uma mensagem de texto pelo whatsmeow e salva no banco local
func (c *Client) SendMessage(to types.JID, text string) (*db.Message, error) {
	return c.SendReply(to, text, nil)
}

func (c *Client) resolveOutgoingReplyFields(to types.JID, replyTo *db.Message) (replyToID, replyToSender, replyToText string) {
	if replyTo != nil && strings.TrimSpace(replyTo.ID) != "" {
		replyToID = replyTo.ID
		replyToText = replyTo.Text
		if replyTo.IsFromMe {
			replyToSender = "Você"
		} else if replyTo.SenderName != "" {
			replyToSender = replyTo.SenderName
		} else if replyTo.SenderJID != "" {
			if parsed, parseErr := types.ParseJID(replyTo.SenderJID); parseErr == nil {
				replyToSender = c.ResolveContactName(parsed)
			}
		} else if to.Server != types.GroupServer {
			replyToSender = c.ResolveContactName(to)
		}
	}
	return replyToID, replyToSender, replyToText
}

// SendReply envia uma mensagem de texto (opcionalmente citando replyTo) pelo whatsmeow e salva no banco local
func (c *Client) SendReply(to types.JID, text string, replyTo *db.Message) (*db.Message, error) {
	if !c.IsConnected() {
		return nil, fmt.Errorf("websocket desconectado — use Ctrl+R ou /reconnect para reconectar")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	waMsg := BuildOutgoingWhatsAppMessage(text, to, c.cli.Store.ID, replyTo)

	resp, err := c.cli.SendMessage(ctx, to, waMsg)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "websocket") {
			return nil, fmt.Errorf("websocket desconectado — use Ctrl+R ou /reconnect para reconectar (%w)", err)
		}
		return nil, fmt.Errorf("erro ao enviar mensagem via whatsmeow: %w", err)
	}

	myJID := ""
	if c.cli.Store.ID != nil {
		myJID = c.cli.Store.ID.String()
	}

	replyToID, replyToSender, replyToText := c.resolveOutgoingReplyFields(to, replyTo)

	msg := &db.Message{
		ID:            resp.ID,
		ChatJID:       to.String(),
		SenderJID:     myJID,
		SenderName:    "Você",
		Text:          text,
		Timestamp:     resp.Timestamp,
		IsFromMe:      true,
		Status:        "SENT",
		ReplyToID:     replyToID,
		ReplyToSender: replyToSender,
		ReplyToText:   replyToText,
	}

	_ = c.store.SaveMessage(msg)
	resolvedName := ""
	if to.Server != types.GroupServer {
		resolvedName = c.ResolveContactName(to)
	}
	_ = c.store.UpdateChatLastMessage(to.String(), resolvedName, text, resp.Timestamp, false, true)

	return msg, nil
}

// Disconnect desconecta a sessão de forma segura
func (c *Client) Disconnect() {
	c.cli.Disconnect()
}

// Close desconecta o cliente e fecha o banco de dados
func (c *Client) Close() {
	c.cli.Disconnect()
	if c.container != nil {
		_ = c.container.Close()
	}
	if c.loggerCleanup != nil {
		c.loggerCleanup()
	}
}

// ParseTargetJID converte uma entrada do usuário (número de telefone ou JID) em um types.JID válido
func ParseTargetJID(input string) (types.JID, error) {
	input = strings.TrimSpace(input)
	if strings.Contains(input, "@") {
		return types.ParseJID(input)
	}

	// Remove caracteres não numéricos comuns (+, -, espaço, parênteses)
	cleaned := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, input)

	if len(cleaned) < 8 {
		return types.EmptyJID, fmt.Errorf("número de telefone inválido: %s", input)
	}

	return types.NewJID(cleaned, types.DefaultUserServer), nil
}

func unwrapMessage(msg *waE2E.Message) *waE2E.Message {
	for i := 0; i < 4 && msg != nil; i++ {
		switch {
		case msg.GetEphemeralMessage().GetMessage() != nil:
			msg = msg.GetEphemeralMessage().GetMessage()
		case msg.GetViewOnceMessage().GetMessage() != nil:
			msg = msg.GetViewOnceMessage().GetMessage()
		case msg.GetViewOnceMessageV2().GetMessage() != nil:
			msg = msg.GetViewOnceMessageV2().GetMessage()
		case msg.GetViewOnceMessageV2Extension().GetMessage() != nil:
			msg = msg.GetViewOnceMessageV2Extension().GetMessage()
		case msg.GetDocumentWithCaptionMessage().GetMessage() != nil:
			msg = msg.GetDocumentWithCaptionMessage().GetMessage()
		default:
			return msg
		}
	}
	return msg
}

func populateMediaMetadata(dst *db.Message, raw *waE2E.Message) {
	if dst == nil || raw == nil {
		return
	}
	msg := unwrapMessage(raw)
	if msg == nil {
		return
	}

	switch {
	case msg.GetImageMessage() != nil:
		img := msg.GetImageMessage()
		mime := img.GetMimetype()
		if mime == "" {
			mime = "image/jpeg"
		}
		dst.MediaType = db.MediaTypeImage
		dst.MediaMimeType = mime
		dst.MediaDirectPath = img.GetDirectPath()
		dst.MediaURL = img.GetURL()
		dst.MediaKey = img.GetMediaKey()
		dst.MediaFileSHA256 = img.GetFileSHA256()
		dst.MediaFileEncSHA256 = img.GetFileEncSHA256()
		dst.MediaFileLength = img.GetFileLength()
		dst.MediaWidth = int(img.GetWidth())
		dst.MediaHeight = int(img.GetHeight())
		dst.MediaThumbnail = img.GetJPEGThumbnail()

	case msg.GetStickerMessage() != nil:
		stk := msg.GetStickerMessage()
		mime := stk.GetMimetype()
		if mime == "" {
			mime = "image/webp"
		}
		dst.MediaType = db.MediaTypeSticker
		dst.MediaMimeType = mime
		dst.MediaDirectPath = stk.GetDirectPath()
		dst.MediaURL = stk.GetURL()
		dst.MediaKey = stk.GetMediaKey()
		dst.MediaFileSHA256 = stk.GetFileSHA256()
		dst.MediaFileEncSHA256 = stk.GetFileEncSHA256()
		dst.MediaFileLength = stk.GetFileLength()
		dst.MediaWidth = int(stk.GetWidth())
		dst.MediaHeight = int(stk.GetHeight())
		dst.MediaIsAnimated = stk.GetIsAnimated()
		dst.MediaThumbnail = stk.GetPngThumbnail()

	case msg.GetVideoMessage() != nil:
		vid := msg.GetVideoMessage()
		mime := vid.GetMimetype()
		if mime == "" {
			mime = "video/mp4"
		}
		dst.MediaType = db.MediaTypeVideo
		dst.MediaMimeType = mime
		dst.MediaDirectPath = vid.GetDirectPath()
		dst.MediaURL = vid.GetURL()
		dst.MediaKey = vid.GetMediaKey()
		dst.MediaFileSHA256 = vid.GetFileSHA256()
		dst.MediaFileEncSHA256 = vid.GetFileEncSHA256()
		dst.MediaFileLength = vid.GetFileLength()
		dst.MediaWidth = int(vid.GetWidth())
		dst.MediaHeight = int(vid.GetHeight())
		dst.MediaSeconds = int(vid.GetSeconds())
		dst.MediaIsAnimated = vid.GetGifPlayback()
		dst.MediaThumbnail = vid.GetJPEGThumbnail()
	}
}

// BuildDownloadableMessage reconstrói uma mensagem baixável do whatsmeow a partir dos metadados salvos em db.Message.
func BuildDownloadableMessage(msg *db.Message) (whatsmeow.DownloadableMessage, error) {
	if msg == nil || !msg.HasMedia() {
		return nil, fmt.Errorf("mensagem não possui mídia para download")
	}
	if msg.MediaDirectPath == "" || len(msg.MediaKey) == 0 {
		return nil, fmt.Errorf("metadados de mídia ausentes: mensagem antiga sincronizada antes do suporte a mídias")
	}

	switch msg.MediaType {
	case db.MediaTypeImage:
		return &waE2E.ImageMessage{
			URL:           proto.String(msg.MediaURL),
			DirectPath:    proto.String(msg.MediaDirectPath),
			MediaKey:      msg.MediaKey,
			FileSHA256:    msg.MediaFileSHA256,
			FileEncSHA256: msg.MediaFileEncSHA256,
			FileLength:    proto.Uint64(msg.MediaFileLength),
			Mimetype:      proto.String(msg.MediaMimeType),
		}, nil
	case db.MediaTypeSticker:
		return &waE2E.StickerMessage{
			URL:           proto.String(msg.MediaURL),
			DirectPath:    proto.String(msg.MediaDirectPath),
			MediaKey:      msg.MediaKey,
			FileSHA256:    msg.MediaFileSHA256,
			FileEncSHA256: msg.MediaFileEncSHA256,
			FileLength:    proto.Uint64(msg.MediaFileLength),
			Mimetype:      proto.String(msg.MediaMimeType),
		}, nil
	case db.MediaTypeVideo:
		return &waE2E.VideoMessage{
			URL:           proto.String(msg.MediaURL),
			DirectPath:    proto.String(msg.MediaDirectPath),
			MediaKey:      msg.MediaKey,
			FileSHA256:    msg.MediaFileSHA256,
			FileEncSHA256: msg.MediaFileEncSHA256,
			FileLength:    proto.Uint64(msg.MediaFileLength),
			Mimetype:      proto.String(msg.MediaMimeType),
		}, nil
	default:
		return nil, fmt.Errorf("tipo de mídia não suportado para download: %q", msg.MediaType)
	}
}

// DownloadMessageMedia baixa os bytes descriptografados de uma imagem, figurinha ou vídeo do WhatsApp.
func (c *Client) DownloadMessageMedia(ctx context.Context, msg *db.Message) ([]byte, error) {
	if c == nil || c.cli == nil || !c.IsConnected() {
		return nil, fmt.Errorf("websocket desconectado — use Ctrl+R ou /reconnect para reconectar antes de baixar a mídia")
	}
	downloadable, err := BuildDownloadableMessage(msg)
	if err != nil {
		return nil, err
	}
	return c.cli.Download(ctx, downloadable)
}

func getContextInfo(msg *waE2E.Message) *waE2E.ContextInfo {
	msg = unwrapMessage(msg)
	if msg == nil {
		return nil
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetContextInfo() != nil {
		return ext.GetContextInfo()
	}
	if img := msg.GetImageMessage(); img != nil && img.GetContextInfo() != nil {
		return img.GetContextInfo()
	}
	if vid := msg.GetVideoMessage(); vid != nil && vid.GetContextInfo() != nil {
		return vid.GetContextInfo()
	}
	if doc := msg.GetDocumentMessage(); doc != nil && doc.GetContextInfo() != nil {
		return doc.GetContextInfo()
	}
	if aud := msg.GetAudioMessage(); aud != nil && aud.GetContextInfo() != nil {
		return aud.GetContextInfo()
	}
	if stk := msg.GetStickerMessage(); stk != nil && stk.GetContextInfo() != nil {
		return stk.GetContextInfo()
	}
	if loc := msg.GetLocationMessage(); loc != nil && loc.GetContextInfo() != nil {
		return loc.GetContextInfo()
	}
	if contact := msg.GetContactMessage(); contact != nil && contact.GetContextInfo() != nil {
		return contact.GetContextInfo()
	}
	return nil
}

func (c *Client) extractReplyMetadata(msg *waE2E.Message) (replyID, replySender, replyText string) {
	ci := getContextInfo(msg)
	if ci == nil || ci.GetStanzaID() == "" {
		return "", "", ""
	}

	replyID = ci.GetStanzaID()
	replyText = extractText(ci.GetQuotedMessage())

	if participant := ci.GetParticipant(); participant != "" {
		if p, err := types.ParseJID(participant); err == nil {
			pNonAD := p.ToNonAD()
			pBare := pNonAD.String()
			if c.store != nil {
				pBare = c.store.CanonicalizeJID(pBare)
			}

			myBareJID := ""
			if c.cli != nil && c.cli.Store != nil && c.cli.Store.ID != nil {
				myBareJID = c.cli.Store.ID.ToNonAD().String()
			}

			if myBareJID != "" && pBare == myBareJID {
				replySender = "Você"
			} else {
				replySender = c.ResolveContactName(pNonAD)
			}
		}
	}

	if (replyText == "" || replySender == "") && c.store != nil {
		if orig, err := c.store.GetMessageByID(replyID); err == nil && orig != nil {
			if replyText == "" {
				replyText = orig.Text
			}
			if replySender == "" {
				if orig.IsFromMe {
					replySender = "Você"
				} else {
					replySender = orig.SenderName
				}
			}
		}
	}

	if replyText == "" {
		replyText = "[Mensagem citada]"
	}

	return replyID, replySender, replyText
}

func extractText(msg *waE2E.Message) string {
	msg = unwrapMessage(msg)
	if msg == nil {
		return ""
	}
	if text := msg.GetConversation(); text != "" {
		return text
	}
	if ext := msg.GetExtendedTextMessage(); ext != nil && ext.GetText() != "" {
		return ext.GetText()
	}
	if img := msg.GetImageMessage(); img != nil {
		if caption := img.GetCaption(); caption != "" {
			return "📷 " + caption
		}
		return "📷 [Foto]"
	}
	if vid := msg.GetVideoMessage(); vid != nil {
		if caption := vid.GetCaption(); caption != "" {
			return "🎥 " + caption
		}
		return "🎥 [Vídeo]"
	}
	if doc := msg.GetDocumentMessage(); doc != nil {
		if title := doc.GetTitle(); title != "" {
			return "📄 " + title
		}
		return "📄 [Documento]"
	}
	if aud := msg.GetAudioMessage(); aud != nil {
		return "🎵 [Áudio]"
	}
	if stk := msg.GetStickerMessage(); stk != nil {
		return "🏷️ [Figurinha]"
	}
	if loc := msg.GetLocationMessage(); loc != nil {
		return "📍 [Localização]"
	}
	if contact := msg.GetContactMessage(); contact != nil {
		return "👤 [Contato: " + contact.GetDisplayName() + "]"
	}
	return ""
}

// ResolveContactName obtém o melhor nome para um contato (Agenda > Business > PushName > Primeiro Nome > Telefone)
func (c *Client) ResolveContactName(jid types.JID) string {
	if jid.Server == types.GroupServer {
		return jid.User
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	lookupJID := jid
	if lookupJID.Server == types.HiddenUserServer && c.cli != nil && c.cli.Store != nil && c.cli.Store.LIDs != nil {
		pn, err := c.cli.Store.LIDs.GetPNForLID(ctx, lookupJID)
		if err == nil && !pn.IsEmpty() {
			lookupJID = pn
		}
	}

	if c.cli != nil && c.cli.Store != nil && c.cli.Store.Contacts != nil {
		contact, err := c.cli.Store.Contacts.GetContact(ctx, lookupJID)
		if err == nil && contact.Found {
			if contact.FullName != "" {
				return contact.FullName
			}
			if contact.BusinessName != "" {
				return contact.BusinessName
			}
			if contact.PushName != "" {
				return contact.PushName
			}
			if contact.FirstName != "" {
				return contact.FirstName
			}
		}
		if lookupJID != jid {
			contact, err := c.cli.Store.Contacts.GetContact(ctx, jid)
			if err == nil && contact.Found {
				if contact.FullName != "" {
					return contact.FullName
				}
				if contact.BusinessName != "" {
					return contact.BusinessName
				}
				if contact.PushName != "" {
					return contact.PushName
				}
				if contact.FirstName != "" {
					return contact.FirstName
				}
			}
		}
	}

	if c.store != nil {
		chat, err := c.store.GetChat(lookupJID.String())
		if err == nil && chat != nil && chat.Name != "" && chat.Name != lookupJID.User {
			return chat.Name
		}
	}

	return jid.User
}

// SetChatArchived arquiva ou desarquiva uma conversa localmente e no WhatsApp
func (c *Client) SetChatArchived(targetJID types.JID, archive bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	targetStr := c.store.CanonicalizeJID(targetJID.String())
	_ = c.store.UpdateChatArchived(targetStr, archive)
	c.dispatch(MsgChatArchived{JID: targetStr, Archived: archive})

	if c.cli != nil && c.connected {
		patch := appstate.BuildArchive(targetJID, archive, time.Time{}, nil)
		return c.cli.SendAppState(ctx, patch)
	}
	return nil
}

// RequestOlderMessages solicita ao celular um bloco de histórico anterior à mensagem mais antiga local
func (c *Client) RequestOlderMessages(chatJIDStr string, oldest *db.Message, count int) error {
	c.mu.RLock()
	connected := c.connected
	c.mu.RUnlock()

	if c.cli == nil || !connected {
		return fmt.Errorf("WhatsApp desconectado")
	}

	canonJID := c.store.CanonicalizeJID(chatJIDStr)
	if oldest == nil && c.store != nil {
		oldest, _ = c.store.GetOldestMessage(canonJID)
	}
	if oldest == nil || oldest.ID == "" {
		return fmt.Errorf("sem mensagem local anterior para solicitar histórico ao celular")
	}

	targetJID, err := types.ParseJID(canonJID)
	if err != nil {
		return fmt.Errorf("JID inválido: %w", err)
	}

	if count <= 0 {
		count = 50
	}

	req := c.cli.BuildHistorySyncRequest(&types.MessageInfo{
		MessageSource: types.MessageSource{
			Chat:     targetJID,
			IsFromMe: oldest.IsFromMe,
		},
		ID:        oldest.ID,
		Timestamp: oldest.Timestamp,
	}, count)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, err = c.cli.SendPeerMessage(ctx, req)
	return err
}
