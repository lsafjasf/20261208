package main

import (
	"fmt"
	"strings"

	"attribution/internal/mockdata"
	"attribution/internal/service"
)

func runConfirm(args []string) error {
	fs := newFlagSet("confirm")
	dataDir := fs.String("data-dir", mockdata.DataDir, "artifact data directory")
	caseID := fs.String("case", "", "case id (e.g. CASE-2026-12-06_gmv)")
	cause := fs.String("cause", "", "cause: late_data|caliber_adjustment|business_fluctuation|unresolved")
	evidence := fs.String("evidence", "", "comma-separated evidence ids")
	reviewer := fs.String("reviewer", "cli", "reviewer name")
	note := fs.String("note", "CLI gate check", "human note")
	nowFlag := fs.String("now", "", "confirmation clock RFC3339 (default: now)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *caseID == "" || *cause == "" || *evidence == "" {
		return fmt.Errorf("--case, --cause and --evidence are required")
	}
	now, err := parseNow(*nowFlag)
	if err != nil {
		return err
	}
	ids := []string{}
	for _, id := range strings.Split(*evidence, ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}

	svc, _, err := openService(*dataDir)
	if err != nil {
		return err
	}
	defer svc.Close()

	conf, c, err := svc.Confirm(service.ConfirmOptions{
		CaseID: *caseID, Cause: *cause, EvidenceIDs: ids,
		Reviewer: *reviewer, Note: *note, At: now,
	})
	if err != nil {
		return err
	}
	if conf.Accepted {
		fmt.Printf("ACCEPTED %s for %s cause=%s seq=%d case_status=%s qualifying=%v\n",
			conf.ConfirmationID, conf.CaseID, conf.RequestedCause, conf.ExplanationSeq,
			c.Status, conf.QualifyingEvidenceIDs)
	} else {
		fmt.Printf("REJECTED %s for %s cause=%s case_status=%s\n",
			conf.ConfirmationID, conf.CaseID, conf.RequestedCause, c.Status)
		for _, g := range conf.Gaps {
			fmt.Printf("  gap: %s\n", g)
		}
	}
	for _, chk := range conf.GateChecks {
		fmt.Printf("  gate %s: found=%v window=%v source=%v both=%v (%s)\n",
			chk.EvidenceID, chk.Found, chk.WindowHit, chk.SourceHit, chk.BothHit, chk.Reason)
	}
	return nil
}
