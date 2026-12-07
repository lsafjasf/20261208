// Package loc 用 Go 标准库在运行时输出判定代码的文件与行号，
// 让每一条过滤/失效结论都能回溯到产生它的源码位置。
package loc

import (
	"fmt"
	"runtime"
)

// Here 返回调用点向上 skip 层的 "file:line" 定位。
func Here(skip int) string {
	_, file, line, ok := runtime.Caller(skip + 1)
	if !ok {
		return "unknown:0"
	}
	return fmt.Sprintf("%s:%d", trimPath(file), line)
}

func trimPath(file string) string {
	for i := len(file) - 1; i >= 0; i-- {
		if file[i] == '/' {
			return file[i+1:]
		}
	}
	return file
}
