package internal_test

import (
	"os/exec"
	"strings"
	"testing"
)

const prefix = "schoolaid/internal/"

var modules = []string{"caseflow", "steps/intake", "steps/scoring", "steps/review", "steps/survey", "steps/decision",
	"blocks/identity", "blocks/evidence", "blocks/location", "blocks/approval", "insight"}

func TestNoModuleImportsAnother(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", "./...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Fields(line)
		self := moduleOf(parts[0])
		if self == "" {
			continue
		}
		for _, imp := range parts[1:] {
			if other := moduleOf(imp); other != "" && other != self {
				t.Errorf("%s imports %s", parts[0], imp)
			}
		}
	}
}

func TestPlatformAndContractImportNoModule(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}} {{join .Imports \" \"}}", "./platform/...", "./contract/...").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		parts := strings.Fields(line)
		for _, imp := range parts[1:] {
			if moduleOf(imp) != "" {
				t.Errorf("%s imports the module %s", parts[0], imp)
			}
		}
	}
}

func moduleOf(path string) string {
	rest, ok := strings.CutPrefix(path, prefix)
	if !ok {
		return ""
	}
	for _, m := range modules {
		if rest == m || strings.HasPrefix(rest, m+"/") {
			return m
		}
	}
	return ""
}
