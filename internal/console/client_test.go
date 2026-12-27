package console

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// O contrato com o Console precisa bater: o Console devolve "desired".
// (Bug real: o bot esperava "disabled" e recebia lista vazia.)
func TestStateDecodificaDesired(t *testing.T) {
	var st State
	if err := json.Unmarshal([]byte(`{"desired":["clima","play"],"updatedAt":"2026-11-10T00:00:00Z"}`), &st); err != nil {
		t.Fatalf("decode falhou: %v", err)
	}
	if len(st.Desired) != 2 || st.Desired[0] != "clima" {
		t.Fatalf("desired não foi decodificado: %v", st.Desired)
	}
}

func TestFetchStateSession(t *testing.T) {
	for _, tc := range []struct {
		connected bool
		status    string
	}{{true, "connected"}, {false, "disconnected"}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-WhatsApp-Status") != tc.status || r.Header.Get("X-Bot-Token") != "teste" {
				t.Error("estado ou autenticação ausentes")
			}
			if err := json.NewEncoder(w).Encode(State{Desired: []string{"play"}}); err != nil {
				t.Error(err)
			}
		}))
		defer srv.Close()
		state, err := NewClient(srv.URL, "teste", nil).FetchState(context.Background(), tc.connected)
		if err != nil || len(state.Desired) != 1 || state.Desired[0] != "play" {
			t.Fatalf("estado=%v erro=%v", state, err)
		}
	}
}
