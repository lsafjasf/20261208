package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"courseanchor/internal/courseanchor"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: courseanchor <demo|build|verify|review|save> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "demo":
		err = runDemo(os.Args[2:])
	case "build":
		err = runBuild(os.Args[2:])
	case "verify":
		err = runVerify(os.Args[2:])
	case "review":
		err = runReview(os.Args[2:])
	case "save":
		err = runSave(os.Args[2:])
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func artifactDir(flags *flag.FlagSet) *string {
	dir := flags.String("out", filepath.Join("artifacts", "courseanchor"), "artifact directory")
	return dir
}

func runDemo(args []string) error {
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	out := artifactDir(flags)
	reset := flags.Bool("reset", true, "clear generated artifacts before the demo")
	if err := flags.Parse(args); err != nil {
		return err
	}
	pkg, err := courseanchor.Demo(*out, *reset)
	if err != nil {
		return err
	}
	failed := 0
	for _, review := range pkg.Reviews {
		if review.Status != courseanchor.ReviewApproved {
			failed++
		}
	}
	fmt.Printf("lock=%s\n", pkg.Course.LockSHA256)
	fmt.Printf("candidates=%d anchor_passed=%t semantic=%s\n",
		len(pkg.Candidates.Candidates), pkg.Report.AllPassed, courseanchor.SemanticStatus)
	fmt.Printf("manual_gate=%s returned=%d saved=%s\n",
		courseanchor.FallbackReview, failed, pkg.Version.VersionID)
	fmt.Printf("artifacts=%s\n", *out)
	return nil
}

func runBuild(args []string) error {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	out := artifactDir(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	course, candidates, report, err := courseanchor.BuildArtifacts(*out)
	if err != nil {
		return err
	}
	fmt.Printf("lock=%s candidates=%d anchor_passed=%t semantic=%s\n",
		course.LockSHA256, len(candidates.Candidates), report.AllPassed, courseanchor.SemanticStatus)
	return nil
}

func runVerify(args []string) error {
	flags := flag.NewFlagSet("verify", flag.ContinueOnError)
	out := artifactDir(flags)
	if err := flags.Parse(args); err != nil {
		return err
	}
	course, candidates, report, err := loadForVerify(*out)
	if err != nil {
		return err
	}
	report, err = courseanchor.VerifyCandidates(course, candidates, time.Now().Format(time.RFC3339))
	if err != nil {
		return err
	}
	if err := courseanchor.WriteJSON(filepath.Join(*out, "anchor-report.json"), report); err != nil {
		return err
	}
	fmt.Printf("all_passed=%t\n", report.AllPassed)
	if !report.AllPassed {
		return fmt.Errorf("anchor verification failed")
	}
	return nil
}

func runReview(args []string) error {
	flags := flag.NewFlagSet("review", flag.ContinueOnError)
	out := artifactDir(flags)
	candidateID := flags.String("candidate", "", "candidate id, for example cand-standard")
	reviewer := flags.String("reviewer", "", "human reviewer name")
	decision := flags.String("decision", courseanchor.ReviewApproved, "approved or rejected")
	reviewID := flags.String("review-id", "", "stable review id")
	segmentsPath := flags.String("segments", "", "JSON array of per-segment manual checks")
	note := flags.String("note", "", "review note")
	at := flags.String("at", "", "RFC3339 review time")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *candidateID == "" || *reviewer == "" || *reviewID == "" {
		return fmt.Errorf("-candidate, -reviewer and -review-id are required")
	}
	atValue := *at
	if atValue == "" {
		atValue = time.Now().Format(time.RFC3339)
	}
	course, candidates, report, err := loadForVerify(*out)
	if err != nil {
		return err
	}
	candidate, ok := courseanchor.FindCandidate(candidates, *candidateID)
	if !ok {
		return fmt.Errorf("unknown candidate %q", *candidateID)
	}
	candidateReport, ok := courseanchor.CandidateReportFor(report.Reports, *candidateID)
	if !ok {
		return fmt.Errorf("no anchor report for %q", *candidateID)
	}

	var segmentReviews []courseanchor.SegmentReview
	if *segmentsPath != "" {
		data, err := os.ReadFile(*segmentsPath)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &segmentReviews); err != nil {
			return fmt.Errorf("parse segment reviews: %w", err)
		}
	}
	review, err := courseanchor.BuildReview(course, candidate, candidateReport, courseanchor.ReviewInput{
		ID:             *reviewID,
		CandidateID:    candidate.ID,
		Reviewer:       *reviewer,
		Decision:       *decision,
		ReviewedAt:     atValue,
		RecordedAt:     time.Now().Format(time.RFC3339),
		Note:           *note,
		SegmentReviews: segmentReviews,
	})
	if err != nil {
		return err
	}

	reviewsPath := filepath.Join(*out, "reviews.json")
	reviews, err := courseanchor.ReadReviews(reviewsPath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	replaced := false
	for i := range reviews {
		if reviews[i].ID == review.ID {
			reviews[i] = review
			replaced = true
			break
		}
	}
	if !replaced {
		reviews = append(reviews, review)
	}
	if err := courseanchor.WriteJSON(reviewsPath, reviews); err != nil {
		return err
	}
	if err := refreshComparison(*out, course, candidates, report, reviews); err != nil {
		return err
	}
	fmt.Printf("review=%s status=%s complete=%t blocking=%v\n",
		review.ID, review.Status, review.Complete, review.BlockingSegmentIDs)
	return nil
}

func runSave(args []string) error {
	flags := flag.NewFlagSet("save", flag.ContinueOnError)
	out := artifactDir(flags)
	reviewID := flags.String("review", "", "approved review id")
	at := flags.String("at", "", "RFC3339 save time")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *reviewID == "" {
		return fmt.Errorf("-review is required")
	}
	atValue := *at
	if atValue == "" {
		atValue = time.Now().Format(time.RFC3339)
	}
	course, candidates, report, err := loadForVerify(*out)
	if err != nil {
		return err
	}
	reviews, err := courseanchor.ReadReviews(filepath.Join(*out, "reviews.json"))
	if err != nil {
		return err
	}
	review, ok := courseanchor.FindReview(reviews, *reviewID)
	if !ok {
		return fmt.Errorf("unknown review %q", *reviewID)
	}
	if review.VersionID != nil {
		return fmt.Errorf("review %q already saved as %s", review.ID, *review.VersionID)
	}
	candidate, ok := courseanchor.FindCandidate(candidates, review.CandidateID)
	if !ok {
		return fmt.Errorf("unknown candidate %q", review.CandidateID)
	}
	candidateReport, ok := courseanchor.CandidateReportFor(report.Reports, review.CandidateID)
	if !ok {
		return fmt.Errorf("no anchor report for %q", review.CandidateID)
	}
	version, err := courseanchor.SaveVersion(*out, course, candidate, candidateReport, review, atValue)
	if err != nil {
		return err
	}
	for i := range reviews {
		if reviews[i].ID == review.ID {
			reviews[i].VersionID = version.Review.VersionID
		}
	}
	if err := courseanchor.WriteJSON(filepath.Join(*out, "reviews.json"), reviews); err != nil {
		return err
	}
	if err := refreshComparison(*out, course, candidates, report, reviews); err != nil {
		return err
	}
	fmt.Printf("saved=%s reviewer=%s review=%s\n", version.VersionID, version.Reviewer, version.ReviewID)
	return nil
}

func refreshComparison(outDir string, course courseanchor.Course, candidates courseanchor.CandidateSet, report courseanchor.AnchorReport, reviews []courseanchor.Review) error {
	if err := courseanchor.WriteText(filepath.Join(outDir, "comparison.md"), courseanchor.RenderMarkdown(course, candidates, report, reviews)); err != nil {
		return err
	}
	return courseanchor.WriteText(filepath.Join(outDir, "comparison.html"), courseanchor.RenderHTML(course, candidates, report, reviews))
}

func loadForVerify(outDir string) (courseanchor.Course, courseanchor.CandidateSet, courseanchor.AnchorReport, error) {
	course, err := courseanchor.ReadCourse(filepath.Join(outDir, "course.json"))
	if err != nil {
		return courseanchor.Course{}, courseanchor.CandidateSet{}, courseanchor.AnchorReport{}, err
	}
	candidates, err := courseanchor.ReadCandidates(filepath.Join(outDir, "candidates.json"))
	if err != nil {
		return courseanchor.Course{}, courseanchor.CandidateSet{}, courseanchor.AnchorReport{}, err
	}
	report, err := courseanchor.ReadReports(filepath.Join(outDir, "anchor-report.json"))
	if err != nil {
		return courseanchor.Course{}, courseanchor.CandidateSet{}, courseanchor.AnchorReport{}, err
	}
	return course, candidates, report, nil
}
