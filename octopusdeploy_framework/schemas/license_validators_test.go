package schemas

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

// The license API takes the license text itself, while the Octopus CLI decodes Base64 and strips a byte-order mark.
// The values below are the shapes that the CLI accepts and the API refuses with "The license text is not a valid XML
// document", which does not name the cause, and the shapes the API accepts.

// testLicense is the shape of a license Octopus issues: a root element with attributes and signed child elements.
const testLicense = `<License Version="1" Product="OctopusDeploy" ValidFrom="2026-01-01">
  <Signature algo="http://www.w3.org/2000/09/xmldsig#rsa-sha1">c2lnbmF0dXJl</Signature>
  <SignatureValue>dmFsdWU=</SignatureValue>
</License>`

func checkLicenseString(t *testing.T, v validator.String, name string, value types.String) (errs, warns []string) {
	t.Helper()
	var response validator.StringResponse
	v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root(name), ConfigValue: value}, &response)
	for _, diagnostic := range response.Diagnostics.Errors() {
		errs = append(errs, diagnostic.Summary()+" "+diagnostic.Detail())
	}
	for _, diagnostic := range response.Diagnostics.Warnings() {
		warns = append(warns, diagnostic.Summary()+" "+diagnostic.Detail())
	}
	return errs, warns
}

func TestLicenseTextValidator(t *testing.T) {
	v := licenseTextValidator{}

	for _, value := range []string{
		testLicense,
		`<?xml version="1.0" encoding="utf-8"?>` + testLicense,
		strings.ReplaceAll(testLicense, "\n", "\r\n"),
		"  " + testLicense + "\n",
		// Not the license: left to Octopus, which refuses it with its own message.
		"not a license",
		// Base64 that does not decode to XML: not the encoded license either.
		"YWJjZA==",
		"abcdefgh",
		"abcd",
	} {
		errs, warns := checkLicenseString(t, v, "license_text", types.StringValue(value))
		require.Emptyf(t, errs, "%q", value)
		require.Emptyf(t, warns, "%q", value)
	}

	problems := map[string]string{
		"":                           "blank",
		"   ":                        "blank",
		"\t\n ":                      "blank",
		bom + testLicense:            "byte-order mark",
		"  \r\n" + bom + testLicense: "byte-order mark",
		base64.StdEncoding.EncodeToString([]byte(testLicense)): "Base64",
		// The encoding the portal hands out, and the one a wrapped paste produces.
		base64.StdEncoding.EncodeToString(append([]byte{0xEF, 0xBB, 0xBF}, []byte(testLicense)...)): "Base64",
		wrapBase64(base64.StdEncoding.EncodeToString([]byte(testLicense)), 76):                      "Base64",
		// UTF-16 LE, which the Octopus CLI also decodes.
		base64.StdEncoding.EncodeToString(utf16LE(testLicense)): "Base64",
	}
	for value, want := range problems {
		errs, _ := checkLicenseString(t, v, "license_text", types.StringValue(value))
		require.Lenf(t, errs, 1, "%q", value)
		require.Containsf(t, errs[0], want, "%q", value)
		// The diagnostic names no attribute path, so Terraform does not print the line of the configuration,
		// which holds the license.
		require.Contains(t, errs[0], "license_text")
	}

	// A null or unknown value is skipped: Terraform validates again during the apply, when they are known.
	errs, _ := checkLicenseString(t, v, "license_text", types.StringNull())
	require.Empty(t, errs)
	errs, _ = checkLicenseString(t, v, "license_text", types.StringUnknown())
	require.Empty(t, errs)
}

// wrapBase64 breaks an encoding into lines of the given length, the way a terminal or an editor wraps it.
func wrapBase64(encoded string, width int) string {
	var lines []string
	for len(encoded) > width {
		lines = append(lines, encoded[:width])
		encoded = encoded[width:]
	}
	return strings.Join(append(lines, encoded), "\n")
}

func utf16LE(value string) []byte {
	encoded := make([]byte, 0, 2*len(value))
	for _, r := range value {
		var unit [2]byte
		binary.LittleEndian.PutUint16(unit[:], uint16(r))
		encoded = append(encoded, unit[:]...)
	}
	return encoded
}

func TestLicenseReview(t *testing.T) {
	review := func(body string) []ConfigurationWarning {
		settings := ConfigurationSettings{
			Values: map[string]any{"license_text": "<License>" + body + "</License>"},
			Named:  map[string]bool{"license_text": true},
		}
		return licenseReview(settings)
	}

	// The current license holds neither element, and neither does one that does not limit retention.
	for _, body := range []string{
		"",
		"<RetentionDays>0</RetentionDays>",
		"<RetentionDays>Unlimited</RetentionDays>",
		"<RetentionDays>unlimited</RetentionDays>",
		"<RetentionDays>2147483647</RetentionDays>",
		"<RetentionDays>not-a-number</RetentionDays>",
		"<RetentionDaysOverrun>30</RetentionDaysOverrun>",
		"<TelemetryEnforced>false</TelemetryEnforced>",
	} {
		require.Emptyf(t, review(body), "%q", body)
	}

	warnings := review("<RetentionDays>90</RetentionDays>")
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "retention")
	require.Contains(t, warnings[0].Detail, "90 days")
	require.Contains(t, warnings[0].Detail, "lifecycle")
	require.Contains(t, warnings[0].Detail, "built-in feed")

	warnings = review("<TelemetryEnforced>true</TelemetryEnforced>")
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0].Summary, "telemetry")
	require.Contains(t, warnings[0].Detail, "All")

	// "True" is accepted by the server's bool.TryParse, as it is by Go's.
	require.Len(t, review("<TelemetryEnforced>True</TelemetryEnforced>"), 1)

	warnings = review("<RetentionDays>90</RetentionDays><TelemetryEnforced>true</TelemetryEnforced>")
	require.Len(t, warnings, 2)

	// A text that does not parse answers no warning: Octopus refuses it at apply with its own message.
	for _, text := range []string{"", "   ", "not xml", bom + testLicense, testLicense[:len(testLicense)/2]} {
		require.Emptyf(t, licenseReview(ConfigurationSettings{
			Values: map[string]any{"license_text": text},
			Named:  map[string]bool{"license_text": true},
		}), "%q", text)
	}

	// The license this test file stands in for, and the one the server holds, warn about nothing.
	require.Empty(t, licenseReview(ConfigurationSettings{
		Values: map[string]any{"license_text": testLicense},
		Named:  map[string]bool{"license_text": true},
	}))
}

func TestRetentionLicenseLimit(t *testing.T) {
	for raw, want := range map[string]*int{
		"":            nil,
		"  ":          nil,
		"0":           nil,
		"Unlimited":   nil,
		"uNlImItEd":   nil,
		"2147483647":  nil,
		"not-a-day":   nil,
		"-5":          nil,
		"1":           intPtr(1),
		"90":          intPtr(90),
		" 400 ":       intPtr(400),
		"99999999999": nil, // overflows an int32, which the server's int.TryParse also refuses
	} {
		require.Equalf(t, want, retentionLicenseLimit(raw), "%q", raw)
	}
}

func intPtr(v int) *int { return &v }

// The BOM as an escape, because a raw one in the source is illegal.
const bom = "\ufeff"
