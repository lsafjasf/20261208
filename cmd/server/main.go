package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"occstore/internal/httpapi"
	"occstore/internal/service"
	"occstore/internal/storage"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data-dir", "./data", "directory for WAL and snapshot files")
	maxQueue := flag.Int("max-queue", 4096, "bounded in-flight commit queue")
	groupWait := flag.Duration("group-wait", 2*time.Millisecond, "max group-commit coalesce wait")
	groupBatch := flag.Int("group-batch", 512, "max commits per fsync batch")
	dedupTTL := flag.Duration("dedup-ttl", 24*time.Hour, "idempotency key retention")
	dedupCap := flag.Int("dedup-cap", 100000, "max retained idempotency keys")
	walBytes := flag.Int64("compact-wal-bytes", 8<<20, "WAL size triggering compaction")
	flag.Parse()

	cfg := storage.Config{
		DataDir:            *dataDir,
		MaxQueue:           *maxQueue,
		GroupMaxWait:       *groupWait,
		GroupMaxBatch:      *groupBatch,
		DedupTTL:           *dedupTTL,
		DedupCacheEntries:  *dedupCap,
		CompactionWALBytes: *walBytes,
		MaxDataBytes:       1 << 20,
	}
	st, err := storage.Open(cfg)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := service.NewAccountService(st)
	handler := httpapi.New(svc, st)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("occstore listening on %s (data=%s)", *addr, *dataDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("http shutdown: %v", err)
	}
	if err := st.Close(); err != nil {
		log.Printf("store close: %v", err)
	}
	log.Print("shutdown complete")
}
