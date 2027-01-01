package octopusdeploy_framework

import (
	"fmt"
	"regexp"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/stretchr/testify/require"
)

// gitCommitSigningConfigurationHeld holds what the instance reported before the
// tests of this resource wrote to it. The instance has one git commit signing
// configuration and every space shares it, so these tests put it back the way
// they found it, which they can only do for the flag and for a key of their own:
// Octopus never reports a private key, so a key the instance already held when a
// test started cannot be written again.
var gitCommitSigningConfigurationHeld *gitCommitSigningConfiguration

// What Octopus reads out of the signing key these tests write. The key is a
// throwaway one made for these tests and holding nothing worth protecting, so
// its identity and its details are known before it is sent, and it never
// expires, so those details never change.
const (
	gitCommitSigningFixtureCommitterName  = "octopusdeploy-signing-fixture"
	gitCommitSigningFixtureCommitterEmail = "signing-fixture@example.com"
	gitCommitSigningFixtureKeyID          = "94769E8CB6008934"
	gitCommitSigningFixtureAlgorithm      = "RsaGeneral"
	gitCommitSigningFixtureKeyLength      = "2048"
)

const gitCommitSigningFixturePrivateKey = `-----BEGIN PGP PRIVATE KEY BLOCK-----

lQOYBGso8RYBCACpjywGHLkfdtuvqP1mvu56e2hCKUW7Dfk2tl49482VJQ223SWS
pGrZjWsLlBtnewYbNRRObPcAIGmllyI7FA2jajAIeMEcV2T3yQyaymOtt/BFCu28
oqoYXB9rayo5De0Hctz81EFRWTHOt6crBsUSgAtZj1RfQoc78qBa0QwwCOw4l5jI
WgQKsLFm9jgaYxCm0kOxQUtgyiRLPGCMWqPWV+pr8xbPI2w2AA97JIxJn99t1JHJ
G550Xw3pmRXTuHcTZKLz6tAv4BjC5lPByxqVftOIOiMw1fcbcg2oe/EEz1PObt6f
mt7FjcyXIIR+7eYJpMQOZvSQ1ANTJO+1aHhdABEBAAEAB/0QogOgCojwY2Dz2isY
Ep+4h8riPpk2sGK43BU3k1VTOEIgT5Du0c53eS4TLIau/9GesUtvfAnoyxqB92bm
DmFeHT2z/wshJBjlTlARuSEjuo5JFOQy+RlKxXKsP2QcxQHHlXFvIxp7Mo7hEoFF
W7x7mZruFfzL/BiMUrsp3Xrev+sUefeXH+3B6HjGHQDs1NEYd6fDnqpHd794PkXC
HxfKK4jJF1lKOicEL76jDYLZUqqmnHQk/xGU8lV/HtJhzBSPZBynl5J4q8Jn2FoP
2zM3jkh2HQ2uyAYaoxFonWTPIZUeuRV065XThUSGGVjVwG8AQ/bc9hIU5GhrKsWl
V3vTBADH58rQ03f08gzv781CNSLJ7MvYydxHQfHkItiJQ+jYdpRxbS5zuNAkeSg9
XV69Ttg9gzRCsaMFTz+bBBtH2pMXaFLm/+d3GSK1RDaJClclyWr0Br6lf0If+YDf
jShan5Fg2HH7zhwPLtHqH3/uAiRjdLUwKr8t5hH3nu2RQqsatwQA2SN2WQoNtrN1
rRE6ZoITK0kcQ2QRrqdPEINFWE5S799ZYQnA1RDP/Rf+ytE5l0Aqpb+F257drE4D
6/kJjFnMeSeRc0dyt5EZbJ3DV0FQkOq7nCqo3IUMwpr06i94Z5eNkSY6oJi1olCx
QDJwALES/SsPlp0CdzuosAHmEA6LwYsEAJ/FGPuRQiqbIKOEgkyrFM7TAT3N22n2
uLZ6rSNPaj3Qv4Qp6Qfq15E2oCZRnP6uL/E0u5s0axZzdwA95oQfAQvsxjg36414
yjcGHmm6N9XqfpYV+14nBQu3ATZFhp6DJx8FgeOCbo3AUZxJKnqdYc0hvQ1NWdLt
QxD+35gyPyy0MrC0O29jdG9wdXNkZXBsb3ktc2lnbmluZy1maXh0dXJlIDxzaWdu
aW5nLWZpeHR1cmVAZXhhbXBsZS5jb20+iQFRBBMBCgA7FiEEU2n5Opx9BS0W13Dc
lHaejLYAiTQFAmso8RYCGwMFCwkIBwICIgIGFQoJCAsCBBYCAwECHgcCF4AACgkQ
lHaejLYAiTTn/QgAnpTD1VOM38LbRqSHsPHBTn8Y11uXdWr+BYF36gZbMqZY+5w4
S+rE6Ix3obQrjtszAJlhVhYEVXInMvbEBTzxiW+a5RLmdU9ce56RxiyUD8z2av4U
TlsYxxdmJiv+iCpxx85J7b0+FHvy9x2G+qcJHlNffuJQYniNXnI2PBsKQQ145084
v/uzlU31hRHtgWRQUg5my9w9RB6+RnZ0VGM5jgG+c6NSVJnPxeNcgNgxRM8Qn89Q
aCVtZoCX8z1bzuGwOKzX5SCHhkAjqkIYfkjTFi2VW3ERodFfdntyXT+KIqUdu7pz
VHDwNdHrePSbxkT6ys2s1ZknfIwXiDvVM3Q94w==
=p5cM
-----END PGP PRIVATE KEY BLOCK-----`

// The instance holds one git commit signing configuration, so these tests write
// it and put it back at the end of each one.
func TestAccGitCommitSigningConfiguration(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resourceName := "octopusdeploy_git_commit_signing_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig: testAccSnapshotGitCommitSigningConfiguration,
				Config:    testAccGitCommitSigningConfigurationConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(false),
					testAccCheckGitCommitSigningConfigurationKey(""),
					resource.TestCheckResourceAttr(resourceName, "id", schemas.GitCommitSigningConfigurationID),
					resource.TestCheckResourceAttr(resourceName, "add_co_author_trailer", "false"),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "false"),
					// Octopus reads the details of a key from the key
					// and reports none of them when it holds no key,
					// so the state holds nothing for them either.
					resource.TestCheckNoResourceAttr(resourceName, "committer_name"),
					resource.TestCheckNoResourceAttr(resourceName, "committer_email"),
					resource.TestCheckNoResourceAttr(resourceName, "key_id"),
					resource.TestCheckNoResourceAttr(resourceName, "algorithm"),
					resource.TestCheckNoResourceAttr(resourceName, "key_length"),
					resource.TestCheckNoResourceAttr(resourceName, "created"),
					resource.TestCheckNoResourceAttr(resourceName, "expires"),
				),
			},
			// The imported state is everything Octopus reports, which is
			// everything this resource holds apart from a private key it
			// never reports.
			{
				ResourceName:            resourceName,
				ImportState:             true,
				ImportStateId:           schemas.GitCommitSigningConfigurationID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"signing_key"},
			},
			// Octopus writes the flag every request names, because it
			// requires one.
			{
				Config: testAccGitCommitSigningConfigurationConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					resource.TestCheckResourceAttr(resourceName, "add_co_author_trailer", "true"),
				),
			},
		},
	})
}

// A key written to Octopus becomes the committer of its commits, and everything
// this resource reports of that key is what Octopus read out of it.
func TestAccGitCommitSigningConfigurationSigningKey(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resourceName := "octopusdeploy_git_commit_signing_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				// A key already held by the instance cannot be put back
				// once this test replaces it, because Octopus never
				// reports one, so the test that writes a key runs only
				// on an instance that holds none.
				PreConfig: func() {
					testAccSnapshotGitCommitSigningConfiguration()

					if gitCommitSigningConfigurationHeld.HasSigningKey {
						t.Skip("the instance holds a signing key that these tests cannot put back")
					}
				},
				Config: testAccGitCommitSigningConfigurationSigningKeyConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(false),
					testAccCheckGitCommitSigningConfigurationKey(gitCommitSigningFixtureKeyID),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "true"),
					resource.TestCheckResourceAttr(resourceName, "committer_name", gitCommitSigningFixtureCommitterName),
					resource.TestCheckResourceAttr(resourceName, "committer_email", gitCommitSigningFixtureCommitterEmail),
					resource.TestCheckResourceAttr(resourceName, "key_id", gitCommitSigningFixtureKeyID),
					resource.TestCheckResourceAttr(resourceName, "algorithm", gitCommitSigningFixtureAlgorithm),
					resource.TestCheckResourceAttr(resourceName, "key_length", gitCommitSigningFixtureKeyLength),
					// The date the key was made is read from the key,
					// and a key that never expires is reported with no
					// expiry at all.
					resource.TestCheckResourceAttrSet(resourceName, "created"),
					resource.TestCheckNoResourceAttr(resourceName, "expires"),
				),
			},
			// A configuration that keeps naming the key it wrote is not
			// sent that key again, so a change to the flag alone leaves
			// the key of the instance where it is, and the state keeps
			// naming the key because Octopus reports none.
			{
				Config: testAccGitCommitSigningConfigurationSigningKeyConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					testAccCheckGitCommitSigningConfigurationKey(gitCommitSigningFixtureKeyID),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "true"),
					resource.TestCheckResourceAttr(resourceName, "key_id", gitCommitSigningFixtureKeyID),
					resource.TestCheckResourceAttr(resourceName, "add_co_author_trailer", "true"),
				),
			},
			// A key this resource wrote and a configuration no longer
			// names is a key the user asked to drop, which Octopus does
			// by taking the committer and the details of the key with
			// it.
			{
				Config: testAccGitCommitSigningConfigurationConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationKey(""),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "false"),
					resource.TestCheckNoResourceAttr(resourceName, "committer_name"),
					resource.TestCheckNoResourceAttr(resourceName, "committer_email"),
					resource.TestCheckNoResourceAttr(resourceName, "key_id"),
					resource.TestCheckNoResourceAttr(resourceName, "algorithm"),
					resource.TestCheckNoResourceAttr(resourceName, "key_length"),
					resource.TestCheckNoResourceAttr(resourceName, "created"),
					resource.TestCheckNoResourceAttr(resourceName, "expires"),
				),
			},
		},
	})
}

// A key this resource never wrote is one it is told nothing about, so it is
// reported through the details Octopus read from it and left alone by every
// change of a configuration that names no key.
func TestAccGitCommitSigningConfigurationLeavesAnUnwrittenKeyAlone(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resourceName := "octopusdeploy_git_commit_signing_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				// The key of this step is one the instance made itself,
				// so its ID is not known here, and a key the tests found
				// already held cannot be put back afterwards.
				PreConfig: func() {
					testAccSnapshotGitCommitSigningConfiguration()

					if gitCommitSigningConfigurationHeld.HasSigningKey {
						t.Skip("the instance holds a signing key that these tests cannot put back")
					}

					testAccGenerateGitCommitSigningKey()
				},
				Config: testAccGitCommitSigningConfigurationConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(false),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "true"),
					resource.TestCheckResourceAttrSet(resourceName, "key_id"),
					resource.TestCheckResourceAttrSet(resourceName, "committer_name"),
					// The state holds no key of its own, because all it
					// was told of this one is what Octopus reported.
					resource.TestCheckNoResourceAttr(resourceName, "signing_key"),
				),
			},
			// Changing the flag writes the flag and says nothing about
			// the key, which is how a key the resource did not write
			// survives it.
			{
				Config: testAccGitCommitSigningConfigurationConfig(true),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(true),
					testAccCheckGitCommitSigningConfigurationHoldsKey(),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "true"),
					resource.TestCheckResourceAttrSet(resourceName, "key_id"),
				),
			},
		},
	})
}

// Octopus reads a private key out of what it is given and signs something with
// it before it stores it, so a value it cannot use is refused by Octopus and
// leaves the configuration of the instance as it was.
func TestAccGitCommitSigningConfigurationRefusesAnUnusableKey(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				PreConfig:   testAccSnapshotGitCommitSigningConfiguration,
				Config:      testAccGitCommitSigningConfigurationUnusableKeyConfig(),
				ExpectError: regexp.MustCompile(`(?i)can.t\s+find\s+signing\s+key\s+in\s+key\s+ring`),
			},
		},
	})
}

// Octopus requires a value for the trailer flag with every request, so a
// configuration naming no flag at all is written the flag the instance already
// holds, which is what an instance imported with a flag of its own is left with.
func TestAccGitCommitSigningConfigurationKeepsAnUnnamedFlag(t *testing.T) {
	parallelExclusive(t, "git_commit_signing_configuration")
	resourceName := "octopusdeploy_git_commit_signing_configuration.acceptance"

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { TestAccPreCheck(t) },
		ProtoV6ProviderFactories: ProtoV6ProviderFactories(),
		CheckDestroy:             testAccCheckGitCommitSigningConfigurationRestored,
		Steps: []resource.TestStep{
			{
				// The first step writes nothing the instance was not
				// already holding, so the state reports the flag of the
				// instance as it was found.
				PreConfig: testAccSnapshotGitCommitSigningConfiguration,
				Config:    testAccGitCommitSigningConfigurationFlaglessConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationUnchanged(),
					resource.TestCheckResourceAttrWith(resourceName, "add_co_author_trailer", func(value string) error {
						if gitCommitSigningConfigurationHeld == nil {
							return fmt.Errorf("the git commit signing configuration of the instance was never captured, so the state cannot be compared with it")
						}

						held := fmt.Sprintf("%t", gitCommitSigningConfigurationHeld.AddCoAuthorTrailer)

						if value != held {
							return fmt.Errorf("the state should hold the flag the instance held, %q, but holds %q", held, value)
						}

						return nil
					}),
					resource.TestCheckResourceAttr(resourceName, "has_signing_key", "false"),
				),
			},
			// Naming a flag writes it, and a configuration that stops
			// naming one keeps what this resource holds rather than
			// settling on a value of the provider's own.
			{
				Config: testAccGitCommitSigningConfigurationConfig(false),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(false),
					resource.TestCheckResourceAttr(resourceName, "add_co_author_trailer", "false"),
				),
			},
			{
				Config: testAccGitCommitSigningConfigurationFlaglessConfig(),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckGitCommitSigningConfigurationFlag(false),
					resource.TestCheckResourceAttr(resourceName, "add_co_author_trailer", "false"),
				),
			},
		},
	})
}

func TestGitCommitSigningConfigurationPath(t *testing.T) {
	require.Equal(t, "/api/configuration/git-commit-signing", gitCommitSigningConfigurationPath())
}

func TestGitCommitSigningConfigurationRequest(t *testing.T) {
	// A configuration naming a key asks Octopus to store that key, and
	// always names the flag, which Octopus requires.
	request := gitCommitSigningConfigurationRequest(nil, &schemas.GitCommitSigningConfigurationResourceModel{
		AddCoAuthorTrailer: types.BoolValue(false),
		SigningKey:         types.StringValue(gitCommitSigningFixturePrivateKey),
	})

	require.False(t, request.AddCoAuthorTrailer)
	require.NotNil(t, request.SigningKey)
	require.True(t, request.SigningKey.HasValue)
	require.Equal(t, gitCommitSigningFixturePrivateKey, *request.SigningKey.NewValue)

	// A configuration naming no key at all says nothing about the key,
	// which is how the key of the instance is left where it is.
	request = gitCommitSigningConfigurationRequest(nil, &schemas.GitCommitSigningConfigurationResourceModel{
		AddCoAuthorTrailer: types.BoolValue(true),
		SigningKey:         types.StringNull(),
	})

	require.True(t, request.AddCoAuthorTrailer)
	require.Nil(t, request.SigningKey)

	// The same is true of a change that names no key and was written one,
	// because a key Octopus never reported is not one this resource wrote.
	request = gitCommitSigningConfigurationRequest(
		&schemas.GitCommitSigningConfigurationResourceModel{SigningKey: types.StringNull()},
		&schemas.GitCommitSigningConfigurationResourceModel{
			AddCoAuthorTrailer: types.BoolValue(true),
			SigningKey:         types.StringNull(),
		},
	)

	require.Nil(t, request.SigningKey)

	// A key this resource wrote that drops out of the configuration is sent
	// as the key to drop, which is a value of no value at all.
	request = gitCommitSigningConfigurationRequest(
		&schemas.GitCommitSigningConfigurationResourceModel{SigningKey: types.StringValue(gitCommitSigningFixturePrivateKey)},
		&schemas.GitCommitSigningConfigurationResourceModel{
			AddCoAuthorTrailer: types.BoolValue(true),
			SigningKey:         types.StringNull(),
		},
	)

	require.NotNil(t, request.SigningKey)
	require.False(t, request.SigningKey.HasValue)
	require.Nil(t, request.SigningKey.NewValue)

	// Octopus refuses an empty private key, so an empty value is sent as
	// what it asks for instead, which is the key gone.
	request = gitCommitSigningConfigurationRequest(
		&schemas.GitCommitSigningConfigurationResourceModel{SigningKey: types.StringValue(gitCommitSigningFixturePrivateKey)},
		&schemas.GitCommitSigningConfigurationResourceModel{
			AddCoAuthorTrailer: types.BoolValue(false),
			SigningKey:         types.StringValue(""),
		},
	)

	require.False(t, request.AddCoAuthorTrailer)
	require.NotNil(t, request.SigningKey)
	require.False(t, request.SigningKey.HasValue)

	// Writing a key over the key a resource holds is one request naming the
	// new key, because Octopus replaces a key with the one a request carries.
	request = gitCommitSigningConfigurationRequest(
		&schemas.GitCommitSigningConfigurationResourceModel{SigningKey: types.StringValue(gitCommitSigningFixturePrivateKey)},
		&schemas.GitCommitSigningConfigurationResourceModel{
			AddCoAuthorTrailer: types.BoolValue(true),
			SigningKey:         types.StringValue("another key"),
		},
	)

	require.True(t, request.SigningKey.HasValue)
	require.Equal(t, "another key", *request.SigningKey.NewValue)
}

func TestFlattenGitCommitSigningConfiguration(t *testing.T) {
	// An instance that holds no key is reported with the flag it holds and
	// nothing else.
	model := &schemas.GitCommitSigningConfigurationResourceModel{}
	flattenGitCommitSigningConfiguration(&gitCommitSigningConfiguration{
		AddCoAuthorTrailer: true,
		HasSigningKey:      false,
	}, model)

	require.Equal(t, schemas.GitCommitSigningConfigurationID, model.ID.ValueString())
	require.True(t, model.AddCoAuthorTrailer.ValueBool())
	require.False(t, model.HasSigningKey.ValueBool())
	require.True(t, model.CommitterName.IsNull())
	require.True(t, model.CommitterEmail.IsNull())
	require.True(t, model.KeyID.IsNull())
	require.True(t, model.Algorithm.IsNull())
	require.True(t, model.KeyLength.IsNull())
	require.True(t, model.Created.IsNull())
	require.True(t, model.Expires.IsNull())

	// Everything a key is read into is reported, apart from the key itself,
	// which Octopus never reports and the model keeps as it was.
	model = &schemas.GitCommitSigningConfigurationResourceModel{
		SigningKey: types.StringValue(gitCommitSigningFixturePrivateKey),
	}
	flattenGitCommitSigningConfiguration(&gitCommitSigningConfiguration{
		AddCoAuthorTrailer: false,
		Algorithm:          gitCommitSigningStringPointer(gitCommitSigningFixtureAlgorithm),
		CommitterEmail:     gitCommitSigningStringPointer(gitCommitSigningFixtureCommitterEmail),
		CommitterName:      gitCommitSigningStringPointer(gitCommitSigningFixtureCommitterName),
		Created:            gitCommitSigningStringPointer("2026-12-21T09:27:50.000+00:00"),
		HasSigningKey:      true,
		KeyID:              gitCommitSigningStringPointer(gitCommitSigningFixtureKeyID),
		KeyLength:          gitCommitSigningIntPointer(2048),
	}, model)

	require.False(t, model.AddCoAuthorTrailer.ValueBool())
	require.True(t, model.HasSigningKey.ValueBool())
	require.Equal(t, gitCommitSigningFixtureCommitterName, model.CommitterName.ValueString())
	require.Equal(t, gitCommitSigningFixtureCommitterEmail, model.CommitterEmail.ValueString())
	require.Equal(t, gitCommitSigningFixtureKeyID, model.KeyID.ValueString())
	require.Equal(t, gitCommitSigningFixtureAlgorithm, model.Algorithm.ValueString())
	require.Equal(t, int64(2048), model.KeyLength.ValueInt64())
	require.Equal(t, "2026-12-21T09:27:50.000+00:00", model.Created.ValueString())
	// A key that never expires is reported with no expiry.
	require.True(t, model.Expires.IsNull())
	require.Equal(t, gitCommitSigningFixturePrivateKey, model.SigningKey.ValueString())
}

func TestFlattenGitCommitSigningConfigurationDataSource(t *testing.T) {
	// A key is reported through what Octopus read from it, and an instance
	// holding none reports nothing of one.
	data := flattenGitCommitSigningConfigurationDataSource(&gitCommitSigningConfiguration{
		AddCoAuthorTrailer: false,
		HasSigningKey:      false,
	})

	require.Equal(t, schemas.GitCommitSigningConfigurationID, data.ID.ValueString())
	require.False(t, data.AddCoAuthorTrailer.ValueBool())
	require.False(t, data.HasSigningKey.ValueBool())
	require.True(t, data.KeyID.IsNull())
	require.True(t, data.KeyLength.IsNull())

	data = flattenGitCommitSigningConfigurationDataSource(&gitCommitSigningConfiguration{
		AddCoAuthorTrailer: true,
		Algorithm:          gitCommitSigningStringPointer(gitCommitSigningFixtureAlgorithm),
		CommitterName:      gitCommitSigningStringPointer(gitCommitSigningFixtureCommitterName),
		Expires:            gitCommitSigningStringPointer("2027-12-21T09:22:14.000+00:00"),
		HasSigningKey:      true,
		KeyID:              gitCommitSigningStringPointer(gitCommitSigningFixtureKeyID),
		KeyLength:          gitCommitSigningIntPointer(4096),
	})

	require.True(t, data.AddCoAuthorTrailer.ValueBool())
	require.True(t, data.HasSigningKey.ValueBool())
	require.Equal(t, gitCommitSigningFixtureCommitterName, data.CommitterName.ValueString())
	require.Equal(t, "2027-12-21T09:22:14.000+00:00", data.Expires.ValueString())
	require.Equal(t, int64(4096), data.KeyLength.ValueInt64())
}

func gitCommitSigningStringPointer(value string) *string {
	return &value
}

func gitCommitSigningIntPointer(value int) *int {
	return &value
}

// testAccSnapshotGitCommitSigningConfiguration captures the configuration of the
// instance before a test writes to it, so that it can be put back afterwards.
func testAccSnapshotGitCommitSigningConfiguration() {
	if octoClient == nil {
		return
	}

	configuration, err := getGitCommitSigningConfiguration(octoClient)
	if err != nil {
		panic(fmt.Sprintf("unable to read the git commit signing configuration before changing it: %s", err))
	}

	gitCommitSigningConfigurationHeld = configuration
}

// testAccGenerateGitCommitSigningKey asks the instance to make a signing key of
// its own, which is how a test gets a key this resource never wrote and so is
// told nothing about.
func testAccGenerateGitCommitSigningKey() {
	if octoClient == nil {
		return
	}

	request := struct {
		Name  string `json:"Name"`
		Email string `json:"Email"`
	}{
		Name:  gitCommitSigningFixtureCommitterName,
		Email: gitCommitSigningFixtureCommitterEmail,
	}

	_, err := newclient.Post[gitCommitSigningConfiguration](octoClient.HttpSession(), gitCommitSigningConfigurationPath()+"/generate-key", request)
	if err != nil {
		panic(fmt.Sprintf("unable to generate a signing key for the instance: %s", err))
	}
}

// testAccCheckGitCommitSigningConfigurationHoldsKey asks the instance whether it
// still signs its commits with a key of its own, whatever that key turned out to
// be.
func testAccCheckGitCommitSigningConfigurationHoldsKey() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getGitCommitSigningConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving git commit signing configuration: %s", err)
		}

		if !configuration.HasSigningKey {
			return fmt.Errorf("the git commit signing configuration should still hold a signing key, but holds none")
		}

		return nil
	}
}

// testAccCheckGitCommitSigningConfigurationUnchanged asks the instance whether it
// still holds what it was captured as holding before a test wrote to it.
func testAccCheckGitCommitSigningConfigurationUnchanged() resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		if gitCommitSigningConfigurationHeld == nil {
			return fmt.Errorf("the git commit signing configuration of the instance was never captured, so it cannot be compared")
		}

		configuration, err := getGitCommitSigningConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving git commit signing configuration: %s", err)
		}

		if diff := gitCommitSigningConfigurationDifference(gitCommitSigningConfigurationHeld, configuration); diff != "" {
			return fmt.Errorf("the git commit signing configuration should not have changed: %s", diff)
		}

		return nil
	}
}

// testAccCheckGitCommitSigningConfigurationRestored puts the configuration of the
// instance back the way it was captured, which it can do for the flag always and
// for a key only when there was none to begin with.
func testAccCheckGitCommitSigningConfigurationRestored(_ *terraform.State) error {
	if gitCommitSigningConfigurationHeld == nil {
		return fmt.Errorf("the git commit signing configuration of the instance was never captured, so it cannot be restored")
	}

	if gitCommitSigningConfigurationHeld.HasSigningKey {
		return fmt.Errorf("the git commit signing configuration of the instance held a signing key, which cannot be put back")
	}

	request := &gitCommitSigningConfiguration{
		AddCoAuthorTrailer: gitCommitSigningConfigurationHeld.AddCoAuthorTrailer,
		// The instance held no key, so any key a test wrote is asked
		// for by name as the one to drop.
		SigningKey: &gitCommitSigningSensitiveValue{},
	}

	if _, err := modifyGitCommitSigningConfiguration(octoClient, request); err != nil {
		return fmt.Errorf("error restoring the git commit signing configuration: %s", err)
	}

	configuration, err := getGitCommitSigningConfiguration(octoClient)
	if err != nil {
		return fmt.Errorf("error retrieving git commit signing configuration: %s", err)
	}

	if diff := gitCommitSigningConfigurationDifference(gitCommitSigningConfigurationHeld, configuration); diff != "" {
		return fmt.Errorf("the git commit signing configuration was not restored: %s", diff)
	}

	return nil
}

// gitCommitSigningConfigurationDifference reports how an instance differs from
// what it was captured as, which is everything Octopus reports about it.
func gitCommitSigningConfigurationDifference(expected *gitCommitSigningConfiguration, actual *gitCommitSigningConfiguration) string {
	difference := ""

	if expected.AddCoAuthorTrailer != actual.AddCoAuthorTrailer {
		difference += fmt.Sprintf(" add_co_author_trailer should be %t but is %t,", expected.AddCoAuthorTrailer, actual.AddCoAuthorTrailer)
	}

	if expected.HasSigningKey != actual.HasSigningKey {
		difference += fmt.Sprintf(" has_signing_key should be %t but is %t,", expected.HasSigningKey, actual.HasSigningKey)
	}

	difference += gitCommitSigningConfigurationStringDifference("key_id", expected.KeyID, actual.KeyID)

	return difference
}

func gitCommitSigningConfigurationStringDifference(name string, expected *string, actual *string) string {
	if expected == nil && actual == nil {
		return ""
	}

	if expected == nil || actual == nil {
		return fmt.Sprintf(" %s should be %v but is %v,", name, expected, actual)
	}

	if *expected != *actual {
		return fmt.Sprintf(" %s should be %s but is %s,", name, *expected, *actual)
	}

	return ""
}

// testAccCheckGitCommitSigningConfigurationFlag asks the instance what it holds
// for the co-author trailer of its commits.
func testAccCheckGitCommitSigningConfigurationFlag(expected bool) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getGitCommitSigningConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving git commit signing configuration: %s", err)
		}

		if configuration.AddCoAuthorTrailer != expected {
			return fmt.Errorf("the git commit signing configuration should hold add_co_author_trailer %t, but holds %t", expected, configuration.AddCoAuthorTrailer)
		}

		return nil
	}
}

// testAccCheckGitCommitSigningConfigurationKey asks the instance what key it
// signs its commits with, where no key at all is the empty string.
func testAccCheckGitCommitSigningConfigurationKey(keyID string) resource.TestCheckFunc {
	return func(_ *terraform.State) error {
		configuration, err := getGitCommitSigningConfiguration(octoClient)
		if err != nil {
			return fmt.Errorf("error retrieving git commit signing configuration: %s", err)
		}

		held := ""
		if configuration.KeyID != nil {
			held = *configuration.KeyID
		}

		if (configuration.HasSigningKey && keyID == "") || (!configuration.HasSigningKey && keyID != "") {
			return fmt.Errorf("the git commit signing configuration should hold the key %q, but holds %q", keyID, held)
		}

		if keyID != "" && held != keyID {
			return fmt.Errorf("the git commit signing configuration should hold the key %q, but holds %q", keyID, held)
		}

		return nil
	}
}

func testAccGitCommitSigningConfigurationFlaglessConfig() string {
	return `
resource "octopusdeploy_git_commit_signing_configuration" "acceptance" {}
`
}

func testAccGitCommitSigningConfigurationConfig(addCoAuthorTrailer bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_git_commit_signing_configuration" "acceptance" {
  add_co_author_trailer = %t
}
`, addCoAuthorTrailer)
}

func testAccGitCommitSigningConfigurationSigningKeyConfig(addCoAuthorTrailer bool) string {
	return fmt.Sprintf(`
resource "octopusdeploy_git_commit_signing_configuration" "acceptance" {
  add_co_author_trailer = %t

  signing_key = <<-KEY
%s
KEY
}
`, addCoAuthorTrailer, gitCommitSigningFixturePrivateKey)
}

func testAccGitCommitSigningConfigurationUnusableKeyConfig() string {
	return `
resource "octopusdeploy_git_commit_signing_configuration" "acceptance" {
  signing_key = "not a signing key at all"
}
`
}

func testAccGitCommitSigningConfigurationDataSourceConfig() string {
	return `
data "octopusdeploy_git_commit_signing_configuration" "acceptance" {
  depends_on = [octopusdeploy_git_commit_signing_configuration.acceptance]
}
`
}
