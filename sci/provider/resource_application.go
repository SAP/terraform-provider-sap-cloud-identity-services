package provider

import (
	"context"
	"fmt"

	"github.com/SAP/terraform-provider-sap-cloud-identity-services/internal/cli"
	"github.com/SAP/terraform-provider-sap-cloud-identity-services/internal/utils"

	"github.com/hashicorp/terraform-plugin-framework-validators/int32validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/objectvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/boolplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int32planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/listplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/objectplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"

	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const (
	chargedApplicationType = "charged"
)

var (
	sourceValues                        = []string{"Identity Directory", "Corporate Identity Provider", "Expression"}
	ssoValues                           = []string{"openIdConnect", "saml2", "saml2oidc"}
	usersTypeValues                     = []string{"public", "employee", "customer", "partner", "external", "onboardee"}
	subjectNameIdentifierFunctionValues = []string{"none", "upperCase", "lowerCase"}
	maxExchangePeriodValues             = []string{"unlimited", "maxSessionValidity", "initialRefreshTokenValidity", "custom"}
	refreshTokenRotationScenarioValues  = []string{"off", "online", "mobile"}
	accessTokenFormatValues             = []string{"default", "jwt", "opaque"}
	restrictedGrantTypesValues          = []string{"clientCredentials", "authorizationCode", "refreshToken", "password", "implicit", "jwtBearer", "authorizationCodePkceS256", "tokenExchange"}
	saml2AppNameIdFormatValues          = []string{"urn:oasis:names:tc:SAML:1.1:nameid-format:unspecified", "urn:oasis:names:tc:SAML:1.1:nameid-format:emailAddress", "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", "urn:oasis:names:tc:SAML:2.0:nameid-format:transient"}
	responseElementsToEncrypt           = []string{"none", "wholeAssertion", "subjectNameId", "attributes", "subjectNameIdAndAttributes"}
	typeOfAppValues                     = []string{"identityInstance", "subscription", "reuseInstance", "xsuaa"}
)

func newApplicationResource() resource.Resource {
	return &applicationResource{}
}

type applicationResource struct {
	cli *cli.SciClient
}

func (d *applicationResource) Configure(_ context.Context, req resource.ConfigureRequest, _ *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}

	d.cli = req.ProviderData.(*cli.SciClient)
}

func (r *applicationResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_application"
}

func (r *applicationResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: `Creates an application in the SAP Cloud Identity Services.`,
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Id of the application",
				Computed:            true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
				},
			},
			"name": schema.StringAttribute{
				MarkdownDescription: "Name of the application",
				Required:            true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 255),
				},
			},
			"display_name": schema.StringAttribute{
				MarkdownDescription: "Display name of the application shown on the logon screen.",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 255),
				},
			},
			"description": schema.StringAttribute{
				MarkdownDescription: "Free text description of the Application",
				Optional:            true,
				Validators: []validator.String{
					stringvalidator.LengthBetween(1, 255),
				},
			},
			"parent_application_id": schema.StringAttribute{
				MarkdownDescription: "ID of the parent, from which the application will inherit its configurations",
				Optional:            true,
				Validators: []validator.String{
					utils.ValidUUID(),
				},
			},
			"multi_tenant_app": schema.BoolAttribute{
				MarkdownDescription: "Only for Internal Use",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Bool{
					boolplanmodifier.UseStateForUnknown(),
				},
			},
			"authentication_schema": schema.SingleNestedAttribute{
				MarkdownDescription: "Configure attributes particular to the schema \"urn:sap:identity:application:schemas:extension:sci:1.0:Authentication\"",
				Optional:            true,
				Computed:            true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
				Attributes: map[string]schema.Attribute{
					"sso_type": schema.StringAttribute{
						MarkdownDescription: "The preferred protocol for the application. " + utils.ValidValuesString(ssoValues),
						Optional:            true,
						Computed:            true,
						Validators: []validator.String{
							stringvalidator.OneOf(ssoValues...),
						},
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"subject_name_identifier": schema.SingleNestedAttribute{
						MarkdownDescription: "The attribute by which the application uses to identify the users. Used by the application to uniquely identify the user during logon.\n" +
							fmt.Sprintln("Identity Authentication sends the attribute to the application as :") +
							fmt.Sprintln("\t - subject in OpenID Connect tokens") +
							fmt.Sprintln("\t - name ID in SAML 2.0 assertions"),
						Optional: true,
						Computed: true,
						Validators: []validator.Object{
							objectvalidator.AlsoRequires(
								path.MatchRoot("authentication_schema").AtName("subject_name_identifier").AtName("source"),
								path.MatchRoot("authentication_schema").AtName("subject_name_identifier").AtName("value"),
							),
						},
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							"source": schema.StringAttribute{
								MarkdownDescription: utils.ValidValuesString(sourceValues),
								Optional:            true,
								Validators: []validator.String{
									stringvalidator.OneOf(sourceValues...),
								},
							},
							"value": schema.StringAttribute{
								MarkdownDescription: "If the source is Identity Directory, the only acceptable values are `none`, `uid`, `mail`, `loginName`, `displayName`, `personnelNumber`, `userUuid`",
								Optional:            true,
								Computed:            true,
								Validators: []validator.String{
									stringvalidator.LengthBetween(1, 255),
								},
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseStateForUnknown(),
								},
							},
							"fallback_attribute": schema.SingleNestedAttribute{
								MarkdownDescription: "The fallback attribute used to identify the user when the primary subject name identifier is not available.",
								Optional:            true,
								Attributes: map[string]schema.Attribute{
									"source": schema.StringAttribute{
										MarkdownDescription: "The source of the fallback attribute.",
										Computed:            true,
										Default:             stringdefault.StaticString(sourceValues[0]),
									},
									"value": schema.StringAttribute{
										MarkdownDescription: "The value of the fallback attribute. Possible values are: `none`, `uid`, `mail`, `loginName`, `displayName`, `personnelNumber`, `userUuid`.",
										Optional:            true,
										Validators: []validator.String{
											stringvalidator.LengthBetween(1, 255),
										},
									},
								},
							},
						},
					},
					"subject_name_identifier_function": schema.StringAttribute{
						MarkdownDescription: "Convert the subject name identifier to uppercase or lowercase. " + utils.ValidValuesString(subjectNameIdentifierFunctionValues),
						Optional:            true,
						Computed:            true,
						Validators: []validator.String{
							stringvalidator.OneOf(subjectNameIdentifierFunctionValues...),
						},
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"assertion_attributes": schema.ListNestedAttribute{
						MarkdownDescription: "User attributes to be sent to the application. The Source of these attributes is always the Identity Directory, thus only valid attribute values will be accepted.",
						Optional:            true,
						Computed:            true,
						Validators: []validator.List{
							listvalidator.AlsoRequires(
								path.MatchRoot("authentication_schema").AtName("assertion_attributes").AtAnyListIndex().AtName("attribute_name"),
								path.MatchRoot("authentication_schema").AtName("assertion_attributes").AtAnyListIndex().AtName("attribute_value"),
							),
						},
						PlanModifiers: []planmodifier.List{
							listplanmodifier.UseNonNullStateForUnknown(),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"attribute_name": schema.StringAttribute{
									MarkdownDescription: "Name of the attribute",
									Optional:            true,
									Computed:            true,
									Validators: []validator.String{
										stringvalidator.LengthBetween(1, 255),
									},
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseNonNullStateForUnknown(),
									},
								},
								"attribute_value": schema.StringAttribute{
									MarkdownDescription: "Value of the attribute.",
									Optional:            true,
									Computed:            true,
									Validators: []validator.String{
										stringvalidator.LengthBetween(1, 255),
									},
									PlanModifiers: []planmodifier.String{
										stringplanmodifier.UseNonNullStateForUnknown(),
									},
								},
								"inherited": schema.BoolAttribute{
									MarkdownDescription: "Indicates whether the attribute has been inherited from a parent application.",
									Computed:            true,
									PlanModifiers: []planmodifier.Bool{
										boolplanmodifier.UseNonNullStateForUnknown(),
									},
								},
							},
						},
					},
					"advanced_assertion_attributes": schema.ListNestedAttribute{
						MarkdownDescription: "Identical to the assertion attributes, except that the assertion attributes can come from other Sources.",
						Optional:            true,
						Validators: []validator.List{
							listvalidator.AlsoRequires(
								path.MatchRoot("authentication_schema").AtName("advanced_assertion_attributes").AtAnyListIndex().AtName("source"),
								path.MatchRoot("authentication_schema").AtName("advanced_assertion_attributes").AtAnyListIndex().AtName("attribute_name"),
								path.MatchRoot("authentication_schema").AtName("advanced_assertion_attributes").AtAnyListIndex().AtName("attribute_value"),
							),
							listvalidator.SizeAtLeast(1),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"source": schema.StringAttribute{
									MarkdownDescription: utils.ValidValuesString(sourceValues[1:]),
									Optional:            true,
									Validators: []validator.String{
										stringvalidator.OneOf(sourceValues[1:]...),
									},
								},
								"attribute_name": schema.StringAttribute{
									MarkdownDescription: "Name of the attribute",
									Optional:            true,
									Validators: []validator.String{
										stringvalidator.LengthBetween(1, 512),
									},
								},
								"attribute_value": schema.StringAttribute{
									MarkdownDescription: "Value of the attribute",
									Optional:            true,
									Validators: []validator.String{
										stringvalidator.LengthBetween(1, 512),
									},
								},
								"inherited": schema.BoolAttribute{
									MarkdownDescription: "Indicates whether the attribute has been inherited from a parent application.",
									Computed:            true,
									PlanModifiers: []planmodifier.Bool{
										boolplanmodifier.UseNonNullStateForUnknown(),
									},
								},
							},
						},
					},
					"default_authenticating_idp": schema.StringAttribute{
						MarkdownDescription: "A default identity provider can be used for users with any user domain, group and type. This identity provider is used when none of the defined authentication rules meets the criteria.",
						Optional:            true,
						Computed:            true,
						Validators: []validator.String{
							stringvalidator.LengthBetween(1, 128),
						},
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseStateForUnknown(),
						},
					},
					"conditional_authentication": schema.ListNestedAttribute{
						MarkdownDescription: "Define rules for authenticating identity provider according to email domain, user type, user group, and IP range. Each rule is evaluated by priority until the criteria of a rule are fulfilled.",
						Optional:            true,
						Validators: []validator.List{
							listvalidator.AlsoRequires(
								path.MatchRoot("authentication_schema").AtName("conditional_authentication").AtAnyListIndex().AtName("identity_provider_id"),
							),
							listvalidator.SizeAtLeast(1),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"identity_provider_id": schema.StringAttribute{
									MarkdownDescription: "The identity provider to delegate authentication to when all the defined conditions are met.",
									Optional:            true,
									Validators: []validator.String{
										stringvalidator.LengthBetween(1, 255),
									},
								},
								"user_type": schema.StringAttribute{
									MarkdownDescription: "The type of user to be authenticated." + utils.ValidValuesString(usersTypeValues),
									Optional:            true,
									Validators: []validator.String{
										stringvalidator.OneOf(usersTypeValues...),
										stringvalidator.AtLeastOneOf(
											path.MatchRoot("authentication_schema").AtName("conditional_authentication").AtAnyListIndex().AtName("user_group"),
											path.MatchRoot("authentication_schema").AtName("conditional_authentication").AtAnyListIndex().AtName("user_email_domain"),
											path.MatchRoot("authentication_schema").AtName("conditional_authentication").AtAnyListIndex().AtName("ip_network_range"),
										),
									},
								},
								"user_group": schema.StringAttribute{
									MarkdownDescription: "The user group to be authenticated.",
									Optional:            true,
									Validators: []validator.String{
										stringvalidator.LengthBetween(1, 255),
									},
								},
								"user_email_domain": schema.StringAttribute{
									MarkdownDescription: "Valid email domain to be authenticated.",
									Optional:            true,
									Validators: []validator.String{
										utils.ValidEmailDomain(),
									},
								},
								"ip_network_range": schema.StringAttribute{
									MarkdownDescription: "Valid IP range to be authenticated.",
									Optional:            true,
									Validators: []validator.String{
										utils.ValidIPAddress(),
									},
								},
							},
						},
					},
					"rest_api_authentication": schema.SingleNestedAttribute{
						MarkdownDescription: "Configure client authentication information for the application.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							"allow_public_client_flows": schema.BoolAttribute{
								MarkdownDescription: "Allow public client flows for environments where it is difficult to protect the client credential, such as mobile and desktop applications, and clients-side parts of web applications.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"public_client_apis": schema.SetAttribute{
								MarkdownDescription: "List of API names (from provided_apis) that are accessible to public clients. Only valid when allow_public_client_flows is true and all_apis_access is false.",
								Optional:            true,
								Computed:            true,
								ElementType:         types.StringType,
								PlanModifiers: []planmodifier.Set{
									setplanmodifier.UseStateForUnknown(),
								},
							},
							"all_apis_access": schema.BoolAttribute{
								MarkdownDescription: "Configure if public clients have unrestricted access to all APIs of the applications.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"allow_locking": schema.BoolAttribute{
								MarkdownDescription: "Enable or Disable Client ID locking. This option is enabled by default. Use this feature in cases when the client ID has a limited scope and the client ID secret(s) are automatically generated.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"unlock": schema.BoolAttribute{
								MarkdownDescription: "Lock or unlock the Client Id.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseNonNullStateForUnknown(),
								},
							},
						},
					},
					"provided_apis": schema.ListNestedAttribute{
						MarkdownDescription: "APIs provided by this application that can be consumed by other applications or referenced in public_client_apis.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.List{
							listplanmodifier.UseNonNullStateForUnknown(),
						},
						NestedObject: schema.NestedAttributeObject{
							Attributes: map[string]schema.Attribute{
								"name": schema.StringAttribute{
									MarkdownDescription: "The name of the provided API.",
									Required:            true,
								},
								"description": schema.StringAttribute{
									MarkdownDescription: "A description of the provided API.",
									Optional:            true,
									Computed:            true,
								},
							},
						},
					},
					"oidc_config": schema.SingleNestedAttribute{
						MarkdownDescription: "OpenID Connect (OIDC) configuration options for this application.",
						Optional:            true,
						Computed:            true,
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							"redirect_uris": schema.SetAttribute{
								MarkdownDescription: "A list of redirect URIs that the OpenID Provider is allowed to redirect to after authentication. Must contain 1 to 20 valid URIs.",
								ElementType:         types.StringType,
								Optional:            true,
								Validators: []validator.Set{
									setvalidator.SizeBetween(1, 20),
								},
							},
							"post_logout_redirect_uris": schema.SetAttribute{
								MarkdownDescription: "List of URIs to which the user will be redirected after logging out from the application. Can include up to 20 URIs.",
								ElementType:         types.StringType,
								Optional:            true,
								Validators: []validator.Set{
									setvalidator.SizeBetween(1, 20),
								},
							},
							"front_channel_logout_uris": schema.SetAttribute{
								MarkdownDescription: "List of front-channel logout URIs that support browser-based logout. Each must be a valid URL and up to 20 URIs are allowed.",
								ElementType:         types.StringType,
								Optional:            true,
								Validators: []validator.Set{
									setvalidator.SizeBetween(1, 20),
									setvalidator.ValueStringsAre(utils.ValidUrl()),
								},
							},
							"back_channel_logout_uris": schema.SetAttribute{
								MarkdownDescription: "List of back-channel logout URIs that support server-to-server logout notifications. Each must be a valid URL. Up to 20 URIs allowed.",
								ElementType:         types.StringType,
								Optional:            true,
								Validators: []validator.Set{
									setvalidator.SizeBetween(1, 20),
									setvalidator.ValueStringsAre(utils.ValidUrl()),
								},
							},
							"token_policy": schema.SingleNestedAttribute{
								MarkdownDescription: "Defines the token policy for the application.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Object{
									objectplanmodifier.UseStateForUnknown(),
								},
								Attributes: map[string]schema.Attribute{
									"jwt_validity": schema.Int32Attribute{
										MarkdownDescription: "JWT access token validity in seconds. Must be between 60 seconds (1 minute) and 43200 seconds (12 hours).",
										Optional:            true,
										Computed:            true,
										Validators: []validator.Int32{
											int32validator.Between(60, 43200),
										},
										PlanModifiers: []planmodifier.Int32{
											int32planmodifier.UseNonNullStateForUnknown(),
										},
									},
									"refresh_validity": schema.Int32Attribute{
										MarkdownDescription: "Refresh token validity in seconds. Can range from 0 to 15552000 seconds (180 days).",
										Optional:            true,
										Computed:            true,
										Validators: []validator.Int32{
											int32validator.Between(0, 15552000),
										},
										PlanModifiers: []planmodifier.Int32{
											int32planmodifier.UseNonNullStateForUnknown(),
										},
									},
									"refresh_parallel": schema.Int32Attribute{
										MarkdownDescription: "Maximum number of refresh tokens that can be used in parallel. Valid values range from 1 to 10.",
										Optional:            true,
										Computed:            true,
										Validators: []validator.Int32{
											int32validator.Between(1, 10),
										},
										PlanModifiers: []planmodifier.Int32{
											int32planmodifier.UseNonNullStateForUnknown(),
										},
									},
									"max_exchange_period": schema.StringAttribute{
										MarkdownDescription: "Maximum token exchange period. " + utils.ValidValuesString(maxExchangePeriodValues),
										Optional:            true,
										Computed:            true,
										Validators: []validator.String{
											stringvalidator.OneOf(maxExchangePeriodValues...),
										},
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseNonNullStateForUnknown(),
										},
									},
									"refresh_token_rotation_scenario": schema.StringAttribute{
										MarkdownDescription: "Defines the scenario for refresh token rotation. " + utils.ValidValuesString(refreshTokenRotationScenarioValues),
										Optional:            true,
										Computed:            true,
										Validators: []validator.String{
											stringvalidator.OneOf(refreshTokenRotationScenarioValues...),
										},
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseNonNullStateForUnknown(),
										},
									},
									"access_token_format": schema.StringAttribute{
										MarkdownDescription: "The format of the access token issued." + utils.ValidValuesString(accessTokenFormatValues),
										Optional:            true,
										Computed:            true,
										Validators: []validator.String{
											stringvalidator.OneOf(accessTokenFormatValues...),
										},
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseNonNullStateForUnknown(),
										},
									},
								},
							},
							"restricted_grant_types": schema.SetAttribute{
								MarkdownDescription: "Set of OAuth 2.0 grant types that are restricted for the application." + utils.ValidValuesString(restrictedGrantTypesValues),
								Optional:            true,
								Computed:            true,
								ElementType:         types.StringType,
								Validators: []validator.Set{
									setvalidator.ValueStringsAre(stringvalidator.OneOf(restrictedGrantTypesValues...)),
								},
								PlanModifiers: []planmodifier.Set{
									setplanmodifier.UseStateForUnknown(),
								},
							},
							"proxy_config": schema.SingleNestedAttribute{
								MarkdownDescription: "Optional proxy configuration including accepted ACR values.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Object{
									objectplanmodifier.UseNonNullStateForUnknown(),
								},
								Attributes: map[string]schema.Attribute{
									"acrs": schema.SetAttribute{
										MarkdownDescription: "Set of accepted ACR (Authentication Context Class Reference) values. Up to 20 values allowed.",
										Optional:            true,
										ElementType:         types.StringType,
										Validators: []validator.Set{
											setvalidator.SizeAtMost(20),
											setvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 99)),
										},
									},
								},
							},
						},
					},
					"saml2_config": schema.SingleNestedAttribute{
						MarkdownDescription: "Configure a SAML 2.0 service provider by providing the necessary metadata.",
						Optional:            true,
						Computed:            true,
						Validators: []validator.Object{
							objectvalidator.AlsoRequires(
								path.MatchRoot("name"),
							),
						},
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							"saml_metadata_url": schema.StringAttribute{
								MarkdownDescription: "The URL with service provider metadata. The metadata URL must not contain a query parameter.",
								Optional:            true,
							},
							"acs_endpoints": schema.ListNestedAttribute{
								MarkdownDescription: "Configure the allowed domains for browser flows.",
								Optional:            true,
								Validators: []validator.List{
									listvalidator.AlsoRequires(
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("acs_endpoints").AtAnyListIndex().AtName("binding_name"),
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("acs_endpoints").AtAnyListIndex().AtName("location"),
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("acs_endpoints").AtAnyListIndex().AtName("index"),
									),
									listvalidator.SizeAtLeast(1),
								},
								NestedObject: schema.NestedAttributeObject{
									Attributes: map[string]schema.Attribute{
										"binding_name": schema.StringAttribute{
											MarkdownDescription: "Specify the SAML binding for the endpoint.",
											Optional:            true,
											Validators: []validator.String{
												stringvalidator.OneOf(endpointBindingValues...),
											},
										},
										"location": schema.StringAttribute{
											MarkdownDescription: "The value of the URL or endpoint to be called.",
											Optional:            true,
										},
										"index": schema.Int32Attribute{
											MarkdownDescription: "Provide a unique index for the endpoint.",
											Optional:            true,
										},
										"default": schema.BoolAttribute{
											MarkdownDescription: "Configure if the endpoint is the default one to be used.",
											Optional:            true,
											Computed:            true,
											PlanModifiers: []planmodifier.Bool{
												boolplanmodifier.UseNonNullStateForUnknown(),
											},
										},
									},
								},
							},
							"slo_endpoints": schema.ListNestedAttribute{
								MarkdownDescription: "Configure the URLs of the service provider's single logout endpoints that will receive the logout response or request from Identity Authentication.",
								Optional:            true,
								Validators: []validator.List{
									listvalidator.AlsoRequires(
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("slo_endpoints").AtAnyListIndex().AtName("binding_name"),
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("slo_endpoints").AtAnyListIndex().AtName("location"),
									),
									listvalidator.SizeAtLeast(1),
								},
								NestedObject: schema.NestedAttributeObject{
									Attributes: map[string]schema.Attribute{
										"binding_name": schema.StringAttribute{
											MarkdownDescription: "Specify the SAML binding for the endpoint.",
											Optional:            true,
											Validators: []validator.String{
												stringvalidator.OneOf(endpointBindingValues...),
											},
										},
										"location": schema.StringAttribute{
											MarkdownDescription: "The value of the URL or endpoint to be called.",
											Optional:            true,
										},
										"response_location": schema.StringAttribute{
											MarkdownDescription: "The URL or endpoint to which logout response messages are sent.",
											Optional:            true,
										},
									},
								},
							},
							"signing_certificates": schema.ListNestedAttribute{
								MarkdownDescription: "Base64-encoded certificates used by the service provider to sign digitally, SAML protocol messages sent to Identity Authentication. A maximum of 2 certificates are allowed.",
								Optional:            true,
								Validators: []validator.List{
									listvalidator.SizeAtLeast(1),
									listvalidator.SizeAtMost(2),
									listvalidator.AlsoRequires(
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("signing_certificates").AtAnyListIndex().AtName("base64_certificate"),
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("signing_certificates").AtAnyListIndex().AtName("default"),
									),
								},
								NestedObject: schema.NestedAttributeObject{
									Attributes: map[string]schema.Attribute{
										"base64_certificate": schema.StringAttribute{
											MarkdownDescription: "The content of the Base64 certificate. The certificate must be in PEM format.",
											Optional:            true,
											// Validator enforces the presence of PEM boundary markers ("-----BEGIN CERTIFICATE-----" / "-----END CERTIFICATE-----").
											// The API accepts certificates without markers and returns the response by wrapping them
											// which can result in a difference between the planned value and the state.
											// Hence the validation maintains consistency of the parameter
											Validators: []validator.String{
												utils.ValidCertificate(),
											},
										},
										"default": schema.BoolAttribute{
											MarkdownDescription: "Configure if the certificate is the default one to be used.",
											Optional:            true,
										},
										"dn": schema.StringAttribute{
											MarkdownDescription: "A unique identifier for the certificate.",
											Computed:            true,
											PlanModifiers: []planmodifier.String{
												stringplanmodifier.UseNonNullStateForUnknown(),
											},
										},
										"valid_from": schema.StringAttribute{
											MarkdownDescription: "Set the date from which the certificate is valid.",
											Computed:            true,
											PlanModifiers: []planmodifier.String{
												stringplanmodifier.UseNonNullStateForUnknown(),
											},
										},
										"valid_to": schema.StringAttribute{
											MarkdownDescription: "Set the date uptil which the certificate is valid.",
											Computed:            true,
											PlanModifiers: []planmodifier.String{
												stringplanmodifier.UseNonNullStateForUnknown(),
											},
										},
									},
								},
							},
							"encryption_certificate": schema.SingleNestedAttribute{
								MarkdownDescription: "The certificate used for encryption of SAML2 requests and responses.",
								Optional:            true,
								Validators: []validator.Object{
									objectvalidator.AlsoRequires(
										path.MatchRoot("authentication_schema").AtName("saml2_config").AtName("encryption_certificate").AtName("base64_certificate"),
									),
								},
								Attributes: map[string]schema.Attribute{
									"base64_certificate": schema.StringAttribute{
										MarkdownDescription: "The content of the Base64 certificate. The certificate must be in PEM format.",
										Optional:            true,
										// Validator enforces the presence of PEM boundary markers ("-----BEGIN CERTIFICATE-----" / "-----END CERTIFICATE-----").
										// The API accepts certificates without markers and returns the response by wrapping them
										// which can result in a difference between the planned value and the state.
										// Hence the validation maintains consistency of the parameter
										Validators: []validator.String{
											utils.ValidCertificate(),
										},
									},
									"dn": schema.StringAttribute{
										MarkdownDescription: "A unique identifier for the certificate.",
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseNonNullStateForUnknown(),
										},
									},
									"valid_from": schema.StringAttribute{
										MarkdownDescription: "Set the date from which the certificate is valid.",
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseNonNullStateForUnknown(),
										},
									},
									"valid_to": schema.StringAttribute{
										MarkdownDescription: "Set the date uptil which the certificate is valid.",
										Computed:            true,
										PlanModifiers: []planmodifier.String{
											stringplanmodifier.UseNonNullStateForUnknown(),
										},
									},
								},
							},
							"response_elements_to_encrypt": schema.StringAttribute{
								MarkdownDescription: "Specify which SAML response elements should be encrypted. " + utils.ValidValuesString(responseElementsToEncrypt),
								Optional:            true,
								Computed:            true,
								Validators: []validator.String{
									stringvalidator.OneOf(responseElementsToEncrypt...),
								},
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseStateForUnknown(),
								},
							},
							"default_name_id_format": schema.StringAttribute{
								MarkdownDescription: "Configure the default Name ID format. The attribute is sent as name ID format in SAML 2.0 authentication requests to Identity Provider.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
								Validators: []validator.String{
									stringvalidator.OneOf(saml2AppNameIdFormatValues...),
								},
							},
							"sign_slo_messages": schema.BoolAttribute{
								MarkdownDescription: "Enable if the single logout messages must be signed or not.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseStateForUnknown(),
								},
							},
							"require_signed_slo_messages": schema.BoolAttribute{
								MarkdownDescription: "Enable if the single logout messages must be signed or not.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseStateForUnknown(),
								},
							},
							"require_signed_auth_requests": schema.BoolAttribute{
								MarkdownDescription: "Enable if the authentication request must be signed or not.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseStateForUnknown(),
								},
							},
							"sign_assertions": schema.BoolAttribute{
								MarkdownDescription: "Enable if the SAML assertions must be signed or not.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseStateForUnknown(),
								},
							},
							"sign_auth_responses": schema.BoolAttribute{
								MarkdownDescription: "Enable if the SAML authentication responses must be signed or not.",
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.Bool{
									boolplanmodifier.UseStateForUnknown(),
								},
							},
							"digest_algorithm": schema.StringAttribute{
								MarkdownDescription: "Configure the algorithm for signing outgoing messages. " + utils.ValidValuesString(digestAlgorithmValues),
								Optional:            true,
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
								Validators: []validator.String{
									stringvalidator.OneOf(digestAlgorithmValues...),
								},
							},
						},
					},
					"sap_managed_attributes": schema.SingleNestedAttribute{
						MarkdownDescription: "List of SAP managed attributes that are sent to the application.",
						Computed:            true,
						PlanModifiers: []planmodifier.Object{
							objectplanmodifier.UseStateForUnknown(),
						},
						Attributes: map[string]schema.Attribute{
							"service_instance_id": schema.StringAttribute{
								MarkdownDescription: "The service instance ID of the SAP application.",
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"source_app_id": schema.StringAttribute{
								MarkdownDescription: "The source application ID of the SAP application.",
								Computed:            true,
								Validators: []validator.String{
									utils.ValidUUID(),
								},
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"source_tenant_id": schema.StringAttribute{
								MarkdownDescription: "The source tenant ID of the SAP application.",
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"app_tenant_id": schema.StringAttribute{
								MarkdownDescription: "The application tenant ID of the SAP application.",
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"type": schema.StringAttribute{
								MarkdownDescription: "The type of the SAP application.",
								Computed:            true,
								Validators: []validator.String{
									stringvalidator.OneOf(typeOfAppValues...),
								},
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"plan_name": schema.StringAttribute{
								MarkdownDescription: "The plan name of the SAP application.",
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
							},
							"btp_tenant_type": schema.StringAttribute{
								MarkdownDescription: "The BTP tenant type of the SAP application.",
								Computed:            true,
								PlanModifiers: []planmodifier.String{
									stringplanmodifier.UseNonNullStateForUnknown(),
								},
							},
						},
					},
				},
			},
			"meta": schema.SingleNestedAttribute{
				MarkdownDescription: "Contains additional information about the application.",
				Attributes: map[string]schema.Attribute{
					"type": schema.StringAttribute{
						MarkdownDescription: `The type of the application. The types supported include:
							1. "charged" : Applications created by the SAP customers for third-party (non-SAP) solutions
							2. "bundled" : Applications managed and configured by SAP and can't be deleted
							3. "system" : Applications predefined with the creation of the tenant. These applications are: Administration Console and User Profile
						`,
						Computed: true,
						PlanModifiers: []planmodifier.String{
							stringplanmodifier.UseNonNullStateForUnknown(),
						},
					},
				},
				Computed: true,
				PlanModifiers: []planmodifier.Object{
					objectplanmodifier.UseStateForUnknown(),
				},
			},
		},
	}
}

func (r *applicationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {

	var plan applicationData
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	args, diags := getApplicationRequest(ctx, plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	res, _, err := r.cli.Application.Create(ctx, args)
	if err != nil {
		resp.Diagnostics.AddError("Error creating application", fmt.Sprintf("%s", err))
		return
	}

	state, diags := applicationValueFrom(ctx, res)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = stateModify(ctx, plan, &state)
	resp.Diagnostics.Append(diags...)

	diags = resp.State.Set(ctx, &state)

	resp.Diagnostics.Append(diags...)
}

// Read refreshes the Terraform state with the latest data.
func (r *applicationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {

	var config applicationData
	diags := req.State.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	res, _, err := r.cli.Application.GetByAppId(ctx, config.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error retrieving application", fmt.Sprintf("%s", err))
		return
	}

	state, diags := applicationValueFrom(ctx, res)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = stateModify(ctx, config, &state)
	resp.Diagnostics.Append(diags...)

	diags = resp.State.Set(ctx, &state)
	resp.Diagnostics.Append(diags...)
}

// Update updates the resource and sets the updated Terraform state on success.
func (r *applicationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {

	var plan applicationData
	diags := req.Plan.Get(ctx, &plan)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Retrieve the current state to get the existing application ID
	var state applicationData
	diags = req.State.Get(ctx, &state)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if state.Id.IsNull() {
		resp.Diagnostics.AddError("Application ID is missing", "Please provide a valid ID")
		return
	}

	args, diag := getApplicationUpdateRequest(ctx, plan, state)
	resp.Diagnostics.Append(diag.Errors()...)
	if resp.Diagnostics.HasError() {
		return
	}

	res, _, err := r.cli.Application.Update(ctx, args, state.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error updating application", fmt.Sprintf("%s", err))
		return
	}

	updatedState, diags := applicationValueFrom(ctx, res)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	diags = stateModify(ctx, plan, &updatedState)
	resp.Diagnostics.Append(diags...)

	diags = resp.State.Set(ctx, &updatedState)
	resp.Diagnostics.Append(diags...)
}

// Delete deletes the resource and removes the Terraform state on success.
func (r *applicationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {

	var config applicationData
	diags := req.State.Get(ctx, &config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	if config.Id.IsNull() {
		resp.Diagnostics.AddError("Application ID is missing", "Please provide a valid ID")
		return
	}

	if !config.Meta.IsNull() && !config.Meta.IsUnknown() {
		var meta metaData
		diags := config.Meta.As(ctx, &meta, basetypes.ObjectAsOptions{
			UnhandledNullAsEmpty:    true,
			UnhandledUnknownAsEmpty: true,
		})
		resp.Diagnostics.Append(diags...)

		if resp.Diagnostics.HasError() {
			return
		}

		if meta.Type.ValueString() != chargedApplicationType {
			resp.Diagnostics.AddWarning("Deletion of Bundled or System applications is not allowed",
				fmt.Sprintf("The application %s with id %s is managed by SAP and cannot be deleted. It will be removed from the state.", config.Name.ValueString(), config.Id.ValueString()))
			return
		}
	}

	err := r.cli.Application.Delete(ctx, config.Id.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Error deleting application", fmt.Sprintf("%s", err))
		return
	}
}

func (rs *applicationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func stateModify(ctx context.Context, plan applicationData, state *applicationData) diag.Diagnostics {

	if !plan.AuthenticationSchema.IsNull() && !plan.AuthenticationSchema.IsUnknown() {

		// fetch the plan data
		var planData authenticationSchemaData
		diags := plan.AuthenticationSchema.As(ctx, &planData, basetypes.ObjectAsOptions{
			UnhandledNullAsEmpty:    true,
			UnhandledUnknownAsEmpty: true,
		})
		if diags.HasError() {
			return diags
		}

		// fetch the state data
		var stateData authenticationSchemaData
		diags = state.AuthenticationSchema.As(ctx, &stateData, basetypes.ObjectAsOptions{
			UnhandledNullAsEmpty:    true,
			UnhandledUnknownAsEmpty: true,
		})
		if diags.HasError() {
			return diags
		}

		// modify the state data based on the plan data
		if !planData.DefaultAuthenticatingIdpId.IsNull() && !planData.DefaultAuthenticatingIdpId.IsUnknown() {
			stateData.DefaultAuthenticatingIdpId = planData.DefaultAuthenticatingIdpId
		}

		// do the same for the Conditional Authentication parameter
		if !planData.AuthenticationRules.IsNull() && !planData.AuthenticationRules.IsUnknown() {

			var planAuthRulesData []authenticationRulesData
			diags = planData.AuthenticationRules.ElementsAs(ctx, &planAuthRulesData, true)
			if diags.HasError() {
				return diags
			}

			var stateAuthRulesData []authenticationRulesData
			diags = stateData.AuthenticationRules.ElementsAs(ctx, &stateAuthRulesData, true)
			if diags.HasError() {
				return diags
			}

			for i, rule := range planAuthRulesData {
				if i >= len(stateAuthRulesData) {
					break
				}
				if !rule.IdentityProviderId.IsNull() && !rule.IdentityProviderId.IsUnknown() {
					stateAuthRulesData[i].IdentityProviderId = rule.IdentityProviderId
				}
			}

			stateData.AuthenticationRules, diags = types.ListValueFrom(ctx, authenticationRulesObjType, stateAuthRulesData)
			if diags.HasError() {
				return diags
			}

		}

		// The API stores a removed fallback as "none", which Read maps to null.
		// Keep an explicit fallback_attribute.value = "none" so apply stays consistent.
		if !planData.SubjectNameIdentifier.IsNull() && !planData.SubjectNameIdentifier.IsUnknown() &&
			!stateData.SubjectNameIdentifier.IsNull() && !stateData.SubjectNameIdentifier.IsUnknown() {
			var planSubject, stateSubject subjectNameIdentifierData
			diags = planData.SubjectNameIdentifier.As(ctx, &planSubject, basetypes.ObjectAsOptions{
				UnhandledNullAsEmpty:    true,
				UnhandledUnknownAsEmpty: true,
			})
			if diags.HasError() {
				return diags
			}
			diags = stateData.SubjectNameIdentifier.As(ctx, &stateSubject, basetypes.ObjectAsOptions{
				UnhandledNullAsEmpty:    true,
				UnhandledUnknownAsEmpty: true,
			})
			if diags.HasError() {
				return diags
			}
			if !planSubject.FallbackAttribute.IsNull() && !planSubject.FallbackAttribute.IsUnknown() &&
				stateSubject.FallbackAttribute.IsNull() {
				var fallback fallbackSubjectNameIdentifierData
				diags = planSubject.FallbackAttribute.As(ctx, &fallback, basetypes.ObjectAsOptions{
					UnhandledNullAsEmpty:    true,
					UnhandledUnknownAsEmpty: true,
				})
				if diags.HasError() {
					return diags
				}
				if fallback.Value.ValueString() == "none" {
					stateSubject.FallbackAttribute = planSubject.FallbackAttribute
					stateData.SubjectNameIdentifier, diags = types.ObjectValueFrom(ctx, subjectNameIdentitfierObjType, stateSubject)
					if diags.HasError() {
						return diags
					}
				}
			}
		}

		// If the plan explicitly set assertion_attributes to an empty list, store [] in state.
		// The API resets to defaults when PATCHed with [], but the user intent was to clear them.
		// Storing [] keeps state consistent with config so subsequent plans show no drift.
		if !planData.AssertionAttributes.IsNull() && !planData.AssertionAttributes.IsUnknown() &&
			len(planData.AssertionAttributes.Elements()) == 0 {
			stateData.AssertionAttributes = planData.AssertionAttributes
		}

		// The Rest API Authentication's Unlock parameter is not returned in the API response as it is a write-only parameter
		if !planData.RestApiAuthentication.IsNull() && !planData.RestApiAuthentication.IsUnknown() {
			var planRestApiAuthData restApiAuthenticationData
			diags = planData.RestApiAuthentication.As(ctx, &planRestApiAuthData, basetypes.ObjectAsOptions{
				UnhandledNullAsEmpty:    true,
				UnhandledUnknownAsEmpty: true,
			})
			if diags.HasError() {
				return diags
			}

			var stateRestApiAuthData restApiAuthenticationData
			diags = stateData.RestApiAuthentication.As(ctx, &stateRestApiAuthData, basetypes.ObjectAsOptions{
				UnhandledNullAsEmpty:    true,
				UnhandledUnknownAsEmpty: true,
			})
			if diags.HasError() {
				return diags
			}

			stateRestApiAuthData.Unlock = planRestApiAuthData.Unlock

			stateData.RestApiAuthentication, diags = types.ObjectValueFrom(ctx, restApiAuthenticationObjType, stateRestApiAuthData)
			if diags.HasError() {
				return diags
			}
		}

		// Preserve base64_certificate values from plan for SAML2 signing and encryption certificates.
		// The API may return certificates in a different format than what was sent; when the value
		// derives from a sensitive variable this triggers an inconsistent-sensitive-attribute error.
		if !planData.Saml2Configuration.IsNull() && !planData.Saml2Configuration.IsUnknown() {
			var planSaml, stateSaml AppSaml2ConfigData
			diags = planData.Saml2Configuration.As(ctx, &planSaml, basetypes.ObjectAsOptions{UnhandledNullAsEmpty: true, UnhandledUnknownAsEmpty: true})
			if diags.HasError() {
				return diags
			}
			diags = stateData.Saml2Configuration.As(ctx, &stateSaml, basetypes.ObjectAsOptions{UnhandledNullAsEmpty: true, UnhandledUnknownAsEmpty: true})
			if diags.HasError() {
				return diags
			}

			if !planSaml.CertificatesForSigning.IsNull() && !planSaml.CertificatesForSigning.IsUnknown() {
				var planCerts, stateCerts []signingCertificateData
				diags = planSaml.CertificatesForSigning.ElementsAs(ctx, &planCerts, true)
				if diags.HasError() {
					return diags
				}
				diags = stateSaml.CertificatesForSigning.ElementsAs(ctx, &stateCerts, true)
				if diags.HasError() {
					return diags
				}
				for i := range stateCerts {
					if i < len(planCerts) && !planCerts[i].Base64Certificate.IsNull() && !planCerts[i].Base64Certificate.IsUnknown() {
						stateCerts[i].Base64Certificate = planCerts[i].Base64Certificate
					}
				}
				stateSaml.CertificatesForSigning, diags = types.ListValueFrom(ctx, saml2SigningCertificateObjType, stateCerts)
				if diags.HasError() {
					return diags
				}
			}

			if !planSaml.CertificateForEncryption.IsNull() && !planSaml.CertificateForEncryption.IsUnknown() &&
				!stateSaml.CertificateForEncryption.IsNull() && !stateSaml.CertificateForEncryption.IsUnknown() {
				planEncAttrs := planSaml.CertificateForEncryption.Attributes()
				stateEncAttrs := stateSaml.CertificateForEncryption.Attributes()
				if planB64, ok := planEncAttrs["base64_certificate"]; ok && !planB64.IsNull() && !planB64.IsUnknown() {
					stateEncAttrs["base64_certificate"] = planB64
				}
				stateSaml.CertificateForEncryption, diags = types.ObjectValue(saml2EncryptionCertificateObjType.AttrTypes, stateEncAttrs)
				if diags.HasError() {
					return diags
				}
			}

			stateData.Saml2Configuration, diags = types.ObjectValueFrom(ctx, appSaml2ConfigObjType.AttrTypes, stateSaml)
			if diags.HasError() {
				return diags
			}
		}

		state.AuthenticationSchema, diags = types.ObjectValueFrom(ctx, authenticationSchemaObjType, stateData)
		if diags.HasError() {
			return diags
		}
	}

	return nil
}
