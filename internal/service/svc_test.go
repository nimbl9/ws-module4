package service

import (
	"context"
	"errors"
	"testing"

	"libapi/internal/model"
	"libapi/internal/repo"
)

func setupKit() (*BookSvc, *ReaderSvc, *LoanSvc, *StatSvc) {
	hub := repo.NewMemHub()
	return NewBookSvc(hub.Books(), hub),
		NewReaderSvc(hub.Readers(), hub),
		NewLoanSvc(hub.Loans(), hub.Readers(), hub),
		NewStatSvc(hub.Loans())
}

func errCode(err error) string {
	var f *Fault
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

func makeBook(t *testing.T, bs *BookSvc, title string, copies int) *model.Book {
	t.Helper()
	b, err := bs.Add(context.Background(), model.BookIn{
		Title:       title,
		Author:      "Мухтар Ауэзов",
		Year:        1942,
		Genre:       "роман",
		TotalCopies: copies,
	})
	if err != nil {
		t.Fatalf("не удалось создать книгу: %v", err)
	}
	return b
}

func makeReader(t *testing.T, rs *ReaderSvc, name, email string, active bool) *model.Reader {
	t.Helper()
	r, err := rs.Add(context.Background(), model.ReaderIn{
		FirstName: name,
		LastName:  "Серикбаев",
		Email:     email,
		Age:       22,
		IsActive:  &active,
	})
	if err != nil {
		t.Fatalf("не удалось создать читателя: %v", err)
	}
	return r
}

func TestIssueAndReturnChangeCopies(t *testing.T) {
	ctx := context.Background()
	bs, rs, ls, _ := setupKit()
	book := makeBook(t, bs, "Абай жолы", 2)
	reader := makeReader(t, rs, "Алихан", "alikhan@test.kz", true)

	loan, err := ls.Issue(ctx, model.LoanIn{BookID: book.ID, ReaderID: reader.ID})
	if err != nil {
		t.Fatalf("выдача не прошла: %v", err)
	}
	if cur, _ := bs.One(ctx, book.ID); cur.AvailableCopies != 1 {
		t.Fatalf("ждали остаток 1, получили %d", cur.AvailableCopies)
	}

	if _, err := ls.Return(ctx, loan.ID); err != nil {
		t.Fatalf("возврат не прошёл: %v", err)
	}
	if cur, _ := bs.One(ctx, book.ID); cur.AvailableCopies != 2 {
		t.Fatalf("ждали остаток 2, получили %d", cur.AvailableCopies)
	}
}

func TestTransactionRollbackWhenLoanFails(t *testing.T) {
	ctx := context.Background()
	bs, rs, ls, _ := setupKit()
	book := makeBook(t, bs, "Кочевники", 2)
	inactive := makeReader(t, rs, "Аружан", "aruzhan@test.kz", false)

	if _, err := ls.Issue(ctx, model.LoanIn{BookID: book.ID, ReaderID: inactive.ID}); errCode(err) != "READER_INACTIVE" {
		t.Fatalf("ждали READER_INACTIVE, получили %v", err)
	}
	cur, _ := bs.One(ctx, book.ID)
	if cur.AvailableCopies != 2 {
		t.Fatalf("после отката транзакции должно остаться 2 экземпляра, а их %d", cur.AvailableCopies)
	}

	if _, err := ls.Issue(ctx, model.LoanIn{BookID: book.ID, ReaderID: 999}); errCode(err) != "READER_NOT_FOUND" {
		t.Fatalf("ждали READER_NOT_FOUND, получили %v", err)
	}
	cur, _ = bs.One(ctx, book.ID)
	if cur.AvailableCopies != 2 {
		t.Fatalf("после ошибки читателя остаток изменился: %d", cur.AvailableCopies)
	}
}

func TestReaderLoanLimit(t *testing.T) {
	ctx := context.Background()
	bs, rs, ls, _ := setupKit()
	reader := makeReader(t, rs, "Ерсултан", "yersultan@test.kz", true)

	for i := 0; i < MaxActiveLoans; i++ {
		b := makeBook(t, bs, "Том", 1)
		if _, err := ls.Issue(ctx, model.LoanIn{BookID: b.ID, ReaderID: reader.ID}); err != nil {
			t.Fatalf("выдача %d не прошла: %v", i+1, err)
		}
	}

	extra := makeBook(t, bs, "Шестая книга", 1)
	if _, err := ls.Issue(ctx, model.LoanIn{BookID: extra.ID, ReaderID: reader.ID}); errCode(err) != "LOAN_LIMIT_REACHED" {
		t.Fatalf("ждали LOAN_LIMIT_REACHED, получили %v", err)
	}
}

func TestSecondReturnIsRejected(t *testing.T) {
	ctx := context.Background()
	bs, rs, ls, _ := setupKit()
	book := makeBook(t, bs, "Слова назидания", 1)
	reader := makeReader(t, rs, "Дина", "dina@test.kz", true)

	loan, _ := ls.Issue(ctx, model.LoanIn{BookID: book.ID, ReaderID: reader.ID})
	if _, err := ls.Return(ctx, loan.ID); err != nil {
		t.Fatalf("первый возврат не прошёл: %v", err)
	}
	if _, err := ls.Return(ctx, loan.ID); errCode(err) != "ALREADY_RETURNED" {
		t.Fatalf("ждали ALREADY_RETURNED, получили %v", err)
	}
}

func TestBookWithActiveLoanCannotBeRemoved(t *testing.T) {
	ctx := context.Background()
	bs, rs, ls, _ := setupKit()
	book := makeBook(t, bs, "Кровь и пот", 1)
	reader := makeReader(t, rs, "Бауыржан", "bauyrzhan@test.kz", true)

	_, _ = ls.Issue(ctx, model.LoanIn{BookID: book.ID, ReaderID: reader.ID})
	if err := bs.Remove(ctx, book.ID); errCode(err) != "BOOK_HAS_ACTIVE_LOANS" {
		t.Fatalf("ждали BOOK_HAS_ACTIVE_LOANS, получили %v", err)
	}
}

func TestStatsPercentAndCounts(t *testing.T) {
	ctx := context.Background()
	bs, rs, ls, ss := setupKit()
	book := makeBook(t, bs, "Кочевники", 4)
	reader := makeReader(t, rs, "Алихан", "stat@test.kz", true)

	_, _ = ls.Issue(ctx, model.LoanIn{BookID: book.ID, ReaderID: reader.ID})
	_, _ = ls.Issue(ctx, model.LoanIn{BookID: book.ID, ReaderID: reader.ID})

	got, err := ss.Collect(ctx)
	if err != nil {
		t.Fatalf("ошибка статистики: %v", err)
	}
	if got.TotalCopies != 4 || got.AvailableCopies != 2 || got.ActiveLoans != 2 || got.AvailabilityPercent != 50 {
		t.Fatalf("неожиданная статистика: %+v", got)
	}
}
