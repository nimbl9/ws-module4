package service

import (
	"context"
	"net/mail"
	"strings"

	"libapi/internal/model"
	"libapi/internal/repo"
)

type ReaderSvc struct {
	readers repo.ReaderStore
	tx      repo.TxGate
}

func NewReaderSvc(readers repo.ReaderStore, tx repo.TxGate) *ReaderSvc {
	return &ReaderSvc{readers: readers, tx: tx}
}

func looksLikeEmail(e string) bool {
	addr, err := mail.ParseAddress(e)
	return err == nil && addr.Address == e
}

func checkReader(in *model.ReaderIn) error {
	in.FirstName = strings.TrimSpace(in.FirstName)
	in.LastName = strings.TrimSpace(in.LastName)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))

	switch {
	case in.FirstName == "":
		return invalid("VALIDATION_ERROR", "имя не указано")
	case in.LastName == "":
		return invalid("VALIDATION_ERROR", "фамилия не указана")
	case in.Age < 1 || in.Age > 120:
		return invalid("VALIDATION_ERROR", "возраст должен быть от 1 до 120")
	case !looksLikeEmail(in.Email):
		return invalid("VALIDATION_ERROR", "почта выглядит неправильно")
	}
	return nil
}

func (s *ReaderSvc) All(ctx context.Context, name string) ([]model.Reader, error) {
	list, err := s.readers.All(ctx, strings.TrimSpace(name))
	if err != nil {
		return nil, mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
	}
	return list, nil
}

func (s *ReaderSvc) One(ctx context.Context, id int) (*model.Reader, error) {
	rd, err := s.readers.ByID(ctx, id)
	if err != nil {
		return nil, mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
	}
	return rd, nil
}

func (s *ReaderSvc) Add(ctx context.Context, in model.ReaderIn) (*model.Reader, error) {
	if err := checkReader(&in); err != nil {
		return nil, err
	}

	busy, err := s.readers.EmailTaken(ctx, in.Email, 0)
	if err != nil {
		return nil, mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
	}
	if busy {
		return nil, clash("EMAIL_ALREADY_EXISTS", "читатель с такой почтой уже есть")
	}

	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	rd := model.Reader{
		FirstName: in.FirstName,
		LastName:  in.LastName,
		Email:     in.Email,
		Age:       in.Age,
		IsActive:  active,
	}
	saved, err := s.readers.Insert(ctx, rd)
	if err != nil {
		return nil, mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
	}
	return saved, nil
}

func (s *ReaderSvc) Change(ctx context.Context, id int, in model.ReaderIn) (*model.Reader, error) {
	if err := checkReader(&in); err != nil {
		return nil, err
	}

	var updated *model.Reader
	err := s.tx.WithinTx(ctx, func(sc repo.TxScope) error {
		cur, err := sc.Readers().LockByID(ctx, id)
		if err != nil {
			return mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
		}
		busy, err := sc.Readers().EmailTaken(ctx, in.Email, id)
		if err != nil {
			return mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
		}
		if busy {
			return clash("EMAIL_ALREADY_EXISTS", "читатель с такой почтой уже есть")
		}

		cur.FirstName = in.FirstName
		cur.LastName = in.LastName
		cur.Email = in.Email
		cur.Age = in.Age
		if in.IsActive != nil {
			cur.IsActive = *in.IsActive
		}

		saved, err := sc.Readers().Update(ctx, *cur)
		if err != nil {
			return mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
		}
		updated = saved
		return nil
	})
	if err != nil {
		return nil, mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
	}
	return updated, nil
}

func (s *ReaderSvc) Remove(ctx context.Context, id int) error {
	err := s.tx.WithinTx(ctx, func(sc repo.TxScope) error {
		if _, err := sc.Readers().LockByID(ctx, id); err != nil {
			return mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
		}
		active, err := sc.Loans().CountActiveReader(ctx, id)
		if err != nil {
			return mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
		}
		if active > 0 {
			return clash("READER_HAS_ACTIVE_LOANS", "читателя нельзя удалить, у него есть невозвращённые книги")
		}
		return sc.Readers().Delete(ctx, id)
	})
	return mapRepoErr(err, "READER_NOT_FOUND", "такого читателя нет", "читатель с такой почтой уже есть")
}
