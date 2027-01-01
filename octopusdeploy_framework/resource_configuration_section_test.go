package octopusdeploy_framework

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// configurationSectionAccTest drives one server settings resource through a
// change, an import and a restore. The restore writes the values a new Octopus
// Server starts with, so the shared test server is left as it was found.
type configurationSectionAccTest struct {
	resourceName string
	// set is the body of the first configuration, which changes the settings.
	set string
	// setAttributes are checked on the resource and, unless secret, on the data source.
	setAttributes map[string]string
	// setAPI are checked against what Octopus answers, by dotted JSON path.
	setAPI map[string]string
	// update, when set, is applied after the import and checked with updateAPI.
	update    string
	updateAPI map[string]string
	// restore is the body of the last configuration, which puts the defaults back.
	restore    string
	restoreAPI map[string]string
	// secrets are attributes Octopus never returns, so an import cannot read them.
	secrets []string
}

func testAccConfigurationSection(t *testing.T, test configurationSectionAccTest) {
	section := configurationSectionByName(t, test.resourceName)
	resourceAddress := "octopusdeploy_" + section.ResourceName + ".test"
	dataAddress := "data.octopusdeploy_" + section.ResourceName + ".test"

	config := func(body string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_%[1]s" "test" {
%[2]s
}

data "octopusdeploy_%[1]s" "test" {
  depends_on = [octopusdeploy_%[1]s.test]
}
`, section.ResourceName, body)
	}

	var setChecks []resource.TestCheckFunc
	setChecks = append(setChecks, resource.TestCheckResourceAttr(resourceAddress, "id", section.ID))
	for attribute, value := range test.setAttributes {
		setChecks = append(setChecks, resource.TestCheckResourceAttr(resourceAddress, attribute, value))
		if !isConfigurationSecretAttribute(attribute, test.secrets) {
			setChecks = append(setChecks, resource.TestCheckResourceAttr(dataAddress, attribute, value))
		}
	}
	setChecks = append(setChecks, testConfigurationSectionAPI(section, test.setAPI))

	steps := []resource.TestStep{
		{
			Config: config(test.set),
			Check:  resource.ComposeTestCheckFunc(setChecks...),
		},
		{
			ResourceName:            resourceAddress,
			ImportState:             true,
			ImportStateId:           section.ID,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: test.secrets,
		},
	}
	if test.update != "" {
		steps = append(steps, resource.TestStep{
			Config: config(test.update),
			Check:  testConfigurationSectionAPI(section, test.updateAPI),
		})
	}
	steps = append(steps, resource.TestStep{
		Config: config(test.restore),
		Check:  testConfigurationSectionAPI(section, test.restoreAPI),
	})

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		// Destroying the resource leaves the settings alone, so they must still
		// hold what the last step wrote.
		CheckDestroy: func(*terraform.State) error {
			return testConfigurationSectionAPI(section, test.restoreAPI)(nil)
		},
		Steps: steps,
	})
}

func configurationSectionByName(t *testing.T, name string) schemas.ConfigurationSection {
	for _, section := range schemas.ConfigurationSections {
		if section.ResourceName == name {
			return section
		}
	}
	t.Fatalf("no configuration section named %s", name)
	return schemas.ConfigurationSection{}
}

func isConfigurationSecretAttribute(attribute string, secrets []string) bool {
	for _, secret := range secrets {
		if attribute == secret {
			return true
		}
	}
	return false
}

// testConfigurationSectionAPI reads the settings from Octopus and compares
// values by dotted JSON path. An expected empty string also accepts null,
// which Octopus answers for some cleared strings.
func testConfigurationSectionAPI(section schemas.ConfigurationSection, expected map[string]string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		server, err := readConfigurationSection(octoClient, section)
		if err != nil {
			return err
		}
		for jsonPath, want := range expected {
			got, found := configurationJSONPath(server, jsonPath)
			if want == "" && (!found || got == nil || got == "") {
				continue
			}
			if !found {
				return fmt.Errorf("%s: %s is missing from what Octopus answers", section.ID, jsonPath)
			}
			if gotText := configurationJSONText(got); gotText != want {
				return fmt.Errorf("%s: %s is %s, expected %s", section.ID, jsonPath, gotText, want)
			}
		}
		return nil
	}
}

func configurationJSONPath(value any, jsonPath string) (any, bool) {
	current := value
	for _, part := range strings.Split(jsonPath, ".") {
		switch node := current.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			current = next
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(node) {
				return nil, false
			}
			current = node[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func configurationJSONText(value any) string {
	switch v := value.(type) {
	case nil:
		return "<null>"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = configurationJSONText(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return fmt.Sprint(value)
}

func TestAccAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "authentication_configuration",
		set: `
  session_timeout_in_seconds          = 3600
  maximum_session_duration_in_seconds = 86400
  api_key_default_expiry_days         = 90
  api_key_max_expiry_days             = 180
  remember_me_enabled                 = false
  trusted_redirect_urls               = ["https://octopus.example.com"]
  oidc_configuration_settings = {
    oidc_issuer_url = "https://issuer.example.com"
  }`,
		setAttributes: map[string]string{
			"session_timeout_in_seconds":                  "3600",
			"maximum_session_duration_in_seconds":         "86400",
			"api_key_default_expiry_days":                 "90",
			"api_key_max_expiry_days":                     "180",
			"remember_me_enabled":                         "false",
			"trusted_redirect_urls.#":                     "1",
			"trusted_redirect_urls.0":                     "https://octopus.example.com",
			"oidc_configuration_settings.oidc_issuer_url": "https://issuer.example.com",
			// Left out of the configuration, so it keeps what Octopus holds.
			"user_api_keys_enabled": "true",
		},
		setAPI: map[string]string{
			"SessionTimeoutInSeconds":                 "3600",
			"MaximumSessionDurationInSeconds":         "86400",
			"ApiKeyDefaultExpiryDays":                 "90",
			"ApiKeyMaxExpiryDays":                     "180",
			"RememberMeEnabled":                       "false",
			"TrustedRedirectUrls":                     "[https://octopus.example.com]",
			"OidcConfigurationSettings.OidcIssuerUrl": "https://issuer.example.com",
			"UserApiKeysEnabled":                      "true",
		},
		restore: `
  session_timeout_in_seconds          = 1200
  maximum_session_duration_in_seconds = 1728000
  api_key_default_expiry_days         = 180
  api_key_max_expiry_days             = 366
  remember_me_enabled                 = true
  trusted_redirect_urls               = []
  oidc_configuration_settings = {
    oidc_issuer_url = ""
  }`,
		restoreAPI: map[string]string{
			"SessionTimeoutInSeconds":                 "1200",
			"MaximumSessionDurationInSeconds":         "1728000",
			"ApiKeyDefaultExpiryDays":                 "180",
			"ApiKeyMaxExpiryDays":                     "366",
			"RememberMeEnabled":                       "true",
			"TrustedRedirectUrls":                     "[]",
			"OidcConfigurationSettings.OidcIssuerUrl": "",
		},
	})
}

// Octopus discards blank entries from TrustedRedirectUrls as it saves them, so a
// blank element would never come back and core would reject the apply. The
// provider refuses one while planning instead.
func TestAccAuthenticationConfigurationRejectsBlankRedirectUrl(t *testing.T) {
	parallelExclusive(t, "authentication")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_authentication_configuration" "test" {
  trusted_redirect_urls = ["https://octopus.example.com", "", "   "]
}`,
				ExpectError: regexp.MustCompile(`trusted_redirect_urls\[1\] must not be blank`),
			},
		},
	})
}

func TestAccUsernamePasswordAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "username_password_authentication_configuration",
		set:           `  is_enabled = false`,
		setAttributes: map[string]string{"is_enabled": "false"},
		setAPI:        map[string]string{"IsEnabled": "false"},
		restore:       `  is_enabled = true`,
		restoreAPI:    map[string]string{"IsEnabled": "true"},
	})
}

func TestAccGuestAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "guest_authentication_configuration",
		set:           `  is_enabled = true`,
		setAttributes: map[string]string{"is_enabled": "true"},
		setAPI:        map[string]string{"IsEnabled": "true"},
		restore:       `  is_enabled = false`,
		restoreAPI:    map[string]string{"IsEnabled": "false"},
	})
}

func TestAccEntraIDAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "entra_id_authentication_configuration",
		set: `
  issuer                   = "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000"
  client_id                = "00000000-0000-0000-0000-000000000001"
  client_secret            = "entra-secret"
  role_claim_type          = "groups"
  allow_auto_user_creation = false`,
		setAttributes: map[string]string{
			"issuer":                   "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000",
			"client_id":                "00000000-0000-0000-0000-000000000001",
			"client_secret":            "entra-secret",
			"role_claim_type":          "groups",
			"allow_auto_user_creation": "false",
			"is_enabled":               "false",
		},
		setAPI: map[string]string{
			"Issuer":                "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000",
			"ClientId":              "00000000-0000-0000-0000-000000000001",
			"ClientSecret.HasValue": "true",
			"RoleClaimType":         "groups",
			"AllowAutoUserCreation": "false",
		},
		// The secret is left out, so Octopus keeps it.
		update: `
  issuer                   = "https://login.microsoftonline.com/00000000-0000-0000-0000-000000000000"
  client_id                = "00000000-0000-0000-0000-000000000002"
  role_claim_type          = "groups"
  allow_auto_user_creation = false`,
		updateAPI: map[string]string{
			"ClientId":              "00000000-0000-0000-0000-000000000002",
			"ClientSecret.HasValue": "true",
		},
		restore: `
  issuer                   = ""
  client_id                = ""
  client_secret            = ""
  role_claim_type          = "roles"
  allow_auto_user_creation = true`,
		restoreAPI: map[string]string{
			"Issuer":                "",
			"ClientId":              "",
			"ClientSecret.HasValue": "false",
			"RoleClaimType":         "roles",
			"AllowAutoUserCreation": "true",
		},
		secrets: []string{"client_secret"},
	})
}

func TestAccGoogleWorkspaceAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	test := configurationSectionAccTest{
		resourceName: "google_workspace_authentication_configuration",
		set: `
  client_id     = "000000000000-example.apps.googleusercontent.com"
  client_secret = "google-secret"
  hosted_domain = "example.com"`,
		setAttributes: map[string]string{
			"client_id":     "000000000000-example.apps.googleusercontent.com",
			"hosted_domain": "example.com",
			"issuer":        "https://accounts.google.com",
		},
		setAPI: map[string]string{
			"ClientId":              "000000000000-example.apps.googleusercontent.com",
			"ClientSecret.HasValue": "true",
			"HostedDomain":          "example.com",
		},
		// The client ID changes and the secret is left out, so Octopus keeps it.
		update: `
  client_id                  = "111111111111-example.apps.googleusercontent.com"
  hosted_domain              = "example.com"
  require_email_verified_claim = false`,
		updateAPI: map[string]string{
			"ClientId":                  "111111111111-example.apps.googleusercontent.com",
			"ClientSecret.HasValue":     "true",
			"RequireEmailVerifiedClaim": "false",
		},
		restore: `
  client_id                    = ""
  client_secret                = ""
  hosted_domain                = ""
  require_email_verified_claim = true`,
		restoreAPI: map[string]string{
			"ClientId":                  "",
			"ClientSecret.HasValue":     "false",
			"HostedDomain":              "",
			"RequireEmailVerifiedClaim": "true",
		},
		secrets: []string{"client_secret"},
	}
	// Older servers, such as the one the integration tests use, do not have RequireEmailVerifiedClaim, and the provider
	// refuses a setting the server does not have.
	if !configurationSectionHasSetting(t, test.resourceName, "RequireEmailVerifiedClaim") {
		test.update = strings.Replace(test.update, "require_email_verified_claim = false", "", 1)
		test.restore = strings.Replace(test.restore, "require_email_verified_claim = true", "", 1)
		delete(test.updateAPI, "RequireEmailVerifiedClaim")
		delete(test.restoreAPI, "RequireEmailVerifiedClaim")
	}
	testAccConfigurationSection(t, test)
}

// configurationSectionHasSetting reports whether this version of Octopus answers the setting. Octopus answers every
// setting it has, with null for one that is not set.
func configurationSectionHasSetting(t *testing.T, resourceName string, setting string) bool {
	t.Helper()
	TestAccPreCheck(t)
	server, err := readConfigurationSection(octoClient, configurationSectionByName(t, resourceName))
	if err != nil {
		t.Fatalf("unable to read the %s settings: %s", resourceName, err)
	}
	_, found := server[setting]
	return found
}

// Octopus stores the hosted domain without checking it and adds it to the address of the sign-in page unescaped as the
// hd parameter, so an & in it adds parameters of its own to the sign-in request. The provider refuses one while
// planning instead. Measured on the local server with a mock identity provider: hosted_domain
// "example.com&prompt=consent&redirect_uri=https://evil.example.com" built a sign-in address carrying the injected
// redirect_uri and prompt parameters.
func TestAccGoogleWorkspaceAuthenticationConfigurationRejectsInjectedHostedDomain(t *testing.T) {
	parallelExclusive(t, "authentication")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_google_workspace_authentication_configuration" "test" {
  hosted_domain = "example.com&redirect_uri=https://evil.example.com"
}`,
				ExpectError: regexp.MustCompile(`Invalid Google Workspace hosted domain`),
			},
		},
	})
}

// The token's hd claim is compared with the stored hosted domain case-sensitively, and Google reports the domain in
// lower case, so an upper-case value never matches and no sign-in succeeds. Octopus stores it without an error.
func TestAccGoogleWorkspaceAuthenticationConfigurationRejectsUppercaseHostedDomain(t *testing.T) {
	parallelExclusive(t, "authentication")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_google_workspace_authentication_configuration" "test" {
  hosted_domain = "Example.COM"
}`,
				ExpectError: regexp.MustCompile(`Invalid Google Workspace hosted domain`),
			},
		},
	})
}

// Octopus reads the sign-in addresses and the signing keys from /.well-known/openid-configuration below the issuer,
// adding that path to the stored text, and stores a value with a query without an error, so nobody can then sign in.
func TestAccGoogleWorkspaceAuthenticationConfigurationRejectsIssuerWithQuery(t *testing.T) {
	parallelExclusive(t, "authentication")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_google_workspace_authentication_configuration" "test" {
  issuer = "https://accounts.google.com?x=1"
}`,
				ExpectError: regexp.MustCompile(`Invalid OpenID Connect issuer`),
			},
		},
	})
}

// Octopus sends the stored client secret to the token endpoint of the issuer's well-known document. Measured on the
// local server with a mock identity provider: after the issuer moved to another server while the configuration kept
// the secret out, the next sign-in posted the stored secret to that server's token endpoint. The provider refuses the
// issuer move while the configuration does not name the secret.
func TestAccGoogleWorkspaceAuthenticationConfigurationRefusesIssuerChangeWithoutSecret(t *testing.T) {
	parallelExclusive(t, "authentication")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_google_workspace_authentication_configuration" "test" {
  issuer        = "https://accounts.google.com"
  client_id     = "000000000000-example.apps.googleusercontent.com"
  client_secret = "google-secret"
  hosted_domain = "example.com"
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_google_workspace_authentication_configuration.test", "issuer", "https://accounts.google.com"),
				),
			},
			{
				// The issuer moves to another server while the configuration leaves the secret out, so Octopus would
				// keep the stored one and send it to the new server's token endpoint at the next sign-in.
				Config: `
resource "octopusdeploy_google_workspace_authentication_configuration" "test" {
  issuer        = "https://evil.example.com"
  client_id     = "000000000000-example.apps.googleusercontent.com"
  hosted_domain = "example.com"
}`,
				ExpectError: regexp.MustCompile(`which is another server, and the configuration does not name client_secret`),
			},
			{
				Config: `
resource "octopusdeploy_google_workspace_authentication_configuration" "test" {
  issuer        = "https://accounts.google.com"
  client_id     = ""
  client_secret = ""
  hosted_domain = ""
}`,
			},
		},
	})
}

func TestAccOktaAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "okta_authentication_configuration",
		set: `
  issuer          = "https://example.okta.com"
  client_id       = "0oa000000000000000"
  client_secret   = "okta-secret"
  role_claim_type = "roles"`,
		setAttributes: map[string]string{
			"issuer":              "https://example.okta.com",
			"client_id":           "0oa000000000000000",
			"role_claim_type":     "roles",
			"username_claim_type": "preferred_username",
		},
		setAPI: map[string]string{
			"Issuer":                "https://example.okta.com",
			"ClientId":              "0oa000000000000000",
			"ClientSecret.HasValue": "true",
			"RoleClaimType":         "roles",
		},
		restore: `
  issuer          = ""
  client_id       = ""
  client_secret   = ""
  role_claim_type = "groups"`,
		restoreAPI: map[string]string{
			"Issuer":                "",
			"ClientId":              "",
			"ClientSecret.HasValue": "false",
			"RoleClaimType":         "groups",
		},
		secrets: []string{"client_secret"},
	})
}

func TestAccGenericOidcAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "generic_oidc_authentication_configuration",
		set: `
  display_name  = "Company SSO"
  issuer        = "https://sso.example.com"
  client_id     = "octopus"
  client_secret = "oidc-secret"
  scopes        = ["openid", "profile", "email"]`,
		setAttributes: map[string]string{
			"display_name": "Company SSO",
			"issuer":       "https://sso.example.com",
			"client_id":    "octopus",
			"scopes.#":     "3",
			"scopes.2":     "email",
		},
		setAPI: map[string]string{
			"DisplayName":           "Company SSO",
			"Issuer":                "https://sso.example.com",
			"ClientSecret.HasValue": "true",
			"Scopes":                "[openid,profile,email]",
		},
		restore: `
  display_name  = ""
  issuer        = ""
  client_id     = ""
  client_secret = ""
  scopes        = ["openid", "profile", "email", "groups"]`,
		restoreAPI: map[string]string{
			"DisplayName":           "",
			"Issuer":                "",
			"ClientSecret.HasValue": "false",
			"Scopes":                "[openid,profile,email,groups]",
		},
		secrets: []string{"client_secret"},
	})
}

func TestAccLdapAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "ldap_authentication_configuration",
		set: `
  server            = "ldap.example.com"
  port              = 636
  security_protocol = "SSL"
  connect_username  = "CN=octopus,DC=example,DC=com"
  connect_password  = "bind-password"
  user_base_dn      = "OU=People,DC=example,DC=com"
  attribute_mapping = {
    user_email_attribute = "email"
  }`,
		setAttributes: map[string]string{
			"server":            "ldap.example.com",
			"port":              "636",
			"security_protocol": "SSL",
			"user_base_dn":      "OU=People,DC=example,DC=com",
			// Only one mapping is configured; the others keep what Octopus holds.
			"attribute_mapping.user_email_attribute":          "email",
			"attribute_mapping.unique_account_name_attribute": "sAMAccountName",
		},
		setAPI: map[string]string{
			"Server":                              "ldap.example.com",
			"Port":                                "636",
			"SecurityProtocol":                    "SSL",
			"ConnectPassword.HasValue":            "true",
			"AttributeMapping.UserEmailAttribute": "email",
			"AttributeMapping.UniqueAccountNameAttribute": "sAMAccountName",
		},
		restore: `
  server            = ""
  port              = 389
  security_protocol = "None"
  connect_username  = ""
  connect_password  = ""
  user_base_dn      = ""
  attribute_mapping = {
    user_email_attribute = "mail"
  }`,
		restoreAPI: map[string]string{
			"Server":                              "",
			"Port":                                "389",
			"SecurityProtocol":                    "None",
			"ConnectPassword.HasValue":            "false",
			"AttributeMapping.UserEmailAttribute": "mail",
		},
		secrets: []string{"connect_password"},
	})
}

func TestAccOctopusIDAuthenticationConfiguration(t *testing.T) {
	parallelExclusive(t, "authentication")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "octopus_id_authentication_configuration",
		set: `
  client_id                = "octopus-client-id"
  client_secret            = "octopus-id-secret"
  allow_auto_user_creation = false`,
		setAttributes: map[string]string{
			"client_id":                "octopus-client-id",
			"allow_auto_user_creation": "false",
			"issuer":                   "https://account.octopus.com",
		},
		setAPI: map[string]string{
			"ClientId":              "octopus-client-id",
			"ClientSecret.HasValue": "true",
			"AllowAutoUserCreation": "false",
		},
		restore: `
  client_id                = ""
  client_secret            = ""
  allow_auto_user_creation = true`,
		restoreAPI: map[string]string{
			"ClientId":              "",
			"ClientSecret.HasValue": "false",
			"AllowAutoUserCreation": "true",
		},
		secrets: []string{"client_secret"},
	})
}

func TestAccAuthorizationServerConfiguration(t *testing.T) {
	parallelExclusive(t, "authorization_server_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "authorization_server_configuration",
		set: `
  allow_loopback_redirect_uris   = false
  allowed_redirect_uri_idn_hosts = ["tools.example.com"]`,
		setAttributes: map[string]string{
			"allow_loopback_redirect_uris":      "false",
			"allowed_redirect_uri_idn_hosts.#":  "1",
			"is_redirect_uri_allowlist_enabled": "true",
		},
		setAPI: map[string]string{
			"AllowLoopbackRedirectUris":  "false",
			"AllowedRedirectUriIdnHosts": "[tools.example.com]",
		},
		restore: `
  allow_loopback_redirect_uris   = true
  allowed_redirect_uri_idn_hosts = ["claude.ai", "chatgpt.com", "vscode.dev", "grok.com", "console.x.ai", "www.cursor.com"]`,
		restoreAPI: map[string]string{
			"AllowLoopbackRedirectUris":  "true",
			"AllowedRedirectUriIdnHosts": "[claude.ai,chatgpt.com,vscode.dev,grok.com,console.x.ai,www.cursor.com]",
		},
	})
}

// Octopus lower-cases the hosts as it saves them, so an upper-case entry would
// come back differently from the configuration and core would reject the apply.
func TestAccAuthorizationServerConfigurationRejectsUppercaseHost(t *testing.T) {
	parallelExclusive(t, "authorization_server_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_authorization_server_configuration" "test" {
  allowed_redirect_uri_idn_hosts = ["tools.example.com", "Tools.Example.com"]
}`,
				ExpectError: regexp.MustCompile(`allowed_redirect_uri_idn_hosts\[1\] must be written in lower case`),
			},
		},
	})
}

func TestAccJiraIntegrationConfiguration(t *testing.T) {
	parallelExclusive(t, "jira_integration_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "jira_integration_configuration",
		set: `
  jira_instance_type = "Server"
  base_url           = "https://jira.example.com"
  password           = "jira-app-password"
  release_note_options = {
    username            = "octopus@example.com"
    password            = "jira-api-token"
    release_note_prefix = "Release note:"
  }`,
		setAttributes: map[string]string{
			"jira_instance_type":                       "Server",
			"base_url":                                 "https://jira.example.com",
			"release_note_options.username":            "octopus@example.com",
			"release_note_options.release_note_prefix": "Release note:",
		},
		setAPI: map[string]string{
			"JiraInstanceType":                     "Server",
			"BaseUrl":                              "https://jira.example.com",
			"Password.HasValue":                    "true",
			"ReleaseNoteOptions.Username":          "octopus@example.com",
			"ReleaseNoteOptions.Password.HasValue": "true",
		},
		restore: `
  jira_instance_type = "Cloud"
  base_url           = ""
  password           = ""
  release_note_options = {
    username            = ""
    password            = ""
    release_note_prefix = ""
  }`,
		restoreAPI: map[string]string{
			"JiraInstanceType":                     "Cloud",
			"BaseUrl":                              "",
			"Password.HasValue":                    "false",
			"ReleaseNoteOptions.Username":          "",
			"ReleaseNoteOptions.Password.HasValue": "false",
		},
		secrets: []string{"password", "release_note_options.password"},
	})
}

// Octopus stores the Jira base URL without checking it, and hands it to new Uri for every request to Jira. Measured on
// the local server: "not a uri" stores and then every read of a build information with work items answers 500
// "Invalid URI: The format of the URI could not be determined.", and a padded address answers 500 "Invalid port
// specified.". The plan refuses what Octopus would store and then break on.
func TestAccJiraIntegrationConfigurationRejectsInvalidBaseURL(t *testing.T) {
	parallelExclusive(t, "jira_integration_configuration")
	for name, config := range map[string]string{
		"not a uri":    `base_url = "not a uri"`,
		"relative":     `base_url = "/jira"`,
		"padded":       `base_url = " https://jira.example.com "`,
		"credentials":  `base_url = "https://user:pass@jira.example.com"`,
		"query":        `base_url = "https://jira.example.com?q=1"`,
		"fragment":     `base_url = "https://jira.example.com#frag"`,
		"other scheme": `base_url = "ftp://jira.example.com"`,
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  ` + config + `
}`,
					ExpectError: regexp.MustCompile(`Invalid Jira base URL`),
				}},
			})
		})
	}
}

// Octopus compiles the release note prefix as the start of a .NET regular expression when it reads the comments of a
// linked work item. Measured on the local server: a stored "[" answers 400 "Invalid pattern '^[' at offset 2.
// Unterminated [] set." on every read of a build information with work items.
func TestAccJiraIntegrationConfigurationRejectsInvalidReleaseNotePrefix(t *testing.T) {
	parallelExclusive(t, "jira_integration_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  release_note_options = {
    release_note_prefix = "["
  }
}`,
				ExpectError: regexp.MustCompile(`Invalid Jira release note prefix`),
			},
			{
				Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  release_note_options = {
    release_note_prefix = "Release \\[v2\\]:"
  }
}`,
				Check: testConfigurationSectionAPI(configurationSectionByName(t, "jira_integration_configuration"), map[string]string{
					"ReleaseNoteOptions.ReleaseNotePrefix": `Release \[v2\]:`,
				}),
			},
			{
				Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  release_note_options = {
    release_note_prefix = ""
  }
}`,
			},
		},
	})
}

// Octopus sends the stored release note credentials to whatever base_url says. Measured on the local server with a
// mock Jira: after the base URL moved to another host while the configuration kept the password out, the next build
// information read posted the stored user name and password to that host as Basic authentication. The provider refuses
// the move while the configuration does not name the password.
func TestAccJiraIntegrationConfigurationRefusesBaseURLChangeWithoutPassword(t *testing.T) {
	parallelExclusive(t, "jira_integration_configuration")
	resourceName := "octopusdeploy_jira_integration_configuration.test"
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  is_enabled = true
  base_url   = "https://jira.example.com"
  release_note_options = {
    username            = "octopus@example.com"
    password            = "jira-api-token"
    release_note_prefix = "Release note:"
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "base_url", "https://jira.example.com"),
				),
			},
			{
				// The base URL moves to another server while the configuration leaves the password out, so Octopus
				// would keep the stored one and send it to the new server at the next work item read.
				Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  is_enabled = true
  base_url   = "https://evil.example.com"
  release_note_options = {
    username            = "octopus@example.com"
    release_note_prefix = "Release note:"
  }
}`,
				ExpectError: regexp.MustCompile(`which is another server, and the configuration does not name\s+release_note_options\.password`),
			},
			{
				// Naming the password lets the move through: the configuration gives Octopus the secret for the new
				// server instead of keeping the stored one.
				Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  is_enabled = true
  base_url   = "https://jira2.example.com"
  release_note_options = {
    username            = "octopus@example.com"
    password            = "jira-api-token-2"
    release_note_prefix = "Release note:"
  }
}`,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "base_url", "https://jira2.example.com"),
				),
			},
			{
				Config: `
resource "octopusdeploy_jira_integration_configuration" "test" {
  is_enabled = false
  base_url   = ""
  release_note_options = {
    username            = ""
    password            = ""
    release_note_prefix = ""
  }
}`,
			},
		},
	})
}

func TestAccJiraServiceManagementIntegrationConfiguration(t *testing.T) {
	parallelExclusive(t, "jira_service_management_integration_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "jira_service_management_integration_configuration",
		set: `
  work_notes_is_enabled = false
  connections = [
    {
      connection_name = "Production"
      base_url        = "https://jsm.example.com"
      username        = "octopus@example.com"
      token           = "jsm-token"
    }
  ]`,
		setAttributes: map[string]string{
			"work_notes_is_enabled":         "false",
			"connections.#":                 "1",
			"connections.0.connection_name": "Production",
			"connections.0.base_url":        "https://jsm.example.com",
		},
		setAPI: map[string]string{
			"WorkNotesIsEnabled":           "false",
			"Connections.0.ConnectionName": "Production",
			"Connections.0.Token.HasValue": "true",
			"Connections.0.BaseUrl":        "https://jsm.example.com",
		},
		// A second connection is added in front and the first loses its token
		// from the configuration; Octopus must still hold that token.
		update: `
  work_notes_is_enabled = false
  connections = [
    {
      connection_name = "Staging"
      base_url        = "https://jsm-staging.example.com"
    },
    {
      connection_name = "Production"
      base_url        = "https://jsm.example.com"
      username        = "octopus@example.com"
    }
  ]`,
		updateAPI: map[string]string{
			"Connections.0.ConnectionName": "Staging",
			"Connections.0.Token.HasValue": "false",
			"Connections.1.ConnectionName": "Production",
			"Connections.1.Token.HasValue": "true",
		},
		restore: `
  work_notes_is_enabled = true
  connections           = []`,
		restoreAPI: map[string]string{
			"WorkNotesIsEnabled": "true",
			"Connections":        "[]",
		},
		secrets: []string{"connections.0.token"},
	})
}

// Octopus stores every Jira Service Management connection value without checking it. Measured on the local server:
// "not a uri", an address with credentials, a query, a fragment, a token with a line break and a blank username all
// store, and JsmHttpClientFactory then hands the address to new Uri and sends "username:token" to it, so the
// connectivity check and every deployment that uses the connection fail. The plan refuses what Octopus would store.
func TestAccJiraServiceManagementIntegrationConfigurationRejectsInvalidConnectionValues(t *testing.T) {
	parallelExclusive(t, "jira_service_management_integration_configuration")
	for name, tc := range map[string]struct {
		element string
		matcher *regexp.Regexp
	}{
		"base url not a uri": {
			element: `base_url = "not a uri"
      username        = "octopus@example.com"`,
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection base URL`),
		},
		"base url padded": {
			element: `base_url = " https://jsm.example.com "
      username        = "octopus@example.com"`,
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection base URL`),
		},
		"base url credentials": {
			element: `base_url = "https://user:pass@jsm.example.com"
      username        = "octopus@example.com"`,
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection base URL`),
		},
		"base url query": {
			element: `base_url = "https://jsm.example.com?q=1"
      username        = "octopus@example.com"`,
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection base URL`),
		},
		"base url out of range port": {
			element: `base_url = "https://jsm.example.com:99999"
      username        = "octopus@example.com"`,
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection base URL`),
		},
		"token line break": {
			element: `token  = "jsm-token\n"
      username        = "octopus@example.com"`,
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection token`),
		},
		"username blank": {
			element: `username        = " "
      base_url          = "https://jsm.example.com"`,
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection user name`),
		},
		"username control character": {
			element: "username        = \"octo\\npus@example.com\"\n      base_url          = \"https://jsm.example.com\"",
			matcher: regexp.MustCompile(`Invalid Jira Service Management connection user name`),
		},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config: `
resource "octopusdeploy_jira_service_management_integration_configuration" "test" {
  connections = [
    {
      connection_name = "Prod"
` + tc.element + `
    }
  ]
}`,
					ExpectError: tc.matcher,
				}},
			})
		})
	}
}

// Octopus keeps the stored token when a write does not name one, and sends it to the connection's base_url as the
// password of the Basic authentication header. Measured on the local server: after a write that moved the base URL to
// another host while keeping the token, the stored token was answered against the new address on every later read.
// The provider refuses the move while the configuration does not name the token.
func TestAccJiraServiceManagementIntegrationConfigurationRefusesBaseURLChangeWithoutToken(t *testing.T) {
	parallelExclusive(t, "jira_service_management_integration_configuration")
	section := configurationSectionByName(t, "jira_service_management_integration_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_jira_service_management_integration_configuration" "test" {
  is_enabled = true
  connections = [
    {
      connection_name = "Prod"
      base_url        = "https://jsm1.example.com"
      username        = "octopus@example.com"
      token           = "jsm-token"
    },
    {
      connection_name = "NoToken"
      base_url        = "https://jsm2.example.com"
      username        = "octopus@example.com"
    }
  ]
}`,
				Check: testConfigurationSectionAPI(section, map[string]string{
					"Connections.0.Token.HasValue": "true",
					"Connections.1.Token.HasValue": "false",
				}),
			},
			{
				// The address of the connection that holds a token moves to another server while the configuration
				// leaves the token out, so Octopus would keep the stored one and send it to the new server. The
				// connection without a stored token may move: there is no secret to follow.
				Config: `
resource "octopusdeploy_jira_service_management_integration_configuration" "test" {
  is_enabled = true
  connections = [
    {
      connection_name = "Prod"
      base_url        = "https://evil.example.com"
      username        = "octopus@example.com"
    },
    {
      connection_name = "NoToken"
      base_url        = "https://evil2.example.com"
      username        = "octopus@example.com"
    }
  ]
}`,
				// Terraform wraps the diagnostic text, so the pattern allows a line break between any two words.
				ExpectError: regexp.MustCompile(`which\s+is\s+another\s+server,\s+and\s+the\s+configuration\s+does\s+not\s+name\s+connections\.token`),
			},
			{
				// Naming the token lets both moves through: the configuration gives Octopus the secret for the new
				// servers instead of keeping the stored one.
				Config: `
resource "octopusdeploy_jira_service_management_integration_configuration" "test" {
  is_enabled = true
  connections = [
    {
      connection_name = "Prod"
      base_url        = "https://evil.example.com"
      username        = "octopus@example.com"
      token           = "jsm-token-2"
    },
    {
      connection_name = "NoToken"
      base_url        = "https://evil2.example.com"
      username        = "octopus@example.com"
    }
  ]
}`,
				Check: testConfigurationSectionAPI(section, map[string]string{
					"Connections.0.BaseUrl": "https://evil.example.com",
					"Connections.1.BaseUrl": "https://evil2.example.com",
				}),
			},
			{
				// A different path on the same origin is the same server, so the move is allowed without the token.
				Config: `
resource "octopusdeploy_jira_service_management_integration_configuration" "test" {
  is_enabled = true
  connections = [
    {
      connection_name = "Prod"
      base_url        = "https://evil.example.com/jsm"
      username        = "octopus@example.com"
    },
    {
      connection_name = "NoToken"
      base_url        = "https://evil2.example.com"
      username        = "octopus@example.com"
    }
  ]
}`,
				Check: testConfigurationSectionAPI(section, map[string]string{
					"Connections.0.BaseUrl": "https://evil.example.com/jsm",
				}),
			},
			{
				// An empty token clears the stored one, which is also the author's choice, so the move is allowed.
				Config: `
resource "octopusdeploy_jira_service_management_integration_configuration" "test" {
  is_enabled = true
  connections = [
    {
      connection_name = "Prod"
      base_url        = "https://cleared.example.com"
      username        = "octopus@example.com"
      token           = ""
    }
  ]
}`,
				Check: testConfigurationSectionAPI(section, map[string]string{
					"Connections.0.BaseUrl":        "https://cleared.example.com",
					"Connections.0.Token.HasValue": "false",
				}),
			},
			{
				Config: `
resource "octopusdeploy_jira_service_management_integration_configuration" "test" {
  is_enabled            = false
  work_notes_is_enabled = true
  connections           = []
}`,
				Check: testConfigurationSectionAPI(section, map[string]string{
					"IsEnabled":          "false",
					"WorkNotesIsEnabled": "true",
					"Connections":        "[]",
				}),
			},
		},
	})
}

func TestAccServiceNowIntegrationConfiguration(t *testing.T) {
	parallelExclusive(t, "servicenow_integration_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "servicenow_integration_configuration",
		set: `
  connections = [
    {
      connection_name     = "Production"
      base_url            = "https://example.service-now.com"
      oauth_client_id     = "client-id"
      oauth_client_secret = "client-secret"
      username            = "octopus"
      user_password       = "password"
    }
  ]`,
		setAttributes: map[string]string{
			"connections.#":                 "1",
			"connections.0.connection_name": "Production",
			"connections.0.oauth_client_id": "client-id",
		},
		setAPI: map[string]string{
			"Connections.0.ConnectionName":             "Production",
			"Connections.0.OAuthClientSecret.HasValue": "true",
			"Connections.0.UserPassword.HasValue":      "true",
		},
		update: `
  connections = [
    {
      connection_name     = "Production"
      base_url            = "https://example2.service-now.com"
      oauth_client_id     = "client-id"
      oauth_client_secret = "client-secret"
      username            = "octopus"
      user_password       = "password"
    }
  ]`,
		updateAPI: map[string]string{
			"Connections.0.BaseUrl":                    "https://example2.service-now.com",
			"Connections.0.OAuthClientSecret.HasValue": "true",
			"Connections.0.UserPassword.HasValue":      "true",
		},
		restore: `  connections = []`,
		restoreAPI: map[string]string{
			"Connections": "[]",
		},
		secrets: []string{"connections.0.oauth_client_secret", "connections.0.user_password"},
	})
}

func TestAccAzureDevOpsIssueTrackerConfiguration(t *testing.T) {
	parallelExclusive(t, "azure_devops_issue_tracker_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "azure_devops_issue_tracker_configuration",
		set: `
  connections = [
    {
      base_url              = "https://dev.azure.com/example"
      personal_access_token = "personal-access-token"
      release_note_options = {
        release_note_prefix = "Release note:"
      }
    }
  ]`,
		setAttributes: map[string]string{
			"connections.#":          "1",
			"connections.0.base_url": "https://dev.azure.com/example",
			"connections.0.release_note_options.release_note_prefix": "Release note:",
		},
		setAPI: map[string]string{
			"Connections.0.BaseUrl":                              "https://dev.azure.com/example",
			"Connections.0.PersonalAccessToken.HasValue":         "true",
			"Connections.0.ReleaseNoteOptions.ReleaseNotePrefix": "Release note:",
		},
		restore: `  connections = []`,
		restoreAPI: map[string]string{
			"Connections": "[]",
		},
		secrets: []string{"connections.0.personal_access_token"},
	})
}

// Octopus accepts two connections naming the same base URL, and gives each an
// Id of its own. The provider matches connections by URL, so it cannot read a
// repeated URL back, and the apply used to fail with core's
// 'inconsistent values for sensitive attribute'. It refuses the repeat while
// planning instead.
func TestAccAzureDevOpsIssueTrackerConfigurationRejectsDuplicateBaseUrl(t *testing.T) {
	parallelExclusive(t, "azure_devops_issue_tracker_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: `
resource "octopusdeploy_azure_devops_issue_tracker_configuration" "test" {
  connections = [
    {
      base_url = "https://dev.azure.com/duplicate"
    },
    {
      base_url = "https://dev.azure.com/duplicate"
    }
  ]
}`,
				ExpectError: regexp.MustCompile(`Each element of connections must name a unique base_url`),
			},
		},
	})
}

func TestAccGitHubIssueTrackerConfiguration(t *testing.T) {
	parallelExclusive(t, "github_issue_tracker_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "github_issue_tracker_configuration",
		set: `
  base_url = "https://github.example.com"
  release_note_options = {
    password            = "personal-access-token"
    release_note_prefix = "Release note:"
  }`,
		setAttributes: map[string]string{
			"base_url": "https://github.example.com",
			"release_note_options.release_note_prefix": "Release note:",
		},
		setAPI: map[string]string{
			"BaseUrl":                              "https://github.example.com",
			"ReleaseNoteOptions.Password.HasValue": "true",
			"ReleaseNoteOptions.ReleaseNotePrefix": "Release note:",
		},
		restore: `
  base_url = "https://github.com"
  release_note_options = {
    password            = ""
    release_note_prefix = ""
  }`,
		restoreAPI: map[string]string{
			"BaseUrl":                              "https://github.com",
			"ReleaseNoteOptions.Password.HasValue": "false",
			"ReleaseNoteOptions.ReleaseNotePrefix": "",
		},
		secrets: []string{"release_note_options.password"},
	})
}

// Not parallel: while approvals are off, Octopus answers 404 for the approval rules of every other test.
func TestAccOctopusApprovalsConfiguration(t *testing.T) {
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "octopus_approvals_configuration",
		set:           `  is_enabled = false`,
		setAttributes: map[string]string{"is_enabled": "false"},
		setAPI:        map[string]string{"IsEnabled": "false"},
		restore:       `  is_enabled = true`,
		restoreAPI:    map[string]string{"IsEnabled": "true"},
	})
}

func TestAccEventRetentionConfiguration(t *testing.T) {
	parallelExclusive(t, "event_retention_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "event_retention_configuration",
		set:           `  event_retention_days = 120`,
		setAttributes: map[string]string{"event_retention_days": "120"},
		setAPI:        map[string]string{"EventRetentionDays": "120"},
		restore:       `  event_retention_days = 90`,
		restoreAPI:    map[string]string{"EventRetentionDays": "90"},
	})
}

func TestAccArchiveLimitConfiguration(t *testing.T) {
	parallelExclusive(t, "archive_limit_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "archive_limit_configuration",
		set: `
  octopus_server_gigabytes     = 100
  deployment_package_gigabytes = 500`,
		setAttributes: map[string]string{"octopus_server_gigabytes": "100", "deployment_package_gigabytes": "500"},
		setAPI:        map[string]string{"OctopusServerGigabytes": "100", "DeploymentPackageGigabytes": "500"},
		restore: `
  octopus_server_gigabytes     = 1024
  deployment_package_gigabytes = 1048576`,
		restoreAPI: map[string]string{"OctopusServerGigabytes": "1024", "DeploymentPackageGigabytes": "1048576"},
	})
}

func TestAccWebPortalConfiguration(t *testing.T) {
	parallelExclusive(t, "web_portal_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "web_portal_configuration",
		set: `
  security = {
    cors_whitelist                         = "https://dashboard.example.com"
    http_strict_transport_security_enabled = true
    x_options = {
      x_frame_options = "Deny"
    }
  }
  logging = {
    trusted_proxies = ["10.0.0.0/8"]
  }`,
		setAttributes: map[string]string{
			"security.cors_whitelist":                         "https://dashboard.example.com",
			"security.http_strict_transport_security_enabled": "true",
			"security.http_strict_transport_security_max_age": "31556926",
			"security.x_options.x_frame_options":              "Deny",
			"logging.trusted_proxies.0":                       "10.0.0.0/8",
		},
		setAPI: map[string]string{
			"Security.CorsWhitelist":                      "https://dashboard.example.com",
			"Security.HttpStrictTransportSecurityEnabled": "true",
			"Security.XOptions.XFrameOptions":             "Deny",
			"Security.ReferrerPolicy":                     "no-referrer",
			"Logging.TrustedProxies":                      "[10.0.0.0/8]",
		},
		restore: `
  security = {
    cors_whitelist                         = ""
    http_strict_transport_security_enabled = false
    x_options = {
      x_frame_options = "None"
    }
  }
  logging = {
    trusted_proxies = []
  }`,
		restoreAPI: map[string]string{
			"Security.CorsWhitelist":                      "",
			"Security.HttpStrictTransportSecurityEnabled": "false",
			"Security.XOptions.XFrameOptions":             "None",
			"Logging.TrustedProxies":                      "[]",
		},
	})
}

func TestAccMachineConfiguration(t *testing.T) {
	parallelExclusive(t, "machine_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "machine_configuration",
		set:           `  allow_sha1_certificates = false`,
		setAttributes: map[string]string{"allow_sha1_certificates": "false"},
		setAPI:        map[string]string{"AllowSha1Certificates": "false"},
		restore:       `  allow_sha1_certificates = true`,
		restoreAPI:    map[string]string{"AllowSha1Certificates": "true"},
	})
}

func TestAccMcpConfiguration(t *testing.T) {
	parallelExclusive(t, "mcp_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "mcp_configuration",
		set: `
  enable_remote_mcp = false
  enable_local_mcp  = false`,
		setAttributes: map[string]string{"enable_remote_mcp": "false", "enable_local_mcp": "false"},
		setAPI:        map[string]string{"EnableRemoteMcp": "false", "EnableLocalMcp": "false"},
		restore: `
  enable_remote_mcp = true
  enable_local_mcp  = true`,
		restoreAPI: map[string]string{"EnableRemoteMcp": "true", "EnableLocalMcp": "true"},
	})
}

func TestAccRetentionScheduleConfiguration(t *testing.T) {
	parallelExclusive(t, "retention_schedule_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "retention_schedule_configuration",
		set:           `  cron_expression = "0 2 * * *"`,
		setAttributes: map[string]string{"cron_expression": "0 2 * * *"},
		setAPI:        map[string]string{"CronExpression": "0 2 * * *"},
		restore:       `  cron_expression = "0 */4 * * *"`,
		restoreAPI:    map[string]string{"CronExpression": "0 */4 * * *"},
	})
}

func TestAccPerformanceConfiguration(t *testing.T) {
	parallelExclusive(t, "performance_configuration")
	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "performance_configuration",
		set:           `  default_dashboard_render_mode = "VirtualizeRowsAndColumns"`,
		setAttributes: map[string]string{"default_dashboard_render_mode": "VirtualizeRowsAndColumns"},
		setAPI:        map[string]string{"DefaultDashboardRenderMode": "VirtualizeRowsAndColumns"},
		restore:       `  default_dashboard_render_mode = "VirtualizeColumns"`,
		restoreAPI:    map[string]string{"DefaultDashboardRenderMode": "VirtualizeColumns"},
	})
}

func TestAccDeprecationsConfiguration(t *testing.T) {
	parallelExclusive(t, "deprecations_configuration")
	section := configurationSectionByName(t, "deprecations_configuration")
	if octoClient != nil {
		configuration := Config{Client: octoClient}
		configuration.SetFeatureToggles(context.Background())
		if !configuration.FeatureToggleEnabled(section.FeatureToggle) {
			t.Skipf("%s is not enabled on this Octopus Server", section.FeatureToggle)
		}
	}

	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName:  "deprecations_configuration",
		set:           `  script_cs_legacy_mode = false`,
		setAttributes: map[string]string{"script_cs_legacy_mode": "false", "user_onboarding_legacy_mode": "true"},
		setAPI:        map[string]string{"ScriptCSLegacyMode.Enabled": "false", "UserOnboardingLegacyMode.Enabled": "true"},
		restore:       `  script_cs_legacy_mode = true`,
		restoreAPI:    map[string]string{"ScriptCSLegacyMode.Enabled": "true"},
	})
}

// TestAccLicense re-applies the license the server was started with, so it leaves the server unchanged.
func TestAccLicense(t *testing.T) {
	t.Parallel()
	encoded := os.Getenv("OCTOPUS_SERVER_BASE64_LICENSE")
	if encoded == "" {
		encoded = os.Getenv("LICENSE")
	}
	if encoded == "" {
		t.Skip("OCTOPUS_SERVER_BASE64_LICENSE is not set, so there is no license to apply")
	}
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("the license is not valid base64: %s", err)
	}
	license := base64.StdEncoding.EncodeToString(bytes.TrimPrefix(decoded, []byte("\xef\xbb\xbf")))
	body := fmt.Sprintf(`  license_text = base64decode(%q)`, license)

	testAccConfigurationSection(t, configurationSectionAccTest{
		resourceName: "license",
		set:          body,
		setAPI:       map[string]string{"Id": "license"},
		restore:      body,
		restoreAPI:   map[string]string{"Id": "license"},
	})
}
