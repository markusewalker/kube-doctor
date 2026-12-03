package models

import "slices"

type ContextInfo struct {
	Cluster   string `json:"cluster"`
	Current   bool   `json:"current"`
	Name      string `json:"name"`
	Namespace string `json:"namespace,omitempty"`
	Server    string `json:"server"`
	User      string `json:"user"`
}

type ContextWarning struct {
	Contexts []string `json:"contexts"`
	Message  string   `json:"message"`
}

type ContextList struct {
	Contexts []ContextInfo    `json:"contexts"`
	Current  string           `json:"current"`
	Warnings []ContextWarning `json:"warnings"`
}

// WarningsFor is a function that returns the warnings that mention the named context.
func (l ContextList) WarningsFor(name string) []ContextWarning {
	var out []ContextWarning

	for _, w := range l.Warnings {
		if slices.Contains(w.Contexts, name) {
			out = append(out, w)
		}
	}

	return out
}

// WithDefault is a function that returns a copy of the list in which the named context is the
// current one.
func (l ContextList) WithDefault(name string) ContextList {
	found := false

	for _, c := range l.Contexts {
		found = found || c.Name == name
	}

	if name == "" || !found {
		return l
	}

	out := l
	out.Current = name
	out.Contexts = make([]ContextInfo, len(l.Contexts))

	for i, c := range l.Contexts {
		c.Current = c.Name == name
		out.Contexts[i] = c
	}

	return out
}
