# Issue #6484: Compliance Framework Requirements and Controls - Implementation Documentation

## Issue Link
[GitLab Issue #6484](https://gitlab.com/gitlab-org/terraform-provider-gitlab/-/issues/6484)

## Issue Description
The issue requested a new Terraform resource `gitlab_compliance_requirement` to manage Compliance Framework Requirements and Controls within GitLab. The desired configuration structure should support:
- Framework ID reference
- Name and description
- A list of controls with support for both internal and external control types
- For internal controls: expression with field, operator, and value
- For external controls: external_url and optional secret_token

## Implementation Approach

### Initial Discussion
During the initial analysis, there was a brief confusion where we initially thought the issue was about personal access tokens (issue #6356 was being worked on), but we quickly clarified that issue #6484 is specifically about Compliance Framework Requirements and Controls.

### Design Decisions

1. **Follow Existing Patterns**: The implementation closely follows the pattern established by `gitlab_compliance_framework` resource, using GraphQL API for all operations.

2. **Nested Blocks for Controls**: Used Terraform's `ListNestedAttribute` for controls to allow multiple controls per requirement, following Terraform best practices.

3. **Validation Strategy**: Added validation to ensure:
   - Internal controls must have `expression` (not `external_url`)
   - External controls must have `external_url` (not `expression`)
   - Control type must be either "internal" or "external"

4. **GraphQL Query Building**: Created a helper function `formatControlsForGraphQL` to properly format nested control structures as GraphQL input strings, handling different value types (string, boolean, number).

5. **Resource ID Format**: Used `<framework_id>:<requirement_id>` format following the pattern from compliance framework resource.

## Implementation Details

### Files Created

#### 1. API Types (`internal/provider/api/compliance_requirements.go`)
Defines the Go structs that map to GraphQL API responses:
- `GraphQLComplianceRequirement`: Main requirement structure
- `GraphQLComplianceRequirementControl`: Control structure with conditional fields
- `GraphQLComplianceRequirementExpression`: Expression structure for internal controls

**Key Design Points:**
- Used pointer for `Expression` to handle optional fields
- Used `interface{}` for expression value to support string, boolean, and number types
- JSON tags match GraphQL response field names (camelCase)

#### 2. Resource Implementation (`internal/provider/resource_gitlab_compliance_requirement.go`)

**Resource Model Structure:**
```go
type gitlabComplianceRequirementResourceModel struct {
    ID          types.String
    FrameworkID types.String
    Name        types.String
    Description types.String
    Controls    []gitlabComplianceRequirementControlModel
}
```

**Schema Definition:**
- `framework_id`: Required, string, triggers replace on change
- `name`: Required, string
- `description`: Required, string
- `controls`: Required, list of nested objects with:
  - `name`: Required string
  - `control_type`: Required string (validated to be "internal" or "external")
  - `expression`: Optional nested object (required for internal controls)
    - `field`: Required string
    - `operator`: Required string
    - `value`: Required string (but can represent string, boolean, or number)
  - `external_url`: Optional string (required for external controls)
  - `secret_token`: Optional string, sensitive (for external controls)

**CRUD Operations:**

1. **Create (`Create` method)**:
   - Validates controls based on control_type
   - Formats controls as GraphQL input string
   - Executes `createComplianceRequirement` mutation
   - Handles GraphQL errors appropriately
   - Sets resource ID and updates state

2. **Read (`Read` method)**:
   - Parses resource ID to get framework_id and requirement_id
   - Executes GraphQL query to fetch requirement by ID
   - Handles 404 errors (removes from state)
   - Converts API response to state model

3. **Update (`Update` method)**:
   - Similar to Create but uses `updateComplianceRequirement` mutation
   - Updates all fields including controls

4. **Delete (`Delete` method)**:
   - Executes `destroyComplianceRequirement` mutation
   - Uses requirement ID from state

5. **Import (`ImportState` method)**:
   - Supports importing existing requirements using ID format

**Helper Functions:**

1. `validateControls`: Validates that controls have appropriate fields based on control_type
   - Returns diagnostics with warnings/errors
   - Validates at resource level (not schema level) to handle cross-field validation

2. `complianceRequirementToStateModel`: Converts API response to Terraform state model
   - Handles value type conversion (interface{} to string)
   - Sets null values appropriately
   - Converts control types to lowercase for consistency

3. `formatControlsForGraphQL`: Formats controls array for GraphQL mutation input
   - Builds GraphQL input string manually
   - Handles value type detection (boolean, number, string)
   - Properly escapes strings
   - Formats controlType as enum string

4. `escapeGraphQLString`: Escapes special characters in GraphQL strings
   - Handles backslashes, quotes, newlines, tabs

**GraphQL Query Structure:**

The implementation assumes the following GraphQL API structure (needs verification):
- Mutation: `createComplianceRequirement(input: {frameworkId, name, description, controls})`
- Mutation: `updateComplianceRequirement(input: {id, name, description, controls})`
- Mutation: `destroyComplianceRequirement(input: {id})`
- Query: `complianceFramework(id:) { requirements(id:) { nodes { ... } } }`

#### 3. Acceptance Tests (`internal/provider/resource_gitlab_compliance_requirement_test.go`)

**Test Cases:**

1. `TestAccGitlabComplianceRequirement_basic`:
   - Tests basic CRUD with internal control
   - Tests import functionality
   - Tests update operation

2. `TestAccGitlabComplianceRequirement_withExternalControl`:
   - Tests creation with external control
   - Validates external_url and secret_token handling

3. `TestAccGitlabComplianceRequirement_withMultipleControls`:
   - Tests requirement with both internal and external controls
   - Validates multiple controls can coexist

**Test Helper:**
- `testAcc_GitlabComplianceRequirement_CheckDestroy`: Verifies resources are properly deleted
- Uses GraphQL query to check if requirement still exists

**Test Requirements:**
- Requires GitLab Enterprise Edition (EE)
- Requires Premium or Ultimate license
- Uses `testutil.SkipIfCE(t)` to skip on Community Edition

#### 4. Example Usage (`examples/resources/gitlab_compliance_requirement/resource.tf`)

Demonstrates:
- Creating a compliance framework first
- Creating a requirement with both internal and external controls
- Referencing framework_id from the framework resource

## Technical Challenges and Solutions

### Challenge 1: GraphQL Input Formatting for Nested Structures
**Problem**: GraphQL mutations require properly formatted input for nested control structures, which can't be easily done with simple string formatting.

**Solution**: Created `formatControlsForGraphQL` function that:
- Builds GraphQL input strings manually
- Handles different value types appropriately
- Properly escapes strings
- Formats as GraphQL input syntax (not JSON)

### Challenge 2: Dynamic Value Types in Expressions
**Problem**: Expression values can be strings, booleans, or numbers, but Terraform schema requires a specific type.

**Solution**: 
- Store values as strings in Terraform state
- Parse and detect type during GraphQL formatting
- Handle boolean strings ("true"/"false")
- Attempt JSON number parsing, fallback to string
- Convert back to appropriate type when reading from API

### Challenge 3: Conditional Field Validation
**Problem**: Different fields are required based on `control_type`, but schema validators don't support cross-field validation easily.

**Solution**: Implemented resource-level validation in `validateControls` method that:
- Checks all controls after reading from plan
- Validates required fields based on control_type
- Returns diagnostics with appropriate error messages
- Provides warnings for unused fields

### Challenge 4: API Response Structure Uncertainty
**Problem**: Exact GraphQL API structure wasn't documented, had to infer from patterns.

**Solution**: 
- Followed existing `gitlab_compliance_framework` pattern
- Made assumptions based on typical GraphQL patterns
- Added comments requesting mentor review
- Structured code to be easily adjustable if API differs

## Code Structure Analysis

### Is the Implementation Over-Engineered?

**Review:**
- ✅ Uses existing patterns (not reinventing the wheel)
- ✅ No unnecessary abstractions
- ✅ Helper functions are focused and necessary
- ✅ Validation is at appropriate level
- ✅ GraphQL formatting is required due to nested structure complexity
- ✅ Follows single responsibility principle

**Conclusion**: The implementation is **not over-engineered**. All code serves a purpose:
- GraphQL formatting is necessary due to nested structure
- Validation is needed for cross-field rules
- Type conversion is needed for API compatibility
- All functions are focused and have clear purposes

## Known Limitations and Future Considerations

1. **API Verification Needed**: The GraphQL mutation/query names and structures need verification against actual GitLab API
2. **Error Handling**: May need additional error handling based on actual API responses
3. **Value Type Handling**: The string-based value handling might need refinement based on actual API behavior
4. **Testing**: Tests require GitLab EE which may limit local testing capability

## Testing Strategy

### Local Testing Requirements
- GitLab Enterprise Edition (EE)
- Premium or Ultimate license
- Can use Docker Compose: `make testacc-up SERVICE=gitlab-ee`
- Or use existing GitLab EE instance with appropriate credentials

### Test Coverage
- ✅ Basic CRUD operations
- ✅ Internal controls
- ✅ External controls  
- ✅ Multiple controls
- ✅ Import functionality
- ✅ Update operations

### Missing Test Coverage (Future)
- Error scenarios (invalid framework_id, etc.)
- Edge cases (empty controls, special characters in values)
- Large number of controls

## Next Steps for Mentor Review

1. **Verify GraphQL API Structure**: Confirm mutation names and query structure
2. **Review GraphQL Input Formatting**: Ensure the manual string building approach is correct
3. **Value Type Handling**: Confirm if string-based value handling is appropriate
4. **API Response Structure**: Verify response structs match actual API responses
5. **Error Scenarios**: Review if additional error handling is needed
6. **Testing Recommendations**: Any additional test cases needed?

## Commits and Branch

- **Branch**: `issue-6484-compliance-requirement`
- **Based on**: `main` branch
- **Files Changed**: 4 new files created, no modifications to existing files

## References

- Existing implementation: `internal/provider/resource_gitlab_compliance_framework.go`
- GraphQL API docs: [GitLab GraphQL API Reference](https://docs.gitlab.com/api/graphql/reference/)
- Terraform Plugin Framework: [HashiCorp Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework)

---

**Implementation Date**: [Current Date]  
**Status**: Ready for mentor review and testing  
**Dependencies**: GitLab EE with Premium/Ultimate license for testing

