package main

// Objective is a curriculum objective. Prereqs lists objective IDs that must
// be mastered before this one (先修要求).
type Objective struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Prereqs []string `json:"prereqs,omitempty"`
}

// Chapter groups objectives into a teaching unit.
type Chapter struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	ObjectiveIDs []string `json:"objectiveIds"`
}

// Activity is a classroom activity inside a chapter. DependsOn lists
// activity IDs that must run before it.
type Activity struct {
	ID           string   `json:"id"`
	ChapterID    string   `json:"chapterId"`
	Title        string   `json:"title"`
	ObjectiveIDs []string `json:"objectiveIds"`
	DependsOn    []string `json:"dependsOn,omitempty"`
}

// CurriculumVersion is an immutable snapshot of one standard version.
type CurriculumVersion struct {
	ID         string               `json:"id"`
	Objectives map[string]Objective `json:"objectives"`
	Chapters   map[string]Chapter   `json:"chapters"`
	Activities map[string]Activity  `json:"activities"`
}

// LessonPlan (教案) is built against one curriculum version.
type LessonPlan struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	VersionID   string   `json:"versionId"`
	ActivityIDs []string `json:"activityIds"`
}

// Material is assigned teaching material referencing an activity.
type Material struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	ActivityID string `json:"activityId"`
}

// LearningTask is an assigned task referencing an activity.
type LearningTask struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	ActivityID string `json:"activityId"`
}

// ClassSession is a scheduled or completed class. Completed classes keep
// their original objective snapshot so old records are interpreted under
// the objectives in force at the time, never the new requirements.
type ClassSession struct {
	ID                string   `json:"id"`
	PlanID            string   `json:"planId"`
	HeldAt            string   `json:"heldAt"`
	Completed         bool     `json:"completed"`
	ObjectiveSnapshot []string `json:"objectiveSnapshot,omitempty"`
}
