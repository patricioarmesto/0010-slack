// Package realtime mantiene las conexiones WebSocket, la presencia en Redis y el
// fan-out de mensajes.
//
// ¿Por qué WebSocket y no polling? Con polling cada pestaña pregunta "¿hay algo
// nuevo?" cada pocos segundos: casi siempre la respuesta es no, la base trabaja
// igual y el mensaje llega con demora. Con WebSocket la conexión queda abierta y
// el servidor empuja solo cuando hay algo que contar.
//
// ¿Por qué la presencia va en Redis con TTL y no en Postgres? Es un dato que
// caduca solo, se reescribe cada 10 segundos por persona y a nadie le interesa
// su historia. Con TTL, si un navegador se cuelga o el backend muere, la clave
// vence sin que nadie tenga que limpiar. En Postgres quedaría "online" para
// siempre, o habría que escribir un proceso que barra filas viejas.
package realtime

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"

	"github.com/patricioarmesto/0010-slack/internal/chat"
)

const (
	// El TTL aguanta dos heartbeats perdidos antes de dar a alguien por caído.
	TTL       = 30 * time.Second
	Heartbeat = 10 * time.Second
	prefix    = "presence:"
)

// Event es lo que baja por el WebSocket.
type Event struct {
	Type    string        `json:"type"` // ready | message | presence
	Message *chat.Message `json:"message,omitempty"`
	User    string        `json:"user,omitempty"`
	Online  bool          `json:"online,omitempty"`
}

type client struct {
	channel, user string
	conn          *websocket.Conn
	send          chan []byte
	cut           bool // corte simulado: se va sin borrar su presencia
}

type Hub struct {
	Redis *redis.Client
	// Exists evita abrir sockets contra canales inventados.
	Exists    func(ctx context.Context, channelID string) (bool, error)
	ValidUser func(string) bool
	Heartbeat time.Duration

	mu      sync.Mutex
	clients map[*client]bool
}

// ServeWS atiende GET /ws?channel_id=xxx&user=patricio.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	channel, user := r.URL.Query().Get("channel_id"), r.URL.Query().Get("user")
	if !h.ValidUser(user) {
		http.Error(w, "user es obligatorio", http.StatusBadRequest)
		return
	}
	// Un channel_id mal formado hace fallar la consulta: también es un 404.
	if ok, err := h.Exists(r.Context(), channel); err != nil || !ok {
		http.Error(w, "canal inexistente", http.StatusNotFound)
		return
	}
	// Accept rechaza orígenes ajenos: otra web no puede abrir el socket.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Printf("ws: %v", err)
		return
	}
	defer conn.CloseNow()
	// El navegador no manda datos por acá (escribir es un POST). CloseRead lee
	// los pong y cancela el contexto cuando la conexión se cierra.
	ctx := conn.CloseRead(context.Background())

	c := &client{channel: channel, user: user, conn: conn, send: make(chan []byte, 32)}
	h.join(c)
	defer h.leave(c)

	every := h.Heartbeat
	if every == 0 {
		every = Heartbeat
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-c.send:
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, b)
			cancel()
			if err != nil {
				return
			}
		case <-tick.C:
			// Renovamos solo si el navegador contesta el ping: una conexión
			// muerta no tiene que mantener viva la presencia.
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
			h.renew(c)
		}
	}
}

func (h *Hub) setOnline(user string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := h.Redis.Set(ctx, prefix+user, "online", TTL).Err(); err != nil {
		log.Printf("presencia: %v", err)
	}
}

func (h *Hub) join(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.clients == nil {
		h.clients = map[*client]bool{}
	}
	h.clients[c] = true
	h.setOnline(c.user)
	// "ready" avisa que ya estamos suscriptos: recién ahí el navegador pide el
	// historial, así no se pierde nada entre una cosa y la otra.
	h.push(c, Event{Type: "ready"})
	h.broadcast(c.channel, Event{Type: "presence", User: c.user, Online: true})
}

func (h *Hub) renew(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !c.cut {
		h.setOnline(c.user)
	}
}

func (h *Hub) leave(c *client) {
	// El mutex cubre también a Redis: sin eso, el DEL de una pestaña que se
	// cierra podría pisar el SET de otra que se está abriendo.
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.clients, c)
	if c.cut {
		return
	}
	// Si le queda otra pestaña abierta, la persona sigue online.
	for other := range h.clients {
		if other.user == c.user {
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := h.Redis.Del(ctx, prefix+c.user).Err(); err != nil {
		log.Printf("presencia: %v", err)
	}
	h.broadcast(c.channel, Event{Type: "presence", User: c.user, Online: false})
}

// push nunca bloquea: una persona con mala conexión no puede frenar al resto.
// Si su cola se llenó la desconectamos; al reconectar pide el historial.
func (h *Hub) push(c *client, e Event) {
	b, err := json.Marshal(e)
	if err != nil {
		log.Printf("ws: %v", err)
		return
	}
	select {
	case c.send <- b:
	default:
		go c.conn.CloseNow()
	}
}

// broadcast se llama con el mutex tomado.
func (h *Hub) broadcast(channel string, e Event) {
	for c := range h.clients {
		if c.channel == channel {
			h.push(c, e)
		}
	}
}

// Deliver es el fan-out: el mensaje que llegó por Kafka va solo a quienes tienen
// abierto ese canal.
//
// El registro de conexiones vive en memoria, así que esto supone una sola
// instancia del backend. Con varias, cada una necesitaría recibir todos los
// eventos (un consumer group propio) para repartir a sus conexiones.
func (h *Hub) Deliver(m chat.Message) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.broadcast(m.ChannelID, Event{Type: "message", Message: &m})
}

// Cut simula que a la persona se le cayó la red: cerramos sus sockets sin borrar
// la clave ni avisar. Sigue figurando online hasta que vence el TTL.
func (h *Hub) Cut(user string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for c := range h.clients {
		if c.user == user {
			c.cut = true
			go c.conn.CloseNow()
			n++
		}
	}
	return n
}

// Presence atiende GET /api/presence leyendo las claves vivas de Redis.
func (h *Hub) Presence(w http.ResponseWriter, r *http.Request) {
	// SCAN y no KEYS: KEYS frena a Redis entero mientras recorre.
	online := []string{}
	it := h.Redis.Scan(r.Context(), 0, prefix+"*", 100).Iterator()
	for it.Next(r.Context()) {
		online = append(online, strings.TrimPrefix(it.Val(), prefix))
	}
	if err := it.Err(); err != nil {
		log.Printf("presencia: %v", err)
		http.Error(w, "presencia no disponible", http.StatusBadGateway)
		return
	}
	// SCAN puede devolver una clave más de una vez.
	slices.Sort(online)
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string][]string{"online": slices.Compact(online)}); err != nil {
		log.Printf("presencia: %v", err)
	}
}

// SimulateCut atiende POST /simulate/cut {user}.
func (h *Hub) SimulateCut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		User string `json:"user"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil || !h.ValidUser(in.User) {
		http.Error(w, "user es obligatorio", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]int{"cut": h.Cut(in.User)}); err != nil {
		log.Printf("ws: %v", err)
	}
}
