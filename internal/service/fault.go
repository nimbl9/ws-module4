package service

import (
	"errors"

	"libapi/internal/repo"
)

const (
	MaxActiveLoans  = 5
	DefaultLoanDays = 14
	MaxLoanDays     = 60
)

type Kind int

const (
	KindInvalid Kind = iota + 1
	KindUnauth
	KindForbid
	KindMissing
	KindClash
	KindUnavailable
)

type Fault struct {
	Kind Kind
	Code string
	Msg  string
}

func (f *Fault) Error() string {
	return f.Msg
}

func invalid(code, msg string) *Fault {
	return &Fault{Kind: KindInvalid, Code: code, Msg: msg}
}

func unauth(code, msg string) *Fault {
	return &Fault{Kind: KindUnauth, Code: code, Msg: msg}
}

func Forbid(code, msg string) *Fault {
	return &Fault{Kind: KindForbid, Code: code, Msg: msg}
}

func missing(code, msg string) *Fault {
	return &Fault{Kind: KindMissing, Code: code, Msg: msg}
}

func clash(code, msg string) *Fault {
	return &Fault{Kind: KindClash, Code: code, Msg: msg}
}

func Unavailable(code, msg string) *Fault {
	return &Fault{Kind: KindUnavailable, Code: code, Msg: msg}
}

func mapRepoErr(err error, missCode, missMsg, dupEmailMsg string) error {
	if err == nil {
		return nil
	}
	var f *Fault
	if errors.As(err, &f) {
		return f
	}
	switch {
	case errors.Is(err, repo.ErrNotFound):
		return missing(missCode, missMsg)
	case errors.Is(err, repo.ErrEmailDup):
		return clash("EMAIL_ALREADY_EXISTS", dupEmailMsg)
	case errors.Is(err, repo.ErrUserDup):
		return clash("USERNAME_ALREADY_EXISTS", "это имя пользователя уже занято")
	case errors.Is(err, repo.ErrDBDown):
		return Unavailable("DB_UNAVAILABLE", "база данных временно недоступна")
	default:
		return err
	}
}
