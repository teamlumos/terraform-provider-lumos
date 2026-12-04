package stringplanmodifier

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework-jsontypes/jsontypes"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

func TestEligibilityPair(t *testing.T) {
	ctx := context.Background()
	s := schema.Schema{Attributes: map[string]schema.Attribute{
		"eligibility_condition":           schema.StringAttribute{Optional: true, Computed: true, CustomType: jsontypes.NormalizedType{}},
		"request_validation_webhook_uuid": schema.StringAttribute{Optional: true, Computed: true},
	}}
	objectType := s.Type().TerraformType(ctx)
	str := func(v *string) tftypes.Value {
		if v == nil {
			return tftypes.NewValue(tftypes.String, nil)
		}
		return tftypes.NewValue(tftypes.String, *v)
	}
	ptr := func(v string) *string { return &v }
	unknown := ptr("<unknown>")
	value := func(condition, webhook *string) tftypes.Value {
		attrs := map[string]tftypes.Value{"eligibility_condition": str(condition), "request_validation_webhook_uuid": str(webhook)}
		for name, v := range map[string]*string{"eligibility_condition": condition, "request_validation_webhook_uuid": webhook} {
			if v == unknown {
				attrs[name] = tftypes.NewValue(tftypes.String, tftypes.UnknownValue)
			}
		}
		return tftypes.NewValue(objectType, attrs)
	}
	toString := func(v *string) types.String {
		switch v {
		case nil:
			return types.StringNull()
		case unknown:
			return types.StringUnknown()
		}
		return types.StringValue(*v)
	}

	derived := ptr(`{"type":"webhook","webhook_id":"w1"}`)
	reformatted := ptr("{ \"webhook_id\": \"w1\",\n  \"type\": \"webhook\" }")
	other := ptr(`{"type":"attribute","attribute":"department"}`)
	w1, w2 := ptr("w1"), ptr("w2")
	type pair struct{ condition, webhook *string }

	tests := []struct {
		name          string
		config        pair
		state         *pair
		wantCondition *string
		wantWebhook   *string
	}{
		{name: "unchanged webhook keeps the derived condition", config: pair{nil, w1}, state: &pair{derived, w1}, wantCondition: derived, wantWebhook: w1},
		{name: "changed webhook leaves the condition unknown", config: pair{nil, w2}, state: &pair{derived, w1}, wantCondition: unknown, wantWebhook: w2},
		{name: "unknown webhook leaves the condition unknown", config: pair{nil, unknown}, state: &pair{derived, w1}, wantCondition: unknown, wantWebhook: unknown},
		{name: "unchanged condition keeps the derived webhook", config: pair{derived, nil}, state: &pair{derived, w1}, wantCondition: derived, wantWebhook: w1},
		{name: "reformatted condition keeps the derived webhook", config: pair{reformatted, nil}, state: &pair{derived, w1}, wantCondition: reformatted, wantWebhook: w1},
		{name: "changed condition leaves the webhook unknown", config: pair{other, nil}, state: &pair{derived, w1}, wantCondition: other, wantWebhook: unknown},
		{name: "neither set clears both", config: pair{nil, nil}, state: &pair{derived, w1}, wantCondition: nil, wantWebhook: nil},
		{name: "create with a webhook leaves the condition unknown", config: pair{nil, w1}, wantCondition: unknown, wantWebhook: w1},
		{name: "create with a condition leaves the webhook unknown", config: pair{other, nil}, wantCondition: other, wantWebhook: unknown},
		{name: "create with neither plans neither", config: pair{nil, nil}, wantCondition: nil, wantWebhook: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := tftypes.NewValue(objectType, nil)
			stateValues := pair{}
			if tt.state != nil {
				state = value(tt.state.condition, tt.state.webhook)
				stateValues = *tt.state
			}
			config := value(tt.config.condition, tt.config.webhook)
			planned := func(v *string) *string {
				if v == nil {
					return unknown
				}
				return v
			}
			plan := value(planned(tt.config.condition), planned(tt.config.webhook))
			for _, c := range []struct {
				attribute string
				modifier  planmodifier.String
				config    *string
				state     *string
				want      *string
			}{
				{"eligibility_condition", ConditionFollowsLegacyWebhook(), tt.config.condition, stateValues.condition, tt.wantCondition},
				{"request_validation_webhook_uuid", LegacyWebhookFollowsCondition(), tt.config.webhook, stateValues.webhook, tt.wantWebhook},
			} {
				req := planmodifier.StringRequest{
					Path:        path.Root(c.attribute),
					Config:      tfsdk.Config{Schema: s, Raw: config},
					Plan:        tfsdk.Plan{Schema: s, Raw: plan},
					State:       tfsdk.State{Schema: s, Raw: state},
					ConfigValue: toString(c.config),
					PlanValue:   toString(planned(c.config)),
					StateValue:  toString(c.state),
				}
				resp := &planmodifier.StringResponse{PlanValue: req.PlanValue}

				c.modifier.PlanModifyString(ctx, req, resp)

				if resp.Diagnostics.HasError() {
					t.Fatalf("%s diagnostics: %v", c.attribute, resp.Diagnostics)
				}
				if !resp.PlanValue.Equal(toString(c.want)) {
					t.Errorf("%s plan value = %v, want %v", c.attribute, resp.PlanValue, toString(c.want))
				}
			}
		})
	}
}
