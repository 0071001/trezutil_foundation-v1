package prometheus_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The alert file must parse, every rule must say how to react, and every security event an alert waits for must be a
// name the code actually counts (a typo here would make an alert that can never fire).
func TestAlertRulesParseAndWatchRealEvents(t *testing.T) {
	raw, err := os.ReadFile("alerts.yml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Groups []struct {
			Name  string `yaml:"name"`
			Rules []struct {
				Alert       string            `yaml:"alert"`
				Expr        string            `yaml:"expr"`
				Labels      map[string]string `yaml:"labels"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"rules"`
		} `yaml:"groups"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("alerts.yml does not parse: %v", err)
	}
	counted := countedSecurityEvents(t)
	var security int
	for _, g := range doc.Groups {
		for _, r := range g.Rules {
			if r.Alert == "" || strings.TrimSpace(r.Expr) == "" || r.Labels["severity"] == "" || r.Annotations["runbook"] == "" {
				t.Errorf("%s: needs an expression, a severity and a runbook", r.Alert)
			}
			if g.Name != "trezutil-security" {
				continue
			}
			security++
			for _, group := range regexp.MustCompile(`event=~?"([^"]+)"`).FindAllStringSubmatch(r.Expr, -1) {
				for _, name := range strings.Split(group[1], "|") {
					if !counted[name] {
						t.Errorf("%s waits for event %q, which no code counts", r.Alert, name)
					}
				}
			}
		}
	}
	if security < 5 {
		t.Errorf("only %d security alerts found", security)
	}
}

// countedSecurityEvents lists every name passed to SecurityEvents.Inc in the Go sources.
func countedSecurityEvents(t *testing.T) map[string]bool {
	t.Helper()
	found := map[string]bool{}
	re := regexp.MustCompile(`SecurityEvents\.Inc\("([a-z_]+)"\)`)
	var walk func(dir string)
	walk = func(dir string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			p := dir + "/" + e.Name()
			switch {
			case e.IsDir() && (e.Name() == "node_modules" || e.Name() == ".git" || e.Name() == "web"):
			case e.IsDir():
				walk(p)
			case strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go"):
				b, _ := os.ReadFile(p)
				for _, m := range re.FindAllStringSubmatch(string(b), -1) {
					found[m[1]] = true
				}
			}
		}
	}
	for _, d := range []string{"../../internal", "../../packages", "../../cmd"} {
		walk(d)
	}
	return found
}
