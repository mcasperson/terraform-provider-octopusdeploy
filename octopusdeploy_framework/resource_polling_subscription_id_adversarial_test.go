package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Generated IDs use only A-Z without I/O and digits without 0/1, 20 long;
// polling_uri is exactly poll://<id>/.
var pollingSubscriptionIDPattern = regexp.MustCompile(`^[ABCDEFGHJKLMNPQRSTUVWXYZ23456789]{20}$`)

func pollingSubscriptionIDConfig(name string, deps string) string {
	return fmt.Sprintf(`resource "octopusdeploy_polling_subscription_id" %q {%s}`, name, deps)
}

func TestAccPollingSubscriptionIdAdversarialImport(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	address := "octopusdeploy_polling_subscription_id." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccPollingSubscriptionIdCheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: pollingSubscriptionIDConfig(name, ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith(address, "id", func(v string) error {
						if !pollingSubscriptionIDPattern.MatchString(v) {
							return fmt.Errorf("id %q is not 20 chars from the generator alphabet", v)
						}
						return nil
					}),
					resource.TestCheckResourceAttrWith(address, "polling_uri", func(v string) error {
						return testAccPollingSubscriptionIdValidateURI(v)
					}),
				),
			},
			// Import by bare ID: polling_uri must be derived, not left empty.
			{
				ResourceName: address,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[address]
					if !ok {
						return "", fmt.Errorf("not found: %s", address)
					}
					return rs.Primary.ID, nil
				},
				ImportStateVerify: true,
			},
			// Import by the poll:// form of the same ID.
			{
				ResourceName: address,
				ImportState:  true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs, ok := s.RootModule().Resources[address]
					if !ok {
						return "", fmt.Errorf("not found: %s", address)
					}
					return "poll://" + rs.Primary.ID + "/", nil
				},
				ImportStateVerify: true,
			},
		},
	})
}

func TestAccPollingSubscriptionIdAdversarialImportRejects(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	address := "octopusdeploy_polling_subscription_id." + name
	invalid := regexp.MustCompile(`invalid polling subscription ID`)

	for _, bad := range []string{
		"ABCDEFGHIJKLMNOPQRS",          // 19 chars
		"ABCDEFGHIJKLMNOPQRSTU",        // 21 chars
		"ABCDEFGHIJKLMNOPQRS0",         // 0 is not in the alphabet
		"ABCDEFGHIJKLMNOPQRS1",         // 1 is not in the alphabet
		"ABCDEFGHIJKLMNOPQRSI",         // I is not in the alphabet
		"ABCDEFGHIJKLMNOPQRSO",         // O is not in the alphabet
		"abcdefghijklmnopqrst",         // lower case
		"poll://ABCDEFGHIJKLMNOPQRS0/", // poll:// form, still invalid
		"poll://",                      // no ID at all
		"Machines-1",                   // another resource's ID
		" Spaces-1 ",                   // padded, wrong kind
	} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			Steps: []resource.TestStep{
				{
					Config:        pollingSubscriptionIDConfig(name, ""),
					ResourceName:  address,
					ImportState:   true,
					ImportStateId: bad,
					ExpectError:   invalid,
				},
			},
		})
	}
}

func TestAccPollingSubscriptionIdAdversarialComputedOnly(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)

	// id and polling_uri are computed: setting them must be refused.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`resource "octopusdeploy_polling_subscription_id" %q {
					polling_uri = "poll://ABCDEFGHIJKLMNOPQRST/"
				}`, name),
				ExpectError: regexp.MustCompile(`Value for unconfigurable attribute`),
			},
		},
	})
}

func TestAccPollingSubscriptionIdAdversarialDependenciesAddRemove(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	address := "octopusdeploy_polling_subscription_id." + name
	var firstID string

	// Adding dependencies to a resource that had none must replace it,
	// and removing them again must replace it back.
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccPollingSubscriptionIdCheckDestroy,
		Steps: []resource.TestStep{
			{
				Config: pollingSubscriptionIDConfig(name, ""),
				Check:  testAccPollingSubscriptionIdStoreId(address, &firstID),
			},
			{
				Config: pollingSubscriptionIDConfig(name, `
					dependencies = { project_id = "Projects-1" }
				`),
				Check: resource.ComposeTestCheckFunc(
					testAccPollingSubscriptionIdCheckIdChanged(address, &firstID),
					resource.TestCheckResourceAttr(address, "dependencies.project_id", "Projects-1"),
				),
			},
			{
				Config: pollingSubscriptionIDConfig(name, ""),
				Check: resource.ComposeTestCheckFunc(
					testAccPollingSubscriptionIdCheckIdChanged(address, &firstID),
					resource.TestCheckNoResourceAttr(address, "dependencies"),
				),
			},
		},
	})
}
