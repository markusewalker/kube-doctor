package models

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

var (
	allowedVerbs    = map[string]bool{"describe": true, "get": true, "logs": true, "top": true}
	deniedResources = map[string]bool{"secret": true, "secrets": true}
	allowedFlags    = map[string]*regexp.Regexp{
		"--all-containers": nil,
		"--all-namespaces": nil,
		"--containers":     nil,
		"--field-selector": regexp.MustCompile(`^[A-Za-z0-9._,!=/-]+$`),
		"--previous":       nil,
		"--show-labels":    nil,
		"--sort-by":        regexp.MustCompile(`^\.[A-Za-z0-9.]+$`),
		"--tail":           regexp.MustCompile(`^[0-9]{1,5}$`),
		"-o":               regexp.MustCompile(`^(wide|yaml|json|name)$`),
	}

	nameRE = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
)

type Command struct {
	Flags     []string `json:"flags,omitempty"`
	Name      string   `json:"name,omitempty"`
	Namespace string   `json:"namespace,omitempty"`
	Resource  string   `json:"resource"`
	Verb      string   `json:"verb"`
}

type Remediation struct {
	Commands    []Command `json:"commands,omitempty"`
	Description string    `json:"description"`
	Title       string    `json:"title"`
}

func (c Command) Validate() error {
	if !allowedVerbs[c.Verb] {
		return fmt.Errorf("verb %q is not allowed (read-only verbs only)", c.Verb)
	}

	if !nameRE.MatchString(c.Resource) {
		return fmt.Errorf("invalid resource %q", c.Resource)
	}

	if deniedResources[strings.ToLower(c.Resource)] {
		return fmt.Errorf("resource %q is not allowed", c.Resource)
	}

	if c.Name != "" && !nameRE.MatchString(c.Name) {
		return fmt.Errorf("invalid name %q", c.Name)
	}

	if c.Namespace != "" && !nameRE.MatchString(c.Namespace) {
		return fmt.Errorf("invalid namespace %q", c.Namespace)
	}

	for _, flag := range c.Flags {
		name, value, hasValue := strings.Cut(flag, "=")

		pattern, ok := allowedFlags[name]
		if !ok {
			return fmt.Errorf("flag %q is not allowed", name)
		}

		if pattern == nil && hasValue {
			return fmt.Errorf("flag %q does not take a value", name)
		}

		if pattern != nil && (!hasValue || !pattern.MatchString(value)) {
			return fmt.Errorf("invalid value for flag %q", name)
		}
	}

	return nil
}

// MarshalJSON is a function that adds the rendered command line as "display", so clients show exactly
// what String produces instead of formatting commands themselves (kubectl's argument rules, such as
// "logs TYPE/NAME", then live in one place).
func (c Command) MarshalJSON() ([]byte, error) {
	type plain Command // has no methods, so marshalling it does not recurse

	return json.Marshal(struct {
		plain
		Display string `json:"display"`
	}{plain: plain(c), Display: c.String()})
}

func (c Command) String() string {
	parts := []string{"kubectl", c.Verb, c.Resource}

	if c.Name != "" {
		parts = append(parts, c.Name)
	}

	if c.Verb == "logs" && c.Name != "" {
		parts = []string{"kubectl", c.Verb, c.Resource + "/" + c.Name}
	}

	if c.Namespace != "" {
		parts = append(parts, "-n", c.Namespace)
	}

	parts = append(parts, c.Flags...)

	return strings.Join(parts, " ")
}

func CauseKinds() []CauseKind {
	return []CauseKind{
		CauseApplicationCrash,
		CauseContainerStartFailure,
		CauseImagePullFailure,
		CauseInsufficientResources,
		CauseNodeNotReady,
		CauseOOMKilled,
		CauseReadinessFailure,
		CauseReplicaFailure,
		CauseSchedulingConstraint,
		CauseStorageUnavailable,
	}
}
