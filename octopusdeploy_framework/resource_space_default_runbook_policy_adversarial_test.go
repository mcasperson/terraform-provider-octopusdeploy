package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccOctopusDeploySpaceDefaultRunbookRetentionPolicy_AdversarialQuantityOverflow(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: spaceDefaultRunbookRetentionPolicy_Count(localName, 2147483648, "Items"), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
			{Config: spaceDefaultRunbookRetentionPolicy_Count(localName, 9223372036854775807, "Items"), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
		},
	})
}

func TestAccOctopusDeploySpaceDefaultRunbookRetentionPolicy_AdversarialCountMissingOneField(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	qty := int64(5)
	unit := "Days"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: spaceDefaultRunbookRetentionPolicy(localName, "Count", &qty, nil), ExpectError: regexp.MustCompile(`Missing Required Field`)},
			{Config: spaceDefaultRunbookRetentionPolicy(localName, "Count", nil, &unit), ExpectError: regexp.MustCompile(`Missing Required Field`)},
		},
	})
}

func TestAccOctopusDeploySpaceDefaultRunbookRetentionPolicy_AdversarialInvalidSpaceID(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for _, bad := range []string{"", "foo", "Spaces-1/extra", "Spaces-1?x=1", "../Spaces-1", "Spaces-", "Spaces-1 "} {
		t.Run(fmt.Sprintf("space_id=%q", bad), func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				PreCheck:                 func() { TestAccPreCheck(t) },
				Steps: []resource.TestStep{
					{Config: runbookRetentionPolicyWithLiteralSpaceID(localName, bad), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
				},
			})
		})
	}
}

func TestAccOctopusDeploySpaceDefaultRunbookRetentionPolicy_AdversarialSpaceChangeReplaces(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_space_default_runbook_retention_policy.policy_" + localName
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testSpaceCheckDestroy,
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: runbookRetentionPolicyOnFirstOfTwoSpaces(localName, "a")},
			{
				Config: runbookRetentionPolicyOnFirstOfTwoSpaces(localName, "b"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "strategy", "Forever"),
					resource.TestCheckResourceAttrSet(resourceName, "space_id"),
				),
			},
		},
	})
}

func runbookRetentionPolicyWithLiteralSpaceID(localName, spaceID string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_space_default_runbook_retention_policy" "policy_%[1]s" {
			space_id = "%[2]s"
			strategy = "Forever"
		}
	`, localName, spaceID)
}

func runbookRetentionPolicyOnFirstOfTwoSpaces(localName, which string) string {
	target := "a"
	if which == "b" {
		target = "b"
	}
	return fmt.Sprintf(`
		resource "octopusdeploy_space" "space_%[1]s_a" {
			name                  = "%[1]s_a"
			is_default            = false
			is_task_queue_stopped = true
			description           = "Adversarial runbook retention space A"
			space_managers_teams  = ["teams-administrators"]
		}
		resource "octopusdeploy_space" "space_%[1]s_b" {
			name                  = "%[1]s_b"
			is_default            = false
			is_task_queue_stopped = true
			description           = "Adversarial runbook retention space B"
			space_managers_teams  = ["teams-administrators"]
		}
		resource "octopusdeploy_space_default_runbook_retention_policy" "policy_%[1]s" {
			space_id = octopusdeploy_space.space_%[1]s_%[2]s.id
			strategy = "Forever"
		}
	`, localName, target)
}
