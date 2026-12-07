// El backend es un solo binario con cuatro roles: API HTTP, WebSocket, fan-out y
// consumer de reportes. La API solo se entera de los otros dos consumidores a
// través de Kafka, así que separarlos en containers sería moverlos a otro main.
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"

	"github.com/patricioarmesto/0010-slack/internal/api"
	"github.com/patricioarmesto/0010-slack/internal/events"
	"github.com/patricioarmesto/0010-slack/internal/realtime"
	"github.com/patricioarmesto/0010-slack/internal/report"
	"github.com/patricioarmesto/0010-slack/internal/store"
)

// Sin configuración no arrancamos: es mejor fallar acá que en el primer request.
func env(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatalf("falta la variable %s", key)
	}
	return v
}

func main() {
	ctx := context.Background()
	db, err := sql.Open("postgres", env("POSTGRES_DSN"))
	if err != nil {
		log.Fatal(err)
	}
	broker := env("KAFKA_BROKER")
	st := &store.Store{DB: db}
	ch := report.ClickHouse{URL: env("CLICKHOUSE_URL"), User: env("CLICKHOUSE_USER"), Password: env("CLICKHOUSE_PASSWORD")}
	hub := &realtime.Hub{
		Redis:     redis.NewClient(&redis.Options{Addr: env("REDIS_ADDR")}),
		Exists:    st.ChannelExists,
		ValidUser: api.ValidUser,
	}

	go events.Consume(ctx, events.NewReader(broker, "fanout"), hub.Deliver)
	go report.Run(ctx, events.NewReader(broker, "reporter"), ch)

	mux := http.NewServeMux()
	(&api.API{Store: st, Publish: events.NewPublisher(broker).Publish}).Routes(mux)
	mux.HandleFunc("GET /ws", hub.ServeWS)
	mux.HandleFunc("GET /api/presence", hub.Presence)
	mux.HandleFunc("POST /simulate/cut", hub.SimulateCut)
	mux.HandleFunc("GET /api/search", ch.Search)
	mux.HandleFunc("GET /api/stats", ch.Stats)

	log.Print("backend escuchando en :8080")
	srv := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
