package collectors_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/markusewalker/kubedoctor/internal/collectors"
	"github.com/markusewalker/kubedoctor/internal/models"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

var base = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func event(ns, name, typ, reason string, last time.Time) *corev1.Event {
	return &corev1.Event{
		ObjectMeta:     meta(ns, name),
		Type:           typ,
		Reason:         reason,
		Message:        reason + " message",
		LastTimestamp:  metav1.NewTime(last),
		InvolvedObject: corev1.ObjectReference{Kind: "Pod", Name: "p-" + name, Namespace: ns},
	}
}

func TestCollectEvents_WarningsOnlyByDefault(t *testing.T) {
	cs := fake.NewSimpleClientset(
		event("a", "e1", "Warning", "BackOff", base),
		event("a", "e2", "Normal", "Pulled", base),
	)

	got, err := collectors.CollectEvents(context.Background(), cs, collectors.EventOptions{})
	if err != nil || len(got) != 1 || got[0].Reason != "BackOff" {
		t.Fatalf("got %+v, %v", got, err)
	}

	all, _ := collectors.CollectEvents(context.Background(), cs, collectors.EventOptions{IncludeNormal: true})
	if len(all) != 2 {
		t.Errorf("IncludeNormal: got %d events, want 2", len(all))
	}
}

func TestCollectEvents_NamespaceFilter(t *testing.T) {
	cs := fake.NewSimpleClientset(
		event("a", "e1", "Warning", "X", base),
		event("b", "e2", "Warning", "Y", base),
	)

	got, _ := collectors.CollectEvents(context.Background(), cs, collectors.EventOptions{Namespace: "b"})
	if len(got) != 1 || got[0].Namespace != "b" {
		t.Errorf("got %+v", got)
	}

	got, _ = collectors.CollectEvents(context.Background(), cs, collectors.EventOptions{})
	if len(got) != 2 {
		t.Errorf("all namespaces: got %d, want 2", len(got))
	}
}

func TestCollectEvents_NormalizesAndSortsNewestFirst(t *testing.T) {
	old := event("a", "old", "Warning", "Old", base)
	old.Count = 3
	newest := event("a", "new", "Warning", "New", base.Add(time.Hour))
	series := event("a", "series", "Warning", "Series", time.Time{})

	series.LastTimestamp = metav1.Time{}
	series.Series = &corev1.EventSeries{Count: 9, LastObservedTime: metav1.NewMicroTime(base.Add(2 * time.Hour))}

	cs := fake.NewSimpleClientset(old, newest, series)
	got, _ := collectors.CollectEvents(context.Background(), cs, collectors.EventOptions{})

	if len(got) != 3 || got[0].Reason != "Series" || got[1].Reason != "New" || got[2].Reason != "Old" {
		t.Fatalf("order: %+v", got)
	}

	if got[0].Count != 9 || got[2].Count != 3 || got[1].Count != 1 {
		t.Errorf("counts: %d %d %d, want 9 1 3", got[0].Count, got[1].Count, got[2].Count)
	}

	if got[2].Object != (models.ObjectRef{Kind: "Pod", Name: "p-old", Namespace: "a"}) || got[2].Message != "Old message" || got[2].Type != "Warning" {
		t.Errorf("fields: %+v", got[2])
	}
}

func TestCollectEvents_Error(t *testing.T) {
	cs := fake.NewSimpleClientset()
	cs.PrependReactor("list", "events", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("boom")
	})

	if _, err := collectors.CollectEvents(context.Background(), cs, collectors.EventOptions{}); err == nil {
		t.Fatal("expected error")
	}
}
