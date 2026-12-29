package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/NtskwK/dns-benchmarkGo/internal/benchmark"
	"github.com/NtskwK/dns-benchmarkGo/web"
	log "github.com/sirupsen/logrus"
	flag "github.com/spf13/pflag"
)

func main() {
	benchmark.InitLog(false, "info")
	if err := benchmark.RunCLIWithFrontend(os.Args[1:], os.Stdin, web.Frontend); err != nil && !errors.Is(err, flag.ErrHelp) {
		if log.IsLevelEnabled(log.ErrorLevel) {
			log.WithError(err).Error("程序退出")
		} else {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(1)
	}
}
