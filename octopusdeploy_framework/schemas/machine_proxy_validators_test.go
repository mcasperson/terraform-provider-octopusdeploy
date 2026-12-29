package schemas

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/stretchr/testify/require"
)

func TestMachineProxyNameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"proxy":                  "none",
		"my proxy":               "none",
		strings.Repeat("x", 200): "none",
		"":                       "Blank Proxy Name",
		"   ":                    "Blank Proxy Name",
		"\n":                     "Blank Proxy Name",
		" proxy":                 "Padded Proxy Name",
		"proxy ":                 "Padded Proxy Name",
		"\nproxy":                "Padded Proxy Name",
		"proxy\n":                "Padded Proxy Name",
		strings.Repeat("x", 201): "Proxy Name Too Long",
		"all":                    "Reserved Proxy Name",
		"ALL":                    "Reserved Proxy Name",
		"All":                    "Reserved Proxy Name",
	} {
		resp := &validator.StringResponse{}
		machineProxyNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	machineProxyNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	machineProxyNameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("name"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestMachineProxyHostValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"proxy.test":             "none",
		"127.0.0.1":              "none",
		"proxy-1.internal":       "none",
		strings.Repeat("x", 200): "none",
		"":                       "Blank Proxy Host",
		"   ":                    "Blank Proxy Host",
		" proxy":                 "Padded Proxy Host",
		"proxy ":                 "Padded Proxy Host",
		strings.Repeat("x", 201): "Proxy Host Too Long",
		"http://proxy.test":      "Proxy Host With Protocol",
		"https://proxy.test":     "Proxy Host With Protocol",
		"proxy.test:8080":        "Proxy Host With Port",
		"proxy.test:0":           "Proxy Host With Port",
		"[::1]":                  "Proxy Host With Port", // the server's own regex rejects IPv6 literals too
		"my host":                "Proxy Host With Whitespace",
		"proxy\t.test":           "Proxy Host With Whitespace",
		"proxy.test\n":           "Padded Proxy Host", // the trim check runs before the whitespace check
		"proxy\u0000.test":       "Proxy Host With Whitespace",
	} {
		resp := &validator.StringResponse{}
		machineProxyHostValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("host"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	// Unknown and null values are answered by the framework at apply time, not here.
	resp := &validator.StringResponse{}
	machineProxyHostValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("host"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.StringResponse{}
	machineProxyHostValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("host"), ConfigValue: types.StringNull()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestMachineProxyUsernameValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"admin":         "none",
		"  admin  ":     "none", // Octopus does not trim the username, so it converges as written
		"DOMAIN\\user":  "none",
		"":              "Blank Proxy Username",
		"   ":           "Blank Proxy Username",
		"\n":            "Blank Proxy Username",
		"user@corp.com": "none",
	} {
		resp := &validator.StringResponse{}
		machineProxyUsernameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("username"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	resp := &validator.StringResponse{}
	machineProxyUsernameValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("username"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestMachineProxyPasswordValidator(t *testing.T) {
	for value, expected := range map[string]string{
		"secret":                 "none",
		"  secret  ":             "none",
		"":                       "Blank Proxy Password",
		"   ":                    "Blank Proxy Password",
		"\n\t":                   "Blank Proxy Password",
		"p@ss w0rd !":            "none",
		strings.Repeat("x", 200): "none",
	} {
		resp := &validator.StringResponse{}
		machineProxyPasswordValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("password"), ConfigValue: types.StringValue(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%q", value)
	}

	resp := &validator.StringResponse{}
	machineProxyPasswordValidator{}.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("password"), ConfigValue: types.StringUnknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}

func TestMachineProxyPortValidator(t *testing.T) {
	for value, expected := range map[int32]string{
		1:      "none",
		80:     "none",
		8080:   "none",
		65535:  "none",
		0:      "Invalid Proxy Port",
		-1:     "Invalid Proxy Port",
		65536:  "Invalid Proxy Port",
		100000: "Invalid Proxy Port",
		-65536: "Invalid Proxy Port",
	} {
		resp := &validator.Int32Response{}
		machineProxyPortValidator{}.ValidateInt32(context.Background(), validator.Int32Request{Path: path.Root("port"), ConfigValue: types.Int32Value(value)}, resp)
		actual := "none"
		if resp.Diagnostics.HasError() {
			actual = resp.Diagnostics[0].Summary()
		}
		require.Equal(t, expected, actual, "%d", value)
	}

	resp := &validator.Int32Response{}
	machineProxyPortValidator{}.ValidateInt32(context.Background(), validator.Int32Request{Path: path.Root("port"), ConfigValue: types.Int32Unknown()}, resp)
	require.False(t, resp.Diagnostics.HasError())
	resp = &validator.Int32Response{}
	machineProxyPortValidator{}.ValidateInt32(context.Background(), validator.Int32Request{Path: path.Root("port"), ConfigValue: types.Int32Null()}, resp)
	require.False(t, resp.Diagnostics.HasError())
}
