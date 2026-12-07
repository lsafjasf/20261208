package cli

import (
	"context"
	"fmt"
	"io"
	"path/filepath"

	"github.com/lsafjasf/20261208/internal/manifest"
	"github.com/lsafjasf/20261208/internal/model"
	"github.com/lsafjasf/20261208/internal/pipeline"
	"github.com/lsafjasf/20261208/internal/repair"
	"github.com/lsafjasf/20261208/internal/rules"
	"github.com/lsafjasf/20261208/internal/store"
)

func runRepair(_ context.Context, args []string, stdout, stderr io.Writer) error {
	o := DefaultOptions()
	fs, err := parseFlags("repair", args, &o, stderr)
	if err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("repair: unexpected positional arguments %v", fs.Args())
	}
	manifestPath := filepath.Join(o.ManifestDir, o.BatchID+".json")
	m, err := manifest.Load(manifestPath)
	if err != nil {
		return fmt.Errorf("repair: load batch manifest (run import first): %w", err)
	}
	rs, err := rules.LoadFile(o.RulesPath)
	if err != nil {
		return fmt.Errorf("repair: load rules: %w", err)
	}
	st, err := store.NewFileStore(o.StoreDir)
	if err != nil {
		return fmt.Errorf("repair: open store: %w", err)
	}

	importAttempt := findImportAttempt(m)
	if importAttempt == nil {
		return fmt.Errorf("repair: manifest %s has no import attempt", manifestPath)
	}
	fixes, err := repair.ReadFixesFile(o.FixesPath, importAttempt.Header)
	if err != nil {
		return fmt.Errorf("repair: read fixes: %w", err)
	}
	isolated := st.Isolated(o.BatchID)
	bundle, err := repair.Build(context.Background(), repair.BuildParams{
		BatchID:         o.BatchID,
		OriginAttemptID: importAttempt.AttemptID,
		Header:          importAttempt.Header,
		Rules:           rs,
		Isolated:        isolated,
		Fixes:           fixes,
		PKExists: func(pk string) bool {
			_, ok := st.GetRecord(pk)
			return ok
		},
		WritePath: o.RetryPath,
	})
	if err != nil {
		return err
	}

	rootAbs := absOrDot(o.Root)
	m.Source.FixesFile = relToRoot(rootAbs, o.FixesPath)
	m.Source.FixesSHA256 = hashFileOrEmpty(o.FixesPath)
	m.Source.RetryFile = relToRoot(rootAbs, o.RetryPath)
	m.Source.RetrySHA256 = bundle.SHA256
	m.Checksums.FixesCSV = m.Source.FixesSHA256
	m.Checksums.RetryCSV = bundle.SHA256
	m.Fixes = bundle.Items
	m.RuleVersion = rs.Version
	if err := m.Save(manifestPath); err != nil {
		return fmt.Errorf("repair: save manifest: %w", err)
	}

	fmt.Fprintf(stdout, "repair batch=%s origin_attempt=%s retry_attempt=%s\n", o.BatchID, bundle.OriginAttemptID, bundle.RetryAttemptID)
	fmt.Fprintf(stdout, "  retry file=%s sha256:%s\n", m.Source.RetryFile, bundle.SHA256)
	fmt.Fprintf(stdout, "  repaired %d failed item(s); fresh retry row numbers assigned:\n", len(bundle.Items))
	for _, item := range bundle.Items {
		fmt.Fprintf(stdout, "  origin L%-3d (%s pk=%-10s raw=%s) -> retry L%-3d (%s pk=%s fixed=%s)\n",
			item.OriginLineNo, item.OriginRowKey, item.PrimaryKeyBefore, short(item.RawSHA256),
			item.NewLineNo, item.NewRowKey, item.PrimaryKeyAfter, short(item.FixedRecordSHA256))
	}
	fmt.Fprintf(stdout, "  manifest=%s\n", manifestPath)
	return nil
}

func runRetry(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	o := DefaultOptions()
	fs, err := parseFlags("retry", args, &o, stderr)
	if err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("retry: unexpected positional arguments %v", fs.Args())
	}
	manifestPath := filepath.Join(o.ManifestDir, o.BatchID+".json")
	m, err := manifest.Load(manifestPath)
	if err != nil {
		return fmt.Errorf("retry: load batch manifest (run repair first): %w", err)
	}
	rs, err := rules.LoadFile(o.RulesPath)
	if err != nil {
		return fmt.Errorf("retry: load rules: %w", err)
	}
	st, err := store.NewFileStore(o.StoreDir)
	if err != nil {
		return fmt.Errorf("retry: open store: %w", err)
	}

	imp := pipeline.NewImporter(st)
	res, replayed, err := imp.Run(ctx, pipeline.Request{
		BatchID:     o.BatchID,
		Purpose:     model.PurposeRetry,
		SourcePath:  o.RetryPath,
		SourceName:  filepath.Base(o.RetryPath),
		Rules:       rs,
		Store:       st,
		EvidenceDir: o.EvidenceDir,
	})
	if err != nil {
		return err
	}
	m.UpsertAttempt(res)
	m.Source.RetrySHA256 = res.SourceSHA256
	m.Checksums.RetryCSV = res.SourceSHA256
	mergeEvidenceChecksums(m, res.RowResults, absOrDot(o.Root))

	byNewRowKey := map[string]model.RowResult{}
	for _, rr := range res.RowResults {
		byNewRowKey[rr.RowKey] = rr
	}
	for i := range m.Fixes {
		fix := &m.Fixes[i]
		rr, ok := byNewRowKey[fix.NewRowKey]
		if !ok {
			continue
		}
		fix.RetryOutcome = string(rr.Outcome)
		if rr.Outcome == model.OutcomeCommitted {
			fix.RetryRecordSHA = rr.RecordSHA256
			if err := st.ResolveIsolated(fix.OriginRowKey, res.AttemptID); err != nil {
				return fmt.Errorf("retry: resolve quarantine %s: %w", fix.OriginRowKey, err)
			}
		}
	}
	if err := m.Save(manifestPath); err != nil {
		return fmt.Errorf("retry: save manifest: %w", err)
	}

	printAttemptSummary(stdout, "retry", res, replayed, manifestPath)
	for _, fix := range m.Fixes {
		fmt.Fprintf(stdout, "  fix %s -> %s outcome=%s\n", fix.OriginRowKey, fix.NewRowKey, fix.RetryOutcome)
	}
	return nil
}

func runVerify(args []string, stdout, stderr io.Writer) error {
	o := DefaultOptions()
	fs, err := parseFlags("verify", args, &o, stderr)
	if err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("verify: unexpected positional arguments %v", fs.Args())
	}
	manifestPath := filepath.Join(o.ManifestDir, o.BatchID+".json")
	m, err := manifest.Verify(manifestPath, manifest.VerifyOptions{Root: absOrDot(o.Root)})
	if err != nil {
		return fmt.Errorf("verify failed: %w", err)
	}
	if err := verifyStoreAgainstManifest(m, o.StoreDir, stdout); err != nil {
		return fmt.Errorf("verify failed: %w", err)
	}
	evidenceCount := len(m.Checksums.RawEvidence)
	fmt.Fprintf(stdout, "verify OK batch=%s rule=%s seal=ok\n", m.BatchID, m.RuleVersion)
	fmt.Fprintf(stdout, "  attempts=%d fixes=%d raw_evidence=%d\n", len(m.Attempts), len(m.Fixes), evidenceCount)
	fmt.Fprintf(stdout, "  manifest=%s\n", manifestPath)
	return nil
}

func findImportAttempt(m *manifest.Manifest) *model.BatchResult {
	for _, a := range m.Attempts {
		if a.Purpose == model.PurposeImport {
			return a
		}
	}
	return nil
}

// verifyStoreAgainstManifest checks that every committed row recorded in the
// manifest is actually present in the durable store with the same checksum.
func verifyStoreAgainstManifest(m *manifest.Manifest, storeDir string, w io.Writer) error {
	st, err := store.NewFileStore(storeDir)
	if err != nil {
		return err
	}
	records := st.Records()
	if len(records) == 0 {
		return fmt.Errorf("store at %s has no committed records", storeDir)
	}
	byKey := map[string]model.CommittedRecord{}
	for _, rec := range records {
		byKey[rec.RowKey] = rec
	}
	committed := 0
	for _, attempt := range m.Attempts {
		for _, rr := range attempt.RowResults {
			if rr.Outcome != model.OutcomeCommitted {
				continue
			}
			committed++
			rec, ok := byKey[rr.RowKey]
			if !ok {
				return fmt.Errorf("committed row %s missing from store", rr.RowKey)
			}
			if rec.RecordSHA256 != rr.RecordSHA256 {
				return fmt.Errorf("record checksum mismatch for %s", rr.RowKey)
			}
		}
	}
	fmt.Fprintf(w, "  store records=%d manifest committed rows=%d\n", len(records), committed)
	return nil
}
