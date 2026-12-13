// Command vulncheck runs the pinned govulncheck and applies Lodge's dated
// exception to its complete SARIF reports.
package main

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"
)

// The Go checksum database verifies this pinned scanner.
const scannerVersion = "v1.9.0"

// Approved 2026-12-13. fosite still depends on this release, which has no
// released fix for the three IDs below. Lodge rejects client assertions
// before fosite handles them. Track the dependency fix and removal at
// https://github.com/frostyard/lodge/issues/147.
const (
	exceptedModule = "github.com/go-jose/go-jose/v3@v3.0.5"
	lastValidDay   = "2027-02-28" // Inclusive, UTC.
)

func isExcepted(id string) bool {
	switch id {
	case "GO-2026-6810", "GO-2026-6812", "GO-2026-6813":
		return true
	default:
		return false
	}
}

// Govulncheck v1.9.0 emits one SARIF document at the end of the run. In
// symbol mode, error results have reachable stacks, and the last frame of
// each stack belongs to the vulnerable module.
type report struct {
	Version string `json:"version"`
	Runs    []struct {
		Tool struct {
			Driver struct {
				Name       string `json:"name"`
				Version    string `json:"semanticVersion"`
				Properties struct {
					Protocol string `json:"protocol_version"`
					Mode     string `json:"scan_mode"`
					Level    string `json:"scan_level"`
				} `json:"properties"`
			} `json:"driver"`
		} `json:"tool"`
		Results []result `json:"results"`
	} `json:"runs"`
}

type result struct {
	ID     string `json:"ruleId"`
	Level  string `json:"level"`
	Stacks []struct {
		Frames []struct {
			Module string `json:"module"`
		} `json:"frames"`
	} `json:"stacks"`
}

func checkReport(raw []byte, module string, now time.Time, out io.Writer) error {
	var doc report
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("invalid SARIF: %w", err)
	}
	if doc.Version != "2.1.0" || len(doc.Runs) != 1 {
		return errors.New("expected one SARIF 2.1.0 run")
	}
	run := doc.Runs[0]
	driver := run.Tool.Driver
	if driver.Name != "govulncheck" || driver.Version != scannerVersion ||
		driver.Properties.Protocol != "v1.0.0" || driver.Properties.Mode != "source" ||
		driver.Properties.Level != "symbol" || run.Results == nil {
		return errors.New("expected a complete govulncheck source symbol report")
	}

	var problems []error
	withinException := module == "." && now.UTC().Format(time.DateOnly) <= lastValidDay
	for _, finding := range run.Results {
		if err := checkResult(finding, withinException, out); err != nil {
			problems = append(problems, err)
		}
	}
	return errors.Join(problems...)
}

func checkResult(finding result, withinException bool, out io.Writer) error {
	if finding.ID == "" {
		return errors.New("SARIF result lacks an advisory ID")
	}
	switch finding.Level {
	case "note", "warning":
		// Module or package present, with no reachable vulnerable symbol.
		if len(finding.Stacks) != 0 {
			return fmt.Errorf("%s: unexpected stack for %s result", finding.ID, finding.Level)
		}
		return nil
	case "error":
		if len(finding.Stacks) == 0 {
			return fmt.Errorf("%s: reachable result lacks stacks", finding.ID)
		}
	default:
		return fmt.Errorf("%s: unknown result level %q", finding.ID, finding.Level)
	}

	for _, stack := range finding.Stacks {
		if len(stack.Frames) == 0 || stack.Frames[len(stack.Frames)-1].Module == "" {
			return fmt.Errorf("%s: reachable result lacks a vulnerable module", finding.ID)
		}
		module := stack.Frames[len(stack.Frames)-1].Module
		if !withinException || !isExcepted(finding.ID) || module != exceptedModule {
			return fmt.Errorf("reachable finding %s in %s", finding.ID, module)
		}
	}
	_, err := fmt.Fprintf(out, "Excepted %s in %s through %s UTC\n", finding.ID, exceptedModule, lastValidDay)
	return err
}

func runScan(cmd *exec.Cmd, module string, now func() time.Time, out io.Writer) error {
	raw, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("scanner failed: %w", err)
	}
	return checkReport(raw, module, now(), out)
}

func scanModules(modules []string, now func() time.Time, out, stderr io.Writer) int {
	if len(modules) == 0 {
		fmt.Fprintln(stderr, "no modules to scan")
		return 1
	}
	failed := false
	for _, module := range modules {
		cmd := exec.CommandContext(context.Background(), "go", "run",
			"golang.org/x/vuln/cmd/govulncheck@"+scannerVersion, "-mode", "source", "-scan", "symbol", "-format", "sarif", "./...")
		cmd.Dir = module
		cmd.Stderr = stderr
		if err := runScan(cmd, module, now, out); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", module, err)
			failed = true
		} else {
			fmt.Fprintf(out, "%s: no unexcepted reachable findings\n", module)
		}
	}
	if failed {
		return 1
	}
	return 0
}

func main() {
	os.Exit(scanModules(os.Args[1:], time.Now, os.Stdout, os.Stderr))
}
