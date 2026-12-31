// Command adoptiongrid analyses feature adoption from a product event
// export: adoption rates, activation funnel, cohort retention grid,
// segment splits, power users, and churn risk.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mekala27-45/adoptiongrid/internal/analyze"
	"github.com/mekala27-45/adoptiongrid/internal/eval"
	"github.com/mekala27-45/adoptiongrid/internal/export"
	"github.com/mekala27-45/adoptiongrid/internal/ingest"
	"github.com/mekala27-45/adoptiongrid/internal/model"
	"github.com/mekala27-45/adoptiongrid/internal/sample"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "demo":
		report := analyze.Analyze(sample.Events(), 0, sample.Config())
		fmt.Print(export.Text(report))
		return 0
	case "eval":
		failed := 0
		for _, result := range eval.Run() {
			status := "pass"
			if !result.Passed {
				status = "FAIL"
				failed++
			}
			fmt.Printf("%s %s (%s)\n", status, result.Name, result.Detail)
		}
		if failed > 0 {
			fmt.Printf("%d gates failed\n", failed)
			return 1
		}
		fmt.Println("all gates passed")
		return 0
	case "analyze":
		return analyzeCmd(args[1:])
	default:
		usage()
		return 2
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: adoptiongrid <demo|eval|analyze>")
	fmt.Fprintln(os.Stderr, "  analyze <events.csv|events.json|events.jsonl> [--config config.json] [--format text|markdown|html|json] [--out dir]")
}

func analyzeCmd(args []string) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	configPath := fs.String("config", "", "path to a JSON config file")
	format := fs.String("format", "text", "text, markdown, html, or json")
	outDir := fs.String("out", "", "write report.md, report.html, and report.json into this directory")
	// Allow flags after the positional file argument.
	var positional []string
	rest := args
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return 2
		}
		rest = fs.Args()
		if len(rest) > 0 {
			positional = append(positional, rest[0])
			rest = rest[1:]
		}
	}
	if len(positional) != 1 {
		usage()
		return 2
	}
	data, err := os.ReadFile(positional[0])
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot read events file:", err)
		return 2
	}
	cfg := model.Defaults()
	if *configPath != "" {
		raw, err := os.ReadFile(*configPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot read config file:", err)
			return 2
		}
		cfg, err = ingest.ParseConfig(raw)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}
	events, dupes, err := ingest.Parse(data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	report := analyze.Analyze(events, dupes, cfg)
	if *outDir != "" {
		if err := writeReports(*outDir, report); err != nil {
			fmt.Fprintln(os.Stderr, "cannot write reports:", err)
			return 2
		}
		fmt.Printf("wrote report.md, report.html, report.json to %s\n", *outDir)
		return 0
	}
	switch *format {
	case "text":
		fmt.Print(export.Text(report))
	case "markdown":
		fmt.Print(export.Markdown(report))
	case "html":
		fmt.Print(export.HTML(report))
	case "json":
		out, err := export.JSON(report)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Print(out)
	default:
		fmt.Fprintln(os.Stderr, "unknown format:", *format)
		return 2
	}
	return 0
}

func writeReports(dir string, report model.Report) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	jsonOut, err := export.JSON(report)
	if err != nil {
		return err
	}
	files := map[string]string{
		"report.md":   export.Markdown(report),
		"report.html": export.HTML(report),
		"report.json": jsonOut,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			return err
		}
	}
	return nil
}
