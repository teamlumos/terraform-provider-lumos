# Only the SRE group can request the deploy admin role, with its own
# message for everyone else.
resource "lumos_entitlement_appstore_settings" "deploy_admin" {
  entitlement_id      = lumos_entitlement.deploy_admin.id
  visible_in_appstore = true

  eligibility_condition_override = {
    condition = jsonencode({
      attribute    = { label = "Groups", value = "identity.groups[*].external_id" }
      contains_any = [{ label = "SRE", value = "<sre group id>" }]
    })
  }
  eligibility_client_message_override = {
    client_message = "Only SRE can request deploy admin."
  }
}

# Anyone can request the read-only role, even though the app has a
# condition: the override is on, with no condition.
resource "lumos_entitlement_appstore_settings" "deploy_viewer" {
  entitlement_id                 = lumos_entitlement.deploy_viewer.id
  visible_in_appstore            = true
  eligibility_condition_override = {}
}

# Leaving both overrides out inherits the app's condition and message.
resource "lumos_entitlement_appstore_settings" "deploy_operator" {
  entitlement_id      = lumos_entitlement.deploy_operator.id
  visible_in_appstore = true
}
