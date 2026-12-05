package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrBadToken     = errors.New("invalid token")
	ErrExpiredToken = errors.New("expired token")
)

type Claims struct {
	UserID int    `json:"uid"`
	Role   string `json:"role"`
	jwt.RegisteredClaims
}

type TokenBox struct {
	secret []byte
	ttl    time.Duration
}

func NewTokenBox(secret string, ttl time.Duration) *TokenBox {
	if ttl == 0 {
		ttl = time.Hour
	}
	return &TokenBox{secret: []byte(secret), ttl: ttl}
}

func (b *TokenBox) Mint(userID int, role string) (string, time.Time, error) {
	return b.MintCustom(userID, role, b.ttl)
}

func (b *TokenBox) MintCustom(userID int, role string, ttl time.Duration) (string, time.Time, error) {
	now := time.Now()
	exp := now.Add(ttl)
	claims := Claims{
		UserID: userID,
		Role:   role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.Itoa(userID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(b.secret)
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, exp, nil
}

func (b *TokenBox) Parse(raw string) (*Claims, error) {
	var claims Claims
	tok, err := jwt.ParseWithClaims(raw, &claims, func(t *jwt.Token) (any, error) {
		if t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, ErrBadToken
		}
		return b.secret, nil
	})
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrBadToken
	}
	if !tok.Valid || claims.UserID <= 0 || claims.Role == "" {
		return nil, ErrBadToken
	}
	return &claims, nil
}

func HashPass(plain string) (string, error) {
	raw, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func CheckPass(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}
