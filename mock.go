package main

// mockVersionV1 is the old curriculum standard (local mock, replayed offline).
func mockVersionV1() CurriculumVersion {
	return CurriculumVersion{
		ID: "v1",
		Objectives: map[string]Objective{
			"OBJ-READ":  {ID: "OBJ-READ", Title: "识字与朗读"},
			"OBJ-COMP":  {ID: "OBJ-COMP", Title: "段落理解", Prereqs: []string{"OBJ-READ"}},
			"OBJ-WRITE": {ID: "OBJ-WRITE", Title: "短文写作", Prereqs: []string{"OBJ-COMP"}},
		},
		Chapters: map[string]Chapter{
			"CH-1": {ID: "CH-1", Title: "第一单元 朗读", ObjectiveIDs: []string{"OBJ-READ"}},
			"CH-2": {ID: "CH-2", Title: "第二单元 理解与写作", ObjectiveIDs: []string{"OBJ-COMP", "OBJ-WRITE"}},
		},
		Activities: map[string]Activity{
			"ACT-1": {ID: "ACT-1", ChapterID: "CH-1", Title: "晨读打卡", ObjectiveIDs: []string{"OBJ-READ"}},
			"ACT-2": {ID: "ACT-2", ChapterID: "CH-2", Title: "段落精读", ObjectiveIDs: []string{"OBJ-COMP"}, DependsOn: []string{"ACT-1"}},
			"ACT-3": {ID: "ACT-3", ChapterID: "CH-2", Title: "仿写练习", ObjectiveIDs: []string{"OBJ-WRITE"}, DependsOn: []string{"ACT-2"}},
		},
	}
}

// mockVersionV2 is the new standard: OBJ-COMP gains a new prerequisite and
// OBJ-WRITE is re-titled, so dependent activities must be reordered.
func mockVersionV2() CurriculumVersion {
	return CurriculumVersion{
		ID: "v2",
		Objectives: map[string]Objective{
			"OBJ-READ":  {ID: "OBJ-READ", Title: "识字与朗读"},
			"OBJ-VOCAB": {ID: "OBJ-VOCAB", Title: "词语积累", Prereqs: []string{"OBJ-READ"}},
			"OBJ-COMP":  {ID: "OBJ-COMP", Title: "段落理解", Prereqs: []string{"OBJ-READ", "OBJ-VOCAB"}},
			"OBJ-WRITE": {ID: "OBJ-WRITE", Title: "篇章写作", Prereqs: []string{"OBJ-COMP"}},
		},
		Chapters: map[string]Chapter{
			"CH-1": {ID: "CH-1", Title: "第一单元 朗读", ObjectiveIDs: []string{"OBJ-READ"}},
			"CH-2": {ID: "CH-2", Title: "第二单元 理解与写作", ObjectiveIDs: []string{"OBJ-VOCAB", "OBJ-COMP", "OBJ-WRITE"}},
		},
		Activities: map[string]Activity{
			"ACT-1": {ID: "ACT-1", ChapterID: "CH-1", Title: "晨读打卡", ObjectiveIDs: []string{"OBJ-READ"}},
			"ACT-2": {ID: "ACT-2", ChapterID: "CH-2", Title: "段落精读", ObjectiveIDs: []string{"OBJ-VOCAB", "OBJ-COMP"}, DependsOn: []string{"ACT-1"}},
			"ACT-4": {ID: "ACT-4", ChapterID: "CH-2", Title: "篇章构思", ObjectiveIDs: []string{"OBJ-WRITE"}, DependsOn: []string{"ACT-2"}},
		},
	}
}

// mockPlans returns lesson plans written against v1.
func mockPlans() []LessonPlan {
	return []LessonPlan{
		{ID: "PLAN-A", Title: "三班语文教案", VersionID: "v1", ActivityIDs: []string{"ACT-1", "ACT-2", "ACT-3"}},
		{ID: "PLAN-B", Title: "社团阅读教案", VersionID: "v1", ActivityIDs: []string{"ACT-1"}},
	}
}

// mockSessions returns class sessions; completed ones keep their snapshot.
func mockSessions() []ClassSession {
	return []ClassSession{
		{ID: "CLS-1", PlanID: "PLAN-A", HeldAt: "2026-09-10", Completed: true,
			ObjectiveSnapshot: []string{"OBJ-READ", "OBJ-COMP"}},
		{ID: "CLS-2", PlanID: "PLAN-A", HeldAt: "2026-12-20", Completed: false},
		{ID: "CLS-3", PlanID: "PLAN-B", HeldAt: "2026-12-22", Completed: false},
	}
}

// mockMaterials and mockTasks are assigned against v1 activities.
func mockMaterials() []Material {
	return []Material{
		{ID: "MAT-1", Title: "精读讲义(打印)", ActivityID: "ACT-2"},
		{ID: "MAT-2", Title: "仿写模板", ActivityID: "ACT-3"},
	}
}

func mockTasks() []LearningTask {
	return []LearningTask{
		{ID: "TSK-1", Title: "课后仿写作业", ActivityID: "ACT-3"},
		{ID: "TSK-2", Title: "精读批注提交", ActivityID: "ACT-2"},
	}
}
