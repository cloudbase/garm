// Copyright 2022 Cloudbase Solutions SRL
//
//    Licensed under the Apache License, Version 2.0 (the "License"); you may
//    not use this file except in compliance with the License. You may obtain
//    a copy of the License at
//
//         http://www.apache.org/licenses/LICENSE-2.0
//
//    Unless required by applicable law or agreed to in writing, software
//    distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//    WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//    License for the specific language governing permissions and limitations
//    under the License.

package params

import (
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/url"
	"strings"
	"time"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	commonParams "github.com/cloudbase/garm-provider-common/params"
	commonUtil "github.com/cloudbase/garm-provider-common/util"
)

const (
	DefaultRunnerPrefix string = "garm"
	httpsScheme         string = "https"
	httpScheme          string = "http"
	socks5Scheme        string = "socks5"
)

type InstanceRequest struct {
	Name      string              `json:"name"`
	OSType    commonParams.OSType `json:"os_type"`
	OSVersion string              `json:"os_version"`
}

// swagger:model CreateRepoParams
type CreateRepoParams struct {
	Owner            string           `json:"owner,omitempty"`
	Name             string           `json:"name,omitempty"`
	CredentialsName  string           `json:"credentials_name,omitempty"`
	WebhookSecret    string           `json:"webhook_secret,omitempty"`
	PoolBalancerType PoolBalancerType `json:"pool_balancer_type,omitempty"`
	ForgeType        EndpointType     `json:"forge_type,omitempty"`
	AgentMode        bool             `json:"agent_mode,omitempty"`
}

func (c *CreateRepoParams) Validate() error {
	if c.Owner == "" {
		return runnerErrors.NewBadRequestError("missing owner")
	}

	if c.Name == "" {
		return runnerErrors.NewBadRequestError("missing repo name")
	}

	if c.CredentialsName == "" {
		return runnerErrors.NewBadRequestError("missing credentials name")
	}
	if c.WebhookSecret == "" {
		return runnerErrors.NewMissingSecretError("missing secret")
	}

	switch c.ForgeType {
	case GithubEndpointType, GiteaEndpointType, ForgejoEndpointType, AutoEndpointType:
		break
	default:
		return runnerErrors.NewBadRequestError("invalid forge type")
	}

	switch c.PoolBalancerType {
	case PoolBalancerTypeRoundRobin, PoolBalancerTypePack, PoolBalancerTypeNone:
	default:
		return runnerErrors.NewBadRequestError("invalid pool balancer type")
	}

	return nil
}

// swagger:model CreateOrgParams
type CreateOrgParams struct {
	Name             string           `json:"name,omitempty"`
	CredentialsName  string           `json:"credentials_name,omitempty"`
	WebhookSecret    string           `json:"webhook_secret,omitempty"`
	PoolBalancerType PoolBalancerType `json:"pool_balancer_type,omitempty"`
	ForgeType        EndpointType     `json:"forge_type,omitempty"`
	AgentMode        bool             `json:"agent_mode,omitempty"`
}

func (c *CreateOrgParams) Validate() error {
	if c.Name == "" {
		return runnerErrors.NewBadRequestError("missing org name")
	}

	if c.CredentialsName == "" {
		return runnerErrors.NewBadRequestError("missing credentials name")
	}
	if c.WebhookSecret == "" {
		return runnerErrors.NewMissingSecretError("missing secret")
	}

	switch c.ForgeType {
	case GithubEndpointType, GiteaEndpointType, ForgejoEndpointType, AutoEndpointType:
		break
	default:
		return runnerErrors.NewBadRequestError("invalid forge type")
	}

	switch c.PoolBalancerType {
	case PoolBalancerTypeRoundRobin, PoolBalancerTypePack, PoolBalancerTypeNone:
	default:
		return runnerErrors.NewBadRequestError("invalid pool balancer type")
	}
	return nil
}

// swagger:model CreateEnterpriseParams
type CreateEnterpriseParams struct {
	Name             string           `json:"name,omitempty"`
	CredentialsName  string           `json:"credentials_name,omitempty"`
	WebhookSecret    string           `json:"webhook_secret,omitempty"`
	PoolBalancerType PoolBalancerType `json:"pool_balancer_type,omitempty"`
	AgentMode        bool             `json:"agent_mode,omitempty"`
}

func (c *CreateEnterpriseParams) Validate() error {
	if c.Name == "" {
		return runnerErrors.NewBadRequestError("missing enterprise name")
	}
	if c.CredentialsName == "" {
		return runnerErrors.NewBadRequestError("missing credentials name")
	}
	if c.WebhookSecret == "" {
		return runnerErrors.NewMissingSecretError("missing secret")
	}

	switch c.PoolBalancerType {
	case PoolBalancerTypeRoundRobin, PoolBalancerTypePack, PoolBalancerTypeNone:
	default:
		return runnerErrors.NewBadRequestError("invalid pool balancer type")
	}
	return nil
}

// swagger:model CreateForgeInstanceParams
type CreateForgeInstanceParams struct {
	EndpointName     string           `json:"endpoint_name,omitempty"`
	CredentialsName  string           `json:"credentials_name,omitempty"`
	WebhookSecret    string           `json:"webhook_secret,omitempty"`
	ForgeType        EndpointType     `json:"forge_type,omitempty"`
	PoolBalancerType PoolBalancerType `json:"pool_balancer_type,omitempty"`
	AgentMode        bool             `json:"agent_mode,omitempty"`
}

func (c *CreateForgeInstanceParams) Validate() error {
	if c.EndpointName == "" {
		return runnerErrors.NewBadRequestError("missing endpoint name")
	}
	if c.CredentialsName == "" {
		return runnerErrors.NewBadRequestError("missing credentials name")
	}
	if c.WebhookSecret == "" {
		return runnerErrors.NewBadRequestError("missing webhook secret")
	}

	if !c.ForgeType.SupportsInstancePools() {
		return runnerErrors.NewBadRequestError("forge type %q does not support instance-level pools", c.ForgeType)
	}

	switch c.PoolBalancerType {
	case PoolBalancerTypeRoundRobin, PoolBalancerTypePack, PoolBalancerTypeNone:
	default:
		return runnerErrors.NewBadRequestError("invalid pool balancer type")
	}
	return nil
}

// NewUserParams holds the needed information to create
// a new user
// swagger:model NewUserParams
type NewUserParams struct {
	Email    string `json:"email,omitempty"`
	Username string `json:"username,omitempty"`
	FullName string `json:"full_name,omitempty"`
	Password string `json:"password,omitempty"`
	IsAdmin  bool   `json:"-"`
	Enabled  bool   `json:"-"`
}

// swagger:model UpdatePoolParams
type UpdatePoolParams struct {
	RunnerPrefix

	Tags                   []string            `json:"tags,omitempty"`
	Enabled                *bool               `json:"enabled,omitempty"`
	MaxRunners             *uint               `json:"max_runners,omitempty"`
	MinIdleRunners         *uint               `json:"min_idle_runners,omitempty"`
	RunnerBootstrapTimeout *uint               `json:"runner_bootstrap_timeout,omitempty"`
	Image                  string              `json:"image,omitempty"`
	Flavor                 string              `json:"flavor,omitempty"`
	OSType                 commonParams.OSType `json:"os_type,omitempty"`
	OSArch                 commonParams.OSArch `json:"os_arch,omitempty"`
	ExtraSpecs             json.RawMessage     `json:"extra_specs,omitempty"`
	EnableShell            *bool               `json:"enable_shell"`
	// GithubRunnerGroup is the github runner group in which the runners of this
	// pool will be added to.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup *string `json:"github-runner-group,omitempty"`
	Priority          *uint   `json:"priority,omitempty"`
	TemplateID        *uint   `json:"template_id,omitempty"`
	// ProxyID is the ID of the proxy definition runners in this pool will
	// use. Setting it to 0 removes the proxy from the pool.
	ProxyID *uint `json:"proxy_id,omitempty"`
}

type CreateInstanceParams struct {
	Name         string                      `json:"name,omitempty"`
	OSType       commonParams.OSType         `json:"os_type,omitempty"`
	OSArch       commonParams.OSArch         `json:"os_arch,omitempty"`
	Status       commonParams.InstanceStatus `json:"status,omitempty"`
	RunnerStatus RunnerStatus                `json:"runner_status,omitempty"`
	CallbackURL  string                      `json:"callback_url,omitempty"`
	MetadataURL  string                      `json:"metadata_url,omitempty"`
	// GithubRunnerGroup is the github runner group to which the runner belongs.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup string            `json:"github-runner-group,omitempty"`
	CreateAttempt     int               `json:"-"`
	AgentID           int64             `json:"-"`
	AditionalLabels   []string          `json:"aditional_labels,omitempty"`
	JitConfiguration  map[string]string `json:"jit_configuration,omitempty"`
	Generation        uint64            `json:"generation"`
}

// swagger:model CreatePoolParams
type CreatePoolParams struct {
	RunnerPrefix

	ProviderName           string              `json:"provider_name,omitempty"`
	MaxRunners             uint                `json:"max_runners,omitempty"`
	MinIdleRunners         uint                `json:"min_idle_runners,omitempty"`
	Image                  string              `json:"image,omitempty"`
	Flavor                 string              `json:"flavor,omitempty"`
	OSType                 commonParams.OSType `json:"os_type,omitempty"`
	OSArch                 commonParams.OSArch `json:"os_arch,omitempty"`
	Tags                   []string            `json:"tags,omitempty"`
	Enabled                bool                `json:"enabled,omitempty"`
	RunnerBootstrapTimeout uint                `json:"runner_bootstrap_timeout,omitempty"`
	ExtraSpecs             json.RawMessage     `json:"extra_specs,omitempty"`
	EnableShell            bool                `json:"enable_shell"`
	// GithubRunnerGroup is the github runner group in which the runners of this
	// pool will be added to.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup string `json:"github-runner-group,omitempty"`
	Priority          uint   `json:"priority,omitempty"`
	TemplateID        *uint  `json:"template_id,omitempty"`
	// ProxyID is the ID of the proxy definition runners in this pool will use.
	ProxyID *uint `json:"proxy_id,omitempty"`
}

func (p *CreatePoolParams) Validate() error {
	if p.ProviderName == "" {
		return fmt.Errorf("missing provider")
	}

	if p.MinIdleRunners > p.MaxRunners {
		return fmt.Errorf("min_idle_runners cannot be larger than max_runners")
	}

	if p.MaxRunners == 0 {
		return fmt.Errorf("max_runners cannot be 0")
	}

	if len(p.Tags) == 0 {
		return fmt.Errorf("missing tags")
	}

	if p.Flavor == "" {
		return fmt.Errorf("missing flavor")
	}

	if p.Image == "" {
		return fmt.Errorf("missing image")
	}

	return nil
}

type UpdateInstanceParams struct {
	ProviderID string `json:"provider_id,omitempty"`
	// OSName is the name of the OS. Eg: ubuntu, centos, etc.
	OSName string `json:"os_name,omitempty"`
	// OSVersion is the version of the operating system.
	OSVersion string `json:"os_version,omitempty"`
	// Addresses is a list of IP addresses the provider reports
	// for this instance.
	Addresses []commonParams.Address `json:"addresses,omitempty"`
	// Status is the status of the instance inside the provider (eg: running, stopped, etc)
	Status       commonParams.InstanceStatus `json:"status,omitempty"`
	RunnerStatus RunnerStatus                `json:"runner_status,omitempty"`
	// swagger:strfmt byte
	ProviderFault    []byte             `json:"provider_fault,omitempty"`
	Heartbeat        *time.Time         `json:"heartbeat,omitempty"`
	AgentID          int64              `json:"-"`
	CreateAttempt    int                `json:"-"`
	TokenFetched     *bool              `json:"-"`
	JitConfiguration map[string]string  `json:"-"`
	Capabilities     *AgentCapabilities `json:"-"`
}

type UpdateUserParams struct {
	FullName string `json:"full_name,omitempty"`
	Password string `json:"password,omitempty"`
	Enabled  *bool  `json:"enabled,omitempty"`
}

// swagger:model PasswordLoginParams
// PasswordLoginParams holds information used during
// password authentication, that will be passed to a
// password login function
type PasswordLoginParams struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// Validate checks if the username and password are set
func (p PasswordLoginParams) Validate() error {
	if p.Username == "" || p.Password == "" {
		return runnerErrors.ErrUnauthorized
	}
	return nil
}

// swagger:model UpdateEntityParams
type UpdateEntityParams struct {
	CredentialsName   string             `json:"credentials_name,omitempty"`
	WebhookSecret     string             `json:"webhook_secret,omitempty"`
	PoolBalancerType  PoolBalancerType   `json:"pool_balancer_type,omitempty"`
	AgentMode         *bool              `json:"agent_mode,omitempty"`
	PoolManagerStatus *PoolManagerStatus `json:"-"`
}

type InstanceUpdateMessage struct {
	Status  RunnerStatus `json:"status,omitempty"`
	Message string       `json:"message,omitempty"`
	AgentID *int64       `json:"agent_id,omitempty"`
}

// swagger:model CreateGithubEndpointParams
type CreateGithubEndpointParams struct {
	Name          string `json:"name,omitempty"`
	Description   string `json:"description,omitempty"`
	APIBaseURL    string `json:"api_base_url,omitempty"`
	UploadBaseURL string `json:"upload_base_url,omitempty"`
	BaseURL       string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CACertBundle []byte `json:"ca_cert_bundle,omitempty"`
	// ToolsMetadataURL is an optional GitHub API compatible releases URL that
	// publishes runner binaries. The tools it publishes take precedence over
	// the ones the endpoint API reports, for the OS/arch combos they cover.
	// It is how runners for architectures upstream GitHub does not build are
	// made available.
	ToolsMetadataURL string `json:"tools_metadata_url,omitempty"`
}

func (c CreateGithubEndpointParams) Validate() error {
	if c.APIBaseURL == "" {
		return runnerErrors.NewBadRequestError("missing api_base_url")
	}

	parsed, err := url.Parse(c.APIBaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}
	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}

	if c.UploadBaseURL == "" {
		return runnerErrors.NewBadRequestError("missing upload_base_url")
	}

	parsed, err = url.Parse(c.UploadBaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid upload_base_url")
	}

	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}

	if c.BaseURL == "" {
		return runnerErrors.NewBadRequestError("missing base_url")
	}

	parsed, err = url.Parse(c.BaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid base_url")
	}

	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}

	if err := validateToolsMetadataURL(c.ToolsMetadataURL); err != nil {
		return err
	}

	if c.CACertBundle != nil {
		block, _ := pem.Decode(c.CACertBundle)
		if block == nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
		if _, err := x509.ParseCertificates(block.Bytes); err != nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
	}

	return nil
}

// swagger:model UpdateGithubEndpointParams
type UpdateGithubEndpointParams struct {
	Description   *string `json:"description,omitempty"`
	APIBaseURL    *string `json:"api_base_url,omitempty"`
	UploadBaseURL *string `json:"upload_base_url,omitempty"`
	BaseURL       *string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CACertBundle []byte `json:"ca_cert_bundle,omitempty"`
	// ToolsMetadataURL is an optional GitHub API compatible releases URL that
	// publishes runner binaries. Set it to an empty string to go back to
	// using only the tools the endpoint API reports.
	ToolsMetadataURL *string `json:"tools_metadata_url,omitempty"`
}

// validateToolsMetadataURL checks an optional tools metadata URL. An empty
// value means the endpoint has none configured.
func validateToolsMetadataURL(metadataURL string) error {
	if metadataURL == "" {
		return nil
	}

	parsed, err := url.Parse(metadataURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid tools_metadata_url")
	}
	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid tools_metadata_url")
	}
	return nil
}

func (u UpdateGithubEndpointParams) Validate() error {
	if u.ToolsMetadataURL != nil {
		if err := validateToolsMetadataURL(*u.ToolsMetadataURL); err != nil {
			return err
		}
	}

	if u.APIBaseURL != nil {
		parsed, err := url.Parse(*u.APIBaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
		switch parsed.Scheme {
		case httpsScheme, httpScheme:
		default:
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
	}

	if u.UploadBaseURL != nil {
		parsed, err := url.Parse(*u.UploadBaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return runnerErrors.NewBadRequestError("invalid upload_base_url")
		}
		switch parsed.Scheme {
		case httpsScheme, httpScheme:
		default:
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
	}

	if u.BaseURL != nil {
		parsed, err := url.Parse(*u.BaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return runnerErrors.NewBadRequestError("invalid base_url")
		}
		switch parsed.Scheme {
		case httpsScheme, httpScheme:
		default:
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
	}

	if u.CACertBundle != nil {
		block, _ := pem.Decode(u.CACertBundle)
		if block == nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
		if _, err := x509.ParseCertificates(block.Bytes); err != nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
	}

	return nil
}

// swagger:model GithubPAT
type GithubPAT struct {
	OAuth2Token string `json:"oauth2_token,omitempty"`
}

// swagger:model GithubApp
type GithubApp struct {
	AppID          int64 `json:"app_id,omitempty"`
	InstallationID int64 `json:"installation_id,omitempty"`
	// swagger:strfmt byte
	PrivateKeyBytes []byte `json:"private_key_bytes,omitempty"`
}

func (g GithubApp) Validate() error {
	if g.AppID == 0 {
		return runnerErrors.NewBadRequestError("missing app_id")
	}

	if g.InstallationID == 0 {
		return runnerErrors.NewBadRequestError("missing installation_id")
	}

	if len(g.PrivateKeyBytes) == 0 {
		return runnerErrors.NewBadRequestError("missing private_key_bytes")
	}

	block, _ := pem.Decode(g.PrivateKeyBytes)
	if block == nil {
		return runnerErrors.NewBadRequestError("invalid private_key_bytes")
	}
	// Parse the private key as PCKS1
	_, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("parsing private_key_path: %w", err)
	}

	return nil
}

// MaxReserveUsagePercentage is the highest allowed value for
// ReserveUsagePercentage. Reserving more than half of the quota for
// critical operations leaves too little for normal operations and
// effectively breaks scaling.
const MaxReserveUsagePercentage = 50

// swagger:model CreateGithubCredentialsParams
type CreateGithubCredentialsParams struct {
	Name        string        `json:"name,omitempty"`
	Description string        `json:"description,omitempty"`
	Endpoint    string        `json:"endpoint,omitempty"`
	AuthType    ForgeAuthType `json:"auth_type,omitempty"`
	PAT         GithubPAT     `json:"pat,omitempty"`
	App         GithubApp     `json:"app,omitempty"`

	// ReserveUsageEnabled toggles whether or not to allocate a certain
	// percentage of the available rate limit to critical operations such
	// as delete operations for runners that have finished their jobs.
	ReserveUsageEnabled bool `json:"reserve_usage_enabled,omitempty"`
	// ReserveUsagePercentage is the percentage of available rate limit reserved
	// for critical operations. Setting this value too high will negatively impact
	// normal operations, so it is capped at 50%. A value between 5% and 20%
	// should be safe on most setups. Adjust this based on your usage patterns.
	ReserveUsagePercentage int `json:"reserve_usage_percentage,omitempty"`
}

func (c CreateGithubCredentialsParams) Validate() error {
	if c.Name == "" {
		return runnerErrors.NewBadRequestError("missing name")
	}

	if c.Endpoint == "" {
		return runnerErrors.NewBadRequestError("missing endpoint")
	}

	if c.ReserveUsagePercentage > MaxReserveUsagePercentage || c.ReserveUsagePercentage < 0 {
		return runnerErrors.NewBadRequestError("value for reserve_usage_percentage must be an int between 0 and %d", MaxReserveUsagePercentage)
	}

	switch c.AuthType {
	case ForgeAuthTypePAT, ForgeAuthTypeApp:
	default:
		return runnerErrors.NewBadRequestError("invalid auth_type")
	}

	if c.AuthType == ForgeAuthTypePAT {
		if c.PAT.OAuth2Token == "" {
			return runnerErrors.NewBadRequestError("missing oauth2_token")
		}
	}

	if c.AuthType == ForgeAuthTypeApp {
		if err := c.App.Validate(); err != nil {
			return fmt.Errorf("invalid app: %w", err)
		}
	}

	return nil
}

// swagger:model UpdateGithubCredentialsParams
type UpdateGithubCredentialsParams struct {
	Name        *string    `json:"name,omitempty"`
	Description *string    `json:"description,omitempty"`
	PAT         *GithubPAT `json:"pat,omitempty"`
	App         *GithubApp `json:"app,omitempty"`
	// ReserveUsageEnabled toggles whether or not to allocate a certain
	// percentage of the available rate limit to critical operations such
	// as delete operations for runners that have finished their jobs.
	ReserveUsageEnabled *bool `json:"reserve_usage_enabled,omitempty"`
	// ReserveUsagePercentage is the percentage of available rate limit reserved
	// for critical operations. Setting this value too high will negatively impact
	// normal operations, so it is capped at 50%. A value between 5% and 20%
	// should be safe on most setups. Adjust this based on your usage patterns.
	ReserveUsagePercentage *int `json:"reserve_usage_percentage,omitempty"`
}

func (u UpdateGithubCredentialsParams) Validate() error {
	if u.PAT != nil && u.App != nil {
		return runnerErrors.NewBadRequestError("cannot update both PAT and App")
	}

	if u.PAT != nil {
		if u.PAT.OAuth2Token == "" {
			return runnerErrors.NewBadRequestError("missing oauth2_token")
		}
	}

	if u.App != nil {
		if err := u.App.Validate(); err != nil {
			return fmt.Errorf("invalid app: %w", err)
		}
	}

	if u.ReserveUsagePercentage != nil && (*u.ReserveUsagePercentage > MaxReserveUsagePercentage || *u.ReserveUsagePercentage < 0) {
		return runnerErrors.NewBadRequestError("value for reserve_usage_percentage must be an int between 0 and %d", MaxReserveUsagePercentage)
	}

	return nil
}

// swagger:model UpdateControllerParams
type UpdateControllerParams struct {
	MetadataURL          *string `json:"metadata_url,omitempty"`
	CallbackURL          *string `json:"callback_url,omitempty"`
	WebhookURL           *string `json:"webhook_url,omitempty"`
	AgentURL             *string `json:"agent_url,omitempty"`
	GARMAgentReleasesURL *string `json:"garm_agent_releases_url,omitempty"`
	SyncGARMAgentTools   *bool   `json:"enable_agent_tools_sync,omitempty"`
	// GARMAgentVersion pins the garm-agent version the controller uses. An
	// empty string or "latest" tracks the newest release at
	// GARMAgentReleasesURL; any other value must be a valid semver version.
	GARMAgentVersion *string `json:"garm_agent_version,omitempty"`
	// AllowInsecureGARMAgent configures deployed garm-agents to connect to
	// GARM over plain http/ws (the agent's force_insecure setting). Meant
	// for local development and testing only.
	AllowInsecureGARMAgent *bool `json:"allow_insecure_garm_agent,omitempty"`
	MinimumJobAgeBackoff   *uint `json:"minimum_job_age_backoff,omitempty"`
	// swagger:strfmt byte
	CACertBundle      []byte `json:"ca_cert_bundle,omitempty"`
	ClearCACertBundle *bool  `json:"clear_ca_cert_bundle,omitempty"`
}

func (u UpdateControllerParams) Validate() error {
	if u.MetadataURL != nil {
		u, err := url.Parse(*u.MetadataURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return runnerErrors.NewBadRequestError("invalid metadata_url")
		}
	}

	if len(u.CACertBundle) > 0 && u.ClearCACertBundle != nil && *u.ClearCACertBundle {
		return runnerErrors.NewBadRequestError("ca_cert_bundle and clear_ca_cert_bundle are mutually exclusive")
	}

	if len(u.CACertBundle) > 0 {
		if _, err := commonUtil.SanitizeCABundle(u.CACertBundle); err != nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle: %q", err)
		}
	}

	if u.CallbackURL != nil {
		u, err := url.Parse(*u.CallbackURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return runnerErrors.NewBadRequestError("invalid callback_url")
		}
	}

	if u.WebhookURL != nil {
		u, err := url.Parse(*u.WebhookURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return runnerErrors.NewBadRequestError("invalid webhook_url")
		}
	}

	if u.AgentURL != nil {
		u, err := url.Parse(*u.AgentURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return runnerErrors.NewBadRequestError("invalid agent_url")
		}
	}

	if u.GARMAgentVersion != nil {
		if err := ValidateGARMAgentVersion(strings.TrimSpace(*u.GARMAgentVersion)); err != nil {
			return err
		}
	}

	return nil
}

// swagger:model CreateScaleSetParams
type CreateScaleSetParams struct {
	RunnerPrefix

	Name          string `json:"name"`
	DisableUpdate bool   `json:"disable_update"`
	ScaleSetID    int    `json:"scale_set_id"`

	ProviderName           string              `json:"provider_name,omitempty"`
	MaxRunners             uint                `json:"max_runners,omitempty"`
	MinIdleRunners         uint                `json:"min_idle_runners,omitempty"`
	Image                  string              `json:"image,omitempty"`
	Flavor                 string              `json:"flavor,omitempty"`
	OSType                 commonParams.OSType `json:"os_type,omitempty"`
	OSArch                 commonParams.OSArch `json:"os_arch,omitempty"`
	Enabled                bool                `json:"enabled,omitempty"`
	RunnerBootstrapTimeout uint                `json:"runner_bootstrap_timeout,omitempty"`
	ExtraSpecs             json.RawMessage     `json:"extra_specs,omitempty"`
	EnableShell            bool                `json:"enable_shell"`
	// GithubRunnerGroup is the github runner group in which the runners of this
	// pool will be added to.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup string   `json:"github-runner-group,omitempty"`
	TemplateID        *uint    `json:"template_id,omitempty"`
	Labels            []string `json:"labels,omitempty"`
	// ProxyID is the ID of the proxy definition runners in this scale set
	// will use.
	ProxyID *uint `json:"proxy_id,omitempty"`
}

func (s *CreateScaleSetParams) Validate() error {
	if s.ProviderName == "" {
		return fmt.Errorf("missing provider")
	}

	if s.MinIdleRunners > s.MaxRunners {
		return fmt.Errorf("min_idle_runners cannot be larger than max_runners")
	}

	if s.MaxRunners == 0 {
		return fmt.Errorf("max_runners cannot be 0")
	}

	if s.Flavor == "" {
		return fmt.Errorf("missing flavor")
	}

	if s.Image == "" {
		return fmt.Errorf("missing image")
	}

	if s.Name == "" {
		return fmt.Errorf("missing scale set name")
	}

	return nil
}

// GitHubLabels returns the label list for GitHub scale set API calls.
// The scale set name is always included as the first "System" label,
// matching actions-runner-controller behavior. Additional labels
// are appended with deduplication.
func (s CreateScaleSetParams) GitHubLabels() []Label {
	labels := []Label{{Name: s.Name, Type: "System"}}
	seen := map[string]bool{s.Name: true}
	for _, l := range s.Labels {
		if seen[l] {
			continue
		}
		seen[l] = true
		labels = append(labels, Label{Name: l})
	}
	return labels
}

// swagger:model UpdateScaleSetParams
type UpdateScaleSetParams struct {
	RunnerPrefix

	Name                   string              `json:"name,omitempty"`
	DisableUpdate          *bool               `json:"disable_update,omitempty"`
	Enabled                *bool               `json:"enabled,omitempty"`
	MaxRunners             *uint               `json:"max_runners,omitempty"`
	MinIdleRunners         *uint               `json:"min_idle_runners,omitempty"`
	RunnerBootstrapTimeout *uint               `json:"runner_bootstrap_timeout,omitempty"`
	Image                  string              `json:"image,omitempty"`
	Flavor                 string              `json:"flavor,omitempty"`
	OSType                 commonParams.OSType `json:"os_type,omitempty"`
	OSArch                 commonParams.OSArch `json:"os_arch,omitempty"`
	ExtraSpecs             json.RawMessage     `json:"extra_specs,omitempty"`
	EnableShell            *bool               `json:"enable_shell"`
	// GithubRunnerGroup is the github runner group in which the runners of this
	// pool will be added to.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup *string        `json:"runner_group,omitempty"`
	State             *ScaleSetState `json:"state"`
	ExtendedState     *string        `json:"extended_state"`
	TemplateID        *uint          `json:"template_id,omitempty"`
	ScaleSetID        int            `json:"-"`
	// ProxyID is the ID of the proxy definition runners in this scale set
	// will use. Setting it to 0 removes the proxy from the scale set.
	ProxyID *uint `json:"proxy_id,omitempty"`
}

// swagger:model CreateGiteaEndpointParams
type CreateGiteaEndpointParams struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	APIBaseURL  string `json:"api_base_url,omitempty"`
	BaseURL     string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CACertBundle             []byte `json:"ca_cert_bundle,omitempty"`
	ToolsMetadataURL         string `json:"tools_metadata_url,omitempty"`
	UseInternalToolsMetadata *bool  `json:"use_internal_tools_metadata,omitempty"`
}

func (c CreateGiteaEndpointParams) Validate() error {
	if c.APIBaseURL == "" {
		return runnerErrors.NewBadRequestError("missing api_base_url")
	}

	parsed, err := url.Parse(c.APIBaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}
	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}

	if c.BaseURL == "" {
		return runnerErrors.NewBadRequestError("missing base_url")
	}

	parsed, err = url.Parse(c.BaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid base_url")
	}

	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}

	if err := validateToolsMetadataURL(c.ToolsMetadataURL); err != nil {
		return err
	}

	if c.CACertBundle != nil {
		block, _ := pem.Decode(c.CACertBundle)
		if block == nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
		if _, err := x509.ParseCertificates(block.Bytes); err != nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
	}

	return nil
}

// swagger:model UpdateGiteaEndpointParams
type UpdateGiteaEndpointParams struct {
	Description *string `json:"description,omitempty"`
	APIBaseURL  *string `json:"api_base_url,omitempty"`
	BaseURL     *string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CACertBundle             []byte `json:"ca_cert_bundle,omitempty"`
	ToolsMetadataURL         string `json:"tools_metadata_url,omitempty"`
	UseInternalToolsMetadata *bool  `json:"use_internal_tools_metadata,omitempty"`
}

func (u UpdateGiteaEndpointParams) Validate() error {
	if u.APIBaseURL != nil {
		parsed, err := url.Parse(*u.APIBaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
		switch parsed.Scheme {
		case httpsScheme, httpScheme:
		default:
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
	}

	if u.BaseURL != nil {
		parsed, err := url.Parse(*u.BaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return runnerErrors.NewBadRequestError("invalid base_url")
		}
		switch parsed.Scheme {
		case httpsScheme, httpScheme:
		default:
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
	}

	if u.CACertBundle != nil {
		block, _ := pem.Decode(u.CACertBundle)
		if block == nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
		if _, err := x509.ParseCertificates(block.Bytes); err != nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
	}

	if err := validateToolsMetadataURL(u.ToolsMetadataURL); err != nil {
		return err
	}

	return nil
}

// swagger:model CreateGiteaCredentialsParams
type CreateGiteaCredentialsParams struct {
	Name        string        `json:"name,omitempty"`
	Description string        `json:"description,omitempty"`
	Endpoint    string        `json:"endpoint,omitempty"`
	AuthType    ForgeAuthType `json:"auth_type,omitempty"`
	PAT         GithubPAT     `json:"pat,omitempty"`
	App         GithubApp     `json:"app,omitempty"`
}

func (c CreateGiteaCredentialsParams) Validate() error {
	if c.Name == "" {
		return runnerErrors.NewBadRequestError("missing name")
	}

	if c.Endpoint == "" {
		return runnerErrors.NewBadRequestError("missing endpoint")
	}

	switch c.AuthType {
	case ForgeAuthTypePAT:
	default:
		return runnerErrors.NewBadRequestError("invalid auth_type: %s", c.AuthType)
	}

	if c.AuthType == ForgeAuthTypePAT {
		if c.PAT.OAuth2Token == "" {
			return runnerErrors.NewBadRequestError("missing oauth2_token")
		}
	}

	return nil
}

// swagger:model UpdateGiteaCredentialsParams
type UpdateGiteaCredentialsParams struct {
	Name        *string    `json:"name,omitempty"`
	Description *string    `json:"description,omitempty"`
	PAT         *GithubPAT `json:"pat,omitempty"`
}

func (u UpdateGiteaCredentialsParams) Validate() error {
	if u.PAT != nil {
		if u.PAT.OAuth2Token == "" {
			return runnerErrors.NewBadRequestError("missing oauth2_token")
		}
	}

	return nil
}

// CreateForgejoEndpointParams holds the parameters used to create a new
// Forgejo endpoint. The fields intentionally mirror
// CreateGiteaEndpointParams; the types are kept separate because the two
// forges evolve independently.

// swagger:model CreateForgejoEndpointParams
type CreateForgejoEndpointParams struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	APIBaseURL  string `json:"api_base_url,omitempty"`
	BaseURL     string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CACertBundle             []byte `json:"ca_cert_bundle,omitempty"`
	ToolsMetadataURL         string `json:"tools_metadata_url,omitempty"`
	UseInternalToolsMetadata *bool  `json:"use_internal_tools_metadata,omitempty"`
}

func (c CreateForgejoEndpointParams) Validate() error {
	if c.APIBaseURL == "" {
		return runnerErrors.NewBadRequestError("missing api_base_url")
	}

	parsed, err := url.Parse(c.APIBaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}
	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid api_base_url")
	}

	if c.BaseURL == "" {
		return runnerErrors.NewBadRequestError("missing base_url")
	}

	parsed, err = url.Parse(c.BaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid base_url")
	}

	switch parsed.Scheme {
	case httpsScheme, httpScheme:
	default:
		return runnerErrors.NewBadRequestError("invalid base_url")
	}

	if err := validateToolsMetadataURL(c.ToolsMetadataURL); err != nil {
		return err
	}

	if c.CACertBundle != nil {
		block, _ := pem.Decode(c.CACertBundle)
		if block == nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
		if _, err := x509.ParseCertificates(block.Bytes); err != nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
	}

	return nil
}

// swagger:model UpdateForgejoEndpointParams
type UpdateForgejoEndpointParams struct {
	Description *string `json:"description,omitempty"`
	APIBaseURL  *string `json:"api_base_url,omitempty"`
	BaseURL     *string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CACertBundle             []byte `json:"ca_cert_bundle,omitempty"`
	ToolsMetadataURL         string `json:"tools_metadata_url,omitempty"`
	UseInternalToolsMetadata *bool  `json:"use_internal_tools_metadata,omitempty"`
}

func (u UpdateForgejoEndpointParams) Validate() error {
	if u.APIBaseURL != nil {
		parsed, err := url.Parse(*u.APIBaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
		switch parsed.Scheme {
		case httpsScheme, httpScheme:
		default:
			return runnerErrors.NewBadRequestError("invalid api_base_url")
		}
	}

	if u.BaseURL != nil {
		parsed, err := url.Parse(*u.BaseURL)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return runnerErrors.NewBadRequestError("invalid base_url")
		}
		switch parsed.Scheme {
		case httpsScheme, httpScheme:
		default:
			return runnerErrors.NewBadRequestError("invalid base_url")
		}
	}

	if u.CACertBundle != nil {
		block, _ := pem.Decode(u.CACertBundle)
		if block == nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
		if _, err := x509.ParseCertificates(block.Bytes); err != nil {
			return runnerErrors.NewBadRequestError("invalid ca_cert_bundle")
		}
	}

	if err := validateToolsMetadataURL(u.ToolsMetadataURL); err != nil {
		return err
	}

	return nil
}

// swagger:model CreateForgejoCredentialsParams
type CreateForgejoCredentialsParams struct {
	Name        string        `json:"name,omitempty"`
	Description string        `json:"description,omitempty"`
	Endpoint    string        `json:"endpoint,omitempty"`
	AuthType    ForgeAuthType `json:"auth_type,omitempty"`
	PAT         GithubPAT     `json:"pat,omitempty"`
}

func (c CreateForgejoCredentialsParams) Validate() error {
	if c.Name == "" {
		return runnerErrors.NewBadRequestError("missing name")
	}

	if c.Endpoint == "" {
		return runnerErrors.NewBadRequestError("missing endpoint")
	}

	switch c.AuthType {
	case ForgeAuthTypePAT:
	default:
		return runnerErrors.NewBadRequestError("invalid auth_type: %s", c.AuthType)
	}

	if c.PAT.OAuth2Token == "" {
		return runnerErrors.NewBadRequestError("missing oauth2_token")
	}

	return nil
}

// swagger:model UpdateForgejoCredentialsParams
type UpdateForgejoCredentialsParams struct {
	Name        *string    `json:"name,omitempty"`
	Description *string    `json:"description,omitempty"`
	PAT         *GithubPAT `json:"pat,omitempty"`
}

func (u UpdateForgejoCredentialsParams) Validate() error {
	if u.PAT != nil {
		if u.PAT.OAuth2Token == "" {
			return runnerErrors.NewBadRequestError("missing oauth2_token")
		}
	}

	return nil
}

// swagger:model CreateTemplateParams
type CreateTemplateParams struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// swagger:strfmt byte
	Data      []byte              `json:"data"`
	OSType    commonParams.OSType `json:"os_type"`
	ForgeType EndpointType        `json:"forge_type,omitempty"`
	IsSystem  bool                `json:"-"`
}

func (c *CreateTemplateParams) Validate() error {
	if c.Name == "" {
		return fmt.Errorf("name cannot be empty")
	}

	if len(c.Data) == 0 {
		return fmt.Errorf("template data is empty")
	}

	switch c.OSType {
	case commonParams.Linux, commonParams.Windows:
	default:
		return fmt.Errorf("invalid OS type: %q", c.OSType)
	}

	switch c.ForgeType {
	case GithubEndpointType, GiteaEndpointType, ForgejoEndpointType:
	default:
		return fmt.Errorf("invalid forge type: %q", c.ForgeType)
	}
	return nil
}

// swagger:model UpdateTemplateParams
type UpdateTemplateParams struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	// swagger:strfmt byte
	Data []byte `json:"data"`
}

func (u *UpdateTemplateParams) Validate() error {
	if u.Name != nil && *u.Name == "" {
		return fmt.Errorf("name cannot be empty")
	}

	return nil
}

// validateProxyURL validates a proxy URL. Credentials must not be embedded
// in the URL itself. They are set separately and composed into the final
// proxy URL when needed.
func validateProxyURL(proxyURL string) error {
	parsed, err := url.Parse(proxyURL)
	if err != nil {
		return runnerErrors.NewBadRequestError("invalid proxy URL: %q", proxyURL)
	}

	switch parsed.Scheme {
	case httpScheme, httpsScheme, socks5Scheme:
	default:
		return runnerErrors.NewBadRequestError("invalid proxy URL scheme %q; supported schemes are http, https and socks5", parsed.Scheme)
	}

	if parsed.Host == "" {
		return runnerErrors.NewBadRequestError("invalid proxy URL: %q; missing host", proxyURL)
	}

	if parsed.User != nil {
		return runnerErrors.NewBadRequestError("proxy URLs must not embed credentials; use the username and password fields instead")
	}

	return nil
}

// swagger:model CreateProxyParams
type CreateProxyParams struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`

	// HTTPProxy is the proxy URL used for plain HTTP requests.
	HTTPProxy string `json:"http_proxy,omitempty"`
	// HTTPSProxy is the proxy URL used for HTTPS requests.
	HTTPSProxy string `json:"https_proxy,omitempty"`
	// NoProxy is a comma separated list of hosts, domains or CIDRs for
	// which the proxy should be bypassed.
	NoProxy string `json:"no_proxy,omitempty"`

	// Username is the username used to authenticate to the proxy.
	Username string `json:"username,omitempty"`
	// Password is the password used to authenticate to the proxy.
	Password string `json:"password,omitempty"`
}

func (c *CreateProxyParams) Validate() error {
	if c.Name == "" {
		return runnerErrors.NewBadRequestError("name cannot be empty")
	}

	if c.HTTPProxy == "" && c.HTTPSProxy == "" {
		return runnerErrors.NewBadRequestError("at least one of http_proxy or https_proxy must be set")
	}

	if c.HTTPProxy != "" {
		if err := validateProxyURL(c.HTTPProxy); err != nil {
			return err
		}
	}

	if c.HTTPSProxy != "" {
		if err := validateProxyURL(c.HTTPSProxy); err != nil {
			return err
		}
	}

	if c.Password != "" && c.Username == "" {
		return runnerErrors.NewBadRequestError("password cannot be set without a username")
	}

	return nil
}

// swagger:model UpdateProxyParams
type UpdateProxyParams struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`

	// HTTPProxy is the proxy URL used for plain HTTP requests.
	HTTPProxy *string `json:"http_proxy,omitempty"`
	// HTTPSProxy is the proxy URL used for HTTPS requests.
	HTTPSProxy *string `json:"https_proxy,omitempty"`
	// NoProxy is a comma separated list of hosts, domains or CIDRs for
	// which the proxy should be bypassed. Setting it to an empty string
	// clears the value.
	NoProxy *string `json:"no_proxy,omitempty"`

	// Username is the username used to authenticate to the proxy. Setting
	// it to an empty string clears the proxy credentials.
	Username *string `json:"username,omitempty"`
	// Password is the password used to authenticate to the proxy. Setting
	// it to an empty string clears the password.
	Password *string `json:"password,omitempty"`
}

func (u *UpdateProxyParams) Validate() error {
	if u.Name != nil && *u.Name == "" {
		return runnerErrors.NewBadRequestError("name cannot be empty")
	}

	if u.HTTPProxy != nil && *u.HTTPProxy != "" {
		if err := validateProxyURL(*u.HTTPProxy); err != nil {
			return err
		}
	}

	if u.HTTPSProxy != nil && *u.HTTPSProxy != "" {
		if err := validateProxyURL(*u.HTTPSProxy); err != nil {
			return err
		}
	}

	return nil
}

// swagger:model UpdateFileObjectParams
type UpdateFileObjectParams struct {
	Name        *string  `json:"name"`
	Description *string  `json:"description"`
	Tags        []string `json:"tags"`
}

func (u *UpdateFileObjectParams) Validate() error {
	if u.Name != nil && *u.Name == "" {
		return fmt.Errorf("name cannot be empty")
	}

	return nil
}

// swagger:model CreateFileObjectParams
type CreateFileObjectParams struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Size        int64    `json:"size"`
	Tags        []string `json:"tags"`
}

// swagger:model CreateGARMToolParams
type CreateGARMToolParams struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Size        int64               `json:"size"`
	OSType      commonParams.OSType `json:"os_type"`
	OSArch      commonParams.OSArch `json:"os_arch"`
	Version     string              `json:"version"`
	Origin      string              `json:"origin,omitempty"`
}

// swagger:model RestoreTemplateRequest
type RestoreTemplateRequest struct {
	Forge  EndpointType        `json:"forge"`
	OSType commonParams.OSType `json:"os_type"`
	// RestoreAll indicates whether or not to restore all known
	// system owned templates. If set, the Forge and OSType params
	// are ignored.
	RestoreAll bool `json:"restore_all"`
}
