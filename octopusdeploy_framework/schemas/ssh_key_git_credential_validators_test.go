package schemas

import (
	crand "crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const sshKeyValidatorEd25519Key = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW
QyNTUxOQAAACAQOn+J3d2xQTmbtNOibn9LRIk0652oLLx0iZSjgtGYKQAAAJhaZgTTWmYE
0wAAAAtzc2gtZWQyNTUxOQAAACAQOn+J3d2xQTmbtNOibn9LRIk0652oLLx0iZSjgtGYKQ
AAAED5NMdJXAc+qJei9bMrDaQhJ6y2JW4kxlD44ifRAJJOFxA6f4nd3bFBOZu006Juf0tE
iTTrnagsvHSJlKOC0ZgpAAAAEnRlcnJhZm9ybS1hY2MtdGVzdAECAw==
-----END OPENSSH PRIVATE KEY-----
`

const sshKeyValidatorEncryptedKey = `-----BEGIN OPENSSH PRIVATE KEY-----
b3BlbnNzaC1rZXktdjEAAAAACmFlczI1Ni1jdHIAAAAGYmNyeXB0AAAAGAAAABBytboBxi
hNh2+/ptGUAAcAAAAAGAAAAAEAAAAzAAAAC3NzaC1lZDI1NTE5AAAAINKW9Gg4ba2CUDBw
FV0SVpM03qAkIzuH+J4JGoiYFbqCAAAAoISKLSg3Yu4h8hJBJtMu4gwpWM3bpdiAMQvhf9
Sa00u78F0eHvV0kbc+1ToApfP7gBHUga31PDAez60nWdJ32BPgqLF5fnhPl7ZYCsnsuaGo
qTVJ6N+znn9HfPT7waRGG2pCSpAUUtLULga+XFmliJGDxNCulZf1NHTqpsWc7Tdu753Ocy
9x6H89Ayrj2kUQ5GF2xFy0thcvS4fepdGXHM8=
-----END OPENSSH PRIVATE KEY-----
`

func TestSshKeyPrivateKeyProblem(t *testing.T) {
	require.Equal(t, "", SshKeyPrivateKeyProblem(sshKeyValidatorEd25519Key, ""))
	require.Equal(t, "", SshKeyPrivateKeyProblem(sshKeyValidatorEd25519Key, "ignored for an unencrypted key"))
	require.Equal(t, "", SshKeyPrivateKeyProblem("\n"+sshKeyValidatorEd25519Key, ""))
	require.Equal(t, "", SshKeyPrivateKeyProblem(sshKeyValidatorEd25519Key+"\n\n", ""))
	require.Equal(t, "", SshKeyPrivateKeyProblem(strings.ReplaceAll(sshKeyValidatorEd25519Key, "\n", "\r\n"), ""))
	require.Equal(t, "", SshKeyPrivateKeyProblem(sshKeyValidatorEncryptedKey, "Passphrase01!"))

	rsaKey, err := rsa.GenerateKey(crand.Reader, 2048)
	require.NoError(t, err)
	rsaPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(rsaKey)})
	require.Equal(t, "", SshKeyPrivateKeyProblem(string(rsaPEM), ""))

	require.Contains(t, SshKeyPrivateKeyProblem("", ""), "must not be blank")
	require.Contains(t, SshKeyPrivateKeyProblem("not-a-key", ""), "valid OpenSSH or PEM")
	require.Contains(t, SshKeyPrivateKeyProblem("ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBA6f4nd3bFBOZu006Juf0tEiTTrnagsvHSJlKOC0Zgp", ""), "valid OpenSSH or PEM")
	require.Contains(t, SshKeyPrivateKeyProblem("  "+sshKeyValidatorEd25519Key, ""), "space or tab")
	require.Contains(t, SshKeyPrivateKeyProblem(sshKeyValidatorEd25519Key+" ", ""), "space or tab")
	require.Contains(t, SshKeyPrivateKeyProblem(sshKeyValidatorEncryptedKey, ""), "passphrase")
	require.Contains(t, SshKeyPrivateKeyProblem(sshKeyValidatorEncryptedKey, "wrong passphrase"), "passphrase")
}
