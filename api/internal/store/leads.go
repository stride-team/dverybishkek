package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"gaus/api/internal/model"
)

// LeadRecord is a validated, normalised lead ready to be stored.
type LeadRecord struct {
	Key                         string
	Kind                        string
	ObjectType                  *string
	WidthMm, HeightMm           *int
	SizeUnknown                 bool
	ProductSlug                 *string
	ExteriorFinish, InteriorFin *string
	ProjectSlug                 *string
	Name                        *string
	Phone                       string
	Comment                     *string
	PagePath                    string
}

// VariantCheck verifies product + finishes. It returns field→message problems.
func (s *Store) VariantCheck(ctx context.Context, product, ext, intr *string) (map[string]string, error) {
	bad := map[string]string{}
	if product == nil {
		if ext != nil || intr != nil {
			bad["productSlug"] = "Для выбора отделки укажите модель"
		}
		return bad, nil
	}
	var pid int64
	err := s.Pool.QueryRow(ctx, `SELECT id FROM products WHERE slug=$1 AND status IN ('published','archived') AND ($2 = false OR NOT is_demo)`, *product, s.HidesDemo()).Scan(&pid)
	if err == pgx.ErrNoRows {
		bad["productSlug"] = "Такой модели нет"
		return bad, nil
	}
	if err != nil {
		return nil, err
	}
	switch {
	case ext != nil && intr != nil:
		var ok bool
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM variants WHERE product_id=$1 AND exterior_fid=$2 AND interior_fid=$3)`, pid, *ext, *intr).Scan(&ok); err != nil {
			return nil, err
		}
		if !ok {
			bad["interiorFinishId"] = "Такое сочетание отделок для этой модели недоступно"
		}
	case ext != nil:
		var ok bool
		_ = s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM finishes WHERE product_id=$1 AND fid=$2 AND side='exterior')`, pid, *ext).Scan(&ok)
		if !ok {
			bad["exteriorFinishId"] = "Такой отделки у модели нет"
		}
	case intr != nil:
		var ok bool
		_ = s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM finishes WHERE product_id=$1 AND fid=$2 AND side='interior')`, pid, *intr).Scan(&ok)
		if !ok {
			bad["interiorFinishId"] = "Такой отделки у модели нет"
		}
	}
	return bad, nil
}

func (s *Store) ProjectExists(ctx context.Context, slug string) (bool, error) {
	var ok bool
	err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM projects WHERE slug=$1 AND status='published' AND ($2 = false OR NOT is_demo))`, slug, s.HidesDemo()).Scan(&ok)
	return ok, err
}

// CreateLead stores a lead; a repeated idempotency key returns the existing id with duplicate=true.
func (s *Store) CreateLead(ctx context.Context, l LeadRecord) (id string, duplicate bool, err error) {
	err = s.Pool.QueryRow(ctx, `
INSERT INTO leads (idempotency_key, kind, object_type, width_mm, height_mm, size_unknown, product_slug, exterior_finish_id,
  interior_finish_id, project_slug, name, phone, comment, page_path, is_demo)
VALUES ($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
ON CONFLICT (idempotency_key) DO NOTHING RETURNING id::text`,
		l.Key, l.Kind, l.ObjectType, l.WidthMm, l.HeightMm, l.SizeUnknown, l.ProductSlug, l.ExteriorFinish, l.InteriorFin,
		l.ProjectSlug, l.Name, l.Phone, l.Comment, l.PagePath, s.Env.Mode == "demo").Scan(&id)
	if err == pgx.ErrNoRows {
		err = s.Pool.QueryRow(ctx, `SELECT id::text FROM leads WHERE idempotency_key=$1::uuid`, l.Key).Scan(&id)
		return id, true, err
	}
	return id, false, err
}

func (s *Store) RecordEvent(ctx context.Context, typ string, product *string) error {
	p := ""
	if product != nil {
		p = *product
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO events (day, type, product_slug, count) VALUES (current_date, $1, $2, 1)
ON CONFLICT (day, type, product_slug) DO UPDATE SET count = events.count + 1`, typ, p)
	return err
}

// ---- admin side

type LeadRow struct {
	ID, Kind, Status, Phone, PagePath      string
	Name, Comment, ProductSlug, ObjectType *string
	ExteriorFinish, InteriorFinish         *string
	ProjectSlug, AdminNote                 *string
	WidthMm, HeightMm                      *int
	SizeUnknown, IsDemo                    bool
	CreatedAt                              time.Time
}

const leadCols = `id::text, kind, status, phone, page_path, name, comment, product_slug, object_type, exterior_finish_id, interior_finish_id, project_slug, admin_note, width_mm, height_mm, size_unknown, is_demo, created_at`

func scanLead(r pgx.Row) (LeadRow, error) {
	var l LeadRow
	err := r.Scan(&l.ID, &l.Kind, &l.Status, &l.Phone, &l.PagePath, &l.Name, &l.Comment, &l.ProductSlug, &l.ObjectType,
		&l.ExteriorFinish, &l.InteriorFinish, &l.ProjectSlug, &l.AdminNote, &l.WidthMm, &l.HeightMm, &l.SizeUnknown, &l.IsDemo, &l.CreatedAt)
	return l, err
}

func (s *Store) ListLeads(ctx context.Context, status string, limit, offset int) ([]LeadRow, int, error) {
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM leads WHERE ($1='' OR status=$1)`, status).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+leadCols+` FROM leads WHERE ($1='' OR status=$1) ORDER BY created_at DESC LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []LeadRow
	for rows.Next() {
		l, err := scanLead(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

func (s *Store) GetLead(ctx context.Context, id string) (*LeadRow, error) {
	l, err := scanLead(s.Pool.QueryRow(ctx, `SELECT `+leadCols+` FROM leads WHERE id::text=$1`, id))
	if err == pgx.ErrNoRows {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (s *Store) UpdateLead(ctx context.Context, id, status, note string) error {
	ct, err := s.Pool.Exec(ctx, `UPDATE leads SET status=$2, admin_note=NULLIF($3,''), updated_at=now() WHERE id::text=$1`, id, status, note)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) LeadCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.Pool.Query(ctx, `SELECT status, count(*) FROM leads GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var st string
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			return nil, err
		}
		out[st] = n
	}
	return out, rows.Err()
}

var _ = model.LeadInput{}
