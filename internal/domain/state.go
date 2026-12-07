package domain

type State struct {
	Works           []Work           `json:"works"`
	Assignments     []Assignment     `json:"assignments"`
	Reviews         []Review         `json:"reviews"`
	Links           []AnonymousLink  `json:"links"`
	Transfers       []Transfer       `json:"transfers"`
	ExpiryDecisions []ExpiryDecision `json:"expiryDecisions"`
	ScoreHistory    []ScoreRecord    `json:"scoreHistory"`
	Events          []Event          `json:"events"`
}

func (s *State) Work(id string) *Work {
	for i := range s.Works {
		if s.Works[i].ID == id {
			return &s.Works[i]
		}
	}
	return nil
}

func (s *State) Assignment(id string) *Assignment {
	for i := range s.Assignments {
		if s.Assignments[i].ID == id {
			return &s.Assignments[i]
		}
	}
	return nil
}

func (s *State) Review(id string) *Review {
	for i := range s.Reviews {
		if s.Reviews[i].ID == id {
			return &s.Reviews[i]
		}
	}
	return nil
}

func (s *State) Link(workID string, round int, reviewerID string) *AnonymousLink {
	for i := range s.Links {
		link := &s.Links[i]
		if link.WorkID == workID && link.Round == round && link.ReviewerID == reviewerID {
			return link
		}
	}
	return nil
}

func (s *State) ActiveAssignment(workID string, round int, reviewerID string) *Assignment {
	for i := range s.Assignments {
		a := &s.Assignments[i]
		if a.WorkID == workID && a.Round == round && a.ReviewerID == reviewerID &&
			a.Status == AssignmentActive {
			return a
		}
	}
	return nil
}

func (s *State) AssignmentForKey(workID string, round int, reviewerID string) *Assignment {
	for i := range s.Assignments {
		a := &s.Assignments[i]
		if a.WorkID == workID && a.Round == round && a.ReviewerID == reviewerID {
			return a
		}
	}
	return nil
}

func (s *State) ReviewsFor(assignmentID string) []*Review {
	out := make([]*Review, 0)
	for i := range s.Reviews {
		if s.Reviews[i].AssignmentID == assignmentID {
			out = append(out, &s.Reviews[i])
		}
	}
	return out
}
