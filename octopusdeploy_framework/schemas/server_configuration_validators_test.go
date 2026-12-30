package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestServerURIValidator(t *testing.T) {
	for name, test := range map[string]struct {
		value string
		valid bool
	}{
		"plain https":              {"https://octopus.example.com", true},
		"http":                     {"http://octopus.example.com", true},
		"uppercase scheme/host":    {"HTTPS://OCTOPUS.EXAMPLE.COM", true},
		"port":                     {"https://octopus.example.com:8443", true},
		"path":                     {"https://octopus.example.com/base/path", true},
		"padded and trailing":      {"  https://octopus.example.com//  ", true},
		"empty clears":             {"", true},
		"whitespace only clears":   {"   ", true},
		"slash only clears":        {"/", true},
		"not a uri":                {"not a uri", false},
		"bare host":                {"octopus.example.com", false},
		"protocol relative":        {"//octopus.example.com", false},
		"no host":                  {"https://", false},
		"ftp":                      {"ftp://octopus.example.com", false},
		"javascript":               {"javascript:alert(1)", false},
		"data":                     {"data:text/html,<script>", false},
		"file":                     {"file:///etc/passwd", false},
		"mailto":                   {"mailto:a@b.com", false},
		"userinfo credentials":     {"https://user:pass@octopus.example.com", false},
		"userinfo only":            {"https://user@octopus.example.com", false},
		"query":                    {"https://octopus.example.com?x=1", false},
		"fragment":                 {"https://octopus.example.com#frag", false},
		"port zero":                {"https://octopus.example.com:0", false},
		"port too large":           {"https://octopus.example.com:99999", false},
		"port not a number":        {"https://octopus.example.com:abc", false},
		"space in path":            {"https://octopus.example.com/a b", false},
		"trailing newline trimmed": {"https://octopus.example.com\n", true},
		"interior control":         {"https://octopus.example.com/\npath", false},
		"backslash":                {"https://octopus.example.com\\path", false},
	} {
		t.Run(name, func(t *testing.T) {
			var resp validator.StringResponse
			serverURIValidator{}.ValidateString(context.Background(),
				validator.StringRequest{Path: path.Root("server_uri"), ConfigValue: types.StringValue(test.value)}, &resp)
			if test.valid {
				require.Empty(t, resp.Diagnostics)
			} else {
				require.Len(t, resp.Diagnostics, 1)
			}
		})
	}
}
