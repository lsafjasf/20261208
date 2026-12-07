package models

// Role identifies how much detail a user is allowed to see.
type Role string

const (
	RoleAdmin   Role = "admin"
	RoleTeacher Role = "teacher"
	RoleStudent Role = "student"
)

// Granularity is an aggregation level. Levels are ordered: the higher the
// level, the more detail it reveals. A role is only allowed to use levels up
// to its MaxGranularity.
type Granularity string

const (
	GranularityPeriod  Granularity = "period"
	GranularityGroup   Granularity = "group"
	GranularityStudent Granularity = "student"
)

// Level converts a granularity to an ordinal so that role limits can be
// compared with integer comparison.
func (g Granularity) Level() int {
	switch g {
	case GranularityPeriod:
		return 1
	case GranularityGroup:
		return 2
	case GranularityStudent:
		return 3
	default:
		return 0
	}
}

// User is an authenticated principal.
type User struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
}

// Group is a teaching group / class.
type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// StudentRecord is one local mock observation: a student's score in a period,
// together with the topic-level weak points detected for that student.
type StudentRecord struct {
	StudentID  string             `json:"studentId"`
	GroupID    string             `json:"groupId"`
	Period     string             `json:"period"`
	Score      float64            `json:"score"`
	WeakTopics map[string]float64 `json:"weakTopics"`
}
