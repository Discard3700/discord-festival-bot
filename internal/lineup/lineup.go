package lineup

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Festival struct {
	ID       int
	Name     string
	Slug     string
	StartsAt time.Time
	EndsAt   time.Time
}

type Artist struct {
	ID         int
	FestivalID int
	Name       string
	Stage      string
	StartsAt   time.Time
	EndsAt     time.Time
}

var weekdays = map[string]time.Weekday{
	"sunday": time.Sunday, "sun": time.Sunday,
	"monday": time.Monday, "mon": time.Monday,
	"tuesday": time.Tuesday, "tue": time.Tuesday,
	"wednesday": time.Wednesday, "wed": time.Wednesday,
	"thursday": time.Thursday, "thu": time.Thursday,
	"friday": time.Friday, "fri": time.Friday,
	"saturday": time.Saturday, "sat": time.Saturday,
}

func ParseWeekday(s string) (time.Weekday, bool) {
	d, ok := weekdays[strings.ToLower(strings.TrimSpace(s))]
	return d, ok
}

func UpsertFestival(ctx context.Context, pool *pgxpool.Pool, f Festival) (int, error) {
	var id int
	err := pool.QueryRow(ctx, `
		INSERT INTO festivals (name, slug, starts_at, ends_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (slug) DO UPDATE
		  SET name = EXCLUDED.name, starts_at = EXCLUDED.starts_at, ends_at = EXCLUDED.ends_at
		RETURNING id`,
		f.Name, f.Slug, f.StartsAt, f.EndsAt,
	).Scan(&id)
	return id, err
}

// ErrNoFestival is returned when no festival matches.
var ErrNoFestival = errors.New("festival not found")

const festivalCols = `SELECT id, name, slug, starts_at, ends_at FROM festivals`

// DefaultFestival returns the festival that is on now, else the next one to
// start, else the last one to have ended.
func DefaultFestival(ctx context.Context, pool *pgxpool.Pool) (*Festival, error) {
	return queryFestival(ctx, pool, ` ORDER BY
		CASE WHEN NOW() BETWEEN starts_at AND ends_at THEN 0 WHEN starts_at > NOW() THEN 1 ELSE 2 END,
		CASE WHEN ends_at >= NOW() THEN starts_at END,
		ends_at DESC
		LIMIT 1`)
}

func FestivalBySlug(ctx context.Context, pool *pgxpool.Pool, slug string) (*Festival, error) {
	return queryFestival(ctx, pool, ` WHERE slug = $1`, slug)
}

func queryFestival(ctx context.Context, pool *pgxpool.Pool, clauses string, args ...any) (*Festival, error) {
	var f Festival
	err := pool.QueryRow(ctx, festivalCols+clauses, args...).Scan(&f.ID, &f.Name, &f.Slug, &f.StartsAt, &f.EndsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoFestival
	}
	if err != nil {
		return nil, fmt.Errorf("query festival: %w", err)
	}
	return &f, nil
}

// artistCols must list the columns in the order of Artist's fields.
const artistCols = `SELECT id, festival_id, name, stage, starts_at, ends_at FROM artists`

func queryArtists(ctx context.Context, pool *pgxpool.Pool, clauses string, args ...any) ([]Artist, error) {
	rows, err := pool.Query(ctx, artistCols+clauses, args...)
	if err != nil {
		return nil, fmt.Errorf("query artists: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Artist])
}

func AllArtists(ctx context.Context, pool *pgxpool.Pool, festivalID int) ([]Artist, error) {
	return queryArtists(ctx, pool, ` WHERE festival_id = $1 ORDER BY starts_at, stage`, festivalID)
}

func NowPlaying(ctx context.Context, pool *pgxpool.Pool, festivalID int) ([]Artist, error) {
	return queryArtists(ctx, pool,
		` WHERE festival_id = $1 AND NOW() BETWEEN starts_at AND ends_at ORDER BY stage, starts_at`, festivalID)
}

func NextPlaying(ctx context.Context, pool *pgxpool.Pool, festivalID int) ([]Artist, error) {
	return queryArtists(ctx, pool,
		` WHERE festival_id = $1 AND starts_at > NOW() AND starts_at <= NOW() + INTERVAL '1 hour' ORDER BY starts_at, stage`,
		festivalID)
}

func ByDay(ctx context.Context, pool *pgxpool.Pool, festivalID int, day time.Weekday, stage string, loc *time.Location) ([]Artist, error) {
	all, err := queryArtists(ctx, pool,
		` WHERE festival_id = $1 AND ($2 = '' OR stage ILIKE $2) ORDER BY stage, starts_at`, festivalID, stage)
	if err != nil {
		return nil, err
	}
	return filterDay(all, day, loc), nil
}

func ByArtist(ctx context.Context, pool *pgxpool.Pool, festivalID int, name string) ([]Artist, error) {
	return queryArtists(ctx, pool,
		` WHERE festival_id = $1 AND name ILIKE '%' || $2 || '%' ORDER BY starts_at`, festivalID, name)
}

func Upsert(ctx context.Context, pool *pgxpool.Pool, a Artist) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO artists (festival_id, name, stage, starts_at, ends_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (festival_id, name, starts_at) DO UPDATE
		  SET stage = EXCLUDED.stage, ends_at = EXCLUDED.ends_at`,
		a.FestivalID, a.Name, a.Stage, a.StartsAt, a.EndsAt)
	return err
}

func filterDay(artists []Artist, day time.Weekday, loc *time.Location) []Artist {
	var out []Artist
	for _, a := range artists {
		if a.StartsAt.In(loc).Weekday() == day {
			out = append(out, a)
		}
	}
	return out
}
