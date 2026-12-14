package resources

import (
	"fmt"
	"strconv"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// parseResourceID parses a numeric resource ID, adding an "Invalid ID"
// diagnostic and returning false when it is not a valid integer.
func parseResourceID(id types.String, diags *diag.Diagnostics) (int64, bool) {
	v, err := strconv.ParseInt(id.ValueString(), 10, 64)
	if err != nil {
		diags.AddError("Invalid ID", fmt.Sprintf("Unable to parse ID %q: %s", id.ValueString(), err))
		return 0, false
	}
	return v, true
}

// listToStrings converts a list of strings to a Go slice. Null or unknown
// lists yield nil; an empty list yields an empty, non-nil slice.
func listToStrings(l types.List) []string {
	if l.IsNull() || l.IsUnknown() {
		return nil
	}
	return elementsToStrings(l.Elements())
}

// setToStrings converts a set of strings to a Go slice, like listToStrings.
func setToStrings(s types.Set) []string {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	return elementsToStrings(s.Elements())
}

func elementsToStrings(elems []attr.Value) []string {
	out := make([]string, 0, len(elems))
	for _, e := range elems {
		out = append(out, e.(types.String).ValueString())
	}
	return out
}

// setToInt64s converts a set of numbers to a Go slice, like listToStrings.
func setToInt64s(s types.Set) []int64 {
	if s.IsNull() || s.IsUnknown() {
		return nil
	}
	out := make([]int64, 0, len(s.Elements()))
	for _, e := range s.Elements() {
		out = append(out, e.(types.Int64).ValueInt64())
	}
	return out
}

// stringsToList converts a Go slice to a list; nil becomes an empty list.
func stringsToList(s []string) types.List {
	return types.ListValueMust(types.StringType, stringElements(s))
}

// stringsToSet converts a Go slice to a set; nil becomes an empty set.
func stringsToSet(s []string) types.Set {
	return types.SetValueMust(types.StringType, stringElements(s))
}

func stringElements(s []string) []attr.Value {
	elems := make([]attr.Value, 0, len(s))
	for _, v := range s {
		elems = append(elems, types.StringValue(v))
	}
	return elems
}

// int64sToSet converts a Go slice to a set of numbers; nil becomes an empty set.
func int64sToSet(s []int64) types.Set {
	elems := make([]attr.Value, 0, len(s))
	for _, v := range s {
		elems = append(elems, types.Int64Value(v))
	}
	return types.SetValueMust(types.Int64Type, elems)
}

// known reports whether a value is set in the plan (neither null nor unknown).
func known(v attr.Value) bool {
	return !v.IsNull() && !v.IsUnknown()
}
