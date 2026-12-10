data "lumos_users" "my_users" {
  app_id      = "...my_app_id..."
  exact_match = false
  expand = [
    "..."
  ]
  search = "...my_search..."
}