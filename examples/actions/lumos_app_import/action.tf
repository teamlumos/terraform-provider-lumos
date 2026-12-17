# The Okta app's ID in Lumos, for example from the lumos_apps data source.
variable "okta_app_id" {
  type = string
}

resource "okta_app_bookmark" "deploy_dashboard" {
  label = "Deploy Dashboard"
  url   = "https://deploy.example.com"
}

# Imports the app once, right after Okta creates it. The trigger is a
# terraform_data rather than the app: on_failure = taint (Terraform 1.17+)
# replaces the trigger, which retries the import instead of recreating the app.
resource "terraform_data" "deploy_dashboard_import" {
  triggers_replace = okta_app_bookmark.deploy_dashboard.id

  lifecycle {
    action_trigger {
      events     = [after_create]
      actions    = [action.lumos_app_import.deploy_dashboard]
      on_failure = taint
    }
  }
}

action "lumos_app_import" "deploy_dashboard" {
  config {
    source_app_id           = var.okta_app_id
    integration_specific_id = okta_app_bookmark.deploy_dashboard.id
  }
}

# The action keeps nothing, so look the app up. depends_on makes the read
# wait for the import.
data "lumos_apps" "deploy_dashboard" {
  search = okta_app_bookmark.deploy_dashboard.label

  depends_on = [terraform_data.deploy_dashboard_import]
}

data "lumos_current_user" "me" {}

resource "lumos_app_appstore_settings" "deploy_dashboard" {
  app_id = one([
    for app in data.lumos_apps.deploy_dashboard.apps : app.id
    if app.label == okta_app_bookmark.deploy_dashboard.label
  ])
  in_app_store                        = true
  catalog_visibility                  = "visible"
  allow_permission_selection          = true
  allow_multiple_permission_selection = false
  admins                              = [{ id = data.lumos_current_user.me.id, type = "user" }]
}
