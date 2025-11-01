resource "gitlab_compliance_framework" "example" {
  namespace_path = "top-level-group"
  name           = "HIPAA"
  description    = "A HIPAA Compliance Framework"
  color          = "#87BEEF"
  default        = false
}

resource "gitlab_compliance_requirement" "example" {
  framework_id = gitlab_compliance_framework.example.framework_id
  name         = "Compliance Requirement Control"
  description  = "This is a description for the compliance requirement"

  controls {
    name        = "scanner_dep_scanning_running"
    control_type = "internal"
    expression {
      field    = "scanner_dep_scanning_running"
      operator = "equals"
      value    = "true"
    }
  }

  controls {
    name         = "External Audit Report"
    control_type = "external"
    external_url = "https://example.com/audit-report"
    secret_token = "supersecrettoken"
  }
}

