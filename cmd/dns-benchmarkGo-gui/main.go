package main

//go:generate go run github.com/tc-hib/go-winres@v0.3.3 make --in ../../packaging/winres.json --arch amd64,arm64 --out desktop

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/NtskwK/dns-benchmarkGo/internal/benchmark"
)

func main() {
	benchmark.InitLog(false, "info")
	if err := launch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func launch(args []string) error {
	switch {
	case len(args) == 0:
		return runDesktop("", nil)
	case len(args) == 1 && args[0] == benchmark.DesktopInputFlag:
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return err
		}
		if err := benchmark.ValidateResult(data, "stdin"); err != nil {
			return err
		}
		return runDesktop(string(data), os.Stdout)
	case len(args) == 1 && strings.EqualFold(filepath.Ext(args[0]), ".json"):
		result, err := benchmark.ReadResult(args[0])
		if err != nil {
			return err
		}
		return runDesktop(result, nil)
	default:
		return errors.New("usage: dns-benchmarkGo-gui [result.json]")
	}
}
