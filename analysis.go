package groupdep

import (
	"fmt"
	"sort"
)

// BuildItems 从本地 mock 中把退选学生遗留的小组依赖逐项拆开。
// 顺序固定为：笔记类 5 项（所有权 → 他组笔记 ACL 残留 → 引用边 → 跟踪边），
// 任务类 4 项（按任务顺序：依赖边先于该任务自身所有权）。
func BuildItems(m *MockData, studentID string) []DependencyItem {
	stu, ok := m.Member(studentID)
	if !ok {
		return nil
	}
	name := stu.Name
	var items []DependencyItem

	// 笔记所有权：作者为退选学生的共享笔记。
	for _, n := range m.Notes {
		if n.AuthorID != studentID {
			continue
		}
		grant := grantOf(n.ACL, studentID)
		if grant == nil {
			continue
		}
		items = append(items, DependencyItem{
			ID:              "DI-" + n.ID + "-OWN",
			StudentID:       studentID,
			Kind:            "note-ownership",
			ResourceType:    "note",
			ResourceID:      n.ID,
			ResourceTitle:   n.Title,
			Edge:            fmt.Sprintf("共享笔记 %s《%s》由 %s 创建/持有，权限角色 %s", n.ID, n.Title, name, grant.Role),
			Detail:          "笔记状态 " + n.Status,
			CounterpartyIDs: aclCounterparties(n.ACL, studentID),
			OriginalGrant:   grant,
			OriginalOwnerID: studentID,
			SnapshotStatus:  n.Status,
		})
	}

	// 非退选学生 authored 的笔记：ACL 残留授权、references 引用边、tracking 跟踪边。
	for _, n := range m.Notes {
		if n.AuthorID == studentID {
			continue
		}
		for i := range n.ACL {
			g := n.ACL[i]
			if g.MemberID != studentID {
				continue
			}
			grant := g
			items = append(items, DependencyItem{
				ID:              fmt.Sprintf("DI-%s-ACL", n.ID),
				StudentID:       studentID,
				Kind:            "note-permission",
				ResourceType:    "note",
				ResourceID:      n.ID,
				ResourceTitle:   n.Title,
				Edge:            fmt.Sprintf("共享笔记 %s《%s》的 ACL 中仍有 %s 的 %s 权限", n.ID, n.Title, name, g.Role),
				Detail:          "权限记录需决定保留/归档随材料/移交接收人",
				CounterpartyIDs: []string{n.AuthorID},
				OriginalGrant:   &grant,
				SnapshotStatus:  n.Status,
			})
		}
		for _, refID := range n.References {
			target, exists := m.Note(refID)
			if !exists || target.AuthorID != studentID {
				continue
			}
			items = append(items, DependencyItem{
				ID:            fmt.Sprintf("DI-%s-REF-%s", n.ID, refID),
				StudentID:     studentID,
				Kind:          "note-reference",
				ResourceType:  "note",
				ResourceID:    n.ID,
				ResourceTitle: n.Title,
				Edge: fmt.Sprintf("共享笔记 %s《%s》通过 references 引用了 %s 的 note《%s %s》",
					n.ID, n.Title, name, target.ID, target.Title),
				Detail:          fmt.Sprintf("引用边 %s → %s", n.ID, refID),
				CounterpartyIDs: []string{n.AuthorID},
				SnapshotStatus:  n.Status,
			})
		}
		for _, taskID := range n.Tracking {
			target, exists := m.Task(taskID)
			if !exists || target.AssigneeID != studentID {
				continue
			}
			items = append(items, DependencyItem{
				ID:            fmt.Sprintf("DI-%s-REF-%s", n.ID, taskID),
				StudentID:     studentID,
				Kind:          "note-reference",
				ResourceType:  "note",
				ResourceID:    n.ID,
				ResourceTitle: n.Title,
				Edge: fmt.Sprintf("共享笔记 %s《%s》通过 tracking 引用了 %s 的 task《%s %s》",
					n.ID, n.Title, name, target.ID, target.Title),
				Detail:          fmt.Sprintf("引用边 %s → %s", n.ID, taskID),
				CounterpartyIDs: []string{n.AuthorID},
				SnapshotStatus:  n.Status,
			})
		}
	}

	// 任务类：每个任务先产出指向退选学生负责任务的依赖边，再产出自身所有权项。
	for _, t := range m.Tasks {
		for _, depID := range t.DependsOn {
			dep, exists := m.Task(depID)
			if !exists || dep.AssigneeID != studentID {
				continue
			}
			var counterparties []string
			if t.AssigneeID != studentID {
				counterparties = []string{t.AssigneeID}
			}
			items = append(items, DependencyItem{
				ID:            fmt.Sprintf("DI-%s-DEP-%s", t.ID, depID),
				StudentID:     studentID,
				Kind:          "task-dependency",
				ResourceType:  "task",
				ResourceID:    t.ID,
				ResourceTitle: t.Title,
				Edge: fmt.Sprintf("任务 %s《%s》依赖任务 %s《%s》，后者负责人为 %s",
					t.ID, t.Title, dep.ID, dep.Title, name),
				Detail:          fmt.Sprintf("依赖边 %s → %s", t.ID, depID),
				CounterpartyIDs: counterparties,
				SnapshotStatus:  t.Status,
			})
		}
		if t.AssigneeID == studentID {
			grant := ACLGrant{MemberID: studentID, Role: "assignee"}
			items = append(items, DependencyItem{
				ID:              "DI-" + t.ID + "-OWN",
				StudentID:       studentID,
				Kind:            "task-ownership",
				ResourceType:    "task",
				ResourceID:      t.ID,
				ResourceTitle:   t.Title,
				Edge:            fmt.Sprintf("任务 %s《%s》的负责人是 %s", t.ID, t.Title, name),
				Detail:          taskOwnershipDetail(t.Status),
				CounterpartyIDs: append([]string(nil), t.CollaboratorIDs...),
				OriginalGrant:   &grant,
				OriginalOwnerID: studentID,
				SnapshotStatus:  t.Status,
			})
		}
	}
	return items
}

func taskOwnershipDetail(status string) string {
	switch status {
	case "completed":
		return "任务状态 completed（已完成，内容与状态不回退）"
	case "in_progress":
		return "任务状态 in_progress（进行中，存在未完成代办）"
	default:
		return "任务状态 " + status
	}
}

func grantOf(grants []ACLGrant, memberID string) *ACLGrant {
	for i := range grants {
		if grants[i].MemberID == memberID {
			g := grants[i]
			return &g
		}
	}
	return nil
}

func aclCounterparties(acl []ACLGrant, studentID string) []string {
	var out []string
	for _, g := range acl {
		if g.MemberID != studentID {
			out = append(out, g.MemberID)
		}
	}
	return out
}

func containsID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// BuildDestinations 为每个带原权限/归属的依赖项生成一条去向追踪记录，
// 初始全部 pending 且 blocking，进入 JSON 阻塞台账。
func BuildDestinations(items []DependencyItem, now string) []PermissionDestination {
	var out []PermissionDestination
	for _, it := range items {
		if it.OriginalGrant == nil {
			continue
		}
		out = append(out, PermissionDestination{
			ID:           "PD-" + it.ID,
			ItemID:       it.ID,
			MemberID:     it.OriginalGrant.MemberID,
			Role:         it.OriginalGrant.Role,
			ResourceType: it.ResourceType,
			ResourceID:   it.ResourceID,
			State:        "pending",
			Resolution:   "尚未处置",
			Blocking:     true,
			CreatedAt:    now,
			UpdatedAt:    now,
		})
	}
	return out
}

// ---- 影响报告模型 ----

type AffectedMember struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Role    string   `json:"role"`
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
}

type AffectedTask struct {
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	Status          string   `json:"status"`
	AssigneeID      string   `json:"assignee_id"`
	DependencyDepth int      `json:"dependency_depth"`
	DependencyPath  []string `json:"dependency_path"`
	Reasons         []string `json:"reasons"`
}

type AffectedNote struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
	AuthorID string   `json:"author_id"`
	Reasons  []string `json:"reasons"`
}

type ImpactSummary struct {
	Items           int `json:"items"`
	TaskItems       int `json:"task_items"`
	NoteItems       int `json:"note_items"`
	AffectedMembers int `json:"affected_members"`
	AffectedTasks   int `json:"affected_tasks"`
	AffectedNotes   int `json:"affected_notes"`
	TransitiveTasks int `json:"transitive_tasks"`
}

type ImpactReport struct {
	StudentID       string           `json:"student_id"`
	StudentName     string           `json:"student_name"`
	GroupID         string           `json:"group_id"`
	Items           []DependencyItem `json:"items"`
	AffectedMembers []AffectedMember `json:"affected_members"`
	AffectedTasks   []AffectedTask   `json:"affected_tasks"`
	AffectedNotes   []AffectedNote   `json:"affected_notes"`
	Summary         ImpactSummary    `json:"summary"`
}

// BuildImpactReport 计算受影响成员、任务传递链与笔记，输出与 impact.json 对齐的报告。
func BuildImpactReport(m *MockData, studentID string, items []DependencyItem) *ImpactReport {
	stu, _ := m.Member(studentID)
	tasks := buildAffectedTasks(m, studentID)
	notes := buildAffectedNotes(m, studentID, items)
	members := buildAffectedMembers(m, studentID, items, tasks, notes)

	taskItems, noteItems := 0, 0
	for _, it := range items {
		if it.ResourceType == "task" {
			taskItems++
		} else {
			noteItems++
		}
	}
	transitive := 0
	for _, t := range tasks {
		if t.DependencyDepth > 0 {
			transitive++
		}
	}
	return &ImpactReport{
		StudentID:       studentID,
		StudentName:     stu.Name,
		GroupID:         m.Group.ID,
		Items:           items,
		AffectedMembers: members,
		AffectedTasks:   tasks,
		AffectedNotes:   notes,
		Summary: ImpactSummary{
			Items:           len(items),
			TaskItems:       taskItems,
			NoteItems:       noteItems,
			AffectedMembers: len(members),
			AffectedTasks:   len(tasks),
			AffectedNotes:   len(notes),
			TransitiveTasks: transitive,
		},
	}
}

// propagationChains 返回从每个退选学生负责的任务出发、沿“被依赖”方向
// 可达的传播链；key 为受影响任务 ID，value 为按根任务 mock 顺序排列的链。
func propagationChains(m *MockData, studentID string) map[string][][]string {
	rev := map[string][]string{}
	for _, t := range m.Tasks {
		for _, dep := range t.DependsOn {
			rev[dep] = append(rev[dep], t.ID)
		}
	}
	var roots []string
	for _, t := range m.Tasks {
		if t.AssigneeID == studentID {
			roots = append(roots, t.ID)
		}
	}
	chains := map[string][][]string{}
	for _, root := range roots {
		// BFS 沿反向边展开，记录 root -> ... -> current 的路径。
		queue := [][]string{{root}}
		seen := map[string]bool{root: true}
		for len(queue) > 0 {
			path := queue[0]
			queue = queue[1:]
			cur := path[len(path)-1]
			if cur != root {
				chains[cur] = append(chains[cur], append([]string(nil), path...))
			}
			for _, next := range rev[cur] {
				if seen[next] {
					continue
				}
				seen[next] = true
				queue = append(queue, append(append([]string(nil), path...), next))
			}
		}
	}
	return chains
}

func buildAffectedTasks(m *MockData, studentID string) []AffectedTask {
	chains := propagationChains(m, studentID)
	studentName := studentID
	if stu, ok := m.Member(studentID); ok {
		studentName = stu.Name
	}
	var out []AffectedTask
	for _, t := range m.Tasks {
		owned := t.AssigneeID == studentID
		reachChains := chains[t.ID]
		if !owned && len(reachChains) == 0 {
			continue
		}
		reasons := []string{}
		// 其他学生负责根任务传播到本任务的链原因（按根顺序，BFS 结果已按根遍历顺序）。
		for _, ch := range reachChains {
			root := ch[0]
			reasons = append(reasons, fmt.Sprintf("任务依赖链 %s 最终指向 %s 负责的 %s",
				joinPath(ch), studentID, root))
		}
		if owned {
			reasons = append(reasons, fmt.Sprintf("退选学生 %s 是该任务负责人", studentName))
		}
		path := []string{t.ID}
		depth := 0
		if !owned {
			shortest := shortestChain(reachChains)
			path = shortest
			depth = len(shortest) - 1
		}
		out = append(out, AffectedTask{
			ID: t.ID, Title: t.Title, Status: t.Status, AssigneeID: t.AssigneeID,
			DependencyDepth: depth, DependencyPath: path, Reasons: reasons,
		})
	}
	return out
}

func shortestChain(chains [][]string) []string {
	best := chains[0]
	for _, ch := range chains[1:] {
		if len(ch) < len(best) {
			best = ch
		}
	}
	return best
}

func joinPath(p []string) string {
	out := ""
	for i, x := range p {
		if i > 0 {
			out += " → "
		}
		out += x
	}
	return out
}

func buildAffectedNotes(m *MockData, studentID string, items []DependencyItem) []AffectedNote {
	seen := map[string]bool{}
	var ids []string
	for _, it := range items {
		if it.ResourceType == "note" && !seen[it.ResourceID] {
			seen[it.ResourceID] = true
			ids = append(ids, it.ResourceID)
		}
	}
	// 按 mock 笔记顺序输出。
	sort.SliceStable(ids, func(i, j int) bool {
		return noteIndex(m, ids[i]) < noteIndex(m, ids[j])
	})
	var out []AffectedNote
	for _, id := range ids {
		n, ok := m.Note(id)
		if !ok {
			continue
		}
		reasons := []string{}
		for _, it := range items {
			if it.ResourceType == "note" && it.ResourceID == id {
				reasons = append(reasons, it.Edge)
			}
		}
		if n.AuthorID == studentID && isReferencedByOtherNote(m, id) {
			reasons = append(reasons, "被 "+referrerNote(m, id)+" 引用，且持有退选学生遗留内容")
		}
		out = append(out, AffectedNote{
			ID: n.ID, Title: n.Title, Status: n.Status, AuthorID: n.AuthorID, Reasons: reasons,
		})
	}
	return out
}

func noteIndex(m *MockData, id string) int {
	for i, n := range m.Notes {
		if n.ID == id {
			return i
		}
	}
	return 1<<30 - 1
}

func isReferencedByOtherNote(m *MockData, targetID string) bool {
	return referrerNote(m, targetID) != ""
}

func referrerNote(m *MockData, targetID string) string {
	for _, n := range m.Notes {
		if n.ID == targetID {
			continue
		}
		if containsID(n.References, targetID) {
			return n.ID
		}
	}
	return ""
}

func buildAffectedMembers(m *MockData, studentID string, items []DependencyItem, tasks []AffectedTask, notes []AffectedNote) []AffectedMember {
	ordered := orderedMemberIDs(m, studentID)
	var out []AffectedMember
	for _, id := range ordered {
		mem, _ := m.Member(id)
		var reasons []string
		if id == studentID {
			reasons = append(reasons, "退选学生本人：全部遗留依赖关系的原关系方，账号记录保留")
			for _, at := range tasks {
				if at.AssigneeID == id {
					reasons = append(reasons, fmt.Sprintf("受影响任务 %s《%s》的负责人", at.ID, at.Title))
				}
			}
			for _, an := range notes {
				n, _ := m.Note(an.ID)
				if an.AuthorID == id {
					reasons = append(reasons, fmt.Sprintf("受影响笔记 %s《%s》的作者/持有人", an.ID, an.Title))
				}
				if role := noteACLRole(n, id); role != "" {
					reasons = append(reasons, fmt.Sprintf("受影响笔记 %s 的权限持有人（%s）", an.ID, role))
				}
			}
		} else {
			for _, it := range items {
				if containsID(it.CounterpartyIDs, id) {
					reasons = append(reasons, "关联依赖项 "+it.ID+"："+it.Edge)
				}
			}
			for _, at := range tasks {
				t, _ := m.Task(at.ID)
				if at.AssigneeID == id {
					reasons = append(reasons, fmt.Sprintf("受影响任务 %s《%s》的负责人", at.ID, at.Title))
				} else if containsID(t.CollaboratorIDs, id) {
					reasons = append(reasons, fmt.Sprintf("受影响任务 %s 的协作成员", at.ID))
				}
			}
			for _, an := range notes {
				n, _ := m.Note(an.ID)
				if an.AuthorID == id {
					reasons = append(reasons, fmt.Sprintf("受影响笔记 %s《%s》的作者/持有人", an.ID, an.Title))
				}
				if role := noteACLRole(n, id); role != "" {
					reasons = append(reasons, fmt.Sprintf("受影响笔记 %s 的权限持有人（%s）", an.ID, role))
				}
			}
		}
		if len(reasons) == 0 {
			continue
		}
		out = append(out, AffectedMember{
			ID: mem.ID, Name: mem.Name, Role: mem.Role, Status: mem.Status, Reasons: reasons,
		})
	}
	return out
}

// orderedMemberIDs 输出顺序：其他学生按 ID 升序，然后退选学生本人，最后教师按 ID 升序。
func orderedMemberIDs(m *MockData, studentID string) []string {
	var otherStudents, teachers []string
	for _, mem := range m.Members {
		switch {
		case mem.ID == studentID:
			// 稍后插入
		case mem.Role == "teacher":
			teachers = append(teachers, mem.ID)
		default:
			otherStudents = append(otherStudents, mem.ID)
		}
	}
	sort.Strings(otherStudents)
	sort.Strings(teachers)
	out := append([]string{}, otherStudents...)
	out = append(out, studentID)
	out = append(out, teachers...)
	return out
}
