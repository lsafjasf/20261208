// Package cli wires the pipeline, repair, manifest, mock and file store into
// the batchimport command. Run is kept side-effect-bound to the provided
// writers so the end-to-end flow can be tested in-process.
package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/lsafjasf/20261208/internal/manifest"
	"github.com/lsafjasf/20261208/internal/mock"
	"github.com/lsafjasf/20261208/internal/model"
	"github.com/lsafjasf/20261208/internal/pipeline"
	"github.com/lsafjasf/20261208/internal/rules"
	"github.com/lsafjasf/20261208/internal/store"
)

// Options are the shared path defaults for the demo workspace layout.
type Options struct {
	Root        string
	BatchID     string
	BatchDir    string
	ManifestDir string
	EvidenceDir string
	StoreDir    string
	RulesPath   string
	FixesPath   string
	RetryPath   string
	ImportPath  string
}

// DefaultOptions returns the workspace-relative layout used by scripts/demo.sh.
func DefaultOptions() Options {
	batchDir := filepath.Join("testdata", "batches", "20261208")
	return Options{
		Root:        ".",
		BatchID:     mock.DefaultBatchID,
		BatchDir:    batchDir,
		ManifestDir: filepath.Join("artifacts", "batches"),
		EvidenceDir: filepath.Join("artifacts", "quarantine"),
		StoreDir:    filepath.Join("artifacts", "state", "store"),
		RulesPath:   filepath.Join(batchDir, mock.RulesFileName),
		FixesPath:   filepath.Join(batchDir, mock.FixesFileName),
		RetryPath:   filepath.Join(batchDir, mock.RetryFileName),
		ImportPath:  filepath.Join(batchDir, mock.ImportFileName),
	}
}

// Run dispatches one CLI invocation.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printUsage(stdout)
		return nil
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "mock":
		return runMock(rest, stdout, stderr)
	case "import":
		return runImport(ctx, rest, stdout, stderr)
	case "repair":
		return runRepair(ctx, rest, stdout, stderr)
	case "retry":
		return runRetry(ctx, rest, stdout, stderr)
	case "verify":
		return runVerify(rest, stdout, stderr)
	case "-h", "--help", "help":
		printUsage(stdout)
		return nil
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", cmd)
		printUsage(stderr)
		return fmt.Errorf("unknown command %q", cmd)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "batchimport - fault-tolerant batch import with raw-byte quarantine and failed-only repair")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "usage: batchimport <command> [flags]")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  mock     regenerate deterministic mock batch (bad encoding + duplicate PK)")
	fmt.Fprintln(w, "  import   import import.csv row-by-row; commit good rows, isolate bad rows")
	fmt.Fprintln(w, "  repair   build retry.csv from open quarantine items + fixes.csv (fresh row numbers)")
	fmt.Fprintln(w, "  retry    import only the repaired failed items as a new attempt")
	fmt.Fprintln(w, "  verify   recompute manifest seal and all artifact checksums")
}

func commonFlags(fs *flag.FlagSet, o *Options) {
	fs.StringVar(&o.Root, "root", o.Root, "workspace root used to resolve manifest-relative paths")
	fs.StringVar(&o.BatchID, "batch-id", o.BatchID, "pinned batch id")
	fs.StringVar(&o.BatchDir, "batch-dir", o.BatchDir, "directory containing import.csv/rules.json/fixes.csv")
	fs.StringVar(&o.ManifestDir, "manifest-dir", o.ManifestDir, "directory for <batch-id>.json manifests")
	fs.StringVar(&o.EvidenceDir, "evidence-dir", o.EvidenceDir, "directory for preserved raw-byte evidence")
	fs.StringVar(&o.StoreDir, "store-dir", o.StoreDir, "durable JSON store directory")
	fs.StringVar(&o.RulesPath, "rules", o.RulesPath, "rule version JSON file")
	fs.StringVar(&o.FixesPath, "fixes", o.FixesPath, "operator repair instructions CSV")
	fs.StringVar(&o.RetryPath, "retry", o.RetryPath, "generated failed-only retry CSV path")
	fs.StringVar(&o.ImportPath, "import", o.ImportPath, "source import CSV path")
}

func parseFlags(name string, args []string, o *Options, stderr io.Writer) (*flag.FlagSet, error) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	commonFlags(fs, o)
	if err := fs.Parse(args); err != nil {
		return fs, err
	}
	return fs, nil
}

func runMock(args []string, stdout, stderr io.Writer) error {
	o := DefaultOptions()
	fs, err := parseFlags("mock", args, &o, stderr)
	if err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("mock: unexpected positional arguments %v", fs.Args())
	}
	paths, err := mock.WriteBatch(o.BatchDir)
	if err != nil {
		return err
	}
	importSHA := hashFileOrEmpty(paths.ImportCSV)
	fmt.Fprintf(stdout, "mock batch written to %s\n", o.BatchDir)
	fmt.Fprintf(stdout, "  import.csv     sha256:%s\n", importSHA)
	fmt.Fprintf(stdout, "  rules.json     version=%s\n", mock.RulesV1().Version)
	fmt.Fprintf(stdout, "  rules-v2.json  version=%s (duplicate PK -> reject)\n", mock.RulesV2().Version)
	fixLines := bytes.Count(mock.FixesCSVBytes(), []byte{'\n'}) - 1
	fmt.Fprintf(stdout, "  fixes.csv      %d repair instructions\n", fixLines)
	fmt.Fprintf(stdout, "reproduces: invalid UTF-8/GBK raw bytes at origin lines 3 and 6; duplicate PK FB-0001 at line 5\n")
	return nil
}

func runImport(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	o := DefaultOptions()
	fs, err := parseFlags("import", args, &o, stderr)
	if err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("import: unexpected positional arguments %v", fs.Args())
	}
	rs, err := rules.LoadFile(o.RulesPath)
	if err != nil {
		return fmt.Errorf("import: load rules: %w", err)
	}
	st, err := store.NewFileStore(o.StoreDir)
	if err != nil {
		return fmt.Errorf("import: open store: %w", err)
	}
	imp := pipeline.NewImporter(st)
	res, replayed, err := imp.Run(ctx, pipeline.Request{
		BatchID:     o.BatchID,
		Purpose:     model.PurposeImport,
		SourcePath:  o.ImportPath,
		SourceName:  filepath.Base(o.ImportPath),
		Rules:       rs,
		Store:       st,
		EvidenceDir: o.EvidenceDir,
	})
	if err != nil {
		return err
	}

	manifestPath := filepath.Join(o.ManifestDir, o.BatchID+".json")
	m, err := loadOrNewManifest(manifestPath, o.BatchID, rs.Version, rs.PrimaryKey)
	if err != nil {
		return err
	}
	rootAbs := absOrDot(o.Root)
	m.Source.BatchDir = relToRoot(rootAbs, o.BatchDir)
	m.Source.ImportFile = relToRoot(rootAbs, o.ImportPath)
	m.Source.ImportSHA256 = res.SourceSHA256
	m.Source.RulesFile = relToRoot(rootAbs, o.RulesPath)
	m.Source.RulesSHA256 = hashFileOrEmpty(o.RulesPath)
	m.Checksums.RulesJSON = m.Source.RulesSHA256
	m.RuleVersion = rs.Version
	m.PrimaryKey = rs.PrimaryKey
	m.UpsertAttempt(res)
	mergeEvidenceChecksums(m, res.RowResults, rootAbs)
	if err := m.Save(manifestPath); err != nil {
		return fmt.Errorf("import: write manifest: %w", err)
	}

	printAttemptSummary(stdout, "import", res, replayed, manifestPath)
	return nil
}

func loadOrNewManifest(path, batchID, ruleVersion, primaryKey string) (*manifest.Manifest, error) {
	m, err := manifest.Load(path)
	if err == nil {
		return m, nil
	}
	if !os.IsNotExist(err) {
		return nil, err
	}
	return manifest.New(batchID, ruleVersion, primaryKey), nil
}

func mergeEvidenceChecksums(m *manifest.Manifest, rows []model.RowResult, rootAbs string) {
	if m.Checksums.RawEvidence == nil {
		m.Checksums.RawEvidence = map[string]string{}
	}
	for _, rr := range rows {
		if rr.EvidencePath == "" {
			continue
		}
		key := relToRoot(rootAbs, rr.EvidencePath)
		m.Checksums.RawEvidence[key] = rr.RawSHA256
	}
}

func printAttemptSummary(w io.Writer, label string, res *model.BatchResult, replayed bool, manifestPath string) {
	fmt.Fprintf(w, "%s batch=%s attempt=%s rule=%s replayed=%v\n", label, res.BatchID, res.AttemptID, res.RuleVersion, replayed)
	fmt.Fprintf(w, "  source=%s sha256:%s\n", res.SourceName, res.SourceSHA256)
	fmt.Fprintf(w, "  rows=%d committed=%d quarantined=%d rejected=%d\n", res.TotalRows, res.Committed, res.Quarantined, res.Rejected)
	for _, rr := range res.RowResults {
		switch rr.Outcome {
		case model.OutcomeCommitted:
			fmt.Fprintf(w, "  L%-3d %-10s committed   pk=%s checksum=%s\n", rr.LineNo, rowTag(rr), rr.PrimaryKey, short(rr.RecordSHA256))
		case model.OutcomeQuarantined:
			kind := ""
			if len(rr.Issues) > 0 {
				kind = string(rr.Issues[0].Kind)
			}
			fmt.Fprintf(w, "  L%-3d %-10s quarantine  pk=%-10s issue=%s raw=%s\n", rr.LineNo, rowTag(rr), rr.PrimaryKey, kind, short(rr.RawSHA256))
		case model.OutcomeRejected:
			kind := ""
			if len(rr.Issues) > 0 {
				kind = string(rr.Issues[0].Kind)
			}
			fmt.Fprintf(w, "  L%-3d %-10s rejected    pk=%-10s issue=%s\n", rr.LineNo, rowTag(rr), rr.PrimaryKey, kind)
		}
	}
	fmt.Fprintf(w, "  manifest=%s\n", manifestPath)
}

func rowTag(rr model.RowResult) string {
	return fmt.Sprintf("seq-%d", rr.Seq)
}

func short(s string) string {
	if len(s) <= 12 {
		return s
	}
	return s[:12]
}

func hashFileOrEmpty(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func absOrDot(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return "."
}

func relToRoot(rootAbs, path string) string {
	if !filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	if rel, err := filepath.Rel(rootAbs, path); err == nil && !filepath.IsAbs(rel) {
		return filepath.ToSlash(rel)
	}
	return filepath.ToSlash(path)
}
