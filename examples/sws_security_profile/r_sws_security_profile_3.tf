// Create a security profile with a rule for POST requests to the API host.
resource "yandex_sws_security_profile" "demo-profile-conditioned" {
  name                     = "demo-profile-conditioned"
  default_action           = "ALLOW"
  disallow_data_processing = false

  security_rule {
    name     = "smart-protection-api-post"
    priority = 100

    smart_protection {
      mode = "API"

      // All conditions must match; other requests follow remaining rules or the default action.
      condition {
        authority {
          authority_matcher {
            exact_match = "api.example.com"
          }
        }

        http_method {
          http_method_matcher {
            exact_match = "POST"
          }
        }

        request_uri {
          path {
            prefix_match = "/api/"
          }
        }
      }
    }
  }
}
