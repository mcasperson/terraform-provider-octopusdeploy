package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const (
	testAccSmtpConfigurationPassword    = "S3cret Password"
	testAccSmtpConfigurationPassword2   = "Another S3cret Password"
	testAccSmtpConfigurationGoogleSA    = "octopus@example-project.iam.gserviceaccount.com"
	testAccSmtpConfigurationAzureClient = "11111111-1111-1111-1111-111111111111"
	testAccSmtpConfigurationAzureTenant = "22222222-2222-2222-2222-222222222222"
)

// The instance holds one SMTP configuration, so these tests write it, change it
// and let the harness empty it again at the end of each test.
func TestAccSmtpConfigurationUsernamePassword(t *testing.T) {
	parallelExclusive(t, "smtp_configuration")
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := "octopusdeploy_smtp_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSmtpConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccSmtpConfigurationUsernamePasswordConfig(host, "octopus@example.com", 587, true, 12000, "octopus", testAccSmtpConfigurationPassword),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSmtpConfigurationHost(resourceName, host),
					resource.TestCheckResourceAttr(resourceName, "smtp_host", host),
					resource.TestCheckResourceAttr(resourceName, "smtp_port", "587"),
					resource.TestCheckResourceAttr(resourceName, "send_email_from", "octopus@example.com"),
					resource.TestCheckResourceAttr(resourceName, "enable_ssl", "true"),
					resource.TestCheckResourceAttr(resourceName, "timeout", "12000"),
					resource.TestCheckResourceAttr(resourceName, "credentials.credential_type", "UsernamePassword"),
					resource.TestCheckResourceAttr(resourceName, "credentials.username", "octopus"),
					resource.TestCheckResourceAttr(resourceName, "credentials.password", testAccSmtpConfigurationPassword),
					// Octopus reports the singleton by a fixed ID rather than
					// one it allocates.
					resource.TestCheckResourceAttr(resourceName, "id", "smtp"),
				),
			},
			// The imported state carries everything Octopus reports, which is
			// everything but the password.
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           "smtp",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"credentials.password"},
			},
		},
	})
}

// Octopus replaces the whole configuration with every write, so changing any
// attribute rewrites all of them, and the password that Octopus never reports is
// re-applied from the state.
func TestAccSmtpConfigurationUpdate(t *testing.T) {
	parallelExclusive(t, "smtp_configuration")
	firstHost := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	secondHost := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := "octopusdeploy_smtp_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSmtpConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccSmtpConfigurationUsernamePasswordConfig(firstHost, "first@example.com", 25, false, 5000, "first", testAccSmtpConfigurationPassword),
			},
			{
				Config: testAccSmtpConfigurationUsernamePasswordConfig(secondHost, "second@example.com", 465, true, 30000, "second", testAccSmtpConfigurationPassword2),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSmtpConfigurationHost(resourceName, secondHost),
					resource.TestCheckResourceAttr(resourceName, "smtp_host", secondHost),
					resource.TestCheckResourceAttr(resourceName, "smtp_port", "465"),
					resource.TestCheckResourceAttr(resourceName, "send_email_from", "second@example.com"),
					resource.TestCheckResourceAttr(resourceName, "enable_ssl", "true"),
					resource.TestCheckResourceAttr(resourceName, "timeout", "30000"),
					resource.TestCheckResourceAttr(resourceName, "credentials.username", "second"),
					resource.TestCheckResourceAttr(resourceName, "credentials.password", testAccSmtpConfigurationPassword2),
				),
			},
			// A configuration that no longer names a timeout is written without
			// one, which is how Octopus is told to use its library default.
			{
				Config: testAccSmtpConfigurationWithoutTimeoutConfig(secondHost, "second@example.com", 465, true, "second", testAccSmtpConfigurationPassword2),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSmtpConfigurationTimeout(secondHost, nil),
					resource.TestCheckNoResourceAttr(resourceName, "timeout"),
				),
			},
		},
	})
}

// A Google credential needs both of its attributes, because Octopus discards one
// that names neither, and an Azure credential needs its audience, application and
// tenant.
func TestAccSmtpConfigurationOAuthCredentials(t *testing.T) {
	parallelExclusive(t, "smtp_configuration")
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := "octopusdeploy_smtp_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSmtpConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccSmtpConfigurationGoogleConfig(host),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSmtpConfigurationCredentialType(host, schemas.SmtpCredentialTypeGoogleOAuth),
					resource.TestCheckResourceAttr(resourceName, "credentials.credential_type", schemas.SmtpCredentialTypeGoogleOAuth),
					resource.TestCheckResourceAttr(resourceName, "credentials.google_audience", "https://mail.google.com/"),
					resource.TestCheckResourceAttr(resourceName, "credentials.google_service_account", testAccSmtpConfigurationGoogleSA),
					resource.TestCheckNoResourceAttr(resourceName, "credentials.username"),
					resource.TestCheckNoResourceAttr(resourceName, "credentials.password"),
				),
			},
			{
				Config: testAccSmtpConfigurationAzureConfig(host),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSmtpConfigurationCredentialType(host, schemas.SmtpCredentialTypeAzureOAuth),
					resource.TestCheckResourceAttr(resourceName, "credentials.credential_type", schemas.SmtpCredentialTypeAzureOAuth),
					resource.TestCheckResourceAttr(resourceName, "credentials.azure_audience", "https://outlook.office365.com/"),
					resource.TestCheckResourceAttr(resourceName, "credentials.azure_client_id", testAccSmtpConfigurationAzureClient),
					resource.TestCheckResourceAttr(resourceName, "credentials.azure_tenant_id", testAccSmtpConfigurationAzureTenant),
					// Octopus reports the scopes of a configuration that names
					// none as null, which is its request for a default scope.
					resource.TestCheckNoResourceAttr(resourceName, "credentials.azure_scopes"),
				),
			},
		},
	})
}

// A configuration without credentials is one Octopus connects to anonymously, and
// going from credentials to none clears the credentials Octopus holds.
func TestAccSmtpConfigurationWithoutCredentials(t *testing.T) {
	parallelExclusive(t, "smtp_configuration")
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"
	resourceName := "octopusdeploy_smtp_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckSmtpConfigurationCleared,
		Steps: []resource.TestStep{
			{
				Config: testAccSmtpConfigurationUsernamePasswordConfig(host, "relay@example.com", 25, false, 1000, "relay", testAccSmtpConfigurationPassword),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSmtpConfigurationCredentialType(host, schemas.SmtpCredentialTypeUsernamePassword),
				),
			},
			{
				Config: testAccSmtpConfigurationWithoutCredentialsConfig(host),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckSmtpConfigurationCredentialType(host, ""),
					resource.TestCheckNoResourceAttr(resourceName, "credentials"),
					resource.TestCheckNoResourceAttr(resourceName, "timeout"),
				),
			},
		},
	})
}

func TestAccSmtpConfigurationValidatesAttributes(t *testing.T) {
	parallelExclusive(t, "smtp_configuration")
	host := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha) + ".example.com"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Octopus reads a host of nothing but whitespace as no host, which
			// would silently empty the configuration instead of saving it.
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig("   ", "octopus@example.com", 587, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)bare\s+host`),
			},
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig(host, "   ", 587, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)no\s+whitespace\s+or\s+control\s+characters`),
			},
			// Octopus addresses port 0 in no request and refuses any port above
			// the last one a connection can name.
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig(host, "octopus@example.com", 0, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)attribute\s+smtp_port\s+value\s+must\s+be\s+between`),
			},
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig(host, "octopus@example.com", 65536, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)attribute\s+smtp_port\s+value\s+must\s+be\s+between`),
			},
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig(host, "octopus@example.com", 587, true, -1, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)attribute\s+timeout\s+value\s+must\s+be\s+between`),
			},
			// The converter behind the credentials of a configuration maps only
			// these three names onto a credential type.
			{
				Config:      testAccSmtpConfigurationCredentialTypeConfig(host, "Kerberos"),
				ExpectError: regexp.MustCompile(`(?i)credential_type\s+value\s+must\s+be\s+one\s+of`),
			},
			// Octopus discards a Google credential naming only a workspace, so
			// the provider refuses one before sending it.
			{
				Config:      testAccSmtpConfigurationIncompleteGoogleConfig(host),
				ExpectError: regexp.MustCompile(`(?i)incomplete\s+GoogleOAuth\s+credentials`),
			},
			{
				Config:      testAccSmtpConfigurationIncompleteAzureConfig(host),
				ExpectError: regexp.MustCompile(`(?i)incomplete\s+AzureOAuth\s+credentials`),
			},
			// A timeout above the C# int Octopus stores fails only at apply.
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig(host, "octopus@example.com", 587, true, 2147483648, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)attribute\s+timeout\s+value\s+must\s+be\s+between`),
			},
			// Whitespace-only required OAuth fields are blank to Octopus: it
			// discards a Google credential and refuses an Azure one.
			{
				Config:      testAccSmtpConfigurationGoogleWhitespaceConfig(host),
				ExpectError: regexp.MustCompile(`(?i)incomplete\s+GoogleOAuth\s+credentials`),
			},
			{
				Config:      testAccSmtpConfigurationAzureWhitespaceConfig(host),
				ExpectError: regexp.MustCompile(`(?i)incomplete\s+AzureOAuth\s+credentials`),
			},
			// Octopus stores a padded host or userinfo host verbatim, and a
			// CRLF sender verbatim (mail-header injection).
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig("  "+host+"  ", "octopus@example.com", 587, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)bare\s+host`),
			},
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig("user:secret@"+host, "octopus@example.com", 587, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)bare\s+host`),
			},
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig(host, "octopus@example.com\\r\\nBcc: evil@example.com", 587, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)no\s+whitespace\s+or\s+control\s+characters`),
			},
			{
				Config:      testAccSmtpConfigurationUsernamePasswordConfig(host, "not-an-email", 587, true, 1000, "octopus", testAccSmtpConfigurationPassword),
				ExpectError: regexp.MustCompile(`(?i)local\s+part\s+and\s+a\s+domain`),
			},
			// A username and password credential naming neither is refused
			// by Octopus on create.
			{
				Config:      testAccSmtpConfigurationUsernamePasswordEmptyConfig(host),
				ExpectError: regexp.MustCompile(`(?i)username\s+and\s+password\s+credentials\s+need\s+a\s+user\s+or\s+a\s+password`),
			},
		},
	})
}

func TestSmtpConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/smtpconfiguration", smtpConfigurationPath())
}

func TestSmtpConfigurationRequest(t *testing.T) {
	model := &schemas.SmtpConfigurationResourceModel{
		SMTPHost:      types.StringValue("smtp.example.com"),
		SMTPPort:      types.Int64Value(587),
		SendEmailFrom: types.StringValue("octopus@example.com"),
		EnableSsl:     types.BoolValue(true),
		Timeout:       types.Int64Value(12000),
		Credentials: &schemas.SmtpCredentialsResourceModel{
			CredentialType: types.StringValue(schemas.SmtpCredentialTypeUsernamePassword),
			Username:       types.StringValue("octopus"),
			Password:       types.StringValue("a password"),
		},
	}

	request := smtpConfigurationRequest(model)

	require.Equal(t, "smtp.example.com", *request.SMTPHost)
	require.Equal(t, 587, request.SMTPPort)
	require.Equal(t, "octopus@example.com", *request.SendEmailFrom)
	require.True(t, request.EnableSsl)
	require.Equal(t, 12000, *request.Timeout)

	require.NotNil(t, request.Details)
	require.Equal(t, schemas.SmtpCredentialTypeUsernamePassword, request.Details.CredentialType)
	require.Equal(t, "octopus", *request.Details.SmtpLogin)
	require.NotNil(t, request.Details.SmtpPassword)
	require.True(t, request.Details.SmtpPassword.HasValue)
	require.Equal(t, "a password", *request.Details.SmtpPassword.NewValue)

	// A timeout that is not configured is sent as no timeout, which is how
	// Octopus is told to fall back to its library default.
	model.Timeout = types.Int64Null()
	require.Nil(t, smtpConfigurationRequest(model).Timeout)

	// No credentials at all is what clears them, so nothing is sent for them.
	model.Credentials = nil
	require.Nil(t, smtpConfigurationRequest(model).Details)

	// An OAuth credential carries no user and no password, because the password
	// property belongs to the username and password credential alone.
	model.Credentials = &schemas.SmtpCredentialsResourceModel{
		CredentialType: types.StringValue(schemas.SmtpCredentialTypeGoogleOAuth),
		GoogleAudience: types.StringValue("https://mail.google.com/"),
	}
	request = smtpConfigurationRequest(model)
	require.Nil(t, request.Details.SmtpLogin)
	require.Nil(t, request.Details.SmtpPassword)
	require.Equal(t, "https://mail.google.com/", *request.Details.GoogleAudience)

	// Cross-type fields are not sent: Octopus drops them, so sending them
	// would leave the state disagreeing with the configuration.
	model.Credentials = &schemas.SmtpCredentialsResourceModel{
		CredentialType: types.StringValue(schemas.SmtpCredentialTypeUsernamePassword),
		Username:       types.StringValue("octopus"),
		Password:       types.StringValue("a password"),
		GoogleAudience: types.StringValue("https://mail.google.com/"),
		AzureClientID:  types.StringValue("client"),
	}
	request = smtpConfigurationRequest(model)
	require.Nil(t, request.Details.GoogleAudience)
	require.Nil(t, request.Details.AzureClientID)

	// A username and password credential with no password leaves the password
	// Octopus holds alone, because Octopus refuses to clear it.
	model.Credentials = &schemas.SmtpCredentialsResourceModel{
		CredentialType: types.StringValue(schemas.SmtpCredentialTypeUsernamePassword),
		Username:       types.StringValue("octopus"),
		Password:       types.StringNull(),
	}
	require.Nil(t, smtpConfigurationRequest(model).Details.SmtpPassword)
}

func TestFlattenSmtpConfiguration(t *testing.T) {
	host := "smtp.example.com"
	from := "octopus@example.com"
	login := "octopus"
	configuration := &smtpConfiguration{
		ID:            "smtp",
		SMTPHost:      &host,
		SMTPPort:      587,
		SendEmailFrom: &from,
		EnableSsl:     true,
		Timeout:       nil,
		Details: &smtpCredentialDetails{
			CredentialType: schemas.SmtpCredentialTypeUsernamePassword,
			SmtpLogin:      &login,
			SmtpPassword:   &smtpSensitiveValue{HasValue: true},
		},
	}

	model := &schemas.SmtpConfigurationResourceModel{
		Credentials: &schemas.SmtpCredentialsResourceModel{
			Password: types.StringValue("a password"),
		},
	}
	flattenSmtpConfiguration(configuration, model)

	require.Equal(t, "smtp", model.ID.ValueString())
	require.Equal(t, host, model.SMTPHost.ValueString())
	require.Equal(t, int64(587), model.SMTPPort.ValueInt64())
	require.Equal(t, from, model.SendEmailFrom.ValueString())
	require.True(t, model.EnableSsl.ValueBool())
	require.True(t, model.Timeout.IsNull())

	require.NotNil(t, model.Credentials)
	require.Equal(t, schemas.SmtpCredentialTypeUsernamePassword, model.Credentials.CredentialType.ValueString())
	require.Equal(t, login, model.Credentials.Username.ValueString())
	// The password Octopus never reports is the one the state already held.
	require.Equal(t, "a password", model.Credentials.Password.ValueString())

	// A credential type change drops the password: the previous one belongs
	// to the username and password credential alone.
	flattenSmtpConfiguration(&smtpConfiguration{
		ID: "smtp", SMTPHost: &host, SMTPPort: 587, SendEmailFrom: &from, EnableSsl: true,
		Details: &smtpCredentialDetails{CredentialType: schemas.SmtpCredentialTypeGoogleOAuth},
	}, model)
	require.True(t, model.Credentials.Password.IsNull())

	// A configuration with no mail server reports no host, no sender and no
	// credentials.
	flattenSmtpConfiguration(&smtpConfiguration{ID: "smtp"}, model)
	require.True(t, model.SMTPHost.IsNull())
	require.True(t, model.SendEmailFrom.IsNull())
	require.Nil(t, model.Credentials)
}

func TestSmtpConfigurationPasswordIsBlank(t *testing.T) {
	require.True(t, passwordIsBlank(types.StringNull()))
	require.True(t, passwordIsBlank(types.StringUnknown()))
	require.True(t, passwordIsBlank(types.StringValue("")))
	require.False(t, passwordIsBlank(types.StringValue("a password")))
}

func testAccCheckSmtpConfigurationHost(resourceName string, host string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getSmtpConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving SMTP configuration: %s", err)
		}

		if configuration.SMTPHost == nil || *configuration.SMTPHost != host {
			return fmt.Errorf("the SMTP configuration should name %s, but names %v", host, configuration.SMTPHost)
		}

		return nil
	}
}

func testAccCheckSmtpConfigurationTimeout(host string, timeout *int) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getSmtpConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving SMTP configuration: %s", err)
		}

		if configuration.SMTPHost == nil || *configuration.SMTPHost != host {
			return fmt.Errorf("the SMTP configuration should name %s, but names %v", host, configuration.SMTPHost)
		}

		if timeout == nil {
			if configuration.Timeout != nil {
				return fmt.Errorf("the SMTP configuration should name no timeout, but names %d", *configuration.Timeout)
			}
			return nil
		}

		if configuration.Timeout == nil || *configuration.Timeout != *timeout {
			return fmt.Errorf("the SMTP configuration should name the timeout %d, but names %v", *timeout, configuration.Timeout)
		}

		return nil
	}
}

// The credentials Octopus stores are the ones its answer carries, so a
// credential_type of the empty string is the way of naming the absence of any.
func testAccCheckSmtpConfigurationCredentialType(host string, credentialType string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getSmtpConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving SMTP configuration: %s", err)
		}

		if configuration.SMTPHost == nil || *configuration.SMTPHost != host {
			return fmt.Errorf("the SMTP configuration should name %s, but names %v", host, configuration.SMTPHost)
		}

		if credentialType == "" {
			if configuration.Details != nil {
				return fmt.Errorf("the SMTP configuration should name no credentials, but names %s", configuration.Details.CredentialType)
			}
			return nil
		}

		if configuration.Details == nil {
			return fmt.Errorf("the SMTP configuration should name %s credentials, but names none", credentialType)
		}

		if configuration.Details.CredentialType != credentialType {
			return fmt.Errorf("the SMTP configuration should name %s credentials, but names %s", credentialType, configuration.Details.CredentialType)
		}

		return nil
	}
}

// Destroying the resource empties the configuration rather than removing the
// document Octopus keeps for it, so an empty configuration is what an instance
// without this resource looks like.
func testAccCheckSmtpConfigurationCleared(s *terraform.State) error {
	configuration, err := getSmtpConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving SMTP configuration: %s", err)
	}

	if configuration.SMTPHost != nil && *configuration.SMTPHost != "" {
		return fmt.Errorf("the SMTP configuration should have been cleared, but still names %s", *configuration.SMTPHost)
	}

	if configuration.Details != nil {
		return fmt.Errorf("the SMTP configuration should have been cleared, but still names %s credentials", configuration.Details.CredentialType)
	}

	return nil
}

func testAccSmtpConfigurationUsernamePasswordConfig(host string, emailFrom string, port int, enableSsl bool, timeout int, username string, password string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = %[2]d
  send_email_from = "%[3]s"
  enable_ssl      = %[4]t
  timeout         = %[5]d

  credentials = {
    credential_type = "UsernamePassword"
    username        = "%[6]s"
    password        = "%[7]s"
  }
}
`, host, port, emailFrom, enableSsl, timeout, username, password)
}

func testAccSmtpConfigurationWithoutTimeoutConfig(host string, emailFrom string, port int, enableSsl bool, username string, password string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = %[2]d
  send_email_from = "%[3]s"
  enable_ssl      = %[4]t

  credentials = {
    credential_type = "UsernamePassword"
    username        = "%[5]s"
    password        = "%[6]s"
  }
}
`, host, port, emailFrom, enableSsl, username, password)
}

func testAccSmtpConfigurationWithoutCredentialsConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 25
  send_email_from = "relay@example.com"
  enable_ssl      = false
}
`, host)
}

func testAccSmtpConfigurationCredentialTypeConfig(host string, credentialType string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 587
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type = "%[2]s"
  }
}
`, host, credentialType)
}

func testAccSmtpConfigurationGoogleConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 465
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type        = "GoogleOAuth"
    google_audience        = "https://mail.google.com/"
    google_service_account = "%[2]s"
  }
}
`, host, testAccSmtpConfigurationGoogleSA)
}

func testAccSmtpConfigurationIncompleteGoogleConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 465
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type = "GoogleOAuth"
    google_audience = "https://mail.google.com/"
  }
}
`, host)
}

func testAccSmtpConfigurationAzureConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 587
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type = "AzureOAuth"
    azure_audience  = "https://outlook.office365.com/"
    azure_client_id = "%[2]s"
    azure_tenant_id = "%[3]s"
  }
}
`, host, testAccSmtpConfigurationAzureClient, testAccSmtpConfigurationAzureTenant)
}

func testAccSmtpConfigurationGoogleWhitespaceConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 465
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type        = "GoogleOAuth"
    google_audience        = "   "
    google_service_account = "%[2]s"
  }
}
`, host, testAccSmtpConfigurationGoogleSA)
}

func testAccSmtpConfigurationAzureWhitespaceConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 587
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type = "AzureOAuth"
    azure_audience  = "   "
    azure_client_id = "%[2]s"
    azure_tenant_id = "%[3]s"
  }
}
`, host, testAccSmtpConfigurationAzureClient, testAccSmtpConfigurationAzureTenant)
}

func testAccSmtpConfigurationUsernamePasswordEmptyConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 587
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type = "UsernamePassword"
  }
}
`, host)
}

func testAccSmtpConfigurationIncompleteAzureConfig(host string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_smtp_configuration" "acceptance" {
  smtp_host       = "%[1]s"
  smtp_port       = 587
  send_email_from = "octopus@example.com"
  enable_ssl      = true

  credentials = {
    credential_type = "AzureOAuth"
    azure_client_id = "%[2]s"
  }
}
`, host, testAccSmtpConfigurationAzureClient)
}
