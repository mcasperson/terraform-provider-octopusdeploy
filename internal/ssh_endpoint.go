package internal

import (
	"fmt"
	"net"
	"net/url"
	"strconv"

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

// ValidateSSHHost refuses a host that can't be part of a URL, such as one with a space.
//
// Octopus stores such a host and answers a URI the client can't read, so the create
// fails and leaves the machine behind.
func ValidateSSHHost(host string) error {
	if _, err := url.Parse("ssh://" + net.JoinHostPort(host, "22") + "/"); err != nil {
		return fmt.Errorf("%q is not a valid host name or IP address", host)
	}
	return nil
}
