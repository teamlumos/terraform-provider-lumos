package utils

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The attributes of the eligibility pair on the App Store settings
// resources. The legacy webhook is a view of the condition: setting either
// one sets the other, so a config sets at most one of them.
const (
	LegacyWebhookAttribute        = "request_validation_webhook_uuid"
	AppConditionAttribute         = "eligibility_condition"
	EntitlementConditionAttribute = "eligibility_condition_override"
)

// PairPlan is how to plan the attribute of the eligibility pair that the
// config leaves out.
type PairPlan int

const (
	// PairPlanUnchanged leaves the plan as it is: the config sets the
	// attribute, or there is nothing to plan.
	PairPlanUnchanged PairPlan = iota
	// PairPlanState keeps the value in state.
	PairPlanState
	// PairPlanUnknown leaves the value to the API.
	PairPlanUnknown
	// PairPlanNull plans no value.
	PairPlanNull
)

// PlanOmittedPairAttribute plans an attribute of the eligibility pair that
// the config leaves out, from the other attribute of the pair, sibling.
//
// When the config sets sibling, the API derives this attribute from it: an
// unchanged sibling keeps this attribute's state value, and a new or changed
// one leaves it unknown. When the config sets neither, the update clears
// both, so this attribute plans null.
func PlanOmittedPairAttribute(ctx context.Context, config tfsdk.Config, plan tfsdk.Plan, state tfsdk.State, configValueNull bool, sibling string) (PairPlan, diag.Diagnostics) {
	var diags diag.Diagnostics
	if plan.Raw.IsNull() || !configValueNull {
		return PairPlanUnchanged, diags
	}
	siblingConfig, err := rootAttribute(config.Raw, sibling)
	if err != nil {
		diags.AddAttributeError(path.Root(sibling), "Reading the config", err.Error())
		return PairPlanUnchanged, diags
	}
	if !siblingConfig.IsFullyKnown() {
		return PairPlanUnknown, diags
	}
	if siblingConfig.IsNull() {
		return PairPlanNull, diags
	}
	if state.Raw.IsNull() {
		return PairPlanUnknown, diags
	}
	siblingState, err := rootAttribute(state.Raw, sibling)
	if err != nil {
		diags.AddAttributeError(path.Root(sibling), "Reading the state", err.Error())
		return PairPlanUnchanged, diags
	}
	if jsonAwareEqual(siblingConfig, siblingState) {
		return PairPlanState, diags
	}
	return PairPlanUnknown, diags
}

// ConditionAttribute returns the name of the condition attribute in the
// resource's schema: the app's condition or the entitlement's override.
func ConditionAttribute(ctx context.Context, config tfsdk.Config) (string, bool) {
	for _, name := range []string{AppConditionAttribute, EntitlementConditionAttribute} {
		if _, diags := config.Schema.AttributeAtPath(ctx, path.Root(name)); !diags.HasError() {
			return name, true
		}
	}
	return "", false
}

func rootAttribute(object tftypes.Value, name string) (tftypes.Value, error) {
	if object.IsNull() {
		return tftypes.NewValue(tftypes.DynamicPseudoType, nil), nil
	}
	value, _, err := tftypes.WalkAttributePath(object, tftypes.NewAttributePath().WithAttributeName(name))
	if err != nil {
		return tftypes.Value{}, err
	}
	return value.(tftypes.Value), nil
}

// jsonAwareEqual compares two values, comparing strings that both hold JSON
// as JSON, so a condition written with different whitespace or key order is
// the same condition.
func jsonAwareEqual(a, b tftypes.Value) bool {
	if a.IsNull() || b.IsNull() {
		return a.IsNull() && b.IsNull()
	}
	if !a.Type().Equal(b.Type()) {
		return false
	}
	switch {
	case a.Type().Is(tftypes.String):
		var aString, bString string
		if a.As(&aString) != nil || b.As(&bString) != nil {
			return false
		}
		var aJSON, bJSON any
		if json.Unmarshal([]byte(aString), &aJSON) == nil && json.Unmarshal([]byte(bString), &bJSON) == nil {
			return reflect.DeepEqual(aJSON, bJSON)
		}
		return aString == bString
	case a.Type().Is(tftypes.Object{}):
		var aAttrs, bAttrs map[string]tftypes.Value
		if a.As(&aAttrs) != nil || b.As(&bAttrs) != nil || len(aAttrs) != len(bAttrs) {
			return false
		}
		for name, aValue := range aAttrs {
			bValue, ok := bAttrs[name]
			if !ok || !jsonAwareEqual(aValue, bValue) {
				return false
			}
		}
		return true
	default:
		return a.Equal(b)
	}
}
