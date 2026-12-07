package review

import "errors"

type SeedResult struct {
	Schedule        *ScheduleResult
	LockedTaskID    string
	CompletedTaskID string
}

func (s *Service) SeedDemo(capacity int) (*SeedResult, error) {
	if capacity <= 0 {
		capacity = 60
	}
	if _, err := s.Init(capacity); err != nil {
		return nil, err
	}
	if _, err := s.CreateCourse("course-math", "数学"); err != nil {
		return nil, err
	}
	if _, err := s.CreateCourse("course-lang", "语言与人文"); err != nil {
		return nil, err
	}
	today := s.today()
	cards := []AddCardInput{
		{ID: "card-function", CourseID: "course-math", Title: "二次函数与图像", Mastery: 0.35,
			DueDate: today, Deadline: AddDays(today, 2), EstimateMinutes: 20},
		{ID: "card-probability", CourseID: "course-math", Title: "条件概率", Mastery: 0.55,
			DueDate: today, Deadline: AddDays(today, 1), EstimateMinutes: 15},
		{ID: "card-english", CourseID: "course-lang", Title: "英语长难句", Mastery: 0.75,
			DueDate: AddDays(today, -1), Deadline: today, EstimateMinutes: 20},
		{ID: "card-index", CourseID: "course-lang", Title: "数据库索引", Mastery: 0.85,
			DueDate: today, Deadline: AddDays(today, 3), EstimateMinutes: 25},
		{ID: "card-history", CourseID: "course-lang", Title: "近代史纲要", Mastery: 0.40,
			DueDate: AddDays(today, 2), Deadline: AddDays(today, 5), EstimateMinutes: 15},
	}
	tasks := make(map[string]*Task, len(cards))
	for _, input := range cards {
		_, task, err := s.AddCard(input)
		if err != nil {
			return nil, err
		}
		tasks[input.ID] = task
	}
	probability := tasks["card-probability"]
	if probability == nil {
		return nil, errors.New("seed task for probability card was not created")
	}
	if _, err := s.Lock(LockInput{
		TaskID:    probability.ID,
		StartDate: today,
		EndDate:   AddDays(today, 1),
		Reason:    "明天有面试，必须今晚复习",
	}); err != nil {
		return nil, err
	}
	index := tasks["card-index"]
	if index == nil {
		return nil, errors.New("seed task for index card was not created")
	}
	completed, _, err := s.Complete(CompleteInput{
		TaskID:         index.ID,
		Date:           today,
		DurationMinute: 25,
		MasteryChange:  0.10,
	})
	if err != nil {
		return nil, err
	}
	schedule, err := s.Plan(today, 7)
	if err != nil {
		return nil, err
	}
	return &SeedResult{
		Schedule:        schedule,
		LockedTaskID:    probability.ID,
		CompletedTaskID: completed.ID,
	}, nil
}
