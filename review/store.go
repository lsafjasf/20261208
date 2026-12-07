package review

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"
)

const (
	imagesFile     = "images.json"
	candidatesFile = "candidates.json"
	reviewsFile    = "reviews.json"
	conflictsFile  = "conflicts.json"
	rulesFile      = "rules.json"
	queueFile      = "queue.json"
	trainingFile   = "training-labels.json"
	upgradeFile    = "upgrade-report.json"
	lockFile       = "review.lock"
)

type Store struct {
	Dir        string      `json:"-"`
	Images     []Image     `json:"images"`
	Candidates []Candidate `json:"candidates"`
	Reviews    []Review    `json:"reviews"`
	Conflicts  []Conflict  `json:"conflicts"`
	Rules      Rules       `json:"rules"`
}

func OpenStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, fmt.Errorf("%w: store directory is required", ErrInvalidInput)
	}
	store := &Store{
		Dir:        dir,
		Images:     []Image{},
		Candidates: []Candidate{},
		Reviews:    []Review{},
		Conflicts:  []Conflict{},
		Rules:      DefaultRules(),
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	store.ensureSlices()
	if err := store.Rules.Validate(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) ensureSlices() {
	if s.Images == nil {
		s.Images = []Image{}
	}
	if s.Candidates == nil {
		s.Candidates = []Candidate{}
	}
	if s.Reviews == nil {
		s.Reviews = []Review{}
	}
	if s.Conflicts == nil {
		s.Conflicts = []Conflict{}
	}
}

func (s *Store) load() error {
	read := func(name string, target any) error {
		data, err := os.ReadFile(filepath.Join(s.Dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, target); err != nil {
			return fmt.Errorf("decode %s: %w", name, err)
		}
		return nil
	}
	if err := read(imagesFile, &s.Images); err != nil {
		return err
	}
	if err := read(candidatesFile, &s.Candidates); err != nil {
		return err
	}
	if err := read(reviewsFile, &s.Reviews); err != nil {
		return err
	}
	if err := read(conflictsFile, &s.Conflicts); err != nil {
		return err
	}
	return read(rulesFile, &s.Rules)
}

func (s *Store) Save() error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	s.ensureSlices()
	files := []struct {
		name  string
		value any
	}{
		{imagesFile, s.Images},
		{candidatesFile, s.Candidates},
		{reviewsFile, s.Reviews},
		{conflictsFile, s.Conflicts},
		{rulesFile, s.Rules},
	}
	for _, file := range files {
		if err := WriteJSONAtomic(filepath.Join(s.Dir, file.name), file.value); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SaveQueue(snapshot QueueSnapshot) error {
	return WriteJSONAtomic(filepath.Join(s.Dir, queueFile), snapshot)
}

func (s *Store) SaveTraining(set TrainingSet) error {
	return WriteJSONAtomic(filepath.Join(s.Dir, trainingFile), set)
}

func (s *Store) SaveUpgradeReport(report UpgradeReport) error {
	return WriteJSONAtomic(filepath.Join(s.Dir, upgradeFile), report)
}

func WriteJSONAtomic(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	cleanup := func() {
		file.Close()
		os.Remove(tempPath)
	}
	if _, err := file.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := file.Close(); err != nil {
		os.Remove(tempPath)
		return err
	}
	if err := os.Chmod(tempPath, 0o644); err != nil {
		os.Remove(tempPath)
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		os.Remove(tempPath)
		return err
	}
	syncDir(dir)
	return nil
}

func syncDir(dir string) {
	handle, err := os.Open(dir)
	if err != nil {
		return
	}
	defer handle.Close()
	_ = handle.Sync()
}

func FileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func digestJSON(value any) string {
	data, _ := json.Marshal(value)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Store) CurrentImage(imageID string) (*Image, bool) {
	var current *Image
	for i := range s.Images {
		image := &s.Images[i]
		if image.ID != imageID {
			continue
		}
		if current == nil || image.Version > current.Version {
			current = image
		}
	}
	if current == nil {
		return nil, false
	}
	return current, true
}

func (s *Store) ImageVersion(imageID string, version int) (*Image, bool) {
	for i := range s.Images {
		image := &s.Images[i]
		if image.ID == imageID && image.Version == version {
			return image, true
		}
	}
	return nil, false
}

func (s *Store) CandidateByID(candidateID string) (*Candidate, bool) {
	for i := range s.Candidates {
		if s.Candidates[i].ID == candidateID {
			return &s.Candidates[i], true
		}
	}
	return nil, false
}

func (s *Store) ReviewsForCandidate(candidateID string) []Review {
	reviews := make([]Review, 0)
	for _, review := range s.Reviews {
		if review.CandidateID == candidateID {
			reviews = append(reviews, review)
		}
	}
	sort.Slice(reviews, func(i, j int) bool {
		if reviews[i].CreatedAt.Equal(reviews[j].CreatedAt) {
			return reviews[i].ID < reviews[j].ID
		}
		return reviews[i].CreatedAt.Before(reviews[j].CreatedAt)
	})
	return reviews
}

func (s *Store) LatestConfirmedReview(candidateID string) (*Review, bool) {
	for i := len(s.Reviews) - 1; i >= 0; i-- {
		review := &s.Reviews[i]
		if review.CandidateID == candidateID && review.Status == LabelConfirmed {
			return review, true
		}
	}
	return nil, false
}

func (s *Store) PendingConflict(candidateID string) (*Conflict, bool) {
	for i := range s.Conflicts {
		conflict := &s.Conflicts[i]
		if conflict.CandidateID == candidateID && conflict.Status == ConflictPending {
			return conflict, true
		}
	}
	return nil, false
}

func (s *Store) ConflictByID(id string) (*Conflict, bool) {
	for i := range s.Conflicts {
		if s.Conflicts[i].ID == id {
			return &s.Conflicts[i], true
		}
	}
	return nil, false
}

func (s *Store) IsCurrentCandidate(candidate *Candidate) bool {
	image, ok := s.CurrentImage(candidate.ImageID)
	return ok && image.Version == candidate.ImageVersion &&
		image.SHA256 == candidate.ImageSHA256
}

type Service struct {
	Dir string
	Now func() time.Time
}

func NewService(dir string) (*Service, error) {
	if dir == "" {
		return nil, fmt.Errorf("%w: store directory is required", ErrInvalidInput)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Service{Dir: dir, Now: func() time.Time { return time.Now().UTC() }}, nil
}

var processLock sync.Mutex

func (s *Service) Read(fn func(*Store) error) error {
	return s.withLock(false, fn)
}

func (s *Service) Update(fn func(*Store) error) error {
	return s.withLock(true, fn)
}

func (s *Service) withLock(exclusive bool, fn func(*Store) error) error {
	processLock.Lock()
	defer processLock.Unlock()
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	handle, err := os.OpenFile(filepath.Join(s.Dir, lockFile), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer handle.Close()
	mode := syscall.LOCK_SH
	if exclusive {
		mode = syscall.LOCK_EX
	}
	if err := syscall.Flock(int(handle.Fd()), mode); err != nil {
		return err
	}
	defer syscall.Flock(int(handle.Fd()), syscall.LOCK_UN)

	store, err := OpenStore(s.Dir)
	if err != nil {
		return err
	}
	if err := fn(store); err != nil {
		return err
	}
	if !exclusive {
		return nil
	}
	return store.Save()
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}
