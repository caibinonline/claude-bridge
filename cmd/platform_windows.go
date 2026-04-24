//go:build windows
package main

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func sysProcAttr() *syscall.SysProcAttr {
	// On Windows, we can use CREATE_NEW_PROCESS_GROUP if needed,
	// but Setsid equivalent isn't directly in SysProcAttr the same way.
	return &syscall.SysProcAttr{}
}

func killProcess(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

func isProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	// On Windows, tasklist is a reliable way to check if a PID exists.
	cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), strconv.Itoa(pid))
}
