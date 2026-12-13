package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/BHNLY/ceng413-sqs-group13/internal/server"
	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

func main() {
	port := 8080
	if v := os.Getenv("PORT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 65535 {
			log.Fatal("PORT must be a number between 1 and 65535")
		}
		port = n
	}
	var repo tracker.Repository
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		pg, err := tracker.OpenPG(context.Background(), dsn)
		if err != nil {
			log.Fatalf("database: %v", err)
		}
		defer pg.Close()
		repo = pg
		log.Print("storage: postgres")
	} else {
		repo = tracker.NewStore()
		log.Print("storage: in-memory (DATABASE_URL not set)")
	}
	var au *server.Auth
	if spec := os.Getenv("AUTH_USERS"); spec != "" {
		var err error
		if au, err = server.ParseUsers(spec); err != nil {
			log.Fatalf("%v", err)
		}
		log.Print("auth: enabled")
	} else {
		log.Print("auth: DISABLED (AUTH_USERS not set), every caller acts as manager")
	}
	srv := &http.Server{
		Addr:              ":" + strconv.Itoa(port),
		Handler:           server.NewWithAuth(repo, au),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("listening on :%d", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, os.Interrupt)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
