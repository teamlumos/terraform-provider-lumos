package objectplanmodifier

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/teamlumos/terraform-provider-lumos/internal/planmodifiers/utils"
)

var _ planmodifier.Object = ObjectConditionFollowsLegacyWebhookPlanModifier{}

// ObjectConditionFollowsLegacyWebhookPlanModifier plans the entitlement's
// eligibility_condition_override when the config leaves it out. A config
// that sets the legacy webhook instead gets the override the API derives
// from it: the current one while the webhook is unchanged, unknown
// otherwise. A config that sets neither plans no override, so the
// entitlement inherits the app's condition.
type ObjectConditionFollowsLegacyWebhookPlanModifier struct{}

// Description describes the plan modification in plain text formatting.
func (v ObjectConditionFollowsLegacyWebhookPlanModifier) Description(_ context.Context) string {
	return "Plans the override that the API derives from request_validation_webhook_uuid, or no override when neither is set."
}

// MarkdownDescription describes the plan modification in Markdown formatting.
func (v ObjectConditionFollowsLegacyWebhookPlanModifier) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

// PlanModifyObject performs the plan modification.
func (v ObjectConditionFollowsLegacyWebhookPlanModifier) PlanModifyObject(ctx context.Context, req planmodifier.ObjectRequest, resp *planmodifier.ObjectResponse) {
	pairPlan, diags := utils.PlanOmittedPairAttribute(ctx, req.Config, req.Plan, req.State, req.ConfigValue.IsNull(), utils.LegacyWebhookAttribute)
	resp.Diagnostics.Append(diags...)
	attrTypes := req.ConfigValue.AttributeTypes(ctx)
	switch pairPlan {
	case utils.PairPlanState:
		resp.PlanValue = req.StateValue
	case utils.PairPlanUnknown:
		resp.PlanValue = types.ObjectUnknown(attrTypes)
	case utils.PairPlanNull:
		resp.PlanValue = types.ObjectNull(attrTypes)
	}
}

func ConditionFollowsLegacyWebhook() planmodifier.Object {
	return ObjectConditionFollowsLegacyWebhookPlanModifier{}
}
