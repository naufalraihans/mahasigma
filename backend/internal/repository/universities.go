package repository

import (
	"context"
	"errors"
	"fmt"
	"math"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrUniversityNotFound      = errors.New("university or major not found")
	ErrUniversityConflict      = errors.New("university slug conflicts with existing data")
	ErrUniversityInvalidRecord = errors.New("university data cannot be represented by the API")
)

type Universities struct {
	pool *pgxpool.Pool
}

func NewUniversities(pool *pgxpool.Pool) *Universities {
	return &Universities{pool: pool}
}

func (r *Universities) CountPublic(ctx context.Context, query, province string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM universities
		WHERE ($1 = '' OR strpos(lower(name), lower($1)) > 0 OR strpos(lower(COALESCE(short_name, '')), lower($1)) > 0)
		  AND ($2 = '' OR lower(COALESCE(province, '')) = lower($2))`, query, province).Scan(&total)
	return total, err
}

func (r *Universities) ListPublic(ctx context.Context, query, province string, limit, offset int64) ([]entity.University, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name, short_name, city, province, logo_url, website_url, description, created_at, updated_at
		FROM universities
		WHERE ($1 = '' OR strpos(lower(name), lower($1)) > 0 OR strpos(lower(COALESCE(short_name, '')), lower($1)) > 0)
		  AND ($2 = '' OR lower(COALESCE(province, '')) = lower($2))
		ORDER BY name ASC, id ASC
		LIMIT $3 OFFSET $4`, query, province, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectUniversityRows(rows, scanUniversity)
}

func (r *Universities) CountAdmin(ctx context.Context, query string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT count(*)
		FROM universities
		WHERE ($1 = '' OR strpos(lower(name), lower($1)) > 0 OR strpos(lower(COALESCE(short_name, '')), lower($1)) > 0)`, query).Scan(&total)
	return total, err
}

func (r *Universities) ListAdmin(ctx context.Context, query string, limit, offset int64) ([]entity.University, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, slug, name, short_name, city, province, logo_url, website_url, description, created_at, updated_at
		FROM universities
		WHERE ($1 = '' OR strpos(lower(name), lower($1)) > 0 OR strpos(lower(COALESCE(short_name, '')), lower($1)) > 0)
		ORDER BY name ASC, id ASC
		LIMIT $2 OFFSET $3`, query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectUniversityRows(rows, scanUniversity)
}

func (r *Universities) GetPublicBySlug(ctx context.Context, slug string) (entity.University, []entity.Major, error) {
	university, err := scanUniversity(r.pool.QueryRow(ctx, `
		SELECT id, slug, name, short_name, city, province, logo_url, website_url, description, created_at, updated_at
		FROM universities WHERE slug = $1`, slug))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.University{}, nil, ErrUniversityNotFound
	}
	if err != nil {
		return entity.University{}, nil, err
	}
	majors, err := r.listMajors(ctx, university.ID)
	return university, majors, err
}

func (r *Universities) GetAdminByID(ctx context.Context, id int64) (entity.University, []entity.Major, error) {
	university, err := scanUniversity(r.pool.QueryRow(ctx, `
		SELECT id, slug, name, short_name, city, province, logo_url, website_url, description, created_at, updated_at
		FROM universities WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.University{}, nil, ErrUniversityNotFound
	}
	if err != nil {
		return entity.University{}, nil, err
	}
	majors, err := r.listMajors(ctx, university.ID)
	return university, majors, err
}

func (r *Universities) Create(ctx context.Context, input entity.University) (entity.University, error) {
	university, err := scanUniversity(r.pool.QueryRow(ctx, `
		INSERT INTO universities (slug, name, short_name, city, province, logo_url, website_url, description)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, slug, name, short_name, city, province, logo_url, website_url, description, created_at, updated_at`,
		input.Slug, input.Name, input.ShortName, input.City, input.Province, input.LogoURL, input.WebsiteURL, input.Description))
	return university, classifyUniversityWriteError(err, false)
}

func (r *Universities) Update(ctx context.Context, id int64, update entity.UniversityUpdate) (entity.University, error) {
	university, err := scanUniversity(r.pool.QueryRow(ctx, `
		UPDATE universities
		SET slug = COALESCE($2, slug),
		    name = COALESCE($3, name),
		    short_name = CASE WHEN $4 THEN $5::text ELSE short_name END,
		    city = CASE WHEN $6 THEN $7::text ELSE city END,
		    province = CASE WHEN $8 THEN $9::text ELSE province END,
		    logo_url = CASE WHEN $10 THEN $11::text ELSE logo_url END,
		    website_url = CASE WHEN $12 THEN $13::text ELSE website_url END,
		    description = CASE WHEN $14 THEN $15::text ELSE description END,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, slug, name, short_name, city, province, logo_url, website_url, description, created_at, updated_at`,
		id, update.Slug, update.Name,
		update.ShortNameSet, update.ShortName,
		update.CitySet, update.City,
		update.ProvinceSet, update.Province,
		update.LogoURLSet, update.LogoURL,
		update.WebsiteURLSet, update.WebsiteURL,
		update.DescriptionSet, update.Description))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.University{}, ErrUniversityNotFound
	}
	return university, classifyUniversityWriteError(err, false)
}

func (r *Universities) Delete(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM universities WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrUniversityNotFound
	}
	return nil
}

func (r *Universities) CreateMajor(ctx context.Context, universityID int64, input entity.Major) (entity.Major, error) {
	major, err := scanMajor(r.pool.QueryRow(ctx, `
		INSERT INTO majors (university_id, name, degree, description, passing_grade)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, university_id, name, degree, description, passing_grade, created_at, updated_at`,
		universityID, input.Name, input.Degree, input.Description, input.PassingGrade))
	return major, classifyUniversityWriteError(err, true)
}

func (r *Universities) UpdateMajor(ctx context.Context, id int64, update entity.MajorUpdate) (entity.Major, error) {
	major, err := scanMajor(r.pool.QueryRow(ctx, `
		UPDATE majors
		SET name = COALESCE($2, name),
		    degree = COALESCE($3, degree),
		    description = CASE WHEN $4 THEN $5::text ELSE description END,
		    passing_grade = CASE WHEN $6 THEN $7::numeric ELSE passing_grade END,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, university_id, name, degree, description, passing_grade, created_at, updated_at`,
		id, update.Name, update.Degree, update.DescriptionSet, update.Description,
		update.PassingGradeSet, update.PassingGrade))
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Major{}, ErrUniversityNotFound
	}
	return major, classifyUniversityWriteError(err, false)
}

func (r *Universities) DeleteMajor(ctx context.Context, id int64) error {
	result, err := r.pool.Exec(ctx, `DELETE FROM majors WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrUniversityNotFound
	}
	return nil
}

func (r *Universities) listMajors(ctx context.Context, universityID int64) ([]entity.Major, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, university_id, name, degree, description, passing_grade, created_at, updated_at
		FROM majors WHERE university_id = $1
		ORDER BY name ASC, id ASC`, universityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return collectUniversityRows(rows, scanMajor)
}

type universityRowScanner interface {
	Scan(...any) error
}

func collectUniversityRows[T any](rows pgx.Rows, scan func(universityRowScanner) (T, error)) ([]T, error) {
	values := make([]T, 0)
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func scanUniversity(row universityRowScanner) (entity.University, error) {
	var university entity.University
	err := row.Scan(&university.ID, &university.Slug, &university.Name, &university.ShortName,
		&university.City, &university.Province, &university.LogoURL, &university.WebsiteURL,
		&university.Description, &university.CreatedAt, &university.UpdatedAt)
	return university, err
}

func scanMajor(row universityRowScanner) (entity.Major, error) {
	var major entity.Major
	var degree *string
	err := row.Scan(&major.ID, &major.UniversityID, &major.Name, &degree, &major.Description,
		&major.PassingGrade, &major.CreatedAt, &major.UpdatedAt)
	if err != nil {
		return entity.Major{}, err
	}
	if degree == nil {
		return entity.Major{}, ErrUniversityInvalidRecord
	}
	major.Degree = *degree
	if major.PassingGrade != nil && (math.IsInf(float64(float32(*major.PassingGrade)), 0) || math.IsNaN(float64(float32(*major.PassingGrade)))) {
		return entity.Major{}, fmt.Errorf("%w: passing_grade out of API range", ErrUniversityInvalidRecord)
	}
	return major, nil
}

func classifyUniversityWriteError(err error, foreignKeyMeansNotFound bool) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrUniversityConflict
		case "23503":
			if foreignKeyMeansNotFound {
				return ErrUniversityNotFound
			}
		}
	}
	return err
}
