package ui

import (
	"sort"
	"strings"

	"zap_tui/internal/db"
)

type searchCandidate struct {
	chat           *db.Chat
	normName       string
	nameWords      []string
	secondaryNorms []string
	lowerJID       string
	isSaved        bool
	trusted        bool
	tier           int
}

// SearchContactsAndChats realiza uma busca unificada em conversas e contatos da agenda,
// sem duplicatas por JID, ordenada por relevância, prioridade de confiança, recência e nome.
func SearchContactsAndChats(query string, chats []*db.Chat, contacts []*db.Contact) []*db.Chat {
	if strings.TrimSpace(query) == "" {
		return nil
	}

	normQuery := strings.TrimSpace(db.NormalizeSearchText(query))
	tokens := strings.Fields(normQuery)
	if len(tokens) == 0 {
		return nil
	}

	contactMap := make(map[string]*db.Contact, len(contacts))
	for _, c := range contacts {
		if c == nil || c.JID == "" {
			continue
		}
		contactMap[c.JID] = c
	}

	seen := make(map[string]struct{}, len(chats)+len(contacts))
	candidates := make([]searchCandidate, 0, len(chats)+len(contacts))

	appendCandidate := func(chat *db.Chat, c *db.Contact) {
		normName := strings.TrimSpace(db.NormalizeSearchText(chat.Name))
		var sec []string
		isSaved := false
		if c != nil {
			isSaved = c.IsSaved
			for _, raw := range []string{c.Name, c.FullName, c.FirstName, c.PushName, c.BusinessName} {
				n := strings.TrimSpace(db.NormalizeSearchText(raw))
				if n != "" {
					sec = append(sec, n)
				}
			}
		}

		cand := searchCandidate{
			chat:           chat,
			normName:       normName,
			nameWords:      strings.Fields(normName),
			secondaryNorms: sec,
			lowerJID:       strings.ToLower(chat.JID),
			isSaved:        isSaved,
			trusted:        !chat.IsArchived && (!chat.IsDirectoryOnly || isSaved),
		}

		// Verifica se TODOS os tokens aparecem em algum campo pesquisável
		if !candidateMatchesAllTokens(cand, tokens) {
			return
		}

		cand.tier = computeSearchTier(cand, normQuery, tokens)
		candidates = append(candidates, cand)
	}

	// 1. Primeiro todas as conversas existentes
	for _, ch := range chats {
		if ch == nil || ch.JID == "" {
			continue
		}
		if _, exists := seen[ch.JID]; exists {
			continue
		}
		seen[ch.JID] = struct{}{}
		appendCandidate(ch, contactMap[ch.JID])
	}

	// 2. Depois contatos da agenda que não possuem conversa listada
	for _, c := range contacts {
		if c == nil || c.JID == "" {
			continue
		}
		if _, exists := seen[c.JID]; exists {
			continue
		}
		seen[c.JID] = struct{}{}
		dirChat := &db.Chat{
			JID:             c.JID,
			Name:            c.Name,
			IsGroup:         strings.HasSuffix(c.JID, "@g.us"),
			IsDirectoryOnly: true,
		}
		appendCandidate(dirChat, c)
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.tier != b.tier {
			return a.tier < b.tier
		}
		if a.trusted != b.trusted {
			return a.trusted
		}
		aHasTime := !a.chat.LastMessageTime.IsZero()
		bHasTime := !b.chat.LastMessageTime.IsZero()
		if aHasTime != bHasTime {
			return aHasTime
		}
		if aHasTime && !a.chat.LastMessageTime.Equal(b.chat.LastMessageTime) {
			return a.chat.LastMessageTime.After(b.chat.LastMessageTime)
		}
		return a.normName < b.normName
	})

	results := make([]*db.Chat, len(candidates))
	for i, cand := range candidates {
		results[i] = cand.chat
	}
	return results
}

func candidateMatchesAllTokens(c searchCandidate, tokens []string) bool {
	for _, tok := range tokens {
		matched := strings.Contains(c.normName, tok) || strings.Contains(c.lowerJID, tok)
		if !matched {
			for _, sec := range c.secondaryNorms {
				if strings.Contains(sec, tok) {
					matched = true
					break
				}
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

func computeSearchTier(c searchCandidate, normQuery string, tokens []string) int {
	if c.normName == normQuery {
		return 0
	}
	if strings.HasPrefix(c.normName, normQuery) {
		return 1
	}
	allWordPrefix := true
	for _, tok := range tokens {
		foundPrefix := false
		for _, w := range c.nameWords {
			if strings.HasPrefix(w, tok) {
				foundPrefix = true
				break
			}
		}
		if !foundPrefix {
			allWordPrefix = false
			break
		}
	}
	if allWordPrefix {
		return 2
	}
	allInName := true
	for _, tok := range tokens {
		if !strings.Contains(c.normName, tok) {
			allInName = false
			break
		}
	}
	if allInName {
		return 3
	}
	return 4
}
