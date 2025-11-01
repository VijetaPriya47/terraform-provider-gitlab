//go:build acceptance
// +build acceptance

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	gitlab "gitlab.com/gitlab-org/api/client-go"
	"gitlab.com/gitlab-org/terraform-provider-gitlab/internal/provider/testutil"
	"gitlab.com/gitlab-org/terraform-provider-gitlab/internal/provider/api"
	"gitlab.com/gitlab-org/terraform-provider-gitlab/internal/provider/utils"
)

func TestAccGitlabComplianceRequirement_basic(t *testing.T) {
	testutil.SkipIfCE(t)

	testGroup := testutil.CreateGroups(t, 1)[0]
	framework := testutil.CreateComplianceFramework(t, testGroup)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAcc_GitlabComplianceRequirement_CheckDestroy,
		Steps: []resource.TestStep{
			// Create a compliance requirement with internal control
			{
				Config: fmt.Sprintf(`
					resource "gitlab_compliance_requirement" "foo" {
						framework_id = "%s"
						name = "Compliance Requirement"
						description = "A test Compliance Requirement"
						controls {
							name = "scanner_dep_scanning_running"
							control_type = "internal"
							expression {
								field = "scanner_dep_scanning_running"
								operator = "equals"
								value = "true"
							}
						}
					}
				`, framework.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("gitlab_compliance_requirement.foo", "id"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.foo", "name", "Compliance Requirement"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.foo", "description", "A test Compliance Requirement"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.foo", "controls.#", "1"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.foo", "controls.0.name", "scanner_dep_scanning_running"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.foo", "controls.0.control_type", "internal"),
				),
			},
			{
				ResourceName:      "gitlab_compliance_requirement.foo",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateVerifyIgnore: []string{
					"controls.0.secret_token", // Secret tokens may not be returned by API
				},
			},
			// Update name and description
			{
				Config: fmt.Sprintf(`
					resource "gitlab_compliance_requirement" "foo" {
						framework_id = "%s"
						name = "Compliance Requirement Updated"
						description = "A test Compliance Requirement update"
						controls {
							name = "scanner_dep_scanning_running"
							control_type = "internal"
							expression {
								field = "scanner_dep_scanning_running"
								operator = "equals"
								value = "true"
							}
						}
					}
				`, framework.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.foo", "name", "Compliance Requirement Updated"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.foo", "description", "A test Compliance Requirement update"),
				),
			},
		},
	})
}

func TestAccGitlabComplianceRequirement_withExternalControl(t *testing.T) {
	testutil.SkipIfCE(t)

	testGroup := testutil.CreateGroups(t, 1)[0]
	framework := testutil.CreateComplianceFramework(t, testGroup)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAcc_GitlabComplianceRequirement_CheckDestroy,
		Steps: []resource.TestStep{
			// Create a compliance requirement with external control
			{
				Config: fmt.Sprintf(`
					resource "gitlab_compliance_requirement" "bar" {
						framework_id = "%s"
						name = "External Audit Requirement"
						description = "Requirement with external control"
						controls {
							name = "External Audit Report"
							control_type = "external"
							external_url = "https://example.com/audit-report"
							secret_token = "supersecrettoken"
						}
					}
				`, framework.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("gitlab_compliance_requirement.bar", "id"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.bar", "name", "External Audit Requirement"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.bar", "controls.#", "1"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.bar", "controls.0.name", "External Audit Report"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.bar", "controls.0.control_type", "external"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.bar", "controls.0.external_url", "https://example.com/audit-report"),
				),
			},
		},
	})
}

func TestAccGitlabComplianceRequirement_withMultipleControls(t *testing.T) {
	testutil.SkipIfCE(t)

	testGroup := testutil.CreateGroups(t, 1)[0]
	framework := testutil.CreateComplianceFramework(t, testGroup)

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAcc_GitlabComplianceRequirement_CheckDestroy,
		Steps: []resource.TestStep{
			// Create a compliance requirement with both internal and external controls
			{
				Config: fmt.Sprintf(`
					resource "gitlab_compliance_requirement" "baz" {
						framework_id = "%s"
						name = "Multiple Controls Requirement"
						description = "Requirement with multiple controls"
						controls {
							name = "scanner_dep_scanning_running"
							control_type = "internal"
							expression {
								field = "scanner_dep_scanning_running"
								operator = "equals"
								value = "true"
							}
						}
						controls {
							name = "External Audit Report"
							control_type = "external"
							external_url = "https://example.com/audit-report"
						}
					}
				`, framework.ID),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrSet("gitlab_compliance_requirement.baz", "id"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.baz", "controls.#", "2"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.baz", "controls.0.control_type", "internal"),
					resource.TestCheckResourceAttr("gitlab_compliance_requirement.baz", "controls.1.control_type", "external"),
				),
			},
		},
	})
}

func testAcc_GitlabComplianceRequirement_CheckDestroy(s *terraform.State) error {
	for _, rs := range s.RootModule().Resources {
		if rs.Type != "gitlab_compliance_requirement" {
			continue
		}

		frameworkID, requirementID, err := utils.ParseTwoPartID(rs.Primary.ID)
		if err != nil {
			return fmt.Errorf("Error parsing ID: %v", err)
		}

		// Try to read the requirement to verify it's been deleted
		query := gitlab.GraphQLQuery{
			Query: fmt.Sprintf(`
				query {
					complianceFramework(id: "%s") {
						requirements(id: "%s") {
							nodes {
								id
							}
						}
					}
				}`, frameworkID, requirementID),
		}

		type response struct {
			Data struct {
				ComplianceFramework struct {
					Requirements struct {
						Nodes []struct {
							ID string `json:"id"`
						} `json:"nodes"`
					} `json:"requirements"`
				} `json:"complianceFramework"`
			} `json:"data"`
		}

		var resp response
		_, err = testutil.TestGitlabClient.GraphQL.Do(query, &resp)
		if err != nil {
			// If we get an error, assume the requirement was deleted
			return nil
		}

		if len(resp.Data.ComplianceFramework.Requirements.Nodes) > 0 {
			return fmt.Errorf("Compliance requirement %s still exists", requirementID)
		}
	}

	return nil
}

