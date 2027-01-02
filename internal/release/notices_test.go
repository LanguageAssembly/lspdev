package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestThirdPartyNoticesCoverLinkedModules lists the modules actually compiled
// into cmd/lspdev for every release target and fails when one is missing from
// THIRD_PARTY_NOTICES.md. GOPROXY=off keeps it offline.
func TestThirdPartyNoticesCoverLinkedModules(t *testing.T) {
	root := releaseRepoRoot(t)
	notices, err := os.ReadFile(filepath.Join(root, noticesName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(notices)
	linked := map[string]string{}
	for _, target := range DefaultTargets() {
		cmd := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{.Path}} {{.Version}}{{end}}", "./cmd/lspdev")
		cmd.Dir = root
		cmd.Env = append(os.Environ(),
			"CGO_ENABLED=0",
			"GOOS="+target.GOOS,
			"GOARCH="+target.GOARCH,
			"GOPROXY=off",
		)
		out, listErr := cmd.Output()
		if listErr != nil {
			t.Fatalf("go list for %s/%s: %v", target.GOOS, target.GOARCH, listErr)
		}
		for line := range strings.Lines(string(out)) {
			fields := strings.Fields(line)
			if len(fields) != 2 || fields[0] == modulePath {
				continue
			}
			linked[fields[0]+" "+fields[1]] = target.GOOS + "/" + target.GOARCH
		}
	}
	if len(linked) == 0 {
		t.Fatal("go list found no linked modules")
	}
	for module := range linked {
		if !strings.Contains(text, module) {
			t.Errorf("THIRD_PARTY_NOTICES.md misses linked module %s", module)
		}
	}
}
