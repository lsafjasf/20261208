// Command analytics runs a self-contained demonstration of the permissioned
// learning-analytics service against the local mock dataset. It writes
// intervals.json, authorization.json and access.json into the data directory.
package main

import (
	"encoding/json"
	"flag"
	"fmt"

	"learninganalytics/internal/analytics"
	"learninganalytics/internal/models"
	"learninganalytics/internal/permissions"
	"learninganalytics/internal/service"
	"learninganalytics/internal/store"
)

func printJSON(label string, value any) {
	fmt.Println("== " + label + " ==")
	encoded, _ := json.MarshalIndent(value, "", "  ")
	fmt.Println(string(encoded))
	fmt.Println()
}

func main() {
	dataDir := flag.String("data", "./data", "directory for the three JSON files")
	flag.Parse()

	fileStore, err := store.New(*dataDir)
	must(err)
	defer fileStore.Close()

	cache := analytics.NewCache()
	manager, err := permissions.NewManager(fileStore, cache, analytics.MockUsers())
	must(err)
	analyzer := analytics.NewAnalyzer(analytics.MockRecords(), fileStore, cache)
	svc := service.New(manager, analyzer, fileStore)

	users := indexUsers(analytics.MockUsers())
	admin := users["u-admin"]
	teacher := users["u-teacher"]
	student := users["u-student"]

	// 1. Teacher aggregates a large group (enough samples): exact stats.
	big, err := svc.Query(teacher, models.GranularityGroup, "g-big", "2026-Q1")
	must(err)
	printJSON("teacher / large group (exact stats)", big)

	// 1b. Period-over-period progress: direction plus aggregate weak points.
	progress, err := svc.Progress(teacher, "g-big", "2026-Q1", "2026-Q2")
	must(err)
	printJSON("teacher / progress Q1 -> Q2 (with weak points)", progress)

	// 1c. Progress for a sparse cohort: band movement only, no exact delta.
	sparseProgress, err := svc.Progress(teacher, "g-small-a", "2026-Q1", "2026-Q2")
	must(err)
	printJSON("teacher / sparse progress (band movement only)", sparseProgress)

	// 2. Teacher aggregates a sparse elective: interval only, no drill-down.
	small, err := svc.Query(teacher, models.GranularityGroup, "g-small-a", "2026-Q1")
	must(err)
	printJSON("teacher / sparse group (interval only)", small)

	// 3. Teacher asks for drill-down on the sparse group: denied by detail
	// permission anyway, and sparse cohorts never carry detail.
	_, drillErr := svc.DrillDown(teacher, "g-small-a", "2026-Q1")
	fmt.Printf("teacher drill-down -> %v\n\n", drillErr)

	// 4. Admin drill-down of the large group is permitted.
	adminDetail, err := svc.DrillDown(admin, "g-big", "2026-Q1")
	must(err)
	printJSON("admin / large group drill-down", adminDetail)

	// 5. Student cannot export; teacher can.
	_, studentExportErr := svc.AuthorizeExport(student, "exp-student", "period:2026-Q1")
	fmt.Printf("student export -> %v\n", studentExportErr)
	grant, err := svc.AuthorizeExport(teacher, "exp-teacher-1", "group:g-big")
	must(err)
	printJSON("teacher export grant (pinned to permission version)", grant)

	// 6. Permission change: teacher is demoted to student. Cache and the old
	// export grant are invalidated immediately.
	must(svc.ChangeRole(admin, teacher.ID, models.RoleStudent, "mid-term role review"))
	if err := svc.UseExport(teacher, "exp-teacher-1"); err != nil {
		fmt.Printf("reuse old export after role change -> %v\n\n", err)
	}

	// 7. After the change, the same teacher can no longer reach group level.
	_, postChangeErr := svc.Query(teacher, models.GranularityGroup, "g-big", "2026-Q1")
	fmt.Printf("group query after demotion -> %v\n\n", postChangeErr)

	// 8. History is retained and cannot be deleted.
	trail, err := svc.AccessTrail()
	must(err)
	fmt.Printf("immutable access trail entries: %d; delete attempt -> %v\n",
		len(trail), fileStore.DeleteAccess(1))
}

func indexUsers(users []models.User) map[string]models.User {
	indexed := make(map[string]models.User, len(users))
	for _, user := range users {
		indexed[user.ID] = user
	}
	return indexed
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
