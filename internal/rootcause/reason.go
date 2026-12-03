package rootcause

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/markusewalker/kubedoctor/internal/models"
)

// imageRE finds the image reference quoted in kubelet pull messages, e.g. `pulling image "repo/app:1.0"`.
var imageRE = regexp.MustCompile(`image "([^"]+)"`)

// pullFailures maps the text of a registry error to a short description, checked in order, so the
// most specific pattern must come first.
var pullFailures = []struct {
	description string
	patterns    []string
}{
	{"pull access denied, repository does not exist or may require authorization", []string{"pull access denied", "repository does not exist"}},
	{"the image or tag was not found in the registry", []string{"manifest unknown", "not found"}},
	{"the registry rejected the credentials", []string{"unauthorized", "authentication required", "insufficient_scope", "denied"}},
	{"the registry host could not be resolved", []string{"no such host", "server misbehaving"}},
	{"the registry could not be reached", []string{"i/o timeout", "connection refused", "deadline exceeded", "tls handshake timeout"}},
	{"the registry rate limit was reached", []string{"toomanyrequests", "rate limit"}},
	{"the image name is not valid", []string{"invalid reference format", "invalidimagename"}},
}

// imagePullReason is a function that distils the kubelet's long pull error into one short line:
// what went wrong and which image. It returns "" when nothing useful can be extracted.
func imagePullReason(container models.ContainerStatus, events []models.Event) string {
	texts := []string{container.Reason + " " + container.Message}
	for _, e := range events {
		texts = append(texts, e.Message)
	}

	var image string

	for _, t := range texts {
		if m := imageRE.FindStringSubmatch(t); m != nil {
			image = m[1]

			break
		}
	}

	description := ""

	for _, failure := range pullFailures {
		if description != "" {
			break
		}

		for _, t := range texts {
			lower := strings.ToLower(t)

			for _, p := range failure.patterns {
				if strings.Contains(lower, p) {
					description = failure.description
				}
			}
		}
	}

	switch {
	case description != "" && image != "":
		return fmt.Sprintf("%s (image %q)", description, image)
	case description != "":
		return description
	case image != "":
		return fmt.Sprintf("could not pull image %q", image)
	default:
		return ""
	}
}
