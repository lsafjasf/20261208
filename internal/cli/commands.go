package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"archiveentity/internal/archive"
	"archiveentity/internal/candidates"
	"archiveentity/internal/mockdata"
	"archiveentity/internal/model"
)

func cmdInit(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{})
	if err != nil {
		return err
	}
	if len(p.Pos) != 0 {
		return fmt.Errorf("init takes no arguments")
	}
	st, err := svc.Init()
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "initialized %s (schema=%s, revisions=%d)\n", svc.Store.Path, st.Schema, len(st.Revisions))
	return nil
}

func cmdImport(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{"json": {}})
	if err != nil {
		return err
	}
	if len(p.Pos) != 1 {
		return fmt.Errorf("import requires exactly one fixture file (or - for stdin)")
	}
	raw, label, err := readInput(p.Pos[0])
	if err != nil {
		return err
	}
	res, err := svc.Import(raw, label)
	if err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, res)
	}
	printImportResult(w, res)
	return nil
}

func cmdReplay(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{"json": {}})
	if err != nil {
		return err
	}
	if len(p.Pos) > 1 {
		return fmt.Errorf("replay takes at most one fixture file")
	}
	raw := mockdata.ReplayJSON
	label := "mock:" + mockdata.ReplayName
	if len(p.Pos) == 1 {
		raw, label, err = readInput(p.Pos[0])
		if err != nil {
			return err
		}
	}
	res, err := svc.Import(raw, label)
	if err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, res)
	}
	printImportResult(w, res)
	return nil
}

func readInput(path string) ([]byte, string, error) {
	if path == "-" {
		raw, err := io.ReadAll(os.Stdin)
		return raw, "stdin", err
	}
	raw, err := os.ReadFile(path)
	return raw, path, err
}

func cmdRecords(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{
		"kind": {value: true}, "name": {value: true}, "json": {},
	})
	if err != nil {
		return err
	}
	if len(p.Pos) != 0 {
		return fmt.Errorf("records takes no positional arguments")
	}
	kind, name := p.one("kind"), p.one("name")
	if kind != "" && !model.ValidKind(kind) {
		return fmt.Errorf("--kind must be person or place")
	}
	var out []model.Record
	_, err = svc.Query("records", kind+"|"+name, map[string]string{"kind": kind, "name": name}, func(st *model.State) error {
		for _, r := range st.Records {
			if kind != "" && r.Kind != kind {
				continue
			}
			if name != "" && r.NormalizedName != model.NormalizeName(name) {
				continue
			}
			out = append(out, r)
		}
		model.SortRecords(out)
		return nil
	})
	if err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, out)
	}
	printRecords(w, out)
	return nil
}

func cmdEntities(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{
		"status": {value: true}, "kind": {value: true}, "name": {value: true}, "json": {},
	})
	if err != nil {
		return err
	}
	if len(p.Pos) != 0 {
		return fmt.Errorf("entities takes no positional arguments")
	}
	status := p.one("status")
	if status == "" {
		status = "active"
	}
	switch status {
	case "active", "merged", "split", "all":
	default:
		return fmt.Errorf("--status must be active, merged, split or all")
	}
	kind, name := p.one("kind"), p.one("name")
	if kind != "" && !model.ValidKind(kind) {
		return fmt.Errorf("--kind must be person or place")
	}
	var out []EntitySummary
	_, err = svc.Query("entities", status+"|"+kind+"|"+name, map[string]string{
		"status": status, "kind": kind, "name": name,
	}, func(st *model.State) error {
		var err error
		out, err = summaries(st, status, kind, name)
		return err
	})
	if err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, out)
	}
	printEntitySummaries(w, out)
	return nil
}

func summaries(st *model.State, status, kind, name string) ([]EntitySummary, error) {
	var out []EntitySummary
	for _, e := range st.Entities {
		if status != "all" && string(e.Status) != status {
			continue
		}
		if kind != "" && e.Kind != kind {
			continue
		}
		if name != "" && !entityHasName(st, e, model.NormalizeName(name)) {
			continue
		}
		sum, err := summarize(st, e)
		if err != nil {
			return nil, err
		}
		out = append(out, sum)
	}
	return out, nil
}

func entityHasName(st *model.State, e model.Entity, normalized string) bool {
	for _, rid := range e.RecordIDs {
		if r, ok := st.RecordByID(rid); ok && r.NormalizedName == normalized {
			return true
		}
	}
	return false
}

func cmdCandidates(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{
		"kind": {value: true}, "name": {value: true}, "json": {},
	})
	if err != nil {
		return err
	}
	if len(p.Pos) != 0 {
		return fmt.Errorf("candidates takes no positional arguments")
	}
	kind, name := p.one("kind"), p.one("name")
	if kind != "" && !model.ValidKind(kind) {
		return fmt.Errorf("--kind must be person or place")
	}
	var out []candidates.Candidate
	_, err = svc.Query("candidates", kind+"|"+name, map[string]string{"kind": kind, "name": name}, func(st *model.State) error {
		out = candidates.Generate(st, candidates.Filter{Kind: kind, Name: name})
		return nil
	})
	if err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, out)
	}
	printCandidates(w, out)
	return nil
}

func cmdShow(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{"json": {}})
	if err != nil {
		return err
	}
	if len(p.Pos) != 1 {
		return fmt.Errorf("show requires exactly one entity id")
	}
	var view model.EntityView
	_, err = svc.Query("show", p.Pos[0], map[string]string{"entity": p.Pos[0]}, func(st *model.State) error {
		var err error
		view, err = st.ExpandEntity(p.Pos[0])
		return err
	})
	if err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, view)
	}
	printEntityView(w, view)
	return nil
}

func cmdMerge(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{
		"label": {value: true}, "id": {value: true},
		"basis": {value: true, repeat: true}, "cite": {value: true, repeat: true}, "json": {},
	})
	if err != nil {
		return err
	}
	if len(p.Pos) < 2 {
		return fmt.Errorf("merge requires at least two entity ids")
	}
	ev := archive.EvidenceInput{Basis: p.many("basis"), Citations: p.many("cite")}
	child, err := svc.Merge(p.Pos, p.one("label"), p.one("id"), ev)
	if err != nil {
		return err
	}
	var view model.EntityView
	if err := svc.Store.Read(func(st *model.State) error {
		view, err = st.ExpandEntity(child.ID)
		return err
	}); err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, view)
	}
	fmt.Fprintf(w, "merged into %s (revision %s)\n\n", child.ID, child.RevisionID)
	printEntityView(w, view)
	return nil
}

func cmdSplit(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{
		"restore": {}, "extract": {value: true}, "label": {value: true}, "id": {value: true},
		"basis": {value: true, repeat: true}, "cite": {value: true, repeat: true}, "json": {},
	})
	if err != nil {
		return err
	}
	if len(p.Pos) != 1 {
		return fmt.Errorf("split requires exactly one entity id")
	}
	entityID := p.Pos[0]
	restore := p.Bools["restore"]
	extract := p.one("extract")
	if restore == (extract != "") {
		return fmt.Errorf("choose exactly one of --restore or --extract")
	}
	ev := archive.EvidenceInput{Basis: p.many("basis"), Citations: p.many("cite")}
	if restore {
		parents, err := svc.SplitRestore(entityID, ev)
		if err != nil {
			return err
		}
		var views []model.EntityView
		if err := svc.Store.Read(func(st *model.State) error {
			for _, e := range parents {
				v, err := st.ExpandEntity(e.ID)
				if err != nil {
					return err
				}
				views = append(views, v)
			}
			return nil
		}); err != nil {
			return err
		}
		if p.Bools["json"] {
			return writeJSON(w, map[string]any{"split": entityID, "restored": views})
		}
		fmt.Fprintf(w, "restored %d parent entities from %s\n\n", len(views), entityID)
		for _, v := range views {
			printEntityView(w, v)
			fmt.Fprintln(w)
		}
		return nil
	}
	records := splitList(extract)
	child, err := svc.SplitExtract(entityID, records, p.one("label"), p.one("id"), ev)
	if err != nil {
		return err
	}
	var view model.EntityView
	if err := svc.Store.Read(func(st *model.State) error {
		view, err = st.ExpandEntity(child.ID)
		return err
	}); err != nil {
		return err
	}
	if p.Bools["json"] {
		return writeJSON(w, view)
	}
	fmt.Fprintf(w, "created %s from %s (revision %s)\n\n", child.ID, entityID, child.RevisionID)
	printEntityView(w, view)
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func cmdHistory(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{
		"entity": {value: true}, "limit": {value: true}, "json": {},
	})
	if err != nil {
		return err
	}
	if len(p.Pos) != 0 {
		return fmt.Errorf("history takes no positional arguments")
	}
	entity := p.one("entity")
	var out []model.Revision
	_, err = svc.Query("history", entity, map[string]string{"entity": entity}, func(st *model.State) error {
		for _, r := range st.Revisions {
			if entity != "" && !revisionTouches(r, entity) {
				continue
			}
			out = append(out, r)
		}
		return nil
	})
	if err != nil {
		return err
	}
	out = tailRevisions(out, p.one("limit"))
	if p.Bools["json"] {
		return writeJSON(w, out)
	}
	printRevisions(w, out)
	return nil
}

func cmdAccess(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{"limit": {value: true}, "json": {}})
	if err != nil {
		return err
	}
	if len(p.Pos) != 0 {
		return fmt.Errorf("access takes no positional arguments")
	}
	var out []model.AccessEvent
	_, err = svc.Query("access", "access-log", map[string]string{}, func(st *model.State) error {
		out = append(out, st.Access...)
		return nil
	})
	if err != nil {
		return err
	}
	out = tailAccess(out, p.one("limit"))
	if p.Bools["json"] {
		return writeJSON(w, out)
	}
	printAccess(w, out)
	return nil
}

func cmdVerify(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{"json": {}})
	if err != nil {
		return err
	}
	if len(p.Pos) != 0 {
		return fmt.Errorf("verify takes no positional arguments")
	}
	var st *model.State
	st, err = svc.Query("verify", "archive", map[string]string{}, func(st *model.State) error {
		if err := model.VerifyState(st); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	result := VerifyResult{
		OK:             true,
		Fingerprint:    model.Fingerprint(st),
		Revisions:      len(st.Revisions),
		AccessEvents:   len(st.Access),
		Records:        len(st.Records),
		Entities:       len(st.Entities),
		ActiveEntities: countStatus(st, model.StatusActive),
	}
	if p.Bools["json"] {
		return writeJSON(w, result)
	}
	fmt.Fprintf(w, "OK  revisions=%d access=%d records=%d entities=%d active=%d fingerprint=%s\n",
		result.Revisions, result.AccessEvents, result.Records, result.Entities, result.ActiveEntities, result.Fingerprint)
	return nil
}

func cmdExport(svc *archive.Service, args []string, w io.Writer) error {
	p, err := parseFlags(args, map[string]flagSpec{})
	if err != nil {
		return err
	}
	if len(p.Pos) != 1 {
		return fmt.Errorf("export requires exactly one output file")
	}
	fp, err := svc.Export(p.Pos[0])
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "exported %s fingerprint=%s\n", p.Pos[0], fp)
	return nil
}

func tailRevisions(in []model.Revision, limit string) []model.Revision {
	n := parseLimit(limit)
	if n > 0 && len(in) > n {
		return in[len(in)-n:]
	}
	return in
}

func tailAccess(in []model.AccessEvent, limit string) []model.AccessEvent {
	n := parseLimit(limit)
	if n > 0 && len(in) > n {
		return in[len(in)-n:]
	}
	return in
}

func countStatus(st *model.State, status model.EntityStatus) int {
	n := 0
	for _, e := range st.Entities {
		if e.Status == status {
			n++
		}
	}
	return n
}
