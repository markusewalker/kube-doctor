package browser_test

import (
	"net"
	"strings"
	"testing"

	"github.com/markusewalker/kubedoctor/internal/browser"
)

func tcp(ip string, port int) net.Addr { return &net.TCPAddr{IP: net.ParseIP(ip), Port: port} }

func TestURLFor(t *testing.T) {
	tests := []struct {
		name string
		addr net.Addr
		want string
	}{
		{"loopback", tcp("127.0.0.1", 8080), "http://127.0.0.1:8080/"},
		{"ephemeral port as actually bound", tcp("127.0.0.1", 54321), "http://127.0.0.1:54321/"},
		{"ipv4 wildcard is localhost", tcp("0.0.0.0", 8080), "http://localhost:8080/"},
		{"ipv6 wildcard is localhost", tcp("::", 8080), "http://localhost:8080/"},
		{"ipv6 loopback is bracketed", tcp("::1", 8080), "http://[::1]:8080/"},
		{"lan address", tcp("192.168.1.5", 9000), "http://192.168.1.5:9000/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := browser.URLFor(tt.addr)
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestURLFor_RejectsNonTCP(t *testing.T) {
	if _, err := browser.URLFor(&net.UnixAddr{Name: "/tmp/s", Net: "unix"}); err == nil {
		t.Error("expected an error for a unix socket")
	}
}

func TestCommand_PerOperatingSystem(t *testing.T) {
	const url = "http://127.0.0.1:8080/"

	tests := []struct {
		goos     string
		wantName string
		wantArgs []string
	}{
		{"darwin", "open", []string{url}},
		{"linux", "xdg-open", []string{url}},
		{"freebsd", "xdg-open", []string{url}},
		{"windows", "rundll32", []string{"url.dll,FileProtocolHandler", url}},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			name, args, err := browser.Command(tt.goos, url)
			if err != nil || name != tt.wantName || strings.Join(args, "|") != strings.Join(tt.wantArgs, "|") {
				t.Errorf("got %q %q, %v", name, args, err)
			}
		})
	}
}

func TestCommand_UnsupportedSystem(t *testing.T) {
	for _, goos := range []string{"plan9", "js", "wasip1", ""} {
		if _, _, err := browser.Command(goos, "http://localhost:1/"); err == nil {
			t.Errorf("%q should be unsupported", goos)
		}
	}
}

// The command is built from a URL we construct, but it still must never become a way to launch
// anything other than a web page.
func TestCommand_OnlyEverOpensWebPages(t *testing.T) {
	refused := []string{
		"",
		"file:///etc/passwd",
		"file:///Applications/Calculator.app",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"ftp://example.com/",
		"ssh://host/",
		"x-apple.systempreferences:",
		"-a Calculator",
		"--version",
		"/usr/bin/open",
		"example.com",
		"http://",
		"https:///nohost",
		"http:// bad host/",
	}
	for _, url := range refused {
		for _, goos := range []string{"darwin", "linux", "windows"} {
			if name, args, err := browser.Command(goos, url); err == nil {
				t.Errorf("%s: %q must be refused, got %s %q", goos, url, name, args)
			}
		}
	}

	for _, url := range []string{"http://localhost:8080/", "https://example.com/a?b=c", "http://[::1]:80/"} {
		if _, _, err := browser.Command("linux", url); err != nil {
			t.Errorf("%q should be allowed: %v", url, err)
		}
	}
}

func TestCommand_PassesTheURLAsExactlyOneArgument(t *testing.T) {
	// Even an odd-looking but valid URL stays one argv element: nothing here goes through a shell.
	url := "http://localhost:8080/?a=1&b=$(whoami);ls"

	for _, goos := range []string{"darwin", "linux", "windows"} {
		_, args, err := browser.Command(goos, url)
		if err != nil {
			t.Fatalf("%s: %v", goos, err)
		}

		count := 0
		for _, a := range args {
			if strings.Contains(a, "whoami") {
				count++
				if a != url {
					t.Errorf("%s: the URL was altered: %q", goos, a)
				}
			}
		}
		if count != 1 {
			t.Errorf("%s: URL appears in %d arguments: %q", goos, count, args)
		}
	}
}

// Open validates before it runs anything, so these never start a process.
func TestOpen_RefusesBadURLsWithoutRunningAnything(t *testing.T) {
	for _, url := range []string{"file:///etc/passwd", "javascript:alert(1)", "", "-a Calculator"} {
		if err := browser.Open(url); err == nil {
			t.Errorf("Open(%q) should fail", url)
		}
	}
}

func TestShouldOpen(t *testing.T) {
	env := func(vars map[string]string) func(string) string {
		return func(k string) string { return vars[k] }
	}

	tests := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"a normal desktop session", map[string]string{}, true},
		{"CI", map[string]string{"CI": "true"}, false},
		{"CI set to anything", map[string]string{"CI": "1"}, false},
		{"over SSH", map[string]string{"SSH_CONNECTION": "10.0.0.1 5000 10.0.0.2 22"}, false},
		{"SSH terminal", map[string]string{"SSH_TTY": "/dev/pts/0"}, false},
		{"unrelated variables", map[string]string{"HOME": "/home/x", "DISPLAY": ":0"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := browser.ShouldOpen(env(tt.env)); got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
