package browser

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os/exec"
	"runtime"
)

// URLFor is a function that returns the URL a browser should open for a server listening on addr.
func URLFor(addr net.Addr) (string, error) {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return "", fmt.Errorf("unsupported address type %T", addr)
	}

	host := "localhost"

	if !tcp.IP.IsUnspecified() {
		host = tcp.IP.String()
		if tcp.IP.To4() == nil {
			host = "[" + host + "]"
		}
	}

	return fmt.Sprintf("http://%s:%d/", host, tcp.Port), nil
}

// Command is a function that returns the program and arguments that open rawURL on the given
// operating system.
func Command(goos, rawURL string) (string, []string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", nil, fmt.Errorf("invalid URL: %w", err)
	}

	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", nil, errors.New("refusing to open anything but an http(s) URL with a host")
	}

	switch goos {
	case "darwin":
		return "open", []string{rawURL}, nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", rawURL}, nil
	case "linux", "freebsd", "openbsd", "netbsd", "dragonfly", "solaris":
		return "xdg-open", []string{rawURL}, nil
	default:
		return "", nil, fmt.Errorf("opening a browser is not supported on %s", goos)
	}
}

// Open is a function that opens rawURL in the default browser without waiting for it to close.
func Open(rawURL string) error {
	name, args, err := Command(runtime.GOOS, rawURL)
	if err != nil {
		return err
	}

	cmd := exec.Command(name, args...)
	err = cmd.Start()
	if err != nil {
		return err
	}

	go func() { _ = cmd.Wait() }()

	return nil
}

// ShouldOpen is a function that reports whether opening a browser is likely to help.
func ShouldOpen(getenv func(string) string) bool {
	if getenv("CI") != "" {
		return false
	}

	return getenv("SSH_CONNECTION") == "" && getenv("SSH_TTY") == ""
}
