package repository

import (
	"context"
	"errors"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrPackageNotFound = errors.New("package not found")
	ErrPackageConflict = errors.New("package conflicts with existing data")
	ErrPackageInvalid  = errors.New("package data or tryout reference is invalid")
)

type Packages struct {
	pool *pgxpool.Pool
}

func NewPackages(pool *pgxpool.Pool) *Packages {
	return &Packages{pool: pool}
}

func (r *Packages) CountPublic(ctx context.Context) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM packages WHERE status = 'active'`).Scan(&total)
	return total, err
}

func (r *Packages) ListPublic(ctx context.Context, limit, offset int64) ([]entity.PackageWithTryouts, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.slug, p.name, p.description, p.price, p.original_price,
		       p.duration_days, p.cover_image_url, p.status, p.created_at, p.updated_at,
		       count(t.id)::integer
		FROM packages p
		LEFT JOIN package_tryouts pt ON pt.package_id = p.id
		LEFT JOIN tryouts t ON t.id = pt.tryout_id AND t.status = 'published'
		WHERE p.status = 'active'
		GROUP BY p.id
		ORDER BY p.name ASC, p.id ASC
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.PackageWithTryouts, 0)
	for rows.Next() {
		var item entity.PackageWithTryouts
		if err := scanPackageWithCount(rows, &item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Packages) GetPublicBySlug(ctx context.Context, slug string) (entity.PackageWithTryouts, error) {
	var item entity.PackageWithTryouts
	err := scanPackageWithCount(r.pool.QueryRow(ctx, `
		SELECT p.id, p.slug, p.name, p.description, p.price, p.original_price,
		       p.duration_days, p.cover_image_url, p.status, p.created_at, p.updated_at,
		       count(t.id)::integer
		FROM packages p
		LEFT JOIN package_tryouts pt ON pt.package_id = p.id
		LEFT JOIN tryouts t ON t.id = pt.tryout_id AND t.status = 'published'
		WHERE p.slug = $1 AND p.status = 'active'
		GROUP BY p.id`, slug), &item)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.PackageWithTryouts{}, ErrPackageNotFound
	}
	if err != nil {
		return entity.PackageWithTryouts{}, err
	}
	item.Tryouts, err = r.listTryouts(ctx, item.ID, true)
	return item, err
}

func (r *Packages) CountAdmin(ctx context.Context, status string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM packages WHERE ($1 = '' OR status = $1)`, status).Scan(&total)
	return total, err
}

func (r *Packages) ListAdmin(ctx context.Context, status string, limit, offset int64) ([]entity.Package, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name, description, price, original_price, duration_days,
		       cover_image_url, status, created_at, updated_at
		FROM packages
		WHERE ($1 = '' OR status = $1)
		ORDER BY name ASC, id ASC
		LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.Package, 0)
	for rows.Next() {
		item, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Packages) GetAdminByID(ctx context.Context, id int64) (entity.PackageWithTryouts, error) {
	item, err := scanPackage(r.pool.QueryRow(ctx, `
		SELECT id, slug, name, description, price, original_price, duration_days,
		       cover_image_url, status, created_at, updated_at
		FROM packages WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.PackageWithTryouts{}, ErrPackageNotFound
	}
	if err != nil {
		return entity.PackageWithTryouts{}, err
	}
	tryouts, err := r.listTryouts(ctx, item.ID, false)
	return entity.PackageWithTryouts{Package: item, Tryouts: tryouts}, err
}

func (r *Packages) Create(ctx context.Context, input entity.Package) (entity.Package, error) {
	item, err := scanPackage(r.pool.QueryRow(ctx, `
		INSERT INTO packages (slug, name, description, price, original_price, duration_days, cover_image_url, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, slug, name, description, price, original_price, duration_days,
		          cover_image_url, status, created_at, updated_at`,
		input.Slug, input.Name, input.Description, input.Price, input.OriginalPrice,
		input.DurationDays, input.CoverImageURL, input.Status))
	return item, classifyPackageWriteError(err)
}

func (r *Packages) Update(ctx context.Context, id int64, update entity.PackageUpdate) (entity.Package, error) {
	item, err := scanPackage(r.pool.QueryRow(ctx, `
		UPDATE packages
		SET slug = COALESCE($2, slug),
		    name = COALESCE($3, name),
		    description = CASE WHEN $4 THEN $5::text ELSE description END,
		    price = COALESCE($6, price),
		    original_price = CASE WHEN $7 THEN $8::integer ELSE original_price END,
		    duration_days = COALESCE($9, duration_days),
		    cover_image_url = CASE WHEN $10 THEN $11::text ELSE cover_image_url END,
		    status = COALESCE($12, status),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, slug, name, description, price, original_price, duration_days,
		          cover_image_url, status, created_at, updated_at`,
		id, update.Slug, update.Name, update.DescriptionSet, update.Description,
		update.Price, update.OriginalPriceSet, update.OriginalPrice, update.DurationDays,
		update.CoverImageURLSet, update.CoverImageURL, update.Status))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Package{}, ErrPackageNotFound
	}
	return item, classifyPackageWriteError(err)
}

func (r *Packages) Delete(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM packages WHERE id = $1`, id)
	if err != nil {
		return classifyPackageWriteError(err)
	}
	if result.RowsAffected() == 0 {
		return ErrPackageNotFound
	}
	return nil
}

func (r *Packages) ReplaceTryouts(ctx context.Context, packageID int64, tryoutIDs []int64) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM packages WHERE id = $1 FOR UPDATE)`, packageID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrPackageNotFound
	}
	var found int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM tryouts WHERE id = ANY($1::bigint[])`, tryoutIDs).Scan(&found); err != nil {
		return err
	}
	if found != len(tryoutIDs) {
		return ErrPackageInvalid
	}
	if _, err := tx.Exec(ctx, `DELETE FROM package_tryouts WHERE package_id = $1`, packageID); err != nil {
		return classifyPackageWriteError(err)
	}
	for _, tryoutID := range tryoutIDs {
		if _, err := tx.Exec(ctx, `INSERT INTO package_tryouts (package_id, tryout_id) VALUES ($1, $2)`, packageID, tryoutID); err != nil {
			return classifyPackageWriteError(err)
		}
	}
	return tx.Commit(ctx)
}

type packageRowScanner interface {
	Scan(...any) error
}

func scanPackage(row packageRowScanner) (entity.Package, error) {
	var item entity.Package
	var status string
	err := row.Scan(&item.ID, &item.Slug, &item.Name, &item.Description, &item.Price,
		&item.OriginalPrice, &item.DurationDays, &item.CoverImageURL, &status,
		&item.CreatedAt, &item.UpdatedAt)
	item.Status = status
	return item, err
}

func scanPackageWithCount(row packageRowScanner, item *entity.PackageWithTryouts) error {
	var status string
	err := row.Scan(&item.ID, &item.Slug, &item.Name, &item.Description, &item.Price,
		&item.OriginalPrice, &item.DurationDays, &item.CoverImageURL, &status,
		&item.CreatedAt, &item.UpdatedAt, &item.TryoutCount)
	item.Status = status
	return err
}

func (r *Packages) listTryouts(ctx context.Context, packageID int64, publishedOnly bool) ([]entity.PackageTryout, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT t.id, t.slug, t.title, t.is_free
		FROM package_tryouts pt
		JOIN tryouts t ON t.id = pt.tryout_id
	WHERE pt.package_id = $1 AND (NOT $2 OR t.status = 'published')
		ORDER BY t.title ASC, t.id ASC`, packageID, publishedOnly)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]entity.PackageTryout, 0)
	for rows.Next() {
		var item entity.PackageTryout
		if err := rows.Scan(&item.ID, &item.Slug, &item.Title, &item.IsFree); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func classifyPackageWriteError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrPackageConflict
		case "23503", "23001":
			return ErrPackageConflict
		case "23514":
			return ErrPackageInvalid
		}
	}
	return err
}

var _ interface {
	CountPublic(context.Context) (int, error)
	ListPublic(context.Context, int64, int64) ([]entity.PackageWithTryouts, error)
	GetPublicBySlug(context.Context, string) (entity.PackageWithTryouts, error)
	CountAdmin(context.Context, string) (int, error)
	ListAdmin(context.Context, string, int64, int64) ([]entity.Package, error)
	GetAdminByID(context.Context, int64) (entity.PackageWithTryouts, error)
	Create(context.Context, entity.Package) (entity.Package, error)
	Update(context.Context, int64, entity.PackageUpdate) (entity.Package, error)
	Delete(context.Context, int64) error
	ReplaceTryouts(context.Context, int64, []int64) error
} = (*Packages)(nil)
