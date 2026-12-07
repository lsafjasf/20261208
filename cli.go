package groupdep

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// CLI 持有输出流，便于测试捕获 stdout/stderr。
type CLI struct {
	out io.Writer
	err io.Writer
}

func NewCLI(out, errOut io.Writer) *CLI {
	return &CLI{out: out, err: errOut}
}

// gateBlocked 表示门禁核验结果为 BLOCKED：报告已输出，Run 以退出码 1 结束，
// 但不再额外打印 groupdep: 错误前缀。
type gateBlocked struct{}

func (gateBlocked) Error() string { return "verify blocked" }

type cliArgs struct {
	positional []string
	values     map[string]string
	bools      map[string]bool
}

// parseArgs 宽松解析 -name value / -name=value / -bool，且允许标志出现在
// 位置参数之后；位置参数按出现顺序保留。
func parseArgs(args []string) cliArgs {
	a := cliArgs{values: map[string]string{}, bools: map[string]bool{}}
	for i := 0; i < len(args); i++ {
		tok := args[i]
		if strings.HasPrefix(tok, "-") && tok != "-" {
			name := strings.TrimPrefix(tok, "-")
			value := ""
			hasEq := false
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				value = name[eq+1:]
				name = name[:eq]
				hasEq = true
			}
			if name == "json" {
				a.bools["json"] = true
				continue
			}
			if !hasEq && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				value = args[i]
			}
			a.values[name] = value
		} else {
			a.positional = append(a.positional, tok)
		}
	}
	return a
}

func (a cliArgs) dir() string {
	if d := a.values["dir"]; d != "" {
		return d
	}
	return "data"
}

func (a cliArgs) now() string { return nowRFC3339(a.values["now"]) }

// Run 执行一次命令行调用并返回进程退出码。
func (c *CLI) Run(argv []string) int {
	if len(argv) == 0 {
		fmt.Fprint(c.out, UsageText)
		return 0
	}
	cmd := argv[0]
	switch cmd {
	case "-h", "--help", "help":
		fmt.Fprint(c.out, UsageText)
		return 0
	case "seed", "withdraw", "impact", "check", "resolve", "confirm", "verify", "destinations", "transfers", "notifications":
	default:
		fmt.Fprintf(c.err, "groupdep: 未知命令 %s\n", cmd)
		return 2
	}
	a := parseArgs(argv[1:])
	st := NewStore(a.dir())
	var err error
	switch cmd {
	case "seed":
		err = c.cmdSeed(st)
	case "withdraw":
		err = c.cmdWithdraw(st, a)
	case "impact":
		err = c.cmdImpact(st, a)
	case "check":
		err = c.cmdCheck(st, a)
	case "resolve":
		err = c.cmdResolve(st, a)
	case "confirm":
		err = c.cmdConfirm(st, a)
	case "verify":
		err = c.cmdVerify(st, a)
	case "destinations":
		err = c.cmdDestinations(st, a)
	case "transfers":
		err = c.cmdTransfers(st, a)
	case "notifications":
		err = c.cmdNotifications(st, a)
	}
	if err != nil {
		var blocked gateBlocked
		if errors.As(err, &blocked) {
			return 1
		}
		fmt.Fprintf(c.err, "groupdep: %s\n", err.Error())
		return 1
	}
	return 0
}

func (c *CLI) cmdSeed(st *Store) error {
	path, err := SeedMock(st)
	if err != nil {
		return err
	}
	fmt.Fprintf(c.out, "已写入本地 mock：%s\n", path)
	return nil
}

func (c *CLI) cmdWithdraw(st *Store, a cliArgs) error {
	sid := a.values["student"]
	if sid == "" {
		return errors.New("用法: withdraw -student ID")
	}
	mock, err := st.LoadMock()
	if err != nil {
		return err
	}
	if _, ok := mock.Member(sid); !ok {
		return fmt.Errorf("未知成员 %s", sid)
	}
	now := a.now()
	items := BuildItems(mock, sid)
	pds := BuildDestinations(items, now)

	wd := Withdrawal{ID: "WDR-" + sid, StudentID: sid, GroupID: mock.Group.ID, CreatedAt: now, AccountRetained: true}
	var wl WithdrawalLedger
	if _, err := st.LoadJSON(fileWithdrawals, &wl); err != nil {
		return err
	}
	replaced := false
	for i := range wl.Withdrawals {
		if wl.Withdrawals[i].ID == wd.ID {
			wl.Withdrawals[i] = wd
			replaced = true
			break
		}
	}
	if !replaced {
		wl.Withdrawals = append(wl.Withdrawals, wd)
	}
	if err := st.SaveJSON(fileWithdrawals, wl); err != nil {
		return err
	}

	checklist := Checklist{
		WithdrawalID:           wd.ID,
		StudentID:              sid,
		GroupID:                mock.Group.ID,
		CreatedAt:              now,
		AccountRetained:        true,
		Items:                  items,
		PermissionDestinations: pds,
	}
	if err := st.SaveJSON(fileChecklist, checklist); err != nil {
		return err
	}

	// 可变的原权限去向台账初始化为 5 条阻塞记录；已存在则保留后续处置结果。
	exists, err := st.LoadJSON(fileDestinations, &PermissionDestinationLedger{})
	if err != nil {
		return err
	}
	if !exists {
		if err := st.SaveJSON(fileDestinations, PermissionDestinationLedger{Destinations: pds}); err != nil {
			return err
		}
	}
	// 其余台账在退选时即建立空文件（nil 切片序列化为 null），
	// 让“未产生任何处置/移交/通知”的状态也能在 JSON 台账中被持续读取。
	if ok, _ := st.LoadJSON(fileDispositions, &DispositionLedger{}); !ok {
		if err := st.SaveJSON(fileDispositions, DispositionLedger{}); err != nil {
			return err
		}
	}
	if ok, _ := st.LoadJSON(fileTransfers, &TransferLedger{}); !ok {
		if err := st.SaveJSON(fileTransfers, TransferLedger{}); err != nil {
			return err
		}
	}
	if ok, _ := st.LoadJSON(fileNotifications, &NotificationLedger{}); !ok {
		if err := st.SaveJSON(fileNotifications, NotificationLedger{}); err != nil {
			return err
		}
	}

	fmt.Fprintf(c.out, "已记录退选 %s（%s）；账号 %s 保留未删除。\n", wd.ID, now, sid)
	fmt.Fprintf(c.out, "生成逐项拆分清单 checklist.json：%d 个依赖项，%d 条原权限去向进入 JSON 阻塞台账。\n",
		len(items), len(pds))
	return nil
}

func (c *CLI) cmdImpact(st *Store, a cliArgs) error {
	sid := a.values["student"]
	if sid == "" {
		return errors.New("用法: impact -student ID [-out FILE]")
	}
	mock, err := st.LoadMock()
	if err != nil {
		return err
	}
	if _, ok := mock.Member(sid); !ok {
		return fmt.Errorf("未知成员 %s", sid)
	}
	items := BuildItems(mock, sid)
	report := BuildImpactReport(mock, sid, items)

	if outPath := a.values["out"]; outPath != "" {
		if err := WriteJSONFile(outPath, report); err != nil {
			return err
		}
		fmt.Fprint(c.out, RenderImpactText(report))
		fmt.Fprintln(c.out)
		fmt.Fprintf(c.out, "JSON 报告已写入 %s\n", outPath)
		return nil
	}
	fmt.Fprint(c.out, RenderImpactText(report))
	return nil
}

func (c *CLI) cmdCheck(st *Store, a cliArgs) error {
	if len(a.positional) < 2 || a.values["as"] == "" {
		return errors.New("用法: check <动作> <note:ID|task:ID> -as 成员ID")
	}
	line, err := Check(st, a.positional[0], a.positional[1], a.values["as"])
	if err != nil {
		return err
	}
	fmt.Fprintln(c.out, line)
	return nil
}

func (c *CLI) cmdVerify(st *Store, a cliArgs) error {
	checklist, err := st.LoadChecklist()
	if err != nil {
		return err
	}
	disps, err := st.LoadDispositions()
	if err != nil {
		return err
	}
	transfers, err := st.LoadTransfers()
	if err != nil {
		return err
	}
	dests, err := st.LoadDestinations()
	if err != nil {
		return err
	}
	notifs, err := st.LoadNotifications()
	if err != nil {
		return err
	}
	report := BuildVerifyReport(checklist, disps, transfers, dests, notifs)
	if outPath := a.values["out"]; outPath != "" {
		if err := WriteJSONFile(outPath, report); err != nil {
			return err
		}
	}
	fmt.Fprint(c.out, RenderVerifyText(checklist, disps, transfers, report))
	if report.Result == "BLOCKED" {
		return gateBlocked{}
	}
	return nil
}

func (c *CLI) cmdDestinations(st *Store, a cliArgs) error {
	if a.bools["json"] {
		return c.printLedgerJSON(st, fileDestinations, "destinations")
	}
	l, err := st.LoadDestinations()
	if err != nil {
		return err
	}
	fmt.Fprint(c.out, RenderDestinations(l))
	return nil
}

func (c *CLI) cmdTransfers(st *Store, a cliArgs) error {
	if a.bools["json"] {
		return c.printLedgerJSON(st, fileTransfers, "transfers")
	}
	l, err := st.LoadTransfers()
	if err != nil {
		return err
	}
	fmt.Fprint(c.out, RenderTransfers(l))
	return nil
}

func (c *CLI) cmdNotifications(st *Store, a cliArgs) error {
	if a.bools["json"] {
		return c.printLedgerJSON(st, fileNotifications, "notifications")
	}
	l, err := st.LoadNotifications()
	if err != nil {
		return err
	}
	t, err := st.LoadTransfers()
	if err != nil {
		return err
	}
	fmt.Fprint(c.out, RenderNotifications(l, t))
	return nil
}

// printLedgerJSON 在 -json 模式下原样输出台账文件；文件尚未生成时输出
// 与 Go nil 切片一致的 {"<key>": null}。
func (c *CLI) printLedgerJSON(st *Store, name, key string) error {
	data, err := os.ReadFile(st.Path(name))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			empty, mErr := json.MarshalIndent(map[string]any{key: nil}, "", "  ")
			if mErr != nil {
				return mErr
			}
			_, err = c.out.Write(append(empty, '\n'))
			return nil
		}
		return err
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	_, err = c.out.Write(data)
	return err
}

// WriteJSONFile 把 v 以两格缩进 + 换行写入 path（自动建父目录，权限 0600）。
func WriteJSONFile(path string, v any) error {
	if dir := filepath.Dir(path); dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建输出目录失败: %w", err)
		}
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化 JSON 失败: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("写入 %s 失败: %w", path, err)
	}
	return nil
}
