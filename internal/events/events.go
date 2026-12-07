// Package events publica y consume el topic messages.events.
//
// ¿Por qué el fan-out pasa por Kafka? La API solo anuncia "hay un mensaje
// nuevo". Quien lo empuja por WebSocket y quien lo copia a ClickHouse leen cada
// uno a su ritmo: sumar un tercero no toca la API, y si ClickHouse está lento
// el chat sigue en vivo.
package events

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/segmentio/kafka-go"

	"github.com/patricioarmesto/0010-slack/internal/chat"
)

const Topic = "messages.events"

type Publisher struct{ Writer *kafka.Writer }

func NewPublisher(broker string) *Publisher {
	return &Publisher{Writer: &kafka.Writer{
		Addr:  kafka.TCP(broker),
		Topic: Topic,
		// La clave es el canal: sus mensajes caen en la misma partición y se
		// leen en el orden en que se publicaron.
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
		WriteTimeout: 5 * time.Second,
	}}
}

func (p *Publisher) Publish(ctx context.Context, m chat.Message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return p.Writer.WriteMessages(ctx, kafka.Message{Key: []byte(m.ChannelID), Value: b})
}

// NewReader crea un consumidor. Cada groupID recibe TODOS los eventos por su
// cuenta: el fan-out y los reportes leen el mismo topic sin pisarse.
func NewReader(broker, groupID string) *kafka.Reader {
	return kafka.NewReader(kafka.ReaderConfig{
		Brokers:     []string{broker},
		Topic:       Topic,
		GroupID:     groupID,
		StartOffset: kafka.FirstOffset,
		MaxWait:     500 * time.Millisecond,
	})
}

// Consume entrega de a un mensaje y después confirma el offset. Es "al menos una
// vez": ante una caída el evento puede volver, y por eso el navegador descarta
// los repetidos por id.
func Consume(ctx context.Context, r *kafka.Reader, handle func(chat.Message)) {
	for ctx.Err() == nil {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			log.Printf("kafka: no pude leer: %v", err)
			time.Sleep(time.Second)
			continue
		}
		var m chat.Message
		if err := json.Unmarshal(msg.Value, &m); err != nil {
			log.Printf("kafka: evento ilegible, lo salteo: %v", err)
		} else {
			handle(m)
		}
		if err := r.CommitMessages(ctx, msg); err != nil {
			log.Printf("kafka: no pude confirmar offset: %v", err)
		}
	}
}
