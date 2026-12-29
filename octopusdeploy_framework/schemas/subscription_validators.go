package schemas

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/helpers/validatordiag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type subscriptionNameValidator struct{}

func (v subscriptionNameValidator) Description(_ context.Context) string {
	return "Subscription name must be 1-200 characters, non-blank, and without leading or trailing whitespace."
}

func (v subscriptionNameValidator) MarkdownDescription(_ context.Context) string {
	return v.Description(context.Background())
}

func (v subscriptionNameValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "Subscription name must not be blank.", value))
	case value != strings.TrimSpace(value):
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "Subscription name must not have leading or trailing whitespace.", value))
	case len(value) > 200:
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "Subscription name must be at most 200 characters; Octopus fails to save longer names.", value))
	}
}

// parseDotNetTimeSpan parses the .NET TimeSpan string form Octopus stores and
// returns the total number of 100ns ticks. It accepts an optional sign, an
// optional days prefix, hh:mm with optional :ss and optional fraction.
func parseDotNetTimeSpan(value string) (ticks int64, ok bool) {
	if value == "" {
		return 0, false
	}
	negative := false
	if strings.HasPrefix(value, "-") {
		negative = true
		value = value[1:]
	} else if strings.HasPrefix(value, "+") {
		value = value[1:]
	}
	if value == "" {
		return 0, false
	}
	var days int64
	if i := strings.Index(value, "."); i >= 0 {
		d, err := strconv.ParseInt(value[:i], 10, 64)
		if err != nil || d < 0 {
			return 0, false
		}
		days = d
		value = value[i+1:]
	}
	parts := strings.Split(value, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	// hh and mm must be exactly two digits in the canonical form.
	if len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, false
	}
	hours, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || hours > 23 {
		return 0, false
	}
	minutes, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || minutes > 59 {
		return 0, false
	}
	var seconds, fractionTicks int64
	if len(parts) == 3 {
		sec := parts[2]
		if i := strings.Index(sec, "."); i >= 0 {
			frac := sec[i+1:]
			if len(frac) == 0 || len(frac) > 7 {
				return 0, false
			}
			for _, r := range frac {
				if r < '0' || r > '9' {
					return 0, false
				}
			}
			sec = sec[:i]
			f, err := strconv.ParseInt(frac, 10, 64)
			if err != nil {
				return 0, false
			}
			fractionTicks = f * int64(1) * int64(pow10(7-len(frac)))
		}
		if len(sec) != 2 {
			return 0, false
		}
		seconds, err = strconv.ParseInt(sec, 10, 64)
		if err != nil || seconds > 59 {
			return 0, false
		}
	}
	totalDays := days*24 + hours
	ticks = ((totalDays*60+minutes)*60+seconds)*10_000_000 + fractionTicks
	if negative {
		ticks = -ticks
	}
	return ticks, true
}

func pow10(n int) int64 {
	r := int64(1)
	for i := 0; i < n; i++ {
		r *= 10
	}
	return r
}

func formatDotNetTimeSpan(ticks int64) string {
	negative := ticks < 0
	if negative {
		ticks = -ticks
	}
	fraction := ticks % 10_000_000
	seconds := ticks / 10_000_000
	days := seconds / 86400
	hours := (seconds % 86400) / 3600
	minutes := (seconds % 3600) / 60
	secs := seconds % 60
	var b strings.Builder
	if negative {
		b.WriteString("-")
	}
	if days > 0 {
		fmt.Fprintf(&b, "%d.%02d:%02d:%02d", days, hours, minutes, secs)
	} else {
		fmt.Fprintf(&b, "%02d:%02d:%02d", hours, minutes, secs)
	}
	if fraction != 0 {
		fmt.Fprintf(&b, ".%07d", fraction)
	}
	return b.String()
}

type subscriptionTimeSpanValidator struct {
	kind string // "frequency" or "timeout"
}

func (v subscriptionTimeSpanValidator) Description(_ context.Context) string {
	return fmt.Sprintf("Must be a positive .NET TimeSpan in the exact form Octopus returns (e.g. \"01:00:00\" or \"1.01:00:00\").%s", v.timeoutSuffix())
}

func (v subscriptionTimeSpanValidator) MarkdownDescription(_ context.Context) string {
	return v.Description(context.Background())
}

func (v subscriptionTimeSpanValidator) timeoutSuffix() string {
	if v.kind == "timeout" {
		return " Webhook timeouts must be greater than zero and at most 60 seconds."
	}
	return ""
}

func (v subscriptionTimeSpanValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	ticks, ok := parseDotNetTimeSpan(value)
	if !ok || formatDotNetTimeSpan(ticks) != value {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path,
			"Value must be a .NET TimeSpan in the exact form Octopus returns, such as \"01:00:00\" or \"1.01:00:00\" (two-digit fields, days prefix when 24 hours or more, seven fraction digits). Octopus rewrites other forms, so state would never match the configuration.", value))
		return
	}
	if ticks <= 0 {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "Value must be greater than zero.", value))
		return
	}
	if v.kind == "timeout" && ticks > 60*10_000_000 {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path, "Webhook timeout must be at most 60 seconds.", value))
	}
}

type subscriptionWebhookURIValidator struct{}

func (v subscriptionWebhookURIValidator) Description(_ context.Context) string {
	return "Webhook URI must be a fully-qualified http, https or ftp URL with a host and no surrounding whitespace."
}

func (v subscriptionWebhookURIValidator) MarkdownDescription(_ context.Context) string {
	return v.Description(context.Background())
}

func (v subscriptionWebhookURIValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	u, err := url.Parse(value)
	if err != nil || u.Host == "" || value != strings.TrimSpace(value) ||
		!(u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "ftp") {
		resp.Diagnostics.Append(validatordiag.InvalidAttributeValueDiagnostic(req.Path,
			"Webhook URI must be a fully-qualified http, https or ftp URL with a host and no surrounding whitespace.", value))
	}
}

var _ validator.String = subscriptionNameValidator{}
var _ validator.String = subscriptionTimeSpanValidator{}
var _ validator.String = subscriptionWebhookURIValidator{}
var _ = types.StringValue
