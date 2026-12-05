package service

import (
	"context"
	"strings"
	"time"

	"libapi/internal/model"
	"libapi/internal/repo"
)

type BookSvc struct {
	books repo.BookStore
	tx    repo.TxGate
}

func NewBookSvc(books repo.BookStore, tx repo.TxGate) *BookSvc {
	return &BookSvc{books: books, tx: tx}
}

func checkBook(in *model.BookIn) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Author = strings.TrimSpace(in.Author)
	in.Genre = strings.TrimSpace(in.Genre)

	switch {
	case in.Title == "":
		return invalid("VALIDATION_ERROR", "название книги не заполнено")
	case in.Author == "":
		return invalid("VALIDATION_ERROR", "автор не указан")
	case in.Genre == "":
		return invalid("VALIDATION_ERROR", "жанр не указан")
	case in.Year <= 0 || in.Year > time.Now().Year():
		return invalid("VALIDATION_ERROR", "год издания какой-то странный")
	case in.TotalCopies < 1:
		return invalid("VALIDATION_ERROR", "экземпляров должно быть хотя бы один")
	}
	return nil
}

func (s *BookSvc) All(ctx context.Context) ([]model.Book, error) {
	list, err := s.books.All(ctx)
	if err != nil {
		return nil, mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
	}
	return list, nil
}

func (s *BookSvc) One(ctx context.Context, id int) (*model.Book, error) {
	b, err := s.books.ByID(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
	}
	return b, nil
}

func (s *BookSvc) Add(ctx context.Context, in model.BookIn) (*model.Book, error) {
	if err := checkBook(&in); err != nil {
		return nil, err
	}
	b := model.Book{
		Title:           in.Title,
		Author:          in.Author,
		Year:            in.Year,
		Genre:           in.Genre,
		TotalCopies:     in.TotalCopies,
		AvailableCopies: in.TotalCopies,
	}
	saved, err := s.books.Insert(ctx, b)
	if err != nil {
		return nil, mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
	}
	return saved, nil
}

func (s *BookSvc) Change(ctx context.Context, id int, in model.BookIn) (*model.Book, error) {
	if err := checkBook(&in); err != nil {
		return nil, err
	}

	var updated *model.Book
	err := s.tx.WithinTx(ctx, func(sc repo.TxScope) error {
		cur, err := sc.Books().LockByID(ctx, id)
		if err != nil {
			return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
		}

		onHands := cur.TotalCopies - cur.AvailableCopies
		if in.TotalCopies < onHands {
			return clash("COPIES_TOO_FEW", "столько экземпляров не хватит, часть книг сейчас на руках")
		}

		cur.Title = in.Title
		cur.Author = in.Author
		cur.Year = in.Year
		cur.Genre = in.Genre
		cur.TotalCopies = in.TotalCopies
		cur.AvailableCopies = in.TotalCopies - onHands

		saved, err := sc.Books().Update(ctx, *cur)
		if err != nil {
			return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
		}
		updated = saved
		return nil
	})
	if err != nil {
		return nil, mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
	}
	return updated, nil
}

func (s *BookSvc) Remove(ctx context.Context, id int) error {
	err := s.tx.WithinTx(ctx, func(sc repo.TxScope) error {
		if _, err := sc.Books().LockByID(ctx, id); err != nil {
			return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
		}
		active, err := sc.Loans().CountActiveBook(ctx, id)
		if err != nil {
			return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
		}
		if active > 0 {
			return clash("BOOK_HAS_ACTIVE_LOANS", "книгу нельзя удалить, пока она у читателей на руках")
		}
		return sc.Books().Delete(ctx, id)
	})
	return mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
}

func (s *BookSvc) Find(ctx context.Context, f model.BookFilter) ([]model.Book, error) {
	f.Title = strings.TrimSpace(f.Title)
	f.Author = strings.TrimSpace(f.Author)
	f.Genre = strings.TrimSpace(f.Genre)

	list, err := s.books.Search(ctx, f)
	if err != nil {
		return nil, mapRepoErr(err, "BOOK_NOT_FOUND", "такой книги нет", "")
	}
	return list, nil
}
