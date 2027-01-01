package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	resourceSchema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// Adversarial tests for octopusdeploy_subscription, measured on the local
// server (2027.0.13664) and in the decompiled SubscriptionValidator:
//
//   - Octopus refuses a subscription with no destination (email teams,
//     webhook URI, Slack channel IDs or Teams channels; webhook_teams and
//     slack_channel_names alone do not count).
//   - TimeSpan values are stored canonically ("25:00:00" -> "25.00:00:00",
//     "1:00:00" -> "01:00:00", fractions to 7 digits); negative/zero
//     frequencies are accepted; webhook timeout must be > 0 and <= 60s.
//   - Names over 200 characters fail saving with a 500; blank names are
//     refused; padded names are stored verbatim.
//   - Duplicate Slack channel IDs are deduplicated server-side; blank
//     filter/team members are stored verbatim and never match.
//   - Teams channels need unique ids; Octopus accepts Webhook entries with
//     no URL and AppChannel entries missing channel/team ids.
//   - PUT to another space answers 404, so space_id must replace; DELETE of
//     an already-deleted subscription answers 404.
func TestAccSubscriptionAdversarialRefusals(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	base := func(inner string) string {
		return fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    webhook_uri = "https://example.com/hook"
%s
  }
}`, name, name, inner)
	}
	for testName, test := range map[string]struct{ config, want string }{
		"no destination": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    email_frequency_period = "01:00:00"
  }
}`, name, name), "at least one destination"},
		"webhook_teams alone": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    webhook_teams = ["Teams-1"]
  }
}`, name, name), "at least one destination"},
		"slack names alone": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    slack_channel_names = ["general"]
  }
}`, name, name), "at least one destination"},
		"frequency in hours only":     {base(`    email_frequency_period = "25:00:00"`), "Invalid Attribute Value"},
		"frequency single digit hour": {base(`    email_frequency_period = "1:00:00"`), "Invalid Attribute Value"},
		"frequency junk":              {base(`    email_frequency_period = "banana"`), "Invalid Attribute Value"},
		"frequency negative":          {base(`    email_frequency_period = "-01:00:00"`), "Invalid Attribute Value"},
		"frequency zero":              {base(`    email_frequency_period = "00:00:00"`), "Invalid Attribute Value"},
		"timeout over 60 seconds":     {base(`    webhook_timeout = "00:01:01"`), "Invalid Attribute Value"},
		"timeout zero":                {base(`    webhook_timeout = "00:00:00"`), "Invalid Attribute Value"},
		"webhook_uri junk": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    webhook_uri = "not a uri"
  }
}`, name, name), "Invalid Attribute Value"},
		"webhook_uri javascript": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    webhook_uri = "javascript:alert(1)"
  }
}`, name, name), "Invalid Attribute Value"},
		"padded name": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = " %s"
  event_notification_subscription = {
    webhook_uri = "https://example.com/hook"
  }
}`, name, name), "Invalid Attribute Value"},
		"blank name": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "   "
  event_notification_subscription = {
    webhook_uri = "https://example.com/hook"
  }
}`, name), "Invalid Attribute Value"},
		"name too long": {fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    webhook_uri = "https://example.com/hook"
  }
}`, name, strings.Repeat("A", 201)), "Invalid Attribute Value"},
		"duplicate slack ids": {base(`
    slack_channel_ids = ["C1", "C1"]`), "duplicate slack_channel_ids"},
		"blank filter member": {base(`
    filter = {
      users = ["  "]
    }`), "blank filter.users"},
		"slack names mismatch": {base(`
    slack_channel_ids   = ["C1", "C2"]
    slack_channel_names = ["only-one"]`), "slack_channel_names length mismatch"},
		"teams webhook without url": {base(`
    teams_channels = [{
      id   = "a"
      name = "general"
    }]`), "needs a webhook_url"},
		"teams appchannel incomplete": {base(`
    teams_channels = [{
      id         = "a"
      type       = "AppChannel"
      name       = "general"
      channel_id = "19:abc"
    }]`), "AppChannel teams channel is incomplete"},
		"duplicate teams id": {base(`
    teams_channels = [{
      id          = "a"
      name        = "one"
      webhook_url = "https://example.com/1"
    }, {
      id          = "a"
      name        = "two"
      webhook_url = "https://example.com/2"
    }]`), "duplicate teams_channels id"},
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

func TestAccSubscriptionAdversarialRoundTrip(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(16, acctest.CharSetAlpha)
	addr := "octopusdeploy_subscription." + name
	config := fmt.Sprintf(`
resource "octopusdeploy_subscription" "%s" {
  name = "%s"
  event_notification_subscription = {
    webhook_uri            = "https://example.com/hook"
    webhook_timeout        = "00:01:00"
    email_frequency_period = "1.01:00:00"
    slack_channel_ids      = ["C1"]
    slack_channel_names    = ["general"]
    filter = {
      event_categories = ["Modified"]
    }
  }
}`, name, name)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccSubscriptionCheckDestroy(addr),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeTestCheckFunc(
					testAccSubscriptionExists(addr),
					resource.TestCheckResourceAttr(addr, "event_notification_subscription.email_frequency_period", "1.01:00:00"),
					resource.TestCheckResourceAttr(addr, "event_notification_subscription.webhook_timeout", "00:01:00"),
					resource.TestCheckResourceAttr(addr, "event_notification_subscription.email_show_dates_in_timezone_id", "UTC"),
				),
			},
			{
				Config: config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				ResourceName: addr,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					rs := s.RootModule().Resources[addr]
					return rs.Primary.Attributes["space_id"] + ":" + rs.Primary.ID, nil
				},
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"event_notification_subscription.slack_digest_format",
				},
			},
		},
	})
}

func TestSubscriptionSpaceIDRequiresReplace(t *testing.T) {
	attr, ok := schemas.SubscriptionSchema{}.GetResourceSchema().Attributes["space_id"]
	if !ok {
		t.Fatal("space_id missing from subscription schema")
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
	t.Fatal("space_id has no RequiresReplace plan modifier; an in-place space change would PUT to the new space and fail with 404")
}
