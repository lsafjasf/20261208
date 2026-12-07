package handover

// MockCourseID 是 mock 场景中的课程 ID。
const MockCourseID = "course-go124"

// Mock 组织中的固定用户 ID。
const (
	MockOwnerAlice     = "u-alice" // 陈岚：原课程负责人
	MockRecipientBob   = "u-bob"   // 鲍迪：冲突任务 A 的接收人
	MockRecipientCarol = "u-carol" // 卡罗：冲突任务 B 的接收人
	MockProducerLin    = "u-lin"   // 林越：素材制作
	MockErrataZhou     = "u-zhou"  // 周敏：勘误编辑
	MockApproverWu     = "u-wu"    // 吴衡：审批人
	MockAdminHR        = "u-hr"    // 人事/权限管理员
)

// MockOrg 返回本地 mock 组织名册：一门 Go 1.24 课程与完整职责角色。
// 所有数据均在进程内确定性构造，不访问任何外部服务。
func MockOrg() *Org {
	return &Org{
		Courses: []Course{
			{ID: MockCourseID, Title: "《Go 1.24 标准库实战》", OwnerID: MockOwnerAlice},
		},
		Users: []User{
			{
				ID: MockOwnerAlice, Name: "陈岚（原课程负责人）",
				Roles:       []string{"course_owner"},
				Permissions: []Permission{PermCourseOwner, PermCourseRead},
				Active:      true,
			},
			{
				ID: MockRecipientBob, Name: "鲍迪（接收人）",
				Roles: []string{"course_owner"},
				Permissions: []Permission{
					PermCourseOwner, PermCourseRead,
					PermMaterialWrite, PermErrataReview, PermApprovalApprove,
				},
				Active: true,
			},
			{
				ID: MockRecipientCarol, Name: "卡罗（候选接收人）",
				Roles:       []string{"course_owner"},
				Permissions: []Permission{PermCourseOwner, PermCourseRead},
				Active:      true,
			},
			{
				ID: MockProducerLin, Name: "林越（素材制作）",
				Roles:       []string{"material_producer"},
				Permissions: []Permission{PermMaterialWrite, PermCourseRead},
				Active:      true,
			},
			{
				ID: MockErrataZhou, Name: "周敏（勘误编辑）",
				Roles:       []string{"errata_editor"},
				Permissions: []Permission{PermErrataReview, PermCourseRead},
				Active:      true,
			},
			{
				ID: MockApproverWu, Name: "吴衡（审批人）",
				Roles:       []string{"approver"},
				Permissions: []Permission{PermApprovalApprove, PermCourseRead},
				Active:      true,
			},
			{
				ID: MockAdminHR, Name: "何理（权限管理员）",
				Roles:       []string{"admin"},
				Permissions: []Permission{PermAdmin, PermCourseRead},
				Active:      true,
			},
		},
	}
}

// MockSeedTasks 返回课程负责人交接时必须按职责拆开的三类事项：
// 未做素材 2 项、待处理勘误 2 项、审批事项 2 项。
func MockSeedTasks() []WorkTask {
	return []WorkTask{
		{
			ID: "t-mat-1", Category: DutyMaterial,
			Title:  "录制第 6 章《iter 包与范围函数》讲解视频",
			Detail: "脚本已定稿，待录制 3 段，每段不超过 12 分钟",
		},
		{
			ID: "t-mat-2", Category: DutyMaterial,
			Title:  "补齐 sync.OnceFunc 示例的终端截图与流程图",
			Detail: "缺 2 张 go run 输出截图和 1 张并发时序图",
		},
		{
			ID: "t-err-1", Category: DutyErrata,
			Title:  "勘误 E-2026-017：ServeMux 模式表遗漏 {$} 结尾匹配",
			Detail: "读者已复现，需修订正文表格并补充练习答案",
		},
		{
			ID: "t-err-2", Category: DutyErrata,
			Title:  "勘误 E-2026-021：os.Root 示例路径笔误",
			Detail: "作者已回复修订方案，待编辑合入并回归",
		},
		{
			ID: "t-app-1", Category: DutyApproval,
			Title:  "第 7 章 weak/unique 新特性内容大纲审批",
			Detail: "教研已提交，等待教务审批以锁定排期",
		},
		{
			ID: "t-app-2", Category: DutyApproval,
			Title:  "题库新增 12 道 Go 1.24 特性题目的上线审批",
			Detail: "教研已签，尚缺教务终审",
		},
	}
}

// MockMainRequest 是演示主交接单：陈岚 -> 鲍迪，携带三类职责事项。
func MockMainRequest() HandoffRequest {
	return HandoffRequest{
		Key:      "demo-main-alice-bob",
		Source:   "local-mock:main",
		CourseID: MockCourseID,
		FromID:   MockOwnerAlice,
		ToID:     MockRecipientBob,
		Tasks:    MockSeedTasks(),
	}
}

// MockConflictRequests 从本地 mock 注入一对冲突交接任务：
// 同一课程、同一原负责人，却分别交给鲍迪与卡罗，且任务包不同。
// 两者并发申请时，唯一生效记录只允许一个进程/请求胜出。
func MockConflictRequests() []HandoffRequest {
	primary := MockMainRequest()
	primary.Key = "mock-conflict-A"
	primary.Source = "local-mock:conflict-A"

	rivalTasks := MockSeedTasks()
	rivalTasks = append(rivalTasks, WorkTask{
		ID:       "t-mat-3",
		Category: DutyMaterial,
		Title:    "补录结业项目《并发抓取器》演示视频",
		Detail:   "冲突任务 B 追加的紧急素材，A 包中不存在",
	})
	rival := HandoffRequest{
		Key:      "mock-conflict-B",
		Source:   "local-mock:conflict-B",
		CourseID: MockCourseID,
		FromID:   MockOwnerAlice,
		ToID:     MockRecipientCarol,
		Tasks:    rivalTasks,
	}
	return []HandoffRequest{primary, rival}
}

// MockConflictSource 是冲突交接任务的本地注入源，形状与未来的真实
// 任务源同形（返回请求列表），测试与 CLI 均通过它注入冲突。
type MockConflictSource struct {
	org *Org
}

// NewMockConflictSource 创建本地 mock 冲突源。
func NewMockConflictSource() *MockConflictSource {
	return &MockConflictSource{org: MockOrg()}
}

// Org 返回 mock 名册。
func (m *MockConflictSource) Org() *Org { return m.org }

// InjectConflictTasks 注入一对冲突交接任务。
func (m *MockConflictSource) InjectConflictTasks() []HandoffRequest {
	return MockConflictRequests()
}
