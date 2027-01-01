package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccOctopusDeploySpaceDefaultLifecycleReleaseRetentionPolicy_AdversarialQuantityOverflow(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy_Count(localName, 2147483648, "Days"), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy_Count(localName, 9223372036854775807, "Days"), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy_Count(localName, 0, "Days"), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
		},
	})
}

func TestAccOctopusDeploySpaceDefaultLifecycleReleaseRetentionPolicy_AdversarialCountMissingOneField(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	qty := int64(5)
	unit := "Days"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy(localName, "Count", &qty, nil), ExpectError: regexp.MustCompile(`Missing Required Field`)},
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy(localName, "Count", nil, &unit), ExpectError: regexp.MustCompile(`Missing Required Field`)},
		},
	})
}

func TestAccOctopusDeploySpaceDefaultLifecycleReleaseRetentionPolicy_AdversarialInvalidSpaceID(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	for _, bad := range []string{"", "foo", "Spaces-1/extra", "Spaces-1?x=1", "../Spaces-1", "Spaces-", "Spaces-1 "} {
		t.Run(fmt.Sprintf("space_id=%q", bad), func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				PreCheck:                 func() { TestAccPreCheck(t) },
				Steps: []resource.TestStep{
					{Config: releaseRetentionPolicyWithLiteralSpaceID(localName, bad), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
				},
			})
		})
	}
}

func TestAccOctopusDeploySpaceDefaultLifecycleReleaseRetentionPolicy_AdversarialSpaceChangeReplaces(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_space_default_lifecycle_release_retention_policy.policy_" + localName
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testSpaceCheckDestroy,
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: releaseRetentionPolicyOnFirstOfTwoSpaces(localName, "a")},
			{
				Config: releaseRetentionPolicyOnFirstOfTwoSpaces(localName, "b"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "strategy", "Forever"),
					resource.TestCheckResourceAttrSet(resourceName, "space_id"),
				),
			},
		},
	})
}

func TestAccOctopusDeploySpaceDefaultLifecycleReleaseRetentionPolicy_AdversarialLowercaseSpaceID(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_space_default_lifecycle_release_retention_policy.policy_" + localName
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testSpaceCheckDestroy,
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: releaseRetentionPolicyWithLowercaseSpaceID(localName)},
			{
				Config: releaseRetentionPolicyWithLowercaseSpaceID(localName),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "strategy", "Count"),
					resource.TestCheckResourceAttr(resourceName, "quantity_to_keep", "5"),
					resource.TestCheckResourceAttr(resourceName, "unit", "Days"),
				),
			},
		},
	})
}

func TestAccOctopusDeploySpaceDefaultLifecycleReleaseRetentionPolicy_AdversarialUpdateToOverflow(t *testing.T) {
	parallelExclusive(t, "space_default_retention")
	localName := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		PreCheck:                 func() { TestAccPreCheck(t) },
		Steps: []resource.TestStep{
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy_Count(localName, 5, "Days")},
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy_Count(localName, 2147483648, "Days"), ExpectError: regexp.MustCompile(`Invalid Attribute Value`)},
			{Config: spaceDefaultLifecycleReleaseRetentionPolicy_Count(localName, 5, "Days")},
		},
	})
}

func releaseRetentionPolicyWithLiteralSpaceID(localName, spaceID string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_space_default_lifecycle_release_retention_policy" "policy_%[1]s" {
			space_id = "%[2]s"
			strategy = "Forever"
		}
	`, localName, spaceID)
}

func releaseRetentionPolicyOnFirstOfTwoSpaces(localName, which string) string {
	target := "a"
	if which == "b" {
		target = "b"
	}
	return fmt.Sprintf(`
		resource "octopusdeploy_space" "space_%[1]s_a" {
			name                  = "%[1]s_a"
			is_default            = false
			is_task_queue_stopped = true
			description           = "Adversarial release retention space A"
			space_managers_teams  = ["teams-administrators"]
		}
		resource "octopusdeploy_space" "space_%[1]s_b" {
			name                  = "%[1]s_b"
			is_default            = false
			is_task_queue_stopped = true
			description           = "Adversarial release retention space B"
			space_managers_teams  = ["teams-administrators"]
		}
		resource "octopusdeploy_space_default_lifecycle_release_retention_policy" "policy_%[1]s" {
			space_id = octopusdeploy_space.space_%[1]s_%[2]s.id
			strategy = "Forever"
		}
	`, localName, target)
}

func releaseRetentionPolicyWithLowercaseSpaceID(localName string) string {
	return fmt.Sprintf(`
		resource "octopusdeploy_space" "space_%[1]s" {
			name                  = "%[1]s"
			is_default            = false
			is_task_queue_stopped = true
			description           = "Adversarial release retention lowercase space"
			space_managers_teams  = ["teams-administrators"]
		}
		resource "octopusdeploy_space_default_lifecycle_release_retention_policy" "policy_%[1]s" {
			space_id        = lower(octopusdeploy_space.space_%[1]s.id)
			strategy        = "Count"
			quantity_to_keep = 5
			unit            = "Days"
		}
	`, localName)
}
