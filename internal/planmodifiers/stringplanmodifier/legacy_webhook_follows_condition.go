package stringplanmodifier

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/teamlumos/terraform-provider-lumos/internal/planmodifiers/utils"
)

var _ planmodifier.String = StringLegacyWebhookFollowsConditionPlanModifier{}

// StringLegacyWebhookFollowsConditionPlanModifier plans
// request_validation_webhook_uuid when the config leaves it out. A config
// that sets the condition instead (eligibility_condition on an app,
// eligibility_condition_override on an entitlement) gets the webhook the API
// derives from it: the current one while the condition is unchanged,
// unknown otherwise. A config that sets neither clears the webhook.
type StringLegacyWebhookFollowsConditionPlanModifier struct{}

// Description describes the plan modification in plain text formatting.
func (v StringLegacyWebhookFollowsConditionPlanModifier) Description(_ context.Context) string {
	return "Plans the webhook that the API derives from the eligibility condition, or no webhook when neither is set."
}

// MarkdownDescription describes the plan modification in Markdown formatting.
func (v StringLegacyWebhookFollowsConditionPlanModifier) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

// PlanModifyString performs the plan modification.
func (v StringLegacyWebhookFollowsConditionPlanModifier) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	condition, ok := utils.ConditionAttribute(ctx, req.Config)
	if !ok {
		resp.Diagnostics.AddAttributeError(req.Path, "Planning the legacy webhook", "The resource has no eligibility condition attribute.")
		return
	}
	pairPlan, diags := utils.PlanOmittedPairAttribute(ctx, req.Config, req.Plan, req.State, req.ConfigValue.IsNull(), condition)
	resp.Diagnostics.Append(diags...)
	resp.PlanValue = planString(pairPlan, req.StateValue, resp.PlanValue)
}

func LegacyWebhookFollowsCondition() planmodifier.String {
	return StringLegacyWebhookFollowsConditionPlanModifier{}
}
