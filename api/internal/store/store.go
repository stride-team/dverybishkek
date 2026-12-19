// Package store is the only place that talks SQL. All queries are parameterised.
package store

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"gaus/api/internal/media"
	"gaus/api/internal/model"
)

type Env struct {
	SiteURL       string
	Mode          string // demo | public
	Indexable     bool
	PreviewSecret string
}

type Store struct {
	Pool    *pgxpool.Pool
	Env     Env
	Media   *media.Processor
	version atomic.Int64
}

func New(pool *pgxpool.Pool, env Env, proc *media.Processor) *Store {
	return &Store{Pool: pool, Env: env, Media: proc}
}

// Version changes on every content write; the HTTP cache keys on it.
func (s *Store) Version() int64 { return s.version.Load() }
func (s *Store) Touch()         { s.version.Add(1) }

var ErrNotFound = errors.New("not found")

// ErrConflict is a unique/trigger violation with a Russian message.
type ErrConflict struct{ Msg string }

func (e ErrConflict) Error() string { return e.Msg }

// MapErr converts pg unique violations to ErrConflict.
func MapErr(err error) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch pe.Code {
		case "23505":
			switch {
			case pe.Message == "slug_reserved":
				return ErrConflict{"Этот адрес зарезервирован"}
			case pe.Message == "slug_taken":
				return ErrConflict{"Такой адрес уже занят моделью или категорией"}
			default:
				return ErrConflict{"Запись с такими данными уже существует"}
			}
		case "23503":
			return ErrConflict{"Связанная запись не найдена или используется"}
		case "23514":
			return ErrConflict{"Значение не прошло проверку базы данных"}
		}
	}
	return err
}

func (s *Store) HidesDemo() bool { return s.Env.Mode == "public" }

func nz[T any](x []T) []T {
	if x == nil {
		return []T{}
	}
	return x
}

func strp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

type q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func priceOf(som *int64, kind string) *model.Price {
	if som == nil {
		return nil
	}
	return &model.Price{Kind: kind, AmountSom: *som}
}
