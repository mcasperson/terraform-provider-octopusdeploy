package schemas

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// sshKnownHostKeyTypes are the algorithms OpenSSH writes into a known_hosts
// entry. Octopus stores any key type verbatim and its host-key check never
// looks at it, so an invented type only ever produces an entry that can
// never match a presented key.
var sshKnownHostKeyTypes = []string{
	"ssh-ed25519",
	"ssh-ed448",
	"ssh-rsa",
	"ssh-dss",
	"ecdsa-sha2-nistp256",
	"ecdsa-sha2-nistp384",
	"ecdsa-sha2-nistp521",
	"sk-ssh-ed25519@openssh.com",
	"sk-ssh-ed448@openssh.com",
	"sk-ecdsa-sha2-nistp256@openssh.com",
}

type sshKnownHostKeyTypeValidator struct{}

func (sshKnownHostKeyTypeValidator) Description(context.Context) string {
	return "must be a recognised SSH key type, such as ssh-ed25519 or ssh-rsa"
}

func (v sshKnownHostKeyTypeValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (sshKnownHostKeyTypeValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	for _, known := range sshKnownHostKeyTypes {
		if strings.EqualFold(req.ConfigValue.ValueString(), known) {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Invalid SSH key type",
		fmt.Sprintf("%q is not a recognised SSH key type; use one of %s.", req.ConfigValue.ValueString(), strings.Join(sshKnownHostKeyTypes, ", ")))
}

// sshKnownHostBracketedPattern is the only bracketed form Octopus matches
// when connecting: a bracketed host followed by a numeric port.
var sshKnownHostBracketedPattern = regexp.MustCompile(`^\[[^\[\]\s]+\]:[0-9]+$`)

type sshKnownHostHostValidator struct{}

func (sshKnownHostHostValidator) Description(context.Context) string {
	return "must be a single host, or a bracketed host and port such as [ssh.example.com]:443"
}

func (v sshKnownHostHostValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (sshKnownHostHostValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	host := req.ConfigValue.ValueString()
	if strings.ContainsAny(host, "*?@|,\\") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid SSH known host",
			fmt.Sprintf("%q must be a single host: wildcards, comma-separated hosts, @cert-authority and hashed (|1|) hosts are never matched by Octopus when it connects.", host))
		return
	}
	if strings.ContainsAny(host, "[]") && !sshKnownHostBracketedPattern.MatchString(host) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid SSH known host",
			fmt.Sprintf("%q must be written as a bracketed host and numeric port, such as [ssh.example.com]:443.", host))
	}
}

// SSHKnownHostKeyAlgorithm decodes a known_hosts public key and returns the
// algorithm named inside the SSH wire-format blob. The blob, not the
// key_type attribute, is what Octopus hashes when checking a presented host
// key, so the two must agree.
func SSHKnownHostKeyAlgorithm(publicKey string) (string, error) {
	if len(publicKey)%4 != 0 {
		return "", fmt.Errorf("must be a base64 encoded key")
	}
	decoded, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(decoded) < 5 {
		return "", fmt.Errorf("must be a base64 encoded key")
	}
	length := binary.BigEndian.Uint32(decoded[:4])
	if int(length) == 0 || int(length)+4 > len(decoded) {
		return "", fmt.Errorf("must be a base64 encoded SSH public key")
	}
	return string(decoded[4 : 4+length]), nil
}

type sshKnownHostPublicKeyValidator struct{}

func (sshKnownHostPublicKeyValidator) Description(context.Context) string {
	return "must be a base64 encoded SSH public key"
}

func (v sshKnownHostPublicKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (sshKnownHostPublicKeyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := SSHKnownHostKeyAlgorithm(req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid SSH public key", err.Error())
	}
}
