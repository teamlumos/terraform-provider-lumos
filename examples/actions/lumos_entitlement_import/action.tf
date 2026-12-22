# The Okta app's ID in Lumos, for example from the lumos_apps data source.
variable "okta_app_id" {
  type = string
}

resource "okta_group" "deploy_admins" {
  name = "Deploy Admins"
}

# Imports the group once, right after Okta creates it. The trigger is a
# terraform_data rather than the group: on_failure = taint (Terraform 1.17+)
# replaces the trigger, which retries the import instead of recreating the group.
resource "terraform_data" "deploy_admins_import" {
  triggers_replace = okta_group.deploy_admins.id

  lifecycle {
    action_trigger {
      events     = [after_create]
      actions    = [action.lumos_entitlement_import.deploy_admins]
      on_failure = taint
    }
  }
}

action "lumos_entitlement_import" "deploy_admins" {
  config {
    app_id                  = var.okta_app_id
    integration_specific_id = okta_group.deploy_admins.id
  }
}

# The action keeps nothing, so look the entitlement up. depends_on makes the
# read wait for the import.
data "lumos_app_entitlements" "deploy_admins" {
  app_id = var.okta_app_id
  search = okta_group.deploy_admins.name

  depends_on = [terraform_data.deploy_admins_import]
}

resource "lumos_entitlement_appstore_settings" "deploy_admins" {
  entitlement_id = one([
    for entitlement in data.lumos_app_entitlements.deploy_admins.entitlements : entitlement.id
    if entitlement.label == okta_group.deploy_admins.name
  ])
  visible_in_appstore = true
}
