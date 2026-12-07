package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// AppendRevision appends a hash-chained revision. The callback may fill in
// inputs, outputs, basis and citations before the hash is sealed.
func (s *State) AppendRevision(at, actor, action string, fill func(*Revision)) (Revision, error) {
	seq := len(s.Revisions) + 1
	rev := Revision{
		Seq:    seq,
		ID:     fmt.Sprintf("rev-%06d", seq),
		At:     at,
		Actor:  actor,
		Action: action,
	}
	if len(s.Revisions) > 0 {
		rev.PrevHash = s.Revisions[len(s.Revisions)-1].Hash
	}
	if fill != nil {
		fill(&rev)
	}
	hash, err := chainHash(rev.PrevHash, revisionPayload(rev))
	if err != nil {
		return Revision{}, err
	}
	rev.Hash = hash
	s.Revisions = append(s.Revisions, rev)
	return rev, nil
}

// AppendAccess appends an access-provenance event in its own hash chain.
func (s *State) AppendAccess(at, actor, action, subject string, detail map[string]string) (AccessEvent, error) {
	seq := len(s.Access) + 1
	ev := AccessEvent{
		Seq:     seq,
		ID:      fmt.Sprintf("access-%06d", seq),
		At:      at,
		Actor:   actor,
		Action:  action,
		Subject: subject,
		Detail:  detail,
	}
	if len(s.Access) > 0 {
		ev.PrevHash = s.Access[len(s.Access)-1].Hash
	}
	hash, err := chainHash(ev.PrevHash, accessPayload(ev))
	if err != nil {
		return AccessEvent{}, err
	}
	ev.Hash = hash
	s.Access = append(s.Access, ev)
	return ev, nil
}

func revisionPayload(rev Revision) Revision {
	rev.Hash = ""
	return rev
}

func accessPayload(ev AccessEvent) AccessEvent {
	ev.Hash = ""
	return ev
}

// VerifyRevisionChain recomputes every revision hash from its predecessor.
func VerifyRevisionChain(s *State) error {
	prev := ""
	for i := range s.Revisions {
		rev := s.Revisions[i]
		if rev.Seq != i+1 {
			return fmt.Errorf("revision sequence broken at index %d: got seq %d", i, rev.Seq)
		}
		if rev.PrevHash != prev {
			return fmt.Errorf("revision %s prevHash mismatch (index %d)", rev.ID, i)
		}
		hash, err := chainHash(prev, revisionPayload(rev))
		if err != nil {
			return err
		}
		if hash != rev.Hash {
			return fmt.Errorf("revision %s hash mismatch", rev.ID)
		}
		prev = rev.Hash
	}
	return nil
}

// VerifyAccessChain recomputes every access-event hash.
func VerifyAccessChain(s *State) error {
	prev := ""
	for i := range s.Access {
		ev := s.Access[i]
		if ev.Seq != i+1 {
			return fmt.Errorf("access sequence broken at index %d: got seq %d", i, ev.Seq)
		}
		if ev.PrevHash != prev {
			return fmt.Errorf("access %s prevHash mismatch (index %d)", ev.ID, i)
		}
		hash, err := chainHash(prev, accessPayload(ev))
		if err != nil {
			return err
		}
		if hash != ev.Hash {
			return fmt.Errorf("access %s hash mismatch", ev.ID)
		}
		prev = ev.Hash
	}
	return nil
}

// VerifyState checks both chains.
func VerifyState(s *State) error {
	if err := VerifyRevisionChain(s); err != nil {
		return fmt.Errorf("revision chain: %w", err)
	}
	if err := VerifyAccessChain(s); err != nil {
		return fmt.Errorf("access chain: %w", err)
	}
	return nil
}

// Fingerprint returns a short digest of the canonical state document. It is
// used by verify output without exposing another mutable field in State.
func Fingerprint(s *State) string {
	raw, err := json.Marshal(s)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16])
}
