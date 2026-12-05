package repo

import (
	"context"
	"database/sql"

	"libapi/internal/model"
)

type UserRepo struct {
	q sqlConn
}

func NewUserRepo(db *sql.DB) *UserRepo {
	return &UserRepo{q: db}
}

func scanUser(row interface{ Scan(dest ...any) error }) (*model.User, error) {
	var u model.User
	if err := row.Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt); err != nil {
		return nil, wrapErr(err)
	}
	return &u, nil
}

func (r *UserRepo) ByID(ctx context.Context, id int) (*model.User, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanUser(r.q.QueryRowContext(c, `
		SELECT id, username, email, password_hash, role, created_at
		FROM users
		WHERE id = $1
	`, id))
}

func (r *UserRepo) ByEmail(ctx context.Context, email string) (*model.User, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanUser(r.q.QueryRowContext(c, `
		SELECT id, username, email, password_hash, role, created_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
	`, email))
}

func (r *UserRepo) ByUsername(ctx context.Context, username string) (*model.User, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanUser(r.q.QueryRowContext(c, `
		SELECT id, username, email, password_hash, role, created_at
		FROM users
		WHERE LOWER(username) = LOWER($1)
	`, username))
}

func (r *UserRepo) EmailTaken(ctx context.Context, email string) (bool, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	var exists bool
	err := r.q.QueryRowContext(c, `
		SELECT EXISTS (SELECT 1 FROM users WHERE LOWER(email) = LOWER($1))
	`, email).Scan(&exists)
	return exists, wrapErr(err)
}

func (r *UserRepo) UsernameTaken(ctx context.Context, username string) (bool, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	var exists bool
	err := r.q.QueryRowContext(c, `
		SELECT EXISTS (SELECT 1 FROM users WHERE LOWER(username) = LOWER($1))
	`, username).Scan(&exists)
	return exists, wrapErr(err)
}

func (r *UserRepo) Insert(ctx context.Context, u model.User) (*model.User, error) {
	c, cancel := withLimit(ctx)
	defer cancel()

	return scanUser(r.q.QueryRowContext(c, `
		INSERT INTO users (username, email, password_hash, role)
		VALUES ($1, $2, $3, $4)
		RETURNING id, username, email, password_hash, role, created_at
	`, u.Username, u.Email, u.PasswordHash, u.Role))
}
