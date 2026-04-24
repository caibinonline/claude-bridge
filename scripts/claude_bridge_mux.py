#!/usr/bin/env python3

import os
import sys
import time
import subprocess
import threading
import selectors

def write_all(fd, data):
    if hasattr(os, 'write'):
        view = memoryview(data)
        offset = 0
        while offset < len(view):
            offset += os.write(fd, view[offset:])
    else:
        fd.write(data)
        fd.flush()

def main():
    if len(sys.argv) < 4 or "--" not in sys.argv[1:]:
        print("usage: claude_bridge_mux.py <input-pipe> -- <command> [args...]", file=sys.stderr)
        return 2

    sep = sys.argv.index("--")
    input_pipe = sys.argv[1]
    cmd_args = sys.argv[sep + 1 :]
    
    if sys.platform == "win32":
        return run_windows(input_pipe, cmd_args)
    else:
        return run_unix(input_pipe, cmd_args)

def run_unix(input_pipe, cmd_args):
    import pty
    import termios
    import tty
    import signal

    pid, master_fd = pty.fork()
    if pid == 0:
        os.execvp(cmd_args[0], cmd_args)

    selector = selectors.DefaultSelector()
    stdin_fd = sys.stdin.fileno()
    stdout_fd = sys.stdout.fileno()
    selector.register(master_fd, selectors.EVENT_READ, "pty")
    
    try:
        selector.register(stdin_fd, selectors.EVENT_READ, "stdin")
        stdin_registered = True
    except OSError:
        stdin_registered = False

    pipe_fd = None
    pipe_buf = b""
    stdin_tty = os.isatty(stdin_fd)
    old_attrs = None
    if stdin_tty and stdin_registered:
        old_attrs = termios.tcgetattr(stdin_fd)
        tty.setraw(stdin_fd)

    def sync_window_size(*_args):
        import fcntl
        try:
            winsize = fcntl.ioctl(stdin_fd, termios.TIOCGWINSZ, b"\0" * 8)
            fcntl.ioctl(master_fd, termios.TIOCSWINSZ, winsize)
        except OSError:
            pass

    signal.signal(signal.SIGWINCH, sync_window_size)
    sync_window_size()

    try:
        while True:
            if pipe_fd is None:
                try:
                    pipe_fd = os.open(input_pipe, os.O_RDONLY | os.O_NONBLOCK)
                    selector.register(pipe_fd, selectors.EVENT_READ, "pipe")
                except OSError:
                    pass

            try:
                child_pid, status = os.waitpid(pid, os.WNOHANG)
                if child_pid == pid:
                    return os.WEXITSTATUS(status) if os.WIFEXITED(status) else 0
            except ChildProcessError:
                break

            for key, _ in selector.select(timeout=0.2):
                source = key.data
                fd = key.fileobj if isinstance(key.fileobj, int) else key.fileobj.fileno()
                try:
                    data = os.read(fd, 4096)
                except OSError:
                    data = b""

                if not data:
                    if source == "pipe" and pipe_fd is not None:
                        selector.unregister(pipe_fd)
                        os.close(pipe_fd)
                        pipe_fd = None
                        continue

                if source == "pty":
                    os.write(stdout_fd, data)
                elif source == "pipe":
                    pipe_buf += data
                    while b"\n" in pipe_buf:
                        line, pipe_buf = pipe_buf.split(b"\n", 1)
                        os.write(master_fd, line + b"\r")
                else:
                    os.write(master_fd, data)
    finally:
        if old_attrs is not None:
            termios.tcsetattr(stdin_fd, termios.TCSADRAIN, old_attrs)
    return 0

def run_windows(input_pipe, cmd_args):
    # On Windows, we launch the command and use a thread to monitor the input "pipe" (file).
    # Since we are already in a new terminal window (launched by 'start cmd'),
    # the process will have its own console.
    
    proc = subprocess.Popen(cmd_args, stdin=subprocess.PIPE, bufsize=0)
    
    def pipe_worker():
        last_pos = 0
        while proc.poll() is None:
            if os.path.exists(input_pipe):
                try:
                    with open(input_pipe, "rb") as f:
                        f.seek(last_pos)
                        data = f.read()
                        if data:
                            last_pos = f.tell()
                            # Inject data into process stdin
                            if b"\n" in data:
                                for line in data.split(b"\n"):
                                    if line:
                                        proc.stdin.write(line + b"\r\n")
                                        proc.stdin.flush()
                            else:
                                proc.stdin.write(data)
                                proc.stdin.flush()
                except Exception:
                    pass
            time.sleep(0.5)

    def stdin_worker():
        # This allows local interaction in the terminal window
        while proc.poll() is None:
            try:
                line = sys.stdin.readline()
                if line:
                    proc.stdin.write(line.encode())
                    proc.stdin.flush()
            except Exception:
                break

    t1 = threading.Thread(target=pipe_worker, daemon=True)
    t2 = threading.Thread(target=stdin_worker, daemon=True)
    t1.start()
    t2.start()
    
    return proc.wait()

if __name__ == "__main__":
    sys.exit(main())
