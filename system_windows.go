package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func registries() []string {
	return []string{join(os.TempDir(), "avd", "running"), join(os.Getenv("LOCALAPPDATA"), "Temp", "avd", "running"), join(android, "avd", "running")}
}
func alive(pid int) bool {
	h, e := syscall.OpenProcess(0x1000, false, uint32(pid))
	if e != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) == nil && code == 259
}
func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} }
func lock(name string) (func(), error) {
	p, e := syscall.UTF16PtrFromString(name)
	if e != nil {
		return nil, e
	}
	for i := 0; i < 150; i++ {
		h, e := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
		if e == nil {
			return func() { syscall.CloseHandle(h) }, nil
		}
		if e != syscall.Errno(32) {
			return nil, e
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil, fmt.Errorf("Blueitz is busy")
}
