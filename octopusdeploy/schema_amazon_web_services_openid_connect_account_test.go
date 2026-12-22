package octopusdeploy

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/stretchr/testify/require"
)

func TestExpandAmazonWebServicesOpenIDConnectAccountRejectsEmptyRoleArn(t *testing.T) {
	data := schema.TestResourceDataRaw(t, getAmazonWebServicesOpenIDConnectAccountSchema(), map[string]interface{}{
		"name":     "an AWS OIDC account",
		"role_arn": "",
	})

	account, err := expandAmazonWebServicesOpenIDConnectAccount(data)
	require.Error(t, err)
	require.Nil(t, account)
}

func TestExpandAmazonWebServicesOpenIDConnectAccount(t *testing.T) {
	data := schema.TestResourceDataRaw(t, getAmazonWebServicesOpenIDConnectAccountSchema(), map[string]interface{}{
		"name":             "an AWS OIDC account",
		"role_arn":         "arn:aws:iam::123456789012:role/octopus-example",
		"region":           "us-east-1",
		"session_duration": "7200",
	})

	account, err := expandAmazonWebServicesOpenIDConnectAccount(data)
	require.NoError(t, err)
	require.Equal(t, "an AWS OIDC account", account.GetName())
	require.Equal(t, "arn:aws:iam::123456789012:role/octopus-example", account.RoleArn)
	require.Equal(t, "us-east-1", account.Region)
	require.Equal(t, "7200", account.SessionDuration)
}
