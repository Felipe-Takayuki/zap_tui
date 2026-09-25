package db

import (
	"strings"
	"time"
	"unicode"
)

// Chat representa um resumo de conversa armazenado localmente
type Chat struct {
	JID             string    `json:"jid"`
	Name            string    `json:"name"`
	LastMessage     string    `json:"last_message"`
	LastMessageTime time.Time `json:"last_message_time"`
	IsGroup         bool      `json:"is_group"`
	IsArchived      bool      `json:"is_archived"`
	UnreadCount     int       `json:"unread_count"`
}

// IsBroadcastOrStatus verifica se o JID pertence a canais de Status do WhatsApp, listas de transmissão ou newsletters
func IsBroadcastOrStatus(jid string) bool {
	cleanJID := strings.TrimSpace(jid)
	if cleanJID == "" {
		return false
	}
	if cleanJID == "status@broadcast" || cleanJID == "status" {
		return true
	}
	if strings.HasSuffix(cleanJID, "@broadcast") || strings.HasSuffix(cleanJID, "@newsletter") {
		return true
	}
	return false
}

// HasKnownName avalia se a conversa possui um nome legível conhecido pelo usuário
// (retorna false para números de telefone brutos, identificadores numéricos, LIDs, JIDs ou status/canais).
func HasKnownName(name, jid string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}

	// Filtra status do WhatsApp, canais de transmissão e newsletters
	if IsBroadcastOrStatus(jid) || IsBroadcastOrStatus(name) {
		return false
	}

	// Se for exatamente o JID completo ou contiver sufixos de domínio do WhatsApp
	if name == jid {
		return false
	}
	if atIdx := strings.Index(jid, "@"); atIdx != -1 {
		if name == jid[:atIdx] {
			return false
		}
	}
	if strings.HasSuffix(name, "@s.whatsapp.net") || strings.HasSuffix(name, "@lid") || strings.HasSuffix(name, "@g.us") || strings.HasSuffix(name, "@newsletter") || strings.HasSuffix(name, "@broadcast") {
		return false
	}

	// Avalia se o nome possui caracteres que indiquem um nome real (letras ou emojis),
	// e não apenas números ou pontuação telefônica (+, -, (, ), espaços, etc.).
	hasLetterOrSymbol := false
	for _, r := range name {
		if unicode.IsLetter(r) {
			hasLetterOrSymbol = true
			break
		}
		// Emojis e símbolos tipográficos (fora do ASCII padrão)
		if r > 127 && !unicode.IsPunct(r) && !unicode.IsSpace(r) {
			hasLetterOrSymbol = true
			break
		}
	}

	return hasLetterOrSymbol
}

// Message representa uma mensagem de texto armazenada localmente
type Message struct {
	ID         string    `json:"id"`
	ChatJID    string    `json:"chat_jid"`
	SenderJID  string    `json:"sender_jid"`
	SenderName string    `json:"sender_name"`
	Text       string    `json:"text"`
	Timestamp  time.Time `json:"timestamp"`
	IsFromMe   bool      `json:"is_from_me"`
	Status     string    `json:"status"` // SENT, DELIVERED, READ, ERROR
}
