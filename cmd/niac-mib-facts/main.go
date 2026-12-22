// Command niac-mib-facts writes internal/mibfacts/facts.jsonl: what the
// standard MIB modules declare about each object's syntax, access and INDEX.
//
// It downloads the modules named in sources.json from their publishers, checks
// each against its pinned SHA-256, compiles them and writes only the
// declarations. The module text is neither committed nor shipped, and neither
// is the MIB compiler: only this command links it. See docs/MIB_FACTS.md.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
)

// Exit codes.
const (
	exitOK     = 0
	exitFailed = 1
	exitUsage  = 2
)

const outputMode = 0o600

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("niac-mib-facts", flag.ContinueOnError)
	flags.SetOutput(stderr)
	out := flags.String("out", "internal/mibfacts/facts.jsonl", "facts file to write")
	cache := flags.String("cache", "", "directory that keeps downloads between runs")
	if err := flags.Parse(args); err != nil {
		return exitUsage
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := generate(ctx, *out, *cache); err != nil {
		_, _ = fmt.Fprintf(stderr, "niac-mib-facts: %v\n", err)

		return exitFailed
	}

	return exitOK
}

func generate(ctx context.Context, out, cache string) error {
	sources, err := loadSources()
	if err != nil {
		return err
	}
	modules, err := fetchModules(ctx, sources, cache)
	if err != nil {
		return err
	}
	content, err := compile(modules)
	if err != nil {
		return err
	}

	return os.WriteFile(out, content, outputMode)
}
