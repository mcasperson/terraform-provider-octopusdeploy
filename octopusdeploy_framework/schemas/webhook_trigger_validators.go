package schemas

import (
	"context"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// WebhookSecretProblem reports why a webhook secret can never authenticate a
// request, or the empty string when the secret can be presented.
//
// Octopus compares the secret with the value of the X-Octopus-Webhook-Secret
// header byte for byte (CryptographicOperations.FixedTimeEquals over the UTF8
// bytes), and it stores and accepts any text, so the checks below hold what the
// comparison can never reach:
//
//   - The web server removes the leading and trailing white space of a header
//     value before the comparison (measured: a secret of "probe-secret-1 "
//     matches a header that carries it with a trailing space, and a stored
//     secret of " padded " matches nothing, because the header it would need
//     arrives as "padded"). A secret with padding, or nothing but white space,
//     is therefore stored and can never fire.
//   - A header value cannot carry a line break or a NUL, so a secret holding
//     one can never match either, and a sender that builds its header by
//     concatenation would inject a header line with CR or LF.
//   - The other C0 control characters and DEL are refused with them: only tab
//     was measured to survive a header intact ("tab<TAB>secret" matches), the
//     rest are either refused by the web server or by the clients that would
//     have to send them, and a secret carrying one is a mistake almost every
//     time.
func WebhookSecretProblem(secret string) string {
	if secret == "" {
		return ""
	}

	if strings.TrimSpace(secret) == "" {
		return "the secret is nothing but white space; the web server trims the header value before it compares, so such a secret can never match and the trigger could never fire"
	}

	if strings.TrimSpace(secret) != secret {
		return "the secret begins or ends with white space; the web server trims the header value before it compares, so the stored secret could never match the header a sender is able to present and the trigger could never fire"
	}

	for _, r := range secret {
		if r == '\t' {
			continue // a tab inside a header value survives, measured
		}
		if r < 0x20 || r == 0x7F {
			return "the secret contains a control character, which an HTTP header cannot carry, so the stored secret could never match a header a sender is able to present and the trigger could never fire"
		}
	}

	return ""
}

var _ validator.String = webhookSecretValidator{}

type webhookSecretValidator struct{}

func (webhookSecretValidator) Description(context.Context) string {
	return "the secret must not carry white space at its edges or a control character, because the header that presents it is trimmed and cannot carry them"
}

func (v webhookSecretValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (webhookSecretValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if problem := WebhookSecretProblem(req.ConfigValue.ValueString()); problem != "" {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid Webhook Secret", problem)
	}
}