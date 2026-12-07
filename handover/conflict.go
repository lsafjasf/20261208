package handover

import "sync"

// ConcurrentOutcome 记录一个并发交接申请的裁决结果。
type ConcurrentOutcome struct {
	Index   int
	Request HandoffRequest
	Result  *ApplyResult
	Err     error
	Winner  bool
}

// RunConcurrentApplies 让多个交接请求在同一 Service（同一存储目录）上并发申请。
// 每个 Apply 内部都持有进程内互斥与跨进程 flock，因此临界区串行执行：
// 相同幂等键重复申请返回同一单；同一课程的不同请求只有一个能成为唯一生效记录，
// 其余收到 *ConflictError 并写入 conflicts.json。
func RunConcurrentApplies(svc *Service, requests []HandoffRequest) []ConcurrentOutcome {
	outcomes := make([]ConcurrentOutcome, len(requests))
	var wg sync.WaitGroup
	for i, req := range requests {
		wg.Add(1)
		go func(i int, req HandoffRequest) {
			defer wg.Done()
			res, err := svc.Apply(req)
			outcomes[i] = ConcurrentOutcome{
				Index:   i,
				Request: req,
				Result:  res,
				Err:     err,
				Winner:  err == nil && res != nil && !res.Replayed,
			}
		}(i, req)
	}
	wg.Wait()
	return outcomes
}

// CountWinners 统计并发结果中真正新生效的数量。
func CountWinners(outcomes []ConcurrentOutcome) int {
	n := 0
	for _, o := range outcomes {
		if o.Winner {
			n++
		}
	}
	return n
}
