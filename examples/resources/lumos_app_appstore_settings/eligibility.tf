# Only members of the Engineering or SRE groups can request GitHub; anyone
# else sees the client message. The group values are the groups' IDs in the
# app they come from.
resource "lumos_app_appstore_settings" "github" {
  app_id                              = lumos_app.github.id
  in_app_store                        = true
  catalog_visibility                  = "visible"
  allow_permission_selection          = true
  allow_multiple_permission_selection = false
  admins                              = [{ id = var.it_admins_group_id, type = "group" }]

  eligibility_condition = jsonencode({
    attribute = { label = "Groups", value = "identity.groups[*].external_id" }
    contains_any = [
      { label = "Engineering", value = "<engineering group id>" },
      { label = "SRE", value = "<sre group id>" },
    ]
  })
  eligibility_client_message = "GitHub is only available to Engineering and SRE. Ask in #it-help."
}
