package handover

import (
	"os"
	"path/filepath"
	"syscall"
)

// lockFileName 是跨进程互斥锁文件：并发交接的多个进程通过 flock 串行化
// 临界区，配合 effective-handoff.json 的唯一生效记录保证只有一个生效。
const lockFileName = "handoff.lock"

// processLock 持有一个阻塞式 advisory flock。
type processLock struct {
	file *os.File
}

// acquireProcessLock 在 dir 下打开（必要时创建）锁文件并加排他锁。
// 进程退出或崩溃时内核自动释放锁。
func acquireProcessLock(dir string) (*processLock, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, lockFileName)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return &processLock{file: f}, nil
}

// release 释放 flock 并关闭文件。
func (l *processLock) release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
}
