// Package store es el acceso a Postgres, la fuente de verdad de canales,
// miembros y mensajes.
package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/lib/pq"

	"github.com/patricioarmesto/0010-slack/internal/chat"
)

var (
	ErrNotFound  = errors.New("canal inexistente")
	ErrNameTaken = errors.New("ya existe un canal con ese nombre")
)

type Store struct{ DB *sql.DB }

func code(err error) pq.ErrorCode {
	var e *pq.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// CreateChannel crea el canal y suma a quien lo creó en una sola transacción:
// nunca puede quedar un canal sin su primer miembro.
func (s *Store) CreateChannel(ctx context.Context, name, createdBy string) (c chat.Channel, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	// Después de un Commit el Rollback no hace nada.
	defer tx.Rollback()

	// El nombre único lo garantiza el UNIQUE de la base, no un SELECT previo:
	// dos pedidos simultáneos pasarían los dos el SELECT.
	err = tx.QueryRowContext(ctx,
		`INSERT INTO channels (name, created_by) VALUES ($1, $2) RETURNING id, name, created_by, created_at`,
		name, createdBy).Scan(&c.ID, &c.Name, &c.CreatedBy, &c.CreatedAt)
	if code(err) == "23505" {
		return c, ErrNameTaken
	}
	if err != nil {
		return c, err
	}
	// "user" va entre comillas porque es palabra reservada en Postgres.
	if _, err = tx.ExecContext(ctx, `INSERT INTO channel_members (channel_id, "user") VALUES ($1, $2)`, c.ID, createdBy); err != nil {
		return c, err
	}
	return c, tx.Commit()
}

func (s *Store) Channels(ctx context.Context) ([]chat.Channel, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, created_by, created_at FROM channels ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []chat.Channel{}
	for rows.Next() {
		var c chat.Channel
		if err := rows.Scan(&c.ID, &c.Name, &c.CreatedBy, &c.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, c)
	}
	return list, rows.Err()
}

func (s *Store) ChannelExists(ctx context.Context, id string) (ok bool, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM channels WHERE id = $1)`, id).Scan(&ok)
	return ok, err
}

// AddMember es idempotente: unirse dos veces (doble click) no es un error.
func (s *Store) AddMember(ctx context.Context, channelID, user string) error {
	_, err := s.DB.ExecContext(ctx,
		`INSERT INTO channel_members (channel_id, "user") VALUES ($1, $2) ON CONFLICT (channel_id, "user") DO NOTHING`,
		channelID, user)
	if code(err) == "23503" { // la clave foránea: el canal no existe
		return ErrNotFound
	}
	return err
}

func (s *Store) IsMember(ctx context.Context, channelID, user string) (ok bool, err error) {
	err = s.DB.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM channel_members WHERE channel_id = $1 AND "user" = $2)`,
		channelID, user).Scan(&ok)
	return ok, err
}

func (s *Store) Members(ctx context.Context, channelID string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT "user" FROM channel_members WHERE channel_id = $1 ORDER BY "user"`, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []string{}
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	return list, rows.Err()
}

func (s *Store) CreateMessage(ctx context.Context, channelID, user, text string) (m chat.Message, err error) {
	err = s.DB.QueryRowContext(ctx,
		`INSERT INTO messages (channel_id, "user", text) VALUES ($1, $2, $3) RETURNING id, channel_id, "user", text, created_at`,
		channelID, user, text).Scan(&m.ID, &m.ChannelID, &m.User, &m.Text, &m.CreatedAt)
	return m, err
}

// Messages devuelve los últimos 50, del más viejo al más nuevo.
// shortcut: sin paginar, agregar un cursor cuando haga falta ver más historial.
func (s *Store) Messages(ctx context.Context, channelID string) ([]chat.Message, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT * FROM (
		SELECT id, channel_id, "user", text, created_at FROM messages
		WHERE channel_id = $1 ORDER BY created_at DESC LIMIT 50
	) ultimos ORDER BY created_at`, channelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []chat.Message{}
	for rows.Next() {
		var m chat.Message
		if err := rows.Scan(&m.ID, &m.ChannelID, &m.User, &m.Text, &m.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, m)
	}
	return list, rows.Err()
}
