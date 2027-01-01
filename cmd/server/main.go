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

	"github.com/Moen-nganga/konnect/internal/auth"
	"github.com/Moen-nganga/konnect/internal/server"
	"github.com/Moen-nganga/konnect/internal/server/signaling"
	"github.com/Moen-nganga/konnect/internal/server/store"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := env("KONNECT_ADDR", ":8080")
	dbTarget := env("KONNECT_DATABASE_URL", env("KONNECT_DB", "konnect.db"))
	certFile := os.Getenv("KONNECT_TLS_CERT")
	keyFile := os.Getenv("KONNECT_TLS_KEY")

	tokens, err := auth.NewTokenManager([]byte(os.Getenv("KONNECT_SECRET")))
	if err != nil {
		return err
	}

	st, err := store.Open(dbTarget)
	if err != nil {
		return err
	}
	defer st.Close()

	if store.IsPostgresURL(dbTarget) {
		log.Print("using postgres database")
	} else {
		log.Print("using sqlite database")
	}

	srv, err := server.New(server.Config{
		Store:           st,
		Tokens:          tokens,
		Hub:             signaling.NewHub(signaling.HubConfig{}),
		RegistrationKey: os.Getenv("KONNECT_REGISTRATION_KEY"),
		TrustProxy:      os.Getenv("KONNECT_TRUST_PROXY") == "true",
	})
	if err != nil {
		return err
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("relay server listening on %s", addr)
		if certFile != "" && keyFile != "" {
			errCh <- httpServer.ListenAndServeTLS(certFile, keyFile)
			return
		}
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return httpServer.Shutdown(shutdownCtx)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}