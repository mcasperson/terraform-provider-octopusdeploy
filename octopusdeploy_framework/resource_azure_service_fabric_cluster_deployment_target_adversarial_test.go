package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	serviceFabricTargetAddress = "octopusdeploy_azure_service_fabric_cluster_deployment_target.test"
	serviceFabricThumbprint    = "9F2B0C1D4E5F6A7B8C9D0E1F2A3B4C5D6E7F8A9B"
	serviceFabricSecure        = `security_mode = "SecureClientCertificate"
  server_certificate_thumbprint = "` + serviceFabricThumbprint + `"
  client_certificate_variable = octopusdeploy_certificate.test.id`
	serviceFabricAzureAD = `security_mode = "SecureAzureAD"
  server_certificate_thumbprint = "` + serviceFabricThumbprint + `"
  aad_credential_type = "UserCredential"
  aad_user_credential_username = "deploy@example.com"`
	serviceFabricPassword = `aad_user_credential_password = "not-a-real-password"`
)

type serviceFabricFixture struct {
	name        string
	certificate string
	id          string
}

func newServiceFabricFixture(t *testing.T) *serviceFabricFixture {
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	return &serviceFabricFixture{name: name, certificate: generateTestCertificateData(t, name)}
}

// config describes a target next to an environment, a certificate and a worker pool. The attributes are HCL.
func (f *serviceFabricFixture) config(attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{"name": fmt.Sprintf("%q", f.name), "connection_endpoint": `"c:19000"`, "roles": `["web"]`} {
		if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
			text += fmt.Sprintf("\n  %s = %s", name, value)
		}
	}
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_static_worker_pool" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_certificate" "test" {
  name             = "%[1]s"
  certificate_data = "%[2]s"
}
resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "test" {
  environments = [octopusdeploy_environment.test.id]
  depends_on   = [octopusdeploy_certificate.test, octopusdeploy_static_worker_pool.test]
  %[3]s
}
`, f.name, f.certificate, text)
}

func (f *serviceFabricFixture) test(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccAzureServiceFabricClusterDeploymentTargetCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func (f *serviceFabricFixture) saveID() resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(serviceFabricTargetAddress, "id", func(value string) error {
		f.id = value
		return nil
	})
}

// change edits the endpoint in Octopus.
func (f *serviceFabricFixture) change(t *testing.T, values map[string]any) {
	octopusDocument(t, "machines/"+f.id, func(document map[string]any) {
		for name, value := range values {
			document["Endpoint"].(map[string]any)[name] = value
		}
	})
}

// holds compares the endpoint in Octopus. An empty text also stands for null.
func (f *serviceFabricFixture) holds(t *testing.T, values map[string]string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		endpoint := octopusDocument(t, "machines/"+f.id, nil)["Endpoint"].(map[string]any)
		for name, expected := range values {
			held, _ := endpoint[name].(string)
			if held != expected {
				return fmt.Errorf("Octopus holds %s %q instead of %q", name, held, expected)
			}
		}
		return nil
	}
}

func serviceFabricAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(serviceFabricTargetAddress, action)}, checks...)}
}

// A write replaces the whole target. It used the plan for what the configuration does not name, so a target that was
// secured after the plan was connected to without security again, and it always removed the worker pool.
func TestAccServiceFabricTargetUpdateKeepsWhatItDoesNotName(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	var certificateID, workerPoolID string
	f.test(t,
		resource.TestStep{
			Config: f.config(),
			Check: resource.ComposeTestCheckFunc(f.saveID(), func(s *terraform.State) error {
				certificateID = s.RootModule().Resources["octopusdeploy_certificate.test"].Primary.ID
				workerPoolID = s.RootModule().Resources["octopusdeploy_static_worker_pool.test"].Primary.ID
				return nil
			}),
		},
		resource.TestStep{
			Config: f.config(`roles = ["web", "api"]`),
			ConfigPlanChecks: serviceFabricAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				f.change(t, map[string]any{
					"SecurityMode":         "SecureClientCertificate",
					"ServerCertThumbprint": serviceFabricThumbprint,
					"ClientCertVariable":   certificateID,
					"DefaultWorkerPoolId":  workerPoolID,
				})
				return nil
			})),
			Check: func(s *terraform.State) error {
				return f.holds(t, map[string]string{
					"SecurityMode":         "SecureClientCertificate",
					"ServerCertThumbprint": serviceFabricThumbprint,
					"ClientCertVariable":   certificateID,
					"DefaultWorkerPoolId":  workerPoolID,
				})(s)
			},
		},
	)
}

// The certificate of the previous mode stayed behind, and stops every deployment once it is deleted. Removing the
// client secret, which Octopus stores as plain text, or setting any value to "" changed nothing.
func TestAccServiceFabricTargetClearsWhatIsRemoved(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	f.test(t,
		resource.TestStep{
			Config: f.config(serviceFabricSecure, `certificate_store_name = "Special"`, `aad_client_credential_secret = "plain"`),
			Check:  f.saveID(),
		},
		resource.TestStep{
			Config:           f.config(serviceFabricSecure, `certificate_store_name = ""`),
			ConfigPlanChecks: serviceFabricAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(
				f.holds(t, map[string]string{"SecurityMode": "SecureClientCertificate", "CertificateStoreName": "", "AadClientCredentialSecret": ""}),
				resource.TestCheckResourceAttr(serviceFabricTargetAddress, "aad_client_credential_secret", "")),
		},
		resource.TestStep{
			Config: f.config(`security_mode = "Unsecure"`),
			Check: resource.ComposeTestCheckFunc(
				f.holds(t, map[string]string{"SecurityMode": "Unsecure", "ServerCertThumbprint": "", "ClientCertVariable": ""}),
				resource.TestCheckResourceAttr(serviceFabricTargetAddress, "client_certificate_variable", "")),
		},
	)
}

func TestAccServiceFabricTargetWorkerPool(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	f.test(t,
		resource.TestStep{
			Config: f.config(`default_worker_pool_id = lower(octopusdeploy_static_worker_pool.test.id)`),
			Check: resource.ComposeTestCheckFunc(f.saveID(), func(s *terraform.State) error {
				return f.holds(t, map[string]string{"DefaultWorkerPoolId": s.RootModule().Resources["octopusdeploy_static_worker_pool.test"].Primary.ID})(s)
			}),
		},
		resource.TestStep{
			Config:           f.config(`default_worker_pool_id = ""`),
			ConfigPlanChecks: serviceFabricAction(plancheck.ResourceActionUpdate),
			Check:            f.holds(t, map[string]string{"DefaultWorkerPoolId": ""}),
		},
	)
}

// Removing the mode does not switch off the security, and neither does an empty one.
func TestAccServiceFabricTargetKeepsItsMode(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	secure := f.holds(t, map[string]string{"SecurityMode": "SecureClientCertificate", "ServerCertThumbprint": serviceFabricThumbprint})
	f.test(t,
		resource.TestStep{Config: f.config(serviceFabricSecure), Check: f.saveID()},
		resource.TestStep{Config: f.config(`security_mode = ""`, `roles = ["api"]`), Check: secure},
		resource.TestStep{Config: f.config(`roles = ["db"]`), Check: secure},
	)
}

// Octopus sorts the lists, ignores case and trims texts. Every step fails when the next plan is not empty.
func TestAccServiceFabricTargetReachesAnEmptyPlan(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	f.test(t,
		resource.TestStep{
			Config: f.config(
				fmt.Sprintf(`name = "  %s "`, f.name), `connection_endpoint = " c:19000 "`, `roles = ["zeta", " Beta ", "alpha", "ZETA"]`,
				`security_mode = " secureclientcertificate "`, `aad_credential_type = "clientcredential"`,
				`server_certificate_thumbprint = " `+serviceFabricThumbprint+` "`,
				`client_certificate_variable = lower(octopusdeploy_certificate.test.id)`,
				`space_id = lower(octopusdeploy_environment.test.space_id)`),
			Check: resource.ComposeTestCheckFunc(f.saveID(), func(s *terraform.State) error {
				// A step does not find the certificate by an ID in another case.
				return f.holds(t, map[string]string{
					"SecurityMode":       "SecureClientCertificate",
					"ClientCertVariable": s.RootModule().Resources["octopusdeploy_certificate.test"].Primary.ID,
				})(s)
			}),
		},
	)
}

func TestAccServiceFabricTargetRefusesWhilePlanning(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	refused := func(message string, attributes ...string) resource.TestStep {
		return resource.TestStep{Config: f.config(attributes...), PlanOnly: true, ExpectError: regexp.MustCompile(message)}
	}
	f.test(t,
		// Octopus stores any number, and a step then connects without security.
		refused("must be one of", `security_mode = "7"`),
		refused("must be one of", `security_mode = "SecureAzureAD, SecureClientCertificate"`),
		refused(`server_certificate_thumbprint\s+is\s+required`, `security_mode = "SecureClientCertificate"`),
		refused(`client_certificate_variable\s+is\s+required`, `security_mode = "SecureClientCertificate"`, `server_certificate_thumbprint = "`+serviceFabricThumbprint+`"`),
		refused(`aad_user_credential_password\s+is\s+required`, serviceFabricAzureAD),
		refused(`aad_user_credential_password\s+is\s+required`, serviceFabricAzureAD, `aad_user_credential_password = " "`),
		refused(`must\s+be\s+UserCredential`, strings.Replace(serviceFabricAzureAD, `"UserCredential"`, `"ClientCredential"`, 1), serviceFabricPassword),
		refused("looks like a date", `connection_endpoint = "2024-01-01T00:00:00Z"`),
		refused("must not be blank", `connection_endpoint = " "`),
		resource.TestStep{Config: f.config()},
	)
}

// A mode that is only known during the apply decides which credentials stay, so the plan must not promise them.
func TestAccServiceFabricTargetWithAModeKnownDuringTheApply(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	mode := func(value string) string {
		return fmt.Sprintf("\nresource \"terraform_data\" \"mode\" {\n  input = %q\n}\n", value)
	}
	attribute := `security_mode = terraform_data.mode.output`
	secure := strings.Replace(serviceFabricSecure, `security_mode = "SecureClientCertificate"`, attribute, 1)
	f.test(t,
		resource.TestStep{Config: f.config(secure) + mode("SecureClientCertificate"), Check: f.saveID()},
		resource.TestStep{
			Config: f.config(attribute) + mode("Unsecure"),
			Check:  f.holds(t, map[string]string{"SecurityMode": "Unsecure", "ServerCertThumbprint": "", "ClientCertVariable": ""}),
		},
	)
}

// The client library cannot read a mode that is a number, which blocked every plan and the destroy.
func TestAccServiceFabricTargetWithANumberAsMode(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	f.test(t,
		resource.TestStep{Config: f.config(serviceFabricSecure), Check: f.saveID()},
		resource.TestStep{
			PreConfig:        func() { f.change(t, map[string]any{"SecurityMode": 7}) },
			Config:           f.config(serviceFabricSecure),
			ConfigPlanChecks: serviceFabricAction(plancheck.ResourceActionUpdate),
			Check:            f.holds(t, map[string]string{"SecurityMode": "SecureClientCertificate"}),
		},
	)
}

func TestAccServiceFabricTargetPlansAPasswordThatOctopusLost(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	f.test(t,
		resource.TestStep{Config: f.config(`security_mode = "Unsecure"`, serviceFabricPassword), Check: f.saveID()},
		resource.TestStep{
			PreConfig: func() {
				f.change(t, map[string]any{"AadUserCredentialPassword": map[string]any{"HasValue": false}})
			},
			Config:           f.config(`security_mode = "Unsecure"`, serviceFabricPassword),
			ConfigPlanChecks: serviceFabricAction(plancheck.ResourceActionUpdate),
			Check: func(*terraform.State) error {
				endpoint := octopusDocument(t, "machines/"+f.id, nil)["Endpoint"].(map[string]any)
				if password, _ := endpoint["AadUserCredentialPassword"].(map[string]any); password["HasValue"] != true {
					return fmt.Errorf("Octopus holds the password %v", password)
				}
				return nil
			},
		},
	)
}

// An import does not know the password. Every update failed, although Octopus can keep it. It must not follow the
// target to another cluster, because the cluster decides where Octopus signs in.
func TestAccServiceFabricTargetKeepsAnUnknownPassword(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	var environmentID string
	fixtures := strings.Split(f.config(), `resource "octopusdeploy_azure`)[0]
	f.test(t,
		resource.TestStep{
			Config: fixtures,
			Check: func(s *terraform.State) error {
				environmentID = s.RootModule().Resources["octopusdeploy_environment.test"].Primary.ID
				password := map[string]any{"HasValue": true, "NewValue": "not-a-real-password"}
				endpoint := machines.NewAzureServiceFabricEndpoint()
				endpoint.ConnectionEndpoint = "c:19000"
				target, err := machines.Add(octoClient, machines.NewDeploymentTarget(f.name, endpoint, []string{environmentID}, []string{"web"}))
				if err != nil {
					return err
				}
				f.id = target.GetID()
				f.change(t, map[string]any{
					"SecurityMode": "SecureAzureAD", "ServerCertThumbprint": serviceFabricThumbprint, "AadCredentialType": "UserCredential",
					"AadUserCredentialUsername": "deploy@example.com", "AadUserCredentialPassword": password,
				})
				return nil
			},
		},
		resource.TestStep{
			Config:             f.config(serviceFabricAzureAD),
			ResourceName:       serviceFabricTargetAddress,
			ImportState:        true,
			ImportStatePersist: true,
			ImportStateIdFunc:  func(*terraform.State) (string, error) { return f.id, nil },
		},
		resource.TestStep{Config: f.config(serviceFabricAzureAD, `roles = ["api"]`), ConfigPlanChecks: serviceFabricAction(plancheck.ResourceActionUpdate)},
		resource.TestStep{Config: f.config(serviceFabricAzureAD, `connection_endpoint = "other:19000"`), ExpectError: regexp.MustCompile(`does\s+not\s+know`)},
		resource.TestStep{Config: f.config(serviceFabricAzureAD, `connection_endpoint = "other:19000"`, serviceFabricPassword)},
	)
}

func TestAccServiceFabricTargetAlreadyDeleted(t *testing.T) {
	t.Parallel()
	f := newServiceFabricFixture(t)
	f.test(t,
		resource.TestStep{Config: f.config(), Check: f.saveID()},
		resource.TestStep{
			Config:  f.config(),
			Destroy: true,
			ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{betweenPlanAndApply(func() error {
				return machines.DeleteByID(octoClient, octoClient.GetSpaceID(), f.id)
			})}},
		},
	)
}

// A new space_id replaces the target, and the new one would be unsecured when only Octopus holds the mode.
func TestAccServiceFabricTargetInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	config := func(spaceID string, attributes string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name     = "%[1]s"
  space_id = "%[2]s"
}
resource "octopusdeploy_azure_service_fabric_cluster_deployment_target" "test" {
  name                          = "%[1]s"
  space_id                      = "%[3]s"
  environments                  = [octopusdeploy_environment.test.id]
  roles                         = ["web"]
  connection_endpoint           = "c:19000"
  server_certificate_thumbprint = "%[4]s"
  client_certificate_variable   = "Certificates-1"
  %[5]s
}`, name, space.ID, spaceID, serviceFabricThumbprint, attributes)
	}
	secure := `security_mode = "SecureClientCertificate"`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{Config: config(space.ID, secure)},
			{
				ResourceName:            serviceFabricTargetAddress,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"has_latest_calamari", "health_status", "status_summary"},
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[serviceFabricTargetAddress].Primary.ID, nil
				},
			},
			{Config: config(octoClient.GetSpaceID(), ""), PlanOnly: true, ExpectError: regexp.MustCompile(`without\s+security`)},
			{Config: config(space.ID, secure)},
		},
	})
}
