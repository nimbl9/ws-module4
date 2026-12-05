package auth

import (
	"errors"
	"testing"
	"time"
)

func TestPassHashing(t *testing.T) {
	hash, err := HashPass("secret123")
	if err != nil {
		t.Fatalf("не удалось захешировать пароль: %v", err)
	}
	if hash == "secret123" {
		t.Fatal("пароль не должен совпадать с хешем")
	}
	if !CheckPass(hash, "secret123") {
		t.Fatal("верный пароль не прошёл проверку")
	}
	if CheckPass(hash, "wrongpass") {
		t.Fatal("неверный пароль не должен проходить проверку")
	}
}

func TestTokenLifecycle(t *testing.T) {
	box := NewTokenBox("test-key-for-jwt", 30*time.Minute)

	tok, _, err := box.Mint(7, "ADMIN")
	if err != nil {
		t.Fatalf("не удалось выпустить токен: %v", err)
	}

	claims, err := box.Parse(tok)
	if err != nil {
		t.Fatalf("валидный токен не разобрался: %v", err)
	}
	if claims.UserID != 7 || claims.Role != "ADMIN" {
		t.Fatalf("неожиданные поля токена: %+v", claims)
	}

	expired, _, err := box.MintCustom(7, "USER", -2*time.Minute)
	if err != nil {
		t.Fatalf("не удалось создать просроченный токен: %v", err)
	}
	if _, err := box.Parse(expired); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("ожидали ErrExpiredToken, получили %v", err)
	}

	otherBox := NewTokenBox("another-secret", 30*time.Minute)
	if _, err := otherBox.Parse(tok); !errors.Is(err, ErrBadToken) {
		t.Fatalf("ожидали ErrBadToken на чужую подпись, получили %v", err)
	}
}
