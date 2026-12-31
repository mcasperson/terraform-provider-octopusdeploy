package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// The name is stored exactly as it is written, and the endpoints refuse a name
// that is empty or white space only, one that holds a character a path segment
// may not hold, or one that resolves to the current or a parent directory. The
// plan makes the refusals stand for the ones the server makes only during an
// apply, so a configuration that cannot be created is refused before the API is
// called.
func TestPlatformHubFeedNameValidator(t *testing.T) {
	for value, refused := range map[string]bool{
		"feed":            false,
		"  padded feed  ": false,
		"tab\tname":       false,
		"colon:name":      false,
		"":                true,
		"   ":             true,
		"\t\n":            true,
		"feed/slash":      true,
		"feed{brace}":     true,
		"..":              true,
		". . ":            true,
		"feed\x00null":    true,
	} {
		resp := &validator.StringResponse{}
		platformHubFeedNameValidator{}.ValidateString(context.Background(),
			validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, refused, resp.Diagnostics.HasError(), "%q", value)
	}

	// A value the configuration leaves out, or that the plan has not resolved
	// yet, is not the validator's to refuse.
	for _, value := range []types.String{types.StringNull(), types.StringUnknown()} {
		resp := &validator.StringResponse{}
		platformHubFeedNameValidator{}.ValidateString(context.Background(),
			validator.StringRequest{Path: path.Root("name"), ConfigValue: value}, resp)
		require.False(t, resp.Diagnostics.HasError())
	}
}

// The slug is refused by the endpoints with "The slug contains invalid
// characters. It may only contain lowercase letters, '-'s, and numbers." for
// anything the pattern does not match, which includes the empty string and an
// uppercase one.
func TestPlatformHubFeedSlugPattern(t *testing.T) {
	for value, accepted := range map[string]bool{
		"feed":     true,
		"feed-1":   true,
		"a1-b2-c3": true,
		"":         false,
		"Feed":     false,
		"feed_1":   false,
		"-feed":    false,
		"feed-":    false,
		"fee--d":   false,
		"feed 1":   false,
		" ":        false,
	} {
		require.Equal(t, accepted, platformHubFeedSlugPattern.MatchString(value), "%q", value)
	}
}
