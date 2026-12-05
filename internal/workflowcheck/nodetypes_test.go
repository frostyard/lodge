package workflowcheck

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var (
	provisionNodeRuntimeLine = regexp.MustCompile(`(?m)^[ \t]*NODE_VERSION[ \t]*=[ \t]*([0-9]+\.[0-9]+\.[0-9]+)[ \t]*\r?$`)
	looseNodeRuntimeLine     = regexp.MustCompile(`(?m)^[ \t]*NODE_VERSION[ \t]*[:=][^\r\n]*\r?$`)
	exactNodeRuntimeVersion  = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	exactNodeTypesVersion    = regexp.MustCompile(`^([0-9]+)\.[0-9]+\.[0-9]+$`)
)

// parseNodeRuntimeVersionLines returns exact runtime versions that pattern
// finds in a source file.
func parseNodeRuntimeVersionLines(text string, pattern *regexp.Regexp) []string {
	matches := pattern.FindAllStringSubmatch(text, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) == 1 {
			out = append(out, match[0])
		} else {
			out = append(out, match[1])
		}
	}
	return out
}

// nodeRuntimeAssignmentProblems reports each NODE_VERSION assignment line
// that the provision.sh strict pattern cannot read.
func nodeRuntimeAssignmentProblems(file, text string, strict *regexp.Regexp) []string {
	var problems []string
	for i, line := range strings.Split(text, "\n") {
		if looseNodeRuntimeLine.MatchString(line) && !strict.MatchString(line) {
			problems = append(problems, fmt.Sprintf("%s:%d: NODE_VERSION assignment does not use exact X.Y.Z syntax", file, i+1))
		}
	}
	return problems
}

// workflowNodeVersions finds NODE_VERSION and setup-node node-version values in
// a workflow YAML document.
func workflowNodeVersions(file string, root *yaml.Node) ([]string, []string) {
	var versions []string
	var problems []string
	walk(root, func(mapping *yaml.Node) {
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			key := mapping.Content[i]
			value := mapping.Content[i+1]
			switch key.Value {
			case "NODE_VERSION":
				if value.Kind != yaml.ScalarNode || !exactNodeRuntimeVersion.MatchString(value.Value) {
					problems = append(problems, fmt.Sprintf("%s:%d: NODE_VERSION must be a scalar matching X.Y.Z", file, value.Line))
					continue
				}
				versions = append(versions, value.Value)
			case "node-version":
				if value.Kind != yaml.ScalarNode || value.Value != "${{ env.NODE_VERSION }}" {
					problems = append(problems, fmt.Sprintf("%s:%d: node-version must be exactly ${{ env.NODE_VERSION }}", file, value.Line))
				}
			}
		}
	})
	return versions, problems
}

// nodeTypesProblems compares package.json @types/node pins with the runtime
// major. The map is package file to @types/node version.
func nodeTypesProblems(runtimeMajor string, pkgs map[string]string) []string {
	files := make([]string, 0, len(pkgs))
	for file := range pkgs {
		files = append(files, file)
	}
	slices.Sort(files)

	var problems []string
	for _, file := range files {
		version := pkgs[file]
		match := exactNodeTypesVersion.FindStringSubmatch(version)
		if match == nil {
			problems = append(problems, fmt.Sprintf("%s: @types/node version %q is not exact X.Y.Z (runtime major %s)", file, version, runtimeMajor))
			continue
		}
		if match[1] != runtimeMajor {
			problems = append(problems, fmt.Sprintf("%s: @types/node version %q has major %s, want runtime major %s", file, version, match[1], runtimeMajor))
		}
	}
	return problems
}

type nodeTypesPackage struct {
	Dependencies    map[string]string `json:"dependencies"`
	DevDependencies map[string]string `json:"devDependencies"`
}

// expectedNodeTypesManifests returns the npm manifests of the repository, from
// the directories of .github/dependabot.yml's npm entry. It is the
// independent expectation that the @types/node scan must read: the entry's
// directories are declared in configuration, not discovered by the scan's own
// filter, and TestDependabotCoversManifests holds that they cover every npm
// manifest of the tree (docs/ excluded).
func expectedNodeTypesManifests(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", ".github", "dependabot.yml"))
	if err != nil {
		t.Fatalf(".github/dependabot.yml: %v", err)
	}
	var cfg dependabotFile
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf(".github/dependabot.yml: %v", err)
	}
	var out []string
	for _, u := range cfg.Updates {
		if u.Ecosystem != "npm" {
			continue
		}
		for _, dir := range u.dirs() {
			out = append(out, path.Join(strings.TrimPrefix(dir, "/"), "package.json"))
		}
	}
	slices.Sort(out)
	if len(out) == 0 {
		t.Fatal(".github/dependabot.yml: the npm entry names no directory, so the @types/node scan has no expected manifest")
	}
	return out
}

// nodeTypesScanCoverage compares the manifests a @types/node scan read with the
// manifests the repository expects it to read. A missing manifest means the
// scan skipped a package.json, an unexpected one means the scan and the
// expectation disagree, and a repeated one means the scan read it twice: each
// is an error, so a zero pin count cannot pass while the scan reads nothing.
func nodeTypesScanCoverage(expected, scanned []string) []string {
	inExpected := make(map[string]bool, len(expected))
	for _, file := range expected {
		inExpected[file] = true
	}
	inScanned := make(map[string]bool, len(scanned))
	var problems []string
	for _, file := range scanned {
		if inScanned[file] {
			problems = append(problems, fmt.Sprintf("%s: the @types/node scan read it more than once", file))
			continue
		}
		inScanned[file] = true
	}
	for _, file := range expected {
		if !inScanned[file] {
			problems = append(problems, fmt.Sprintf("%s: the @types/node scan did not read it, though .github/dependabot.yml's npm entry names its directory", file))
		}
	}
	for _, file := range scanned {
		if !inExpected[file] {
			problems = append(problems, fmt.Sprintf("%s: the @types/node scan read it, but .github/dependabot.yml's npm entry names no such directory", file))
		}
	}
	return problems
}

// TestNodeTypesFollowsNodeRuntime guards the Node type/runtime contract:
// @types/node must describe the Node that runs the tests and the build, so the
// type check cannot accept an API that Node 24 lacks; a Node major moves by
// hand with its types.
func TestNodeTypesFollowsNodeRuntime(t *testing.T) {
	root := filepath.Join("..", "..")
	sources := make(map[string]string)

	provision := filepath.Join(root, "dev", "nsl", "provision.sh")
	data, err := os.ReadFile(provision)
	if err != nil {
		t.Fatal(err)
	}
	provisionText := string(data)
	for _, problem := range nodeRuntimeAssignmentProblems("dev/nsl/provision.sh", provisionText, provisionNodeRuntimeLine) {
		t.Error(problem)
	}
	provisionVersions := parseNodeRuntimeVersionLines(provisionText, provisionNodeRuntimeLine)
	if len(provisionVersions) != 1 {
		t.Errorf("dev/nsl/provision.sh: must give exactly 1 Node runtime version; found %d", len(provisionVersions))
	}
	for _, version := range provisionVersions {
		major, _, _ := strings.Cut(version, ".")
		sources["dev/nsl/provision.sh"] = major
	}

	workflowNodes := workflows(t)
	workflowNames := make([]string, 0, len(workflowNodes))
	for name := range workflowNodes {
		workflowNames = append(workflowNames, name)
	}
	slices.Sort(workflowNames)
	for _, name := range workflowNames {
		file := path.Join(".github/workflows", name)
		versions, problems := workflowNodeVersions(file, workflowNodes[name])
		for _, problem := range problems {
			t.Error(problem)
		}
		for _, version := range versions {
			major, _, _ := strings.Cut(version, ".")
			if previous, exists := sources[file]; exists && previous != major {
				t.Errorf("%s uses Node runtime major %s after another runtime source used major %s", file, major, previous)
			}
			sources[file] = major
		}
	}

	if len(sources) == 0 {
		t.Fatal("no Node runtime version found in dev/nsl/provision.sh or .github/workflows/*.y*ml")
	}

	sourceFiles := make([]string, 0, len(sources))
	for file := range sources {
		sourceFiles = append(sourceFiles, file)
	}
	slices.Sort(sourceFiles)

	for i, file := range sourceFiles {
		for _, other := range sourceFiles[i+1:] {
			if sources[file] != sources[other] {
				t.Errorf("Node runtime major differs: %s has major %s; %s has major %s", file, sources[file], other, sources[other])
			}
		}
	}

	runtime := sources[sourceFiles[0]]
	expected := expectedNodeTypesManifests(t)
	pkgs := make(map[string]string)
	var scanned []string
	checked := 0
	for _, file := range repoFiles(t, "docs") {
		if path.Base(file) != "package.json" {
			continue
		}
		scanned = append(scanned, file)
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		var pkg nodeTypesPackage
		if err := json.Unmarshal(data, &pkg); err != nil {
			t.Errorf("%s: invalid package.json: %v", file, err)
			continue
		}
		dependencyVersion, inDependencies := pkg.Dependencies["@types/node"]
		devVersion, inDevDependencies := pkg.DevDependencies["@types/node"]
		switch {
		case inDependencies && inDevDependencies:
			checked++
			if dependencyVersion == devVersion {
				pkgs[file] = dependencyVersion
			} else {
				pkgs[file+" (dependencies)"] = dependencyVersion
				pkgs[file+" (devDependencies)"] = devVersion
			}
		case inDependencies:
			checked++
			pkgs[file] = dependencyVersion
		case inDevDependencies:
			checked++
			pkgs[file] = devVersion
		}
	}

	slices.Sort(scanned)

	coverage := nodeTypesScanCoverage(expected, scanned)
	for _, problem := range coverage {
		t.Error(problem)
	}
	switch {
	case len(coverage) > 0:
		// The scan's coverage is already an error; no pin count can excuse it.
	case checked == 0:
		t.Logf("%d runtime sources read; the scan covered all %d npm manifests and none declares @types/node", len(sourceFiles), len(scanned))
	default:
		t.Logf("%d runtime sources read; the scan covered all %d npm manifests, %d with @types/node checked", len(sourceFiles), len(scanned), checked)
	}
	t.Logf("scanned npm manifests: %v; @types/node pins: %v", scanned, pkgs)

	for _, problem := range nodeTypesProblems(runtime, pkgs) {
		t.Errorf("%s (runtime sources: %s)", problem, strings.Join(sourceFiles, ", "))
	}
}

// TestNodeTypesScanCoverageAndPins checks the 2 halves the guard relies on: a
// scan that reads nothing, or only part of the manifests, is rejected even
// when no manifest carries a pin, and a mismatched pin is still reported. The
// last case is the review's mutation: a bad pin plus a broken scan must fail.
func TestNodeTypesScanCoverageAndPins(t *testing.T) {
	expected := []string{"client/package.json", "dev/mcp-e2e/package.json", "shell/package.json"}
	findings := func(scanned []string, pins map[string]string) []string {
		out := nodeTypesScanCoverage(expected, scanned)
		return append(out, nodeTypesProblems("24", pins)...)
	}

	for _, tc := range []struct {
		name     string
		scanned  []string
		pins     map[string]string
		want     int
		contains string
	}{
		{name: "exact read, no pin", scanned: expected, want: 0},
		{name: "empty read", scanned: nil, want: 3, contains: "did not read it"},
		{name: "partial read", scanned: []string{"client/package.json", "shell/package.json"}, want: 1, contains: "dev/mcp-e2e/package.json: the @types/node scan did not read it"},
		{name: "unexpected read", scanned: append(slices.Clone(expected), "docs/package.json"), want: 1, contains: "docs/package.json: the @types/node scan read it"},
		{name: "repeated read", scanned: []string{"client/package.json", "client/package.json", "dev/mcp-e2e/package.json", "shell/package.json"}, want: 1, contains: "read it more than once"},
		{name: "bad pin, full read", scanned: expected, pins: map[string]string{"shell/package.json": "26.6.6"}, want: 1, contains: "major 26, want runtime major 24"},
		{name: "bad pin behind a broken scan", scanned: nil, want: 3, contains: "shell/package.json: the @types/node scan did not read it"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := findings(tc.scanned, tc.pins)
			if len(got) != tc.want {
				t.Fatalf("findings = %v, want %d", got, tc.want)
			}
			if tc.contains != "" {
				if !slices.ContainsFunc(got, func(problem string) bool {
					return strings.Contains(problem, tc.contains)
				}) {
					t.Errorf("findings = %v, want one containing %q", got, tc.contains)
				}
			}
		})
	}
}

// TestNodeTypesProblems checks exact and mismatched @types/node versions.
func TestNodeTypesProblems(t *testing.T) {
	for _, tc := range []struct {
		name       string
		runtime    string
		pkgs       map[string]string
		want       int
		wantSubstr string
	}{
		{name: "match", runtime: "24", pkgs: map[string]string{"ui/package.json": "24.19.1"}, want: 0},
		{name: "Node 26 types", runtime: "24", pkgs: map[string]string{"ui/package.json": "26.6.6"}, want: 1, wantSubstr: "26.6.6"},
		{name: "range", runtime: "24", pkgs: map[string]string{"ui/package.json": "^24.0.0"}, want: 1},
		{name: "empty", runtime: "24", pkgs: map[string]string{}, want: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := nodeTypesProblems(tc.runtime, tc.pkgs)
			if len(got) != tc.want {
				t.Errorf("nodeTypesProblems(%q, %q) = %v, want %d problems", tc.runtime, tc.pkgs, got, tc.want)
			}
			if tc.wantSubstr != "" {
				if len(got) != 1 || !strings.Contains(got[0], tc.wantSubstr) {
					t.Errorf("nodeTypesProblems(%q, %q) = %v, want problem containing %q", tc.runtime, tc.pkgs, got, tc.wantSubstr)
				}
			}
		})
	}
}

// TestWorkflowNodeVersions checks NODE_VERSION and setup-node node-version
// values in workflow YAML.
func TestWorkflowNodeVersions(t *testing.T) {
	for _, tc := range []struct {
		name          string
		text          string
		wantVersions  []string
		wantProblems  int
		wantSubstring string
	}{
		{name: "quoted key", text: "env:\n  \"NODE_VERSION\": \"26.6.6\"\n", wantVersions: []string{"26.6.6"}},
		{name: "unquoted value", text: "env:\n  NODE_VERSION: 24.21.0\n", wantVersions: []string{"24.21.0"}},
		{name: "invalid runtime", text: "env:\n  NODE_VERSION: latest\n", wantProblems: 1, wantSubstring: ":2:"},
		{name: "literal setup node", text: "steps:\n  - with:\n      node-version: 26\n", wantProblems: 1, wantSubstring: ":3:"},
		{name: "setup node reference", text: "steps:\n  - with:\n      node-version: ${{ env.NODE_VERSION }}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var doc yaml.Node
			if err := yaml.Unmarshal([]byte(tc.text), &doc); err != nil {
				t.Fatal(err)
			}
			if len(doc.Content) == 0 {
				t.Fatal("YAML document has no root")
			}
			versions, problems := workflowNodeVersions("workflow.yml", doc.Content[0])
			if !slices.Equal(versions, tc.wantVersions) {
				t.Errorf("workflowNodeVersions() versions = %q, want %q", versions, tc.wantVersions)
			}
			if len(problems) != tc.wantProblems {
				t.Errorf("workflowNodeVersions() problems = %q, want %d", problems, tc.wantProblems)
			}
			if tc.wantSubstring != "" && (len(problems) == 0 || !strings.Contains(problems[0], tc.wantSubstring)) {
				t.Errorf("workflowNodeVersions() problems = %q, want line containing %q", problems, tc.wantSubstring)
			}
		})
	}
}

// TestNodeRuntimeAssignmentProblems checks that an assignment the strict
// provision.sh pattern cannot read is reported with its line.
func TestNodeRuntimeAssignmentProblems(t *testing.T) {
	for _, tc := range []struct {
		name   string
		text   string
		strict *regexp.Regexp
		want   []string
	}{
		{name: "exact shell", text: "x=1\nNODE_VERSION=24.21.0\n", strict: provisionNodeRuntimeLine, want: nil},
		{name: "quoted shell", text: "x=1\nNODE_VERSION=\"24.21.0\"\n", strict: provisionNodeRuntimeLine, want: []string{"f:2: NODE_VERSION assignment does not use exact X.Y.Z syntax"}},
		{name: "none", text: "x=1\nNODE_VERSION=latest\n", strict: provisionNodeRuntimeLine, want: []string{"f:2: NODE_VERSION assignment does not use exact X.Y.Z syntax"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := nodeRuntimeAssignmentProblems("f", tc.text, tc.strict); !slices.Equal(got, tc.want) {
				t.Errorf("nodeRuntimeAssignmentProblems() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestNodeTypesParseNodeRuntimeVersionLines checks the provision.sh source
// line formats.
func TestNodeTypesParseNodeRuntimeVersionLines(t *testing.T) {
	for _, tc := range []struct {
		name    string
		text    string
		pattern *regexp.Regexp
		want    []string
	}{
		{name: "provision", text: "NODE_VERSION=24.21.0\n", pattern: provisionNodeRuntimeLine, want: []string{"24.21.0"}},
		{name: "none", text: "NODE_VERSION=latest\n", pattern: provisionNodeRuntimeLine, want: []string{}},
		{name: "loose quoted shell", text: "NODE_VERSION=\"24.21.0\"\n", pattern: looseNodeRuntimeLine, want: []string{"NODE_VERSION=\"24.21.0\""}},
		{name: "loose quoted shell strict", text: "NODE_VERSION=\"24.21.0\"\n", pattern: provisionNodeRuntimeLine, want: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := parseNodeRuntimeVersionLines(tc.text, tc.pattern)
			if !slices.Equal(got, tc.want) {
				t.Errorf("parseNodeRuntimeVersionLines() = %v, want %v", got, tc.want)
			}
		})
	}
}
