package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/ppicom/harbiz-mcp/internal/harbiz"
	"github.com/ppicom/harbiz-mcp/internal/training"
)

var version = "dev"

const usage = "usage: harbiz-mcp [version | sync [--from YYYY-MM-DD --to YYYY-MM-DD]]"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 1 {
		switch args[0] {
		case "version":
			_, err := fmt.Fprintln(out, version)
			return err
		case "-h", "--help":
			_, err := fmt.Fprintln(out, usage)
			return err
		}
	}
	root, err := os.UserConfigDir()
	if err != nil {
		return errors.New("no user config directory")
	}
	dir := filepath.Join(root, "harbiz-mcp")
	service := &training.Service{
		Client: &harbiz.Client{Dir: dir},
		Dir:    filepath.Join(dir, "archive"), Now: time.Now,
	}
	if len(args) == 0 {
		return serve(ctx, service)
	}
	if args[0] != "sync" {
		return errors.New(usage)
	}
	return syncCommand(ctx, service, args[1:], out)
}

func syncCommand(ctx context.Context, s *training.Service, args []string, out io.Writer) error {
	var d training.Dates
	flags := flag.NewFlagSet("sync", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&d.From, "from", "", "first calendar day")
	flags.StringVar(&d.To, "to", "", "last calendar day")
	if flags.Parse(args) != nil || flags.NArg() != 0 {
		return errors.New(usage)
	}
	report, err := s.Sync(ctx, d)
	if err != nil {
		return err
	}
	if err = json.NewEncoder(out).Encode(report); err != nil {
		return err
	}
	if !report.Complete {
		return errors.New("incomplete sync. Retry the reported gaps")
	}
	return nil
}
