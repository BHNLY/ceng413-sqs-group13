package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/BHNLY/ceng413-sqs-group13/internal/server"
	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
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
	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           server.New(repo),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("listening on :%s", port)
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
