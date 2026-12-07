package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"listaprezentow/internal/config"
	"listaprezentow/internal/store"
	"listaprezentow/internal/web"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	st, err := store.OpenSQLite(cfg.DBPath)
	if err != nil {
		log.Fatal(err)
	}
	defer st.Close()
	srv, err := web.New(cfg, st)
	if err != nil {
		log.Fatal(err)
	}
	go srv.BackfillImages()
	backupDir := filepath.Join(filepath.Dir(cfg.DBPath), "backups")
	go func() {
		for {
			if f, err := st.Backup(backupDir, 14); err != nil {
				log.Println("kopia zapasowa:", err)
			} else {
				log.Println("kopia zapasowa:", f)
			}
			time.Sleep(24 * time.Hour)
		}
	}()
	hs := &http.Server{Addr: cfg.Addr, Handler: srv.Routes(), ReadHeaderTimeout: 10 * time.Second, WriteTimeout: 90 * time.Second}
	go func() {
		log.Printf("Lista prezentów działa na %s", cfg.Addr)
		if err := hs.ListenAndServe(); err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hs.Shutdown(ctx)
}
