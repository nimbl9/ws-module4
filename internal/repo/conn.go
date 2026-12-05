package repo

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"libapi/internal/model"
)

var (
	ErrNotFound  = errors.New("record not found")
	ErrEmailDup  = errors.New("email already exists")
	ErrUserDup   = errors.New("username already exists")
	ErrDBDown    = errors.New("database unavailable")
	queryTimeout = 5 * time.Second
)

type RawStats struct {
	TotalBooks      int
	TotalCopies     int
	AvailableCopies int
	ReadersCount    int
	ActiveLoans     int
	OverdueLoans    int
	TopBooks        []model.TopBook
	LoansByMonth    [12]int
}

type BookStore interface {
	All(ctx context.Context) ([]model.Book, error)
	ByID(ctx context.Context, id int) (*model.Book, error)
	LockByID(ctx context.Context, id int) (*model.Book, error)
	Insert(ctx context.Context, b model.Book) (*model.Book, error)
	Update(ctx context.Context, b model.Book) (*model.Book, error)
	AdjustCopies(ctx context.Context, id, delta int) error
	Delete(ctx context.Context, id int) error
	Search(ctx context.Context, f model.BookFilter) ([]model.Book, error)
}

type ReaderStore interface {
	All(ctx context.Context, name string) ([]model.Reader, error)
	ByID(ctx context.Context, id int) (*model.Reader, error)
	LockByID(ctx context.Context, id int) (*model.Reader, error)
	EmailTaken(ctx context.Context, email string, skipID int) (bool, error)
	Insert(ctx context.Context, r model.Reader) (*model.Reader, error)
	Update(ctx context.Context, r model.Reader) (*model.Reader, error)
	Delete(ctx context.Context, id int) error
}

type LoanStore interface {
	All(ctx context.Context) ([]model.Loan, error)
	Active(ctx context.Context) ([]model.Loan, error)
	ByID(ctx context.Context, id int) (*model.Loan, error)
	LockByID(ctx context.Context, id int) (*model.Loan, error)
	ByReader(ctx context.Context, readerID int) ([]model.Loan, error)
	CountActiveBook(ctx context.Context, bookID int) (int, error)
	CountActiveReader(ctx context.Context, readerID int) (int, error)
	Insert(ctx context.Context, l model.Loan) (*model.Loan, error)
	MarkReturned(ctx context.Context, id int, when time.Time) (*model.Loan, error)
	CollectStats(ctx context.Context) (RawStats, error)
}

type UserStore interface {
	ByID(ctx context.Context, id int) (*model.User, error)
	ByEmail(ctx context.Context, email string) (*model.User, error)
	ByUsername(ctx context.Context, username string) (*model.User, error)
	EmailTaken(ctx context.Context, email string) (bool, error)
	UsernameTaken(ctx context.Context, username string) (bool, error)
	Insert(ctx context.Context, u model.User) (*model.User, error)
}

type TxScope interface {
	Books() BookStore
	Readers() ReaderStore
	Loans() LoanStore
}

type TxGate interface {
	WithinTx(ctx context.Context, fn func(TxScope) error) error
}

type sqlConn interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type txBundle struct {
	books   BookStore
	readers ReaderStore
	loans   LoanStore
}

func (b *txBundle) Books() BookStore     { return b.books }
func (b *txBundle) Readers() ReaderStore { return b.readers }
func (b *txBundle) Loans() LoanStore     { return b.loans }

type TxBox struct {
	db *sql.DB
}

func NewTxBox(db *sql.DB) *TxBox {
	return &TxBox{db: db}
}

func (t *TxBox) WithinTx(ctx context.Context, fn func(TxScope) error) error {
	c, cancel := withLimit(ctx)
	defer cancel()

	tx, err := t.db.BeginTx(c, nil)
	if err != nil {
		return wrapErr(err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	scope := &txBundle{
		books:   &BookRepo{q: tx},
		readers: &ReaderRepo{q: tx},
		loans:   &LoanRepo{q: tx},
	}
	if err := fn(scope); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return wrapErr(err)
	}
	return nil
}

func withLimit(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, queryTimeout)
}

func wrapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		if pgErr.Code == "23505" {
			if strings.Contains(pgErr.ConstraintName, "username") {
				return ErrUserDup
			}
			if strings.Contains(pgErr.ConstraintName, "email") {
				return ErrEmailDup
			}
		}
		if strings.HasPrefix(pgErr.Code, "08") || strings.HasPrefix(pgErr.Code, "57P") {
			return ErrDBDown
		}
	}
	var connErr *pgconn.ConnectError
	if errors.As(err, &connErr) {
		return ErrDBDown
	}
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, sql.ErrConnDone) {
		return ErrDBDown
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return ErrDBDown
	}
	return err
}
