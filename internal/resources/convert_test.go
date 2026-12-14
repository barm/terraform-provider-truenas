package resources

import (
	"reflect"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestConvert_NullAndUnknown(t *testing.T) {
	if listToStrings(types.ListNull(types.StringType)) != nil || listToStrings(types.ListUnknown(types.StringType)) != nil {
		t.Error("listToStrings: expected nil for null/unknown")
	}
	if setToStrings(types.SetNull(types.StringType)) != nil || setToStrings(types.SetUnknown(types.StringType)) != nil {
		t.Error("setToStrings: expected nil for null/unknown")
	}
	if setToInt64s(types.SetNull(types.Int64Type)) != nil || setToInt64s(types.SetUnknown(types.Int64Type)) != nil {
		t.Error("setToInt64s: expected nil for null/unknown")
	}
}

func TestConvert_RoundTrip(t *testing.T) {
	if got := listToStrings(stringsToList([]string{"a", "b"})); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("list round trip: got %v", got)
	}
	if got := setToStrings(stringsToSet([]string{"a"})); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("set round trip: got %v", got)
	}
	if got := setToInt64s(int64sToSet([]int64{7})); !reflect.DeepEqual(got, []int64{7}) {
		t.Errorf("int64 set round trip: got %v", got)
	}
	if got := listToStrings(stringsToList(nil)); got == nil || len(got) != 0 {
		t.Errorf("expected empty non-nil slice, got %#v", got)
	}
}

func TestKnown(t *testing.T) {
	if known(types.StringNull()) || known(types.StringUnknown()) || !known(types.StringValue("")) {
		t.Error("known: unexpected result")
	}
}
