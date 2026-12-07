package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"exportguard/internal/datasource"
	"exportguard/internal/httpapi"
	"exportguard/internal/model"
	"exportguard/internal/permission"
	"exportguard/internal/service"
	"exportguard/internal/store"
)

const minSampleSize = 5

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON persistence files")
	flag.Parse()

	fs, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open data dir: %v", err)
	}
	defer fs.Close()

	approvals, err := store.NewApprovalStore(fs)
	if err != nil {
		log.Fatalf("init approval store: %v", err)
	}
	records, err := store.NewRecordStore(fs)
	if err != nil {
		log.Fatalf("init record store: %v", err)
	}

	seedApprovals(approvals)

	now := func() time.Time { return time.Now().UTC() }
	svc := service.New(
		permission.NewPolicy(permission.DefaultGrants()),
		datasource.NewMock(),
		approvals,
		records,
		minSampleSize,
		now,
	)

	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.NewServer(svc, now).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("exportguard listening on %s (data dir: %s, min sample size: %d)", *addr, *dataDir, minSampleSize)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("http server: %v", err)
	}
}

func seedApprovals(approvals *store.ApprovalStore) {
	seeds := []model.ExceptionApproval{
		{
			ID:         "apv-seed-acme-west-city",
			TenantID:   "t-acme",
			Role:       "analyst",
			DatasetID:  "people",
			Dimensions: []string{"region", "city"},
			Reason:     "field ops headcount review approved by privacy officer",
			ApprovedBy: "privacy-officer@example.com",
			ValidFrom:  "2026-01-01T00:00:00Z",
			ValidUntil: "2027-01-01T00:00:00Z",
			CreatedAt:  "2026-01-01T00:00:00Z",
		},
		{
			ID:         "apv-seed-expired-security",
			TenantID:   "t-acme",
			Role:       "analyst",
			DatasetID:  "people",
			Dimensions: []string{"department", "job_level"},
			Reason:     "legacy one-off review; approval window has expired",
			ApprovedBy: "privacy-officer@example.com",
			ValidFrom:  "2025-01-01T00:00:00Z",
			ValidUntil: "2026-01-01T00:00:00Z",
			CreatedAt:  "2025-01-01T00:00:00Z",
		},
	}
	for _, seed := range seeds {
		if _, err := approvals.Create(seed); err != nil {
			log.Printf("seed %s skipped: %v", seed.ID, err)
		}
	}
}
