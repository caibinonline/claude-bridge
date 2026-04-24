//go:build windows
package session

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/coderabbit214/claude-bridge/internal/app"
)

func isPidAliveOS(pid int) bool {
	if pid <= 0 {
		return false
	}
	// On Windows, Signal(0) doesn't work, but we can check if the process is still running
	// by trying to get its handle or using tasklist.
	// A more reliable way in Go is to check if Wait() returns immediately.
	// But we don't want to block.
	// For now, let's use tasklist as a simple check.
	cmd := exec.Command("tasklist", "/FI", fmt.Sprintf("PID eq %d", pid), "/NH")
	out, err := cmd.Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), strconv.Itoa(pid))
}

func getProcCWDOS(pid int) string {
	if pid <= 0 {
		return ""
	}
	// Use PowerShell to get the CWD of a process.
	cmdStr := fmt.Sprintf("(Get-Process -Id %d).Path | Split-Path -Parent", pid)
	out, err := exec.Command("powershell", "-Command", cmdStr).Output()
	if err != nil {
		// Fallback to trying to get the Path property directly if above fails
		cmdStr = fmt.Sprintf("(Get-WmiObject Win32_Process -Filter \"ProcessId=%d\").ExecutablePath | Split-Path -Parent", pid)
		out, err = exec.Command("powershell", "-Command", cmdStr).Output()
		if err != nil {
			return ""
		}
	}
	return strings.TrimSpace(string(out))
}

func mkfifo(path string, mode uint32) error {
	// On Windows, we don't have FIFOs. We'll use regular files and poll.
	// Just ensure the parent directory exists.
	// The file itself will be created by the writer or when we first write to it.
	return nil 
}

func unblockPipeOS(pipePath string) {
	// No-op on Windows.
}

func openPipeWriterOS(path string, timeout time.Duration) (io.WriteCloser, error) {
	// On Windows, if we're using regular files as pipes, just open for appending.
	// We might want to use a timeout to wait for the file to be created.
	deadline := time.Now().Add(timeout)
	for {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err == nil {
			return f, nil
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
	scriptPath := filepath.Join(launchDir, sid+".bat")
	
	// Create manifest manually first so the bridge can see it
	manifestBody := fmt.Sprintf(`{"id":"%s","pid":0,"work_dir":%s,"input_pipe":%s,"output_pipe":%s}`,
		sid, strconv.Quote(workDir), strconv.Quote(inputPipePath), strconv.Quote(outputPipePath))
	if err := os.WriteFile(manifestPath, []byte(manifestBody), 0600); err != nil {
		return err
	}

	scriptBody := fmt.Sprintf(`@echo off
set CLAUDE_SESSION_ID=%s
set CLAUDE_HOOK_PIPE=%s
cd /d %s
echo [claude-bridge] session #%s ready
python "%s" "%s" -- claude
del "%s"
`, sid, outputPipePath, workDir, sid, muxPath, inputPipePath, manifestPath)

	if err := os.WriteFile(scriptPath, []byte(scriptBody), 0700); err != nil {
		return err
	}

	// Use 'start' to open in a new window. 'cmd /c' is needed for 'start'.
	cmd := exec.Command("cmd", "/c", "start", "cmd", "/k", scriptPath)
	return cmd.Run()
}
