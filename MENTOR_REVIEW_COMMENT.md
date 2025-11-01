# Comment for GitLab Issue #6484

Hi @mentors,

I've implemented the `gitlab_compliance_requirement` resource as requested in this issue. The implementation includes:

## What's Done

✅ **Resource Implementation**: Created `gitlab_compliance_requirement` resource with full CRUD operations
✅ **API Types**: Defined GraphQL types for compliance requirements and controls
✅ **Schema**: Implemented schema with nested blocks for controls (internal/external types)
✅ **Validation**: Added validation for control types and required fields
✅ **Tests**: Created acceptance tests for basic CRUD, internal controls, external controls, and multiple controls
✅ **Example**: Added example usage file
✅ **Pattern Consistency**: Followed existing patterns from `gitlab_compliance_framework` resource

## Areas Needing Mentor Review

### 1. GraphQL API Structure
The GraphQL mutation/query structure was implemented based on the pattern used in `gitlab_compliance_framework`, but I may need verification on:
- Exact mutation names (`createComplianceRequirement`, `updateComplianceRequirement`, `destroyComplianceRequirement`)
- Query structure for reading requirements (currently using `complianceFramework(id:)` → `requirements(id:)`)
- Control type enum values (using `"INTERNAL"` and `"EXTERNAL"` as strings - should these be enum values?)

### 2. GraphQL Input Formatting
The `formatControlsForGraphQL` function builds the controls array as a GraphQL input string. Could you review if this approach is correct or if there's a better way to handle nested GraphQL inputs?

### 3. Value Type Handling
For internal control expressions, the `value` field can be string, boolean, or number. I'm currently handling this by parsing the string value. Is this approach correct, or should we use a different type in the schema?

### 4. API Response Structure
The response types assume the API returns controls with nested structures. Could you verify if the actual API response matches what I've defined in the response structs?

### 5. Error Handling
I'm following the same error handling pattern as `gitlab_compliance_framework`. Is there any additional error handling needed specific to compliance requirements?

### 6. Testing
The tests are ready but require GitLab EE with Premium/Ultimate license to run. Should I adjust any test scenarios or add additional test cases?

## Implementation Files

- `internal/provider/api/compliance_requirements.go` - API types
- `internal/provider/resource_gitlab_compliance_requirement.go` - Resource implementation
- `internal/provider/resource_gitlab_compliance_requirement_test.go` - Acceptance tests
- `examples/resources/gitlab_compliance_requirement/resource.tf` - Example usage

The code compiles successfully and follows existing patterns in the codebase. I'd appreciate your review on the GraphQL queries and any suggestions for improvement.

Thank you!

