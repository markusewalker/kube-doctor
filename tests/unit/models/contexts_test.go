package models_test

import (
	"testing"

	"github.com/markusewalker/kubedoctor/internal/models"
)

func list() models.ContextList {
	return models.ContextList{
		Current: "a",
		Contexts: []models.ContextInfo{
			{Name: "a", Current: true},
			{Name: "b"},
			{Name: "c"},
		},
		Warnings: []models.ContextWarning{
			{Contexts: []string{"a", "b"}, Message: "ab"},
			{Contexts: []string{"c"}, Message: "c"},
		},
	}
}

func currents(l models.ContextList) string {
	out := ""
	for _, c := range l.Contexts {
		if c.Current {
			out += c.Name
		}
	}
	return out
}

func TestWithDefault(t *testing.T) {
	got := list().WithDefault("c")

	if got.Current != "c" || currents(got) != "c" {
		t.Errorf("c should be the only current context: %q %q", got.Current, currents(got))
	}
	if len(got.Warnings) != 2 || len(got.Contexts) != 3 {
		t.Errorf("everything else is kept: %+v", got)
	}
}

func TestWithDefault_DoesNotModifyTheOriginal(t *testing.T) {
	original := list()
	_ = original.WithDefault("c")

	if original.Current != "a" || currents(original) != "a" {
		t.Errorf("the original must be untouched: %q %q", original.Current, currents(original))
	}
}

func TestWithDefault_IgnoresNamesItCannotUse(t *testing.T) {
	for _, name := range []string{"", "nope"} {
		got := list().WithDefault(name)
		if got.Current != "a" || currents(got) != "a" {
			t.Errorf("%q should leave the list unchanged: %q %q", name, got.Current, currents(got))
		}
	}
}

func TestWarningsFor(t *testing.T) {
	l := list()

	if got := l.WarningsFor("a"); len(got) != 1 || got[0].Message != "ab" {
		t.Errorf("a: %+v", got)
	}
	if got := l.WarningsFor("b"); len(got) != 1 || got[0].Message != "ab" {
		t.Errorf("b: %+v", got)
	}
	if got := l.WarningsFor("zzz"); len(got) != 0 {
		t.Errorf("zzz: %+v", got)
	}
}
