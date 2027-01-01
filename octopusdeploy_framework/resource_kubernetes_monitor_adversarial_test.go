package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/kubernetesmonitors"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/machines"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const kubernetesMonitorAddress = "octopusdeploy_kubernetes_monitor.test"

type kubernetesMonitorFixture struct {
	name         string
	id           string
	machineID    string
	installation string
}

func newKubernetesMonitorFixture() *kubernetesMonitorFixture {
	return &kubernetesMonitorFixture{
		name:         acctest.RandStringFromCharSet(20, acctest.CharSetAlpha),
		installation: uuid.New().String(),
	}
}

// config describes a Kubernetes Agent target and the monitor that registers it with Octopus.
// The attributes are HCL for the monitor.
func (f *kubernetesMonitorFixture) config(attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{
		"installation_id": fmt.Sprintf("%q", f.installation),
		"machine_id":      "octopusdeploy_kubernetes_agent_deployment_target.test.id",
	} {
		if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
			text += fmt.Sprintf("\n  %s = %s", name, value)
		}
	}
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_kubernetes_agent_deployment_target" "test" {
  name         = "%[1]s"
  uri          = "poll://abcdef0123456789/"
  thumbprint   = "1234567890ABCDEF1234567890ABCDEF12345678"
  roles        = ["k8s-agent"]
  environments = [octopusdeploy_environment.test.id]
}
resource "octopusdeploy_kubernetes_monitor" "test" {
  %[2]s
}
`, f.name, text)
}

// configWithSecond describes the target with two monitors registered for it: the one the
// fixture names and a second with another installation ID.
func (f *kubernetesMonitorFixture) configWithSecond(secondInstallation string, attributes ...string) string {
	text := strings.Join(attributes, "\n  ")
	for name, value := range map[string]string{
		"installation_id": fmt.Sprintf("%q", f.installation),
		"machine_id":      "octopusdeploy_kubernetes_agent_deployment_target.test.id",
	} {
		if !regexp.MustCompile(`(?m)^\s*` + name + ` = `).MatchString(text) {
			text += fmt.Sprintf("\n  %s = %s", name, value)
		}
	}
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_kubernetes_agent_deployment_target" "test" {
  name         = "%[1]s"
  uri          = "poll://abcdef0123456789/"
  thumbprint   = "1234567890ABCDEF1234567890ABCDEF12345678"
  roles        = ["k8s-agent"]
  environments = [octopusdeploy_environment.test.id]
}
resource "octopusdeploy_kubernetes_monitor" "test" {
  %[2]s
}
resource "octopusdeploy_kubernetes_monitor" "second" {
  installation_id = %[3]q
  machine_id      = octopusdeploy_kubernetes_agent_deployment_target.test.id
}
`, f.name, text, secondInstallation)
}

func (f *kubernetesMonitorFixture) test(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccKubernetesMonitorCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func (f *kubernetesMonitorFixture) saveID() resource.TestCheckFunc {
	return resource.ComposeTestCheckFunc(
		resource.TestCheckResourceAttrWith(kubernetesMonitorAddress, "id", func(value string) error {
			f.id = value
			return nil
		}),
		resource.TestCheckResourceAttrWith("octopusdeploy_kubernetes_agent_deployment_target.test", "id", func(value string) error {
			f.machineID = value
			return nil
		}),
	)
}

func kubernetesMonitorAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(kubernetesMonitorAddress, action)}, checks...)}
}

func testAccKubernetesMonitorCheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		switch rs.Type {
		case "octopusdeploy_kubernetes_monitor":
			if _, err := kubernetesmonitors.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err == nil {
				return fmt.Errorf("kubernetes monitor (%s) still exists", rs.Primary.ID)
			}
		case "octopusdeploy_kubernetes_agent_deployment_target":
			if _, err := machines.GetByID(octoClient, octoClient.GetSpaceID(), rs.Primary.ID); err == nil {
				return fmt.Errorf("kubernetes agent deployment target (%s) still exists", rs.Primary.ID)
			}
		}
	}
	return nil
}

// Octopus stores the installation ID in lower case and answers the machine and space IDs in
// their canonical spelling, whatever case the registration was written in. A state that
// adopted those spellings would leave a configuration written in another case with a
// permanent diff - and, for the attributes that replace the resource, a replacement on
// every apply. The state keeps the spelling the configuration wrote.
func TestKubernetesMonitorMapKeepsConfiguredSpelling(t *testing.T) {
	installation := uuid.MustParse("aabbccdd-1122-3333-4444-555555555555")
	answered := &kubernetesmonitors.KubernetesMonitor{
		ID:             "KubernetesMonitors-42",
		SpaceID:        "Spaces-1",
		InstallationID: &installation,
		MachineID:      "Machines-4554",
	}

	t.Run("keeps the configured spelling", func(t *testing.T) {
		data := &schemas.KubernetesMonitorResourceModel{
			ID:             types.StringValue("kubernetesmonitors-42"),
			SpaceID:        types.StringValue("spaces-1"),
			InstallationID: types.StringValue("AABBCCDD-1122-3333-4444-555555555555"),
			MachineID:      types.StringValue("MACHINES-4554"),
		}
		schemas.MapFromKubernetesMonitorToState(data, answered, "token-value", "thumb-value")
		for name, got := range map[string]types.String{
			"id":              data.ID,
			"space_id":        data.SpaceID,
			"installation_id": data.InstallationID,
			"machine_id":      data.MachineID,
		} {
			if got.IsUnknown() || got.IsNull() {
				t.Fatalf("%s was not set: %s", name, got)
			}
		}
		if !data.ID.Equal(types.StringValue("kubernetesmonitors-42")) {
			t.Errorf("id = %s, want the configured spelling", data.ID)
		}
		if !data.SpaceID.Equal(types.StringValue("spaces-1")) {
			t.Errorf("space_id = %s, want the configured spelling", data.SpaceID)
		}
		if !data.InstallationID.Equal(types.StringValue("AABBCCDD-1122-3333-4444-555555555555")) {
			t.Errorf("installation_id = %s, want the configured spelling", data.InstallationID)
		}
		if !data.MachineID.Equal(types.StringValue("MACHINES-4554")) {
			t.Errorf("machine_id = %s, want the configured spelling", data.MachineID)
		}
		if !data.AuthenticationToken.Equal(types.StringValue("token-value")) || !data.CertificateThumbprint.Equal(types.StringValue("thumb-value")) {
			t.Errorf("the registration answer was dropped: %s %s", data.AuthenticationToken, data.CertificateThumbprint)
		}
	})

	t.Run("adopts the answered spelling when there is no configured one", func(t *testing.T) {
		data := &schemas.KubernetesMonitorResourceModel{}
		schemas.MapFromKubernetesMonitorToState(data, answered, "", "")
		if !data.ID.Equal(types.StringValue("KubernetesMonitors-42")) || !data.SpaceID.Equal(types.StringValue("Spaces-1")) ||
			!data.MachineID.Equal(types.StringValue("Machines-4554")) || !data.InstallationID.Equal(types.StringValue("aabbccdd-1122-3333-4444-555555555555")) {
			t.Errorf("the answered spellings were not adopted: %s %s %s %s", data.ID, data.SpaceID, data.MachineID, data.InstallationID)
		}
	})

	t.Run("a read keeps the values it cannot answer", func(t *testing.T) {
		data := &schemas.KubernetesMonitorResourceModel{
			ID:                    types.StringValue("KubernetesMonitors-42"),
			AuthenticationToken:   types.StringValue("token-value"),
			CertificateThumbprint: types.StringValue("thumb-value"),
		}
		// A read answers neither the token nor the thumbprint; the state keeps what it holds.
		schemas.MapFromKubernetesMonitorToState(data, answered, "", "")
		if !data.AuthenticationToken.Equal(types.StringValue("token-value")) || !data.CertificateThumbprint.Equal(types.StringValue("thumb-value")) {
			t.Errorf("the read dropped the values it cannot answer: %s %s", data.AuthenticationToken, data.CertificateThumbprint)
		}
	})
}

// Octopus holds at most one monitor per machine and a registration removes any monitor
// already registered for it, so two resources that name one machine would replace each
// other on every apply, without an error. The plan refuses the second resource when the
// machine ID is known.
func TestAccKubernetesMonitorRefusesTwoMonitorsForOneMachine(t *testing.T) {
	t.Parallel()
	f := newKubernetesMonitorFixture()
	f.test(t,
		resource.TestStep{Config: f.config(), Check: f.saveID()},
		resource.TestStep{
			Config:      f.configWithSecond(strings.ToUpper(uuid.New().String())),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(`Duplicate Kubernetes monitor`),
		},
	)
}

// The target created in the same run leaves the machine ID unknown while planning, so the
// plan cannot refuse the second monitor; the create does, before it registers, because by
// then the ID is known.
func TestAccKubernetesMonitorRefusesTwoMonitorsCreatedInOneRun(t *testing.T) {
	t.Parallel()
	f := newKubernetesMonitorFixture()
	f.test(t,
		resource.TestStep{
			Config:      f.configWithSecond(strings.ToUpper(uuid.New().String())),
			ExpectError: regexp.MustCompile(`Duplicate Kubernetes monitor`),
		},
	)
}

// Destroying a monitor claims nothing, so moving a monitor to another address in a single
// apply is legitimate: the registration of the new address replaces the monitor of the old
// one, which is what Octopus does anyway.
func TestAccKubernetesMonitorMoveToAnotherAddressInOneApply(t *testing.T) {
	t.Parallel()
	f := newKubernetesMonitorFixture()
	moved := fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_kubernetes_agent_deployment_target" "test" {
  name         = "%[1]s"
  uri          = "poll://abcdef0123456789/"
  thumbprint   = "1234567890ABCDEF1234567890ABCDEF12345678"
  roles        = ["k8s-agent"]
  environments = [octopusdeploy_environment.test.id]
}
resource "octopusdeploy_kubernetes_monitor" "moved" {
  installation_id = %[2]q
  machine_id      = octopusdeploy_kubernetes_agent_deployment_target.test.id
}
`, f.name, strings.ToUpper(uuid.New().String()))
	f.test(t,
		resource.TestStep{Config: f.config(), Check: f.saveID()},
		// The testing framework plans after the apply and fails on any difference, so
		// this step also asserts the move converged.
		resource.TestStep{Config: moved},
	)
}

// Octopus stores the installation ID in lower case and answers the machine ID in its
// canonical spelling. A state that adopted those spellings would leave a configuration
// written in another case with a replacement on every apply; the state keeps the configured
// spelling, so each of these steps reaches an empty plan - the testing framework plans after
// the apply and fails on any difference.
func TestAccKubernetesMonitorReachesAnEmptyPlanWithAnotherIDCase(t *testing.T) {
	t.Parallel()
	f := newKubernetesMonitorFixture()
	upper := strings.ToUpper(f.installation)
	f.test(t,
		resource.TestStep{Config: f.config(), Check: f.saveID()},
		resource.TestStep{
			Config: f.config(fmt.Sprintf(`installation_id = %q`, upper)),
			Check:  resource.TestCheckResourceAttr(kubernetesMonitorAddress, "installation_id", upper),
		},
		resource.TestStep{
			Config: f.config(
				fmt.Sprintf(`installation_id = %q`, upper),
				`machine_id = lower(octopusdeploy_kubernetes_agent_deployment_target.test.id)`,
			),
			// The machine ID is only known once the first step has applied, so the
			// expected spelling is read from the fixture inside the check.
			Check: resource.TestCheckResourceAttrWith(kubernetesMonitorAddress, "machine_id", func(value string) error {
				if want := strings.ToLower(f.machineID); value != want {
					return fmt.Errorf("machine_id = %q, want %q", value, want)
				}
				return nil
			}),
		},
	)
}

// The preserve flag is input only: Octopus reads it when a monitor is registered and never
// answers it, so a configuration naming it on an imported monitor updates in place. It used
// to replace the resource, and the replacement would have deleted the monitor - and with it
// the token the agent authenticates with - before registering again.
func TestAccKubernetesMonitorPreserveFlagIsAbsorbedInPlace(t *testing.T) {
	t.Parallel()
	f := newKubernetesMonitorFixture()
	f.test(t,
		resource.TestStep{Config: f.config(`preserve_authentication_token = true`), Check: f.saveID()},
		// Changing the flag sends no request: the token stays, and the next registration
		// uses the value the configuration now holds.
		resource.TestStep{
			Config:           f.config(`preserve_authentication_token = false`),
			ConfigPlanChecks: kubernetesMonitorAction(plancheck.ResourceActionUpdate),
			Check:            resource.TestCheckResourceAttrSet(kubernetesMonitorAddress, "authentication_token"),
		},
		resource.TestStep{
			Config:           f.config(`preserve_authentication_token = false`),
			ConfigPlanChecks: kubernetesMonitorAction(plancheck.ResourceActionNoop),
		},
	)
}

// The import takes the monitor ID, or <space-id>:<monitor ID> for a monitor in another space
// than the one the provider is configured for. The token and the thumbprint are answered
// only when a monitor is registered, so an import cannot read them.
func TestAccKubernetesMonitorImport(t *testing.T) {
	t.Parallel()
	f := newKubernetesMonitorFixture()
	ignored := []string{"authentication_token", "certificate_thumbprint", "preserve_authentication_token"}
	f.test(t,
		resource.TestStep{Config: f.config(), Check: f.saveID()},
		resource.TestStep{
			ResourceName:            kubernetesMonitorAddress,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: ignored,
		},
		resource.TestStep{
			ResourceName:            kubernetesMonitorAddress,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: ignored,
			ImportStateIdFunc: func(s *terraform.State) (string, error) {
				return octoClient.GetSpaceID() + ":" + s.RootModule().Resources[kubernetesMonitorAddress].Primary.ID, nil
			},
		},
		// An imported monitor with the flag in its configuration is updated in place, not
		// replaced: the plan of the next step carries the imported state, whose token is
		// null, and the update must not write an unknown into the state.
		resource.TestStep{
			Config:           f.config(`preserve_authentication_token = true`),
			ConfigPlanChecks: kubernetesMonitorAction(plancheck.ResourceActionUpdate),
		},
	)
}

// A blank machine ID is refused while planning: Octopus stores it and then answers a machine
// that does not exist, or fails the registration with a message that only makes sense at the
// terminal.
func TestAccKubernetesMonitorRefusesBlankMachineID(t *testing.T) {
	f := newKubernetesMonitorFixture()
	f.test(t,
		resource.TestStep{Config: f.config(`machine_id = ""`), PlanOnly: true, ExpectError: regexp.MustCompile(`at least 1`)},
	)
}
