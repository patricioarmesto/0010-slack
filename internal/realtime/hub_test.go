package realtime

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"

	"github.com/patricioarmesto/0010-slack/internal/chat"
)

func setup(t *testing.T) (*Hub, *miniredis.Miniredis, func(channel, user string) *websocket.Conn) {
	mr := miniredis.RunT(t)
	h := &Hub{
		Redis:     redis.NewClient(&redis.Options{Addr: mr.Addr()}),
		Exists:    func(context.Context, string) (bool, error) { return true, nil },
		ValidUser: func(u string) bool { return u != "" },
	}
	srv := httptest.NewServer(http.HandlerFunc(h.ServeWS))
	t.Cleanup(srv.Close)
	dial := func(channel, user string) *websocket.Conn {
		c, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(srv.URL, "http")+"?channel_id="+channel+"&user="+user, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.CloseNow() })
		if e := read(t, c); e.Type != "ready" {
			t.Fatalf("esperaba ready, llegó %+v", e)
		}
		return c
	}
	return h, mr, dial
}

func read(t *testing.T, c *websocket.Conn) (e Event) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &e); err != nil {
		t.Fatal(err)
	}
	return e
}

// until saltea los avisos de presencia hasta el evento buscado.
func until(t *testing.T, c *websocket.Conn, match func(Event) bool) Event {
	t.Helper()
	for {
		if e := read(t, c); match(e) {
			return e
		}
	}
}

func eventually(t *testing.T, cond func() bool) {
	t.Helper()
	for range 200 {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no se cumplió a tiempo")
}

func (h *Hub) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

func TestFanOutSoloAlCanal(t *testing.T) {
	h, _, dial := setup(t)
	ana, beto := dial("a", "ana"), dial("b", "beto")
	h.Deliver(chat.Message{ChannelID: "a", Text: "para a"})
	h.Deliver(chat.Message{ChannelID: "b", Text: "para b"})
	isMessage := func(e Event) bool { return e.Type == "message" }
	if got := until(t, ana, isMessage).Message.Text; got != "para a" {
		t.Fatalf("ana recibió %q", got)
	}
	if got := until(t, beto, isMessage).Message.Text; got != "para b" {
		t.Fatalf("beto recibió %q", got)
	}
}

func TestPresenciaConDosPestañas(t *testing.T) {
	h, mr, dial := setup(t)
	beto := dial("a", "beto")
	uno, dos := dial("a", "ana"), dial("a", "ana")
	if ttl := mr.TTL("presence:ana"); ttl != TTL {
		t.Fatalf("ttl %v", ttl)
	}

	uno.Close(websocket.StatusNormalClosure, "")
	eventually(t, func() bool { return h.count() == 2 })
	if !mr.Exists("presence:ana") {
		t.Fatal("con otra pestaña abierta sigue online")
	}

	dos.Close(websocket.StatusNormalClosure, "")
	until(t, beto, func(e Event) bool { return e.Type == "presence" && e.User == "ana" && !e.Online })
	if mr.Exists("presence:ana") {
		t.Fatal("al cerrar la última se borra la clave")
	}
}

func TestCorteDejaLaClaveHastaQueVence(t *testing.T) {
	h, mr, dial := setup(t)
	dial("a", "ana")
	if n := h.Cut("ana"); n != 1 {
		t.Fatalf("cortó %d", n)
	}
	eventually(t, func() bool { return h.count() == 0 })
	if !mr.Exists("presence:ana") {
		t.Fatal("un corte no borra la clave")
	}
	mr.FastForward(TTL + time.Second)
	if mr.Exists("presence:ana") {
		t.Fatal("el TTL tiene que vencerla")
	}
}

func TestHeartbeatRenueva(t *testing.T) {
	h, mr, dial := setup(t)
	h.Heartbeat = 20 * time.Millisecond
	c := dial("a", "ana")
	go func() { // leer es lo que hace que el cliente conteste los ping
		for {
			if _, _, err := c.Read(context.Background()); err != nil {
				return
			}
		}
	}()
	mr.FastForward(TTL - time.Second)
	eventually(t, func() bool { return mr.TTL("presence:ana") == TTL })
}
