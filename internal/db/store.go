package db

import (
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Store gerencia o banco de dados SQLite local de mensagens e conversas
type Store struct {
	db *sql.DB
	mu sync.RWMutex
}

// NewStore inicializa o banco SQLite com suporte a WAL e migra as tabelas locais
func NewStore(dbPath string) (*Store, error) {
	connStr := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-64000)&_pragma=busy_timeout(10000)", dbPath)
	db, err := sql.Open("sqlite", connStr)
	if err != nil {
		return nil, fmt.Errorf("falha ao abrir banco sqlite local: %w", err)
	}

	store := &Store{db: db}
	if err := store.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("falha na migração do banco sqlite: %w", err)
	}

	return store, nil
}

func (s *Store) migrate() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	query := `
	CREATE TABLE IF NOT EXISTS local_chats (
		jid TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		last_message TEXT,
		last_message_time DATETIME NOT NULL,
		is_group BOOLEAN NOT NULL DEFAULT 0,
		is_archived BOOLEAN NOT NULL DEFAULT 0,
		unread_count INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX IF NOT EXISTS idx_chats_time ON local_chats(last_message_time DESC);

	CREATE TABLE IF NOT EXISTS local_messages (
		id TEXT PRIMARY KEY,
		chat_jid TEXT NOT NULL,
		sender_jid TEXT NOT NULL,
		sender_name TEXT,
		text TEXT NOT NULL,
		timestamp DATETIME NOT NULL,
		is_from_me BOOLEAN NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'SENT',
		reply_to_id TEXT NOT NULL DEFAULT '',
		reply_to_sender TEXT NOT NULL DEFAULT '',
		reply_to_text TEXT NOT NULL DEFAULT ''
	);
	CREATE INDEX IF NOT EXISTS idx_messages_chat_ts ON local_messages(chat_jid, timestamp);
	`
	if _, err := s.db.Exec(query); err != nil {
		return err
	}

	// Adiciona a coluna is_archived caso a tabela local_chats já existisse anteriormente sem ela
	_, _ = s.db.Exec(`ALTER TABLE local_chats ADD COLUMN is_archived BOOLEAN NOT NULL DEFAULT 0`)

	// Adiciona colunas de metadados de resposta citada caso local_messages já existisse sem elas
	_, _ = s.db.Exec(`ALTER TABLE local_messages ADD COLUMN reply_to_id TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE local_messages ADD COLUMN reply_to_sender TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE local_messages ADD COLUMN reply_to_text TEXT NOT NULL DEFAULT ''`)

	// Limpa contatos vazios fantasmas gerados em versões anteriores (sem mensagens e com timestamp zerado)
	_, _ = s.db.Exec(`DELETE FROM local_chats WHERE (last_message IS NULL OR last_message = '') AND (last_message_time <= '1971-01-01' OR last_message_time LIKE '0001-01-01%')`)

	// Sincroniza conversas arquivadas do whatsmeow_chat_settings se a tabela existir
	var tableExists int
	_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_chat_settings'`).Scan(&tableExists)
	if tableExists > 0 {
		_, _ = s.db.Exec(`UPDATE local_chats SET is_archived = 1 WHERE jid IN (SELECT chat_jid FROM whatsmeow_chat_settings WHERE archived = 1)`)
	}

	// Mescla contatos e mensagens duplicados entre JIDs @lid e seus números de telefone @s.whatsapp.net
	_ = s.consolidateLIDChatsUnlocked()

	// Sincroniza nomes conhecidos da agenda (full_name) de whatsmeow_contacts
	var contactsTableExists int
	_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_contacts'`).Scan(&contactsTableExists)
	if contactsTableExists > 0 {
		_, _ = s.db.Exec(`
			UPDATE local_chats
			SET name = (SELECT full_name FROM whatsmeow_contacts WHERE their_jid = local_chats.jid)
			WHERE EXISTS (SELECT 1 FROM whatsmeow_contacts WHERE their_jid = local_chats.jid AND full_name != '' AND full_name IS NOT NULL)
		`)
	}

	// Remove status do WhatsApp, canais de transmissão e newsletters de local_chats e local_messages
	_, _ = s.db.Exec(`DELETE FROM local_chats WHERE jid = 'status@broadcast' OR jid LIKE '%@broadcast' OR jid LIKE '%@newsletter'`)
	_, _ = s.db.Exec(`DELETE FROM local_messages WHERE chat_jid = 'status@broadcast' OR chat_jid LIKE '%@broadcast' OR chat_jid LIKE '%@newsletter'`)

	// Limpa conversas fantasmas que não possuem nenhuma mensagem no histórico
	_, _ = s.db.Exec(`DELETE FROM local_chats WHERE (last_message IS NULL OR last_message = '') AND NOT EXISTS (SELECT 1 FROM local_messages WHERE chat_jid = local_chats.jid)`)

	// Recalcula e sincroniza o timestamp da última mensagem de cada conversa com as mensagens reais
	_ = s.syncChatTimestampsUnlocked()

	return nil
}

// SyncChatTimestamps recalcula e atualiza o last_message_time e last_message de todas as conversas
// para coincidir com a mensagem mais recente existente em local_messages
func (s *Store) SyncChatTimestamps() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.syncChatTimestampsUnlocked()
}

func (s *Store) syncChatTimestampsUnlocked() error {
	_, err := s.db.Exec(`
		UPDATE local_chats
		SET 
			last_message_time = (
				SELECT timestamp 
				FROM local_messages 
				WHERE chat_jid = local_chats.jid 
				ORDER BY timestamp DESC 
				LIMIT 1
			),
			last_message = (
				SELECT text 
				FROM local_messages 
				WHERE chat_jid = local_chats.jid 
				ORDER BY timestamp DESC 
				LIMIT 1
			)
		WHERE EXISTS (
			SELECT 1 FROM local_messages WHERE chat_jid = local_chats.jid
		);
	`)
	return err
}

// CanonicalizeJID converte um JID @lid para o respectivo JID @s.whatsapp.net caso mapeado
func (s *Store) CanonicalizeJID(jid string) string {
	if !strings.Contains(jid, "@lid") {
		return jid
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.canonicalizeJIDUnlocked(jid)
}

func (s *Store) canonicalizeJIDUnlocked(jid string) string {
	if !strings.Contains(jid, "@lid") {
		return jid
	}

	var tableExists int
	_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_lid_map'`).Scan(&tableExists)
	if tableExists == 0 {
		return jid
	}

	lidUser := jid
	if idx := strings.Index(lidUser, "@"); idx != -1 {
		lidUser = lidUser[:idx]
	}
	if idx := strings.Index(lidUser, ":"); idx != -1 {
		lidUser = lidUser[:idx]
	}

	var pn string
	err := s.db.QueryRow(`SELECT pn FROM whatsmeow_lid_map WHERE lid = ? LIMIT 1`, lidUser).Scan(&pn)
	if err == nil && pn != "" {
		return pn + "@s.whatsapp.net"
	}

	return jid
}

// ConsolidateLIDChats mescla e unifica contatos e mensagens duplicados entre JIDs @lid e @s.whatsapp.net
func (s *Store) ConsolidateLIDChats() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.consolidateLIDChatsUnlocked()
}

func (s *Store) consolidateLIDChatsUnlocked() error {
	var lidTableExists int
	_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_lid_map'`).Scan(&lidTableExists)
	if lidTableExists == 0 {
		return nil
	}

	// 1. Atualizar todas as mensagens de local_messages cujo chat_jid seja @lid
	_, _ = s.db.Exec(`
		UPDATE local_messages
		SET chat_jid = (
			SELECT m.pn || '@s.whatsapp.net'
			FROM whatsmeow_lid_map m
			WHERE m.lid = CASE 
				WHEN instr(local_messages.chat_jid, ':') > 0 THEN substr(local_messages.chat_jid, 1, instr(local_messages.chat_jid, ':') - 1)
				ELSE replace(local_messages.chat_jid, '@lid', '')
			END
			LIMIT 1
		)
		WHERE chat_jid LIKE '%@lid'
		  AND EXISTS (
			SELECT 1 FROM whatsmeow_lid_map m
			WHERE m.lid = CASE 
				WHEN instr(local_messages.chat_jid, ':') > 0 THEN substr(local_messages.chat_jid, 1, instr(local_messages.chat_jid, ':') - 1)
				ELSE replace(local_messages.chat_jid, '@lid', '')
			END
		  )
	`)

	// 2. Atualizar sender_jid para os que têm @lid
	_, _ = s.db.Exec(`
		UPDATE local_messages
		SET sender_jid = (
			SELECT m.pn || '@s.whatsapp.net'
			FROM whatsmeow_lid_map m
			WHERE m.lid = CASE 
				WHEN instr(local_messages.sender_jid, ':') > 0 THEN substr(local_messages.sender_jid, 1, instr(local_messages.sender_jid, ':') - 1)
				ELSE replace(local_messages.sender_jid, '@lid', '')
			END
			LIMIT 1
		)
		WHERE sender_jid LIKE '%@lid'
		  AND EXISTS (
			SELECT 1 FROM whatsmeow_lid_map m
			WHERE m.lid = CASE 
				WHEN instr(local_messages.sender_jid, ':') > 0 THEN substr(local_messages.sender_jid, 1, instr(local_messages.sender_jid, ':') - 1)
				ELSE replace(local_messages.sender_jid, '@lid', '')
			END
		  )
	`)

	// 3. Mesclar conversas em local_chats onde o JID é @lid
	rows, err := s.db.Query(`
		SELECT c.jid, c.name, COALESCE(c.last_message, ''), c.last_message_time, c.unread_count, (m.pn || '@s.whatsapp.net') AS pn_jid
		FROM local_chats c
		JOIN whatsmeow_lid_map m ON (
			m.lid = CASE 
				WHEN instr(c.jid, ':') > 0 THEN substr(c.jid, 1, instr(c.jid, ':') - 1)
				ELSE replace(c.jid, '@lid', '')
			END
		)
		WHERE c.jid LIKE '%@lid'
	`)
	if err != nil {
		return err
	}

	type mergeInfo struct {
		lidJID      string
		lidName     string
		lidLastMsg  string
		lidLastTime time.Time
		lidUnread   int
		pnJID       string
	}
	var toMerge []mergeInfo
	for rows.Next() {
		var item mergeInfo
		if err := rows.Scan(&item.lidJID, &item.lidName, &item.lidLastMsg, &item.lidLastTime, &item.lidUnread, &item.pnJID); err == nil {
			toMerge = append(toMerge, item)
		}
	}
	rows.Close()

	for _, item := range toMerge {
		var pnExists int
		var pnName, pnLastMsg string
		var pnLastTime time.Time
		var pnUnread int
		err := s.db.QueryRow(`
			SELECT count(*), COALESCE(name, ''), COALESCE(last_message, ''), last_message_time, unread_count
			FROM local_chats WHERE jid = ?
		`, item.pnJID).Scan(&pnExists, &pnName, &pnLastMsg, &pnLastTime, &pnUnread)

		if err == nil && pnExists > 0 {
			// Ambos existem: mesclar no pnJID e apagar lidJID
			bestName := pnName
			if !HasKnownName(bestName, item.pnJID) && HasKnownName(item.lidName, item.lidJID) {
				bestName = item.lidName
			}
			var contactsTableExists int
			_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_contacts'`).Scan(&contactsTableExists)
			if contactsTableExists > 0 && !HasKnownName(bestName, item.pnJID) {
				var fullName, pushName string
				_ = s.db.QueryRow(`SELECT COALESCE(full_name, ''), COALESCE(push_name, '') FROM whatsmeow_contacts WHERE their_jid = ? LIMIT 1`, item.pnJID).Scan(&fullName, &pushName)
				if fullName != "" {
					bestName = fullName
				} else if pushName != "" {
					bestName = pushName
				}
			}

			bestLastMsg := pnLastMsg
			bestLastTime := pnLastTime
			if item.lidLastTime.After(pnLastTime) {
				bestLastMsg = item.lidLastMsg
				bestLastTime = item.lidLastTime
			}

			_, _ = s.db.Exec(`
				UPDATE local_chats
				SET name = ?, last_message = ?, last_message_time = ?, unread_count = unread_count + ?
				WHERE jid = ?
			`, bestName, bestLastMsg, bestLastTime, item.lidUnread, item.pnJID)

			_, _ = s.db.Exec(`DELETE FROM local_chats WHERE jid = ?`, item.lidJID)
		} else {
			// pnJID não existia: renomeia o lidJID para o pnJID
			bestName := item.lidName
			var contactsTableExists int
			_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_contacts'`).Scan(&contactsTableExists)
			if contactsTableExists > 0 {
				var fullName string
				_ = s.db.QueryRow(`SELECT COALESCE(full_name, '') FROM whatsmeow_contacts WHERE their_jid = ? LIMIT 1`, item.pnJID).Scan(&fullName)
				if fullName != "" {
					bestName = fullName
				}
			}

			_, _ = s.db.Exec(`
				UPDATE local_chats
				SET jid = ?, name = ?
				WHERE jid = ?
			`, item.pnJID, bestName, item.lidJID)
		}
	}

	return nil
}

// SyncArchivedFromSettings sincroniza o estado de arquivamento a partir da tabela do whatsmeow
func (s *Store) SyncArchivedFromSettings() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var tableExists int
	_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_chat_settings'`).Scan(&tableExists)
	if tableExists > 0 {
		_, err := s.db.Exec(`
			UPDATE local_chats 
			SET is_archived = 1 
			WHERE jid IN (SELECT chat_jid FROM whatsmeow_chat_settings WHERE archived = 1)
		`)
		return err
	}
	return nil
}

func (s *Store) getChatsInternal(whereClause string) ([]*Chat, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := fmt.Sprintf(`
		SELECT 
			c.jid, 
			c.name, 
			COALESCE(NULLIF(c.last_message, ''), (SELECT m.text FROM local_messages m WHERE m.chat_jid = c.jid ORDER BY m.timestamp DESC LIMIT 1), '') AS last_message,
			COALESCE((SELECT MAX(m.timestamp) FROM local_messages m WHERE m.chat_jid = c.jid), c.last_message_time) AS effective_time,
			c.is_group, 
			c.is_archived, 
			c.unread_count
		FROM local_chats c
		WHERE (%s)
		  AND c.jid != 'status@broadcast'
		  AND c.jid NOT LIKE '%%%%@broadcast'
		  AND c.jid NOT LIKE '%%%%@newsletter'
		  AND (
		      (c.last_message != '' AND c.last_message IS NOT NULL)
		      OR EXISTS (SELECT 1 FROM local_messages m WHERE m.chat_jid = c.jid AND m.text != '')
		  )
		ORDER BY effective_time DESC
	`, whereClause)
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chats []*Chat
	for rows.Next() {
		var c Chat
		var rawTime any
		if err := rows.Scan(&c.JID, &c.Name, &c.LastMessage, &rawTime, &c.IsGroup, &c.IsArchived, &c.UnreadCount); err != nil {
			return nil, err
		}
		c.LastMessageTime = parseSQLiteTime(rawTime)
		// Filtra números desconhecidos (exibe somente contatos com nomes conhecidos ou grupos identificados)
		if HasKnownName(c.Name, c.JID) {
			chats = append(chats, &c)
		}
	}
	return chats, nil
}

// GetChats retorna todas as conversas ativas e conhecidas ordenadas rigorosamente pela data da mensagem mais recente
// (oculta números desconhecidos sem nome, conversas arquivadas e canais de status)
func (s *Store) GetChats() ([]*Chat, error) {
	return s.getChatsInternal("c.is_archived = 0")
}

// GetArchivedChats retorna todas as conversas arquivadas e conhecidas ordenadas pela data da mensagem mais recente
func (s *Store) GetArchivedChats() ([]*Chat, error) {
	return s.getChatsInternal("c.is_archived = 1")
}

// GetContacts retorna todos os contatos conhecidos da tabela whatsmeow_contacts deduplicados por JID canônico
func (s *Store) GetContacts() ([]*Contact, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var tableExists int
	_ = s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='whatsmeow_contacts'`).Scan(&tableExists)
	if tableExists == 0 {
		return nil, nil
	}

	rows, err := s.db.Query(`
		SELECT their_jid, COALESCE(full_name, ''), COALESCE(first_name, ''), COALESCE(business_name, ''), COALESCE(push_name, '')
		FROM whatsmeow_contacts
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	merged := make(map[string]*Contact)
	var order []string
	for rows.Next() {
		var theirJID, fullName, firstName, businessName, pushName string
		if err := rows.Scan(&theirJID, &fullName, &firstName, &businessName, &pushName); err != nil {
			return nil, err
		}
		if IsBroadcastOrStatus(theirJID) {
			continue
		}
		jid := s.canonicalizeJIDUnlocked(theirJID)
		c, exists := merged[jid]
		if !exists {
			c = &Contact{JID: jid}
			merged[jid] = c
			order = append(order, jid)
		}
		fullName = strings.TrimSpace(fullName)
		firstName = strings.TrimSpace(firstName)
		businessName = strings.TrimSpace(businessName)
		pushName = strings.TrimSpace(pushName)

		if c.FullName == "" && fullName != "" {
			c.FullName = fullName
		}
		if c.FirstName == "" && firstName != "" {
			c.FirstName = firstName
		}
		if c.BusinessName == "" && businessName != "" {
			c.BusinessName = businessName
		}
		if c.PushName == "" && pushName != "" {
			c.PushName = pushName
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var contacts []*Contact
	for _, jid := range order {
		c := merged[jid]
		bestName := c.FullName
		if bestName == "" {
			bestName = c.BusinessName
		}
		if bestName == "" {
			bestName = c.FirstName
		}
		if bestName == "" {
			bestName = c.PushName
		}
		c.Name = bestName
		c.IsSaved = (c.FullName != "" || c.FirstName != "")
		if HasKnownName(bestName, c.JID) {
			contacts = append(contacts, c)
		}
	}
	return contacts, nil
}

// GetAllChats retorna todas as conversas conhecidas (ativas e arquivadas) ordenadas pela data da mensagem mais recente
func (s *Store) GetAllChats() ([]*Chat, error) {
	return s.getChatsInternal("1=1")
}

func parseSQLiteTime(v any) time.Time {
	switch val := v.(type) {
	case time.Time:
		return val
	case string:
		clean := val
		if idx := strings.Index(clean, " m="); idx != -1 {
			clean = clean[:idx]
		}
		layouts := []string{
			"2006-01-02 15:04:05.999999999 -0700 MST",
			"2006-01-02 15:04:05.999999999 -0700 -07",
			"2006-01-02 15:04:05 -0700 MST",
			"2006-01-02 15:04:05 -0700 -07",
			time.RFC3339Nano,
			time.RFC3339,
			"2006-01-02 15:04:05",
			"2006-01-02",
		}
		for _, layout := range layouts {
			if t, err := time.Parse(layout, clean); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// UpdateChatArchived atualiza o estado arquivado de uma conversa
func (s *Store) UpdateChatArchived(chatJID string, archived bool) error {
	if IsBroadcastOrStatus(chatJID) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	chatJID = s.canonicalizeJIDUnlocked(chatJID)
	_, err := s.db.Exec(`UPDATE local_chats SET is_archived = ? WHERE jid = ?`, archived, chatJID)
	return err
}

// UpsertChat insere ou atualiza informações básicas de uma conversa
func (s *Store) UpsertChat(chat *Chat) error {
	if IsBroadcastOrStatus(chat.JID) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	chat.JID = s.canonicalizeJIDUnlocked(chat.JID)
	query := `
	INSERT INTO local_chats (jid, name, last_message, last_message_time, is_group, is_archived, unread_count)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(jid) DO UPDATE SET
		name = CASE WHEN excluded.name != '' THEN excluded.name ELSE local_chats.name END,
		last_message = CASE WHEN excluded.last_message != '' THEN excluded.last_message ELSE local_chats.last_message END,
		last_message_time = MAX(local_chats.last_message_time, excluded.last_message_time),
		is_group = excluded.is_group,
		is_archived = CASE WHEN excluded.is_archived != 0 THEN excluded.is_archived ELSE local_chats.is_archived END
	`
	_, err := s.db.Exec(query, chat.JID, chat.Name, chat.LastMessage, chat.LastMessageTime, chat.IsGroup, chat.IsArchived, chat.UnreadCount)
	return err
}

// UpdateChatLastMessage atualiza a última mensagem e incrementa não lidas se aplicável
func (s *Store) UpdateChatLastMessage(chatJID, name, msg string, t time.Time, isIncoming bool, isCurrentChat bool) error {
	if IsBroadcastOrStatus(chatJID) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	chatJID = s.canonicalizeJIDUnlocked(chatJID)
	isGroup := strings.HasSuffix(chatJID, "@g.us")
	effectiveName := name

	var existingName string
	err := s.db.QueryRow(`SELECT COALESCE(name, '') FROM local_chats WHERE jid = ?`, chatJID).Scan(&existingName)
	if err == nil {
		if existingName != "" && HasKnownName(existingName, chatJID) && (name == "" || !HasKnownName(name, chatJID) || isGroup || name == "Você") {
			effectiveName = ""
		}
	}

	unreadIncrement := 0
	if isIncoming && !isCurrentChat {
		unreadIncrement = 1
	}

	query := `
	INSERT INTO local_chats (jid, name, last_message, last_message_time, is_group, unread_count)
	VALUES (?, ?, ?, ?, ?, ?)
	ON CONFLICT(jid) DO UPDATE SET
		name = CASE WHEN excluded.name != '' THEN excluded.name ELSE local_chats.name END,
		last_message = excluded.last_message,
		last_message_time = excluded.last_message_time,
		unread_count = CASE WHEN ? THEN local_chats.unread_count + 1 ELSE local_chats.unread_count END
	`
	_, err = s.db.Exec(query, chatJID, effectiveName, msg, t, isGroup, unreadIncrement, unreadIncrement > 0)
	return err
}

// ResetUnread reseta a contagem de não lidos de uma conversa
func (s *Store) ResetUnread(chatJID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	chatJID = s.canonicalizeJIDUnlocked(chatJID)
	_, err := s.db.Exec(`UPDATE local_chats SET unread_count = 0 WHERE jid = ?`, chatJID)
	return err
}

// UpsertChatsBatch insere ou atualiza uma lista de conversas dentro de uma única transação atômica
func (s *Store) UpsertChatsBatch(chats []*Chat) error {
	if len(chats) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
	INSERT INTO local_chats (jid, name, last_message, last_message_time, is_group, is_archived, unread_count)
	VALUES (?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(jid) DO UPDATE SET
		name = CASE WHEN excluded.name != '' THEN excluded.name ELSE local_chats.name END,
		last_message = CASE WHEN excluded.last_message != '' THEN excluded.last_message ELSE local_chats.last_message END,
		last_message_time = MAX(local_chats.last_message_time, excluded.last_message_time),
		is_group = excluded.is_group,
		is_archived = CASE WHEN excluded.is_archived != 0 THEN excluded.is_archived ELSE local_chats.is_archived END
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, chat := range chats {
		if IsBroadcastOrStatus(chat.JID) {
			continue
		}
		chatJID := s.canonicalizeJIDUnlocked(chat.JID)
		if _, err := stmt.Exec(chatJID, chat.Name, chat.LastMessage, chat.LastMessageTime, chat.IsGroup, chat.IsArchived, chat.UnreadCount); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// SaveMessage armazena uma mensagem no banco de dados
func (s *Store) SaveMessage(msg *Message) error {
	if IsBroadcastOrStatus(msg.ChatJID) {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	chatJID := s.canonicalizeJIDUnlocked(msg.ChatJID)
	senderJID := s.canonicalizeJIDUnlocked(msg.SenderJID)
	query := `
	INSERT INTO local_messages (id, chat_jid, sender_jid, sender_name, text, timestamp, is_from_me, status, reply_to_id, reply_to_sender, reply_to_text)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		chat_jid = excluded.chat_jid,
		sender_jid = excluded.sender_jid,
		sender_name = excluded.sender_name,
		text = excluded.text,
		timestamp = excluded.timestamp,
		is_from_me = excluded.is_from_me,
		status = excluded.status,
		reply_to_id = CASE WHEN excluded.reply_to_id != '' THEN excluded.reply_to_id ELSE local_messages.reply_to_id END,
		reply_to_sender = CASE WHEN excluded.reply_to_sender != '' THEN excluded.reply_to_sender ELSE local_messages.reply_to_sender END,
		reply_to_text = CASE WHEN excluded.reply_to_text != '' THEN excluded.reply_to_text ELSE local_messages.reply_to_text END
	`
	_, err := s.db.Exec(query, msg.ID, chatJID, senderJID, msg.SenderName, msg.Text, msg.Timestamp, msg.IsFromMe, msg.Status, msg.ReplyToID, msg.ReplyToSender, msg.ReplyToText)
	return err
}

// SaveMessagesBatch armazena múltiplas mensagens em lote em uma única transação
func (s *Store) SaveMessagesBatch(msgs []*Message) error {
	if len(msgs) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`
	INSERT INTO local_messages (id, chat_jid, sender_jid, sender_name, text, timestamp, is_from_me, status, reply_to_id, reply_to_sender, reply_to_text)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		chat_jid = excluded.chat_jid,
		sender_jid = excluded.sender_jid,
		sender_name = excluded.sender_name,
		text = excluded.text,
		timestamp = excluded.timestamp,
		is_from_me = excluded.is_from_me,
		status = excluded.status,
		reply_to_id = CASE WHEN excluded.reply_to_id != '' THEN excluded.reply_to_id ELSE local_messages.reply_to_id END,
		reply_to_sender = CASE WHEN excluded.reply_to_sender != '' THEN excluded.reply_to_sender ELSE local_messages.reply_to_sender END,
		reply_to_text = CASE WHEN excluded.reply_to_text != '' THEN excluded.reply_to_text ELSE local_messages.reply_to_text END
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, msg := range msgs {
		if IsBroadcastOrStatus(msg.ChatJID) {
			continue
		}
		chatJID := s.canonicalizeJIDUnlocked(msg.ChatJID)
		senderJID := s.canonicalizeJIDUnlocked(msg.SenderJID)
		if _, err := stmt.Exec(msg.ID, chatJID, senderJID, msg.SenderName, msg.Text, msg.Timestamp, msg.IsFromMe, msg.Status, msg.ReplyToID, msg.ReplyToSender, msg.ReplyToText); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// GetMessages recupera as últimas N mensagens de uma conversa em ordem cronológica crescente
func (s *Store) GetMessages(chatJID string, limit int) ([]*Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	chatJID = s.canonicalizeJIDUnlocked(chatJID)
	query := `
	SELECT id, chat_jid, sender_jid, COALESCE(sender_name, ''), text, timestamp, is_from_me, status,
		COALESCE(reply_to_id, ''), COALESCE(reply_to_sender, ''), COALESCE(reply_to_text, '')
	FROM (
		SELECT id, chat_jid, sender_jid, sender_name, text, timestamp, is_from_me, status,
			reply_to_id, reply_to_sender, reply_to_text
		FROM local_messages
		WHERE chat_jid = ?
		ORDER BY timestamp DESC
		LIMIT ?
	) sub
	ORDER BY timestamp ASC
	`
	rows, err := s.db.Query(query, chatJID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []*Message
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.ChatJID, &m.SenderJID, &m.SenderName, &m.Text, &m.Timestamp, &m.IsFromMe, &m.Status, &m.ReplyToID, &m.ReplyToSender, &m.ReplyToText); err != nil {
			return nil, err
		}
		messages = append(messages, &m)
	}
	return messages, nil
}

// GetOldestMessage retorna a mensagem mais antiga armazenada localmente para uma conversa
func (s *Store) GetOldestMessage(chatJID string) (*Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	chatJID = s.canonicalizeJIDUnlocked(chatJID)
	var m Message
	query := `
	SELECT id, chat_jid, sender_jid, COALESCE(sender_name, ''), text, timestamp, is_from_me, status,
		COALESCE(reply_to_id, ''), COALESCE(reply_to_sender, ''), COALESCE(reply_to_text, '')
	FROM local_messages
	WHERE chat_jid = ?
	ORDER BY timestamp ASC
	LIMIT 1
	`
	err := s.db.QueryRow(query, chatJID).Scan(&m.ID, &m.ChatJID, &m.SenderJID, &m.SenderName, &m.Text, &m.Timestamp, &m.IsFromMe, &m.Status, &m.ReplyToID, &m.ReplyToSender, &m.ReplyToText)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// GetMessageByID recupera uma mensagem específica pelo ID
func (s *Store) GetMessageByID(msgID string) (*Message, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var m Message
	query := `
	SELECT id, chat_jid, sender_jid, COALESCE(sender_name, ''), text, timestamp, is_from_me, status,
		COALESCE(reply_to_id, ''), COALESCE(reply_to_sender, ''), COALESCE(reply_to_text, '')
	FROM local_messages
	WHERE id = ?
	LIMIT 1
	`
	err := s.db.QueryRow(query, msgID).Scan(&m.ID, &m.ChatJID, &m.SenderJID, &m.SenderName, &m.Text, &m.Timestamp, &m.IsFromMe, &m.Status, &m.ReplyToID, &m.ReplyToSender, &m.ReplyToText)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdateChatName atualiza o nome de exibição de um contato/chat
func (s *Store) UpdateChatName(chatJID string, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	chatJID = s.canonicalizeJIDUnlocked(chatJID)
	_, err := s.db.Exec(`UPDATE local_chats SET name = ? WHERE jid = ?`, name, chatJID)
	return err
}

// GetChat recupera os dados de uma conversa específica pelo JID
func (s *Store) GetChat(chatJID string) (*Chat, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	chatJID = s.canonicalizeJIDUnlocked(chatJID)
	var c Chat
	query := `SELECT jid, name, COALESCE(last_message, ''), last_message_time, is_group, is_archived, unread_count FROM local_chats WHERE jid = ?`
	err := s.db.QueryRow(query, chatJID).Scan(&c.JID, &c.Name, &c.LastMessage, &c.LastMessageTime, &c.IsGroup, &c.IsArchived, &c.UnreadCount)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// Close fecha a conexão com o banco SQLite
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}
