package main

import (
	"fmt"
	"os"
)

func usage() {
	fmt.Fprintln(os.Stderr, `用法: expipe <命令> [参数]

  init                        初始化流程状态文件
  add                         添加步骤
  set-param                   修改步骤参数（联动资源与依赖）
  validate                    共同校验流程版本与安全前置条件
  move                        拖动步骤到指定位置（显示冲突）
  run                         顺序执行步骤（支持 mock 失败）
  restart                     失败后核对资源与前置产物并重启
  submit                      幂等提交（重复提交不产生并行副本）
  status                      查看执行状态与资源释放记录

通用参数: -state <路径>（默认 pipeline.json）`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "init":
		err = cmdInit(os.Args[2:])
	case "add":
		err = cmdAdd(os.Args[2:])
	case "set-param":
		err = cmdSetParam(os.Args[2:])
	case "validate":
		err = cmdValidate(os.Args[2:])
	case "move":
		err = cmdMove(os.Args[2:])
	case "run":
		err = cmdRun(os.Args[2:])
	case "restart":
		err = cmdRestart(os.Args[2:])
	case "submit":
		err = cmdSubmit(os.Args[2:])
	case "status":
		err = cmdStatus(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "未知命令 %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
