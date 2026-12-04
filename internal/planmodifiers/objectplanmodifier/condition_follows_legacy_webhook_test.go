package objectplanmodifier

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/teamlumos/terraform-provider-lumos/internal/planmodifiers/stringplanmodifier"
)

func TestEntitlementEligibilityPair(t *testing.T) {
	ctx := context.Background()
	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"eligibility_condition_override": schema.SingleNestedAttribute{Optional: true, Computed: true, Attributes: map[string]schema.Attribute{
			"condition": schema.StringAttribute{Optional: true, CustomType: jsontypes.NormalizedType{}},
		}},
		"request_validation_webhook_uuid": schema.StringAttribute{Optional: true, Computed: true},
	}}
	objectType := s.Type().TerraformType(ctx)
	overrideType := objectType.(tftypes.Object).AttributeTypes["eligibility_condition_override"]
	attrTypes := map[string]attr.Type{"condition": jsontypes.NormalizedType{}}

	// An override is nil (inherit), "" (on, with no condition) or a condition.
	inherit, noCondition := (*string)(nil), new(string)
	derived := func() *string { v := `{"type":"webhook","webhook_id":"w1"}`; return &v }()
	other := func() *string { v := `{"type":"attribute","attribute":"department"}`; return &v }()
	unknownOverride := func() *string { v := "<unknown>"; return &v }()
	overrideTF := func(o *string) tftypes.Value {
		switch o {
		case inherit:
			return tftypes.NewValue(overrideType, nil)
		case unknownOverride:
			return tftypes.NewValue(overrideType, tftypes.UnknownValue)
		case noCondition:
			return tftypes.NewValue(overrideType, map[string]tftypes.Value{"condition": tftypes.NewValue(tftypes.String, nil)})
		}
		return tftypes.NewValue(overrideType, map[string]tftypes.Value{"condition": tftypes.NewValue(tftypes.String, *o)})
	}
	overrideValue := func(o *string) types.Object {
		switch o {
		case inherit:
			return types.ObjectNull(attrTypes)
		case unknownOverride:
			return types.ObjectUnknown(attrTypes)
		case noCondition:
			return types.ObjectValueMust(attrTypes, map[string]attr.Value{"condition": jsontypes.NewNormalizedNull()})
		}
		return types.ObjectValueMust(attrTypes, map[string]attr.Value{"condition": jsontypes.NewNormalizedValue(*o)})
	}
	webhookTF := func(w string) tftypes.Value {
		switch w {
		case "":
			return tftypes.NewValue(tftypes.String, nil)
		case "?":
			return tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
		}
		return tftypes.NewValue(tftypes.String, w)
	}
	webhookValue := func(w string) types.String {
		switch w {
		case "":
			return types.StringNull()
		case "?":
			return types.StringUnknown()
		}
		return types.StringValue(w)
	}
	value := func(o *string, w string) tftypes.Value {
		return tftypes.NewValue(objectType, map[string]tftypes.Value{"eligibility_condition_override": overrideTF(o), "request_validation_webhook_uuid": webhookTF(w)})
	}
	type pair struct {
		override *string
		webhook  string
	}

	tests := []struct {
		name         string
		config       pair
		state        *pair
		wantOverride *string
		wantWebhook  string
	}{
		{name: "unchanged webhook keeps the derived override", config: pair{inherit, "w1"}, state: &pair{derived, "w1"}, wantOverride: derived, wantWebhook: "w1"},
		{name: "changed webhook leaves the override unknown", config: pair{inherit, "w2"}, state: &pair{derived, "w1"}, wantOverride: unknownOverride, wantWebhook: "w2"},
		{name: "unchanged override keeps the derived webhook", config: pair{derived, ""}, state: &pair{derived, "w1"}, wantOverride: derived, wantWebhook: "w1"},
		{name: "an override with no condition differs from inheriting", config: pair{noCondition, ""}, state: &pair{inherit, ""}, wantOverride: noCondition, wantWebhook: "?"},
		{name: "changed override leaves the webhook unknown", config: pair{other, ""}, state: &pair{derived, "w1"}, wantOverride: other, wantWebhook: "?"},
		{name: "neither set inherits and clears the webhook", config: pair{inherit, ""}, state: &pair{derived, "w1"}, wantOverride: inherit, wantWebhook: ""},
		{name: "create with a webhook leaves the override unknown", config: pair{inherit, "w1"}, wantOverride: unknownOverride, wantWebhook: "w1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := tftypes.NewValue(objectType, nil)
			stateValues := pair{}
			if tt.state != nil {
				state = value(tt.state.override, tt.state.webhook)
				stateValues = *tt.state
			}
			plannedOverride, plannedWebhook := tt.config.override, tt.config.webhook
			if plannedOverride == inherit {
				plannedOverride = unknownOverride
			}
			if plannedWebhook == "" {
				plannedWebhook = "?"
			}
			config := tfsdk.Config{Schema: s, Raw: value(tt.config.override, tt.config.webhook)}
			plan := tfsdk.Plan{Schema: s, Raw: value(plannedOverride, plannedWebhook)}
			priorState := tfsdk.State{Schema: s, Raw: state}

			overrideReq := planmodifier.ObjectRequest{
				Path: path.Root("eligibility_condition_override"), Config: config, Plan: plan, State: priorState,
				ConfigValue: overrideValue(tt.config.override), PlanValue: overrideValue(plannedOverride), StateValue: overrideValue(stateValues.override),
			}
			overrideResp := &planmodifier.ObjectResponse{PlanValue: overrideReq.PlanValue}
			ConditionFollowsLegacyWebhook().PlanModifyObject(ctx, overrideReq, overrideResp)
			if overrideResp.Diagnostics.HasError() {
				t.Fatalf("override diagnostics: %v", overrideResp.Diagnostics)
			}
			if !overrideResp.PlanValue.Equal(overrideValue(tt.wantOverride)) {
				t.Errorf("override plan value = %v, want %v", overrideResp.PlanValue, overrideValue(tt.wantOverride))
			}

			webhookReq := planmodifier.StringRequest{
				Path: path.Root("request_validation_webhook_uuid"), Config: config, Plan: plan, State: priorState,
				ConfigValue: webhookValue(tt.config.webhook), PlanValue: webhookValue(plannedWebhook), StateValue: webhookValue(stateValues.webhook),
			}
			webhookResp := &planmodifier.StringResponse{PlanValue: webhookReq.PlanValue}
			stringplanmodifier.LegacyWebhookFollowsCondition().PlanModifyString(ctx, webhookReq, webhookResp)
			if webhookResp.Diagnostics.HasError() {
				t.Fatalf("webhook diagnostics: %v", webhookResp.Diagnostics)
			}
			if !webhookResp.PlanValue.Equal(webhookValue(tt.wantWebhook)) {
				t.Errorf("webhook plan value = %v, want %v", webhookResp.PlanValue, webhookValue(tt.wantWebhook))
			}
		})
	}
}
