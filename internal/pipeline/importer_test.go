package pipeline_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"

	"github.com/lsafjasf/20261208/internal/encodingx"
	"github.com/lsafjasf/20261208/internal/mock"
	"github.com/lsafjasf/20261208/internal/model"
	"github.com/lsafjasf/20261208/internal/pipeline"
	"github.com/lsafjasf/20261208/internal/repair"
	"github.com/lsafjasf/20261208/internal/rules"
	"github.com/lsafjasf/20261208/internal/store"
)

func loadFixture(t *testing.T) (string, *mock.Paths, *rules.RuleSet) {
	t.Helper()
	dir := t.TempDir()
	paths, err := mock.WriteBatch(dir)
	if err != nil {
		t.Fatalf("WriteBatch: %v", err)
	}
	rs, err := rules.LoadFile(paths.RulesJSON)
	if err != nil {
		t.Fatalf("load rules: %v", err)
	}
	return dir, paths, rs
}

// physicalLine returns the exact bytes of 1-based physical line no in data.
func physicalLine(t *testing.T, data []byte, no int) []byte {
	t.Helper()
	lines := bytes.Split(data, []byte{'\n'})
	if no < 1 || no > len(lines) {
		t.Fatalf("line %d out of range (have %d)", no, len(lines))
	}
	return bytes.TrimSuffix(lines[no-1], []byte{'\r'})
}

func isolatedByLine(items []model.IsolatedRecord) map[int]model.IsolatedRecord {
	out := map[int]model.IsolatedRecord{}
	for _, item := range items {
		out[item.LineNo] = item
	}
	return out
}

func TestImportPartialBatchKeepsGoodRowsAndIsolatesBad(t *testing.T) {
	dir, paths, rs := loadFixture(t)
	st := store.NewMemoryStore()
	imp := pipeline.NewImporter(st)

	res, replayed, err := imp.Run(context.Background(), pipeline.Request{
		BatchID:     mock.DefaultBatchID,
		SourcePath:  paths.ImportCSV,
		Rules:       rs,
		Store:       st,
		EvidenceDir: filepath.Join(dir, "evidence"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if replayed {
		t.Fatal("first run must not be a replay")
	}
	if res.TotalRows != 8 || res.Committed != 3 || res.Quarantined != 5 || res.Rejected != 0 {
		t.Fatalf("unexpected counters: total=%d committed=%d quarantined=%d rejected=%d",
			res.TotalRows, res.Committed, res.Quarantined, res.Rejected)
	}

	gotPKs := []string{}
	for _, rec := range st.Records() {
		gotPKs = append(gotPKs, rec.PrimaryKey)
	}
	wantPKs := mock.ExpectedCommittedPKs()
	if !sort.StringsAreSorted(gotPKs) {
		t.Fatalf("records not in insertion order: %v", gotPKs)
	}
	if fmt.Sprint(gotPKs) != fmt.Sprint(wantPKs) {
		t.Fatalf("committed pks = %v, want %v", gotPKs, wantPKs)
	}

	iso := isolatedByLine(st.Isolated(mock.DefaultBatchID))
	wantKinds := map[int]model.IssueKind{
		3: model.IssueEncoding,
		5: model.IssueDuplicatePK,
		6: model.IssueEncoding,
		8: model.IssueMissingField,
		9: model.IssueFieldCount,
	}
	if len(iso) != 5 {
		t.Fatalf("isolated count = %d, want 5", len(iso))
	}
	rawData := mock.ImportCSVBytes()
	for lineNo, wantKind := range wantKinds {
		item, ok := iso[lineNo]
		if !ok {
			t.Fatalf("missing isolation for line %d", lineNo)
		}
		if item.RuleVersion != rs.Version {
			t.Fatalf("line %d rule version = %q", lineNo, item.RuleVersion)
		}
		if item.Decision != model.DecisionQuarantine {
			t.Fatalf("line %d decision = %s", lineNo, item.Decision)
		}
		if len(item.Issues) == 0 || item.Issues[0].Kind != wantKind {
			t.Fatalf("line %d issues = %+v, want primary %s", lineNo, item.Issues, wantKind)
		}
		wantRaw := physicalLine(t, rawData, lineNo)
		if !bytes.Equal(item.Raw, wantRaw) {
			t.Fatalf("line %d preserved raw bytes mismatch", lineNo)
		}
		if item.RawSHA256 != model.SHA256Hex(wantRaw) {
			t.Fatalf("line %d raw sha mismatch", lineNo)
		}
		evidence, err := os.ReadFile(item.EvidencePath)
		if err != nil {
			t.Fatalf("read evidence for line %d: %v", lineNo, err)
		}
		if !bytes.Equal(evidence, wantRaw) {
			t.Fatalf("evidence file for line %d differs from original line bytes", lineNo)
		}
	}

	// The preserved encoding-failure bytes reproduce the exact same error
	// when conversion is attempted again: the error cannot be washed away by
	// a later import that loses the original bytes.
	for _, lineNo := range []int{3, 6} {
		item := iso[lineNo]
		if _, err := encodingx.DecodeUTF8(item.Raw); !errors.Is(err, encodingx.ErrInvalidEncoding) {
			t.Fatalf("line %d preserved bytes no longer reproduce encoding failure: %v", lineNo, err)
		}
	}
}

func TestDuplicateSubmissionNeverCreatesSecondResult(t *testing.T) {
	dir, paths, rs := loadFixture(t)
	storeDir := filepath.Join(dir, "store")

	// First process: fresh file store.
	st1, err := store.NewFileStore(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	imp1 := pipeline.NewImporter(st1)
	res1, replay1, err := imp1.Run(context.Background(), pipeline.Request{
		BatchID: mock.DefaultBatchID, SourcePath: paths.ImportCSV, Rules: rs, Store: st1,
	})
	if err != nil || replay1 {
		t.Fatalf("first run err=%v replay=%v", err, replay1)
	}
	if len(st1.Records()) != 3 {
		t.Fatalf("first run records=%d want 3", len(st1.Records()))
	}

	// Second process: reopen the same durable store and resubmit the identical
	// file. The ledger must replay and the PK index must stay at 3 rows.
	st2, err := store.NewFileStore(storeDir)
	if err != nil {
		t.Fatal(err)
	}
	imp2 := pipeline.NewImporter(st2)
	res2, replay2, err := imp2.Run(context.Background(), pipeline.Request{
		BatchID: mock.DefaultBatchID, SourcePath: paths.ImportCSV, Rules: rs, Store: st2,
	})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !replay2 {
		t.Fatal("identical resubmission must be replayed from the ledger")
	}
	if res2.AttemptID != res1.AttemptID || res2.Committed != 3 {
		t.Fatalf("replayed result mismatch: attempt=%s committed=%d", res2.AttemptID, res2.Committed)
	}
	if len(st2.Records()) != 3 {
		t.Fatalf("resubmission created %d records, want exactly 3", len(st2.Records()))
	}

	// In-process concurrent duplicate submissions all share one key lock and
	// one ledger; exactly one execution ingests.
	st3 := store.NewMemoryStore()
	imp3 := pipeline.NewImporter(st3)
	const n = 12
	var wg sync.WaitGroup
	replays := make(chan bool, n)
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, replay, err := imp3.Run(context.Background(), pipeline.Request{
				BatchID: mock.DefaultBatchID, SourceBytes: mock.ImportCSVBytes(), Rules: rs, Store: st3,
			})
			if err != nil {
				errs <- err
				return
			}
			replays <- replay
		}()
	}
	wg.Wait()
	close(replays)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent run error: %v", err)
	}
	firstRuns, replaysCount := 0, 0
	for r := range replays {
		if r {
			replaysCount++
		} else {
			firstRuns++
		}
	}
	if firstRuns != 1 || replaysCount != n-1 {
		t.Fatalf("concurrent submissions: first=%d replay=%d, want first=1 replay=%d", firstRuns, replaysCount, n-1)
	}
	if len(st3.Records()) != 3 {
		t.Fatalf("concurrent duplicate submissions produced %d records, want 3", len(st3.Records()))
	}
}

func TestStoreUniquePrimaryKeyBackstop(t *testing.T) {
	st := store.NewMemoryStore()
	rec := model.CommittedRecord{RowKey: "b/a/L2", PrimaryKey: "PK-1"}
	if err := st.CommitRecord(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
	err := st.CommitRecord(context.Background(), model.CommittedRecord{RowKey: "b/a/L3", PrimaryKey: "PK-1"})
	if !errors.Is(err, store.ErrDuplicatePK) {
		t.Fatalf("second commit err = %v, want ErrDuplicatePK", err)
	}
	if len(st.Records()) != 1 {
		t.Fatalf("unique index violated: %d records", len(st.Records()))
	}
}

func TestRuleVersionDecidesWhichRowsAreIsolated(t *testing.T) {
	dir, paths, _ := loadFixture(t)
	v2, err := rules.LoadFile(filepath.Join(dir, mock.RulesV2FileName))
	if err != nil {
		t.Fatal(err)
	}
	st := store.NewMemoryStore()
	imp := pipeline.NewImporter(st)
	res, _, err := imp.Run(context.Background(), pipeline.Request{
		BatchID: mock.DefaultBatchID, SourcePath: paths.ImportCSV, Rules: v2, Store: st,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Quarantined != 4 || res.Rejected != 1 {
		t.Fatalf("v2 counters quarantined=%d rejected=%d, want 4/1", res.Quarantined, res.Rejected)
	}
	iso := isolatedByLine(st.Isolated(mock.DefaultBatchID))
	dup := iso[5]
	if dup.Decision != model.DecisionReject || dup.Issues[0].Kind != model.IssueDuplicatePK {
		t.Fatalf("line 5 under v2 = decision %s issues %+v", dup.Decision, dup.Issues)
	}
	enc := iso[3]
	if enc.Decision != model.DecisionQuarantine || enc.RuleVersion != v2.Version {
		t.Fatalf("encoding line under v2 not quarantined: %+v", enc)
	}
}

func TestRepairRetriesOnlyFailedItemsWithFreshRowNumbers(t *testing.T) {
	dir, paths, rs := loadFixture(t)
	st := store.NewMemoryStore()
	imp := pipeline.NewImporter(st)
	res, _, err := imp.Run(context.Background(), pipeline.Request{
		BatchID:     mock.DefaultBatchID,
		SourcePath:  paths.ImportCSV,
		Rules:       rs,
		Store:       st,
		EvidenceDir: filepath.Join(dir, "evidence"),
	})
	if err != nil {
		t.Fatal(err)
	}
	originIsolated := st.Isolated(mock.DefaultBatchID)
	originRaw := map[int][]byte{}
	for _, item := range originIsolated {
		originRaw[item.LineNo] = append([]byte(nil), item.Raw...)
	}

	fixes, err := repair.ReadFixesFile(paths.FixesCSV, res.Header)
	if err != nil {
		t.Fatalf("ReadFixesFile: %v", err)
	}
	retryPath := filepath.Join(dir, mock.RetryFileName)
	bundle, err := repair.Build(context.Background(), repair.BuildParams{
		BatchID:         mock.DefaultBatchID,
		OriginAttemptID: res.AttemptID,
		Header:          res.Header,
		Rules:           rs,
		Isolated:        originIsolated,
		Fixes:           fixes,
		PKExists: func(pk string) bool {
			_, ok := st.GetRecord(pk)
			return ok
		},
		WritePath: retryPath,
	})
	if err != nil {
		t.Fatalf("Build repair bundle: %v", err)
	}
	if len(bundle.Items) != 5 {
		t.Fatalf("fix items = %d, want 5 (only failed items)", len(bundle.Items))
	}

	// Old physical line numbers {3,5,6,8,9} map to fresh retry lines {2..6}
	// inside a brand-new attempt; no retry row reuses an old row key.
	wantMapping := map[int]int{3: 2, 5: 3, 6: 4, 8: 5, 9: 6}
	seenNewKeys := map[string]bool{}
	for _, item := range bundle.Items {
		wantNew := wantMapping[item.OriginLineNo]
		if item.NewLineNo != wantNew {
			t.Fatalf("origin L%d -> new L%d, want L%d", item.OriginLineNo, item.NewLineNo, wantNew)
		}
		wantKey := model.RowKey(mock.DefaultBatchID, bundle.RetryAttemptID, wantNew)
		if item.NewRowKey != wantKey {
			t.Fatalf("new row key = %s, want %s", item.NewRowKey, wantKey)
		}
		if item.NewAttemptID == res.AttemptID {
			t.Fatal("retry attempt must not reuse the import attempt id/row scope")
		}
		if seenNewKeys[item.NewRowKey] {
			t.Fatalf("duplicate new row key %s", item.NewRowKey)
		}
		seenNewKeys[item.NewRowKey] = true
		if item.RawSHA256 != originIsolatedByLine(originIsolated, item.OriginLineNo).RawSHA256 {
			t.Fatalf("raw checksum linkage lost for origin L%d", item.OriginLineNo)
		}
	}

	retryBytes, err := os.ReadFile(retryPath)
	if err != nil {
		t.Fatal(err)
	}
	if model.SHA256Hex(retryBytes) != bundle.SHA256 {
		t.Fatal("retry file checksum mismatch")
	}
	retryLines := bytes.Split(bytes.TrimSuffix(retryBytes, []byte{'\n'}), []byte{'\n'})
	if len(retryLines) != 6 {
		t.Fatalf("retry.csv physical lines = %d, want header + 5 rows", len(retryLines))
	}

	// Retry imports ONLY the repaired failed items.
	retryRes, replay, err := imp.Run(context.Background(), pipeline.Request{
		BatchID: mock.DefaultBatchID, Purpose: model.PurposeRetry,
		SourcePath: retryPath, Rules: rs, Store: st, EvidenceDir: filepath.Join(dir, "evidence"),
	})
	if err != nil {
		t.Fatalf("retry Run: %v", err)
	}
	if replay || retryRes.Committed != 5 || retryRes.Quarantined != 0 {
		t.Fatalf("retry counters committed=%d quarantined=%d replay=%v", retryRes.Committed, retryRes.Quarantined, replay)
	}

	wantPKs := map[string]bool{
		"FB-0001": true, "FB-0003": true, "FB-0005": true, // original good rows untouched
		"FB-0002": true, "FB-0007": true, "FB-0004": true, "FB-0006": true, "FB-0008": true, // repaired
	}
	if len(st.Records()) != len(wantPKs) {
		t.Fatalf("total store records = %d, want %d", len(st.Records()), len(wantPKs))
	}
	for _, rec := range st.Records() {
		if !wantPKs[rec.PrimaryKey] {
			t.Fatalf("unexpected committed pk %s", rec.PrimaryKey)
		}
	}

	// Mark the origin items resolved through the explicit linkage; the
	// original evidence records stay immutable.
	newOutcome := map[string]model.RowResult{}
	for _, rr := range retryRes.RowResults {
		newOutcome[rr.RowKey] = rr
	}
	for _, item := range bundle.Items {
		rr := newOutcome[item.NewRowKey]
		if rr.Outcome != model.OutcomeCommitted || rr.RecordSHA256 != item.FixedRecordSHA256 {
			t.Fatalf("retry row %s not committed with pinned checksum: %+v", item.NewRowKey, rr)
		}
		if err := st.ResolveIsolated(item.OriginRowKey, retryRes.AttemptID); err != nil {
			t.Fatalf("resolve %s: %v", item.OriginRowKey, err)
		}
	}
	for _, item := range st.Isolated(mock.DefaultBatchID) {
		if item.Status != model.StatusResolved || item.ResolvedBy != retryRes.AttemptID {
			t.Fatalf("origin %s not resolved by retry attempt: status=%s resolvedBy=%s", item.RowKey, item.Status, item.ResolvedBy)
		}
		if !bytes.Equal(item.Raw, originRaw[item.LineNo]) || item.RawSHA256 != model.SHA256Hex(originRaw[item.LineNo]) {
			t.Fatalf("origin evidence for L%d mutated after repair/retry", item.LineNo)
		}
	}
}

func originIsolatedByLine(items []model.IsolatedRecord, lineNo int) model.IsolatedRecord {
	for _, item := range items {
		if item.LineNo == lineNo {
			return item
		}
	}
	return model.IsolatedRecord{}
}
