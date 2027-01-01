package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// The tests generate keys for a service account rather than for a person,
// because Octopus allows an instance to forbid keys for people while always
// allowing them for the accounts automation authenticates as.
const (
	testAccUserApiKeyPastExpiry  = "2000-01-01T00:00:00Z"
	testAccUserApiKeyLocalExpiry = "2030-01-01T00:00:00+10:00"
)

// testAccUserApiKeyExpiry writes an expiry the instance accepts. Octopus refuses
// an expiry beyond the maximum period its authentication settings name, which no
// fixed date stays inside forever, so the date is measured from the moment the
// test runs.
func testAccUserApiKeyExpiry(days int) string {
	return time.Now().UTC().AddDate(0, 0, days).Truncate(time.Second).Format(time.RFC3339)
}

// testAccUserApiKeyTimestampPattern matches the form the provider keeps the
// timestamps of a key in, which is RFC 3339 in UTC to whole seconds.
var testAccUserApiKeyTimestampPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)

func TestAccUserApiKeyBasic(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_user_api_key." + name
	purpose := "Deploy the " + name + " project"
	expires := testAccUserApiKeyExpiry(60)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccUserApiKeyConfig(name, purpose, expires, schemas.UserApiKeyActorTypeUser),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUserApiKeyExists(resourceName),
					resource.TestCheckResourceAttrPair(resourceName, "user_id", "octopusdeploy_user."+name, "id"),
					resource.TestCheckResourceAttr(resourceName, "purpose", purpose),
					resource.TestCheckResourceAttr(resourceName, "expires", expires),
					resource.TestCheckResourceAttr(resourceName, "actor_type", schemas.UserApiKeyActorTypeUser),
					// The endpoint this resource writes always generates a
					// key with the whole of Octopus behind it.
					resource.TestCheckResourceAttr(resourceName, "access_level", "FullAccess"),
					resource.TestMatchResourceAttr(resourceName, "api_key", regexp.MustCompile(`^API-`)),
					resource.TestMatchResourceAttr(resourceName, "hint", regexp.MustCompile(`^API-`)),
					resource.TestMatchResourceAttr(resourceName, "created", testAccUserApiKeyTimestampPattern),
					resource.TestCheckResourceAttr(resourceName, "is_last_used_timestamp_known", "true"),
					// A key that has never authenticated has no last used
					// time to report.
					resource.TestCheckNoResourceAttr(resourceName, "last_used"),
					resource.TestMatchResourceAttr(resourceName, "id", regexp.MustCompile(`^apikeys-`)),
				),
			},
			{
				ResourceName:      resourceName,
				ImportState:       true,
				ImportStateIdFunc: testAccUserApiKeyImportStateIdFunc(resourceName),
				// Octopus gives the value of a key once, when it generates
				// it, so an imported key has no value to verify.
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"api_key"},
			},
		},
	})
}

// A key generated without a purpose, an expiry or an actor type is reported
// with the text Octopus stores for no purpose, the default expiry period the
// instance is configured with and the actor type it chose for the user.
func TestAccUserApiKeyDefaults(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_user_api_key." + name

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccUserApiKeyServiceAccountConfig(name) + testAccUserApiKeyWithoutAttributesConfig(name),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckUserApiKeyExists(resourceName),
					resource.TestCheckResourceAttr(resourceName, "purpose", ""),
					resource.TestCheckResourceAttr(resourceName, "actor_type", schemas.UserApiKeyActorTypeUser),
					resource.TestMatchResourceAttr(resourceName, "expires", testAccUserApiKeyTimestampPattern),
					resource.TestMatchResourceAttr(resourceName, "created", testAccUserApiKeyTimestampPattern),
					resource.TestMatchResourceAttr(resourceName, "hint", regexp.MustCompile(`^API-`)),
				),
			},
		},
	})
}

// Octopus records the purpose, the expiry and the actor type when it generates
// a key and offers no endpoint that changes them, so each of those changes
// generates a new key and revokes the one the state held.
func TestAccUserApiKeyReplacement(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	resourceName := "octopusdeploy_user_api_key." + name
	purpose := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	replacementPurpose := purpose + " replacement"
	expires := testAccUserApiKeyExpiry(60)
	replacementExpiry := testAccUserApiKeyExpiry(90)

	var generated []string
	var values []string

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			{
				Config: testAccUserApiKeyConfig(name, purpose, expires, schemas.UserApiKeyActorTypeUser),
				Check: resource.ComposeTestCheckFunc(
					testAccRememberUserApiKey(resourceName, &generated, &values),
					testAccCheckUserApiKeyExists(resourceName),
				),
			},
			// The purpose is what the change is, so the key that the first
			// step generated has to be gone, along with the value that
			// authenticated with it.
			{
				Config: testAccUserApiKeyConfig(name, replacementPurpose, expires, schemas.UserApiKeyActorTypeUser),
				Check: resource.ComposeTestCheckFunc(
					testAccRememberUserApiKey(resourceName, &generated, &values),
					testAccCheckUserApiKeyExists(resourceName),
					testAccCheckUserApiKeyAbsent(name, &generated, 0),
					testAccCheckUserApiKeyValueReplaced(&values),
					resource.TestCheckResourceAttr(resourceName, "purpose", replacementPurpose),
				),
			},
			// An expiry is recorded with the key as well, so changing one
			// replaces the key rather than extending it.
			{
				Config: testAccUserApiKeyConfig(name, replacementPurpose, replacementExpiry, schemas.UserApiKeyActorTypeUser),
				Check: resource.ComposeTestCheckFunc(
					testAccRememberUserApiKey(resourceName, &generated, &values),
					testAccCheckUserApiKeyExists(resourceName),
					testAccCheckUserApiKeyAbsent(name, &generated, 1),
					resource.TestCheckResourceAttr(resourceName, "expires", replacementExpiry),
				),
			},
		},
	})
}

// The actor type a key carries separates the credentials of people from those
// of agents, and Octopus refuses a key for a person that is typed as an agent
// only when the user is an agent service account, so the attribute has to name
// one of the two types Octopus knows.
func TestAccUserApiKeyValidatesAttributes(t *testing.T) {
	t.Parallel()
	name := acctest.RandStringFromCharSet(10, acctest.CharSetAlpha)
	expires := testAccUserApiKeyExpiry(60)

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		Steps: []resource.TestStep{
			// Octopus answers its timestamps with a millisecond field and a
			// numeric offset, so an expiry written in any other form than
			// the one the state is kept in would replace the key on the
			// next plan.
			{
				Config:      testAccUserApiKeyConfig(name, "local zone", testAccUserApiKeyLocalExpiry, schemas.UserApiKeyActorTypeUser),
				ExpectError: regexp.MustCompile(`must\s+be\s+an\s+RFC\s+3339\s+timestamp\s+in\s+UTC`),
			},
			{
				Config:      testAccUserApiKeyConfig(name, "not a date", "the first of next year", schemas.UserApiKeyActorTypeUser),
				ExpectError: regexp.MustCompile(`must\s+be\s+an\s+RFC\s+3339\s+timestamp\s+in\s+UTC`),
			},
			{
				Config:      testAccUserApiKeyConfig(name, "an unknown actor", expires, "Robot"),
				ExpectError: regexp.MustCompile(`must\s+be\s+one\s+of`),
			},
			{
				Config:      testAccUserApiKeyConfigWithUserID(name, "", expires),
				ExpectError: regexp.MustCompile(`string\s+length\s+must\s+be\s+at\s+least`),
			},
			// Octopus refuses an expiry that has already passed, which the
			// provider reports rather than trying to work around.
			{
				Config:      testAccUserApiKeyConfig(name, "already expired", testAccUserApiKeyPastExpiry, schemas.UserApiKeyActorTypeUser),
				ExpectError: regexp.MustCompile(`Please\s+set\s+a\s+date\s+in\s+the\s+future`),
			},
		},
	})
}

func TestUserApiKeyPaths(t *testing.T) {
	require.Equal(t, "/api/users/Users-1/apikeys", userApiKeysPath("Users-1"))
	require.Equal(t, "/api/users/Users-1/apikeys/apikeys-8KgutjEQjDoASzht2sx3BqQ4ElM",
		userApiKeyPath("Users-1", "apikeys-8KgutjEQjDoASzht2sx3BqQ4ElM"))
}

func TestUserApiKeyCreateRequestBody(t *testing.T) {
	// An attribute that names nothing is left out of the request, which is how
	// Octopus is told to use the period and the actor type it is configured
	// with.
	request := userApiKeyCreateRequestBody(&schemas.UserApiKeyResourceModel{
		Purpose:   types.StringNull(),
		Expires:   types.StringNull(),
		ActorType: types.StringUnknown(),
	})
	require.Nil(t, request.Purpose)
	require.Nil(t, request.Expires)
	require.Nil(t, request.ActorType)

	purpose := "the purpose of the key"
	expires := "2030-01-01T00:00:00Z"
	actorType := schemas.UserApiKeyActorTypeAiAgent

	request = userApiKeyCreateRequestBody(&schemas.UserApiKeyResourceModel{
		Purpose:   types.StringValue(purpose),
		Expires:   types.StringValue(expires),
		ActorType: types.StringValue(actorType),
	})
	require.Equal(t, purpose, *request.Purpose)
	require.Equal(t, expires, *request.Expires)
	require.Equal(t, actorType, *request.ActorType)
}

func TestUserApiKeyTimestamp(t *testing.T) {
	// Octopus reports whole seconds with a millisecond field and a numeric
	// offset, which the provider reduces to the form an author wrote.
	reported := "2030-01-01T00:00:00.000+00:00"
	require.Equal(t, "2030-01-01T00:00:00Z", userApiKeyTimestamp(&reported).ValueString())

	offset := "2030-01-01T00:00:00.120+10:00"
	require.Equal(t, "2029-12-31T14:00:00Z", userApiKeyTimestamp(&offset).ValueString())

	require.True(t, userApiKeyTimestamp(nil).IsNull())

	// A timestamp this provider does not recognise is kept as it arrived,
	// because it is still what names when the key was created.
	unrecognised := "the first of next year"
	require.Equal(t, unrecognised, userApiKeyTimestamp(&unrecognised).ValueString())
}

func TestFlattenUserApiKey(t *testing.T) {
	created := "2026-12-21T05:51:14.926+00:00"
	expires := "2027-06-19T05:51:15.000+00:00"

	key := &userApiKey{
		ID:      "apikeys-8KgutjEQjDoASzht2sx3BqQ4ElM",
		Purpose: "Api access",
		UserID:  "Users-1",
		ApiKey: &userApiKeySecret{
			HasValue: true,
			Hint:     "API-AAAA",
		},
		Created:         &created,
		Expires:         &expires,
		IsLastUsedKnown: true,
		ActorType:       schemas.UserApiKeyActorTypeUser,
		AccessLevel:     "FullAccess",
	}

	var model schemas.UserApiKeyResourceModel
	flattenUserApiKey(key, &model)

	require.Equal(t, "apikeys-8KgutjEQjDoASzht2sx3BqQ4ElM", model.ID.ValueString())
	require.Equal(t, "Users-1", model.UserID.ValueString())
	require.Equal(t, "Api access", model.Purpose.ValueString())
	require.Equal(t, "API-AAAA", model.Hint.ValueString())
	require.Equal(t, "2026-12-21T05:51:14Z", model.Created.ValueString())
	require.Equal(t, "2027-06-19T05:51:15Z", model.Expires.ValueString())
	require.True(t, model.LastUsed.IsNull())
	require.True(t, model.IsLastUsedKnown.ValueBool())
	require.Equal(t, schemas.UserApiKeyActorTypeUser, model.ActorType.ValueString())
	require.Equal(t, "FullAccess", model.AccessLevel.ValueString())

	// The value of the key is not part of what Octopus reports, so it is left
	// to the model that was passed in.
	require.True(t, model.APIKey.IsNull())

	// A key reported without the sensitive value that carries its hint has no
	// hint to report.
	key.ApiKey = nil
	flattenUserApiKey(key, &model)
	require.True(t, model.Hint.IsNull())
}

func TestFlattenUserApiKeyForDataSource(t *testing.T) {
	created := "2026-12-21T05:51:14.926+00:00"

	value, diags := flattenUserApiKeyForDataSource(&userApiKey{
		ID:                "apikeys-8KgutjEQjDoASzht2sx3BqQ4ElM",
		Purpose:           "nightly build",
		UserID:            "Users-2",
		ApiKey:            &userApiKeySecret{HasValue: true, Hint: "API-QUMG"},
		Created:           &created,
		IsLastUsedKnown:   false,
		ActorType:         schemas.UserApiKeyActorTypeAiAgent,
		AccessLevel:       "FullAccess",
		LastUsedTimeStamp: nil,
	})
	require.False(t, diags.HasError())

	object, ok := value.(types.Object)
	require.True(t, ok)
	require.Equal(t, types.StringValue("apikeys-8KgutjEQjDoASzht2sx3BqQ4ElM"), object.Attributes()["id"])
	require.Equal(t, types.StringValue("Users-2"), object.Attributes()["user_id"])
	require.Equal(t, types.StringValue("nightly build"), object.Attributes()["purpose"])
	require.Equal(t, types.StringValue("API-QUMG"), object.Attributes()["hint"])
	require.Equal(t, types.StringValue("2026-12-21T05:51:14Z"), object.Attributes()["created"])
	require.Equal(t, types.BoolValue(false), object.Attributes()["is_last_used_timestamp_known"])
	require.True(t, object.Attributes()["last_used"].IsNull())
	require.True(t, object.Attributes()["expires"].IsNull())
}

func TestFilterUserApiKeys(t *testing.T) {
	keys := []*userApiKey{
		{ID: "apikeys-1", Purpose: "Octopus CLI"},
		{ID: "apikeys-2", Purpose: "Octopus CLI read only"},
		{ID: "apikeys-3", Purpose: "Nightly build"},
	}

	require.Len(t, filterUserApiKeys(keys, nil, "", ""), 3)

	// The purpose filter matches the whole purpose but ignores case, because
	// Octopus compares purposes case-insensitively.
	exact := filterUserApiKeys(keys, nil, "Octopus CLI", "")
	require.Len(t, exact, 1)
	require.Equal(t, "apikeys-1", exact[0].ID)

	caseInsensitive := filterUserApiKeys(keys, nil, "octopus cli", "")
	require.Len(t, caseInsensitive, 1)
	require.Equal(t, "apikeys-1", caseInsensitive[0].ID)

	// The partial name is a substring of the purpose.
	partial := filterUserApiKeys(keys, nil, "", "octopus")
	require.Len(t, partial, 2)

	byID := filterUserApiKeys(keys, []string{"apikeys-2", "apikeys-99"}, "", "")
	require.Len(t, byID, 1)
	require.Equal(t, "apikeys-2", byID[0].ID)

	require.Empty(t, filterUserApiKeys(keys, nil, "missing", ""))
}

func TestPageUserApiKeys(t *testing.T) {
	keys := []*userApiKey{
		{ID: "apikeys-1"},
		{ID: "apikeys-2"},
		{ID: "apikeys-3"},
	}

	require.Len(t, pageUserApiKeys(keys, 0, 0), 3)
	require.Len(t, pageUserApiKeys(keys, 1, 0), 2)
	require.Len(t, pageUserApiKeys(keys, 0, 2), 2)
	require.Len(t, pageUserApiKeys(keys, 2, 2), 1)
	require.Empty(t, pageUserApiKeys(keys, 5, 2))
}

func testAccCheckUserApiKeyExists(name string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		if rs.Primary.ID == "" {
			return fmt.Errorf("no ID is set")
		}

		key, err := getUserApiKey(octoClient, rs.Primary.Attributes["user_id"], rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("error retrieving user API key: %s", err)
		}

		if key == nil {
			return fmt.Errorf("no user API key with the ID %s", rs.Primary.ID)
		}

		return nil
	}
}

// A replacement leaves the key it replaces behind unless the provider revokes
// it, so the absence of that key is what shows the replacement was a
// replacement, and the state of the instance is the only place that is known.
func testAccCheckUserApiKeyAbsent(name string, ids *[]string, index int) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		if index >= len(*ids) {
			return fmt.Errorf("expected %d generated keys to have been recorded, got %d", index+1, len(*ids))
		}

		id := (*ids)[index]
		userID := s.RootModule().Resources["octopusdeploy_user."+name].Primary.ID

		keys, err := listUserApiKeys(octoClient, userID)
		if err != nil {
			return fmt.Errorf("error retrieving user API keys: %s", err)
		}

		for _, key := range keys {
			if key.ID == id {
				return fmt.Errorf("the user API key %s should have been deleted", id)
			}
		}

		return nil
	}
}

// The value of a generated key is the one thing Octopus never reports again, so
// a replacement that left the value alone would be a replacement that revoked
// nothing.
func testAccCheckUserApiKeyValueReplaced(values *[]string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if len(*values) < 2 {
			return fmt.Errorf("expected two generated keys to have been recorded, got %d", len(*values))
		}

		if (*values)[0] == (*values)[1] {
			return fmt.Errorf("the replacement key should have generated a different value")
		}

		return nil
	}
}

func testAccRememberUserApiKey(name string, ids *[]string, values *[]string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("not found: %s", name)
		}

		*ids = append(*ids, rs.Primary.ID)
		*values = append(*values, rs.Primary.Attributes["api_key"])

		return nil
	}
}

func testAccUserApiKeyImportStateIdFunc(resourceName string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return "", fmt.Errorf("not found: %s", resourceName)
		}

		return fmt.Sprintf("%s:%s", rs.Primary.Attributes["user_id"], rs.Primary.ID), nil
	}
}

func testAccUserApiKeyServiceAccountConfig(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_user" "%[1]s" {
  display_name  = "%[1]s"
  email_address = "%[1]s@example.com"
  is_active     = true
  is_service    = true
  username      = "%[1]s"
}
`, name)
}

func testAccUserApiKeyConfig(name string, purpose string, expires string, actorType string) string {
	return testAccUserApiKeyServiceAccountConfig(name) + fmt.Sprintf(`
resource "octopusdeploy_user_api_key" "%[1]s" {
  user_id    = octopusdeploy_user.%[1]s.id
  purpose    = "%[2]s"
  expires    = "%[3]s"
  actor_type = "%[4]s"
}
`, name, purpose, expires, actorType)
}

func testAccUserApiKeyConfigWithUserID(name string, userID string, expires string) string {
	return testAccUserApiKeyServiceAccountConfig(name) + fmt.Sprintf(`
resource "octopusdeploy_user_api_key" "%[1]s" {
  user_id = "%[2]s"
  expires = "%[3]s"
}
`, name, userID, expires)
}

func testAccUserApiKeyWithoutAttributesConfig(name string) string {
	return fmt.Sprintf(`
resource "octopusdeploy_user_api_key" "%[1]s" {
  user_id = octopusdeploy_user.%[1]s.id
}
`, name)
}
