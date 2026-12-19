package store

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"

	"gaus/api/internal/media"
	"gaus/api/internal/model"
)

type mediaRow struct {
	ID       string
	Width    int
	Height   int
	Color    *string
	Frame    *model.Frame
	Alt      string
	Variants []model.MediaVariant
	Src      string
	IsDemo   bool
}

func (m mediaRow) toModel() *model.Media {
	return &model.Media{ID: m.ID, Alt: m.Alt, Width: m.Width, Height: m.Height, Color: m.Color, Src: m.Src,
		Variants: nz(m.Variants), Frame: m.Frame, IsDemo: m.IsDemo}
}

const mediaCols = `id::text, width, height, color, frame, alt, variants, src, is_demo`

func scanMedia(r pgx.Row) (mediaRow, error) {
	var m mediaRow
	err := r.Scan(&m.ID, &m.Width, &m.Height, &m.Color, &m.Frame, &m.Alt, &m.Variants, &m.Src, &m.IsDemo)
	return m, err
}

// mediaMap loads media by id (ids may contain empty/duplicates).
func mediaMap(ctx context.Context, db q, ids []string) (map[string]*model.Media, error) {
	out := map[string]*model.Media{}
	var clean []string
	seen := map[string]bool{}
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 {
		return out, nil
	}
	rows, err := db.Query(ctx, `SELECT `+mediaCols+` FROM media WHERE id = ANY($1::uuid[])`, clean)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMedia(rows)
		if err != nil {
			return nil, err
		}
		out[m.ID] = m.toModel()
	}
	return out, rows.Err()
}

// SaveUpload runs the pipeline and upserts the media row (same bytes → same row).
func (s *Store) SaveUpload(ctx context.Context, data []byte, alt string, isDemo bool, seedKey string, frame *model.Frame) (*model.Media, *media.Result, error) {
	res, err := s.Media.Process(data)
	if err != nil {
		return nil, nil, err
	}
	vj, _ := json.Marshal(res.Variants)
	var fj []byte
	if frame != nil {
		fj, _ = json.Marshal(frame)
	}
	var id string
	err = s.Pool.QueryRow(ctx, `
INSERT INTO media (seed_key, sha256, dir, width, height, color, frame, alt, variants, src, original, is_demo)
VALUES (NULLIF($1,''), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (sha256) DO UPDATE SET
    seed_key = COALESCE(NULLIF($1,''), media.seed_key),
    alt = CASE WHEN $8 <> '' THEN $8 ELSE media.alt END,
    frame = COALESCE($7, media.frame),
    variants = $9, src = $10, width = $4, height = $5, color = $6, updated_at = now()
RETURNING id::text`,
		seedKey, res.SHA, res.Dir, res.Width, res.Height, res.Color, fj, alt, vj, res.Src, res.Original, isDemo).Scan(&id)
	if err != nil {
		return nil, res, err
	}
	s.Touch()
	m, err := s.GetMedia(ctx, id)
	return m, res, err
}

func (s *Store) GetMedia(ctx context.Context, id string) (*model.Media, error) {
	m, err := scanMedia(s.Pool.QueryRow(ctx, `SELECT `+mediaCols+` FROM media WHERE id::text = $1`, id))
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return m.toModel(), nil
}

func (s *Store) MediaBySeedKey(ctx context.Context, key string) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT id::text FROM media WHERE seed_key=$1`, key).Scan(&id)
	if err == pgx.ErrNoRows {
		return "", ErrNotFound
	}
	return id, err
}

type MediaItem struct {
	model.Media
	CreatedAt string
	Used      int
}

// ListMedia for the media library (newest first).
func (s *Store) ListMedia(ctx context.Context, limit, offset int) ([]MediaItem, int, error) {
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM media`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.Pool.Query(ctx, `
SELECT `+strings.ReplaceAll(mediaCols, "id::text", "m.id::text")+`, to_char(m.created_at,'DD.MM.YYYY HH24:MI'),
  (SELECT count(*) FROM product_media pm WHERE pm.media_id=m.id) + (SELECT count(*) FROM project_media pj WHERE pj.media_id=m.id)
  + (SELECT count(*) FROM products p WHERE p.cover_media=m.id OR p.cover_interior_media=m.id)
  + (SELECT count(*) FROM finishes f WHERE f.media_id=m.id) + (SELECT count(*) FROM hardware h WHERE h.media_id=m.id)
  + (SELECT count(*) FROM categories c WHERE c.cover_media=m.id) + (SELECT count(*) FROM services sv WHERE sv.cover_media=m.id)
  + (SELECT count(*) FROM projects pr WHERE pr.cover_media=m.id) + (SELECT count(*) FROM articles a WHERE a.cover_media=m.id)
FROM media m ORDER BY m.created_at DESC, m.id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []MediaItem
	for rows.Next() {
		var m mediaRow
		var it MediaItem
		if err := rows.Scan(&m.ID, &m.Width, &m.Height, &m.Color, &m.Frame, &m.Alt, &m.Variants, &m.Src, &m.IsDemo, &it.CreatedAt, &it.Used); err != nil {
			return nil, 0, err
		}
		it.Media = *m.toModel()
		out = append(out, it)
	}
	return out, total, rows.Err()
}

// MediaOption is a lightweight entry for <select> lists.
type MediaOption struct{ ID, Label, Src string }

func (s *Store) MediaOptions(ctx context.Context) ([]MediaOption, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id::text, alt, src FROM media ORDER BY created_at DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MediaOption
	for rows.Next() {
		var o MediaOption
		var alt string
		if err := rows.Scan(&o.ID, &alt, &o.Src); err != nil {
			return nil, err
		}
		r := []rune(alt)
		if len(r) > 60 {
			alt = string(r[:60]) + "…"
		}
		if alt == "" {
			alt = "без описания"
		}
		o.Label = fmt.Sprintf("%s — %s", alt, o.ID[:8])
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) UpdateMediaMeta(ctx context.Context, id, alt string, frame *model.Frame) error {
	var fj []byte
	if frame != nil {
		fj, _ = json.Marshal(frame)
	}
	ct, err := s.Pool.Exec(ctx, `UPDATE media SET alt=$2, frame=$3, updated_at=now() WHERE id::text=$1`, id, alt, fj)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	s.Touch()
	return nil
}

// DeleteMedia removes the row and its files; refuses when still referenced as a cover etc. (FK sets null; we
// refuse explicitly to avoid silently emptying pages).
func (s *Store) DeleteMedia(ctx context.Context, id string) error {
	var used int
	items, _, err := s.ListMedia(ctx, 100000, 0)
	if err != nil {
		return err
	}
	for _, it := range items {
		if it.ID == id {
			used = it.Used
		}
	}
	if used > 0 {
		return ErrConflict{"Файл используется на сайте — сначала уберите его оттуда"}
	}
	var dir, orig string
	if err := s.Pool.QueryRow(ctx, `DELETE FROM media WHERE id::text=$1 RETURNING dir, original`, id).Scan(&dir, &orig); err != nil {
		if err == pgx.ErrNoRows {
			return ErrNotFound
		}
		return err
	}
	if dir != "" && !strings.ContainsAny(dir, "/.\\") {
		os.RemoveAll(filepath.Join(s.Media.Dir, dir))
	}
	if strings.HasPrefix(orig, "_orig/") {
		os.Remove(filepath.Join(s.Media.Dir, orig))
	}
	s.Touch()
	return nil
}

// MediaByIDs resolves media for admin forms.
func (s *Store) MediaByIDs(ctx context.Context, ids []string) (map[string]*model.Media, error) {
	return mediaMap(ctx, s.Pool, ids)
}

// FacetDefinitions for admin checkboxes.
func (s *Store) FacetDefinitions(ctx context.Context) ([]model.FacetDefinition, error) {
	return s.facets(ctx)
}
