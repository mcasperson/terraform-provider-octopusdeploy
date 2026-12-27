package schemas

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// NormalizeGitCommitSigningKey answers the private key as it is sent to Octopus:
// a UTF-8 byte order mark and the white space around the armored key are removed.
//
// Octopus reads the bytes of a signing key as ASCII, so a byte order mark in
// front of the key and any white space before the `-----BEGIN` line keep it from
// finding a signing key in the key ring, and the white space after the key is of
// no account to it. A key copied out of a file, a secret store or an editor
// regularly carries one or both, and neither is part of the key.
func NormalizeGitCommitSigningKey(value string) string {
	trimmed := strings.TrimSpace(value)
	return strings.TrimSpace(strings.TrimPrefix(trimmed, "\uFEFF"))
}

// gitCommitSigningASCIIKeyValidator refuses a signing key carrying a character
// outside ASCII. Octopus reads the key as ASCII and replaces every character it
// does not know, which corrupts the key and is refused with "Can't find signing
// key in key ring." - a message that says nothing of the character that caused
// it - so the key is refused while planning instead, naming the character.
type gitCommitSigningASCIIKeyValidator struct{}

var _ validator.String = gitCommitSigningASCIIKeyValidator{}

func (v gitCommitSigningASCIIKeyValidator) Description(context.Context) string {
	return "the signing key must carry no character outside ASCII"
}

func (v gitCommitSigningASCIIKeyValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v gitCommitSigningASCIIKeyValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}

	for index, character := range NormalizeGitCommitSigningKey(req.ConfigValue.ValueString()) {
		if character > unicode.MaxASCII {
			resp.Diagnostics.AddAttributeError(req.Path, "invalid git commit signing key",
				fmt.Sprintf("The signing key carries the character %q at position %d, which is outside ASCII. Octopus reads a signing key as ASCII and replaces every character it does not know, which corrupts the key and is refused with \"Can't find signing key in key ring.\". A UTF-8 byte order mark and the white space around the key are removed before the key is sent, but no other character can be.", character, index))
			return
		}
	}
}
