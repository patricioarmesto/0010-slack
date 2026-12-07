package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/patricioarmesto/0010-slack/internal/chat"
)

const channel = "11111111-1111-1111-1111-111111111111"

// fake implementa solo lo que estos casos tocan.
type fake struct {
	Store
	member bool
	calls  *[]string
}

func (f fake) ChannelExists(_ context.Context, id string) (bool, error) { return id == channel, nil }
func (f fake) IsMember(context.Context, string, string) (bool, error)   { return f.member, nil }
func (f fake) CreateMessage(context.Context, string, string, string) (chat.Message, error) {
	*f.calls = append(*f.calls, "postgres")
	return chat.Message{ID: "m1"}, nil
}

func TestCreateMessage(t *testing.T) {
	cases := []struct {
		name, id, body string
		member         bool
		publishErr     error
		status         int
		calls          string
	}{
		{"miembro: guarda y después publica", channel, `{"user":"ana","text":"hola"}`, true, nil, 201, "postgres,kafka"},
		{"no miembro: 403 sin guardar", channel, `{"user":"ana","text":"hola"}`, false, nil, 403, ""},
		{"texto vacío", channel, `{"user":"ana","text":"   "}`, true, nil, 400, ""},
		{"canal inexistente", "x", `{"user":"ana","text":"hola"}`, true, nil, 404, ""},
		{"Kafka caído: igual 201", channel, `{"user":"ana","text":"hola"}`, true, errors.New("sin broker"), 201, "postgres,kafka"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var calls []string
			a := &API{Store: fake{member: c.member, calls: &calls}, Publish: func(context.Context, chat.Message) error {
				calls = append(calls, "kafka")
				return c.publishErr
			}}
			mux := http.NewServeMux()
			a.Routes(mux)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, httptest.NewRequest("POST", "/channels/"+c.id+"/messages", strings.NewReader(c.body)))
			if w.Code != c.status || strings.Join(calls, ",") != c.calls {
				t.Fatalf("status %d calls %v", w.Code, calls)
			}
		})
	}
}

func TestChannelName(t *testing.T) {
	for name, ok := range map[string]bool{"general": true, "diseño-2": true, "General": false, "con espacio": false, "": false} {
		if channelName.MatchString(name) != ok {
			t.Errorf("%q: esperaba %v", name, ok)
		}
	}
}
