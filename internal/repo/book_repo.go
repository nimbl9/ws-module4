package repo

import (
	"context"
	"database/sql"

	"libapi/internal/model"
)

type BookRepo struct {
	q sqlConn
}

func NewBookRepo(db *sql.DB) *BookRepo {
	return &BookRepo{q: db}
}

func scanBook(row interface{ Scan(dest ...any) error }) (*model.Book, error) {
	var b model.Book
	if err := row.Scan(&b.ID, &b.Title, &b.Author, &b.Year, &b.Genre, &b.TotalCopies, &b.AvailableCopies); err != nil {
		return nil, wrapErr(err)
	}
	return &b, nil
}

func (r *BookRepo) All(ctx context.Context) ([]model.Book, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	rows, err := r.q.QueryContext(c, `
		SELECT id, title, author, year, genre, total_copies, available_copies
		FROM books
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()

	out := make([]model.Book, 0)
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, wrapErr(rows.Err())
}

func (r *BookRepo) ByID(ctx context.Context, id int) (*model.Book, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanBook(r.q.QueryRowContext(c, `
		SELECT id, title, author, year, genre, total_copies, available_copies
		FROM books
		WHERE id = $1
	`, id))
}

func (r *BookRepo) LockByID(ctx context.Context, id int) (*model.Book, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanBook(r.q.QueryRowContext(c, `
		SELECT id, title, author, year, genre, total_copies, available_copies
		FROM books
		WHERE id = $1
		FOR UPDATE
	`, id))
}

func (r *BookRepo) Insert(ctx context.Context, b model.Book) (*model.Book, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanBook(r.q.QueryRowContext(c, `
		INSERT INTO books (title, author, year, genre, total_copies, available_copies)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, title, author, year, genre, total_copies, available_copies
	`, b.Title, b.Author, b.Year, b.Genre, b.TotalCopies, b.AvailableCopies))
}

func (r *BookRepo) Update(ctx context.Context, b model.Book) (*model.Book, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanBook(r.q.QueryRowContext(c, `
		UPDATE books
		SET title = $2, author = $3, year = $4, genre = $5, total_copies = $6, available_copies = $7
		WHERE id = $1
		RETURNING id, title, author, year, genre, total_copies, available_copies
	`, b.ID, b.Title, b.Author, b.Year, b.Genre, b.TotalCopies, b.AvailableCopies))
}

func (r *BookRepo) AdjustCopies(ctx context.Context, id, delta int) error {
	c, cancel := withLimit(ctx)
	defer cancel()

	res, err := r.q.ExecContext(c, `
		UPDATE books
		SET available_copies = available_copies + $2
		WHERE id = $1
	`, id, delta)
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

func (r *BookRepo) Delete(ctx context.Context, id int) error {
	c, cancel := withLimit(ctx)
	defer cancel()

	res, err := r.q.ExecContext(c, `DELETE FROM books WHERE id = $1`, id)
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

func (r *BookRepo) Search(ctx context.Context, f model.BookFilter) ([]model.Book, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	rows, err := r.q.QueryContext(c, `
		SELECT id, title, author, year, genre, total_copies, available_copies
		FROM books
		WHERE ($1 = '' OR STRPOS(LOWER(title), LOWER($1)) > 0)
		  AND ($2 = '' OR STRPOS(LOWER(author), LOWER($2)) > 0)
		  AND ($3 = '' OR STRPOS(LOWER(genre), LOWER($3)) > 0)
		  AND ($4 = 0 OR year = $4)
		ORDER BY id ASC
	`, f.Title, f.Author, f.Genre, f.Year)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()

	out := make([]model.Book, 0)
	for rows.Next() {
		b, err := scanBook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *b)
	}
	return out, wrapErr(rows.Err())
}
