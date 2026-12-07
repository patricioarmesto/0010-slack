// Package report copia los mensajes a ClickHouse y responde búsqueda y stats.
//
// ¿Por qué Postgres es la fuente de verdad y ClickHouse solo búsqueda y
// reportes? Postgres da transacciones, UNIQUE y claves foráneas: lo que hace
// falta para decidir si alguien puede escribir y para no perder lo que escribió.
// ClickHouse está hecho para recorrer y agregar millones de filas rapidísimo,
// pero no para garantizar unicidad, y además le llegan los datos con atraso, vía
// Kafka. Si se borra, se pierden la búsqueda y los gráficos, no los mensajes.
package report

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/segmentio/kafka-go"

	"github.com/patricioarmesto/0010-slack/internal/chat"
)

// ClickHouse habla HTTP, así que no hace falta ningún driver.
type ClickHouse struct{ URL, User, Password string }

var client = &http.Client{Timeout: 10 * time.Second}

func (c ClickHouse) do(ctx context.Context, query string, params url.Values, body io.Reader) ([]byte, error) {
	q := url.Values{
		"database":                {"slack"},
		"query":                   {query},
		"date_time_output_format": {"iso"},
		"output_format_json_quote_64bit_integers": {"0"},
	}
	for k, v := range params {
		q[k] = v
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/?"+q.Encode(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-ClickHouse-User", c.User)
	req.Header.Set("X-ClickHouse-Key", c.Password)
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err == nil && res.StatusCode != http.StatusOK {
		err = fmt.Errorf("clickhouse %d: %s", res.StatusCode, out)
	}
	return out, err
}

type row struct {
	Date      string `json:"date"`
	MessageID string `json:"message_id"`
	ChannelID string `json:"channel_id"`
	User      string `json:"user"`
	Text      string `json:"text"`
}

func (c ClickHouse) Insert(ctx context.Context, batch []chat.Message) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, m := range batch {
		if err := enc.Encode(row{m.CreatedAt.UTC().Format("2006-01-02 15:04:05.000"), m.ID, m.ChannelID, m.User, m.Text}); err != nil {
			return err
		}
	}
	_, err := c.do(ctx, "INSERT INTO messages_report FORMAT JSONEachRow", nil, &buf)
	return err
}

// Run junta eventos y los inserta de a muchos. ClickHouse crea una "parte" en
// disco por cada INSERT: de a una fila se ahoga. Cortamos a las 100 filas o al
// segundo, lo que pase primero, y confirmamos offsets recién después de
// insertar. Si se cae entre ambos pasos habrá filas repetidas; las consultas
// las descartan por message_id.
func Run(ctx context.Context, r *kafka.Reader, c ClickHouse) {
	for ctx.Err() == nil {
		first, err := r.FetchMessage(ctx)
		if err != nil {
			log.Printf("report: kafka: %v", err)
			time.Sleep(time.Second)
			continue
		}
		msgs := []kafka.Message{first}
		window, cancel := context.WithTimeout(ctx, time.Second)
		for len(msgs) < 100 {
			m, err := r.FetchMessage(window)
			if err != nil {
				break
			}
			msgs = append(msgs, m)
		}
		cancel()

		var batch []chat.Message
		for _, km := range msgs {
			var m chat.Message
			if err := json.Unmarshal(km.Value, &m); err != nil {
				log.Printf("report: evento ilegible, lo salteo: %v", err)
				continue
			}
			batch = append(batch, m)
		}
		for len(batch) > 0 && ctx.Err() == nil {
			if err := c.Insert(ctx, batch); err != nil {
				log.Printf("report: insert, reintento: %v", err)
				time.Sleep(2 * time.Second)
				continue
			}
			log.Printf("report: %d filas a ClickHouse", len(batch))
			break
		}
		if err := r.CommitMessages(ctx, msgs...); err != nil {
			log.Printf("report: commit: %v", err)
		}
	}
}

// shortcut: ILIKE recorre toda la tabla, agregar un índice de texto cuando la
// búsqueda se sienta lenta.
const (
	searchQuery = `SELECT date, message_id, channel_id, user, text FROM messages_report
WHERE text ILIKE {pattern:String} ORDER BY date DESC LIMIT 1 BY message_id LIMIT 20 FORMAT JSONEachRow`
	// uniqExact y no count(): un evento reentregado no es un mensaje más.
	statsQuery = `SELECT channel_id, uniqExact(message_id) AS count FROM messages_report
GROUP BY channel_id ORDER BY count DESC FORMAT JSONEachRow`
)

// El texto buscado viaja como parámetro, nunca pegado en el SQL. Además hay que
// escapar los comodines de LIKE (buscar "100%" es literal) y, por encima, las
// barras, porque ClickHouse interpreta los escapes del parámetro al leerlo.
var (
	likeEscape  = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	paramEscape = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`)
)

func pattern(q string) string { return paramEscape.Replace("%" + likeEscape.Replace(q) + "%") }

func (c ClickHouse) respond(w http.ResponseWriter, r *http.Request, query string, params url.Values) {
	out, err := c.do(r.Context(), query, params, nil)
	if err != nil {
		log.Printf("report: %v", err)
		http.Error(w, "reportes no disponibles", http.StatusBadGateway)
		return
	}
	rows := []json.RawMessage{}
	for _, line := range bytes.Split(bytes.TrimSpace(out), []byte("\n")) {
		if len(line) > 0 {
			rows = append(rows, line)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(rows); err != nil {
		log.Printf("report: %v", err)
	}
}

// Search responde GET /api/search?q=deploy.
func (c ClickHouse) Search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" || utf8.RuneCountInString(q) > 100 {
		http.Error(w, "q es obligatorio (hasta 100 caracteres)", http.StatusBadRequest)
		return
	}
	c.respond(w, r, searchQuery, url.Values{"param_pattern": {pattern(q)}})
}

// Stats responde GET /api/stats?by-channel.
func (c ClickHouse) Stats(w http.ResponseWriter, r *http.Request) {
	if !r.URL.Query().Has("by-channel") {
		http.Error(w, "usá ?by-channel", http.StatusBadRequest)
		return
	}
	c.respond(w, r, statsQuery, nil)
}
