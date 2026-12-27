package public

import (
	"sync"
	"time"
)

// Só reaproveita a resposta em entregas repetidas da mesma mensagem.
type replyKey struct {
	chat, sender, messageID string
}

type dupEntry struct {
	answer     string
	usedSearch bool
	at         time.Time
}

type replyCache struct {
	mu      sync.Mutex
	entries map[replyKey]dupEntry
}

const dupCacheTTL = 30 * time.Second

func (c *replyCache) get(key replyKey) (dupEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	return e, key.messageID != "" && ok && time.Since(e.at) <= dupCacheTTL
}

func (c *replyCache) set(key replyKey, answer string, usedSearch bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	for k, e := range c.entries {
		if now.Sub(e.at) > dupCacheTTL {
			delete(c.entries, k)
		}
	}
	c.entries[key] = dupEntry{answer, usedSearch, now}
}
