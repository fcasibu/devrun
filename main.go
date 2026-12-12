package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

type task struct {
	cmd    *exec.Cmd
	stdout *os.File
	stderr *os.File
	err    error
}

var (
	errInvalidTask = errors.New("invalid task")
)

var (
	version = "dev"

	rootCmd = &cobra.Command{
		Use:           "devrun",
		Short:         "A small tool that runs your local dev stack",
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,

		RunE: run,
	}
)

func init() {
	rootCmd.Flags().StringArrayP("task", "t", nil, "task name and command to run (e.g., web=npm run dev)")
	_ = rootCmd.MarkFlagRequired("task")
}

func main() {
	cobra.CheckErr(rootCmd.Execute())
}

func run(cmd *cobra.Command, args []string) error {
	taskFlag, err := cmd.Flags().GetStringArray("task")
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var tasks []*task
	var children, output sync.WaitGroup
	var mu sync.Mutex
	var launchErr error
	var once sync.Once

	for _, flag := range taskFlag {
		if ctx.Err() != nil {
			break
		}
		name, command, found := strings.Cut(flag, "=")
		if !found {
			launchErr = errInvalidTask
			break
		}

		t, err := startTask(command)
		if err != nil {
			launchErr = fmt.Errorf("%s: %w", name, err)
			break
		}
		defer t.stdout.Close()
		defer t.stderr.Close()
		tasks = append(tasks, t)

		children.Go(func() {
			if err := t.cmd.Wait(); err != nil {
				t.err = fmt.Errorf("%s: %w", name, err)
			}
		})

		write := func(b []byte) {
			once.Do(func() { os.Stdout.Write([]byte("\x1b[2J\x1b[H")) })
			mu.Lock()
			defer mu.Unlock()
			os.Stdout.Write(b)
		}

		output.Go(func() {
			prefix := fmt.Appendf(nil, "[%s] ", name)
			start := true

			drain(t.stdout, func(b []byte) {
				for len(b) > 0 {
					if start {
						write(prefix)
						start = false
					}
					if idx := bytes.IndexByte(b, '\n'); idx != -1 {
						write(b[:idx+1])
						start = true
						b = b[idx+1:]
					} else {
						write(b)
						break
					}
				}
			})
		})

		output.Go(func() {
			drain(t.stderr, write)
		})
	}

	if launchErr == nil {
		done := make(chan struct{})
		go func() {
			children.Wait()
			output.Wait()
			close(done)
		}()

		select {
		case <-done:
			if ctx.Err() == nil {
				for _, t := range tasks {
					if t.err != nil {
						return t.err
					}
				}
				return nil
			}
		case <-ctx.Done():
		}
	}

	killErr := stopTasks(tasks)
	children.Wait()
	output.Wait()
	return errors.Join(launchErr, killErr)
}

func startTask(command string) (*task, error) {
	parts := strings.Split(command, " ")
	cmd := exec.Command(parts[0], parts[1:]...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Env = append(os.Environ(),
		"FORCE_COLOR=1",
		"CLICOLOR_FORCE=1",
		"TERM=xterm-256color",
	)

	stdout, stdoutWriter, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer stdoutWriter.Close()
	stderr, stderrWriter, err := os.Pipe()
	if err != nil {
		stdout.Close()
		return nil, err
	}
	defer stderrWriter.Close()

	cmd.Stdout, cmd.Stderr = stdoutWriter, stderrWriter
	if err := cmd.Start(); err != nil {
		stdout.Close()
		stderr.Close()
		return nil, err
	}
	return &task{cmd: cmd, stdout: stdout, stderr: stderr}, nil
}

func drain(pipe io.Reader, write func([]byte)) {
	b := make([]byte, 4*1024)
	for {
		n, err := pipe.Read(b)
		if n > 0 {
			write(b[:n])
		}
		if err != nil {
			return
		}
	}
}

func stopTasks(tasks []*task) error {
	var groups []int
	for _, t := range tasks {
		group := -t.cmd.Process.Pid
		if err := syscall.Kill(group, syscall.SIGTERM); !errors.Is(err, syscall.ESRCH) {
			groups = append(groups, group)
		}
	}

	timeout := time.NewTimer(time.Second * 5)
	defer timeout.Stop()
	ticker := time.NewTicker(time.Millisecond * 25)
	defer ticker.Stop()

	for len(groups) > 0 {
		select {
		case <-ticker.C:
			active := groups[:0]
			for _, group := range groups {
				if err := syscall.Kill(group, syscall.SIGTERM); !errors.Is(err, syscall.ESRCH) {
					active = append(active, group)
				}
			}
			groups = active
		case <-timeout.C:
			var killErr error
			for _, group := range groups {
				if err := syscall.Kill(group, syscall.SIGKILL); !errors.Is(err, syscall.ESRCH) {
					killErr = errors.Join(killErr, err)
				}
			}

			return killErr
		}
	}

	return nil
}
