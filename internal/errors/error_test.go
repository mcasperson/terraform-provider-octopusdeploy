package errors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/core"
	"github.com/OctopusDeploy/go-octopusdeploy/v2/pkg/newclient"
	"github.com/OctopusDeploy/terraform-provider-octopusdeploy/octopusdeploy_framework/schemas"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/stretchr/testify/require"
)

func TestProcessApiErrorV2(t *testing.T) {
	notFound := &core.APIError{StatusCode: http.StatusNotFound}
	for name, test := range map[string]struct {
		err              error
		reported, exists bool
	}{
		"no error":         {nil, false, true},
		"missing":          {notFound, false, false},
		"wrapped missing":  {fmt.Errorf("reading: %w", notFound), false, false},
		"server error":     {&core.APIError{StatusCode: http.StatusInternalServerError}, true, true},
		"unknown status":   {&core.APIError{}, true, true},
		"connection error": {errors.New("connection refused"), true, true},
	} {
		t.Run(name, func(t *testing.T) {
			state := tfsdk.State{
				Schema: schema.Schema{Attributes: map[string]schema.Attribute{"id": schema.StringAttribute{Computed: true}}},
				Raw: tftypes.NewValue(tftypes.Object{AttributeTypes: map[string]tftypes.Type{"id": tftypes.String}},
					map[string]tftypes.Value{"id": tftypes.NewValue(tftypes.String, "Things-1")}),
			}
			resp := &resource.ReadResponse{State: state}

			err := ProcessApiErrorV2(context.Background(), resp, schemas.ResourceModel{ID: types.StringValue("Things-1")}, test.err, "thing")

			if test.reported {
				require.Equal(t, test.err, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, test.exists, !resp.State.Raw.IsNull())
		})
	}
}

func TestErrorBodyHTTPClient(t *testing.T) {
	status := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	defer server.Close()
	address, err := url.Parse(server.URL)
	require.NoError(t, err)
	session := &newclient.HttpSession{BaseURL: address, HttpClient: NewErrorBodyHTTPClient(&http.Client{})}

	status = http.StatusServiceUnavailable
	_, err = newclient.Get[map[string]any](session, "/api/things/Things-1")
	require.ErrorContains(t, err, "GET /api/things/Things-1 was answered with status 503 (Service Unavailable)")
	require.False(t, IsNotFound(err))
	require.ErrorContains(t, newclient.Delete(session, "/api/things/Things-1"), "503")

	status = http.StatusNotFound
	_, err = newclient.Get[map[string]any](session, "/api/things/Things-1")
	require.True(t, IsNotFound(err))

	// An empty answer to a successful request is not a failure
	status = http.StatusOK
	require.NoError(t, newclient.Delete(session, "/api/things/Things-1"))
}
