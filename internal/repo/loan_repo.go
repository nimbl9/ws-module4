package repo

import (
	"context"
	"database/sql"
	"time"

	"libapi/internal/model"
)

type LoanRepo struct {
	q sqlConn
}

func NewLoanRepo(db *sql.DB) *LoanRepo {
	return &LoanRepo{q: db}
}

func scanLoan(row interface{ Scan(dest ...any) error }) (*model.Loan, error) {
	var l model.Loan
	var ret sql.NullTime
	if err := row.Scan(&l.ID, &l.BookID, &l.ReaderID, &l.BorrowedAt, &l.DueDate, &ret, &l.IsReturned); err != nil {
		return nil, wrapErr(err)
	}
	if ret.Valid {
		t := ret.Time
		l.ReturnedAt = &t
	}
	return &l, nil
}

func (r *LoanRepo) queryMany(ctx context.Context, query string, args ...any) ([]model.Loan, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	rows, err := r.q.QueryContext(c, query, args...)
	if err != nil {
		return nil, wrapErr(err)
	}
	defer rows.Close()

	out := make([]model.Loan, 0)
	for rows.Next() {
		l, err := scanLoan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, wrapErr(rows.Err())
}

func (r *LoanRepo) All(ctx context.Context) ([]model.Loan, error) {
	return r.queryMany(ctx, `
		SELECT id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned
		FROM loans
		ORDER BY id ASC
	`)
}

func (r *LoanRepo) Active(ctx context.Context) ([]model.Loan, error) {
	return r.queryMany(ctx, `
		SELECT id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned
		FROM loans
		WHERE is_returned = FALSE
		ORDER BY id ASC
	`)
}

func (r *LoanRepo) ByReader(ctx context.Context, readerID int) ([]model.Loan, error) {
	return r.queryMany(ctx, `
		SELECT id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned
		FROM loans
		WHERE reader_id = $1
		ORDER BY id ASC
	`, readerID)
}

func (r *LoanRepo) ByID(ctx context.Context, id int) (*model.Loan, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanLoan(r.q.QueryRowContext(c, `
		SELECT id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned
		FROM loans
		WHERE id = $1
	`, id))
}

func (r *LoanRepo) LockByID(ctx context.Context, id int) (*model.Loan, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanLoan(r.q.QueryRowContext(c, `
		SELECT id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned
		FROM loans
		WHERE id = $1
		FOR UPDATE
	`, id))
}

func (r *LoanRepo) CountActiveBook(ctx context.Context, bookID int) (int, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	var cnt int
	err := r.q.QueryRowContext(c, `
		SELECT COUNT(*) FROM loans
		WHERE book_id = $1 AND is_returned = FALSE
	`, bookID).Scan(&cnt)
	return cnt, wrapErr(err)
}

func (r *LoanRepo) CountActiveReader(ctx context.Context, readerID int) (int, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	var cnt int
	err := r.q.QueryRowContext(c, `
		SELECT COUNT(*) FROM loans
		WHERE reader_id = $1 AND is_returned = FALSE
	`, readerID).Scan(&cnt)
	return cnt, wrapErr(err)
}

func (r *LoanRepo) Insert(ctx context.Context, l model.Loan) (*model.Loan, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanLoan(r.q.QueryRowContext(c, `
		INSERT INTO loans (book_id, reader_id, borrowed_at, due_date, returned_at, is_returned)
		VALUES ($1, $2, $3, $4, NULL, FALSE)
		RETURNING id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned
	`, l.BookID, l.ReaderID, l.BorrowedAt, l.DueDate))
}

func (r *LoanRepo) MarkReturned(ctx context.Context, id int, when time.Time) (*model.Loan, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanLoan(r.q.QueryRowContext(c, `
		UPDATE loans
		SET is_returned = TRUE, returned_at = $2
		WHERE id = $1
		RETURNING id, book_id, reader_id, borrowed_at, due_date, returned_at, is_returned
	`, id, when))
}

func (r *LoanRepo) CollectStats(ctx context.Context) (RawStats, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	var st RawStats
	st.TopBooks = make([]model.TopBook, 0)

	err := r.q.QueryRowContext(c, `
		SELECT COUNT(*), COALESCE(SUM(total_copies), 0), COALESCE(SUM(available_copies), 0)
		FROM books
	`).Scan(&st.TotalBooks, &st.TotalCopies, &st.AvailableCopies)
	if err != nil {
		return st, wrapErr(err)
	}

	if err := r.q.QueryRowContext(c, `SELECT COUNT(*) FROM readers`).Scan(&st.ReadersCount); err != nil {
		return st, wrapErr(err)
	}

	err = r.q.QueryRowContext(c, `
		SELECT
			COUNT(*) FILTER (WHERE is_returned = FALSE),
			COUNT(*) FILTER (WHERE is_returned = FALSE AND due_date < NOW())
		FROM loans
	`).Scan(&st.ActiveLoans, &st.OverdueLoans)
	if err != nil {
		return st, wrapErr(err)
	}

	topRows, err := r.q.QueryContext(c, `
		SELECT l.book_id, b.title, COUNT(*) AS cnt
		FROM loans l
		JOIN books b ON b.id = l.book_id
		GROUP BY l.book_id, b.title
		ORDER BY cnt DESC, l.book_id ASC
		LIMIT 3
	`)
	if err != nil {
		return st, wrapErr(err)
	}
	defer topRows.Close()

	for topRows.Next() {
		var tb model.TopBook
		if err := topRows.Scan(&tb.BookID, &tb.Title, &tb.LoanCount); err != nil {
			return st, wrapErr(err)
		}
		st.TopBooks = append(st.TopBooks, tb)
	}
	if err := topRows.Err(); err != nil {
		return st, wrapErr(err)
	}

	monthRows, err := r.q.QueryContext(c, `
		SELECT EXTRACT(MONTH FROM borrowed_at)::INT AS m, COUNT(*)
		FROM loans
		GROUP BY m
	`)
	if err != nil {
		return st, wrapErr(err)
	}
	defer monthRows.Close()

	for monthRows.Next() {
		var m, cnt int
		if err := monthRows.Scan(&m, &cnt); err != nil {
			return st, wrapErr(err)
		}
		if m >= 1 && m <= 12 {
			st.LoansByMonth[m-1] = cnt
		}
	}
	return st, wrapErr(monthRows.Err())
}
