package db

import (
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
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
	IsDirectoryOnly bool      `json:"-"`
}

// Contact representa um contato conhecido da agenda do WhatsApp
type Contact struct {
	JID          string `json:"jid"`
	Name         string `json:"name"`
	FullName     string `json:"full_name"`
	FirstName    string `json:"first_name"`
	PushName     string `json:"push_name"`
	BusinessName string `json:"business_name"`
	IsSaved      bool   `json:"is_saved"`
}

// NormalizeSearchText remove acentos (diacríticos) e converte o texto para minúsculas para busca
func NormalizeSearchText(s string) string {
	decomposed := norm.NFD.String(s)
	var b strings.Builder
	b.Grow(len(decomposed))
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// FormatPhoneDisplay formata o JID de um contato para exibição amigável de telefone
func FormatPhoneDisplay(jid string) string {
	trimmed := strings.TrimSpace(jid)
	isPhoneJID := strings.HasSuffix(trimmed, "@s.whatsapp.net")

	user := trimmed
	if idx := strings.Index(user, "@"); idx != -1 {
		user = user[:idx]
	}
	if idx := strings.Index(user, ":"); idx != -1 {
		user = user[:idx]
	}

	if isPhoneJID && len(user) >= 8 && isAllDigits(user) {
		if strings.HasPrefix(user, "55") && len(user) == 13 {
			return "+" + user[:2] + " " + user[2:4] + " " + user[4:9] + "-" + user[9:]
		}
		if strings.HasPrefix(user, "55") && len(user) == 12 {
			return "+" + user[:2] + " " + user[2:4] + " " + user[4:8] + "-" + user[8:]
		}
		return "+" + user
	}

	return "Contato da agenda"
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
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

// Tipos de mídia suportados para persistência e visualização
const (
	MediaTypeImage   = "image"
	MediaTypeSticker = "sticker"
	MediaTypeVideo   = "video"
)

// Message representa uma mensagem de texto armazenada localmente
type Message struct {
	ID                 string    `json:"id"`
	ChatJID            string    `json:"chat_jid"`
	SenderJID          string    `json:"sender_jid"`
	SenderName         string    `json:"sender_name"`
	Text               string    `json:"text"`
	Timestamp          time.Time `json:"timestamp"`
	IsFromMe           bool      `json:"is_from_me"`
	Status             string    `json:"status"` // SENT, DELIVERED, READ, ERROR
	ReplyToID          string    `json:"reply_to_id,omitempty"`
	ReplyToSender      string    `json:"reply_to_sender,omitempty"`
	ReplyToText        string    `json:"reply_to_text,omitempty"`
	MediaType          string    `json:"media_type,omitempty"`
	MediaMimeType      string    `json:"media_mimetype,omitempty"`
	MediaDirectPath    string    `json:"media_direct_path,omitempty"`
	MediaURL           string    `json:"media_url,omitempty"`
	MediaKey           []byte    `json:"-"`
	MediaFileSHA256    []byte    `json:"-"`
	MediaFileEncSHA256 []byte    `json:"-"`
	MediaFileLength    uint64    `json:"media_file_length,omitempty"`
	MediaWidth         int       `json:"media_width,omitempty"`
	MediaHeight        int       `json:"media_height,omitempty"`
	MediaSeconds       int       `json:"media_seconds,omitempty"`
	MediaIsAnimated    bool      `json:"media_is_animated,omitempty"`
	MediaThumbnail     []byte    `json:"-"`
	MediaLocalPath     string    `json:"media_local_path,omitempty"`
}

// HasMedia indica se a mensagem possui mídia visual suportada (imagem, figurinha ou vídeo)
func (m *Message) HasMedia() bool {
	if m == nil {
		return false
	}
	return m.MediaType == MediaTypeImage || m.MediaType == MediaTypeSticker || m.MediaType == MediaTypeVideo
}

// CanDownloadMedia indica se a mídia já está em cache local ou possui metadados suficientes para download
func (m *Message) CanDownloadMedia() bool {
	if !m.HasMedia() {
		return false
	}
	return m.MediaLocalPath != "" || (strings.TrimSpace(m.MediaDirectPath) != "" && len(m.MediaKey) > 0)
}
