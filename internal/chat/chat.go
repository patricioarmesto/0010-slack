// Package chat tiene los tipos del dominio, compartidos por la API, Kafka,
// el WebSocket y los reportes.
package chat

import "time"

type Channel struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// Message viaja igual por HTTP, Kafka y WebSocket. El evento lleva el mensaje
// entero para que quien lo consume no tenga que volver a preguntarle a Postgres.
type Message struct {
	ID        string    `json:"id"`
	ChannelID string    `json:"channel_id"`
	User      string    `json:"user"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}
