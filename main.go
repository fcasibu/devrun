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

		Run: run,
	}
)

func init() {
	rootCmd.Flags().StringArrayP("task", "t", nil, "command to run (e.g., npm run dev)")
}

func main() {
	cobra.CheckErr(rootCmd.Execute())
}

func run(cmd *cobra.Command, args []string) {
	tasks, err := cmd.Flags().GetStringArray("task")

	if err != nil {
		panic(err)
	}

	var pipes []io.ReadCloser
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
			panic(err)
		}

		if err := c.Start(); err != nil {
			panic(err)
		}

		pipes = append(pipes, stdout)
		waits = append(waits, func() error {
			return c.Wait()
		})
	}

	os.Stdout.Write([]byte("\x1bc"))
	b := make([]byte, 4*1024)

	var mu sync.Mutex

	for i, p := range pipes {
		s := []byte{'['}
		s = strconv.AppendInt(s, int64(i), 10)
		s = append(s, ']', ' ')

		go func() {
			for {
				mu.Lock()
				n, err := p.Read(b)
				if err != nil && !errors.Is(err, io.EOF) {
					panic(err)
				}

				if n == 0 {
					mu.Unlock()
					continue
				}

				if b[n-1] == '\n' {
					os.Stdout.Write(s)
				}

				os.Stdout.Write(b)
				clear(b[:])
				mu.Unlock()
			}
		}()
	}

	for _, w := range waits {
		if err := w(); err != nil {
			panic(err)
		}
	}
}
