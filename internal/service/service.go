package service

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"contribution/internal/domain"
	"contribution/internal/graph"
)

var (
	ErrInvalid      = errors.New("invalid request")
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")
	ErrClosedAppeal = errors.New("appeal is not open")
)

type Service struct {
	Now func() time.Time
}

func New() *Service {
	return &Service{Now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) now() time.Time {
	if s != nil && s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func NewWorkspace(id, name string, at time.Time) *domain.Workspace {
	return &domain.Workspace{
		SchemaVersion: domain.SchemaVersion,
		ID:            id,
		Name:          name,
		CreatedAt:     at,
		UpdatedAt:     at,
		Members:       []domain.Member{},
		Tasks:         []domain.Task{},
		Activities:    []domain.Activity{},
		Outputs:       []domain.OutputEvidence{},
		Graph: domain.ContributionGraph{
			CompiledAt: at,
			Tasks:      map[string]domain.TaskGraph{},
		},
		Appeals:       []domain.Appeal{},
		Adjudications: []domain.Adjudication{},
		Audits:        []domain.AuditEntry{},
	}
}

func (s *Service) AddMember(workspace *domain.Workspace, id, name string) error {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(name) == "" {
		return fmt.Errorf("%w: member id and name are required", ErrInvalid)
	}
	if findMember(workspace, id) != nil {
		return fmt.Errorf("%w: member %q already exists", ErrConflict, id)
	}
	workspace.Members = append(workspace.Members, domain.Member{
		ID:       id,
		Name:     name,
		Status:   domain.MemberActive,
		JoinedAt: s.now(),
	})
	s.audit(workspace, "member.added", "system", map[string]string{"member_id": id})
	return nil
}

func (s *Service) AddTask(workspace *domain.Workspace, task domain.Task) error {
	if strings.TrimSpace(task.ID) == "" || strings.TrimSpace(task.Title) == "" {
		return fmt.Errorf("%w: task id and title are required", ErrInvalid)
	}
	if findTask(workspace, task.ID) != nil {
		return fmt.Errorf("%w: task %q already exists", ErrConflict, task.ID)
	}
	if task.AssigneeID != "" && findMember(workspace, task.AssigneeID) == nil {
		return fmt.Errorf("%w: unknown assignee %q", ErrNotFound, task.AssigneeID)
	}
	for _, memberID := range task.ParticipantIDs {
		if findMember(workspace, memberID) == nil {
			return fmt.Errorf("%w: unknown participant %q", ErrNotFound, memberID)
		}
	}
	if task.Status == "" {
		task.Status = domain.TaskOpen
	}
	if task.CreatedAt.IsZero() {
		task.CreatedAt = s.now()
	}
	task.ParticipantIDs = uniqueSorted(task.ParticipantIDs)
	workspace.Tasks = append(workspace.Tasks, task)
	if err := graph.Recalculate(workspace, []string{task.ID}, "task_created", s.now()); err != nil {
		return err
	}
	workspace.UpdatedAt = s.now()
	s.audit(workspace, "task.added", "system", map[string]string{"task_id": task.ID})
	return nil
}

func (s *Service) AddActivity(workspace *domain.Workspace, activity domain.Activity) error {
	if strings.TrimSpace(activity.ID) == "" {
		return fmt.Errorf("%w: activity id is required", ErrInvalid)
	}
	if findActivity(workspace, activity.ID) != nil {
		return fmt.Errorf("%w: activity %q already exists", ErrConflict, activity.ID)
	}
	if findMember(workspace, activity.MemberID) == nil {
		return fmt.Errorf("%w: unknown member %q", ErrNotFound, activity.MemberID)
	}
	if findTask(workspace, activity.TaskID) == nil {
		return fmt.Errorf("%w: unknown task %q", ErrNotFound, activity.TaskID)
	}
	if !validActivityKind(activity.Kind) {
		return fmt.Errorf("%w: unsupported activity kind %q", ErrInvalid, activity.Kind)
	}
	if activity.OccurredAt.IsZero() {
		activity.OccurredAt = s.now()
	}
	if activity.Source == "" {
		activity.Source = "manual"
	}
	workspace.Activities = append(workspace.Activities, activity)
	if err := graph.Recalculate(workspace, []string{activity.TaskID}, "activity_added:"+activity.ID, s.now()); err != nil {
		return err
	}
	workspace.UpdatedAt = s.now()
	s.audit(workspace, "activity.added", "system", map[string]string{
		"activity_id": activity.ID,
		"member_id":   activity.MemberID,
		"task_id":     activity.TaskID,
	})
	return nil
}

func (s *Service) AddOutput(workspace *domain.Workspace, output domain.OutputEvidence) error {
	if strings.TrimSpace(output.ID) == "" {
		return fmt.Errorf("%w: output id is required", ErrInvalid)
	}
	if findOutput(workspace, output.ID) != nil {
		return fmt.Errorf("%w: output %q already exists", ErrConflict, output.ID)
	}
	if findMember(workspace, output.MemberID) == nil {
		return fmt.Errorf("%w: unknown member %q", ErrNotFound, output.MemberID)
	}
	if findTask(workspace, output.TaskID) == nil {
		return fmt.Errorf("%w: unknown task %q", ErrNotFound, output.TaskID)
	}
	if strings.TrimSpace(output.Title) == "" || strings.TrimSpace(output.Locator) == "" {
		return fmt.Errorf("%w: output title and locator are required evidence", ErrInvalid)
	}
	if !validOutputKind(output.Kind) {
		return fmt.Errorf("%w: unsupported output kind %q", ErrInvalid, output.Kind)
	}
	if output.Impact == 0 {
		output.Impact = 1
	}
	if err := validImpact(output.Impact); err != nil {
		return err
	}
	if output.Status == "" {
		output.Status = domain.EvidenceProposed
	}
	if output.Status != domain.EvidenceProposed && output.Status != domain.EvidenceVerified {
		return fmt.Errorf("%w: new output must be proposed or verified", ErrInvalid)
	}
	if output.Origin == "" {
		output.Origin = "manual"
	}
	if output.CreatedAt.IsZero() {
		output.CreatedAt = s.now()
	}
	workspace.Outputs = append(workspace.Outputs, output)
	if err := graph.Recalculate(workspace, []string{output.TaskID}, "output_added:"+output.ID, s.now()); err != nil {
		return err
	}
	workspace.UpdatedAt = s.now()
	s.audit(workspace, "output.added", "system", map[string]string{
		"output_id": output.ID,
		"member_id": output.MemberID,
		"task_id":   output.TaskID,
	})
	return nil
}

func (s *Service) RecalculateAll(workspace *domain.Workspace, reason string) error {
	if reason == "" {
		reason = "manual_recalculation"
	}
	if err := graph.RecalculateAll(workspace, reason, s.now()); err != nil {
		return err
	}
	workspace.UpdatedAt = s.now()
	s.audit(workspace, "graph.recalculated", "system", map[string]string{"scope": "all"})
	return nil
}

func (s *Service) RecalculateTasks(workspace *domain.Workspace, taskIDs []string, reason string) ([]string, error) {
	taskIDs = uniqueSorted(taskIDs)
	if reason == "" {
		reason = "manual_recalculation"
	}
	if err := graph.Recalculate(workspace, taskIDs, reason, s.now()); err != nil {
		return nil, err
	}
	workspace.UpdatedAt = s.now()
	s.audit(workspace, "graph.recalculated", "system", map[string]string{
		"scope":    "tasks",
		"task_ids": strings.Join(taskIDs, ","),
		"reason":   reason,
	})
	return taskIDs, nil
}

func (s *Service) audit(workspace *domain.Workspace, action, actor string, details map[string]string) {
	id := fmt.Sprintf("audit-%03d", len(workspace.Audits)+1)
	workspace.Audits = append(workspace.Audits, domain.AuditEntry{
		ID:      id,
		At:      s.now(),
		Action:  action,
		Actor:   actor,
		Details: details,
	})
	workspace.SchemaVersion = domain.SchemaVersion
}

func (s *Service) LeaveMember(workspace *domain.Workspace, memberID string) ([]string, error) {
	member := findMember(workspace, memberID)
	if member == nil {
		return nil, fmt.Errorf("%w: unknown member %q", ErrNotFound, memberID)
	}
	if member.Status == domain.MemberLeft {
		return nil, fmt.Errorf("%w: member %q already left", ErrConflict, memberID)
	}

	related := relatedTaskIDs(workspace, memberID)
	at := s.now()
	member.Status = domain.MemberLeft
	member.LeftAt = &at

	for index := range workspace.Tasks {
		task := &workspace.Tasks[index]
		if !isFormallyRelated(*task, memberID) || task.Status == domain.TaskCompleted {
			continue
		}
		task.Status = domain.TaskNeedsReassignment
	}
	if err := graph.Recalculate(workspace, related, "member_left:"+memberID, at); err != nil {
		return nil, err
	}
	workspace.UpdatedAt = at
	s.audit(workspace, "member.left", "system", map[string]string{
		"member_id": memberID,
		"task_ids":  strings.Join(related, ","),
	})
	return related, nil
}

func relatedTaskIDs(workspace *domain.Workspace, memberID string) []string {
	related := map[string]struct{}{}
	for _, task := range workspace.Tasks {
		if isFormallyRelated(task, memberID) {
			related[task.ID] = struct{}{}
		}
	}
	for _, activity := range workspace.Activities {
		if activity.MemberID == memberID {
			related[activity.TaskID] = struct{}{}
		}
	}
	for _, output := range workspace.Outputs {
		if output.MemberID == memberID {
			related[output.TaskID] = struct{}{}
		}
	}
	return sortedKeys(related)
}

func isFormallyRelated(task domain.Task, memberID string) bool {
	return task.AssigneeID == memberID || slices.Contains(task.ParticipantIDs, memberID)
}

func findMember(workspace *domain.Workspace, id string) *domain.Member {
	for index := range workspace.Members {
		if workspace.Members[index].ID == id {
			return &workspace.Members[index]
		}
	}
	return nil
}

func findTask(workspace *domain.Workspace, id string) *domain.Task {
	for index := range workspace.Tasks {
		if workspace.Tasks[index].ID == id {
			return &workspace.Tasks[index]
		}
	}
	return nil
}

func findActivity(workspace *domain.Workspace, id string) *domain.Activity {
	for index := range workspace.Activities {
		if workspace.Activities[index].ID == id {
			return &workspace.Activities[index]
		}
	}
	return nil
}

func findOutput(workspace *domain.Workspace, id string) *domain.OutputEvidence {
	for index := range workspace.Outputs {
		if workspace.Outputs[index].ID == id {
			return &workspace.Outputs[index]
		}
	}
	return nil
}

func validActivityKind(kind domain.ActivityKind) bool {
	switch kind {
	case domain.ActivityCommit, domain.ActivityComment, domain.ActivityMeeting:
		return true
	default:
		return false
	}
}

func validOutputKind(kind domain.OutputKind) bool {
	switch kind {
	case domain.OutputCode, domain.OutputTest, domain.OutputDesign,
		domain.OutputDocument, domain.OutputData, domain.OutputReview:
		return true
	default:
		return false
	}
}

func validImpact(impact int) error {
	if impact < 1 || impact > 5 {
		return fmt.Errorf("%w: impact must be between 1 and 5", ErrInvalid)
	}
	return nil
}

func uniqueSorted(values []string) []string {
	result := append([]string(nil), values...)
	sort.Strings(result)
	return slices.Compact(result)
}

func sortedKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
