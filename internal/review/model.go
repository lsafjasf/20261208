package review

import "time"

const (
	TaskPending   = "pending"
	TaskCompleted = "completed"
	TaskCancelled = "cancelled"

	ItemPlanned   = "planned"
	ItemCompleted = "completed"
	ItemCancelled = "cancelled"

	EventCompleted     = "completed"
	EventCancelled     = "cancelled"
	EventMasteryChange = "mastery_change"
)

// State is the append-friendly catalog shared by all daily plans.
// Review events are never deleted; cancellation is represented as a new event.
type State struct {
	Version                int           `json:"version"`
	DefaultCapacityMinutes int           `json:"default_capacity_minutes"`
	Courses                []Course      `json:"courses"`
	Cards                  []Card        `json:"cards"`
	Tasks                  []Task        `json:"tasks"`
	Events                 []ReviewEvent `json:"events"`
	CreatedAt              time.Time     `json:"created_at"`
}

type Course struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type Card struct {
	ID        string    `json:"id"`
	CourseID  string    `json:"course_id"`
	Title     string    `json:"title"`
	Mastery   float64   `json:"mastery"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type LockWindow struct {
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Reason    string    `json:"reason"`
	LockedAt  time.Time `json:"locked_at"`
}

type Task struct {
	ID              string      `json:"id"`
	CardID          string      `json:"card_id"`
	CourseID        string      `json:"course_id"`
	DueDate         string      `json:"due_date"`
	Deadline        string      `json:"deadline"`
	EstimateMinutes int         `json:"estimate_minutes"`
	Status          string      `json:"status"`
	PlannedDate     string      `json:"planned_date,omitempty"`
	Lock            *LockWindow `json:"lock,omitempty"`
	CreatedAt       time.Time   `json:"created_at"`
	CompletedDate   string      `json:"completed_date,omitempty"`
	CompletedAt     *time.Time  `json:"completed_at,omitempty"`
	CancelledAt     *time.Time  `json:"cancelled_at,omitempty"`
	CancelReason    string      `json:"cancel_reason,omitempty"`
}

type ReviewEvent struct {
	ID             string    `json:"id"`
	Kind           string    `json:"kind"`
	TaskID         string    `json:"task_id,omitempty"`
	CardID         string    `json:"card_id"`
	Date           string    `json:"date"`
	At             time.Time `json:"at"`
	DurationMinute int       `json:"duration_minutes,omitempty"`
	MasteryBefore  float64   `json:"mastery_before,omitempty"`
	MasteryAfter   float64   `json:"mastery_after,omitempty"`
	Note           string    `json:"note,omitempty"`
}

type CapacityExtension struct {
	Minutes     int       `json:"minutes"`
	Reason      string    `json:"reason"`
	RequestedAt time.Time `json:"requested_at"`
}

type PlanItem struct {
	TaskID          string     `json:"task_id"`
	CardID          string     `json:"card_id"`
	CourseID        string     `json:"course_id"`
	Title           string     `json:"title"`
	DueDate         string     `json:"due_date"`
	Deadline        string     `json:"deadline"`
	EstimateMinutes int        `json:"estimate_minutes"`
	Score           float64    `json:"priority_score"`
	State           string     `json:"state"`
	Locked          bool       `json:"locked"`
	Frozen          bool       `json:"frozen"`
	Late            bool       `json:"late,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
}

type LockSnapshot struct {
	TaskID    string    `json:"task_id"`
	CardID    string    `json:"card_id"`
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Reason    string    `json:"reason"`
	LockedAt  time.Time `json:"locked_at"`
}

type DailyPlan struct {
	Date                     string              `json:"date"`
	BaseCapacityMinutes      int                 `json:"base_capacity_minutes"`
	CapacityExtensions       []CapacityExtension `json:"capacity_extensions,omitempty"`
	EffectiveCapacityMinutes int                 `json:"effective_capacity_minutes"`
	Overload                 bool                `json:"overload"`
	OverloadReasons          []string            `json:"overload_reasons,omitempty"`
	Locks                    []LockSnapshot      `json:"locks,omitempty"`
	FrozenTaskIDs            []string            `json:"frozen_task_ids,omitempty"`
	Items                    []PlanItem          `json:"items"`
	GeneratedAt              time.Time           `json:"generated_at"`
}

type ScheduleResult struct {
	StartDate string      `json:"start_date"`
	Days      int         `json:"days"`
	Plans     []DailyPlan `json:"plans"`
}
