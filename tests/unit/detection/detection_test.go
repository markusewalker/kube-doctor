package detection_test

import (
	"testing"

	"github.com/markusewalker/kubedoctor/internal/cluster/detection"
)

func TestDistributionDetect(t *testing.T) {
	tests := []struct {
		name     string
		snapshot detection.Snapshot
		want     string
		conf     detection.Confidence
	}{
		{"k3s", detection.Snapshot{KubernetesVersion: "v1.36.5+k3s1"}, "K3s", detection.ConfidenceHigh},
		{"rke2", detection.Snapshot{KubernetesVersion: "v1.36.5+RKE2r1"}, "RKE2", detection.ConfidenceHigh},
		{"microk8s", detection.Snapshot{KubernetesVersion: "v1.36.5", Namespaces: []string{"kube-system", "containerd"},
			Nodes: []detection.NodeMetadata{{
				OSImage: "Ubuntu 26.04",
				Labels:  map[string]string{"microk8s.io/cluster": "true"},
			}},
		}, "MicroK8s", detection.ConfidenceMedium},
		{"microk8s missing label", detection.Snapshot{Namespaces: []string{"kube-system", "containerd"},
			Nodes: []detection.NodeMetadata{{OSImage: "Ubuntu 26.04"}}}, "Unknown", detection.ConfidenceLow},
		{"unknown", detection.Snapshot{KubernetesVersion: "v1.36.5"}, "Unknown", detection.ConfidenceLow},
		{"empty", detection.Snapshot{}, "Unknown", detection.ConfidenceLow},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := (&detection.DistributionDetector{}).Detect(tt.snapshot)
			if len(got) != 1 {
				t.Fatalf("expected 1 result, got %d", len(got))
			}

			if got[0].Name != tt.want || got[0].Confidence != tt.conf {
				t.Errorf("got %s/%s, want %s/%s", got[0].Name, got[0].Confidence, tt.want, tt.conf)
			}

			if got[0].Category != detection.CategoryDistribution {
				t.Errorf("wrong category %s", got[0].Category)
			}

			if len(got[0].Evidence) == 0 {
				t.Error("expected evidence")
			}
		})
	}
}

func TestProviderDetect(t *testing.T) {
	node := func(providerID string, labels map[string]string) detection.Snapshot {
		return detection.Snapshot{Nodes: []detection.NodeMetadata{{ProviderID: providerID, Labels: labels}}}
	}

	tests := []struct {
		name     string
		snapshot detection.Snapshot
		want     string
		conf     detection.Confidence
	}{
		{"aws provider id", node("aws:///us-east-1a/i-123", nil), "AWS", detection.ConfidenceHigh},
		{"azure provider id", node("azure:///subscriptions/x", nil), "Azure", detection.ConfidenceHigh},
		{"gce provider id", node("gce://proj/zone/vm", nil), "Google Cloud", detection.ConfidenceHigh},
		{"oci provider id", node("oci://ocid", nil), "Oracle Cloud", detection.ConfidenceHigh},
		{"provider id case-insensitive", node("AWS://x", nil), "AWS", detection.ConfidenceHigh},
		{"aws label only", node("", map[string]string{"eks.amazonaws.com/nodegroup": "ng"}), "AWS", detection.ConfidenceMedium},
		{"azure label only", node("", map[string]string{"kubernetes.azure.com/cluster": "c"}), "Azure", detection.ConfidenceMedium},
		{"do label only", node("", map[string]string{"doks.digitalocean.com/node-id": "1"}), "DigitalOcean", detection.ConfidenceMedium},
		{"gke label only", node("", map[string]string{"cloud.google.com/gke-nodepool": "p"}), "Google Cloud", detection.ConfidenceMedium},
		{"oke label only", node("", map[string]string{"oke.oraclecloud.com/x": "1"}), "Oracle Cloud", detection.ConfidenceMedium},
		{"label + provider id", node("aws://x", map[string]string{"eks.amazonaws.com/x": "1"}), "AWS", detection.ConfidenceHigh},
		{"none", node("", map[string]string{"foo": "bar"}), "Self-managed / Unknown", detection.ConfidenceLow},
		{"no nodes", detection.Snapshot{}, "Self-managed / Unknown", detection.ConfidenceLow},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := (&detection.ProviderDetector{}).Detect(tt.snapshot)
			if len(got) != 1 {
				t.Fatalf("expected 1 result, got %d", len(got))
			}

			if got[0].Name != tt.want || got[0].Confidence != tt.conf {
				t.Errorf("got %s/%s, want %s/%s", got[0].Name, got[0].Confidence, tt.want, tt.conf)
			}

			if got[0].Category != detection.CategoryProvider {
				t.Errorf("wrong category %s", got[0].Category)
			}

			if len(got[0].Evidence) == 0 {
				t.Error("expected evidence")
			}
		})
	}
}

func TestDetectorNames(t *testing.T) {
	for want, detect := range map[string]detection.Detector{
		"distribution": &detection.DistributionDetector{},
		"provider":     &detection.ProviderDetector{},
	} {
		if detect.Name() != want {
			t.Errorf("got %q, want %q", detect.Name(), want)
		}
	}
}

type fakeDetector struct{ results []detection.Result }

func (f fakeDetector) Name() string                                 { return "fake" }
func (f fakeDetector) Detect(detection.Snapshot) []detection.Result { return f.results }

func TestRegistry(t *testing.T) {
	registry := detection.NewRegistry()
	if got := registry.Detect(detection.Snapshot{}); len(got) != 0 {
		t.Errorf("empty registry returned %d results", len(got))
	}

	registry.Register(nil)
	registry.Register(fakeDetector{[]detection.Result{{Name: "a"}, {Name: "b"}}})
	registry.Register(fakeDetector{[]detection.Result{{Name: "c"}}})

	got := registry.Detect(detection.Snapshot{})
	if len(got) != 3 || got[0].Name != "a" || got[1].Name != "b" || got[2].Name != "c" {
		t.Errorf("unexpected results: %+v", got)
	}
}

func TestDefaultRegistry(t *testing.T) {
	got := detection.NewDefaultRegistry().Detect(detection.Snapshot{KubernetesVersion: "v1.36.5+k3s1"})
	if len(got) != 2 {
		t.Fatalf("expected 2 results, got %d", len(got))
	}

	cats := map[detection.Category]string{}
	for _, r := range got {
		cats[r.Category] = r.Name
	}

	if cats[detection.CategoryDistribution] != "K3s" {
		t.Errorf("distribution = %q", cats[detection.CategoryDistribution])
	}

	if _, ok := cats[detection.CategoryProvider]; !ok {
		t.Error("missing provider result")
	}

}

func TestProviderDetect_MixedSignalsDeterministic(t *testing.T) {
	snap := detection.Snapshot{Nodes: []detection.NodeMetadata{{
		ProviderID: "aws://x",
		Labels:     map[string]string{"kubernetes.azure.com/cluster": "c", "doks.digitalocean.com/x": "1"},
	}}}

	for i := 0; i < 50; i++ {
		got := (&detection.ProviderDetector{}).Detect(snap)[0]
		if got.Name != "AWS" || got.Confidence != detection.ConfidenceHigh {
			t.Fatalf("run %d: got %s/%s, want AWS/high", i, got.Name, got.Confidence)
		}
	}

	// Label-only ties break alphabetically.
	snap = detection.Snapshot{Nodes: []detection.NodeMetadata{{
		Labels: map[string]string{"kubernetes.azure.com/c": "1", "eks.amazonaws.com/x": "1"},
	}}}
	for i := range 50 {
		if got := (&detection.ProviderDetector{}).Detect(snap)[0]; got.Name != "AWS" {
			t.Fatalf("run %d: got %s, want AWS", i, got.Name)
		}
	}
}
