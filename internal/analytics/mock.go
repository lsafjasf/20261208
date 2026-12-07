package analytics

import "learninganalytics/internal/models"

// SparseThreshold is the minimum number of underlying individuals a result
// must aggregate before exact statistics and drill-down are permitted.
// Below it, only a coarse interval is returned.
const SparseThreshold = 5

// MockUsers are the demo principals, one per role.
func MockUsers() []models.User {
	return []models.User{
		{ID: "u-admin", Name: "Admin", Role: models.RoleAdmin},
		{ID: "u-teacher", Name: "Teacher", Role: models.RoleTeacher},
		{ID: "u-student", Name: "Student", Role: models.RoleStudent},
	}
}

// MockGroups returns groups, several of which are intentionally sparse so the
// small-sample interval behavior is observable with local data.
func MockGroups() []models.Group {
	return []models.Group{
		{ID: "g-big", Name: "Grade 7 / Class 1"},
		{ID: "g-small-a", Name: "Grade 7 / Elective A"},
		{ID: "g-small-b", Name: "Grade 8 / Elective B"},
	}
}

func weak(algebra, geometry, reading float64) map[string]float64 {
	return map[string]float64{
		"algebra":  algebra,
		"geometry": geometry,
		"reading":  reading,
	}
}

// MockRecords is the local mock dataset. g-big has enough individuals; the
// elective groups have only two students each and are therefore sparse.
func MockRecords() []models.StudentRecord {
	return []models.StudentRecord{
		{StudentID: "s1", GroupID: "g-big", Period: "2026-Q1", Score: 88, WeakTopics: weak(0.4, 0.2, 0.1)},
		{StudentID: "s2", GroupID: "g-big", Period: "2026-Q1", Score: 72, WeakTopics: weak(0.7, 0.3, 0.2)},
		{StudentID: "s3", GroupID: "g-big", Period: "2026-Q1", Score: 95, WeakTopics: weak(0.1, 0.1, 0.0)},
		{StudentID: "s4", GroupID: "g-big", Period: "2026-Q1", Score: 65, WeakTopics: weak(0.8, 0.6, 0.4)},
		{StudentID: "s5", GroupID: "g-big", Period: "2026-Q1", Score: 80, WeakTopics: weak(0.3, 0.5, 0.2)},
		{StudentID: "s6", GroupID: "g-big", Period: "2026-Q1", Score: 58, WeakTopics: weak(0.9, 0.7, 0.6)},
		{StudentID: "s1", GroupID: "g-big", Period: "2026-Q2", Score: 91, WeakTopics: weak(0.3, 0.2, 0.1)},
		{StudentID: "s2", GroupID: "g-big", Period: "2026-Q2", Score: 78, WeakTopics: weak(0.5, 0.3, 0.2)},
		{StudentID: "s3", GroupID: "g-big", Period: "2026-Q2", Score: 97, WeakTopics: weak(0.1, 0.0, 0.0)},
		{StudentID: "s4", GroupID: "g-big", Period: "2026-Q2", Score: 70, WeakTopics: weak(0.7, 0.5, 0.3)},
		{StudentID: "s5", GroupID: "g-big", Period: "2026-Q2", Score: 84, WeakTopics: weak(0.2, 0.4, 0.2)},
		{StudentID: "s6", GroupID: "g-big", Period: "2026-Q2", Score: 66, WeakTopics: weak(0.8, 0.6, 0.5)},
		{StudentID: "s7", GroupID: "g-small-a", Period: "2026-Q1", Score: 74, WeakTopics: weak(0.6, 0.4, 0.3)},
		{StudentID: "s8", GroupID: "g-small-a", Period: "2026-Q1", Score: 69, WeakTopics: weak(0.7, 0.5, 0.2)},
		{StudentID: "s7", GroupID: "g-small-a", Period: "2026-Q2", Score: 79, WeakTopics: weak(0.5, 0.3, 0.2)},
		{StudentID: "s8", GroupID: "g-small-a", Period: "2026-Q2", Score: 73, WeakTopics: weak(0.6, 0.4, 0.3)},
		{StudentID: "s9", GroupID: "g-small-b", Period: "2026-Q1", Score: 83, WeakTopics: weak(0.4, 0.6, 0.1)},
		{StudentID: "s10", GroupID: "g-small-b", Period: "2026-Q1", Score: 90, WeakTopics: weak(0.2, 0.3, 0.1)},
	}
}
