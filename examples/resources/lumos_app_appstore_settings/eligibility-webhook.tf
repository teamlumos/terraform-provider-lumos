# Replaces request_validation_webhook_uuid = "<webhook id>" with the
# condition it stands for, labeled with the webhook's name as Lumos labels
# it. The plan after the change shows no change to the settings.
resource "lumos_app_appstore_settings" "okta" {
  app_id                              = lumos_app.okta.id
  in_app_store                        = true
  catalog_visibility                  = "visible"
  allow_permission_selection          = true
  allow_multiple_permission_selection = false
  admins                              = [{ id = var.it_admins_group_id, type = "group" }]

  eligibility_condition = jsonencode({
    attribute = { label = "<webhook name>", value = "webhook.responses[\"<webhook id>\"]" }
    equals    = "ACCEPT"
  })
}
