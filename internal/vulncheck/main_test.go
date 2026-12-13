package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const sourceReport = `{"version":"2.1.0","runs":[{"tool":{"driver":{
  "name":"govulncheck","semanticVersion":"v1.9.0","properties":{
    "protocol_version":"v1.0.0","scan_mode":"source","scan_level":"symbol"
  }
}},"results":[%s]}]}`

func stack(module string) string {
	return fmt.Sprintf(`{"frames":[{"module":"github.com/frostyard/lodge@"},{"module":%q}]}`, module)
}

func finding(id string, stacks ...string) string {
	return fmt.Sprintf(`{"ruleId":%q,"level":"error","stacks":[%s]}`, id, strings.Join(stacks, ","))
}

func TestCheckReport(t *testing.T) {
	const target = "github.com/go-jose/go-jose/v3@v3.0.5"
	known := finding("GO-2026-6810", stack(target))
	all := strings.Join([]string{known, finding("GO-2026-6812", stack(target)), finding("GO-2026-6813", stack(target))}, ",")
	for _, tc := range []struct {
		name, module, when, results, wantErr string
		excepted                             int
	}{
		{"all three before expiry", ".", "2026-12-13T12:00:00Z", all, "", 3},
		{"last valid UTC second", ".", "2027-02-28T23:59:59Z", known, "", 1},
		{"first expired UTC second", ".", "2027-03-01T00:00:00Z", known, "GO-2026-6810", 0},
		{"local February but UTC March", ".", "2027-02-28T23:00:00-01:00", known, "GO-2026-6810", 0},
		{"other ID", ".", "2026-12-13T12:00:00Z", all + "," + finding("GO-2026-6811", stack(target)), "GO-2026-6811", 3},
		{"other dependency", ".", "2026-12-13T12:00:00Z", finding("GO-2026-6810", stack("github.com/go-jose/go-jose/v4@v4.1.5")), "go-jose/v4", 0},
		{"other dependency also reached", ".", "2026-12-13T12:00:00Z", finding("GO-2026-6810", stack(target), stack("github.com/go-jose/go-jose/v4@v4.1.5")), "go-jose/v4", 0},
		{"other version", ".", "2026-12-13T12:00:00Z", finding("GO-2026-6810", stack("github.com/go-jose/go-jose/v3@v3.0.4")), "v3.0.4", 0},
		{"same ID in kit", "kit", "2026-12-13T12:00:00Z", known, "GO-2026-6810", 0},
		{"clean kit", "kit", "2026-12-13T12:00:00Z", "", "", 0},
		{"nonreachable findings", "kit", "2026-12-13T12:00:00Z", `{"ruleId":"GO-2026-6811","level":"warning"},{"ruleId":"GO-2026-6812","level":"note"}`, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.when)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err = checkReport(fmt.Appendf(nil, sourceReport, tc.results), tc.module, now, &out)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("checkReport error = %v, want %q", err, tc.wantErr)
			}
			if count := strings.Count(out.String(), "through 2027-02-28 UTC"); count != tc.excepted {
				t.Errorf("got %d exception notices, want %d: %s", count, tc.excepted, &out)
			}
		})
	}
}

func TestBrokenReportFails(t *testing.T) {
	valid := fmt.Sprintf(sourceReport, "")
	for name, raw := range map[string]string{
		"empty":                  "",
		"unparsable":             "scanner error",
		"truncated":              valid[:len(valid)-1],
		"no run":                 `{"version":"2.1.0","runs":[]}`,
		"no results":             strings.Replace(valid, `,"results":[]`, "", 1),
		"null results":           strings.Replace(valid, `"results":[]`, `"results":null`, 1),
		"wrong scanner":          strings.Replace(valid, "v1.9.0", "v1.10.0", 1),
		"wrong scan level":       strings.Replace(valid, "symbol", "package", 1),
		"unknown result level":   fmt.Sprintf(sourceReport, `{"ruleId":"GO-2026-6810","level":"unknown"}`),
		"reachable has no stack": fmt.Sprintf(sourceReport, finding("GO-2026-6810")),
		"reachable has no path":  fmt.Sprintf(sourceReport, finding("GO-2026-6810", stack(""))),
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkReport([]byte(raw), ".", time.Now(), io.Discard); err == nil {
				t.Fatal("accepted broken scanner output")
			}
		})
	}
}

func TestRunScan(t *testing.T) {
	const subprocess = "LODGE_TEST_VULNCHECK_SUBPROCESS"
	switch os.Getenv(subprocess) {
	case "nonzero":
		fmt.Printf(sourceReport, "")
		os.Exit(3)
	case "expired":
		fmt.Printf(sourceReport, finding("GO-2026-6810", stack(exceptedModule)))
		os.Exit(0)
	}
	for mode, want := range map[string]string{
		"nonzero": "exit status 3",
		"expired": "reachable finding GO-2026-6810",
	} {
		t.Run(mode, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestRunScan$")
			cmd.Env = append(os.Environ(), subprocess+"="+mode)
			expired := func() time.Time { return time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC) }
			if err := runScan(cmd, ".", expired, io.Discard); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("runScan error = %v, want %q", err, want)
			}
		})
	}
}

func TestVulncheckCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Makefile's scanner fixture uses a POSIX shell")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "vulncheck")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build checker: %v\n%s", err, out)
	}

	kitFinding := finding("GO-2026-6810", stack(exceptedModule))
	for module, results := range map[string]string{".": "", "kit": kitFinding, "extra": ""} {
		moduleDir := filepath.Join(dir, module)
		if err := os.MkdirAll(moduleDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(moduleDir, "report.sarif"), fmt.Appendf(nil, sourceReport, results), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// Each module has a different report, served from the scanner's working directory.
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\nexec cat report.sarif\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		args []string
		code int
		want []string
	}{
		{"empty", nil, 1, []string{"no modules to scan"}},
		{"root", []string{"."}, 0, []string{".: no unexcepted reachable findings"}},
		{"keep scanning after kit fails", []string{".", "kit", "extra"}, 1, []string{
			".: no unexcepted reachable findings",
			"kit: reachable finding GO-2026-6810 in " + exceptedModule,
			"extra: no unexcepted reachable findings",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), binary, tc.args...)
			cmd.Dir = dir
			cmd.Env = append(cmd.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); cmd.ProcessState == nil || code != tc.code {
				t.Fatalf("exit = %d (%v), want %d:\n%s", code, err, tc.code, out)
			}
			if got, want := strings.TrimSpace(string(out)), strings.Join(tc.want, "\n"); got != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}
