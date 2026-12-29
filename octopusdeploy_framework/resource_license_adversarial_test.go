package octopusdeploy_framework

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	pluginresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// Adversarial tests of the license settings, measured against a source-built Octopus Server and against a fake
// server that answers the shapes the real one does. The license API takes the license text itself and refuses it
// with "The license text is not a valid XML document" when the text is blank, carries a byte-order mark or is the
// Base64 encoding of the XML - while the Octopus CLI accepts the last two, so the same file works there. The
// provider now refuses those shapes while planning, and the state must hold the serial number Octopus answered for
// the license it holds, not the one an earlier apply read.

const licenseFakeServerAPIKey = "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// TestAccLicenseRejectsInvalidText applies the license the server holds, then refuses the three texts that the API
// answers with a message that does not name the cause, and applies the license again. The invalid steps fail while
// planning, so the server never sees them and the state is untouched; the last step is valid, because the final
// destroy plans the last configuration.
func TestAccLicenseRejectsInvalidText(t *testing.T) {
	if octoClient == nil {
		t.Skip("needs an Octopus instance")
	}
	section := configurationSectionByName(t, "license")
	text, serial := currentLicense(t)
	if strings.TrimSpace(text) == "" {
		t.Skip("the server holds no license")
	}

	valid := func() string {
		return fmt.Sprintf(`
resource "octopusdeploy_license" "test" {
  license_text = base64decode(%q)
}
`, base64.StdEncoding.EncodeToString([]byte(text)))
	}
	invalid := func(value string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_license" "test" {
  license_text = %q
}
`, value)
	}
	bom := "\ufeff" + "<License>fake</License>"
	encoded := base64.StdEncoding.EncodeToString([]byte("<License>fake</License>"))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		// Destroying the resource leaves the license alone.
		CheckDestroy: licenseHolds(t, section, text, serial),
		Steps: []resource.TestStep{
			{
				Config: valid(),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_license.test", "id", "license"),
					resource.TestCheckResourceAttr("octopusdeploy_license.test", "serial_number", serial),
					licenseHolds(t, section, text, serial),
				),
			},
			{
				Config:      invalid(""),
				ExpectError: regexp.MustCompile(`(?s)license_text is blank`),
			},
			{
				Config:      invalid(bom),
				ExpectError: regexp.MustCompile(`(?s)byte-order mark`),
			},
			{
				Config:      invalid(encoded),
				ExpectError: regexp.MustCompile(`(?s)looks like the Base64 encoding`),
			},
			{
				Config: valid(),
				Check:  licenseHolds(t, section, text, serial),
			},
		},
	})
}

// TestAccLicenseRoundTripsTheCurrentLicense applies the license the server already holds, so the server is left as
// it was found, and checks that the state and the data source report what Octopus holds: the text verbatim and the
// serial number Octopus reads from it.
func TestAccLicenseRoundTripsTheCurrentLicense(t *testing.T) {
	if octoClient == nil {
		t.Skip("needs an Octopus instance")
	}
	section := configurationSectionByName(t, "license")
	text, serial := currentLicense(t)
	if strings.TrimSpace(text) == "" {
		t.Skip("the server holds no license")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             licenseHolds(t, section, text, serial),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "octopusdeploy_license" "test" {
  license_text = base64decode(%q)
}

data "octopusdeploy_license" "test" {
  depends_on = [octopusdeploy_license.test]
}
`, base64.StdEncoding.EncodeToString([]byte(text))),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_license.test", "serial_number", serial),
					resource.TestCheckResourceAttr("data.octopusdeploy_license.test", "license_text", text),
					resource.TestCheckResourceAttr("data.octopusdeploy_license.test", "serial_number", serial),
					licenseHolds(t, section, text, serial),
				),
			},
		},
	})
}

// TestAccLicenseStateHoldsTheSerialNumberOctopusAnswered pins the ReadOnly plan behaviour against a fake server
// that answers a different serial number for every write, the way a new license does. serial_number belongs to
// Octopus, so it is planned unknown and the write answers the value Octopus gave; carrying the old state value into
// the plan instead would leave the state holding it until the next refresh.
func TestAccLicenseStateHoldsTheSerialNumberOctopusAnswered(t *testing.T) {
	var mu sync.Mutex
	stored, writes := "", 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/feature-toggles"):
			// Without the list, the provider takes every toggle as enabled
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/licenses/licenses-current"):
			if r.Method == http.MethodPut {
				var body struct {
					LicenseText string `json:"LicenseText"`
				}
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				mu.Lock()
				writes++
				stored = body.LicenseText
				mu.Unlock()
			}
			mu.Lock()
			defer mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Id":           "license",
				"LicenseText":  stored,
				"SerialNumber": fmt.Sprintf("S-%d", writes),
			})
		default:
			// The root and space documents the client reads while it configures itself
			_, _ = w.Write([]byte(`{"Version":"2025.3.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Teams":"/api/teams{/id}","ScopedUserRoles":"/api/scopeduserroles{/id}","Spaces":"/api/spaces{/id}"}}`))
		}
	}))
	defer server.Close()

	license := func(name string) string { return fmt.Sprintf("<License>%s</License>", name) }
	config := func(text string) string {
		return fmt.Sprintf(`
provider "octopusdeploy" {
  address = %q
  api_key = %q
}

resource "octopusdeploy_license" "test" {
  license_text = %q
}
`, server.URL, licenseFakeServerAPIKey, text)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		// Destroying the resource leaves the license alone.
		CheckDestroy: func(*terraform.State) error {
			mu.Lock()
			defer mu.Unlock()
			if stored != license("two") {
				return fmt.Errorf("destroy changed the license the fake server holds")
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: config(license("one")),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_license.test", "serial_number", "S-1"),
					resource.TestCheckResourceAttr("octopusdeploy_license.test", "license_text", license("one")),
				),
			},
			{
				Config: config(license("two")),
				Check: resource.ComposeTestCheckFunc(
					// The fake server answered S-2 for this write; the state must hold it.
					resource.TestCheckResourceAttr("octopusdeploy_license.test", "serial_number", "S-2"),
					resource.TestCheckResourceAttr("octopusdeploy_license.test", "license_text", license("two")),
				),
			},
		},
	})
}

// TestLicenseReadsAnEmptyLicense checks the shape a fresh server answers before any license is applied: an empty
// text and no serial number. Reading it must not be an error, or a plan could never create the license.
func TestLicenseReadsAnEmptyLicense(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/feature-toggles"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/licenses/licenses-current"):
			_, _ = w.Write([]byte(`{"Id":"license","LicenseText":"","SerialNumber":null}`))
		default:
			// The root and space documents the client reads while it configures itself
			_, _ = w.Write([]byte(`{"Version":"2025.3.1","Id":"Spaces-1","Name":"Default","Items":[{"Id":"Spaces-1","Name":"Default","IsDefault":true}],"Links":{"Self":"/api","Teams":"/api/teams{/id}","ScopedUserRoles":"/api/scopeduserroles{/id}","Spaces":"/api/spaces{/id}"}}`))
		}
	}))
	defer server.Close()

	config := &Config{Address: server.URL, ApiKey: licenseFakeServerAPIKey}
	require.Empty(t, config.SetOctopus(context.Background()).Errors())

	section := configurationSectionByName(t, "license")
	r := newConfigurationSectionResource(section)()
	ctx := context.Background()

	configurable, ok := r.(pluginresource.ResourceWithConfigure)
	require.True(t, ok)
	var configured pluginresource.ConfigureResponse
	configurable.Configure(ctx, pluginresource.ConfigureRequest{ProviderData: config}, &configured)
	require.Empty(t, configured.Diagnostics.Errors())

	var schemaResponse pluginresource.SchemaResponse
	r.Schema(ctx, pluginresource.SchemaRequest{}, &schemaResponse)
	objectType := schemaResponse.Schema.Type().TerraformType(ctx).(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, attributeType := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(attributeType, nil)
	}
	state := tfsdk.State{Schema: schemaResponse.Schema, Raw: tftypes.NewValue(objectType, values)}

	readResponse := &pluginresource.ReadResponse{State: tfsdk.State{Schema: schemaResponse.Schema, Raw: state.Raw.Copy()}}
	r.Read(ctx, pluginresource.ReadRequest{State: state}, readResponse)
	require.Empty(t, readResponse.Diagnostics.Errors())
	require.False(t, readResponse.State.Raw.IsNull())

	attributes, err := configurationAttributes(readResponse.State.Raw)
	require.NoError(t, err)
	text := attributes["license_text"]
	require.True(t, text.IsKnown() && !text.IsNull())
	var held string
	require.NoError(t, text.As(&held))
	require.Equal(t, "", held)
	require.True(t, attributes["serial_number"].IsNull())
}

// currentLicense answers the license the server holds, by text and by serial number.
func currentLicense(t *testing.T) (text string, serial string) {
	t.Helper()
	server, err := readConfigurationSection(octoClient, configurationSectionByName(t, "license"))
	require.NoError(t, err)
	text, _ = server["LicenseText"].(string)
	serial, _ = server["SerialNumber"].(string)
	return text, serial
}

// licenseHolds checks that Octopus still holds the license, by text and by serial number. It serves as the Check of
// a step and as the CheckDestroy of the tests above, whose destroy leaves the settings alone.
func licenseHolds(t *testing.T, section schemas.ConfigurationSection, text, serial string) resource.TestCheckFunc {
	t.Helper()
	return func(*terraform.State) error {
		server, err := readConfigurationSection(octoClient, section)
		if err != nil {
			return err
		}
		if held, _ := server["LicenseText"].(string); held != text {
			return fmt.Errorf("Octopus holds a different license text")
		}
		if held, _ := server["SerialNumber"].(string); held != serial {
			return fmt.Errorf("Octopus holds the serial number %q, want %q", held, serial)
		}
		return nil
	}
}
