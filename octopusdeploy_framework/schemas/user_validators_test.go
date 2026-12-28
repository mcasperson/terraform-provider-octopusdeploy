package schemas

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func validateString(t *testing.T, v validator.String, value string) bool {
	t.Helper()
	resp := &validator.StringResponse{}
	v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("x"), ConfigValue: types.StringValue(value)}, resp)
	return resp.Diagnostics.HasError()
}

func TestUserPasswordStrongEnough(t *testing.T) {
	for _, tc := range []struct {
		password string
		strong   bool
	}{
		{"Password01!", true},
		{"Abcdefg1", true},  // 8 chars + digit + upper + lower = 4
		{"abcdefgh", false}, // only lower + 8 chars
		{"Abcdefgh", false}, // only upper + lower + 8 chars
		{"short1!", false},  // too short
		{"longpassword", false},
		{"Password", false}, // upper + lower + 8 chars only
		{"P@ssw0rd", true},
	} {
		if got := userPasswordStrongEnough(tc.password); got != tc.strong {
			t.Errorf("userPasswordStrongEnough(%q) = %v, want %v", tc.password, got, tc.strong)
		}
		if validateString(t, userPasswordValidator{}, tc.password) == tc.strong {
			t.Errorf("userPasswordValidator(%q) error presence mismatch, strong=%v", tc.password, tc.strong)
		}
	}
}

func TestUserUsernameValidator(t *testing.T) {
	for _, bad := range []string{"", "  ", " padded", "padded ", "all", "ALL", "Guest", "guest"} {
		if !validateString(t, userUsernameValidator{}, bad) {
			t.Errorf("username %q should be refused", bad)
		}
	}
	if validateString(t, userUsernameValidator{}, "adv-user_1") {
		t.Error("ordinary username should pass")
	}
}

func TestUserDisplayNameValidator(t *testing.T) {
	for _, bad := range []string{"", " ", " padded", "all", "All"} {
		if !validateString(t, userDisplayNameValidator{}, bad) {
			t.Errorf("display name %q should be refused", bad)
		}
	}
	if validateString(t, userDisplayNameValidator{}, "Adv User") {
		t.Error("ordinary display name should pass")
	}
}

func TestUserEmailValidator(t *testing.T) {
	for _, bad := range []string{"", " ", " padded@example.com", "not-an-email", "a@b@c", "Name <a@example.com>"} {
		if !validateString(t, userEmailValidator{}, bad) {
			t.Errorf("email %q should be refused", bad)
		}
	}
	if validateString(t, userEmailValidator{}, "user@example.com") {
		t.Error("ordinary email should pass")
	}
}
