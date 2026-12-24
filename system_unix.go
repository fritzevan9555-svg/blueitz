//go:build !windows

package main

import (
	"os"
	"os/exec"
	"syscall"
)

func registries() []string { return []string{join(home, "Library/Caches/TemporaryItems/avd/running")} }
func alive(pid int) bool   { return syscall.Kill(pid, 0) == nil }
func detach(c *exec.Cmd)   { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
func lock(name string) (func(), error) {
	f, e := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); e != nil {
		f.Close()
		return nil, e
	}
	return func() { f.Close() }, nil
}
