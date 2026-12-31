package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := loadEnvFile(".env"); err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(cfg.DBPath), 0o700); err != nil {
		return err
	}
	db, err := openDB(cfg.DBPath)
	if err != nil {
		return err
	}
	e, err := newServer(db, cfg, time.Now)
	if err != nil {
		return err
	}
	e.HidePort = true
	srv := &http.Server{
		Addr: net.JoinHostPort(cfg.Host, cfg.Port), ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	gagal := make(chan error, 1)
	go func() { gagal <- e.StartServer(srv) }()
	log.Printf("Buka http://%s (mode demo: %t, API admin aktif: %t)", srv.Addr, cfg.Demo, cfg.AdminToken != "")
	select {
	case err := <-gagal:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		tutup, batal := context.WithTimeout(context.Background(), 5*time.Second)
		defer batal()
		return e.Shutdown(tutup)
	}
}
