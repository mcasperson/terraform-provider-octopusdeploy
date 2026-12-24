package octopusdeploy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/client"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/require"
)

// The empty role ARN is refused before Octopus is contacted, so no server is needed.
func TestAWSOIDCAccountFailedUpdateKeepsPriorState(t *testing.T) {
	prior := &terraform.InstanceState{
		ID: "Accounts-1",
		Attributes: map[string]string{
			"id":          "Accounts-1",
			"name":        "account",
			"description": "first",
			"role_arn":    "arn:aws:iam::123456789012:role/test",
			"space_id":    "Spaces-2",
		},
	}
	diff := &terraform.InstanceDiff{Attributes: map[string]*terraform.ResourceAttrDiff{
		"description": {Old: "first", New: "second"},
		"role_arn":    {Old: "arn:aws:iam::123456789012:role/test", New: ""},
	}}

	state, diags := resourceAmazonWebServicesOpenIDConnectAccount().Apply(context.Background(), prior, diff, &client.Client{})

	require.True(t, diags.HasError())
	require.Equal(t, "first", state.Attributes["description"])
}

func TestAWSOIDCAccountDelete(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		failed bool
	}{
		"already gone": {status: http.StatusNotFound},
		"refused":      {status: http.StatusBadRequest, failed: true},
	} {
		t.Run(name, func(t *testing.T) {
			var deleted string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.Method == http.MethodDelete {
					deleted = r.URL.Path
					w.WriteHeader(test.status)
					_, _ = w.Write([]byte(`{"ErrorMessage": "refused"}`))
					return
				}
				_, _ = w.Write([]byte(`{"Application": "Octopus Deploy", "Version": "2027.1.0", "Links": {}}`))
			}))
			defer server.Close()

			address, err := url.Parse(server.URL)
			require.NoError(t, err)
			octopus, err := client.NewClient(nil, address, "API-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", "Spaces-1")
			require.NoError(t, err)

			d := resourceAmazonWebServicesOpenIDConnectAccount().TestResourceData()
			d.SetId("Accounts-1")
			require.NoError(t, d.Set("space_id", "Spaces-2"))

			diags := resourceAmazonWebServicesOpenIDConnectAccountDelete(context.Background(), d, octopus)

			require.Equal(t, test.failed, diags.HasError())
			require.Equal(t, "/api/Spaces-2/accounts/Accounts-1", deleted)
		})
	}
}
