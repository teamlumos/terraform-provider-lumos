package stringplanmodifier

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/teamlumos/terraform-provider-lumos/internal/planmodifiers/utils"
)

var _ planmodifier.String = StringConditionFollowsLegacyWebhookPlanModifier{}

// StringConditionFollowsLegacyWebhookPlanModifier plans the app's
// eligibility_condition when the config leaves it out. A config that sets
// the legacy webhook instead gets the condition the API derives from it:
// the current one while the webhook is unchanged, unknown otherwise. A
// config that sets neither clears the condition.
type StringConditionFollowsLegacyWebhookPlanModifier struct{}

// Description describes the plan modification in plain text formatting.
func (v StringConditionFollowsLegacyWebhookPlanModifier) Description(_ context.Context) string {
	return "Plans the condition that the API derives from request_validation_webhook_uuid, or no condition when neither is set."
}

// MarkdownDescription describes the plan modification in Markdown formatting.
func (v StringConditionFollowsLegacyWebhookPlanModifier) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

// PlanModifyString performs the plan modification.
func (v StringConditionFollowsLegacyWebhookPlanModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	pairPlan, diags := utils.PlanOmittedPairAttribute(ctx, req.Config, req.Plan, req.State, req.ConfigValue.IsNull(), utils.LegacyWebhookAttribute)
	resp.Diagnostics.Append(diags...)
	resp.PlanValue = planString(pairPlan, req.StateValue, resp.PlanValue)
}

func ConditionFollowsLegacyWebhook() planmodifier.String {
	return StringConditionFollowsLegacyWebhookPlanModifier{}
}

func planString(pairPlan utils.PairPlan, state, plan types.String) types.String {
	switch pairPlan {
	case utils.PairPlanState:
		return state
	case utils.PairPlanUnknown:
		return types.StringUnknown()
	case utils.PairPlanNull:
		return types.StringNull()
	default:
		return plan
	}
}
