package main

import (
	// "fmt"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"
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
	rootCmd.Flags().StringArrayP("task", "t", nil, "command to run (e.g., npm run dev)")
}

func main() {
	cobra.CheckErr(rootCmd.Execute())
}

func run(cmd *cobra.Command, args []string) error {
	tasks, err := cmd.Flags().GetStringArray("task")

	if err != nil {
		return err
	}

	var pipes [][]io.ReadCloser
	var waits []func() error

	for _, t := range tasks {
		command := strings.Split(t, " ")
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

		pipes = append(pipes, []io.ReadCloser{stdout, stderr})
		waits = append(waits, func() error {
			return c.Wait()
		})
	}

	os.Stdout.Write([]byte("\x1bc"))
	b := make([]byte, 4*1024)
	e := make([]byte, 4*1024)

	// TODO(fcasibu): figure out all the potential errors that can happen
	errChan := make(chan error)
	var mu sync.Mutex
	var muErr sync.Mutex

	for i, ps := range pipes {
		s := []byte{'\n', '['}
		s = strconv.AppendInt(s, int64(i), 10)
		s = append(s, ']', ' ')
		stdout := ps[0]
		stderr := ps[1]

		go func() {
			for {
				mu.Lock()
				n, err := stdout.Read(b)
				if err != nil && !errors.Is(err, io.EOF) {
					errChan <- err
					return
				}

				if n == 0 {
					mu.Unlock()
					continue
				}

				if n > 1 && b[n-1] == '\n' {
					os.Stdout.Write(s)
				}

				os.Stdout.Write(b)
				clear(b)
				mu.Unlock()
			}
		}()

		go func() {
			// TODO(fcasibu): Not sure if this thing works
			// need to figure out why it exits randomly
			for {
				muErr.Lock()
				n, err := stderr.Read(e)
				if err != nil && !errors.Is(err, io.EOF) {
					muErr.Unlock()
					errChan <- err
					return
				}

				if n == 0 {
					muErr.Unlock()
					continue
				}

				os.Stdout.Write(e)
				clear(e)
				muErr.Unlock()
			}
		}()
	}

	for _, w := range waits {
		if err := w(); err != nil {
			return err
		}
	}

	return <-errChan
}
