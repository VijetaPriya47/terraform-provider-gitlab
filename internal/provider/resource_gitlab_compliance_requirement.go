package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	gitlab "gitlab.com/gitlab-org/api/client-go"
	"gitlab.com/gitlab-org/terraform-provider-gitlab/internal/provider/api"
	"gitlab.com/gitlab-org/terraform-provider-gitlab/internal/provider/utils"
)

// Ensure the implementation satisfies the expected interfaces.
var (
	_ resource.Resource                = &gitlabComplianceRequirementResource{}
	_ resource.ResourceWithConfigure   = &gitlabComplianceRequirementResource{}
	_ resource.ResourceWithImportState = &gitlabComplianceRequirementResource{}
)

func init() {
	registerResource(NewGitLabComplianceRequirementResource)
}

func NewGitLabComplianceRequirementResource() resource.Resource {
	return &gitlabComplianceRequirementResource{}
}

type gitlabComplianceRequirementResource struct {
	client *gitlab.Client
}

type gitlabComplianceRequirementResourceModel struct {
	ID          types.String                           `tfsdk:"id"`
	FrameworkID types.String                           `tfsdk:"framework_id"`
	Name        types.String                           `tfsdk:"name"`
	Description types.String                           `tfsdk:"description"`
	Controls    []gitlabComplianceRequirementControlModel `tfsdk:"controls"`
}

type gitlabComplianceRequirementControlModel struct {
	Name        types.String                                    `tfsdk:"name"`
	ControlType types.String                                    `tfsdk:"control_type"`
	Expression  *gitlabComplianceRequirementExpressionModel     `tfsdk:"expression"`
	ExternalURL types.String                                    `tfsdk:"external_url"`
	SecretToken types.String                                    `tfsdk:"secret_token"`
}

type gitlabComplianceRequirementExpressionModel struct {
	Field    types.String `tfsdk:"field"`
	Operator types.String `tfsdk:"operator"`
	Value    types.String `tfsdk:"value"`
}

func (r *gitlabComplianceRequirementResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_compliance_requirement"
}

func (r *gitlabComplianceRequirementResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `The ` + "`" + `gitlab_compliance_requirement` + "`" + ` resource allows to manage the lifecycle of compliance framework requirements and their controls.

-> This resource requires a GitLab Enterprise instance with a Premium license.

**Upstream API**: [GitLab GraphQL API docs](https://docs.gitlab.com/api/graphql/reference/#mutationcreatecompliancerequirement)`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The ID of this Terraform resource. In the format of `<framework_id>:<requirement_id>`.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"framework_id": schema.StringAttribute{
				MarkdownDescription: "Globally unique ID of the compliance framework.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name for the compliance requirement.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Description for the compliance requirement.",
				Required:            true,
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"controls": schema.ListNestedAttribute{
				MarkdownDescription: "List of controls for this compliance requirement.",
				Required:            true,
				Validators:          []validator.List{listvalidator.SizeAtLeast(1)},
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"name": schema.StringAttribute{
							MarkdownDescription: "Name of the control.",
							Required:            true,
							Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
						},
						"control_type": schema.StringAttribute{
							MarkdownDescription: "Type of control. Must be either `internal` or `external`.",
							Required:            true,
							Validators: []validator.String{
								stringvalidator.OneOfCaseInsensitive("internal", "external"),
							},
						},
						"expression": schema.SingleNestedAttribute{
							MarkdownDescription: "Expression configuration for internal controls. Required when `control_type` is `internal`.",
							Optional:            true,
							Attributes: map[string]schema.Attribute{
								"field": schema.StringAttribute{
									MarkdownDescription: "Field name to evaluate.",
									Required:            true,
								},
								"operator": schema.StringAttribute{
									MarkdownDescription: "Operator to use for comparison.",
									Required:            true,
								},
								"value": schema.StringAttribute{
									MarkdownDescription: "Value to compare against.",
									Required:            true,
								},
							},
						},
						"external_url": schema.StringAttribute{
							MarkdownDescription: "External URL for external controls. Required when `control_type` is `external`.",
							Optional:            true,
						},
						"secret_token": schema.StringAttribute{
							MarkdownDescription: "Secret token for external controls.",
							Optional:            true,
							Sensitive:           true,
						},
					},
				},
			},
		},
	}
}

// Configure adds the provider configured client to the resource.
func (r *gitlabComplianceRequirementResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	// Prevent panic if the provider has not been configured.
	if req.ProviderData == nil {
		return
	}

	resourceData := req.ProviderData.(*GitLabResourceData)
	r.client = resourceData.Client
}

// Validate controls based on control_type
func (r *gitlabComplianceRequirementResource) validateControls(ctx context.Context, controls []gitlabComplianceRequirementControlModel) diag.Diagnostics {
	var diags diag.Diagnostics

	for i, control := range controls {
		controlType := strings.ToUpper(control.ControlType.ValueString())
		
		if controlType == "INTERNAL" {
			if control.Expression == nil {
				diags.AddAttributeError(
					path.Root("controls").AtListIndex(i).AtName("expression"),
					"Expression required for internal controls",
					fmt.Sprintf("Control %d with type 'internal' must have an expression", i),
				)
			}
			if !control.ExternalURL.IsNull() {
				diags.AddAttributeWarning(
					path.Root("controls").AtListIndex(i).AtName("external_url"),
					"External URL not used for internal controls",
					"external_url is ignored for internal control types",
				)
			}
		} else if controlType == "EXTERNAL" {
			if control.Expression != nil {
				diags.AddAttributeWarning(
					path.Root("controls").AtListIndex(i).AtName("expression"),
					"Expression not used for external controls",
					"expression is ignored for external control types",
				)
			}
			if control.ExternalURL.IsNull() || control.ExternalURL.IsUnknown() {
				diags.AddAttributeError(
					path.Root("controls").AtListIndex(i).AtName("external_url"),
					"External URL required for external controls",
					fmt.Sprintf("Control %d with type 'external' must have an external_url", i),
				)
			}
		}
	}

	return diags
}

// Helper function to convert API response to state model
func (r *gitlabComplianceRequirementResource) complianceRequirementToStateModel(
	apiRequirement *api.GraphQLComplianceRequirement,
	frameworkID string,
	data *gitlabComplianceRequirementResourceModel,
) diag.Diagnostics {
	var diags diag.Diagnostics

	data.ID = types.StringValue(utils.BuildTwoPartID(&frameworkID, &apiRequirement.ID))
	data.FrameworkID = types.StringValue(frameworkID)
	data.Name = types.StringValue(apiRequirement.Name)
	data.Description = types.StringValue(apiRequirement.Description)

	// Convert controls
	data.Controls = make([]gitlabComplianceRequirementControlModel, len(apiRequirement.Controls))
	for i, apiControl := range apiRequirement.Controls {
		controlModel := gitlabComplianceRequirementControlModel{
			Name:        types.StringValue(apiControl.Name),
			ControlType: types.StringValue(strings.ToLower(apiControl.ControlType)),
		}

		if apiControl.ControlType == "INTERNAL" && apiControl.Expression != nil {
			// Convert value to string
			valueStr := ""
			switch v := apiControl.Expression.Value.(type) {
			case string:
				valueStr = v
			case bool:
				valueStr = fmt.Sprintf("%t", v)
			case float64:
				valueStr = fmt.Sprintf("%g", v)
			default:
				valueBytes, _ := json.Marshal(v)
				valueStr = string(valueBytes)
			}

			controlModel.Expression = &gitlabComplianceRequirementExpressionModel{
				Field:    types.StringValue(apiControl.Expression.Field),
				Operator: types.StringValue(apiControl.Expression.Operator),
				Value:    types.StringValue(valueStr),
			}
			controlModel.ExternalURL = types.StringNull()
			controlModel.SecretToken = types.StringNull()
		} else if apiControl.ControlType == "EXTERNAL" {
			controlModel.Expression = nil
			controlModel.ExternalURL = types.StringValue(apiControl.ExternalURL)
			if apiControl.SecretToken != "" {
				controlModel.SecretToken = types.StringValue(apiControl.SecretToken)
			} else {
				controlModel.SecretToken = types.StringNull()
			}
		}

		data.Controls[i] = controlModel
	}

	return diags
}

// Create creates a new upstream resource and adds it into the Terraform state.
func (r *gitlabComplianceRequirementResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var data *gitlabComplianceRequirementResourceModel

	// Read Terraform plan data into the model
	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate controls
	resp.Diagnostics.Append(r.validateControls(ctx, data.Controls)...)
	if resp.Diagnostics.HasError() {
		return
	}

	frameworkID := data.FrameworkID.ValueString()
	name := data.Name.ValueString()
	description := data.Description.ValueString()

	// Format controls for GraphQL input
	controlsStr := r.formatControlsForGraphQL(data.Controls)

	query := gitlab.GraphQLQuery{
		Query: fmt.Sprintf(`
			mutation {
				createComplianceRequirement(
					input: {
						frameworkId: "%s",
						name: "%s",
						description: "%s",
						controls: %s
					}
				) {
					requirement {
						id,
						name,
						description,
						controls {
							name,
							controlType,
							expression {
								field,
								operator,
								value
							},
							externalUrl,
							secretToken
						}
					}
					errors
				}
			}`, frameworkID, escapeGraphQLString(name), escapeGraphQLString(description), controlsStr),
	}

	tflog.Debug(ctx, "executing GraphQL Query to create compliance requirement", map[string]any{
		"query": query.Query,
	})

	var response createComplianceRequirementResponse
	if _, err := r.client.GraphQL.Do(query, &response); err != nil {
		resp.Diagnostics.AddError("GitLab API error occurred", fmt.Sprintf("Unable to create compliance requirement: %s", err.Error()))
		return
	}

	// Check response for errors
	var allerr string
	if len(response.Errors) > 0 {
		for i, err := range response.Errors {
			allerr += fmt.Sprintf("Error %d Message: %s\n", i, err.Message)
		}
	}
	if len(response.Data.CreateComplianceRequirement.Errors) > 0 {
		for i, err := range response.Data.CreateComplianceRequirement.Errors {
			allerr += fmt.Sprintf("Error %d Message: %s\n", i, err)
		}
	}
	if len(allerr) > 0 {
		resp.Diagnostics.AddError("GitLab GraphQL error occurred", allerr)
		return
	}

	// Persist API response in state model
	resp.Diagnostics.Append(r.complianceRequirementToStateModel(&response.Data.CreateComplianceRequirement.Requirement, frameworkID, data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Log the creation of the resource
	tflog.Debug(ctx, "created a compliance requirement", map[string]any{
		"id":          data.ID.ValueString(),
		"framework_id": data.FrameworkID.ValueString(),
		"name":        data.Name.ValueString(),
	})

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Read refreshes the Terraform state with the latest data.
func (r *gitlabComplianceRequirementResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var data *gitlabComplianceRequirementResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Read requirement information from resource ID
	frameworkID, requirementID, err := utils.ParseTwoPartID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid resource ID format",
			fmt.Sprintf("The resource ID '%s' has an invalid format. It should be '<framework_id>:<requirement_id>'. Error: %s", data.ID.ValueString(), err.Error()),
		)
		return
	}

	query := gitlab.GraphQLQuery{
		Query: fmt.Sprintf(`
			query {
				complianceFramework(id: "%s") {
					id,
					requirements(id: "%s") {
						nodes {
							id,
							name,
							description,
							controls {
								name,
								controlType,
								expression {
									field,
									operator,
									value
								},
								externalUrl,
								secretToken
							}
						}
					}
				}
			}`, frameworkID, requirementID),
	}

	tflog.Debug(ctx, "executing GraphQL Query to retrieve current compliance requirement", map[string]any{
		"query": query.Query,
	})

	var response ComplianceRequirementResponse
	if _, err := r.client.GraphQL.Do(query, &response); err != nil {
		if api.Is404(err) {
			tflog.Debug(ctx, "compliance requirement does not exist, removing from state", map[string]any{
				"framework_id": frameworkID, "requirement_id": requirementID,
			})
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("GitLab API error occurred", fmt.Sprintf("Unable to read compliance requirement details: %s", err.Error()))
		return
	}

	// Error if 0 or >1 compliance requirement was returned
	if len(response.Data.ComplianceFramework.Requirements.Nodes) != 1 {
		resp.Diagnostics.AddError("Compliance Requirement not found", fmt.Sprintf("Unable to find Compliance Requirement: %s in framework: %s", requirementID, frameworkID))
		return
	}

	// Persist API response in state model
	resp.Diagnostics.Append(r.complianceRequirementToStateModel(&response.Data.ComplianceFramework.Requirements.Nodes[0], frameworkID, data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Update updates the resource in-place.
func (r *gitlabComplianceRequirementResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var data *gitlabComplianceRequirementResourceModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Validate controls
	resp.Diagnostics.Append(r.validateControls(ctx, data.Controls)...)
	if resp.Diagnostics.HasError() {
		return
	}

	frameworkID, requirementID, err := utils.ParseTwoPartID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid resource ID format",
			fmt.Sprintf("The resource ID '%s' has an invalid format. It should be '<framework_id>:<requirement_id>'. Error: %s", data.ID.ValueString(), err.Error()),
		)
		return
	}

	name := data.Name.ValueString()
	description := data.Description.ValueString()
	controlsStr := r.formatControlsForGraphQL(data.Controls)

	query := gitlab.GraphQLQuery{
		Query: fmt.Sprintf(`
			mutation {
				updateComplianceRequirement(
					input: {
						id: "%s",
						name: "%s",
						description: "%s",
						controls: %s
					}
				) {
					requirement {
						id,
						name,
						description,
						controls {
							name,
							controlType,
							expression {
								field,
								operator,
								value
							},
							externalUrl,
							secretToken
						}
					}
					errors
				}
			}`, requirementID, escapeGraphQLString(name), escapeGraphQLString(description), controlsStr),
	}

	tflog.Debug(ctx, "executing GraphQL Query to update compliance requirement", map[string]any{
		"query": query.Query,
	})

	var response updateComplianceRequirementResponse
	if _, err := r.client.GraphQL.Do(query, &response); err != nil {
		resp.Diagnostics.AddError("GitLab API error occurred", fmt.Sprintf("Unable to update compliance requirement: %s", err.Error()))
		return
	}

	// Check response for errors
	var allerr string
	if len(response.Errors) > 0 {
		for i, err := range response.Errors {
			allerr += fmt.Sprintf("Error %d Message: %s\n", i, err.Message)
		}
	}
	if len(response.Data.UpdateComplianceRequirement.Errors) > 0 {
		for i, err := range response.Data.UpdateComplianceRequirement.Errors {
			allerr += fmt.Sprintf("Error %d Message: %s\n", i, err)
		}
	}
	if len(allerr) > 0 {
		resp.Diagnostics.AddError("GitLab GraphQL error occurred", allerr)
		return
	}

	// Persist API response in state model
	resp.Diagnostics.Append(r.complianceRequirementToStateModel(&response.Data.UpdateComplianceRequirement.Requirement, frameworkID, data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Log the update of the resource
	tflog.Debug(ctx, "updated a compliance requirement", map[string]any{
		"id":           data.ID.ValueString(),
		"framework_id": data.FrameworkID.ValueString(),
		"name":         data.Name.ValueString(),
	})

	// Save updated data into Terraform state
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// Delete removes the resource.
func (r *gitlabComplianceRequirementResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var data *gitlabComplianceRequirementResourceModel

	// Read Terraform prior state data into the model
	resp.Diagnostics.Append(req.State.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	_, requirementID, err := utils.ParseTwoPartID(data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError(
			"Invalid resource ID format",
			fmt.Sprintf("The resource ID '%s' has an invalid format. It should be '<framework_id>:<requirement_id>'. Error: %s", data.ID.ValueString(), err.Error()),
		)
		return
	}

	query := gitlab.GraphQLQuery{
		Query: fmt.Sprintf(`
			mutation {
				destroyComplianceRequirement(
					input: {
						id: "%s"
					}
				) {
					errors
				}
			}`, requirementID),
	}

	tflog.Debug(ctx, "executing GraphQL Query to delete compliance requirement", map[string]any{
		"query": query.Query,
	})

	if _, err := r.client.GraphQL.Do(query, nil); err != nil {
		resp.Diagnostics.AddError("GitLab API error occurred", fmt.Sprintf("Unable to delete compliance requirement: %s", err.Error()))
		return
	}
}

func (r *gitlabComplianceRequirementResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

// Helper function to format controls for GraphQL input
func (r *gitlabComplianceRequirementResource) formatControlsForGraphQL(controls []gitlabComplianceRequirementControlModel) string {
	var controlStrings []string

	for _, control := range controls {
		controlType := strings.ToUpper(control.ControlType.ValueString())
		var controlStr string

		if controlType == "INTERNAL" && control.Expression != nil {
			// Parse value properly
			valueStr := control.Expression.Value.ValueString()
			var graphqlValue string

			// Check if it's a boolean
			if valueStr == "true" || valueStr == "false" {
				graphqlValue = valueStr
			} else {
				// Check if it's a number
				var num float64
				if err := json.Unmarshal([]byte(valueStr), &num); err == nil {
					graphqlValue = valueStr
				} else {
					// It's a string, need to quote it
					graphqlValue = fmt.Sprintf(`"%s"`, escapeGraphQLString(valueStr))
				}
			}

			controlStr = fmt.Sprintf(`{
				name: "%s",
				controlType: %s,
				expression: {
					field: "%s",
					operator: "%s",
					value: %s
				}
			}`, escapeGraphQLString(control.Name.ValueString()), fmt.Sprintf(`"%s"`, controlType), 
				escapeGraphQLString(control.Expression.Field.ValueString()),
				escapeGraphQLString(control.Expression.Operator.ValueString()),
				graphqlValue)
		} else if controlType == "EXTERNAL" {
			controlStr = fmt.Sprintf(`{
				name: "%s",
				controlType: %s,
				externalUrl: "%s"`, 
				escapeGraphQLString(control.Name.ValueString()), 
				fmt.Sprintf(`"%s"`, controlType),
				escapeGraphQLString(control.ExternalURL.ValueString()))
			
			if !control.SecretToken.IsNull() && !control.SecretToken.IsUnknown() {
				controlStr += fmt.Sprintf(`,
				secretToken: "%s"`, escapeGraphQLString(control.SecretToken.ValueString()))
			}
			
			controlStr += "\n\t\t}"
		}

		controlStrings = append(controlStrings, controlStr)
	}

	return fmt.Sprintf("[%s]", strings.Join(controlStrings, ","))
}

// Helper function to escape GraphQL strings
func escapeGraphQLString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\t", "\\t")
	return s
}

// Response types for GraphQL API
type createComplianceRequirementResponse struct {
	Data struct {
		CreateComplianceRequirement struct {
			Requirement api.GraphQLComplianceRequirement `json:"requirement"`
			Errors      []string                         `json:"errors"`
		} `json:"createComplianceRequirement"`
	} `json:"data"`
	Errors []struct {
		Message   string `json:"message"`
		Locations []struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"locations"`
		Path []string `json:"path"`
	} `json:"errors"`
}

type updateComplianceRequirementResponse struct {
	Data struct {
		UpdateComplianceRequirement struct {
			Requirement api.GraphQLComplianceRequirement `json:"requirement"`
			Errors      []string                         `json:"errors"`
		} `json:"updateComplianceRequirement"`
	} `json:"data"`
	Errors []struct {
		Message   string `json:"message"`
		Locations []struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"locations"`
		Path []string `json:"path"`
	} `json:"errors"`
}

type ComplianceRequirementResponse struct {
	Data struct {
		ComplianceFramework struct {
			ID           string `json:"id"`
			Requirements struct {
				Nodes []api.GraphQLComplianceRequirement `json:"nodes"`
			} `json:"requirements"`
		} `json:"complianceFramework"`
	} `json:"data"`
}

