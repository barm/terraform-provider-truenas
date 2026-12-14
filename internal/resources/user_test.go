package resources

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/deevus/terraform-provider-truenas/internal/services"
	truenas "github.com/deevus/truenas-go"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func testUser() *truenas.User {
	return &truenas.User{
		ID: 70, UID: 1001, Username: "brian", FullName: "Brian", Home: "/var/empty",
		Shell: "/usr/sbin/nologin", GroupID: 41, Groups: []int64{}, PasswordDisabled: true,
		SudoCommands: []string{}, SudoCommandsNopasswd: []string{},
	}
}

// userModel returns the plan for brian (UID 1001, existing primary group 41,
// password disabled). With id set, it is the matching state.
func userModel(id string) UserResourceModel {
	m := UserResourceModel{
		ID:                   types.StringNull(),
		UID:                  types.Int64Value(1001),
		Username:             types.StringValue("brian"),
		FullName:             types.StringValue("Brian"),
		Email:                types.StringNull(),
		Password:             types.StringNull(),
		PasswordDisabled:     types.BoolValue(true),
		GroupID:              types.Int64Value(41),
		GroupCreate:          types.BoolValue(false),
		Groups:               int64sToSet(nil),
		Home:                 types.StringUnknown(),
		HomeCreate:           types.BoolValue(false),
		HomeMode:             types.StringNull(),
		Shell:                types.StringValue("/usr/sbin/nologin"),
		SMB:                  types.BoolValue(false),
		SSHPasswordEnabled:   types.BoolValue(false),
		SSHPubKey:            types.StringNull(),
		Locked:               types.BoolValue(false),
		SudoCommands:         stringsToList(nil),
		SudoCommandsNopasswd: stringsToList(nil),
	}
	if id != "" {
		m.ID = types.StringValue(id)
		m.Home = types.StringValue("/var/empty")
	}
	return m
}

func userResource(svc *truenas.MockUserService) *UserResource {
	return &UserResource{BaseResource: BaseResource{services: &services.TrueNASServices{User: svc}}}
}

func TestUserResource_Basics(t *testing.T) {
	testMetadata(t, NewUserResource(), "truenas_user")
	testConfigure(t, NewUserResource)
	s := resourceSchemaOf(t, NewUserResource())
	if !s.Attributes["password"].IsSensitive() {
		t.Error("expected password to be sensitive")
	}
}

func TestUserResource_ValidateConfig(t *testing.T) {
	tests := []struct {
		name        string
		groupID     types.Int64
		groupCreate types.Bool
		wantErr     bool
	}{
		{"existing group", types.Int64Value(41), types.BoolValue(false), false},
		{"group_create", types.Int64Null(), types.BoolValue(true), false},
		{"group_create unset is false", types.Int64Value(41), types.BoolNull(), false},
		{"both", types.Int64Value(41), types.BoolValue(true), true},
		{"neither", types.Int64Null(), types.BoolValue(false), true},
		{"neither, group_create unset", types.Int64Null(), types.BoolNull(), true},
		{"unknown group id", types.Int64Unknown(), types.BoolValue(false), false},
		{"unknown group_create", types.Int64Null(), types.BoolUnknown(), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := userModel("")
			cfg.Home = types.StringNull()
			cfg.GroupID, cfg.GroupCreate = tt.groupID, tt.groupCreate
			diags := doValidateConfig(t, NewUserResource().(*UserResource), cfg)
			if diags.HasError() != tt.wantErr {
				t.Errorf("wantErr=%v, got %v", tt.wantErr, diags)
			}
		})
	}
}

func TestUserResource_Create(t *testing.T) {
	var got truenas.CreateUserOpts
	r := userResource(&truenas.MockUserService{
		CreateFunc: func(ctx context.Context, opts truenas.CreateUserOpts) (*truenas.User, error) {
			got = opts
			return testUser(), nil
		},
	})

	resp := doCreate(t, r, userModel(""))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	want := truenas.CreateUserOpts{
		Username: "brian", FullName: "Brian", UID: 1001, PasswordDisabled: true, Group: 41,
		Groups: []int64{}, Shell: "/usr/sbin/nologin", SudoCommands: []string{}, SudoCommandsNopasswd: []string{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected opts\n%+v\ngot\n%+v", want, got)
	}
	state := getState[UserResourceModel](t, resp.State)
	if state.ID.ValueString() != "70" || state.Home.ValueString() != "/var/empty" || state.GroupCreate.ValueBool() {
		t.Errorf("unexpected state %+v", state)
	}
}

func TestUserResource_Create_AllFields(t *testing.T) {
	var got truenas.CreateUserOpts
	r := userResource(&truenas.MockUserService{
		CreateFunc: func(ctx context.Context, opts truenas.CreateUserOpts) (*truenas.User, error) {
			got = opts
			u := testUser()
			u.Email, u.SSHPubKey, u.Home, u.SMB = "b@example.com", "ssh-ed25519 AAAA", "/mnt/tank/home/brian", true
			return u, nil
		},
	})

	plan := userModel("")
	plan.UID = types.Int64Unknown()
	plan.GroupID = types.Int64Unknown()
	plan.GroupCreate = types.BoolValue(true)
	plan.Email = types.StringValue("b@example.com")
	plan.Password = types.StringValue("hunter2xyz")
	plan.PasswordDisabled = types.BoolValue(false)
	plan.Home = types.StringValue("/mnt/tank/home")
	plan.HomeCreate = types.BoolValue(true)
	plan.HomeMode = types.StringValue("700")
	plan.Shell = types.StringUnknown()
	plan.SMB = types.BoolValue(true)
	plan.SSHPubKey = types.StringValue("ssh-ed25519 AAAA")

	resp := doCreate(t, r, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if got.UID != 0 || got.Group != 0 || !got.GroupCreate || got.Shell != "" {
		t.Errorf("expected unknown uid/group/shell omitted and group_create set: %+v", got)
	}
	if got.Password != "hunter2xyz" || got.Home != "/mnt/tank/home" || !got.HomeCreate || got.HomeMode != "700" || !got.SMB {
		t.Errorf("unexpected opts %+v", got)
	}
	state := getState[UserResourceModel](t, resp.State)
	if state.Password.ValueString() != "hunter2xyz" || state.HomeMode.ValueString() != "700" {
		t.Error("expected write-only password and home_mode kept in state")
	}
	if state.Email.ValueString() != "b@example.com" || state.SSHPubKey.ValueString() != "ssh-ed25519 AAAA" {
		t.Errorf("unexpected state %+v", state)
	}
}

func TestUserResource_Create_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, opts truenas.CreateUserOpts) (*truenas.User, error){
		"api error": func(ctx context.Context, opts truenas.CreateUserOpts) (*truenas.User, error) {
			return nil, errors.New("boom")
		},
		"not found": func(ctx context.Context, opts truenas.CreateUserOpts) (*truenas.User, error) { return nil, nil },
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doCreate(t, userResource(&truenas.MockUserService{CreateFunc: fn}), userModel("")); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
}

func TestUserResource_Read(t *testing.T) {
	r := userResource(&truenas.MockUserService{
		GetFunc: func(ctx context.Context, id int64) (*truenas.User, error) {
			u := testUser()
			u.Shell = "/usr/bin/bash"
			return u, nil
		},
	})
	state := userModel("70")
	state.Password = types.StringValue("secret")
	resp := doRead(t, r, state)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	got := getState[UserResourceModel](t, resp.State)
	if got.Shell.ValueString() != "/usr/bin/bash" {
		t.Errorf("expected drift read, got %q", got.Shell.ValueString())
	}
	if got.Password.ValueString() != "secret" {
		t.Error("expected password preserved")
	}
}

func TestUserResource_Read_GoneAndErrors(t *testing.T) {
	if resp := doRead(t, userResource(&truenas.MockUserService{}), userModel("70")); resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Error("expected resource removed when user is gone")
	}
	r := userResource(&truenas.MockUserService{
		GetFunc: func(ctx context.Context, id int64) (*truenas.User, error) { return nil, errors.New("boom") },
	})
	if resp := doRead(t, r, userModel("70")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doRead(t, r, userModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestUserResource_Update(t *testing.T) {
	var got truenas.UpdateUserOpts
	r := userResource(&truenas.MockUserService{
		UpdateFunc: func(ctx context.Context, id int64, opts truenas.UpdateUserOpts) (*truenas.User, error) {
			if id != 70 {
				t.Errorf("expected id 70, got %d", id)
			}
			got = opts
			u := testUser()
			u.FullName = "Brian A"
			return u, nil
		},
	})

	state := userModel("70")
	state.Password = types.StringValue("same")
	plan := userModel("70")
	plan.Password = types.StringValue("same")
	plan.FullName = types.StringValue("Brian A")

	resp := doUpdate(t, r, state, plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if got.Password != "" {
		t.Error("expected unchanged password not to be sent")
	}
	if got.FullName != "Brian A" || got.Group != 41 || got.Home != "/var/empty" || got.Shell != "/usr/sbin/nologin" {
		t.Errorf("unexpected opts %+v", got)
	}
	if got.Email == nil || *got.Email != "" || got.SMB == nil || *got.SMB {
		t.Errorf("expected email cleared and smb false sent: %+v", got)
	}
	if s := getState[UserResourceModel](t, resp.State); s.FullName.ValueString() != "Brian A" {
		t.Errorf("unexpected state %+v", s)
	}
}

func TestUserResource_Update_PasswordChangedAndUnknowns(t *testing.T) {
	var got truenas.UpdateUserOpts
	r := userResource(&truenas.MockUserService{
		UpdateFunc: func(ctx context.Context, id int64, opts truenas.UpdateUserOpts) (*truenas.User, error) {
			got = opts
			return testUser(), nil
		},
	})
	plan := userModel("70")
	plan.Password = types.StringValue("new")
	plan.GroupID = types.Int64Unknown()
	plan.Home = types.StringUnknown()
	plan.Shell = types.StringUnknown()
	if resp := doUpdate(t, r, userModel("70"), plan); resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if got.Password != "new" || got.Group != 0 || got.Home != "" || got.Shell != "" {
		t.Errorf("unexpected opts %+v", got)
	}
}

func TestUserResource_Update_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, id int64, opts truenas.UpdateUserOpts) (*truenas.User, error){
		"api error": func(ctx context.Context, id int64, opts truenas.UpdateUserOpts) (*truenas.User, error) {
			return nil, errors.New("boom")
		},
		"not found": func(ctx context.Context, id int64, opts truenas.UpdateUserOpts) (*truenas.User, error) {
			return nil, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			if resp := doUpdate(t, userResource(&truenas.MockUserService{UpdateFunc: fn}), userModel("70"), userModel("70")); !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
	if resp := doUpdate(t, userResource(&truenas.MockUserService{}), userModel("x"), userModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestUserResource_Delete(t *testing.T) {
	for _, groupCreate := range []bool{false, true} {
		var gotDeleteGroup bool
		r := userResource(&truenas.MockUserService{
			DeleteFunc: func(ctx context.Context, id int64, deleteGroup bool) error {
				gotDeleteGroup = deleteGroup
				return nil
			},
		})
		state := userModel("70")
		state.GroupCreate = types.BoolValue(groupCreate)
		if resp := doDelete(t, r, state); resp.Diagnostics.HasError() {
			t.Fatalf("unexpected errors: %v", resp.Diagnostics)
		}
		if gotDeleteGroup != groupCreate {
			t.Errorf("group_create=%v: expected deleteGroup=%v, got %v", groupCreate, groupCreate, gotDeleteGroup)
		}
	}

	r := userResource(&truenas.MockUserService{
		DeleteFunc: func(ctx context.Context, id int64, deleteGroup bool) error { return errors.New("boom") },
	})
	if resp := doDelete(t, r, userModel("70")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doDelete(t, r, userModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestUserResource_ImportState(t *testing.T) {
	r := userResource(&truenas.MockUserService{
		GetByUsernameFunc: func(ctx context.Context, username string) (*truenas.User, error) {
			switch username {
			case "brian":
				return testUser(), nil
			case "broken":
				return nil, errors.New("boom")
			}
			return nil, nil
		},
	})
	tests := []struct {
		id      string
		wantID  string
		wantErr bool
	}{
		{"70", "70", false},
		{"brian", "70", false},
		{"nobody", "", true},
		{"broken", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			resp := doImport(t, r, tt.id)
			if resp.Diagnostics.HasError() != tt.wantErr {
				t.Fatalf("wantErr=%v, got %v", tt.wantErr, resp.Diagnostics)
			}
			if tt.wantErr {
				return
			}
			s := getState[UserResourceModel](t, resp.State)
			if s.ID.ValueString() != tt.wantID || s.GroupCreate.IsNull() || s.GroupCreate.ValueBool() || s.HomeCreate.ValueBool() {
				t.Errorf("unexpected import state %+v", s)
			}
		})
	}
}

func TestMapUserToModel_DefaultsWriteOnlyFlags(t *testing.T) {
	m := UserResourceModel{GroupCreate: types.BoolNull(), HomeCreate: types.BoolUnknown()}
	mapUserToModel(testUser(), &m)
	if m.GroupCreate.ValueBool() || m.GroupCreate.IsNull() || m.HomeCreate.IsUnknown() {
		t.Errorf("expected false defaults, got %+v / %+v", m.GroupCreate, m.HomeCreate)
	}
}
