package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/stretchr/testify/require"
)

// The web portal settings end up in the headers of every response of the server and in the address a request is
// attributed to, and Octopus stores most of them without checking: it writes the text to the header as it is, drops
// blank entries of a list when it saves, and parses the trusted proxies as IP networks when it reads them, skipping
// the ones it cannot parse. Every value that cannot work is therefore refused while planning, and the values that
// open the server together are warned about in the plan.

func webPortalConfig(name string, body string) string {
	return fmt.Sprintf("resource \"octopusdeploy_web_portal_configuration\" %q {\n%s\n}\n", name, body)
}

func webPortalSection() schemas.ConfigurationSection {
	for _, section := range schemas.ConfigurationSections {
		if section.ResourceName == "web_portal_configuration" {
			return section
		}
	}
	panic("there is no web portal section")
}

// setWebPortalCorsWhitelist changes only the CORS whitelist in Octopus, leaving the rest of the section alone.
func setWebPortalCorsWhitelist(whitelist any) error {
	section := webPortalSection()
	before, err := readConfigurationSection(octoClient, section)
	if err != nil {
		return err
	}
	delete(before, "Links")
	security, ok := before["Security"].(map[string]any)
	if !ok {
		security = map[string]any{}
		before["Security"] = security
	}
	security["CorsWhitelist"] = whitelist
	return writeConfigurationSection(octoClient, section, before)
}

// testWebPortal runs the steps, and puts the settings back whatever happens.
func testWebPortal(t *testing.T, steps ...resource.TestStep) {
	TestAccPreCheck(t)
	before, err := readConfigurationSection(octoClient, webPortalSection())
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, writeConfigurationSection(octoClient, webPortalSection(), before))
	})

	resource.Test(t, resource.TestCase{ProtoV6ProviderFactories: ProtoV6ProviderFactories(), Steps: steps})
}

func checkWebPortal(expected map[string]string) resource.TestCheckFunc {
	return testConfigurationSectionAPI(webPortalSection(), expected)
}

// Octopus compares the entries of the CORS whitelist with the Origin header exactly, without trimming white space,
// and answers the origin it matched. An entry that is not an origin can never match, so a list that holds one looks
// like it covers what it does not, and every one of these is refused while planning.
func TestAccWebPortalInvalidCorsWhitelistRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	for _, problem := range []struct {
		value   string
		message string
	}{
		{`"https://a.example.com, https://b.example.com"`, `white\s+space\s+around\s+it`},
		{`"https://exa mple.com"`, `white\s+space\s+inside\s+it`},
		{`"https://a.example.com,,https://b.example.com"`, `is\s+empty`},
		{`"https://a.example.com,"`, `is\s+empty`},
		{`"* ,https://a.example.com"`, `white\s+space\s+around\s+it`},
		{`"https://*.example.com"`, `holds\s+a\s+wildcard`},
		{`"https://example.com/"`, `has\s+a\s+path`},
		{`"https://example.com/app"`, `has\s+a\s+path`},
		{`"https://example.com?a=b"`, `has\s+a\s+query`},
		{`"banana"`, `does\s+not\s+start\s+with\s+http://\s+or\s+https://`},
		{`"ftp://example.com"`, `does\s+not\s+start\s+with\s+http://\s+or\s+https://`},
		{`"https://example.com:443"`, `names\s+the\s+default\s+port`},
		{`"http://example.com:80"`, `names\s+the\s+default\s+port`},
		{`"https://example.com:99999"`, `is\s+not\s+a\s+number\s+between\s+1\s+and\s+65535`},
		{`"https://user:pass@example.com"`, `user\s+name\s+or\s+password`},
		{`"https://example.com\r\nX-Injected: 1"`, `line\s+break\s+or\s+a\s+control\s+character`},
	} {
		t.Run(problem.value, func(t *testing.T) {
			testWebPortal(t, resource.TestStep{
				Config:      webPortalConfig("test", fmt.Sprintf("security = {\n    cors_whitelist = %s\n  }", problem.value)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(problem.message),
			})
		})
	}
}

// Octopus writes the referrer policy to the Referrer-Policy header as it is, and a browser ignores a policy it does
// not know, so the portal then sends no policy at all instead of the one the setting names. Only the policies a
// browser knows are accepted.
func TestAccWebPortalInvalidReferrerPolicyRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	for _, value := range []string{
		`"banana"`,
		`"no-referrer "`,
		`" no-referrer"`,
		`"no-referrer; script-src *"`,
		`"no-referrer\r\nX-Injected: 1"`,
		`"strict-origin-when-cross"`,
	} {
		t.Run(value, func(t *testing.T) {
			testWebPortal(t, resource.TestStep{
				Config:      webPortalConfig("test", fmt.Sprintf("security = {\n    referrer_policy = %s\n  }", value)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`not\s+a\s+policy\s+a\s+browser\s+knows`),
			})
		})
	}
}

// Octopus writes the allow-from URI to the X-Frame-Options header and to the frame-ancestors directive of the
// Content-Security-Policy header without escaping it, so a quote or a semicolon in it adds directives of its own,
// such as a script-src that allows any script, to the policy of every page of the portal.
func TestAccWebPortalInvalidAllowFromRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	for _, problem := range []struct {
		value   string
		message string
	}{
		{`"https://example.com\"; default-src *; script-src evil.com"`, `quote\s+or\s+a\s+semicolon`},
		{`"https://example.com'; default-src *"`, `quote\s+or\s+a\s+semicolon`},
		{`"https://example.com https://evil.com"`, `a\s+single\s+URI`},
		{`" https://example.com"`, `a\s+single\s+URI`},
		{`"https://example.com "`, `a\s+single\s+URI`},
		{`"https://exam ple.com"`, `a\s+single\s+URI`},
		{`"https://example.com\r\nX-Injected: 1"`, `line\s+break\s+or\s+a\s+control\s+character`},
		{`"https://*.example.com"`, `holds\s+a\s+wildcard`},
		{`"https://example.com/"`, `has\s+a\s+path`},
		{`"banana"`, `does\s+not\s+start\s+with\s+http://\s+or\s+https://`},
		{`"/etc/passwd"`, `does\s+not\s+start\s+with\s+http://\s+or\s+https://`},
	} {
		t.Run(problem.value, func(t *testing.T) {
			config := fmt.Sprintf("security = {\n    x_options = {\n      x_frame_options = \"None\"\n      x_frame_option_allow_from = %s\n    }\n  }", problem.value)
			testWebPortal(t, resource.TestStep{
				Config:      webPortalConfig("test", config),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(problem.message),
			})
		})
	}
}

// When Octopus reads the X-Forwarded-For header it parses every trusted proxy as an IP network and skips the ones it
// cannot parse, so an entry that is not an address or a network never matches: the proxy is not trusted, and every
// request behind it is attributed to the address of the proxy. A blank entry is dropped when Octopus saves the list,
// which makes the planned value and the stored one differ, so it is refused too.
func TestAccWebPortalInvalidTrustedProxyRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	for _, problem := range []struct {
		value   string
		message string
	}{
		{`["not-an-ip"]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network`},
		{`["example.com"]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network`},
		{`["*"]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network`},
		{`["999.1.1.1"]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network`},
		{`["10.0.0.0/33"]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network`},
		{`["10.0.0.0/8 "]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network`},
		{`[""]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network|must\s+not\s+be\s+blank`},
		{`["10.0.0.0/8", ""]`, `not\s+an\s+IP\s+address\s+or\s+a\s+network|must\s+not\s+be\s+blank`},
	} {
		t.Run(problem.value, func(t *testing.T) {
			testWebPortal(t, resource.TestStep{
				Config:      webPortalConfig("test", fmt.Sprintf("logging = {\n    trusted_proxies = %s\n  }", problem.value)),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(problem.message),
			})
		})
	}
}

// Octopus stores a negative max-age and writes it to the Strict-Transport-Security header as it is, every browser
// then ignores the header, and HSTS is silently off. Only 0 and above are accepted; 0 removes the policy at once.
func TestAccWebPortalNegativeMaxAgeRefusedWhilePlanning(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	testWebPortal(t, resource.TestStep{
		Config:      webPortalConfig("test", "security = {\n    http_strict_transport_security_max_age = -1\n  }"),
		PlanOnly:    true,
		ExpectError: regexp.MustCompile(`must\s+be\s+between\s+0\s+and`),
	})
}

// The values at the edges of what Octopus accepts all store and come back: an allow-from URI with a port while
// x_frame_options is None, a referrer policy in upper case, a max-age of 0, IPv6 proxies. Importing with any other
// ID is refused, because there is only one set of these settings per server.
func TestAccWebPortalEdgeValuesApply(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	config := webPortalConfig("test", `
  security = {
    cors_whitelist                         = "https://a.example.com,https://b.example.com"
    referrer_policy                        = "No-Referrer"
    http_strict_transport_security_enabled = true
    http_strict_transport_security_max_age = 0
    x_options = {
      x_frame_options           = "None"
      x_frame_option_allow_from = "https://dashboard.example.com:8443"
    }
  }
  logging = {
    trusted_proxies = ["10.0.0.1", "::1/128"]
  }`)
	restore := webPortalConfig("test", `
  security = {
    cors_whitelist                         = ""
    referrer_policy                        = ""
    http_strict_transport_security_enabled = false
    http_strict_transport_security_max_age = 31556926
    x_options = {
      x_frame_options           = "None"
      x_frame_option_allow_from = ""
    }
  }
  logging = {
    trusted_proxies = []
  }`)

	testWebPortal(t,
		resource.TestStep{
			Config: config,
			Check: checkWebPortal(map[string]string{
				"Security.CorsWhitelist":                     "https://a.example.com,https://b.example.com",
				"Security.ReferrerPolicy":                    "No-Referrer",
				"Security.HttpStrictTransportSecurityMaxAge": "0",
				"Security.XOptions.XFrameOptionAllowFrom":    "https://dashboard.example.com:8443",
				"Security.XOptions.XFrameOptions":            "None",
				"Logging.TrustedProxies":                     "[10.0.0.1,::1/128]",
			}),
		},
		resource.TestStep{
			Config:        config,
			ResourceName:  "octopusdeploy_web_portal_configuration.test",
			ImportState:   true,
			ImportStateId: "not-the-webportal",
			ExpectError:   regexp.MustCompile(`unexpected\s+ID`),
		},
		resource.TestStep{
			Config: restore,
			Check: checkWebPortal(map[string]string{
				"Security.CorsWhitelist":                     "",
				"Security.ReferrerPolicy":                    "",
				"Security.HttpStrictTransportSecurityMaxAge": "31556926",
				"Security.XOptions.XFrameOptionAllowFrom":    "",
				"Logging.TrustedProxies":                     "[]",
			}),
		},
	)
}

// A value the configuration leaves out is not written, so a whitelist set in Octopus after the plan survives an
// update of the resource.
func TestAccWebPortalLeftOutKeepsTheValueInOctopus(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	testWebPortal(t,
		resource.TestStep{
			Config: webPortalConfig("test", "security = {\n    cors_whitelist = \"https://first.example.com\"\n  }"),
			Check:  checkWebPortal(map[string]string{"Security.CorsWhitelist": "https://first.example.com"}),
		},
		resource.TestStep{
			Config: webPortalConfig("test", ""),
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_web_portal_configuration.test", plancheck.ResourceActionNoop),
				betweenPlanAndApply(func() error {
					return setWebPortalCorsWhitelist("https://changed.example.com")
				}),
			}},
			Check: checkWebPortal(map[string]string{"Security.CorsWhitelist": "https://changed.example.com"}),
		},
	)
}

// A whitelist changed in Octopus out of band is read back into the state, so the next plan of the same
// configuration puts it back.
func TestAccWebPortalOutOfBandChangeIsPlanned(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	config := webPortalConfig("test", "security = {\n    cors_whitelist = \"https://first.example.com\"\n  }")
	testWebPortal(t,
		resource.TestStep{
			Config: config,
			Check:  checkWebPortal(map[string]string{"Security.CorsWhitelist": "https://first.example.com"}),
		},
		resource.TestStep{
			PreConfig: func() {
				require.NoError(t, setWebPortalCorsWhitelist("https://out-of-band.example.com"))
			},
			Config: config,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
				plancheck.ExpectResourceAction("octopusdeploy_web_portal_configuration.test", plancheck.ResourceActionUpdate),
			}},
			Check: checkWebPortal(map[string]string{"Security.CorsWhitelist": "https://first.example.com"}),
		},
	)
}
