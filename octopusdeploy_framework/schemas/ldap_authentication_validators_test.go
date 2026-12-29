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

func ldapStringDiags(v validator.String, value types.String) string {
	resp := &validator.StringResponse{}
	v.ValidateString(context.Background(), validator.StringRequest{
		Path:        path.Root("attribute"),
		ConfigValue: value,
	}, resp)
	var messages []string
	for _, diagnostic := range resp.Diagnostics {
		messages = append(messages, diagnostic.Summary()+": "+diagnostic.Detail())
	}
	return strings.Join(messages, "\n")
}

func TestLdapServerValidator(t *testing.T) {
	v := ldapServerValidator{}

	for _, valid := range []string{
		"", // the unset state; the plan warns about it while the extension is enabled
		"ldap.example.com",
		"LDAP.Example.COM",
		"ldap-01.example.com",
		"ldap.example.com.",
		"under_score.example.com",
		"127.0.0.1",
		"10.0.0.53",
		"::1",
		"2001:db8::1",
		"[::1]",
		"[2001:db8::1]",
	} {
		require.Empty(t, ldapStringDiags(v, types.StringValue(valid)), "%q", valid)
	}

	for _, invalid := range []string{
		"ldap://ldap.example.com",
		"ldaps://ldap.example.com",
		" ldap.example.com ",
		"ldap.example.com:636",
		"127.0.0.1:1389",
		"ldap.example.com/path",
		"user@ldap.example.com",
		"ldap.example.com\n",
		"ldap\x00.example.com",
		"[not-an-ip]",
		"fe80::1%eth0",
		strings.Repeat("a", 254),
	} {
		require.Contains(t, ldapStringDiags(v, types.StringValue(invalid)), "Invalid LDAP server", "%q", invalid)
	}

	require.Empty(t, ldapStringDiags(v, types.StringNull()))
	require.Empty(t, ldapStringDiags(v, types.StringUnknown()))
}

func TestLdapSearchFilterValidator(t *testing.T) {
	v := ldapSearchFilterValidator{attr: "user_filter", label: "user filter", stored: "stored as null"}

	for _, valid := range []string{
		"(&(objectClass=person)(sAMAccountName=*))",
		"(sAMAccountName=*)",
		"(cn=*test*)",
	} {
		require.Empty(t, ldapStringDiags(v, types.StringValue(valid)), "%q", valid)
	}

	for _, invalid := range []string{"", " ", "\t\n"} {
		diags := ldapStringDiags(v, types.StringValue(invalid))
		require.Contains(t, diags, "Invalid LDAP user filter", "%q", invalid)
		if invalid == "" {
			require.Contains(t, diags, "stored as null", "%q", invalid)
		}
	}

	require.Empty(t, ldapStringDiags(v, types.StringNull()))
	require.Empty(t, ldapStringDiags(v, types.StringUnknown()))
}

func TestSameLDAPHost(t *testing.T) {
	require.True(t, sameLDAPHost("ldap.example.com", "LDAP.example.com"))
	require.True(t, sameLDAPHost(" ldap.example.com ", "ldap.example.com"))
	require.True(t, sameLDAPHost("", ""))
	require.False(t, sameLDAPHost("ldap.example.com", "ldaps.example.com"))
	require.False(t, sameLDAPHost("ldap1.example.com", "ldap2.example.com"))
}

func ldapSettings(values map[string]any) ConfigurationSettings {
	return ConfigurationSettings{Values: values, Named: map[string]bool{}}
}

func TestReviewLDAPSettings(t *testing.T) {
	summaries := func(warnings []ConfigurationWarning) []string {
		var out []string
		for _, warning := range warnings {
			out = append(out, warning.Summary)
		}
		return out
	}

	// A healthy configuration warns about nothing.
	require.Empty(t, reviewLDAPSettings(ldapSettings(map[string]any{
		"is_enabled":                  true,
		"server":                      "ldap.example.com",
		"port":                        636,
		"security_protocol":           "SSL",
		"ignore_ssl_errors":           false,
		"user_base_dn":                "OU=People,DC=example,DC=com",
		"group_base_dn":               "OU=Groups,DC=example,DC=com",
		"user_filter":                 "(&(objectClass=person)(sAMAccountName=*))",
		"group_filter":                "(&(objectClass=group)(cn=*))",
		"nested_group_filter":         "(&(objectClass=group)(member=*))",
	})))

	// Clear text and a switched-off certificate check are security warnings.
	warnings := reviewLDAPSettings(ldapSettings(map[string]any{
		"is_enabled":        true,
		"server":            "ldap.example.com",
		"security_protocol": "None",
	}))
	require.Equal(t, []string{"LDAP credentials travel in clear text"}, summaries(warnings))
	require.Contains(t, warnings[0].Detail, "clear text")

	warnings = reviewLDAPSettings(ldapSettings(map[string]any{
		"is_enabled":        true,
		"server":            "ldap.example.com",
		"security_protocol": "StartTLS",
		"ignore_ssl_errors": true,
	}))
	require.Equal(t, []string{"LDAP certificate validation is switched off"}, summaries(warnings))

	// ignore_ssl_errors does nothing without TLS, so with the protocol at "None" it adds nothing to the clear text
	// warning.
	warnings = reviewLDAPSettings(ldapSettings(map[string]any{
		"is_enabled":        true,
		"server":            "ldap.example.com",
		"security_protocol": "None",
		"ignore_ssl_errors": true,
	}))
	require.Equal(t, []string{"LDAP credentials travel in clear text"}, summaries(warnings))

	// An enabled extension without an address to connect to fails every operation.
	warnings = reviewLDAPSettings(ldapSettings(map[string]any{
		"is_enabled":        true,
		"server":            "",
		"user_base_dn":      "",
		"group_base_dn":     "",
		"security_protocol": "None",
	}))
	require.ElementsMatch(t, []string{
		"LDAP credentials travel in clear text",
		"LDAP is enabled but server is empty",
		"LDAP is enabled but user_base_dn is empty",
		"LDAP is enabled but group_base_dn is empty",
	}, summaries(warnings))

	// The empty warnings stay away while the extension is off.
	require.Empty(t, reviewLDAPSettings(ldapSettings(map[string]any{
		"is_enabled":        false,
		"server":            "",
		"user_base_dn":      "",
		"group_base_dn":     "",
		"security_protocol": "None",
	})))

	// A filter without a star goes out as written and matches the same entries for every name.
	warnings = reviewLDAPSettings(ldapSettings(map[string]any{
		"is_enabled":            true,
		"server":                "ldap.example.com",
		"security_protocol":     "SSL",
		"user_filter":           "(&(objectClass=person))",
		"group_filter":          "(objectClass=group)",
		"nested_group_filter":   "(objectClass=group)",
		"user_base_dn":          "OU=People,DC=example,DC=com",
		"group_base_dn":         "OU=Groups,DC=example,DC=com",
	}))
	require.ElementsMatch(t, []string{
		"user_filter holds no '*'",
		"group_filter holds no '*'",
		"nested_group_filter holds no '*'",
	}, summaries(warnings))

	// Unknown values warn about nothing rather than panic.
	require.Empty(t, reviewLDAPSettings(ldapSettings(map[string]any{})))
}