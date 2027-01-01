package octopusdeploy_framework

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/certificates"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const certificateAddress = "octopusdeploy_certificate.test"

// certificateHCL describes a certificate next to two environments and a tenant. The attributes are HCL.
func certificateHCL(name, data string, attributes ...string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_environment" "test" {
  count = 2
  name  = "%[1]s ${count.index}"
}
resource "octopusdeploy_tenant" "test" {
  name = "%[1]s"
}
resource "octopusdeploy_certificate" "test" {
  depends_on       = [octopusdeploy_environment.test, octopusdeploy_tenant.test]
  certificate_data = %[2]q
  %[3]s
}
`, name, data, strings.Join(attributes, "\n  "))
}

func certificateTest(t *testing.T, steps ...resource.TestStep) {
	t.Helper()
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccCertificateCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps:                    steps,
	})
}

func certificateAction(action plancheck.ResourceActionType, checks ...plancheck.PlanCheck) resource.ConfigPlanChecks {
	return resource.ConfigPlanChecks{PreApply: append([]plancheck.PlanCheck{plancheck.ExpectResourceAction(certificateAddress, action)}, checks...)}
}

func saveCertificateID(id *string) resource.TestCheckFunc {
	return resource.TestCheckResourceAttrWith(certificateAddress, "id", func(value string) error {
		*id = value
		return nil
	})
}

func replaceCertificateInOctopus(t *testing.T, id, data string) {
	t.Helper()
	_, err := newclient.Post[certificates.CertificateResource](octoClient.HttpSession(), fmt.Sprintf("/api/%s/certificates/%s/replace", octoClient.GetSpaceID(), id),
		certificates.NewReplacementCertificate(base64.StdEncoding.EncodeToString([]byte(data)), ""))
	require.NoError(t, err)
}

// deleteCertificateCopy deletes the archived copy that Octopus made of a certificate when it was replaced.
func deleteCertificateCopy(t *testing.T, id, data string) {
	t.Helper()
	copies, err := certificateCopies(octoClient, octoClient.GetSpaceID(), id)
	require.NoError(t, err)
	thumbprint, _ := inspectPEM(data)
	deleted := 0
	for _, replaced := range copies {
		if sameThumbprint(replaced.Thumbprint, thumbprint) {
			require.NoError(t, certificates.DeleteByID(octoClient, octoClient.GetSpaceID(), replaced.GetID()))
			deleted++
		}
	}
	require.Equal(t, 1, deleted, "Octopus should hold one copy of the certificate")
}

func holdsCertificate(t *testing.T, id *string, data string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		expected, _ := inspectPEM(data)
		if held := octopusDocument(t, "certificates/"+*id, nil)["Thumbprint"]; held != expected {
			return fmt.Errorf("Octopus holds the certificate %v, expected %s", held, expected)
		}
		return nil
	}
}

func limitCertificateInOctopus(t *testing.T, name string, id *string) error {
	first := func(collection string) any {
		return octopusDocument(t, collection+"?partialName="+name, nil)["Items"].([]any)[0].(map[string]any)["Id"]
	}
	octopusDocument(t, "certificates/"+*id, func(document map[string]any) {
		document["EnvironmentIds"] = []any{first("environments")}
		document["TenantIds"] = []any{first("tenants")}
		document["TenantedDeploymentParticipation"] = "TenantedOrUntenanted"
		document["Notes"] = "written in Octopus"
	})
	return nil
}

func holdsCertificateLimits(t *testing.T, id *string, environments, tenants int, mode, notes string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		held := octopusDocument(t, "certificates/"+*id, nil)
		if len(held["EnvironmentIds"].([]any)) != environments || len(held["TenantIds"].([]any)) != tenants || held["TenantedDeploymentParticipation"] != mode || held["Notes"] != notes {
			return fmt.Errorf("Octopus holds %v, %v, %v and %v", held["EnvironmentIds"], held["TenantIds"], held["TenantedDeploymentParticipation"], held["Notes"])
		}
		return nil
	}
}

// Renaming a certificate removed the environments and tenants that the configuration does not name, so that deployments to
// every environment could use it.
func TestAccCertificateUpdateKeepsTheLimits(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	data := generateTestCertificatePEM(t, name)
	certificateTest(t,
		resource.TestStep{Config: certificateHCL(name, data, `name = "one"`), Check: saveCertificateID(&id)},
		resource.TestStep{
			PreConfig:        func() { require.NoError(t, limitCertificateInOctopus(t, name, &id)) },
			Config:           certificateHCL(name, data, `name = "two"`),
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionUpdate),
			Check:            holdsCertificateLimits(t, &id, 1, 1, "TenantedOrUntenanted", "written in Octopus"),
		},
		resource.TestStep{
			Config:           certificateHCL(name, data, `name = "two"`, `environments = []`, `tenants = []`, `notes = ""`, `tenanted_deployment_participation = "Untenanted"`),
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionUpdate),
			Check:            holdsCertificateLimits(t, &id, 0, 0, "Untenanted", ""),
		},
		// Limits that are added after the plan stay too.
		resource.TestStep{
			Config: certificateHCL(name, data, `name = "three"`),
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionUpdate, betweenPlanAndApply(func() error {
				return limitCertificateInOctopus(t, name, &id)
			})),
			Check:              holdsCertificateLimits(t, &id, 1, 1, "TenantedOrUntenanted", "written in Octopus"),
			ExpectNonEmptyPlan: false,
		},
	)
}

// A destroy put the certificate that was replaced back under the same ID, with its private key, and deployments used it.
func TestAccCertificateDestroyDeletesTheCopies(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	copies := func(expected int) error {
		held, err := certificateCopies(octoClient, octoClient.GetSpaceID(), id)
		if err == nil && len(held) != expected {
			err = fmt.Errorf("Octopus holds %d copies, expected %d", len(held), expected)
		}
		return err
	}
	var steps []resource.TestStep
	for i := 0; i < 3; i++ {
		steps = append(steps, resource.TestStep{
			Config: certificateHCL(name, generateTestCertificatePEM(t, name), `name = "rotated"`),
			Check:  resource.ComposeTestCheckFunc(saveCertificateID(&id), func(*terraform.State) error { return copies(i) }),
		})
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             resource.ComposeTestCheckFunc(testAccCertificateCheckDestroy, func(*terraform.State) error { return copies(0) }),
		Steps:                    steps,
	})
}

// Octopus never returns the certificate, so one that was replaced there was not shown.
func TestAccCertificateRestoresTheCertificate(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	first, second := generateTestCertificatePEM(t, name), generateTestCertificatePEM(t, name)
	config := certificateHCL(name, first, `name = "restored"`)
	certificateTest(t,
		resource.TestStep{Config: config, Check: saveCertificateID(&id)},
		resource.TestStep{
			PreConfig:        func() { replaceCertificateInOctopus(t, id, second) },
			Config:           config,
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionUpdate),
			Check:            holdsCertificate(t, &id, first),
		},
		// Deleting it in Octopus brings back an archived copy, which Octopus refuses to replace. It can be any of the copies, so
		// leave only the one of the second certificate.
		resource.TestStep{
			PreConfig: func() {
				deleteCertificateCopy(t, id, first)
				require.NoError(t, certificates.DeleteByID(octoClient, octoClient.GetSpaceID(), id))
			},
			Config:           config,
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionUpdate),
			Check: resource.ComposeTestCheckFunc(
				holdsCertificate(t, &id, first),
				resource.TestCheckResourceAttr(certificateAddress, "archived", ""),
			),
		},
		resource.TestStep{Config: config, ConfigPlanChecks: certificateAction(plancheck.ResourceActionNoop)},
	)
}

// The certificate was replaced before the rest was refused, and the next plan was empty with the wrong certificate in use.
func TestAccCertificateRefusedUpdateKeepsTheCertificate(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	first, second := generateTestCertificatePEM(t, name), generateTestCertificatePEM(t, name)
	config := func(data, name string, more ...string) string {
		return certificateHCL(name, data, append(more, fmt.Sprintf("name = %q", name))...)
	}
	certificateTest(t,
		resource.TestStep{Config: config(first, name), Check: saveCertificateID(&id)},
		resource.TestStep{Config: config(second, name, `environments = ["Environments-999999"]`), ExpectError: regexp.MustCompile("Error updating certificate")},
		resource.TestStep{
			Config:           config(first, name),
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionNoop),
			Check:            holdsCertificate(t, &id, first),
		},
		// When only the replacement is refused, the state has the rest.
		resource.TestStep{Config: config("not a certificate", name, `notes = "stored"`), ExpectError: regexp.MustCompile("Error replacing certificate")},
		resource.TestStep{
			Config:           config(first, name, `notes = "stored"`),
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionNoop),
			Check:            holdsCertificate(t, &id, first),
		},
	)
}

// Each of these ended in an inconsistent result, with the certificate left in Octopus.
func TestAccCertificateKeepsTheConfiguredSpelling(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	data := generateTestCertificatePEM(t, name)
	thumbprint, _ := inspectPEM(data)
	config := certificateHCL(name, data,
		`name = "  spelling "`,
		`space_id = "spaces-1"`,
		`environments = [lower(octopusdeploy_environment.test[1].id), octopusdeploy_environment.test[0].id]`,
		`tenants = [lower(octopusdeploy_tenant.test.id)]`,
		fmt.Sprintf("thumbprint = %q", strings.ToLower(thumbprint[:2]+":"+thumbprint[2:])),
	)
	certificateTest(t,
		resource.TestStep{Config: config},
		resource.TestStep{Config: config, ConfigPlanChecks: certificateAction(plancheck.ResourceActionNoop)},
	)
}

func TestAccCertificateRefusesValuesWhilePlanning(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	data := generateTestCertificatePEM(t, name)
	named := `name = "refused"`
	var steps []resource.TestStep
	for _, refused := range []struct{ message, attributes string }{
		{"must not be blank", `name = "  "`},
		{"none of", `name = "All"`},
		{"at most 200", fmt.Sprintf("name = %q", strings.Repeat("x", 201))},
		{"null elements", named + "\n environments = [null]"},
		{"must not be blank", named + "\n environments = [\"\"]"},
		{"null elements", named + "\n tenant_tags = [null]"},
		{"ID of a space", named + "\n space_id = \"Spaces-1/../Spaces-2\""},
		{"another thumbprint", named + "\n thumbprint = \"AAAA\""},
		{"read only", named + "\n archived = \"2020-01-01T00:00:00Z\""},
		{"needs tenants", named + "\n tenanted_deployment_participation = \"Tenanted\""},
		{"cannot have tenants", named + "\n tenanted_deployment_participation = \"Untenanted\"\n tenants = [\"Tenants-1\"]"},
	} {
		steps = append(steps, resource.TestStep{Config: certificateHCL(name, data, refused.attributes), PlanOnly: true, ExpectError: regexp.MustCompile(refused.message)})
	}
	certificateTest(t, append(steps, resource.TestStep{Config: certificateHCL(name, data, named)})...)
}

// A changed space_id was sent as an update, which Octopus refuses each time. A certificate in another space could not be imported.
func TestAccCertificateMovesToAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	data, named := generateTestCertificatePEM(t, name), `name = "moved"`
	moved := certificateHCL(name, data, named, fmt.Sprintf("space_id = %q\n environments = []", space.ID))
	certificateTest(t,
		resource.TestStep{Config: certificateHCL(name, data, named, `environments = [octopusdeploy_environment.test[0].id]`)},
		resource.TestStep{Config: certificateHCL(name, data, named, fmt.Sprintf("space_id = %q", space.ID)), ExpectError: regexp.MustCompile("would lose the limits")},
		resource.TestStep{
			Config:           moved,
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionReplace),
			Check:            resource.TestCheckResourceAttr(certificateAddress, "space_id", space.ID),
		},
		resource.TestStep{
			Config:                  moved,
			ResourceName:            certificateAddress,
			ImportState:             true,
			ImportStateVerify:       true,
			ImportStateVerifyIgnore: []string{"certificate_data"},
			ImportStateIdFunc: func(state *terraform.State) (string, error) {
				return space.ID + ":" + state.RootModule().Resources[certificateAddress].Primary.ID, nil
			},
		},
	)
}

func TestAccCertificateRefusesToImportACopy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	config := func(data string) string { return certificateHCL(name, data, `name = "copied"`) }
	last := config(generateTestCertificatePEM(t, name))
	certificateTest(t,
		resource.TestStep{Config: config(generateTestCertificatePEM(t, name)), Check: saveCertificateID(&id)},
		resource.TestStep{Config: last},
		resource.TestStep{
			Config:       last,
			ResourceName: certificateAddress,
			ImportState:  true,
			ImportStateIdFunc: func(*terraform.State) (string, error) {
				copies, err := certificateCopies(octoClient, octoClient.GetSpaceID(), id)
				if err != nil || len(copies) != 1 {
					return "", fmt.Errorf("expected one copy, got %d: %w", len(copies), err)
				}
				return copies[0].GetID(), nil
			},
			ExpectError: regexp.MustCompile("archived copy"),
		},
	)
}

func TestAccCertificateDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	name, id := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha), ""
	certificateTest(t,
		resource.TestStep{Config: certificateHCL(name, generateTestCertificatePEM(t, name), `name = "gone"`), Check: saveCertificateID(&id)},
		resource.TestStep{
			Config: fmt.Sprintf("resource \"octopusdeploy_environment\" \"other\" {\n name = \"%s other\"\n}", name),
			ConfigPlanChecks: certificateAction(plancheck.ResourceActionDestroy, betweenPlanAndApply(func() error {
				return certificates.DeleteByID(octoClient, octoClient.GetSpaceID(), id)
			})),
			Check: func(*terraform.State) error {
				if _, err := certificates.GetByID(octoClient, octoClient.GetSpaceID(), id); !errors.IsNotFound(err) {
					return fmt.Errorf("expected status %d, got %v", http.StatusNotFound, err)
				}
				return nil
			},
		},
	)
}

func TestInspectPEM(t *testing.T) {
	split := func(data string) (certificate, key string) {
		at := strings.Index(data, "-----BEGIN PRIVATE KEY")
		return data[:at], data[at:]
	}
	one, oneKey := split(generateTestCertificatePEM(t, "one"))
	two, twoKey := split(generateTestCertificatePEM(t, "two"))
	expected, _ := inspectPEM(one)
	require.Len(t, expected, 40)

	for name, test := range map[string]struct{ data, thumbprint, problem string }{
		"certificate and key": {one + oneKey, expected, ""},
		"key first":           {oneKey + one, expected, ""},
		"text around it":      {"Bag Attributes\n" + one + oneKey, expected, ""},
		"base64 of PEM":       {base64.StdEncoding.EncodeToString([]byte(one + oneKey)), expected, ""},
		"chain":               {one + two + oneKey, expected, ""},
		"another key":         {one + twoKey, expected, "No certificate in certificate_data belongs"},
		"issuer first":        {one + two + twoKey, expected, "put that one first"},
		"key only":            {oneKey, "", ""},
		"not base64":          {"hello", "", ""},
		"other bytes":         {"aGVsbG8=", "", ""},
		"unknown":             {"", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			thumbprint, problem := inspectPEM(test.data)
			require.Equal(t, test.thumbprint, thumbprint)
			require.Contains(t, problem, test.problem)
			require.Equal(t, test.problem == "", problem == "")
		})
	}
}

// Octopus answers a create in UTC, and everything else in the time zone of the server.
func TestCertificateTimeIsUTC(t *testing.T) {
	require.Equal(t, types.StringValue("2027-01-25T04:19:58.000+00:00"), certificateTime("2027-01-24T22:19:58.000-06:00"))
	require.Equal(t, types.StringValue(""), certificateTime(""))
}
