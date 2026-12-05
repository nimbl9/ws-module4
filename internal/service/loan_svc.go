package service

import (
	"context"
	"time"

	"libapi/internal/model"
	"libapi/internal/repo"
)

type LoanSvc struct {
	loans   repo.LoanStore
	readers repo.ReaderStore
	tx      repo.TxGate
}

func NewLoanSvc(loans repo.LoanStore, readers repo.ReaderStore, tx repo.TxGate) *LoanSvc {
	return &LoanSvc{loans: loans, readers: readers, tx: tx}
}

func giveBack(l *model.Loan, moment time.Time) {
	l.IsReturned = true
	l.ReturnedAt = &moment
}

func (s *LoanSvc) All(ctx context.Context) ([]model.Loan, error) {
	list, err := s.loans.All(ctx)
	if err != nil {
		return nil, mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
	}
	return list, nil
}

func (s *LoanSvc) Active(ctx context.Context) ([]model.Loan, error) {
	list, err := s.loans.Active(ctx)
	if err != nil {
		return nil, mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
	}
	return list, nil
}

func (s *LoanSvc) One(ctx context.Context, id int) (*model.Loan, error) {
	l, err := s.loans.ByID(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
	}
	return l, nil
}

func (s *LoanSvc) History(ctx context.Context, readerID int) ([]model.Loan, error) {
	if _, err := s.readers.ByID(ctx, readerID); err != nil {
		return nil, mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "")
	}
	list, err := s.loans.ByReader(ctx, readerID)
	if err != nil {
		return nil, mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
	}
	return list, nil
}

func (s *LoanSvc) Issue(ctx context.Context, in model.LoanIn) (*model.Loan, error) {
	if in.BookID <= 0 || in.ReaderID <= 0 {
		return nil, invalid("VALIDATION_ERROR", "нужно указать bookId и readerId")
	}

	days := in.DueDays
	switch {
	case days == 0:
		days = DefaultLoanDays
	case days < 0 || days > MaxLoanDays:
		return nil, invalid("VALIDATION_ERROR", "срок выдачи должен быть от 1 до 60 дней")
	}

	var created *model.Loan
	err := s.tx.WithinTx(ctx, func(sc repo.TxScope) error {
		book, err := sc.Books().LockByID(ctx, in.BookID)
		if err != nil {
			return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
		}
		if book.AvailableCopies == 0 {
			return clash("BOOK_NOT_AVAILABLE", "свободных экземпляров книги не осталось")
		}
		if err := sc.Books().AdjustCopies(ctx, book.ID, -1); err != nil {
			return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
		}

		reader, err := sc.Readers().LockByID(ctx, in.ReaderID)
		if err != nil {
			return mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "")
		}
		if !reader.IsActive {
			return clash("READER_INACTIVE", "читатель неактивен, книгу ему выдать нельзя")
		}

		onHands, err := sc.Loans().CountActiveReader(ctx, reader.ID)
		if err != nil {
			return mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
		}
		if onHands >= MaxActiveLoans {
			return clash("LOAN_LIMIT_REACHED", "у читателя уже пять книг на руках")
		}

		now := time.Now()
		saved, err := sc.Loans().Insert(ctx, model.Loan{
			BookID:     book.ID,
			ReaderID:   reader.ID,
			BorrowedAt: now,
			DueDate:    now.AddDate(0, 0, days),
		})
		if err != nil {
			return mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
		}
		created = saved
		return nil
	})
	if err != nil {
		return nil, mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
	}
	return created, nil
}

func (s *LoanSvc) Return(ctx context.Context, id int) (*model.Loan, error) {
	var returned *model.Loan
	err := s.tx.WithinTx(ctx, func(sc repo.TxScope) error {
		loan, err := sc.Loans().LockByID(ctx, id)
		if err != nil {
			return mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
		}
		if loan.IsReturned {
			return clash("ALREADY_RETURNED", "эту книгу уже вернули")
		}

		giveBack(loan, time.Now())
		if err := sc.Books().AdjustCopies(ctx, loan.BookID, 1); err != nil {
			return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
		}
		saved, err := sc.Loans().MarkReturned(ctx, loan.ID, *loan.ReturnedAt)
		if err != nil {
			return mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
		}
		returned = saved
		return nil
	})
	if err != nil {
		return nil, mapRepoErr(err, "LOAN_NOT_FOUND", "такой выдачи нет", "")
	}
	return returned, nil
}
