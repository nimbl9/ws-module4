package service

import (
	"context"
	"errors"
	"strings"

	"libapi/internal/auth"
	"libapi/internal/model"
	"libapi/internal/repo"
)

type AuthSvc struct {
	users  repo.UserStore
	tokens *auth.TokenBox
}

func NewAuthSvc(users repo.UserStore, tokens *auth.TokenBox) *AuthSvc {
	return &AuthSvc{users: users, tokens: tokens}
}

func (s *AuthSvc) Register(ctx context.Context, in model.RegisterIn) (*model.User, error) {
	in.Username = strings.TrimSpace(in.Username)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))

	switch {
	case len(in.Username) < 3 || len(in.Username) > 50:
		return nil, invalid("VALIDATION_ERROR", "имя пользователя должно быть от 3 до 50 символов")
	case !looksLikeEmail(in.Email):
		return nil, invalid("VALIDATION_ERROR", "почта выглядит неправильно")
	case len(in.Password) < 6 || len(in.Password) > 72:
		return nil, invalid("VALIDATION_ERROR", "пароль должен быть от 6 до 72 символов")
	}

	uTaken, err := s.users.UsernameTaken(ctx, in.Username)
	if err != nil {
		return nil, mapRepoErr(err, "USER_NOT_FOUND", "пользователь не найден", "пользователь с такой почтой уже есть")
	}
	if uTaken {
		return nil, clash("USERNAME_ALREADY_EXISTS", "это имя пользователя уже занято")
	}

	eTaken, err := s.users.EmailTaken(ctx, in.Email)
	if err != nil {
		return nil, mapRepoErr(err, "USER_NOT_FOUND", "пользователь не найден", "пользователь с такой почтой уже есть")
	}
	if eTaken {
		return nil, clash("EMAIL_ALREADY_EXISTS", "пользователь с такой почтой уже есть")
	}

	hash, err := auth.HashPass(in.Password)
	if err != nil {
		return nil, err
	}

	saved, err := s.users.Insert(ctx, model.User{
		Username:     in.Username,
		Email:        in.Email,
		PasswordHash: hash,
		Role:         model.RoleUser,
	})
	if err != nil {
		return nil, mapRepoErr(err, "USER_NOT_FOUND", "пользователь не найден", "пользователь с такой почтой уже есть")
	}
	return saved, nil
}

func (s *AuthSvc) Login(ctx context.Context, in model.LoginIn) (*model.AuthOut, error) {
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Username = strings.TrimSpace(in.Username)

	if (in.Email == "" && in.Username == "") || in.Password == "" {
		return nil, invalid("VALIDATION_ERROR", "укажите почту или логин и пароль")
	}

	var (
		u   *model.User
		err error
	)
	if in.Email != "" {
		u, err = s.users.ByEmail(ctx, in.Email)
	} else {
		u, err = s.users.ByUsername(ctx, in.Username)
	}
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, unauth("INVALID_CREDENTIALS", "неверные данные для входа")
		}
		return nil, mapRepoErr(err, "USER_NOT_FOUND", "пользователь не найден", "")
	}

	if !auth.CheckPass(u.PasswordHash, in.Password) {
		return nil, unauth("INVALID_CREDENTIALS", "неверные данные для входа")
	}

	tok, exp, err := s.tokens.Mint(u.ID, u.Role)
	if err != nil {
		return nil, err
	}
	return &model.AuthOut{
		Token:     tok,
		ExpiresAt: exp,
		User:      *u,
	}, nil
}

func (s *AuthSvc) Profile(ctx context.Context, userID int) (*model.User, error) {
	u, err := s.users.ByID(ctx, userID)
	if err != nil {
		if errors.Is(err, repo.ErrNotFound) {
			return nil, unauth("UNAUTHORIZED", "пользователь не найден")
		}
		return nil, mapRepoErr(err, "USER_NOT_FOUND", "пользователь не найден", "")
	}
	return u, nil
}
