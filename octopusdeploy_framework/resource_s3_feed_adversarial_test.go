package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/feeds"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

const s3FeedType = "octopusdeploy_s3_feed"

func s3FeedHCL(name, body string) string {
	return fmt.Sprintf("resource %q \"test\" {\n name = %q\n %s\n}\n", s3FeedType, name, body)
}

func addS3Feed(t *testing.T, name, accessKey, secretKey string) string {
	t.Helper()
	feed, err := feeds.NewS3Feed(name, accessKey, core.NewSensitiveValue(secretKey), false)
	require.NoError(t, err)
	created, err := feeds.Add(octoClient, feed)
	require.NoError(t, err)
	t.Cleanup(func() { _ = feeds.DeleteByID(octoClient, created.GetSpaceID(), created.GetID()) })
	return created.GetID()
}

func s3FeedHoldsSecret(t *testing.T, id string, expected bool) resource.TestCheckFunc {
	return func(*terraform.State) error {
		secret, _ := feedDocument(t, id, nil)["SecretKey"].(map[string]any)
		if secret == nil || secret["HasValue"] != expected {
			return fmt.Errorf("Octopus holds a secret key: %v", feedDocument(t, id, nil)["SecretKey"])
		}
		return nil
	}
}

// Octopus never returns the secret key, and refuses a write without one when the feed uses
// its own credentials. An update of an imported feed - whose secret key Terraform cannot
// read - used to clear it and fail with "AccessKey and SecretKey are required".
func TestAccS3FeedKeepsASecretItDoesNotKnow(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	id := addS3Feed(t, name, "imported-access-key", "imported-secret-key")
	body := "use_machine_credentials = false\naccess_key = \"imported-access-key\""
	feedTest(t, name,
		resource.TestStep{Config: s3FeedHCL(name, body), ResourceName: s3FeedType + ".test", ImportState: true, ImportStateId: id, ImportStatePersist: true},
		// The secret key is missing from the plan of an imported feed, and the update must keep the one Octopus holds.
		resource.TestStep{Config: s3FeedHCL(name+"2", body), Check: s3FeedHoldsSecret(t, id, true)},
		// A secret key named by the configuration is still written.
		resource.TestStep{Config: s3FeedHCL(name+"3", body+"\nsecret_key = \"from-config\""), Check: s3FeedHoldsSecret(t, id, true)},
	)
}

// A feed that uses its own credentials without both of them was only refused at apply,
// after the client accepted a missing secret key and Octopus answered 400.
func TestAccS3FeedWithoutCredentialsIsRefused(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feedTest(t, name,
		resource.TestStep{Config: s3FeedHCL(name, "use_machine_credentials = false\nsecret_key = \"secret\""), PlanOnly: true, ExpectError: regexp.MustCompile(`access_key.*required|has no access key`)},
		resource.TestStep{Config: s3FeedHCL(name, "use_machine_credentials = false\naccess_key = \"key\""), PlanOnly: true, ExpectError: regexp.MustCompile(`secret_key.*required|has no secret key`)},
		resource.TestStep{Config: s3FeedHCL(name, "use_machine_credentials = false\naccess_key = \" \"\nsecret_key = \"secret\""), PlanOnly: true, ExpectError: regexp.MustCompile(`has no access key`)},
		// Machine credentials need neither key.
		resource.TestStep{Config: s3FeedHCL(name, "use_machine_credentials = true"), Check: resource.TestCheckResourceAttr(s3FeedType+".test", "use_machine_credentials", "true")},
	)
}

// Removing the access key of a feed that uses its own credentials was only refused at apply.
func TestAccS3FeedRemovingAccessKeyIsRefused(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(20, acctest.CharSetAlpha)
	feedTest(t, name,
		resource.TestStep{Config: s3FeedHCL(name, "use_machine_credentials = false\naccess_key = \"key\"\nsecret_key = \"secret\"")},
		resource.TestStep{Config: s3FeedHCL(name, "use_machine_credentials = false\nsecret_key = \"secret\""), ExpectError: regexp.MustCompile(`removes the access key|has no access key`)},
	)
}
