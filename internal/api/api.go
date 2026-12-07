// Package api es la API HTTP de canales, miembros y mensajes.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/patricioarmesto/0010-slack/internal/chat"
	"github.com/patricioarmesto/0010-slack/internal/store"
)

// Store es lo que la API necesita de Postgres. Es una interfaz para poder probar
// las reglas sin levantar una base.
type Store interface {
	CreateChannel(ctx context.Context, name, createdBy string) (chat.Channel, error)
	Channels(ctx context.Context) ([]chat.Channel, error)
	ChannelExists(ctx context.Context, id string) (bool, error)
	AddMember(ctx context.Context, channelID, user string) error
	IsMember(ctx context.Context, channelID, user string) (bool, error)
	Members(ctx context.Context, channelID string) ([]string, error)
	CreateMessage(ctx context.Context, channelID, user, text string) (chat.Message, error)
	Messages(ctx context.Context, channelID string) ([]chat.Message, error)
}

type API struct {
	Store   Store
	Publish func(context.Context, chat.Message) error
}

var (
	channelName = regexp.MustCompile(`^[a-z0-9ñáéíóúü_-]{1,80}$`)
	uuid        = regexp.MustCompile(`^[0-9a-fA-F]{8}-([0-9a-fA-F]{4}-){3}[0-9a-fA-F]{12}$`)
)

const (
	maxUser = 40
	maxText = 4000
)

func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("POST /channels", a.createChannel)
	mux.HandleFunc("GET /channels", a.listChannels)
	mux.HandleFunc("POST /channels/{id}/members", a.inChannel(a.addMember))
	mux.HandleFunc("GET /channels/{id}/members", a.inChannel(a.listMembers))
	mux.HandleFunc("POST /channels/{id}/messages", a.inChannel(a.createMessage))
	mux.HandleFunc("GET /channels/{id}/messages", a.inChannel(a.listMessages))
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("api: respuesta: %v", err)
	}
}

func fail(w http.ResponseWriter, status int, msg string) {
	reply(w, status, map[string]string{"error": msg})
}

func internal(w http.ResponseWriter, err error) {
	// El detalle queda en el log: al cliente no le contamos cómo es la base.
	log.Printf("api: %v", err)
	fail(w, http.StatusInternalServerError, "error interno")
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(into); err != nil {
		fail(w, http.StatusBadRequest, "JSON inválido")
		return false
	}
	return true
}

// ValidUser dice si un nombre de persona es aceptable.
func ValidUser(u string) bool {
	return strings.TrimSpace(u) == u && u != "" && utf8.RuneCountInString(u) <= maxUser
}

// inChannel responde 404 antes de llegar al handler si el canal no existe.
func (a *API) inChannel(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		ok := uuid.MatchString(id)
		if ok {
			var err error
			if ok, err = a.Store.ChannelExists(r.Context(), id); err != nil {
				internal(w, err)
				return
			}
		}
		if !ok {
			fail(w, http.StatusNotFound, store.ErrNotFound.Error())
			return
		}
		next(w, r, id)
	}
}

func (a *API) createChannel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name      string `json:"name"`
		CreatedBy string `json:"created_by"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !channelName.MatchString(in.Name) || !ValidUser(in.CreatedBy) {
		fail(w, http.StatusBadRequest, "name va en minúsculas y sin espacios (letras, números, - o _), y created_by es obligatorio")
		return
	}
	c, err := a.Store.CreateChannel(r.Context(), in.Name, in.CreatedBy)
	switch {
	case errors.Is(err, store.ErrNameTaken):
		fail(w, http.StatusConflict, err.Error())
	case err != nil:
		internal(w, err)
	default:
		reply(w, http.StatusCreated, c)
	}
}

func (a *API) listChannels(w http.ResponseWriter, r *http.Request) {
	list, err := a.Store.Channels(r.Context())
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusOK, list)
}

func (a *API) addMember(w http.ResponseWriter, r *http.Request, channelID string) {
	var in struct {
		User string `json:"user"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !ValidUser(in.User) {
		fail(w, http.StatusBadRequest, "user es obligatorio")
		return
	}
	if err := a.Store.AddMember(r.Context(), channelID, in.User); err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusCreated, map[string]string{"channel_id": channelID, "user": in.User})
}

func (a *API) listMembers(w http.ResponseWriter, r *http.Request, channelID string) {
	list, err := a.Store.Members(r.Context(), channelID)
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusOK, list)
}

func (a *API) createMessage(w http.ResponseWriter, r *http.Request, channelID string) {
	var in struct {
		User string `json:"user"`
		Text string `json:"text"`
	}
	if !decode(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	if !ValidUser(in.User) || text == "" || utf8.RuneCountInString(text) > maxText {
		fail(w, http.StatusBadRequest, "user y text son obligatorios (text hasta 4000 caracteres)")
		return
	}

	// ¿Por qué la membresía se valida ANTES de guardar? Porque una vez en
	// Postgres el mensaje existe: aparece en el historial, sale por Kafka y se
	// copia a ClickHouse. Rechazar después sería salir a borrarlo de tres lados,
	// y mientras tanto otras personas ya lo leyeron.
	member, err := a.Store.IsMember(r.Context(), channelID, in.User)
	if err != nil {
		internal(w, err)
		return
	}
	if !member {
		fail(w, http.StatusForbidden, "tenés que unirte al canal para escribir")
		return
	}

	// ¿Por qué primero Postgres y después Kafka? Postgres es la fuente de
	// verdad: asigna el id y la fecha, y si falla no pasó nada y respondemos
	// error. Al revés, la gente vería en vivo un mensaje que quizás nunca se
	// guarde y que desaparece al recargar.
	m, err := a.Store.CreateMessage(r.Context(), channelID, in.User, text)
	if err != nil {
		internal(w, err)
		return
	}
	// Ya está guardado: publicamos aunque el cliente corte la conexión. Y si
	// Kafka falla respondemos 201 igual, porque un error haría que la persona
	// reenvíe y duplique el mensaje. Se pierde el aviso en vivo y la copia para
	// búsqueda; cerrar ese hueco pide un Transactional Outbox, fuera de alcance
	// a propósito.
	if err := a.Publish(context.WithoutCancel(r.Context()), m); err != nil {
		log.Printf("api: mensaje %s guardado pero no publicado: %v", m.ID, err)
	}
	reply(w, http.StatusCreated, m)
}

func (a *API) listMessages(w http.ResponseWriter, r *http.Request, channelID string) {
	list, err := a.Store.Messages(r.Context(), channelID)
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, http.StatusOK, list)
}
