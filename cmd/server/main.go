package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"time"

	"libapi/internal/auth"
	"libapi/internal/cfg"
	"libapi/internal/db"
	"libapi/internal/router"
)

func main() {
	conf := cfg.Read()
	if conf.JWTSecret == "" {
		log.Fatal("не задан JWT_SECRET в .env или переменных окружения")
	}

	pool, err := db.Connect(conf.DSN())
	if err != nil {
		log.Fatalf("не вышло настроить подключение к postgres: %v", err)
	}
	defer pool.Close()

	if err := db.Check(context.Background(), pool); err != nil {
		fmt.Println("база пока не отвечает, проверьте postgres и параметры в .env")
	} else {
		fmt.Println("соединение с postgres установлено")
	}

	tokens := auth.NewTokenBox(conf.JWTSecret, conf.JWTTTL)
	srv := &http.Server{
		Addr:              ":" + conf.Port,
		Handler:           router.BuildWithPool(pool, tokens),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		fmt.Printf("сервер запущен, слушаю http://localhost:%s\n", conf.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("не вышло запустить сервер: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	<-stop

	fmt.Println("останавливаю сервер, секунду...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("остановился не очень гладко: %v", err)
		return
	}
	fmt.Println("сервер остановлен")
}
