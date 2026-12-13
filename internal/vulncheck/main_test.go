package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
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

func TestNonzeroScannerFailsEvenWithValidReport(t *testing.T) {
	const subprocess = "LODGE_TEST_VULNCHECK_SUBPROCESS"
	if os.Getenv(subprocess) == "1" {
		fmt.Printf(sourceReport, "")
		os.Exit(3)
	}
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestNonzeroScannerFailsEvenWithValidReport$")
	cmd.Env = append(os.Environ(), subprocess+"=1")
	if err := runScan(cmd, ".", io.Discard); err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("runScan error = %v, want exit status 3", err)
	}
}
