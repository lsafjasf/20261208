package courseanchor

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var (
	numberPattern   = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)
	citationPattern = regexp.MustCompile(`\[[0-9]+\]`)
)

func VerifyCandidates(course Course, set CandidateSet, checkedAt string) (AnchorReport, error) {
	if err := ValidateCourse(course); err != nil {
		return AnchorReport{}, err
	}
	if set.CourseID != course.CourseID {
		return AnchorReport{}, fmt.Errorf("candidate set belongs to %q, not %q", set.CourseID, course.CourseID)
	}

	report := AnchorReport{
		SchemaVersion:    SchemaVersion,
		CourseID:         course.CourseID,
		CourseLockSHA256: course.LockSHA256,
		GeneratedAt:      checkedAt,
		Checker:          AnchorChecker,
		AllPassed:        true,
	}
	for _, candidate := range set.Candidates {
		check := VerifyCandidate(course, candidate, checkedAt)
		if !check.Passed {
			report.AllPassed = false
		}
		report.Reports = append(report.Reports, check)
	}
	return report, nil
}

func VerifyCandidate(course Course, candidate Candidate, checkedAt string) CandidateReport {
	expectedGlossary, expectedFingerprint, fingerprintErr := courseGlossary(course)
	candidateFingerprint, candidateFingerprintErr := Fingerprint(candidate.Glossary)
	glossaryMatch := fingerprintErr == nil && candidateFingerprintErr == nil &&
		candidate.GlossaryFingerprint == expectedFingerprint &&
		candidateFingerprint == expectedFingerprint
	report := CandidateReport{
		CandidateID:              candidate.ID,
		ReadingLevelID:           candidate.ReadingLevel.ID,
		CourseIDMatch:            candidate.CourseID == course.CourseID,
		Passed:                   true,
		MachineSemanticStatus:    SemanticStatus,
		Fallback:                 FallbackReview,
		GlossaryFingerprintMatch: glossaryMatch,
		CheckedAt:                checkedAt,
		Checker:                  AnchorChecker,
	}
	if fingerprintErr != nil {
		report.Passed = false
	}
	if !report.GlossaryFingerprintMatch {
		report.Passed = false
	}
	if !report.CourseIDMatch {
		report.Passed = false
	}

	anchorByID := make(map[string]Anchor, len(course.Anchors))
	for _, anchor := range course.Anchors {
		anchorByID[anchor.ID] = anchor
	}
	termByID := make(map[string]Term, len(course.Terms))
	for _, term := range course.Terms {
		termByID[term.ID] = term
	}

	mappings := make(map[string]Mapping, len(candidate.Mappings))
	for _, mapping := range candidate.Mappings {
		mappings[mapping.SourceSegmentID] = mapping
	}

	for _, segment := range course.Segments {
		check := checkSegment(segment, mappings[segment.ID], candidate, anchorByID, termByID, expectedGlossary)
		if !check.Passed {
			report.Passed = false
		}
		report.SegmentChecks = append(report.SegmentChecks, check)
	}
	return report
}

func checkSegment(segment Segment, mapping Mapping, candidate Candidate, anchorByID map[string]Anchor, termByID map[string]Term, expectedGlossary []Term) SegmentCheck {
	check := SegmentCheck{
		SourceSegmentID:    segment.ID,
		CandidateSegmentID: mapping.CandidateSegmentID,
		MappingFound:       mapping.CandidateSegmentID != "",
		Passed:             true,
	}
	if !check.MappingFound {
		check.Passed = false
		check.MissingAnchorIDs = cloneStrings(segment.AnchorIDs)
		check.MissingTermIDs = cloneStrings(segment.TermIDs)
		return check
	}

	expectedAnchors := stringSet(segment.AnchorIDs)
	actualAnchors := stringSet(mapping.AnchorIDs)
	for _, anchorID := range segment.AnchorIDs {
		if _, ok := actualAnchors[anchorID]; !ok {
			check.MissingAnchorIDs = append(check.MissingAnchorIDs, anchorID)
		}
	}
	for _, anchorID := range mapping.AnchorIDs {
		if _, ok := expectedAnchors[anchorID]; !ok {
			check.UnexpectedAnchorIDs = append(check.UnexpectedAnchorIDs, anchorID)
		}
	}
	if len(check.MissingAnchorIDs) > 0 || len(check.UnexpectedAnchorIDs) > 0 {
		check.Passed = false
	}

	for _, anchorID := range segment.AnchorIDs {
		anchor := anchorByID[anchorID]
		anchorCheck := checkAnchor(anchor, mapping.Text)
		if !anchorCheck.Passed {
			check.Passed = false
		}
		check.AnchorChecks = append(check.AnchorChecks, anchorCheck)
	}

	if termIDSetChanged(segment.TermIDs, mapping.TermIDs, &check) {
		check.Passed = false
	}
	for _, termID := range segment.TermIDs {
		termCheck := checkTerm(termByID[termID], candidate, expectedGlossary, mapping.Text)
		if !termCheck.Passed {
			check.Passed = false
		}
		check.TermChecks = append(check.TermChecks, termCheck)
	}

	sourceNumbers := numberSet(segment.Text)
	candidateNumbers := numberSet(mapping.Text)
	check.MissingNumberTokens = setDifference(sourceNumbers, candidateNumbers)
	check.UnexpectedNumberTokens = setDifference(candidateNumbers, sourceNumbers)

	sourceMarkers := citationSet(segment.Text)
	candidateMarkers := citationSet(mapping.Text)
	check.MissingCitationMarkers = setDifference(sourceMarkers, candidateMarkers)
	check.UnexpectedCitationMarkers = setDifference(candidateMarkers, sourceMarkers)

	if len(check.MissingNumberTokens) > 0 || len(check.UnexpectedNumberTokens) > 0 ||
		len(check.MissingCitationMarkers) > 0 || len(check.UnexpectedCitationMarkers) > 0 {
		check.Passed = false
	}
	return check
}

func checkAnchor(anchor Anchor, text string) AnchorCheck {
	check := AnchorCheck{
		AnchorID:       anchor.ID,
		Kind:           anchor.Kind,
		ExpectedTokens: cloneStrings(anchor.RequiredTokens),
		MarkerOK:       true,
	}
	if anchor.Kind == "citation" {
		check.MarkerOK = strings.Contains(text, anchor.Marker)
		if check.MarkerOK {
			check.Passed = true
			check.Reason = "数字、代码或引用锚点与原文一致"
		} else {
			check.Reason = "引用锚点标记缺失: " + anchor.Marker
		}
		return check
	}

	for _, token := range anchor.RequiredTokens {
		if !strings.Contains(text, token) {
			check.MissingTokens = append(check.MissingTokens, token)
		}
	}
	check.Passed = len(check.MissingTokens) == 0
	if check.Passed {
		check.Reason = "数字、代码或引用锚点与原文一致"
	} else {
		check.Reason = "锚点 token 缺失: " + strings.Join(check.MissingTokens, ", ")
	}
	return check
}

func checkTerm(term Term, candidate Candidate, expectedGlossary []Term, text string) TermCheck {
	check := TermCheck{TermID: term.ID}
	actual, found := FindTerm(candidate.Glossary, term.ID)
	expected, expectedFound := FindTerm(expectedGlossary, term.ID)
	check.DefinitionFingerprintMatch = found && expectedFound && reflect.DeepEqual(actual, expected)
	check.SurfaceFound = containsAny(text, append([]string{term.Surface}, term.Aliases...))
	check.Passed = check.DefinitionFingerprintMatch && check.SurfaceFound
	if check.Passed {
		check.Reason = "术语表面与统一解释均指向同一术语锚点"
	} else if !check.DefinitionFingerprintMatch {
		check.Reason = "术语解释或术语锚点与统一词表不一致"
	} else {
		check.Reason = "改写文本未出现术语表面或别名"
	}
	return check
}

func termIDSetChanged(expected, actual []string, check *SegmentCheck) bool {
	expectedSet := stringSet(expected)
	actualSet := stringSet(actual)
	for _, id := range expected {
		if _, ok := actualSet[id]; !ok {
			check.MissingTermIDs = append(check.MissingTermIDs, id)
		}
	}
	for _, id := range actual {
		if _, ok := expectedSet[id]; !ok {
			check.UnexpectedTermIDs = append(check.UnexpectedTermIDs, id)
		}
	}
	return len(check.MissingTermIDs) > 0 || len(check.UnexpectedTermIDs) > 0
}

func containsAny(text string, surfaces []string) bool {
	for _, surface := range surfaces {
		if surface != "" && strings.Contains(text, surface) {
			return true
		}
	}
	return false
}

func stringSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	return set
}

func numberSet(text string) map[string]struct{} {
	set := make(map[string]struct{})
	for _, token := range numberPattern.FindAllString(text, -1) {
		set[normalizeNumber(token)] = struct{}{}
	}
	return set
}

func normalizeNumber(token string) string {
	parts := strings.Split(token, ".")
	for i, part := range parts {
		if value, err := strconv.Atoi(part); err == nil {
			parts[i] = strconv.Itoa(value)
		}
	}
	return strings.Join(parts, ".")
}

func citationSet(text string) map[string]struct{} {
	set := make(map[string]struct{})
	for _, marker := range citationPattern.FindAllString(text, -1) {
		set[marker] = struct{}{}
	}
	return set
}

func setDifference(left, right map[string]struct{}) []string {
	var out []string
	for value := range left {
		if _, ok := right[value]; !ok {
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}
