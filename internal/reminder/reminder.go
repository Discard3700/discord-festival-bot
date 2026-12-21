package reminder

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type WithArtist struct {
	ID           int
	ChannelID    string
	RemindAt     time.Time
	ArtistID     int
	ArtistName   string
	Stage        string
	StartsAt     time.Time
	EndsAt       time.Time
	FestivalName string
}

// joinCols must list the columns in the order of WithArtist's fields.
const joinCols = `SELECT r.id, r.channel_id, r.remind_at, a.id, a.name, a.stage, a.starts_at, a.ends_at, f.name` +
	` FROM reminders r JOIN artists a ON a.id = r.artist_id JOIN festivals f ON f.id = a.festival_id`

func query(ctx context.Context, pool *pgxpool.Pool, clauses string, args ...any) ([]WithArtist, error) {
	rows, err := pool.Query(ctx, joinCols+clauses, args...)
	if err != nil {
		return nil, fmt.Errorf("query reminders: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[WithArtist])
}

func Create(ctx context.Context, pool *pgxpool.Pool, artistID int, channelID string, remindAt time.Time) error {
	_, err := pool.Exec(ctx,
		`INSERT INTO reminders (artist_id, channel_id, remind_at) VALUES ($1, $2, $3)`,
		artistID, channelID, remindAt)
	return err
}

func Due(ctx context.Context, pool *pgxpool.Pool) ([]WithArtist, error) {
	return query(ctx, pool, ` WHERE NOT r.sent AND r.remind_at <= NOW() ORDER BY r.remind_at`)
}

func MarkSent(ctx context.Context, pool *pgxpool.Pool, id int) error {
	_, err := pool.Exec(ctx, `UPDATE reminders SET sent = TRUE WHERE id = $1`, id)
	return err
}

func Pending(ctx context.Context, pool *pgxpool.Pool, festivalID int) ([]WithArtist, error) {
	return query(ctx, pool, ` WHERE NOT r.sent AND f.id = $1 ORDER BY r.remind_at`, festivalID)
}

func CancelByArtist(ctx context.Context, pool *pgxpool.Pool, artistID int) (int64, error) {
	tag, err := pool.Exec(ctx, `DELETE FROM reminders WHERE artist_id = $1 AND NOT sent`, artistID)
	return tag.RowsAffected(), err
}
