package collectors

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/markusewalker/kubedoctor/internal/models"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
)

type EventOptions struct {
	Namespace     string
	IncludeNormal bool
}

// CollectEvents is a function that returns events, in order of the newest events first.
func CollectEvents(ctx context.Context, cs kubernetes.Interface, opts EventOptions) ([]models.Event, error) {
	listOpts := metav1.ListOptions{}
	if !opts.IncludeNormal {
		listOpts.FieldSelector = "type=" + models.EventTypeWarning
	}

	list, err := cs.CoreV1().Events(opts.Namespace).List(ctx, listOpts)
	if err != nil {
		return nil, fmt.Errorf("collect events: %w", err)
	}

	events := make([]models.Event, 0, len(list.Items))

	for i := range list.Items {
		if !opts.IncludeNormal && list.Items[i].Type != models.EventTypeWarning {
			continue
		}

		events = append(events, normalizeEvent(&list.Items[i]))
	}

	sort.SliceStable(events, func(i, j int) bool { return events[i].LastSeen.After(events[j].LastSeen) })

	return events, nil
}

func normalizeEvent(e *corev1.Event) models.Event {
	count := e.Count
	if e.Series != nil && e.Series.Count > count {
		count = e.Series.Count
	}

	if count == 0 {
		count = 1
	}

	return models.Event{
		Count:     count,
		LastSeen:  eventTime(e),
		Message:   e.Message,
		Namespace: e.Namespace,
		Object: models.ObjectRef{
			Kind:      e.InvolvedObject.Kind,
			Name:      e.InvolvedObject.Name,
			Namespace: e.InvolvedObject.Namespace,
		},
		Reason: e.Reason,
		Type:   e.Type,
	}
}

func eventTime(e *corev1.Event) time.Time {
	switch {
	case e.Series != nil && !e.Series.LastObservedTime.IsZero():
		return e.Series.LastObservedTime.Time
	case !e.LastTimestamp.IsZero():
		return e.LastTimestamp.Time
	case !e.EventTime.IsZero():
		return e.EventTime.Time
	default:
		return e.CreationTimestamp.Time
	}
}
