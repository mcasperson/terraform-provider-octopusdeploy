package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func advUserConfig(localName, username, displayName, email, password string, isActive, isService bool) string {
	s := fmt.Sprintf(`resource "octopusdeploy_user" "%s" {
		display_name = %q
		is_active    = %v
		is_service   = %v
		username     = %q
	`, localName, displayName, isActive, isService, username)
	if email != "" {
		s += fmt.Sprintf("\n\t\temail_address = %q", email)
	}
	if password != "" {
		s += fmt.Sprintf("\n\t\tpassword = %q", password)
	}
	return s + "\n}\n"
}

func TestAccUserAdversarialServiceAccountWithPassword(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	username := "svc" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccUserCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Octopus refuses a password for a service account; the provider must not send one.
			{
				Config: advUserConfig(localName, username, "Service", username+"@example.com", "Password01!", true, true),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_user."+localName, "is_service", "true"),
					resource.TestCheckResourceAttr("octopusdeploy_user."+localName, "can_password_be_edited", "false"),
				),
			},
			// Promoting/demoting is_service is ignored by Octopus on modify, so it must replace.
			{
				Config: advUserConfig(localName, username, "Service", username+"@example.com", "Password01!", true, false),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("octopusdeploy_user."+localName, "is_service", "false"),
					resource.TestCheckResourceAttr("octopusdeploy_user."+localName, "can_password_be_edited", "true"),
				),
			},
		},
	})
}

func TestAccUserAdversarialEmailRemoval(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	username := "em" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	resource.Test(t, resource.TestCase{
		CheckDestroy:             testAccUserCheckDestroy,
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: advUserConfig(localName, username, "Email User", username+"@example.com", "Password01!", true, false),
				Check:  resource.TestCheckResourceAttr("octopusdeploy_user."+localName, "email_address", username+"@example.com"),
			},
			{
				Config: advUserConfig(localName, username, "Email User", "", "Password01!", true, false),
				Check:  resource.TestCheckResourceAttr("octopusdeploy_user."+localName, "email_address", ""),
			},
		},
	})
}

func TestAccUserAdversarialPlanRefusals(t *testing.T) {
	t.Parallel()
	localName := acctest.RandStringFromCharSet(12, acctest.CharSetAlpha)
	username := "pr" + acctest.RandStringFromCharSet(12, acctest.CharSetAlphaNum)
	for _, tc := range []struct {
		name    string
		config  string
		pattern *regexp.Regexp
	}{
		{"weak password", advUserConfig(localName, username, "Weak", username+"@example.com", "x", true, false), regexp.MustCompile("Password too weak")},
		{"reserved Guest", advUserConfig(localName, "Guest", "Guest", "g@example.com", "Password01!", true, false), regexp.MustCompile("reserved")},
		{"reserved all", advUserConfig(localName, "all", "All", "a@example.com", "Password01!", true, false), regexp.MustCompile("Invalid username")},
		{"bad email", advUserConfig(localName, username, "Bad", "not-an-email", "Password01!", true, false), regexp.MustCompile("Invalid email address")},
		{"padded username", advUserConfig(localName, " "+username, "Pad", username+"@example.com", "Password01!", true, false), regexp.MustCompile("Invalid username")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:                 func() { TestAccPreCheck(t) },
				ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
				Steps: []resource.TestStep{{
					Config:      tc.config,
					ExpectError: tc.pattern,
				}},
			})
		})
	}
}
