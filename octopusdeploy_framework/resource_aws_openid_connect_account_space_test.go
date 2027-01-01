package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/accounts"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const awsOIDCAccountResourceName = "octopusdeploy_aws_openid_connect_account.test"

func awsOIDCAccountInSpace(spaceID, name, description, extra string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_aws_openid_connect_account" "test" {
  space_id    = %q
  name        = %q
  description = %q
  role_arn    = "arn:aws:iam::123456789012:role/test"
  %s
}`, spaceID, name, description, extra)
}

func testAccCheckAWSOIDCAccount(space *TestSpace, check func(*accounts.AwsOIDCAccount) error) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		account, err := accounts.GetByID(space.Client, space.ID, s.RootModule().Resources[awsOIDCAccountResourceName].Primary.ID)
		if err != nil {
			return err
		}
		return check(account.(*accounts.AwsOIDCAccount))
	}
}

func testAccCheckAWSOIDCAccountDescription(space *TestSpace, expected string) resource.TestCheckFunc {
	return testAccCheckAWSOIDCAccount(space, func(account *accounts.AwsOIDCAccount) error {
		if account.GetDescription() != expected {
			return fmt.Errorf("expected description %q, got %q", expected, account.GetDescription())
		}
		return nil
	})
}

func testAccCheckNoAccountNamed(space *TestSpace, name string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		remaining, err := accounts.GetAll(space.Client, space.ID)
		if err != nil {
			return err
		}
		for _, account := range remaining {
			if account.GetName() == name {
				return fmt.Errorf("account %s still exists", account.GetID())
			}
		}
		return nil
	}
}

// The provider stays on the default space while the account names another one.
func TestAccAWSOIDCAccountInAnotherSpace(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	deleteAccount := func() {
		all, err := accounts.GetAll(space.Client, space.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, account := range all {
			if account.GetName() == name {
				if err := accounts.DeleteByID(space.Client, space.ID, account.GetID()); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
		t.Fatalf("account %s not found", name)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoAccountNamed(space, name),
		Steps: []resource.TestStep{
			{
				Config: awsOIDCAccountInSpace(space.ID, name, "first", ""),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr(awsOIDCAccountResourceName, "space_id", space.ID),
					testAccCheckAWSOIDCAccountDescription(space, "first"),
				),
			},
			{
				Config: awsOIDCAccountInSpace(space.ID, name, "second", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{PreApply: []plancheck.PlanCheck{
					plancheck.ExpectResourceAction(awsOIDCAccountResourceName, plancheck.ResourceActionUpdate),
				}},
				Check: testAccCheckAWSOIDCAccountDescription(space, "second"),
			},
			{
				ResourceName:      awsOIDCAccountResourceName,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return space.ID + ":" + s.RootModule().Resources[awsOIDCAccountResourceName].Primary.ID, nil
				},
			},
			{
				ResourceName:  awsOIDCAccountResourceName,
				ImportState:   true,
				ImportStateId: space.ID + ":",
				ExpectError:   regexp.MustCompile("incorrect import identifier"),
			},
			// Deleted behind Terraform's back: plan a new one instead of failing.
			{
				PreConfig: deleteAccount,
				Config:    awsOIDCAccountInSpace(space.ID, name, "second", ""),
				Check:     testAccCheckAWSOIDCAccountDescription(space, "second"),
			},
		},
	})
}

// Every type of account shares one collection, so an import can name any of them.
func TestAccAWSOIDCAccountImportRefusesAnotherAccountType(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	token, err := accounts.NewTokenAccount(name+"-token", core.NewSensitiveValue("secret"))
	if err != nil {
		t.Fatal(err)
	}
	token.SpaceID = space.ID
	created, err := accounts.Add(space.Client, token)
	if err != nil {
		t.Fatal(err)
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config:        awsOIDCAccountInSpace(space.ID, name, "", ""),
				ResourceName:  awsOIDCAccountResourceName,
				ImportState:   true,
				ImportStateId: space.ID + ":" + created.GetID(),
				ExpectError:   regexp.MustCompile("is a Token account"),
			},
		},
	})
}

// Octopus trims text, drops repeated members and answers its own spelling of an
// ID. The test framework requires an empty plan after every step.
func TestAccAWSOIDCAccountIgnoresOctopusSpelling(t *testing.T) {
	t.Parallel()
	space := NewTestSpace(t)
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	environment := `
resource "octopusdeploy_environment" "test" {
  space_id = "` + space.ID + `"
  name     = "` + name + `"
}`

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckNoAccountNamed(space, name),
		Steps: []resource.TestStep{
			{
				Config: awsOIDCAccountInSpace(space.ID, " "+name+" ", "  padded\n", `region = " us-east-1 "`),
				Check: testAccCheckAWSOIDCAccount(space, func(account *accounts.AwsOIDCAccount) error {
					if account.GetName() != name || account.GetDescription() != "padded" || account.Region != "us-east-1" {
						return fmt.Errorf("unexpected account: %q %q %q", account.GetName(), account.GetDescription(), account.Region)
					}
					return nil
				}),
			},
			{
				Config: environment + awsOIDCAccountInSpace(space.ID, name, "", `
  environments = [octopusdeploy_environment.test.id, lower(octopusdeploy_environment.test.id)]`),
				Check: testAccCheckAWSOIDCAccount(space, func(account *accounts.AwsOIDCAccount) error {
					if len(account.GetEnvironmentIDs()) != 1 {
						return fmt.Errorf("expected one environment, got %v", account.GetEnvironmentIDs())
					}
					return nil
				}),
			},
			// A subject key that the client library does not list can be created, so
			// it must be possible to update it as well.
			{
				Config: environment + awsOIDCAccountInSpace(space.ID, name, "", `
  environments        = []
  health_subject_keys = ["project"]`),
			},
			{
				Config: awsOIDCAccountInSpace(space.ID, name, "", ""),
			},
		},
	})
}

func TestAccAWSOIDCAccountRefusesUnusableNames(t *testing.T) {
	t.Parallel()
	for name, message := range map[string]string{
		"  ":  "not be an empty string or whitespace",
		"All": "not be any of",
	} {
		resource.Test(t, resource.TestCase{
			PreCheck:                 func() { TestAccPreCheck(t) },
			ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
			Steps: []resource.TestStep{
				{
					Config:      awsOIDCAccountInSpace("Spaces-1", name, "", ""),
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(message),
				},
			},
		})
	}
}
