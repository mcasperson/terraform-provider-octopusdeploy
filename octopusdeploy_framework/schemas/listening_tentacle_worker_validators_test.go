package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestListeningTentacleWorkerNameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"worker":                 "none",
		"96203ED8424620":         "none",
		strings.Repeat("x", 200): "none",
		"":                       "Blank Worker Name",
		"   ":                    "Blank Worker Name",
		" worker":                "Padded Worker Name",
		"worker ":                "Padded Worker Name",
		"\nworker":               "Padded Worker Name",
		"worker\n":               "Padded Worker Name",
		strings.Repeat("x", 201): "Worker Name Too Long",
		"all":                    "Reserved Worker Name",
		"ALL":                    "Reserved Worker Name",
	} {
		resp := &validator.StringResponse{}
		listeningTentacleWorkerNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	listeningTentacleWorkerNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestListeningTentacleThumbprintValidator(t *testing.T) {
	for value, expected := range map[string]bool{
		"96203ED84246201C26A2F4360D7CBC36AC1D232D": true,
		"96203ed84246201c26a2f4360d7cbc36ac1d232d": true,
		"a1":                 true,
		"":                   false,
		"xyz":                false,
		" 96203ED8424620":    false, // Octopus checks the value before trimming it
		"96203ED8424620 ":    false,
		"96203ED8-4246-201C": false,
	} {
		resp := &validator.StringResponse{}
		listeningTentacleThumbprintValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("thumbprint"), ConfigValue: types.StringValue(value)}, resp)
		require.Equal(t, expected, !resp.Diagnostics.HasError(), "%q", value)
	}
}

func TestListeningTentacleURIValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"https://listening.test/":          "none",
		"https://listening.test":           "none",
		"https://listening.test:10933/":    "none",
		"https://listening.test:65535/":    "none",
		"https://listening.test:0/":        "none",
		"HTTPS://listening.test:10933/":    "none", // Go lower-cases the scheme before sending it
		"https://[::1]:10933/":             "none",
		"https://us%65r@listening.test/":   "none",
		"":                                 "Invalid Tentacle URI",
		"   ":                              "Invalid Tentacle URI",
		"http://listening.test:10933/":     "Invalid Tentacle URI",
		"httpsfoo://listening.test:10933/": "Invalid Tentacle URI",
		"poll://abcdefghij0123456789/":     "Invalid Tentacle URI",
		"ssh://listening.test:10933/":      "Invalid Tentacle URI",
		"https:///x":                       "Invalid Tentacle URI", // Go parses it, .NET throws
		"https:/a.test":                    "Invalid Tentacle URI",
		"https://listening.test:99999/":    "Invalid Tentacle URI", // Go parses it, .NET throws
		"https://listening.test:65536/":    "Invalid Tentacle URI",
		"https://my host:10933/":           "Invalid URL",
		"https://host:abc/":                "Invalid URL",
		" https://listening.test ":         "Invalid URL",
		"git@github.com:org/repo.git":      "Invalid URL",
	} {
		resp := &validator.StringResponse{}
		listeningTentacleURIValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("uri"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	// The SSH hint of parsableURLValidator is kept for the scp-style form.
	resp := &validator.StringResponse{}
	listeningTentacleURIValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("uri"), ConfigValue: types.StringValue("git@github.com:org/repo.git")}, resp)
	require.True(t, resp.Diagnostics.HasError())
	require.Contains(t, resp.Diagnostics[0].Detail(), "ssh://git@github.com/org/repo.git")
}
