package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"

	"github.com/spf13/cobra"
)

type task struct {
	name  string
	pipes []io.ReadCloser
}

var (
	errInvalidTask = errors.New("invalid task")
)

var (
	version = "dev"

	rootCmd = &cobra.Command{
		Use:     "devrun",
		Short:   "A small tool that runs your local dev stack",
		Version: version,

		RunE: run,
	}
)

func init() {
	rootCmd.Flags().StringArrayP("task", "t", nil, "task name and command to run (e.g., web=npm run dev)")
}

func main() {
	cobra.CheckErr(rootCmd.Execute())
}

func run(cmd *cobra.Command, args []string) error {
	taskFlag, err := cmd.Flags().GetStringArray("task")

	if err != nil {
		return err
	}

	var tasks []task
	var waits []func() error

	for _, t := range taskFlag {
		name, rest, found := strings.Cut(t, "=")
		if !found {
			return errInvalidTask
		}

		command := strings.Split(rest, " ")
		executable, args := command[0], command[1:]

		c := exec.Command(executable, args...)
		c.Env = append(os.Environ(),
			"FORCE_COLOR=1",
			"CLICOLOR_FORCE=1",
			"TERM=xterm-256color",
		)
		stdout, err := c.StdoutPipe()
		if err != nil {
			return err
		}
		stderr, err := c.StderrPipe()
		if err != nil {
			return err
		}

		if err := c.Start(); err != nil {
			return err
		}

		tasks = append(tasks, task{name, []io.ReadCloser{stdout, stderr}})
		waits = append(waits, func() error { return c.Wait() })
	}

	os.Stdout.Write([]byte("\x1b[2J\x1b[H"))

	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, t := range tasks {
		prefix := fmt.Appendf(nil, "\n[%s] ", t.name)
		stdout, stderr := t.pipes[0], t.pipes[1]

		wg.Go(func() {
			b := make([]byte, 4*1024)

			for {
				n, err := stdout.Read(b)

				if n > 0 {
					mu.Lock()
					os.Stdout.Write(bytes.ReplaceAll(b[:n], []byte{'\n'}, prefix))
					mu.Unlock()
				}

				if err != nil {
					if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.EIO) {
						fmt.Println(err)
					}
					return
				}
			}
		})

		wg.Go(func() {
			b := make([]byte, 4*1024)

			for {
				n, err := stderr.Read(b)

				if n > 0 {
					mu.Lock()
					os.Stdout.Write(b[:n])
					mu.Unlock()
				}

				if err != nil {
					if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.EIO) {
						fmt.Println(err)
					}
					return
				}
			}
		})
	}

	wg.Wait()
	for _, wait := range waits {
		if err := wait(); err != nil {
			return err
		}
	}

	return nil
}
