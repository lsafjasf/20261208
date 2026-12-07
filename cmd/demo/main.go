// demo 端到端演示：多义词本地展开、录入/撤回、锁定组、模型升级、
// 编码历史回看，以及撤回时点/改码理由/重算范围的 JSON 留痕。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"feedback"
)

func main() {
	dir := filepath.Join(os.TempDir(), "feedback-demo")
	if err := os.RemoveAll(dir); err != nil {
		fail(err)
	}
	engine, err := feedback.NewEngine(dir)
	if err != nil {
		fail(err)
	}

	mustOK(engine.AddResponse("r1", "p1", "north", "The bank near the river: late delivery, terrible!", 1))
	mustOK(engine.AddResponse("r2", "p2", "north", "I need a bank loan; smooth service and good support", 1.5))
	mustOK(engine.AddResponse("r3", "p3", "south", "Broken quality item, awful packaging", 1))

	// 锁定 south 组：之后的任何重算都跳过它，统计保持冻结。
	must(engine.LockGroup("south"))

	// 撤回 r1：未锁定的 north 组立即重算，人员 p1 永久拉黑。
	if _, err := engine.Withdraw("r1", "duplicate submission"); err != nil {
		fail(err)
	}

	// 撤回人员重新提交必须被拒绝。
	if _, err := engine.AddResponse("r4", "p1", "north", "trying to re-enter", 1); err != feedback.ErrPersonBlocked {
		fail(fmt.Errorf("expected ErrPersonBlocked, got %v", err))
	}

	// 改码：旧编码保留，理由写入审计。
	mustOK(engine.Recode("r2", "v1", "service", "positive", "reviewer confirmed service topic"))

	// 模型升级：north 组按 v2 重算，south 锁定组跳过。
	must(engine.UpgradeModel("v2", "topic model v2 rollout"))

	// 解锁后 south 组按当前口径重算。
	must(engine.UnlockGroup("south"))

	stats := engine.AllStats()
	audit := engine.AuditLog()
	history, _ := engine.CodingHistory("r2")

	printJSON("group stats", stats)
	printJSON("r2 coding history (old versions retained)", history)
	printJSON("withdrawals (timestamps retained)", engine.Withdrawals())
	printJSON("audit log (reason + recalc scope)", audit)

	fmt.Printf("\nJSON files written under: %s\n  - %s\n  - %s\n",
		dir, feedback.StatePath(dir), feedback.AuditPath(dir))
}

func must(err error) {
	if err != nil {
		fail(err)
	}
}

func mustOK[T any](_ T, err error) { must(err) }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "demo failed:", err)
	os.Exit(1)
}

func printJSON(title string, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		fail(err)
	}
	fmt.Printf("\n=== %s ===\n%s\n", title, data)
}
