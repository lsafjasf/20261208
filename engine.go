package feedback

import (
	"sort"
	"sync"
)

// Engine 是问卷反馈分析引擎。所有方法都在同一把互斥锁下运行，
// 状态与审计日志以 JSON 文件持久化，可在进程重启后恢复。
type Engine struct {
	mu       sync.Mutex
	dir      string
	clock    Clock
	expander *MockExpander
	coder    *Coder

	responses    map[string]*Response
	weights      map[string]WeightEntry
	groups       map[string]GroupState
	frozenStats  map[string]GroupStats
	withdrawals  []Withdrawal
	blocked      map[string]Withdrawal
	modelVersion string
	auditSeq     int64
	audit        []AuditEntry
}

// NewEngine 打开（或初始化）目录 dir 下的引擎，自动加载已有 JSON 状态。
func NewEngine(dir string) (*Engine, error) {
	return newEngine(dir, WallClock{})
}

// NewEngineWithClock 与 NewEngine 相同，但允许注入时钟，便于测试撤回时点。
func NewEngineWithClock(dir string, clock Clock) (*Engine, error) {
	return newEngine(dir, clock)
}

func newEngine(dir string, clock Clock) (*Engine, error) {
	e := &Engine{
		dir:          dir,
		clock:        clock,
		expander:     NewMockExpander(nil),
		coder:        NewCoder(),
		responses:    make(map[string]*Response),
		weights:      make(map[string]WeightEntry),
		groups:       make(map[string]GroupState),
		frozenStats:  make(map[string]GroupStats),
		blocked:      make(map[string]Withdrawal),
		modelVersion: "v1",
	}
	var snap snapshot
	snap.Responses = e.responses
	snap.Weights = e.weights
	snap.Groups = e.groups
	snap.Blocked = e.blocked
	ok, err := readJSONFile(StatePath(dir), &snap)
	if err != nil {
		return nil, err
	}
	if ok {
		e.responses = snap.Responses
		e.weights = snap.Weights
		e.groups = snap.Groups
		e.withdrawals = snap.Withdrawals
		e.blocked = snap.Blocked
		e.modelVersion = snap.ModelVersion
		e.auditSeq = snap.AuditSeq
		if e.responses == nil {
			e.responses = make(map[string]*Response)
		}
		if e.weights == nil {
			e.weights = make(map[string]WeightEntry)
		}
		if e.groups == nil {
			e.groups = make(map[string]GroupState)
		}
		if e.frozenStats == nil {
			e.frozenStats = make(map[string]GroupStats)
		}
		if snap.FrozenStats != nil {
			e.frozenStats = snap.FrozenStats
		}
		if e.blocked == nil {
			e.blocked = make(map[string]Withdrawal)
		}
	}
	var entries []AuditEntry
	if _, err := readJSONFile(AuditPath(dir), &entries); err != nil {
		return nil, err
	}
	e.audit = entries
	return e, nil
}

// persistLocked 把状态与审计日志分别原子写入两个 JSON 文件。
// 调用方必须持有 e.mu。
func (e *Engine) persistLocked() error {
	snap := snapshot{
		Responses:    e.responses,
		Weights:      e.weights,
		Groups:       e.groups,
		FrozenStats:  e.frozenStats,
		Withdrawals:  e.withdrawals,
		Blocked:      e.blocked,
		ModelVersion: e.modelVersion,
		AuditSeq:     e.auditSeq,
	}
	if err := writeJSONAtomic(StatePath(e.dir), snap); err != nil {
		return err
	}
	return writeJSONAtomic(AuditPath(e.dir), e.audit)
}

// appendAuditLocked 追加一条审计记录并统一填充序号与时间。
func (e *Engine) appendAuditLocked(entry AuditEntry) AuditEntry {
	e.auditSeq++
	entry.Seq = e.auditSeq
	entry.At = e.clock.Now()
	e.audit = append(e.audit, entry)
	return entry
}

// recomputeLocked 重算给定分组的统计：未锁定组立即重算，锁定组跳过并
// 保留冻结快照。返回实际重算的组与因锁定跳过的组（均去重、排序）。
func (e *Engine) recomputeLocked(groups []string) (recalc []string, skipped []string) {
	seen := make(map[string]bool)
	for _, groupID := range groups {
		if groupID == "" || seen[groupID] {
			continue
		}
		seen[groupID] = true
		if e.groups[groupID].Locked {
			skipped = append(skipped, groupID)
			continue
		}
		recalc = append(recalc, groupID)
	}
	sort.Strings(recalc)
	sort.Strings(skipped)
	return recalc, skipped
}

// rebuildGroupStats 依据当前活跃答卷与最新编码重建单个分组的统计。
func (e *Engine) rebuildGroupStats(groupID string) GroupStats {
	stats := GroupStats{
		GroupID:    groupID,
		Topics:     make(map[string]float64),
		Sentiments: make(map[string]float64),
	}
	persons := make(map[string]bool)
	ids := make([]string, 0)
	for id, resp := range e.responses {
		if resp.Active && resp.GroupID == groupID {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		resp := e.responses[id]
		stats.ResponseCount++
		stats.WeightTotal += resp.Weight
		persons[resp.PersonID] = true
		coding, ok := resp.CurrentCoding()
		if !ok {
			continue
		}
		stats.Topics[coding.Topic] += resp.Weight
		stats.Sentiments[coding.Sentiment] += resp.Weight
	}
	stats.Headcount = len(persons)
	return stats
}
