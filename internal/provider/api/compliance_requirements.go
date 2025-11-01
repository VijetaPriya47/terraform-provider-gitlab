package api

// GraphQLComplianceRequirement represents a compliance requirement from the GraphQL API
type GraphQLComplianceRequirement struct {
	ID          string                          `json:"id"` // Globally unique ID
	Name        string                          `json:"name"`
	Description string                          `json:"description"`
	Controls    []GraphQLComplianceRequirementControl `json:"controls"`
}

// GraphQLComplianceRequirementControl represents a control within a compliance requirement
type GraphQLComplianceRequirementControl struct {
	Name        string                                 `json:"name"`
	ControlType string                                 `json:"controlType"` // "INTERNAL" or "EXTERNAL"
	Expression  *GraphQLComplianceRequirementExpression `json:"expression,omitempty"`
	ExternalURL string                                 `json:"externalUrl,omitempty"`
	SecretToken string                                 `json:"secretToken,omitempty"`
}

// GraphQLComplianceRequirementExpression represents an expression for internal controls
type GraphQLComplianceRequirementExpression struct {
	Field    string      `json:"field"`
	Operator string      `json:"operator"`
	Value    interface{} `json:"value"` // Can be string, bool, or number
}

