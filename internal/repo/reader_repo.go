package repo

import (
	"context"
	"database/sql"

	"libapi/internal/model"
)

type ReaderRepo struct {
	q sqlConn
}

func NewReaderRepo(db *sql.DB) *ReaderRepo {
	return &ReaderRepo{q: db}
}

func scanReader(row interface{ Scan(dest ...any) error }) (*model.Reader, error) {
	var rd model.Reader
	if err := row.Scan(&rd.ID, &rd.FirstName, &rd.LastName, &rd.Email, &rd.Age, &rd.IsActive); err != nil {
		return nil, wrapErr(err)
	}
	return &rd, nil
}

func (r *ReaderRepo) All(ctx context.Context, name string) ([]model.Reader, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	rows, err := r.q.QueryContext(c, `
		SELECT id, first_name, last_name, email, age, is_active
		FROM readers
		WHERE ($1 = '' OR STRPOS(LOWER(first_name || ' ' || last_name), LOWER($1)) > 0)
		ORDER BY id ASC
	`, name)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()

	out := make([]model.Reader, 0)
	for rows.Next() {
		rd, err := scanReader(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *rd)
	}
	return out, wrapErr(rows.Err())
}

func (r *ReaderRepo) ByID(ctx context.Context, id int) (*model.Reader, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanReader(r.q.QueryRowContext(c, `
		SELECT id, first_name, last_name, email, age, is_active
		FROM readers
		WHERE id = $1
	`, id))
}

func (r *ReaderRepo) LockByID(ctx context.Context, id int) (*model.Reader, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanReader(r.q.QueryRowContext(c, `
		SELECT id, first_name, last_name, email, age, is_active
		FROM readers
		WHERE id = $1
		FOR UPDATE
	`, id))
}

func (r *ReaderRepo) EmailTaken(ctx context.Context, email string, skipID int) (bool, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	var exists bool
	err := r.q.QueryRowContext(c, `
		SELECT EXISTS (
			SELECT 1 FROM readers
			WHERE LOWER(email) = LOWER($1) AND id <> $2
		)
	`, email, skipID).Scan(&exists)
	if err != nil {
		return false, wrapErr(err)
	}
	return exists, nil
}

func (r *ReaderRepo) Insert(ctx context.Context, rd model.Reader) (*model.Reader, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanReader(r.q.QueryRowContext(c, `
		INSERT INTO readers (first_name, last_name, email, age, is_active)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, first_name, last_name, email, age, is_active
	`, rd.FirstName, rd.LastName, rd.Email, rd.Age, rd.IsActive))
}

func (r *ReaderRepo) Update(ctx context.Context, rd model.Reader) (*model.Reader, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanReader(r.q.QueryRowContext(c, `
		UPDATE readers
		SET first_name = $2, last_name = $3, email = $4, age = $5, is_active = $6
		WHERE id = $1
		RETURNING id, first_name, last_name, email, age, is_active
	`, rd.ID, rd.FirstName, rd.LastName, rd.Email, rd.Age, rd.IsActive))
}

func (r *ReaderRepo) Delete(ctx context.Context, id int) error {
	c, cancel := withLimit(ctx)
	defer cancel()

	res, err := r.q.ExecContext(c, `DELETE FROM readers WHERE id = $1`, id)
	if err != nil {
		return wrapErr(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return wrapErr(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
