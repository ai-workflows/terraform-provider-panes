package provider

import (
	"context"
	"os"

	"github.com/ai-workflows/terraform-provider-panes/internal/client"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

var _ provider.Provider = &PanesProvider{}

// ProviderClients bundles the clients for each downstream service so
// resources can pick the one they need during Configure().
type ProviderClients struct {
	Panes        *client.Client
	Fleet        *client.FleetClient
	Orchestrator *client.OrchestratorClient
	AIS          *client.AISClient
	ProxyRouter  *client.ProxyRouterClient
}

type PanesProvider struct {
	version string
}

type PanesProviderModel struct {
	APIURL                   types.String `tfsdk:"api_url"`
	Token                    types.String `tfsdk:"token"`
	OrgID                    types.String `tfsdk:"org_id"`
	FleetAPIURL              types.String `tfsdk:"fleet_api_url"`
	FleetToken               types.String `tfsdk:"fleet_token"`
	OrchestratorURL          types.String `tfsdk:"orchestrator_url"`
	OrchestratorToken        types.String `tfsdk:"orchestrator_token"`
	OrchestratorAuthURL      types.String `tfsdk:"orchestrator_auth_url"`
	OrchestratorClientID     types.String `tfsdk:"orchestrator_client_id"`
	OrchestratorClientSecret types.String `tfsdk:"orchestrator_client_secret"`
	AISAPIURL                types.String `tfsdk:"ais_api_url"`
	AISAdminToken            types.String `tfsdk:"ais_admin_token"`
	ProxyRouterURL           types.String `tfsdk:"proxy_router_url"`
	ProxyRouterToken         types.String `tfsdk:"proxy_router_token"`
}

func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &PanesProvider{version: version}
	}
}

func (p *PanesProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "panes"
	resp.Version = p.version
}

func (p *PanesProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Terraform provider for Panes (AI agent infrastructure), Fleet (engagement lifecycle), and AIS (agent identity).",
		Attributes: map[string]schema.Attribute{
			"api_url": schema.StringAttribute{
				Description: "Panes API URL. Can also be set with the PANES_API_URL environment variable.",
				Optional:    true,
			},
			"token": schema.StringAttribute{
				Description: "Panes personal access token. Can also be set with the PANES_TOKEN environment variable.",
				Optional:    true,
				Sensitive:   true,
			},
			"org_id": schema.StringAttribute{
				Description: "Organization ID to scope all operations to. Can also be set with the PANES_ORG_ID environment variable.",
				Optional:    true,
			},
			"fleet_api_url": schema.StringAttribute{
				Description: "Portal API URL (defaults to https://app.fleet.build). engagement-repo CI hits Portal, which proxies to Fleet server-side. Can also be set with the FLEET_API_URL or FLEET_URL environment variable. The 'fleet_' prefix is kept for back-compat — the actual host is Portal.",
				Optional:    true,
			},
			"fleet_token": schema.StringAttribute{
				Description: "Portal-issued JWT (sub + org_id claims). Verified against Auth0 JWKS by Portal. Can also be set with the FLEET_TOKEN environment variable.",
				Optional:    true,
				Sensitive:   true,
			},
			"orchestrator_url": schema.StringAttribute{
				Description: "Orchestrator API URL (for panes_managed_agent resources). Can also be set with the ORCHESTRATOR_URL environment variable.",
				Optional:    true,
			},
			"orchestrator_token": schema.StringAttribute{
				Description: "Pre-minted Orchestrator service JWT. Useful for local development and CI. Can also be set with ORCHESTRATOR_TOKEN.",
				Optional:    true,
				Sensitive:   true,
			},
			"orchestrator_auth_url": schema.StringAttribute{
				Description: "Auth service URL used to mint Orchestrator service JWTs. Defaults to https://auth.infra.aiworkflows.com. Can also be set with AUTH_URL.",
				Optional:    true,
			},
			"orchestrator_client_id": schema.StringAttribute{
				Description: "OAuth2 client ID for minting Orchestrator service JWTs. Can also be set with ORCHESTRATOR_CLIENT_ID.",
				Optional:    true,
			},
			"orchestrator_client_secret": schema.StringAttribute{
				Description: "OAuth2 client secret for minting Orchestrator service JWTs. Can also be set with ORCHESTRATOR_CLIENT_SECRET.",
				Optional:    true,
				Sensitive:   true,
			},
			"ais_api_url": schema.StringAttribute{
				Description: "AIS API URL (for panes_ais_account and panes_ais_account_link resources). Defaults to https://ais.infra.aiworkflows.com. Can also be set with the AIS_API_URL environment variable.",
				Optional:    true,
			},
			"ais_admin_token": schema.StringAttribute{
				Description: "AIS admin token (Bearer). Provisioned via auth-service or stored in GSM as ais-staging-admin-token / ais-prod-admin-token. Can also be set with AIS_ADMIN_TOKEN.",
				Optional:    true,
				Sensitive:   true,
			},
			"proxy_router_url": schema.StringAttribute{
				Description: "Proxy-router service URL (for the panes_subscription data source). Used to look up seat inventory directly instead of going through the Panes /api/subscriptions façade. Can also be set with PROXY_ROUTER_URL. When the URL ends in .run.app, the client mints a Google ID token via the GCE metadata server for Cloud Run IAM auth.",
				Optional:    true,
			},
			"proxy_router_token": schema.StringAttribute{
				Description: "Caller token (Bearer) for proxy-router's per-caller auth, for example an AIS identity token for an identity on the router's caller list. Can also be set with PROXY_ROUTER_TOKEN. When set it is sent instead of the Cloud Run identity token. Required once proxy-router enforces caller auth.",
				Optional:    true,
				Sensitive:   true,
			},
		},
	}
}

func (p *PanesProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var config PanesProviderModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// ---------- Panes client (required if panes_* resources are used) ----------
	apiURL := os.Getenv("PANES_API_URL")
	if !config.APIURL.IsNull() {
		apiURL = config.APIURL.ValueString()
	}
	if apiURL == "" {
		apiURL = "https://panes.infra.aiworkflows.com"
	}

	token := os.Getenv("PANES_TOKEN")
	if !config.Token.IsNull() {
		token = config.Token.ValueString()
	}

	orgID := os.Getenv("PANES_ORG_ID")
	if !config.OrgID.IsNull() {
		orgID = config.OrgID.ValueString()
	}

	var panesClient *client.Client
	if token != "" {
		panesClient = client.New(apiURL, token, orgID)
	}

	// ---------- Portal client (required if panes_engagement is used) ----------
	// engagement-repo CI talks to Portal (app.fleet.build); Portal proxies the
	// declarative-config calls to Fleet's internal API server-side. The
	// fleet_api_url / FLEET_API_URL names are kept for back-compat, but the
	// host they point at is Portal.
	fleetURL := os.Getenv("FLEET_API_URL")
	if fleetURL == "" {
		fleetURL = os.Getenv("FLEET_URL")
	}
	if !config.FleetAPIURL.IsNull() {
		fleetURL = config.FleetAPIURL.ValueString()
	}
	if fleetURL == "" {
		fleetURL = "https://app.fleet.build"
	}

	fleetToken := os.Getenv("FLEET_TOKEN")
	if !config.FleetToken.IsNull() {
		fleetToken = config.FleetToken.ValueString()
	}

	var fleetClient *client.FleetClient
	if fleetToken != "" {
		fleetClient = client.NewFleet(fleetURL, fleetToken, orgID)
	}

	// ---------- Orchestrator client (required if panes_managed_agent is used) ----------
	orchURL := os.Getenv("ORCHESTRATOR_URL")
	if !config.OrchestratorURL.IsNull() {
		orchURL = config.OrchestratorURL.ValueString()
	}

	orchToken := os.Getenv("ORCHESTRATOR_TOKEN")
	if !config.OrchestratorToken.IsNull() {
		orchToken = config.OrchestratorToken.ValueString()
	}

	orchAuthURL := os.Getenv("AUTH_URL")
	if !config.OrchestratorAuthURL.IsNull() {
		orchAuthURL = config.OrchestratorAuthURL.ValueString()
	}

	orchClientID := os.Getenv("ORCHESTRATOR_CLIENT_ID")
	if !config.OrchestratorClientID.IsNull() {
		orchClientID = config.OrchestratorClientID.ValueString()
	}

	orchClientSecret := os.Getenv("ORCHESTRATOR_CLIENT_SECRET")
	if !config.OrchestratorClientSecret.IsNull() {
		orchClientSecret = config.OrchestratorClientSecret.ValueString()
	}

	var orchClient *client.OrchestratorClient
	if orchURL != "" {
		switch {
		case orchToken != "":
			orchClient = client.NewOrchestrator(orchURL, orchToken, orgID)
		case orchClientID != "" && orchClientSecret != "":
			orchClient = client.NewOrchestratorWithCredentials(orchURL, orchAuthURL, orchClientID, orchClientSecret, orgID)
		}
	}

	// ---------- AIS client (required if panes_ais_* resources are used) ----------
	aisURL := os.Getenv("AIS_API_URL")
	if !config.AISAPIURL.IsNull() {
		aisURL = config.AISAPIURL.ValueString()
	}
	if aisURL == "" {
		aisURL = "https://ais.infra.aiworkflows.com"
	}

	aisToken := os.Getenv("AIS_ADMIN_TOKEN")
	if !config.AISAdminToken.IsNull() {
		aisToken = config.AISAdminToken.ValueString()
	}

	var aisClient *client.AISClient
	if aisToken != "" {
		aisClient = client.NewAIS(aisURL, aisToken, orgID)
	}

	// ---------- Proxy-router client (for panes_subscription data source) ----------
	proxyURL := os.Getenv("PROXY_ROUTER_URL")
	if !config.ProxyRouterURL.IsNull() {
		proxyURL = config.ProxyRouterURL.ValueString()
	}

	var proxyClient *client.ProxyRouterClient
	if proxyURL != "" {
		proxyToken := os.Getenv("PROXY_ROUTER_TOKEN")
		if !config.ProxyRouterToken.IsNull() {
			proxyToken = config.ProxyRouterToken.ValueString()
		}
		proxyClient = client.NewProxyRouter(proxyURL).WithToken(proxyToken)
	}

	if panesClient == nil && fleetClient == nil && orchClient == nil && aisClient == nil && proxyClient == nil {
		resp.Diagnostics.AddError(
			"No provider tokens configured",
			"At least one of PANES_TOKEN, FLEET_TOKEN, ORCHESTRATOR_TOKEN/ORCHESTRATOR_CLIENT_ID+SECRET, AIS_ADMIN_TOKEN, or PROXY_ROUTER_URL must be provided.",
		)
		return
	}

	clients := &ProviderClients{
		Panes:        panesClient,
		Fleet:        fleetClient,
		Orchestrator: orchClient,
		AIS:          aisClient,
		ProxyRouter:  proxyClient,
	}
	resp.DataSourceData = clients
	resp.ResourceData = clients
}

func (p *PanesProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		NewSandboxResource,
		NewAISAccountResource,
		NewAISAccountLinkResource,
		NewEngagementResource,
		NewManagedAgentResource,
	}
}

func (p *PanesProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return []func() datasource.DataSource{
		NewSubscriptionDataSource,
		NewEngagementDataSource,
		NewAISAccountDataSource,
	}
}
