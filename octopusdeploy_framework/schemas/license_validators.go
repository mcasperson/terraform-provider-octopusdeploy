package schemas

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// The license API takes the license text itself. The Octopus CLI is more forgiving - it decodes Base64
// (--licenseBase64) and strips a byte-order mark from a license file - so the same text that the CLI accepts can be
// refused by the API with "The license text is not a valid XML document", which does not name the cause. The
// validator below refuses those two shapes while planning, and the Review warns about what applying a license
// changes besides the license itself.

// licenseTextValidator refuses the license texts that Octopus refuses at apply with a message that does not name
// the cause: blank text, a byte-order mark in front of the XML, and the Base64 encoding of the XML.
type licenseTextValidator struct{}

var _ validator.String = licenseTextValidator{}

func (licenseTextValidator) Description(context.Context) string {
	return "must be the license XML text itself, not blank, Base64-encoded or preceded by a byte-order mark"
}

func (v licenseTextValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (v licenseTextValidator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	value := req.ConfigValue.ValueString()
	switch {
	case strings.TrimSpace(value) == "":
		// Without an attribute path, which makes Terraform print the line of the configuration. That line holds the
		// license, and license_text is sensitive.
		resp.Diagnostics.AddError("Invalid license text",
			"Attribute license_text is blank. Octopus refuses a license with no text, answering \"Please provide the text of the license.\". Give it the XML document Octopus issued, for example with file() or a variable.")
	case licenseTextHasByteOrderMark(value):
		resp.Diagnostics.AddError("Invalid license text",
			"Attribute license_text starts with a byte-order mark (U+FEFF), which the license API refuses with \"The license text is not a valid XML document\". The Octopus CLI strips the mark when it reads a license file, so the same file works there but not here. Save the license without the mark and try again.")
	case looksLikeEncodedLicense(value):
		resp.Diagnostics.AddError("Invalid license text",
			"Attribute license_text looks like the Base64 encoding of a license. The license API takes the XML text itself and refuses Base64 with \"The license text is not a valid XML document\"; only the Octopus CLI's --licenseBase64 decodes it. Decode the text first, for example with base64decode(), and give the API that.")
	}
}

// licenseTextHasByteOrderMark says whether the text holds a byte-order mark where XML does not allow one: at the
// start, or after white space that comes before it. The XML parser of the license API refuses both.
func licenseTextHasByteOrderMark(value string) bool {
	return strings.HasPrefix(strings.TrimLeft(value, " \t\r\n"), "\ufeff")
}

// base64LicenseCharacters mirrors the server's LooksLikeBase64String check, which the Octopus CLI uses to decide
// whether a license is encoded: the trimmed text's length is a multiple of four and every character is one of
// these.
var base64LicenseCharacters = regexp.MustCompile(`^[a-zA-Z0-9+/]*={0,3}$`)

// looksLikeEncodedLicense says whether the text is Base64 that decodes to an XML document. A license as written
// starts with "<", which is not a Base64 character, so this cannot refuse a license that the API would accept.
func looksLikeEncodedLicense(value string) bool {
	// The CLI trims the text; licenses pasted from a terminal are also tried joined without their line breaks.
	for _, candidate := range []string{strings.TrimSpace(value), strings.Join(strings.Fields(value), "")} {
		if len(candidate) < 8 || len(candidate)%4 != 0 || !base64LicenseCharacters.MatchString(candidate) {
			continue
		}
		decoded, err := base64.StdEncoding.DecodeString(candidate)
		if err == nil && decodedBytesStartWithXML(decoded) {
			return true
		}
	}
	return false
}

// decodedBytesStartWithXML says whether decoded bytes begin with the "<" of an XML document, in any of the
// encodings the Octopus CLI tries: UTF-8 and UTF-16 LE and BE, each optionally with a byte-order mark, after any
// leading white space.
func decodedBytesStartWithXML(decoded []byte) bool {
	switch {
	case bytes.HasPrefix(decoded, []byte{0xEF, 0xBB, 0xBF}):
		decoded = decoded[3:]
	case bytes.HasPrefix(decoded, []byte{0xFF, 0xFE}), bytes.HasPrefix(decoded, []byte{0xFE, 0xFF}):
		decoded = decoded[2:]
	}
	decoded = bytes.TrimLeft(decoded, " \t\r\n\x00")
	return len(decoded) > 0 && decoded[0] == '<'
}

// licenseXML holds the elements of a license that change settings held outside the license. The server reads them
// from the direct children of the <License> root.
type licenseXML struct {
	RetentionDays     string `xml:"RetentionDays"`
	RetentionDaysOverrun string `xml:"RetentionDaysOverrun"`
	TelemetryEnforced string `xml:"TelemetryEnforced"`
}

// licenseReview warns about what applying a license changes besides the license. Octopus rewrites the release
// retention of every lifecycle and phase, and of every built-in feed, when the license holds a retention limit, and
// turns telemetry on for a license that enforces it. None of that shows in the plan. A text that does not parse
// answers no warning: Octopus refuses it at apply with its own message.
func licenseReview(settings ConfigurationSettings) []ConfigurationWarning {
	text, _ := settings.String("license_text")
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var license licenseXML
	if err := xml.Unmarshal([]byte(text), &license); err != nil {
		return nil
	}

	var warnings []ConfigurationWarning
	if retentionLicenseLimit(license.RetentionDays) != nil {
		limit := *retentionLicenseLimit(license.RetentionDays)
		warnings = append(warnings, ConfigurationWarning{
			Summary: "this license limits retention",
			Detail: fmt.Sprintf("The license holds a retention limit of %d days. Applying it makes Octopus rewrite the release retention of every lifecycle and of every phase, and the retention of every built-in feed, to fit the limit: a policy that keeps forever, or that keeps more days than the limit, is replaced by one that keeps %d days. Those resources are not in this plan, so the change does not show in it, and the next plan of each of them shows the rewritten policy.", limit, limit),
		})
	}
	if enforced, err := strconv.ParseBool(strings.TrimSpace(license.TelemetryEnforced)); err == nil && enforced {
		warnings = append(warnings, ConfigurationWarning{
			Summary: "this license enforces telemetry",
			Detail:  "Applying the license makes Octopus turn telemetry on, with mode All, when it is not already on. That change is not in this plan and Octopus does not make it again once the license is in place.",
		})
	}
	return warnings
}

// retentionLicenseLimit answers the retention limit of a license, mirroring the server's InterpretLimitValue:
// "Unlimited", "0" and the largest int32 are unlimited, and a license with no value is unlimited. The server parses
// the value as an int32, so a number that does not fit one is unlimited here too, and a negative one - which the
// server's constructor refuses, making the license invalid - answers no limit.
func retentionLicenseLimit(raw string) *int {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.EqualFold(raw, "Unlimited") {
		return nil
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days <= 0 || days >= math.MaxInt32 {
		return nil
	}
	return &days
}