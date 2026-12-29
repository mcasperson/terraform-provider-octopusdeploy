package internal

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
)

// NewSSHEndpoint creates an SSH endpoint that can always be sent to Octopus.
//
// The client parses the URI from the host and the port, and leaves it nil when that
// fails, for instance for a host of "10.0.0.5:22" or a port of -1. Writing the
// endpoint to JSON then crashes. Octopus works the URI out for itself and ignores the
// one it is sent, and it refuses a wrong host or port with a message that says why.
func NewSSHEndpoint(host string, port int, fingerprint string) *machines.SSHEndpoint {
	endpoint := machines.NewSSHEndpoint(host, port, fingerprint)
	if endpoint.URI == nil {
		endpoint.URI = &url.URL{Scheme: "ssh", Host: net.JoinHostPort(host, strconv.Itoa(port)), Path: "/"}
	}
	return endpoint
}

// ValidateSSHHost refuses a host Octopus would store but cannot use, or that it
// trims before storing. The server's own checks are only that the host is at most
// 200 characters, has no "://" prefix and no ":<digits>" suffix, so it happily
// stores hosts with a path, a user name, a fragment or a port, and trims padded
// hosts — all of which then fail or diverge from the configuration. The URL
// parse alone accepts several of those (a slash becomes a path, "@" a user
// info, "host:22" a bracketed host), so the characters are checked directly.
func ValidateSSHHost(host string) error {
	if host == "" {
		return fmt.Errorf("host must not be empty")
	}
	if strings.TrimSpace(host) != host {
		return fmt.Errorf("%q must not have leading or trailing whitespace; Octopus trims it, so the worker would be stored under a different host", host)
	}
	if len(host) > 200 {
		return fmt.Errorf("%q is longer than 200 characters", host)
	}
	for _, r := range host {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("%q is not a valid host name or IP address", host)
		}
	}
	if strings.ContainsAny(host, "://:?#@[]%") {
		return fmt.Errorf("%q is not a valid host name or IP address: it must not contain a protocol, port, path, query, fragment or user name", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() == nil {
			return fmt.Errorf("%q is not a valid host name or IP address: IPv6 addresses are not accepted", host)
		}
		return nil
	}
	for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
		if label == "" || label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("%q is not a valid host name or IP address", host)
		}
		for _, r := range label {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
				return fmt.Errorf("%q is not a valid host name or IP address", host)
			}
		}
	}
	return nil
}
