package schemas

import (
	"strings"

	"golang.org/x/crypto/ssh"
)

// sshKeyPrivateKeyProblem refuses while planning what Octopus refuses while
// applying: a private key it cannot parse (garbage, a public key, a key padded
// with spaces), and an encrypted key whose passphrase is missing or wrong.
// Octopus answers `The private key is invalid or unsupported.` for the first
// and `The private key passphrase is incorrect.` for the second. The check
// parses the key exactly as the server does, so OpenSSH and PEM (RSA, EC)
// keys are accepted, as are keys with a leading or trailing newline.
func SshKeyPrivateKeyProblem(privateKey, passphrase string) string {
	if strings.TrimSpace(privateKey) == "" {
		return "must not be blank. Octopus answers `The private key is invalid or unsupported.`"
	}
	if strings.HasPrefix(privateKey, " ") || strings.HasPrefix(privateKey, "\t") ||
		strings.HasSuffix(privateKey, " ") || strings.HasSuffix(privateKey, "\t") {
		return "must not begin or end with a space or tab, because Octopus answers `The private key is invalid or unsupported.`"
	}
	trimmed := strings.Trim(privateKey, "\r\n")
	_, plainErr := ssh.ParsePrivateKey([]byte(trimmed))
	if plainErr != nil {
		_, err := ssh.ParsePrivateKeyWithPassphrase([]byte(trimmed), []byte(passphrase))
		if err == nil {
			return ""
		}
		if strings.Contains(plainErr.Error(), "passphrase protected") {
			return "is encrypted but the passphrase does not decrypt it. Octopus answers `The private key passphrase is incorrect.`"
		}
		return "must be a valid OpenSSH or PEM private key, because Octopus answers `The private key is invalid or unsupported.`"
	}
	return ""
}
