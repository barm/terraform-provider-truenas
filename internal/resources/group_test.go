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

func testGroup() *truenas.Group {
	return &truenas.Group{
		ID: 42, GID: 3000, Name: "media", SMB: false,
		SudoCommands: []string{}, SudoCommandsNopasswd: []string{"/usr/bin/systemctl"},
	}
}

func groupModel(id string) GroupResourceModel {
	m := GroupResourceModel{
		ID:                   types.StringNull(),
		GID:                  types.Int64Unknown(),
		Name:                 types.StringValue("media"),
		SMB:                  types.BoolValue(false),
		SudoCommands:         stringsToList(nil),
		SudoCommandsNopasswd: stringsToList([]string{"/usr/bin/systemctl"}),
	}
	if id != "" {
		m.ID = types.StringValue(id)
		m.GID = types.Int64Value(3000)
	}
	return m
}

func groupResource(svc *truenas.MockGroupService) *GroupResource {
	return &GroupResource{BaseResource: BaseResource{services: &services.TrueNASServices{Group: svc}}}
}

func TestGroupResource_Basics(t *testing.T) {
	testMetadata(t, NewGroupResource(), "truenas_group")
	testConfigure(t, NewGroupResource)
	s := resourceSchemaOf(t, NewGroupResource())
	for _, a := range []string{"id", "gid", "name", "smb", "sudo_commands", "sudo_commands_nopasswd"} {
		if _, ok := s.Attributes[a]; !ok {
			t.Errorf("missing attribute %q", a)
		}
	}
}

func TestGroupResource_Create(t *testing.T) {
	var got truenas.CreateGroupOpts
	r := groupResource(&truenas.MockGroupService{
		CreateFunc: func(ctx context.Context, opts truenas.CreateGroupOpts) (*truenas.Group, error) {
			got = opts
			return testGroup(), nil
		},
	})

	resp := doCreate(t, r, groupModel(""))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	want := truenas.CreateGroupOpts{Name: "media", SudoCommands: []string{}, SudoCommandsNopasswd: []string{"/usr/bin/systemctl"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("expected opts %+v, got %+v", want, got)
	}
	state := getState[GroupResourceModel](t, resp.State)
	if state.ID.ValueString() != "42" || state.GID.ValueInt64() != 3000 {
		t.Errorf("unexpected state %+v", state)
	}
}

func TestGroupResource_Create_ExplicitGID(t *testing.T) {
	var got truenas.CreateGroupOpts
	r := groupResource(&truenas.MockGroupService{
		CreateFunc: func(ctx context.Context, opts truenas.CreateGroupOpts) (*truenas.Group, error) {
			got = opts
			return testGroup(), nil
		},
	})
	plan := groupModel("")
	plan.GID = types.Int64Value(3000)
	if resp := doCreate(t, r, plan); resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if got.GID != 3000 {
		t.Errorf("expected GID 3000, got %d", got.GID)
	}
}

func TestGroupResource_Create_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, opts truenas.CreateGroupOpts) (*truenas.Group, error){
		"api error": func(ctx context.Context, opts truenas.CreateGroupOpts) (*truenas.Group, error) {
			return nil, errors.New("boom")
		},
		"not found": func(ctx context.Context, opts truenas.CreateGroupOpts) (*truenas.Group, error) { return nil, nil },
	} {
		t.Run(name, func(t *testing.T) {
			resp := doCreate(t, groupResource(&truenas.MockGroupService{CreateFunc: fn}), groupModel(""))
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
}

func TestGroupResource_Read(t *testing.T) {
	r := groupResource(&truenas.MockGroupService{
		GetFunc: func(ctx context.Context, id int64) (*truenas.Group, error) {
			if id != 42 {
				t.Errorf("expected id 42, got %d", id)
			}
			g := testGroup()
			g.Name = "renamed"
			return g, nil
		},
	})
	resp := doRead(t, r, groupModel("42"))
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if state := getState[GroupResourceModel](t, resp.State); state.Name.ValueString() != "renamed" {
		t.Errorf("expected drift to be read, got %q", state.Name.ValueString())
	}
}

func TestGroupResource_Read_Gone(t *testing.T) {
	resp := doRead(t, groupResource(&truenas.MockGroupService{}), groupModel("42"))
	if resp.Diagnostics.HasError() || !resp.State.Raw.IsNull() {
		t.Fatalf("expected resource removed, got %v / %v", resp.Diagnostics, resp.State.Raw)
	}
}

func TestGroupResource_Read_Errors(t *testing.T) {
	r := groupResource(&truenas.MockGroupService{
		GetFunc: func(ctx context.Context, id int64) (*truenas.Group, error) { return nil, errors.New("boom") },
	})
	if resp := doRead(t, r, groupModel("42")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doRead(t, r, groupModel("abc")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestGroupResource_Update(t *testing.T) {
	var gotID int64
	var got truenas.UpdateGroupOpts
	r := groupResource(&truenas.MockGroupService{
		UpdateFunc: func(ctx context.Context, id int64, opts truenas.UpdateGroupOpts) (*truenas.Group, error) {
			gotID, got = id, opts
			g := testGroup()
			g.SMB = true
			return g, nil
		},
	})
	plan := groupModel("42")
	plan.SMB = types.BoolValue(true)
	resp := doUpdate(t, r, groupModel("42"), plan)
	if resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if gotID != 42 || got.SMB == nil || !*got.SMB || got.Name != "media" {
		t.Errorf("unexpected update call: id=%d opts=%+v", gotID, got)
	}
	if state := getState[GroupResourceModel](t, resp.State); !state.SMB.ValueBool() {
		t.Error("expected smb true in state")
	}
}

func TestGroupResource_Update_Errors(t *testing.T) {
	for name, fn := range map[string]func(ctx context.Context, id int64, opts truenas.UpdateGroupOpts) (*truenas.Group, error){
		"api error": func(ctx context.Context, id int64, opts truenas.UpdateGroupOpts) (*truenas.Group, error) {
			return nil, errors.New("boom")
		},
		"not found": func(ctx context.Context, id int64, opts truenas.UpdateGroupOpts) (*truenas.Group, error) {
			return nil, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			resp := doUpdate(t, groupResource(&truenas.MockGroupService{UpdateFunc: fn}), groupModel("42"), groupModel("42"))
			if !resp.Diagnostics.HasError() {
				t.Fatal("expected error")
			}
		})
	}
	if resp := doUpdate(t, groupResource(&truenas.MockGroupService{}), groupModel("x"), groupModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestGroupResource_Delete(t *testing.T) {
	var gotID int64
	r := groupResource(&truenas.MockGroupService{
		DeleteFunc: func(ctx context.Context, id int64) error {
			gotID = id
			return nil
		},
	})
	if resp := doDelete(t, r, groupModel("42")); resp.Diagnostics.HasError() {
		t.Fatalf("unexpected errors: %v", resp.Diagnostics)
	}
	if gotID != 42 {
		t.Errorf("expected delete of 42, got %d", gotID)
	}

	r = groupResource(&truenas.MockGroupService{
		DeleteFunc: func(ctx context.Context, id int64) error { return errors.New("boom") },
	})
	if resp := doDelete(t, r, groupModel("42")); !resp.Diagnostics.HasError() {
		t.Error("expected API error")
	}
	if resp := doDelete(t, r, groupModel("x")); !resp.Diagnostics.HasError() {
		t.Error("expected invalid ID error")
	}
}

func TestGroupResource_ImportState(t *testing.T) {
	r := groupResource(&truenas.MockGroupService{
		GetByNameFunc: func(ctx context.Context, name string) (*truenas.Group, error) {
			switch name {
			case "media":
				return testGroup(), nil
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
		{"42", "42", false},
		{"media", "42", false},
		{"missing", "", true},
		{"broken", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			resp := doImport(t, r, tt.id)
			if resp.Diagnostics.HasError() != tt.wantErr {
				t.Fatalf("wantErr=%v, got %v", tt.wantErr, resp.Diagnostics)
			}
			if !tt.wantErr {
				if got := getState[GroupResourceModel](t, resp.State).ID.ValueString(); got != tt.wantID {
					t.Errorf("expected id %q, got %q", tt.wantID, got)
				}
			}
		})
	}
}
