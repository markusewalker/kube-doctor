package models_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/models"
)

func TestCommandJSON_IncludesTheDisplayLine(t *testing.T) {
	tests := []struct {
		name    string
		command models.Command
		display string
	}{
		{"namespaced", models.Command{Verb: "describe", Resource: "pod", Name: "web-1", Namespace: "shop"}, "kubectl describe pod web-1 -n shop"},
		{"cluster scoped", models.Command{Verb: "get", Resource: "nodes"}, "kubectl get nodes"},
		{"flags", models.Command{Verb: "get", Resource: "pods", Flags: []string{"--all-namespaces", "-o=wide"}}, "kubectl get pods --all-namespaces -o=wide"},
		// "kubectl logs" takes TYPE/NAME as one argument; the Go renderer knows this, so the UI must not guess.
		{"logs", models.Command{Verb: "logs", Resource: "pod", Name: "api", Namespace: "team-a", Flags: []string{"--previous"}}, "kubectl logs pod/api -n team-a --previous"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := json.Marshal(tt.command)
			if err != nil {
				t.Fatal(err)
			}

			var got map[string]any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}

			if got["display"] != tt.display {
				t.Errorf("display = %v, want %q", got["display"], tt.display)
			}

			// The structured fields are still there, unchanged.
			if got["verb"] != tt.command.Verb || got["resource"] != tt.command.Resource {
				t.Errorf("structured fields lost: %s", raw)
			}
		})
	}
}

func TestCommandJSON_KeepsOmittingEmptyFields(t *testing.T) {
	raw, _ := json.Marshal(models.Command{Verb: "get", Resource: "nodes"})

	for _, field := range []string{`"name"`, `"namespace"`, `"flags"`} {
		if strings.Contains(string(raw), field) {
			t.Errorf("%s should be omitted when empty: %s", field, raw)
		}
	}
}

func TestCommandJSON_WorksInsideARemediation(t *testing.T) {
	raw, err := json.Marshal(models.Remediation{
		Title: "t", Description: "d",
		Commands: []models.Command{{Verb: "describe", Resource: "pod", Name: "x", Namespace: "y"}},
	})
	if err != nil || !strings.Contains(string(raw), `"display":"kubectl describe pod x -n y"`) {
		t.Errorf("%v %s", err, raw)
	}
}
