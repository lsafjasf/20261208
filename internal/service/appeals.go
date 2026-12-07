package service

import (
	"fmt"
	"sort"
	"strings"

	"contribution/internal/domain"
	"contribution/internal/graph"
)

type AdjudicationRequest struct {
	ID       string          `json:"id"`
	AppealID string          `json:"appeal_id"`
	Reviewer string          `json:"reviewer"`
	Notes    string          `json:"notes,omitempty"`
	Rulings  []domain.Ruling `json:"rulings"`
}

func (s *Service) CreateAppeal(
	workspace *domain.Workspace,
	id, memberID, statement string,
) (*domain.Appeal, error) {
	if strings.TrimSpace(id) == "" || strings.TrimSpace(statement) == "" {
		return nil, fmt.Errorf("%w: appeal id and statement are required", ErrInvalid)
	}
	if findAppeal(workspace, id) != nil {
		return nil, fmt.Errorf("%w: appeal %q already exists", ErrConflict, id)
	}
	if findMember(workspace, memberID) == nil {
		return nil, fmt.Errorf("%w: unknown member %q", ErrNotFound, memberID)
	}
	at := s.now()
	appeal := domain.Appeal{
		ID:        id,
		MemberID:  memberID,
		Statement: statement,
		Status:    domain.AppealOpen,
		TaskIDs:   []string{},
		Materials: []domain.AppealMaterial{},
		CreatedAt: at,
		UpdatedAt: at,
	}
	workspace.Appeals = append(workspace.Appeals, appeal)
	workspace.UpdatedAt = at
	s.audit(workspace, "appeal.created", memberID, map[string]string{"appeal_id": id})
	return &workspace.Appeals[len(workspace.Appeals)-1], nil
}

// AddAppealMaterial attaches one piece of evidence and recalculates only the
// task referenced by that material.
func (s *Service) AddAppealMaterial(
	workspace *domain.Workspace,
	appealID string,
	material domain.AppealMaterial,
) (domain.AppealMaterial, []string, error) {
	appeal := findAppeal(workspace, appealID)
	if appeal == nil {
		return domain.AppealMaterial{}, nil, fmt.Errorf("%w: appeals %q", ErrNotFound, appealID)
	}
	if appeal.Status != domain.AppealOpen {
		return domain.AppealMaterial{}, nil, fmt.Errorf("%w: %s", ErrClosedAppeal, appeal.ID)
	}
	if findTask(workspace, material.TaskID) == nil {
		return domain.AppealMaterial{}, nil, fmt.Errorf("%w: unknown task %q", ErrNotFound, material.TaskID)
	}
	if strings.TrimSpace(material.Title) == "" || strings.TrimSpace(material.Locator) == "" {
		return domain.AppealMaterial{}, nil, fmt.Errorf("%w: material title and locator are required", ErrInvalid)
	}
	if !validOutputKind(material.Kind) {
		return domain.AppealMaterial{}, nil, fmt.Errorf("%w: unsupported material kind %q", ErrInvalid, material.Kind)
	}
	if material.Impact == 0 {
		material.Impact = 1
	}
	if err := validImpact(material.Impact); err != nil {
		return domain.AppealMaterial{}, nil, err
	}

	at := s.now()
	if material.ID == "" {
		material.ID = s.nextMaterialID(workspace)
	}
	if findMaterial(workspace, material.ID) != nil {
		return domain.AppealMaterial{}, nil, fmt.Errorf("%w: material %q already exists", ErrConflict, material.ID)
	}
	if material.OutputEvidenceID == "" {
		material.OutputEvidenceID = s.nextOutputID(workspace, "appeal-"+appealID)
	}
	if findOutput(workspace, material.OutputEvidenceID) != nil {
		return domain.AppealMaterial{}, nil, fmt.Errorf(
			"%w: output evidence %q already exists", ErrConflict, material.OutputEvidenceID,
		)
	}
	material.Status = domain.EvidenceProposed
	if material.SubmittedAt.IsZero() {
		material.SubmittedAt = at
	}

	output := domain.OutputEvidence{
		ID:          material.OutputEvidenceID,
		MemberID:    appeal.MemberID,
		TaskID:      material.TaskID,
		Kind:        material.Kind,
		Title:       material.Title,
		Locator:     material.Locator,
		Description: material.Description,
		Impact:      material.Impact,
		Status:      domain.EvidenceProposed,
		Origin:      "appeal_material",
		AppealID:    appeal.ID,
		MaterialID:  material.ID,
		CreatedAt:   at,
	}
	workspace.Outputs = append(workspace.Outputs, output)
	appeal.Materials = append(appeal.Materials, material)
	appeal.TaskIDs = uniqueSorted(append(appeal.TaskIDs, material.TaskID))
	appeal.UpdatedAt = at
	workspace.UpdatedAt = at

	affected := []string{material.TaskID}
	if err := graph.Recalculate(workspace, affected, "appeal_material:"+material.ID, at); err != nil {
		return domain.AppealMaterial{}, nil, err
	}
	s.audit(workspace, "appeal.material_added", appeal.MemberID, map[string]string{
		"appeal_id":   appeal.ID,
		"material_id": material.ID,
		"task_id":     material.TaskID,
	})
	return material, affected, nil
}

func (s *Service) Adjudicate(
	workspace *domain.Workspace,
	request AdjudicationRequest,
) (*domain.Adjudication, error) {
	if strings.TrimSpace(request.ID) == "" || strings.TrimSpace(request.Reviewer) == "" {
		return nil, fmt.Errorf("%w: adjudication id and reviewer are required", ErrInvalid)
	}
	if findAdjudication(workspace, request.ID) != nil {
		return nil, fmt.Errorf("%w: adjudication %q already exists", ErrConflict, request.ID)
	}
	appeal := findAppeal(workspace, request.AppealID)
	if appeal == nil {
		return nil, fmt.Errorf("%w: appeal %q", ErrNotFound, request.AppealID)
	}
	if appeal.Status != domain.AppealOpen {
		return nil, fmt.Errorf("%w: %s", ErrClosedAppeal, appeal.ID)
	}
	if len(appeal.Materials) == 0 {
		return nil, fmt.Errorf("%w: appeal has no evidence to adjudicate", ErrInvalid)
	}
	if len(request.Rulings) != len(appeal.Materials) {
		return nil, fmt.Errorf(
			"%w: exactly one ruling is required for each of %d materials",
			ErrInvalid, len(appeal.Materials),
		)
	}

	at := s.now()
	taskIDs := make([]string, 0, len(appeal.TaskIDs))
	rulings := make([]domain.Ruling, 0, len(request.Rulings))
	outcomeByMaterial := make(map[string]domain.EvidenceStatus, len(request.Rulings))
	for _, ruling := range request.Rulings {
		material := findAppealMaterial(appeal, ruling.MaterialID)
		if material == nil {
			return nil, fmt.Errorf("%w: material %q is not part of appeal %q", ErrNotFound, ruling.MaterialID, appeal.ID)
		}
		if _, exists := outcomeByMaterial[ruling.MaterialID]; exists {
			return nil, fmt.Errorf("%w: duplicate ruling for material %q", ErrConflict, ruling.MaterialID)
		}
		if ruling.Outcome != domain.EvidenceVerified && ruling.Outcome != domain.EvidenceRejected {
			return nil, fmt.Errorf("%w: ruling outcome must be verified or rejected", ErrInvalid)
		}
		if ruling.TaskID != "" && ruling.TaskID != material.TaskID {
			return nil, fmt.Errorf("%w: material %q belongs to task %q", ErrInvalid, material.ID, material.TaskID)
		}
		if ruling.Impact == 0 {
			ruling.Impact = material.Impact
		}
		if err := validImpact(ruling.Impact); err != nil {
			return nil, err
		}
		if ruling.EvidenceID != "" && ruling.EvidenceID != material.OutputEvidenceID {
			return nil, fmt.Errorf("%w: material %q maps to evidence %q", ErrInvalid, material.ID, material.OutputEvidenceID)
		}
		ruling.TaskID = material.TaskID
		ruling.EvidenceID = material.OutputEvidenceID
		if strings.TrimSpace(ruling.Reason) == "" {
			ruling.Reason = "manual adjudication"
		}
		outcomeByMaterial[material.ID] = ruling.Outcome
		rulings = append(rulings, ruling)
		taskIDs = append(taskIDs, material.TaskID)
	}
	taskIDs = uniqueSorted(taskIDs)
	sort.Slice(rulings, func(i, j int) bool { return rulings[i].MaterialID < rulings[j].MaterialID })

	originalGraphs := make(map[string]domain.TaskGraph, len(taskIDs))
	for _, taskID := range taskIDs {
		if _, ok := workspace.Graph.Tasks[taskID]; !ok {
			if err := graph.Recalculate(workspace, []string{taskID}, "pre_adjudication_snapshot", at); err != nil {
				return nil, err
			}
		}
		originalGraphs[taskID] = cloneTaskGraph(workspace.Graph.Tasks[taskID])
	}

	verified, rejected := 0, 0
	for _, ruling := range rulings {
		output := findOutput(workspace, ruling.EvidenceID)
		if output == nil {
			return nil, fmt.Errorf("%w: evidence %q", ErrNotFound, ruling.EvidenceID)
		}
		output.Status = ruling.Outcome
		output.Impact = ruling.Impact
		output.ReviewedAt = &at
		material := findAppealMaterial(appeal, ruling.MaterialID)
		material.Status = ruling.Outcome
		material.Impact = ruling.Impact
		if ruling.Outcome == domain.EvidenceVerified {
			verified++
		} else {
			rejected++
		}
	}

	decision := domain.AppealPartial
	switch {
	case verified == len(rulings):
		decision = domain.AppealAccepted
	case rejected == len(rulings):
		decision = domain.AppealRejected
	}
	appeal.Status = decision
	appeal.LastAdjudicationID = request.ID
	appeal.UpdatedAt = at

	if err := graph.Recalculate(workspace, taskIDs, "adjudication:"+request.ID, at); err != nil {
		return nil, err
	}
	adjudication := domain.Adjudication{
		ID:                request.ID,
		AppealID:          appeal.ID,
		Reviewer:          request.Reviewer,
		Decision:          decision,
		Notes:             request.Notes,
		Rulings:           rulings,
		OriginalGraphs:    originalGraphs,
		RecalculatedTasks: taskIDs,
		DecidedAt:         at,
	}
	workspace.Adjudications = append(workspace.Adjudications, adjudication)
	workspace.UpdatedAt = at
	s.audit(workspace, "appeal.adjudicated", request.Reviewer, map[string]string{
		"appeal_id":       appeal.ID,
		"adjudication_id": request.ID,
		"decision":        string(decision),
		"task_ids":        strings.Join(taskIDs, ","),
	})
	return &workspace.Adjudications[len(workspace.Adjudications)-1], nil
}

func (s *Service) nextMaterialID(workspace *domain.Workspace) string {
	for index := 1; ; index++ {
		id := fmt.Sprintf("material-%03d", index)
		if findMaterial(workspace, id) == nil {
			return id
		}
	}
}

func (s *Service) nextOutputID(workspace *domain.Workspace, prefix string) string {
	for index := 1; ; index++ {
		id := fmt.Sprintf("%s-%03d", prefix, index)
		if findOutput(workspace, id) == nil {
			return id
		}
	}
}

func findAppeal(workspace *domain.Workspace, id string) *domain.Appeal {
	for index := range workspace.Appeals {
		if workspace.Appeals[index].ID == id {
			return &workspace.Appeals[index]
		}
	}
	return nil
}

func findMaterial(workspace *domain.Workspace, id string) *domain.AppealMaterial {
	for appealIndex := range workspace.Appeals {
		for materialIndex := range workspace.Appeals[appealIndex].Materials {
			material := &workspace.Appeals[appealIndex].Materials[materialIndex]
			if material.ID == id {
				return material
			}
		}
	}
	return nil
}

func findAppealMaterial(appeal *domain.Appeal, id string) *domain.AppealMaterial {
	for index := range appeal.Materials {
		if appeal.Materials[index].ID == id {
			return &appeal.Materials[index]
		}
	}
	return nil
}

func findAdjudication(workspace *domain.Workspace, id string) *domain.Adjudication {
	for index := range workspace.Adjudications {
		if workspace.Adjudications[index].ID == id {
			return &workspace.Adjudications[index]
		}
	}
	return nil
}

func cloneTaskGraph(taskGraph domain.TaskGraph) domain.TaskGraph {
	clone := taskGraph
	clone.Nodes = append([]domain.GraphNode(nil), taskGraph.Nodes...)
	for index := range clone.Nodes {
		if taskGraph.Nodes[index].Fields != nil {
			clone.Nodes[index].Fields = make(map[string]string, len(taskGraph.Nodes[index].Fields))
			for key, value := range taskGraph.Nodes[index].Fields {
				clone.Nodes[index].Fields[key] = value
			}
		}
	}
	clone.Edges = append([]domain.GraphEdge(nil), taskGraph.Edges...)
	clone.Contributions = append([]domain.MemberContribution(nil), taskGraph.Contributions...)
	for index := range clone.Contributions {
		clone.Contributions[index].Evidence = append(
			[]domain.ContributionEvidence(nil), taskGraph.Contributions[index].Evidence...,
		)
	}
	return clone
}
