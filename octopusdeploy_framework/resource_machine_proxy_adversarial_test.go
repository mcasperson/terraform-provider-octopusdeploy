package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/proxies"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/internal/errors"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Adversarial tests for octopusdeploy_machine_proxy, measured on the local
// source build (2027.1.1061) and in ProxyResource, CreateProxyCommandHandler,
// ModifyProxyCommandHandler, DeleteProxyCommandHandler, Proxy and the
// (unwired) ProxyValidator:
//
//   - Octopus trims the proxy name and host on create and on modify, so a
//     padded name or host applied but then showed a permanent change in every
//     later plan. The provider refuses a padded, blank, over-long or reserved
//     name and a padded, blank, over-long, protocolled, ported or spaced host
//     while planning. A name over 200 characters is not refused by the server
//     at all - the Name column is 200 characters and the insert fails with a
//     database 500 - and "all" is a name Octopus reserves.
//   - A blank username makes Proxy.ChangeCredentials store the proxy without
//     credentials and clear the password with it, silently, so the provider
//     refuses a blank username and a blank password while planning.
//   - Octopus stores port 0 without a word, but the client library drops a 0
//     (json omitempty) before the request is sent and the server then answers
//     "The Port field is required." - a confusing failure for a value the schema
//     accepted. The provider refuses a port outside 1-65535 while planning.
//   - Octopus cannot move a proxy to another space: an update that named a new
//     one read the proxy from the new space and failed with a 404, so every
//     apply failed. space_id now replaces the proxy, and a space ID that differs
//     only in case is kept as written (Octopus space IDs are case-insensitive).
//   - Deleting a proxy that is already gone answered a 404 and blocked
//     `terraform destroy`; the delete now treats a missing proxy as deleted.
//   - Octopus never returns the password, and answers only whether one is held.
//     A password cleared out of band was invisible to a plan, which kept the
//     stale value in the state; the read now forgets it so the next apply writes
//     the configured password again. An update whose plan could not know the
//     password sends {"HasValue": true} so Octopus keeps the stored one instead
//     of clearing it.
func TestMachineProxySpaceIDRequiresReplace(t *testing.T) {
	attr, ok := schemas.MachineProxySchema{}.GetResourceSchema().Attributes["space_id"]
	if !ok {
		t.Fatal("space_id missing from machine proxy schema")
	}
	concrete, ok := attr.(resourceSchema.StringAttribute)
	if !ok {
		t.Fatalf("space_id is %T, want resourceSchema.StringAttribute", attr)
	}
	for _, m := range concrete.PlanModifiers {
		if strings.Contains(strings.ToLower(fmt.Sprintf("%T", m)), "requiresreplace") {
			return
		}
	}
	t.Fatal("space_id has no RequiresReplace plan modifier; an in-place space change would read the proxy from the new space and fail with a 404")
}

func TestAccMachineProxyAdversarialRefusals(t *testing.T) {
	t.Parallel()
	proxy := func(name, host, username, password string, port int) string {
		return fmt.Sprintf(`
resource "octopusdeploy_machine_proxy" "test" {
  name     = %q
  host     = %q
  username = %q
  password = %q
  port     = %d
}
`, name, host, username, password, port)
	}

	const (
		name = "valid-proxy"
		host = "proxy.test"
		user = "admin"
		pass = "secret"
		port = 8080
	)
	long := strings.Repeat("x", 201)

	for testName, test := range map[string]struct{ config, want string }{
		"padded name":         {proxy(" "+name+" ", host, user, pass, port), "Padded Proxy Name"},
		"tabbed name":         {proxy("\t"+name, host, user, pass, port), "Padded Proxy Name"},
		"blank name":          {proxy("   ", host, user, pass, port), "Blank Proxy Name"},
		"name too long":       {proxy(long, host, user, pass, port), "Proxy Name Too Long"},
		"reserved name":       {proxy("all", host, user, pass, port), "Reserved Proxy Name"},
		"reserved name upper": {proxy("ALL", host, user, pass, port), "Reserved Proxy Name"},
		"blank host":          {proxy(name, "   ", user, pass, port), "Blank Proxy Host"},
		"padded host":         {proxy(name, " "+host+" ", user, pass, port), "Padded Proxy Host"},
		"host too long":       {proxy(name, long, user, pass, port), "Proxy Host Too Long"},
		"host with protocol":  {proxy(name, "http://"+host, user, pass, port), "Proxy Host With Protocol"},
		"host with port":      {proxy(name, host+":8080", user, pass, port), "Proxy Host With Port"},
		"host with space":     {proxy(name, "my host", user, pass, port), "Proxy Host With Whitespace"},
		"host with tab":       {proxy(name, "proxy\t.test", user, pass, port), "Proxy Host With Whitespace"},
		"blank username":      {proxy(name, host, "   ", pass, port), "Blank Proxy Username"},
		"empty password":      {proxy(name, host, user, "", port), "Blank Proxy Password"},
		"whitespace password": {proxy(name, host, user, "   ", port), "Blank Proxy Password"},
		"zero port":           {proxy(name, host, user, pass, 0), "Invalid Proxy Port"},
		"negative port":       {proxy(name, host, user, pass, -1), "Invalid Proxy Port"},
		"port too high":       {proxy(name, host, user, pass, 65536), "Invalid Proxy Port"},
	} {
		t.Run(testName, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      test.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(test.want),
				}},
			})
		})
	}
}

// A proxy created without space_id stores the space Octopus answers, so naming
// that space explicitly later does not plan a replacement; naming another space
// replaces the proxy instead of failing every apply with a 404.
func TestAccMachineProxySpaceIDConvergesAndReplaces(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	second := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_proxy." + localName
	id := ""

	saveID := resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
		id = value
		return nil
	})

	proxy := func(spaceAttribute string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_machine_proxy" "%[1]s" {
  name     = "%[1]s proxy"%[2]s
  host     = "converge.test"
  username = "admin"
  password = "secret"
}
`, localName, spaceAttribute)
	}

	config := func(spaceID string) string {
		spaceAttribute := ""
		if spaceID != "" {
			spaceAttribute = fmt.Sprintf("\n  space_id = %q", spaceID)
		}
		return space.ProviderConfig() + proxy(spaceAttribute)
	}

	replacedConfig := space.ProviderConfig() + proxy(fmt.Sprintf("\n  space_id = %q", second.ID))

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config(""),
				Check: resource.ComposeTestCheckFunc(
					saveID,
					// The configuration leaves space_id out; the state must hold the
					// space Octopus answered, not an empty value.
					resource.TestCheckResourceAttr(addr, "space_id", space.ID),
				),
			},
			{
				// Naming the space the proxy already lives in must not replace it.
				Config: config(space.ID),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: saveID,
			},
			{
				// A space ID that differs only in case must not replace the proxy,
				// and the configured spelling must be kept in the state. Octopus
				// answers its own canonical casing, which the plan does not hold, so
				// writing that casing into the state fails the apply with an
				// inconsistent result; keepIDCase keeps the configured one.
				Config: config(strings.ToLower(space.ID)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					saveID,
					resource.TestCheckResourceAttr(addr, "space_id", strings.ToLower(space.ID)),
				),
			},
			{
				// The configured spelling converged: a further plan is empty.
				Config: config(strings.ToLower(space.ID)),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
				Check: saveID,
			},
			{
				// Octopus cannot move a proxy, so a new space replaces it.
				Config: replacedConfig,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionReplace),
					},
				},
				Check: resource.ComposeTestCheckFunc(
					saveID,
					func(*terraform.State) error {
						moved, err := proxies.GetByID(second.Client, second.ID, id)
						if err != nil {
							return fmt.Errorf("proxy was not recreated in %s: %w", second.ID, err)
						}
						if moved.SpaceID != second.ID {
							return fmt.Errorf("proxy lives in %s, want %s", moved.SpaceID, second.ID)
						}
						return nil
					},
				),
			},
		},
	})
}

// A proxy created with a space ID that differs from the canonical casing Octopus
// answers only in case must not fail the apply with an inconsistent result:
// Octopus answers its own casing, so the configured spelling is kept in the
// state and the configuration converges.
func TestAccMachineProxyCreatedWithCaseVariantSpaceID(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_proxy." + localName
	lower := strings.ToLower(space.ID)

	config := space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_machine_proxy" "%[1]s" {
  name     = "%[1]s proxy"
  host     = "case-variant-create.test"
  username = "admin"
  password = "secret"
  space_id = %[2]q
}
`, localName, lower)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					// The configured (lower-case) spelling is kept in the state,
					// not the canonical casing Octopus answers.
					resource.TestCheckResourceAttr(addr, "space_id", lower),
				),
			},
			{
				// Converged: a further plan is empty.
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
		},
	})
}

// A proxy deleted out of band between the plan and the apply must not block
// `terraform destroy` with a 404.
func TestAccMachineProxyDeletedBeforeTheDestroy(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_proxy." + localName
	id := ""

	withProxy := space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_machine_proxy" "%[1]s" {
  name     = "%[1]s proxy"
  host     = "deleted-before-destroy.test"
  username = "admin"
  password = "secret"
}
`, localName)

	withoutProxy := space.ProviderConfig()

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: withProxy,
				Check: resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
					id = value
					return nil
				}),
			},
			{
				Config: withoutProxy,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionDestroy),
						betweenPlanAndApply(func() error {
							return proxies.DeleteByID(space.Client, space.ID, id)
						}),
					},
				},
				Check: func(*terraform.State) error {
					if _, err := proxies.GetByID(space.Client, space.ID, id); !errors.IsNotFound(err) {
						return fmt.Errorf("expected the proxy to be gone, got %v", err)
					}
					return nil
				},
			},
		},
	})
}

// A password cleared outside Terraform is invisible to Octopus, which answers
// only whether a password is held. The read forgets the stale value so the next
// plan writes the configured password again instead of silently keeping a
// credential Octopus no longer holds.
func TestAccMachineProxyPasswordClearedOutOfBand(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_proxy." + localName
	id := ""

	saveID := resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
		id = value
		return nil
	})

	config := space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_machine_proxy" "%[1]s" {
  name     = "%[1]s proxy"
  host     = "oob.test"
  username = "admin"
  password = "secret"
}
`, localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(saveID, func(*terraform.State) error {
					proxy, err := proxies.GetByID(space.Client, space.ID, id)
					if err != nil {
						return err
					}
					if proxy.Password == nil || !proxy.Password.HasValue {
						return fmt.Errorf("expected the proxy to hold a password after the create")
					}
					// Clear the password out of band.
					proxy.Password = &core.SensitiveValue{HasValue: false}
					_, err = proxies.Update(space.Client, proxy)
					return err
				}),
				// The read forgets the stale password, so the password rewrite
				// is still pending after this step.
				ExpectNonEmptyPlan: true,
			},
			{
				// The next apply writes the configured password back.
				Config: config,
				Check: resource.ComposeTestCheckFunc(saveID, func(*terraform.State) error {
					proxy, err := proxies.GetByID(space.Client, space.ID, id)
					if err != nil {
						return err
					}
					if proxy.Password == nil || !proxy.Password.HasValue {
						return fmt.Errorf("expected the proxy to hold a password again after the rewrite")
					}
					return nil
				}),
			},
			{
				// Converged.
				Config: config,
			},
		},
	})
}

// Import reads every attribute except the password, which Octopus never
// returns; the next apply writes the configured password back. Both the plain
// ID (imported into the provider's space) and the `<space-id>:<proxy-id>` pair
// are accepted.
func TestAccMachineProxyImport(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	addr := "octopusdeploy_machine_proxy." + localName
	id := ""

	config := space.ProviderConfig() + fmt.Sprintf(`
resource "octopusdeploy_machine_proxy" "%[1]s" {
  name     = "%[1]s proxy"
  host     = "import.test"
  username = "admin"
  password = "secret"
}
`, localName)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(addr, "id", func(value string) error {
						id = value
						return nil
					}),
				),
			},
			{
				// A plain ID imports into the space the provider is configured with.
				ResourceName:            addr,
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"password"},
			},
			{
				// A `<space-id>:<proxy-id>` pair imports a proxy from any space.
				ResourceName:      addr,
				ImportState:       true,
				ImportStateIdFunc: func(*terraform.State) (string, error) { return space.ID + ":" + id, nil },
				ImportStateVerify: true,
				// Octopus never returns the password
				ImportStateVerifyIgnore: []string{"password"},
			},
		},
	})
}
