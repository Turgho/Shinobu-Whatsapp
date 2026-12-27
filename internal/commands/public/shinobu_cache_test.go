package public

import "testing"

func TestReplyCacheIsolatesSenders(t *testing.T) {
	cache := &replyCache{entries: make(map[replyKey]dupEntry)}
	key := replyKey{"grupo", "ana", "id1"}
	cache.set(key, "Ana", true)
	if reply, ok := cache.get(key); !ok || reply.answer != "Ana" || !reply.usedSearch {
		t.Fatalf("resposta em cache incorreta: %+v", reply)
	}
	other := key
	other.messageID = "id2"
	if _, ok := cache.get(other); ok {
		t.Fatal("nova pergunta reutilizou a resposta anterior")
	}
	key.sender = "bia"
	if _, ok := cache.get(key); ok {
		t.Fatal("resposta de outra pessoa reaproveitada")
	}
}
