//go:build !windows
package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/coderabbit214/claude-bridge/internal/app"
)

func isPidAliveOS(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

func getProcCWDOS(pid int) string {
	if pid <= 0 {
		return ""
	}
	out, err := exec.Command("lsof", "-p", strconv.Itoa(pid), "-a", "-d", "cwd", "-Fn").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") {
			return strings.TrimPrefix(line, "n")
		}
	}
	return ""
}

func mkfifo(path string, mode uint32) error {
	return syscall.Mkfifo(path, mode)
}

func unblockPipeOS(pipePath string) {
	f, err := syscall.Open(pipePath, syscall.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err == nil {
		syscall.Close(f)
	}
}

func openPipeWriterOS(path string, timeout time.Duration) (io.WriteCloser, error) {
	deadline := time.Now().Add(timeout)
	for {
		f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0600)
		if err == nil {
			return f, nil
		}
		if !errors.Is(err, syscall.ENXIO) && !errors.Is(err, syscall.ENOENT) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func launchClaudeInTerminalOS(workDir, sid, outputPipePath, inputPipePath string) error {
	launchDir := filepath.Join(os.TempDir(), "claude-bridge-launch")
	if err := os.MkdirAll(launchDir, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(registryDir, 0700); err != nil {
		return err
	}

	muxPath, err := app.AssetPath("scripts", "claude_bridge_mux.py")
	if err != nil {
		return err
	}
	manifestPath := filepath.Join(registryDir, sid+".json")
	scriptPath := filepath.Join(launchDir, sid+".command")
	scriptBody := fmt.Sprintf(`#!/bin/zsh
set -euo pipefail
cleanup() {
  rm -f %s %s %s
}
trap cleanup EXIT INT TERM
cd %s
export CLAUDE_SESSION_ID=%s
export CLAUDE_HOOK_PIPE=%s
cat > %s <<EOF
{"id":"%s","pid":$$,"work_dir":%s,"input_pipe":%s,"output_pipe":%s}
EOF
printf '%%s\n' %s
python3 %s %s -- claude
`, shellQuote(inputPipePath), shellQuote(outputPipePath), shellQuote(manifestPath),
		shellQuote(workDir),
		shellQuote(sid),
		shellQuote(outputPipePath),
		shellQuote(manifestPath),
		sid,
		strconv.Quote(workDir),
		strconv.Quote(inputPipePath),
		strconv.Quote(outputPipePath),
		shellQuote("[claude-bridge] session #"+sid+" ready"),
		shellQuote(muxPath),
		shellQuote(inputPipePath),
	)
	if err := os.WriteFile(scriptPath, []byte(scriptBody), 0700); err != nil {
		return err
	}

	cmd := exec.Command("open", "-a", "Terminal", scriptPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}
