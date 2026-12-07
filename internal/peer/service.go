package peer

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"peerreview/internal/anchor"
	"peerreview/internal/domain"
	"peerreview/internal/store"
)

// Service coordinates anchors, anonymity, reviews, transfers and scoring.
// State is saved after every mutating operation; duplicate requests return
// before writing any extra score history.
type Service struct {
	store *store.Store
	state *domain.State
	now   func() time.Time
}

func New(st *store.Store, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{store: st, now: now}
}

func (s *Service) Store() *store.Store { return s.store }

func (s *Service) State() *domain.State { return s.state }

func (s *Service) Init(work domain.Work) error {
	s.state = &domain.State{Works: []domain.Work{work}}
	s.record("initialized", work.ID)
	return s.Save()
}

func (s *Service) Load() error {
	state, err := s.store.Load()
	if err != nil {
		return err
	}
	s.state = state
	return nil
}

func (s *Service) Save() error {
	if s.state == nil {
		return fmt.Errorf("peer: state is not initialized")
	}
	return s.store.Save(s.state)
}

func (s *Service) clock() time.Time {
	return s.now().UTC()
}

func (s *Service) record(kind, detail string) {
	s.state.Events = append(s.state.Events, domain.Event{
		At: s.clock(), Kind: kind, Detail: detail,
	})
}

func (s *Service) work(workID string) (*domain.Work, domain.WorkRevision, error) {
	w := s.state.Work(workID)
	if w == nil {
		return nil, domain.WorkRevision{}, ErrWorkNotFound
	}
	rev, ok := w.Current()
	if !ok {
		return nil, domain.WorkRevision{}, ErrWorkNotFound
	}
	return w, rev, nil
}

func shortID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return prefix + "-" + hex.EncodeToString(sum[:])[:10]
}

func (s *Service) ensureLink(workID string, round int, reviewerID string) *domain.AnonymousLink {
	if link := s.state.Link(workID, round, reviewerID); link != nil {
		return link
	}
	alias := nextAlias(s.state.Links, workID, round)
	link := domain.AnonymousLink{
		ID:          shortID("L", workID, strconv.Itoa(round), reviewerID),
		WorkID:      workID,
		Round:       round,
		ReviewerID:  reviewerID,
		AnonymousAs: alias,
		CreatedAt:   s.clock(),
	}
	s.state.Links = append(s.state.Links, link)
	return &s.state.Links[len(s.state.Links)-1]
}

func nextAlias(links []domain.AnonymousLink, workID string, round int) string {
	n := 0
	for _, link := range links {
		if link.WorkID == workID && link.Round == round {
			n++
		}
	}
	if n < 26 {
		return "评审者" + string(rune('A'+n))
	}
	return fmt.Sprintf("评审者%02d", n+1)
}

func (s *Service) Assign(workID, reviewerID string, round int) (*domain.Assignment, bool, error) {
	if round <= 0 {
		round = 1
	}
	_, rev, err := s.work(workID)
	if err != nil {
		return nil, false, err
	}
	if existing := s.state.AssignmentForKey(workID, round, reviewerID); existing != nil {
		if existing.Status != domain.AssignmentActive {
			existing.Status = domain.AssignmentActive
			existing.CurrentVersion = rev.Version
			existing.Anchors = mergeAnchors(existing.Anchors,
				anchor.Snapshot(rev, paragraphIDs(rev)))
			existing.StaleAnchorIDs = anchor.Stale(existing.Anchors, rev)
			existing.UpdatedAt = s.clock()
		}
		s.record("assignment_merged", existing.ID)
		if err := s.Save(); err != nil {
			return nil, false, err
		}
		return existing, true, nil
	}
	link := s.ensureLink(workID, round, reviewerID)
	anchors := anchor.Snapshot(rev, paragraphIDs(rev))
	if len(anchors) == 0 {
		return nil, false, ErrNoAnchors
	}
	at := s.clock()
	assignment := domain.Assignment{
		ID:             s.newAssignmentID(workID, reviewerID, round),
		WorkID:         workID,
		ReviewerID:     reviewerID,
		LinkID:         link.ID,
		AnonymousAs:    link.AnonymousAs,
		Round:          round,
		CreatedVersion: rev.Version,
		CurrentVersion: rev.Version,
		Anchors:        anchors,
		Status:         domain.AssignmentActive,
		CreatedAt:      at,
		UpdatedAt:      at,
	}
	s.state.Assignments = append(s.state.Assignments, assignment)
	s.record("assignment_created", assignment.ID)
	if err := s.Save(); err != nil {
		return nil, false, err
	}
	return &s.state.Assignments[len(s.state.Assignments)-1], false, nil
}

func (s *Service) newAssignmentID(workID, reviewerID string, round int) string {
	base := shortID("A", workID, reviewerID, strconv.Itoa(round))
	if s.state.Assignment(base) == nil {
		return base
	}
	for n := 2; ; n++ {
		id := shortID("A", workID, reviewerID, strconv.Itoa(round), strconv.Itoa(n))
		if s.state.Assignment(id) == nil {
			return id
		}
	}
}

func paragraphIDs(rev domain.WorkRevision) []string {
	ids := make([]string, 0, len(rev.Paragraphs))
	for _, p := range rev.Paragraphs {
		ids = append(ids, p.AnchorID)
	}
	return ids
}
