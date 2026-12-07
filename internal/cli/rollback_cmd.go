package cli

import (
	"fmt"

	"summaryrank/internal/store"
)

// cmdRollback 把当前指针恢复到指定冻结轮次，并按冻结快照重渲染摘要。
func cmdRollback(c Config, args []string) error {
	roundID, ok := flagValue(args, "--round")
	if !ok {
		return fmt.Errorf("rollback requires --round <id>")
	}
	tag := flagName(args, "--tag", roundID+"-rollback")

	st, err := store.LoadState(c.statePath())
	if err != nil {
		return err
	}
	if _, err := st.Rollback(roundID, c.Now); err != nil {
		return err
	}
	if err := st.Save(c.statePath()); err != nil {
		return err
	}
	snap, err := st.LoadSnapshot(c.stateDir(), roundID)
	if err != nil {
		return err
	}
	s := buildSummary(snap, c.Now)
	if err := writeSummaryNamed(c, tag, s, nil); err != nil {
		return err
	}
	fmt.Printf("rolled back current pointer to frozen round %s (inputSha=%s)\n",
		roundID, store.Short(snap.InputCanonicalSha256))
	return nil
}

// cmdRender 按冻结快照重新渲染某轮摘要。
func cmdRender(c Config, args []string) error {
	roundID, ok := flagValue(args, "--round")
	if !ok {
		return fmt.Errorf("render requires --round <id>")
	}
	tag := flagName(args, "--tag", roundID)
	s, err := renderCurrent(c, roundID)
	if err != nil {
		return err
	}
	if err := writeSummaryNamed(c, tag, s, nil); err != nil {
		return err
	}
	fmt.Printf("rendered round %s as %s\n", roundID, tag)
	return nil
}
