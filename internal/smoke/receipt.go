package smoke

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

func BuildReceipt(cfg Config, runID string, summary Summary, comparison ComparisonReport, issuedAt time.Time, reasons []string) Receipt {
	issued := len(reasons) == 0 && comparison.Passed
	receipt := Receipt{
		Schema:               SchemaVersion,
		Service:              cfg.Service,
		Version:              cfg.Version,
		ReleaseID:            cfg.ReleaseID,
		RunID:                runID,
		Issued:               issued,
		Passed:               issued,
		IssuedAt:             issuedAt.UTC(),
		BaselineVersion:      comparison.BaselineVersion,
		BaselineRunID:        comparison.BaselineRunID,
		ProbeCount:           summary.Total,
		SuccessCount:         summary.Success,
		TimeoutCount:         summary.Timeout,
		BusinessFailureCount: summary.BusinessFailure,
		Reasons:              append([]string{}, reasons...),
	}
	receipt.ReceiptID = receiptID(receipt)
	SealReceipt(&receipt)
	return receipt
}

func receiptID(receipt Receipt) string {
	raw := fmt.Sprintf("%s|%s|%s|%s|%s", receipt.Service, receipt.Version, receipt.ReleaseID, receipt.RunID, receipt.BaselineRunID)
	sum := sha256.Sum256([]byte(raw))
	return "rcpt-" + hex.EncodeToString(sum[:])[:16]
}

func SealReceipt(receipt *Receipt) {
	receipt.Schema = SchemaVersion
	receipt.Checksum = ""
	raw, err := json.Marshal(receipt)
	if err != nil {
		receipt.Checksum = "marshal-error"
		return
	}
	sum := sha256.Sum256(raw)
	receipt.Checksum = "sha256:" + hex.EncodeToString(sum[:])
}

func VerifyReceiptChecksum(receipt Receipt) bool {
	expected := receipt.Checksum
	receipt.Checksum = ""
	raw, err := json.Marshal(receipt)
	if err != nil {
		return false
	}
	sum := sha256.Sum256(raw)
	actual := "sha256:" + hex.EncodeToString(sum[:])
	return expected == actual
}
