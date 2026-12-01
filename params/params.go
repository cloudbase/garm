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
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/bradleyfalzon/ghinstallation/v2"
	"github.com/google/go-github/v84/github"
	"github.com/google/uuid"
	"golang.org/x/mod/semver"
	"golang.org/x/oauth2"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	commonParams "github.com/cloudbase/garm-provider-common/params"
	"github.com/cloudbase/garm/util/appdefaults"
	garmX509 "github.com/cloudbase/garm/util/x509"
)

// GARMAgentLatestVersion denotes that the controller should track the latest
// GARM agent release available at GARMAgentReleasesURL. An empty version is
// equivalent.
const GARMAgentLatestVersion = "latest"

// semverCoreRe matches a full major.minor.patch version core with an optional
// leading "v". golang.org/x/mod/semver alone would also accept shorthands
// like "v1" or "v1.2", which are not valid semver.
var semverCoreRe = regexp.MustCompile(`^v?\d+\.\d+\.\d+([-+]|$)`)

// ValidateGARMAgentVersion checks that a GARM agent version is either empty,
// the "latest" keyword or a valid semver version (with or without a leading
// "v"). It is used by the API, the CLI and the database layer so an invalid
// version is rejected everywhere controller info can be updated.
func ValidateGARMAgentVersion(version string) error {
	if version == "" || version == GARMAgentLatestVersion {
		return nil
	}
	canonical := version
	if !strings.HasPrefix(canonical, "v") {
		canonical = "v" + canonical
	}
	if !semverCoreRe.MatchString(canonical) || !semver.IsValid(canonical) {
		return runnerErrors.NewBadRequestError("invalid garm_agent_version %q: must be %q or a semver version (e.g. v1.2.3)", version, GARMAgentLatestVersion)
	}
	return nil
}

type (
	ForgeEntityType     string
	EventType           string
	EventLevel          string
	ProviderType        string
	JobStatus           string
	RunnerStatus        string
	WebhookEndpointType string
	ForgeAuthType       string
	EndpointType        string
	PoolBalancerType    string
	ScaleSetState       string
	ScaleSetMessageType string
)

func (s RunnerStatus) IsValid() bool {
	switch s {
	case RunnerIdle, RunnerPending, RunnerTerminated,
		RunnerInstalling, RunnerFailed,
		RunnerActive, RunnerOffline,
		RunnerUnknown, RunnerOnline:

		return true
	}
	return false
}

const (
	// PoolBalancerTypeRoundRobin will try to cycle through the pools of an entity
	// in a round robin fashion. For example, if a repository has multiple pools that
	// match a certain set of labels, and the entity is configured to use round robin
	// balancer, the pool manager will attempt to create instances in each pool in turn
	// for each job that needs to be serviced. So job1 in pool1, job2 in pool2 and so on.
	PoolBalancerTypeRoundRobin PoolBalancerType = "roundrobin"
	// PoolBalancerTypePack will try to create instances in the first pool that matches
	// the required labels. If the pool is full, it will move on to the next pool and so on.
	PoolBalancerTypePack PoolBalancerType = "pack"
	// PoolBalancerTypeNone denotes to the default behavior of the pool manager, which is
	// to use the round robin balancer.
	PoolBalancerTypeNone PoolBalancerType = ""
)

const (
	AutoEndpointType    EndpointType = ""
	GithubEndpointType  EndpointType = "github"
	GiteaEndpointType   EndpointType = "gitea"
	ForgejoEndpointType EndpointType = "forgejo"
)

// SupportsInstancePools reports whether this forge type supports
// instance-level (global/admin) runner pools.
func (e EndpointType) SupportsInstancePools() bool {
	switch e {
	case GiteaEndpointType, ForgejoEndpointType:
		return true
	default:
		return false
	}
}

const (
	// LXDProvider represents the LXD provider.
	LXDProvider ProviderType = "lxd"
	// ExternalProvider represents an external provider.
	ExternalProvider ProviderType = "external"
)

const (
	// WebhookEndpointDirect instructs garm that it should attempt to create a webhook
	// in the target entity, using the callback URL defined in the config as a target.
	WebhookEndpointDirect WebhookEndpointType = "direct"
	// WebhookEndpointTunnel instructs garm that it should attempt to create a webhook
	// in the target entity, using the tunnel URL as a base for the webhook URL.
	// This is defined for future use.
	WebhookEndpointTunnel WebhookEndpointType = "tunnel"
)

const (
	JobStatusQueued     JobStatus = "queued"
	JobStatusInProgress JobStatus = "in_progress"
	JobStatusCompleted  JobStatus = "completed"
)

const (
	// SystemUser is a virtual user that identifies the system itself.
	SystemUser = "system"
)

const (
	ForgeEntityTypeRepository   ForgeEntityType = "repository"
	ForgeEntityTypeOrganization ForgeEntityType = "organization"
	ForgeEntityTypeEnterprise   ForgeEntityType = "enterprise"
	ForgeEntityTypeInstance     ForgeEntityType = "instance"
)

const (
	MetricsLabelEnterpriseScope   = "Enterprise"
	MetricsLabelRepositoryScope   = "Repository"
	MetricsLabelOrganizationScope = "Organization"
	MetricsLabelInstanceScope     = "Instance"
)

const (
	StatusEvent     EventType = "status"
	FetchTokenEvent EventType = "fetchToken"
)

const (
	EventInfo    EventLevel = "info"
	EventWarning EventLevel = "warning"
	EventError   EventLevel = "error"
)

const (
	RunnerIdle       RunnerStatus = "idle"
	RunnerPending    RunnerStatus = "pending"
	RunnerTerminated RunnerStatus = "terminated"
	RunnerInstalling RunnerStatus = "installing"
	RunnerFailed     RunnerStatus = "failed"
	RunnerActive     RunnerStatus = "active"
	RunnerOffline    RunnerStatus = "offline"
	RunnerOnline     RunnerStatus = "online"
	RunnerUnknown    RunnerStatus = "unknown"
)

const (
	// ForgeAuthTypePAT is the OAuth token based authentication
	ForgeAuthTypePAT ForgeAuthType = "pat"
	// ForgeAuthTypeApp is the GitHub App based authentication
	ForgeAuthTypeApp ForgeAuthType = "app"
)

func (e ForgeEntityType) String() string {
	return string(e)
}

const (
	ScaleSetPendingCreate      ScaleSetState = "pending_create"
	ScaleSetCreated            ScaleSetState = "created"
	ScaleSetError              ScaleSetState = "error"
	ScaleSetPendingDelete      ScaleSetState = "pending_delete"
	ScaleSetPendingForceDelete ScaleSetState = "pending_force_delete"
)

const (
	MessageTypeRunnerScaleSetJobMessages ScaleSetMessageType = "RunnerScaleSetJobMessages"
)

const (
	MessageTypeJobAssigned  = "JobAssigned"
	MessageTypeJobCompleted = "JobCompleted"
	MessageTypeJobStarted   = "JobStarted"
	MessageTypeJobAvailable = "JobAvailable"
)

var InstanceStatusTransitions = map[commonParams.InstanceStatus][]commonParams.InstanceStatus{
	commonParams.InstanceRunning: {
		commonParams.InstancePendingDelete,
		commonParams.InstancePendingForceDelete,
		commonParams.InstanceStopped,
		commonParams.InstanceStatusUnknown,
	},
	commonParams.InstanceStopped: {
		commonParams.InstancePendingDelete,
		commonParams.InstancePendingForceDelete,
		commonParams.InstanceRunning,
		commonParams.InstanceStatusUnknown,
	},
	commonParams.InstanceError: {
		commonParams.InstancePendingDelete,
		commonParams.InstancePendingForceDelete,
		commonParams.InstanceStatusUnknown,
		commonParams.InstanceDeleting,
	},
	commonParams.InstancePendingDelete: {
		commonParams.InstanceDeleting,
		commonParams.InstancePendingForceDelete,
	},
	commonParams.InstancePendingForceDelete: {
		commonParams.InstanceDeleting,
	},
	commonParams.InstanceDeleting: {
		commonParams.InstanceError,
		commonParams.InstanceDeleted,
	},
	commonParams.InstanceDeleted: {}, // no further transitions possible
	commonParams.InstancePendingCreate: {
		commonParams.InstancePendingDelete,
		commonParams.InstanceCreating,
		commonParams.InstancePendingForceDelete,
	},
	commonParams.InstanceCreating: {
		commonParams.InstanceError,
		commonParams.InstanceRunning,
	},
	commonParams.InstanceStatusUnknown: {
		commonParams.InstanceRunning,
		commonParams.InstanceStopped,
		commonParams.InstanceError,
		commonParams.InstancePendingDelete,
		commonParams.InstancePendingForceDelete,
		commonParams.InstanceDeleting,
		commonParams.InstanceDeleted,
		commonParams.InstancePendingCreate,
		commonParams.InstanceCreating,
	},
}

var RunnerStatusTransitions = map[RunnerStatus][]RunnerStatus{
	RunnerPending: {
		RunnerFailed,
		RunnerInstalling,
		RunnerTerminated,
		RunnerPending,
		// The forge assigns jobs based on its own registration state; a
		// "job started" event can arrive before the runner's own idle
		// callback (or the image may never send callbacks at all), so a
		// runner the forge considers busy is authoritatively active.
		RunnerActive,
	},
	RunnerInstalling: {
		RunnerFailed,
		RunnerIdle,
		RunnerTerminated,
		RunnerInstalling,
		// Same as RunnerPending: the forge saying a job started on this
		// runner is proof it finished installing.
		RunnerActive,
		// When an agent manages the runner, the runner itself is offline,
		// until the process is started and set online by the agent.
		RunnerOffline,
	},
	RunnerIdle: {
		RunnerOffline,
		RunnerActive,
		RunnerTerminated,
		RunnerIdle,
	},
	RunnerActive: {
		RunnerTerminated,
		RunnerActive,
	},
	RunnerFailed: {
		RunnerTerminated,
		RunnerFailed,
	},
	RunnerOffline: {
		RunnerIdle,
		RunnerActive,
		RunnerTerminated,
		RunnerOffline,
	},
	RunnerTerminated: {
		RunnerTerminated,
	},
}

// swagger:model StatusMessage
type StatusMessage struct {
	CreatedAt  time.Time  `json:"created_at,omitempty"`
	Message    string     `json:"message,omitempty"`
	EventType  EventType  `json:"event_type,omitempty"`
	EventLevel EventLevel `json:"event_level,omitempty"`
}

// swagger:model EntityEvent
type EntityEvent struct {
	ID        uint      `json:"id,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`

	EventType  EventType  `json:"event_type,omitempty"`
	EventLevel EventLevel `json:"event_level,omitempty"`
	Message    string     `json:"message,omitempty"`
}

// swagger:model Instance
type Instance struct {
	// ID is the database ID of this instance.
	ID string `json:"id,omitempty"`

	// PeoviderID is the unique ID the provider associated
	// with the compute instance. We use this to identify the
	// instance in the provider.
	ProviderID string `json:"provider_id,omitempty"`

	// ProviderName is the name of the IaaS where the instance was
	// created.
	ProviderName string `json:"provider_name"`

	// AgentID is the github runner agent ID.
	AgentID int64 `json:"agent_id,omitempty"`

	// Name is the name associated with an instance. Depending on
	// the provider, this may or may not be useful in the context of
	// the provider, but we can use it internally to identify the
	// instance.
	Name string `json:"name,omitempty"`

	// OSType is the operating system type. For now, only Linux and
	// Windows are supported.
	OSType commonParams.OSType `json:"os_type,omitempty"`

	// OSName is the name of the OS. Eg: ubuntu, centos, etc.
	OSName string `json:"os_name,omitempty"`

	// OSVersion is the version of the operating system.
	OSVersion string `json:"os_version,omitempty"`

	// OSArch is the operating system architecture.
	OSArch commonParams.OSArch `json:"os_arch,omitempty"`

	// Addresses is a list of IP addresses the provider reports
	// for this instance.
	Addresses []commonParams.Address `json:"addresses,omitempty"`

	// Status is the status of the instance inside the provider (eg: running, stopped, etc)
	Status commonParams.InstanceStatus `json:"status,omitempty"`

	// RunnerStatus is the github runner status as it appears on GitHub.
	RunnerStatus RunnerStatus `json:"runner_status,omitempty"`

	// PoolID is the ID of the garm pool to which a runner belongs.
	PoolID string `json:"pool_id,omitempty"`

	// ScaleSetID is the ID of the scale set to which a runner belongs.
	ScaleSetID uint `json:"scale_set_id,omitempty"`

	// ProviderFault holds any error messages captured from the IaaS provider that is
	// responsible for managing the lifecycle of the runner.
	//
	// swagger:strfmt byte
	ProviderFault []byte `json:"provider_fault,omitempty"`

	// StatusMessages is a list of status messages sent back by the runner as it sets itself
	// up.
	StatusMessages []StatusMessage `json:"status_messages,omitempty"`

	// CreatedAt is the timestamp of the creation of this runner.
	CreatedAt time.Time `json:"created_at,omitempty"`

	// UpdatedAt is the timestamp of the last update to this runner.
	UpdatedAt time.Time `json:"updated_at,omitempty"`

	// GithubRunnerGroup is the github runner group to which the runner belongs.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup string `json:"github-runner-group,omitempty"`

	// Job is the current job that is being serviced by this runner.
	Job *Job `json:"job,omitempty"`

	// Heartbeat is the last recorded heartbeat from the runner
	Heartbeat    time.Time         `json:"heartbeat"`
	Capabilities AgentCapabilities `json:"capabilities"`

	// Generation is the pool generation at the time of creating this instance.
	// This field is to track a divergence between when the instance was created
	// and the settings currently set on a pool. We can then use this field to know
	// if the instance is out of date with the pool, allowing us to remove it if we
	// need to.
	Generation uint64 `json:"generation"`

	// Do not serialize sensitive info.
	CallbackURL      string            `json:"-"`
	MetadataURL      string            `json:"-"`
	CreateAttempt    int               `json:"-"`
	TokenFetched     bool              `json:"-"`
	AditionalLabels  []string          `json:"-"`
	JitConfiguration map[string]string `json:"-"`
}

func (i Instance) GetCreatedAt() time.Time {
	return i.CreatedAt
}

func (i Instance) GetName() string {
	return i.Name
}

func (i Instance) GetID() string {
	return i.ID
}

// used by swagger client generated code
// swagger:model Instances
type Instances []Instance

type BootstrapInstance struct {
	Name  string                              `json:"name,omitempty"`
	Tools []*github.RunnerApplicationDownload `json:"tools,omitempty"`
	// RepoURL is the URL the github runner agent needs to configure itself.
	RepoURL string `json:"repo_url,omitempty"`
	// CallbackUrl is the URL where the instance can send a post, signaling
	// progress or status.
	CallbackURL string `json:"callback-url,omitempty"`
	// MetadataURL is the URL where instances can fetch information needed to set themselves up.
	MetadataURL string `json:"metadata-url,omitempty"`
	// InstanceToken is the token that needs to be set by the instance in the headers
	// in order to send updated back to the garm via CallbackURL.
	InstanceToken string `json:"instance-token,omitempty"`
	// SSHKeys are the ssh public keys we may want to inject inside the runners, if the
	// provider supports it.
	SSHKeys []string `json:"ssh-keys,omitempty"`
	// ExtraSpecs is an opaque raw json that gets sent to the provider
	// as part of the bootstrap params for instances. It can contain
	// any kind of data needed by providers. The contents of this field means
	// nothing to garm itself. We don't act on the information in this field at
	// all. We only validate that it's a proper json.
	ExtraSpecs json.RawMessage `json:"extra_specs,omitempty"`

	// GitHubRunnerGroup is the github runner group in which the newly installed runner
	// should be added to. The runner group must be created by someone with access to the
	// enterprise.
	GitHubRunnerGroup string `json:"github-runner-group,omitempty"`

	// CACertBundle is a CA certificate bundle which will be sent to instances and which
	// will tipically be installed as a system wide trusted root CA. by either cloud-init
	// or whatever mechanism the provider will use to set up the runner.
	//
	// swagger:strfmt byte
	CACertBundle []byte `json:"ca-cert-bundle,omitempty"`

	// OSArch is the target OS CPU architecture of the runner.
	OSArch commonParams.OSArch `json:"arch,omitempty"`

	// OSType is the target OS platform of the runner (windows, linux).
	OSType commonParams.OSType `json:"os_type,omitempty"`

	// Flavor is the platform specific abstraction that defines what resources will be allocated
	// to the runner (CPU, RAM, disk space, etc). This field is meaningful to the provider which
	// handles the actual creation.
	Flavor string `json:"flavor,omitempty"`

	// Image is the platform specific identifier of the operating system template that will be used
	// to spin up a new machine.
	Image string `json:"image,omitempty"`

	// Labels are a list of github runner labels that will be added to the runner.
	Labels []string `json:"labels,omitempty"`

	// PoolID is the ID of the garm pool to which this runner belongs.
	PoolID string `json:"pool_id,omitempty"`

	// UserDataOptions are the options for the user data generation.
	UserDataOptions UserDataOptions `json:"user_data_options,omitempty"`
}

type UserDataOptions struct {
	DisableUpdatesOnBoot bool     `json:"disable_updates_on_boot,omitempty"`
	ExtraPackages        []string `json:"extra_packages,omitempty"`
}

type Tag struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// swagger:model Pool
type Pool struct {
	RunnerPrefix

	ID             string              `json:"id,omitempty"`
	ProviderName   string              `json:"provider_name,omitempty"`
	MaxRunners     uint                `json:"max_runners,omitempty"`
	MinIdleRunners uint                `json:"min_idle_runners,omitempty"`
	Image          string              `json:"image,omitempty"`
	Flavor         string              `json:"flavor,omitempty"`
	OSType         commonParams.OSType `json:"os_type,omitempty"`
	OSArch         commonParams.OSArch `json:"os_arch,omitempty"`
	Tags           []Tag               `json:"tags,omitempty"`
	Enabled        bool                `json:"enabled,omitempty"`
	Instances      []Instance          `json:"instances,omitempty"`
	EnableShell    bool                `json:"enable_shell"`

	// Generation holds the numeric generation of the pool. This number
	// will be incremented, every time certain settings of the pool, which
	// may influence how runners are created (flavor, specs, image) are changed.
	// When a runner is created, this generation will be copied to the runners as
	// well. That way if some settings diverge, we can target those runners
	// to be recreated.
	Generation uint64 `json:"generation"`

	RepoID   string `json:"repo_id,omitempty"`
	RepoName string `json:"repo_name,omitempty"`

	OrgID   string `json:"org_id,omitempty"`
	OrgName string `json:"org_name,omitempty"`

	EnterpriseID   string `json:"enterprise_id,omitempty"`
	EnterpriseName string `json:"enterprise_name,omitempty"`

	ForgeInstanceID string `json:"forge_instance_id,omitempty"`

	Endpoint ForgeEndpoint `json:"endpoint,omitempty"`

	RunnerBootstrapTimeout uint      `json:"runner_bootstrap_timeout,omitempty"`
	CreatedAt              time.Time `json:"created_at,omitempty"`
	UpdatedAt              time.Time `json:"updated_at,omitempty"`
	// ExtraSpecs is an opaque raw json that gets sent to the provider
	// as part of the bootstrap params for instances. It can contain
	// any kind of data needed by providers. The contents of this field means
	// nothing to garm itself. We don't act on the information in this field at
	// all. We only validate that it's a proper json.
	ExtraSpecs json.RawMessage `json:"extra_specs,omitempty"`
	// GithubRunnerGroup is the github runner group in which the runners will be added.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup string `json:"github-runner-group,omitempty"`

	// Priority is the priority of the pool. The higher the number, the higher the priority.
	// When fetching matching pools for a set of tags, the result will be sorted in descending
	// order of priority.
	Priority uint `json:"priority,omitempty"`

	TemplateID   uint   `json:"template_id,omitempty"`
	TemplateName string `json:"template_name,omitempty"`

	// ProxyID is the ID of the proxy definition that will be used by runners
	// spawned in this pool. Runners will use the proxy settings to reach back
	// to GARM, the forge and any other resources they need during setup.
	ProxyID   uint   `json:"proxy_id,omitempty"`
	ProxyName string `json:"proxy_name,omitempty"`
}

func (p Pool) BelongsTo(entity ForgeEntity) bool {
	switch p.PoolType() {
	case ForgeEntityTypeRepository:
		return p.RepoID == entity.ID
	case ForgeEntityTypeOrganization:
		return p.OrgID == entity.ID
	case ForgeEntityTypeEnterprise:
		return p.EnterpriseID == entity.ID
	case ForgeEntityTypeInstance:
		return p.ForgeInstanceID == entity.ID
	}
	return false
}

func (p Pool) GetCreatedAt() time.Time {
	return p.CreatedAt
}

func (p Pool) MinIdleRunnersAsInt() int {
	if p.MinIdleRunners > math.MaxInt {
		return math.MaxInt
	}

	return int(p.MinIdleRunners)
}

func (p Pool) MaxRunnersAsInt() int {
	if p.MaxRunners > math.MaxInt {
		return math.MaxInt
	}
	return int(p.MaxRunners)
}

func (p Pool) GetEntity() (ForgeEntity, error) {
	switch p.PoolType() {
	case ForgeEntityTypeRepository:
		return ForgeEntity{
			ID:         p.RepoID,
			EntityType: ForgeEntityTypeRepository,
		}, nil
	case ForgeEntityTypeOrganization:
		return ForgeEntity{
			ID:         p.OrgID,
			EntityType: ForgeEntityTypeOrganization,
		}, nil
	case ForgeEntityTypeEnterprise:
		return ForgeEntity{
			ID:         p.EnterpriseID,
			EntityType: ForgeEntityTypeEnterprise,
		}, nil
	case ForgeEntityTypeInstance:
		return ForgeEntity{
			ID:         p.ForgeInstanceID,
			EntityType: ForgeEntityTypeInstance,
		}, nil
	}
	return ForgeEntity{}, fmt.Errorf("pool has no associated entity")
}

func (p Pool) GetID() string {
	return p.ID
}

func (p *Pool) RunnerTimeout() uint {
	if p.RunnerBootstrapTimeout == 0 {
		return appdefaults.DefaultRunnerBootstrapTimeout
	}
	return p.RunnerBootstrapTimeout
}

func (p *Pool) PoolType() ForgeEntityType {
	switch {
	case p.RepoID != "":
		return ForgeEntityTypeRepository
	case p.OrgID != "":
		return ForgeEntityTypeOrganization
	case p.EnterpriseID != "":
		return ForgeEntityTypeEnterprise
	case p.ForgeInstanceID != "":
		return ForgeEntityTypeInstance
	}
	return ""
}

func (p *Pool) HasRequiredLabels(set []string) bool {
	if len(set) > len(p.Tags) {
		return false
	}
	asMap := make(map[string]struct{}, len(p.Tags))
	for _, t := range p.Tags {
		asMap[strings.ToLower(t.Name)] = struct{}{}
	}

	for _, l := range set {
		if _, ok := asMap[strings.ToLower(l)]; !ok {
			return false
		}
	}
	return true
}

// used by swagger client generated code
// swagger:model Pools
type Pools []Pool

// swagger:model ScaleSet
type ScaleSet struct {
	RunnerPrefix

	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`

	ID            uint   `json:"id,omitempty"`
	ScaleSetID    int    `json:"scale_set_id,omitempty"`
	Name          string `json:"name,omitempty"`
	DisableUpdate bool   `json:"disable_update"`

	State         ScaleSetState `json:"state"`
	ExtendedState string        `json:"extended_state,omitempty"`

	ProviderName       string              `json:"provider_name,omitempty"`
	MaxRunners         uint                `json:"max_runners,omitempty"`
	MinIdleRunners     uint                `json:"min_idle_runners,omitempty"`
	Image              string              `json:"image,omitempty"`
	Flavor             string              `json:"flavor,omitempty"`
	OSType             commonParams.OSType `json:"os_type,omitempty"`
	OSArch             commonParams.OSArch `json:"os_arch,omitempty"`
	Enabled            bool                `json:"enabled,omitempty"`
	Instances          []Instance          `json:"instances,omitempty"`
	DesiredRunnerCount int                 `json:"desired_runner_count,omitempty"`
	EnableShell        bool                `json:"enable_shell"`

	// Generation holds the numeric generation of the scaleset. This number
	// will be incremented, every time certain settings of the scaleset, which
	// may influence how runners are created (flavor, specs, image) are changed.
	// When a runner is created, this generation will be copied to the runners as
	// well. That way if some settings diverge, we can target those runners
	// to be recreated.
	Generation uint64 `json:"generation"`

	Endpoint ForgeEndpoint `json:"endpoint,omitempty"`

	RunnerBootstrapTimeout uint `json:"runner_bootstrap_timeout,omitempty"`
	// ExtraSpecs is an opaque raw json that gets sent to the provider
	// as part of the bootstrap params for instances. It can contain
	// any kind of data needed by providers. The contents of this field means
	// nothing to garm itself. We don't act on the information in this field at
	// all. We only validate that it's a proper json.
	ExtraSpecs json.RawMessage `json:"extra_specs,omitempty"`
	// GithubRunnerGroup is the github runner group in which the runners will be added.
	// The runner group must be created by someone with access to the enterprise.
	GitHubRunnerGroup string `json:"github-runner-group,omitempty"`

	Tags           []Tag           `json:"tags,omitempty"`
	StatusMessages []StatusMessage `json:"status_messages"`

	RepoID   string `json:"repo_id,omitempty"`
	RepoName string `json:"repo_name,omitempty"`

	OrgID   string `json:"org_id,omitempty"`
	OrgName string `json:"org_name,omitempty"`

	EnterpriseID   string `json:"enterprise_id,omitempty"`
	EnterpriseName string `json:"enterprise_name,omitempty"`
	TemplateID     uint   `json:"template_id,omitempty"`
	TemplateName   string `json:"template_name,omitempty"`

	// ProxyID is the ID of the proxy definition that will be used by runners
	// spawned in this scale set. Runners will use the proxy settings to reach
	// back to GARM, the forge and any other resources they need during setup.
	ProxyID   uint   `json:"proxy_id,omitempty"`
	ProxyName string `json:"proxy_name,omitempty"`

	LastMessageID int64 `json:"-"`
}

// GitHubLabels returns the label list for GitHub scale set API calls.
// The scale set name is always included as the first "System" label,
// matching actions-runner-controller behavior. Additional tag names
// are appended with deduplication.
func (p ScaleSet) GitHubLabels() []Label {
	labels := []Label{{Name: p.Name, Type: "System"}}
	seen := map[string]bool{p.Name: true}
	for _, t := range p.Tags {
		if seen[t.Name] {
			continue
		}
		seen[t.Name] = true
		labels = append(labels, Label{Name: t.Name})
	}
	return labels
}

// HasRequiredLabels returns true when every label in set is satisfied by
// the labels the scale set registers with GitHub, the name plus tags. A
// job requesting such a label set will be routed to the scale set.
func (p ScaleSet) HasRequiredLabels(set []string) bool {
	if len(set) == 0 {
		return false
	}
	asMap := map[string]struct{}{strings.ToLower(p.Name): {}}
	for _, t := range p.Tags {
		asMap[strings.ToLower(t.Name)] = struct{}{}
	}

	for _, l := range set {
		if _, ok := asMap[strings.ToLower(l)]; !ok {
			return false
		}
	}
	return true
}

func (p ScaleSet) BelongsTo(entity ForgeEntity) bool {
	switch p.ScaleSetType() {
	case ForgeEntityTypeRepository:
		return p.RepoID == entity.ID
	case ForgeEntityTypeOrganization:
		return p.OrgID == entity.ID
	case ForgeEntityTypeEnterprise:
		return p.EnterpriseID == entity.ID
	}
	return false
}

func (p ScaleSet) GetID() uint {
	return p.ID
}

func (p ScaleSet) GetEntity() (ForgeEntity, error) {
	switch p.ScaleSetType() {
	case ForgeEntityTypeRepository:
		return ForgeEntity{
			ID:         p.RepoID,
			EntityType: ForgeEntityTypeRepository,
		}, nil
	case ForgeEntityTypeOrganization:
		return ForgeEntity{
			ID:         p.OrgID,
			EntityType: ForgeEntityTypeOrganization,
		}, nil
	case ForgeEntityTypeEnterprise:
		return ForgeEntity{
			ID:         p.EnterpriseID,
			EntityType: ForgeEntityTypeEnterprise,
		}, nil
	}
	return ForgeEntity{}, fmt.Errorf("scale set has no associated entity")
}

func (p *ScaleSet) ScaleSetType() ForgeEntityType {
	switch {
	case p.RepoID != "":
		return ForgeEntityTypeRepository
	case p.OrgID != "":
		return ForgeEntityTypeOrganization
	case p.EnterpriseID != "":
		return ForgeEntityTypeEnterprise
	}
	return ""
}

func (p *ScaleSet) RunnerTimeout() uint {
	if p.RunnerBootstrapTimeout == 0 {
		return appdefaults.DefaultRunnerBootstrapTimeout
	}
	return p.RunnerBootstrapTimeout
}

// used by swagger client generated code
// swagger:model ScaleSets
type ScaleSets []ScaleSet

// swagger:model Repository
type Repository struct {
	ID    string `json:"id,omitempty"`
	Owner string `json:"owner,omitempty"`
	Name  string `json:"name,omitempty"`
	Pools []Pool `json:"pool,omitempty"`
	// CredentialName is the name of the credentials associated with the enterprise.
	// This field is now deprecated. Use CredentialsID instead. This field will be
	// removed in v0.2.0.
	CredentialsName string `json:"credentials_name,omitempty"`

	CredentialsID uint             `json:"credentials_id,omitempty"`
	Credentials   ForgeCredentials `json:"credentials,omitempty"`
	AgentMode     bool             `json:"agent_mode"`

	PoolManagerStatus PoolManagerStatus `json:"pool_manager_status,omitempty"`
	PoolBalancerType  PoolBalancerType  `json:"pool_balancing_type,omitempty"`
	Endpoint          ForgeEndpoint     `json:"endpoint,omitempty"`
	CreatedAt         time.Time         `json:"created_at,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at,omitempty"`
	Events            []EntityEvent     `json:"events,omitempty"`
	// Do not serialize sensitive info.
	WebhookSecret string `json:"-"`
}

func (r Repository) GetCredentialsName() string {
	if r.CredentialsName != "" {
		return r.CredentialsName
	}
	return r.Credentials.Name
}

func (r Repository) CreationDateGetter() time.Time {
	return r.CreatedAt
}

func (r Repository) GetEntity() (ForgeEntity, error) {
	if r.ID == "" {
		return ForgeEntity{}, fmt.Errorf("repository has no ID")
	}
	return ForgeEntity{
		ID:                r.ID,
		EntityType:        ForgeEntityTypeRepository,
		Owner:             r.Owner,
		Name:              r.Name,
		PoolBalancerType:  r.PoolBalancerType,
		PoolManagerStatus: r.PoolManagerStatus,
		Credentials:       r.Credentials,
		WebhookSecret:     r.WebhookSecret,
		CreatedAt:         r.CreatedAt,
		UpdatedAt:         r.UpdatedAt,
		AgentMode:         r.AgentMode,
	}, nil
}

func (r Repository) GetName() string {
	return r.Name
}

func (r Repository) GetID() string {
	return r.ID
}

func (r Repository) GetBalancerType() PoolBalancerType {
	if r.PoolBalancerType == "" {
		return PoolBalancerTypeRoundRobin
	}
	return r.PoolBalancerType
}

func (r Repository) String() string {
	return fmt.Sprintf("%s/%s", r.Owner, r.Name)
}

// used by swagger client generated code
// swagger:model Repositories
type Repositories []Repository

// swagger:model Organization
type Organization struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Pools []Pool `json:"pool,omitempty"`
	// CredentialName is the name of the credentials associated with the enterprise.
	// This field is now deprecated. Use CredentialsID instead. This field will be
	// removed in v0.2.0.
	CredentialsName   string            `json:"credentials_name,omitempty"`
	Credentials       ForgeCredentials  `json:"credentials,omitempty"`
	CredentialsID     uint              `json:"credentials_id,omitempty"`
	PoolManagerStatus PoolManagerStatus `json:"pool_manager_status,omitempty"`
	PoolBalancerType  PoolBalancerType  `json:"pool_balancing_type,omitempty"`
	Endpoint          ForgeEndpoint     `json:"endpoint,omitempty"`
	CreatedAt         time.Time         `json:"created_at,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at,omitempty"`
	Events            []EntityEvent     `json:"events,omitempty"`
	AgentMode         bool              `json:"agent_mode"`
	// Do not serialize sensitive info.
	WebhookSecret string `json:"-"`
}

func (o Organization) GetCreatedAt() time.Time {
	return o.CreatedAt
}

func (o Organization) GetEntity() (ForgeEntity, error) {
	if o.ID == "" {
		return ForgeEntity{}, fmt.Errorf("organization has no ID")
	}
	return ForgeEntity{
		ID:                o.ID,
		EntityType:        ForgeEntityTypeOrganization,
		Owner:             o.Name,
		WebhookSecret:     o.WebhookSecret,
		PoolBalancerType:  o.PoolBalancerType,
		PoolManagerStatus: o.PoolManagerStatus,
		Credentials:       o.Credentials,
		CreatedAt:         o.CreatedAt,
		UpdatedAt:         o.UpdatedAt,
		AgentMode:         o.AgentMode,
	}, nil
}

func (o Organization) GetName() string {
	return o.Name
}

func (o Organization) GetID() string {
	return o.ID
}

func (o Organization) GetBalancerType() PoolBalancerType {
	if o.PoolBalancerType == "" {
		return PoolBalancerTypeRoundRobin
	}
	return o.PoolBalancerType
}

// used by swagger client generated code
// swagger:model Organizations
type Organizations []Organization

// swagger:model Enterprise
type Enterprise struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Pools []Pool `json:"pool,omitempty"`
	// CredentialName is the name of the credentials associated with the enterprise.
	// This field is now deprecated. Use CredentialsID instead. This field will be
	// removed in v0.2.0.
	CredentialsName   string            `json:"credentials_name,omitempty"`
	Credentials       ForgeCredentials  `json:"credentials,omitempty"`
	CredentialsID     uint              `json:"credentials_id,omitempty"`
	PoolManagerStatus PoolManagerStatus `json:"pool_manager_status,omitempty"`
	PoolBalancerType  PoolBalancerType  `json:"pool_balancing_type,omitempty"`
	Endpoint          ForgeEndpoint     `json:"endpoint,omitempty"`
	CreatedAt         time.Time         `json:"created_at,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at,omitempty"`
	Events            []EntityEvent     `json:"events,omitempty"`
	AgentMode         bool              `json:"agent_mode"`
	// Do not serialize sensitive info.
	WebhookSecret string `json:"-"`
}

func (e Enterprise) GetCreatedAt() time.Time {
	return e.CreatedAt
}

func (e Enterprise) GetEntity() (ForgeEntity, error) {
	if e.ID == "" {
		return ForgeEntity{}, fmt.Errorf("enterprise has no ID")
	}
	return ForgeEntity{
		ID:                e.ID,
		EntityType:        ForgeEntityTypeEnterprise,
		Owner:             e.Name,
		WebhookSecret:     e.WebhookSecret,
		PoolBalancerType:  e.PoolBalancerType,
		PoolManagerStatus: e.PoolManagerStatus,
		Credentials:       e.Credentials,
		CreatedAt:         e.CreatedAt,
		UpdatedAt:         e.UpdatedAt,
		AgentMode:         e.AgentMode,
	}, nil
}

func (e Enterprise) GetName() string {
	return e.Name
}

func (e Enterprise) GetID() string {
	return e.ID
}

func (e Enterprise) GetBalancerType() PoolBalancerType {
	if e.PoolBalancerType == "" {
		return PoolBalancerTypeRoundRobin
	}
	return e.PoolBalancerType
}

// used by swagger client generated code
// swagger:model Enterprises
type Enterprises []Enterprise

// swagger:model ForgeInstance
type ForgeInstance struct {
	ID    string `json:"id,omitempty"`
	Pools []Pool `json:"pool,omitempty"`
	// CredentialName is the name of the credentials associated with the forge instance.
	// This field is now deprecated. Use CredentialsID instead. This field will be
	// removed in v0.2.0.
	CredentialsName   string            `json:"credentials_name,omitempty"`
	Credentials       ForgeCredentials  `json:"credentials,omitempty"`
	CredentialsID     uint              `json:"credentials_id,omitempty"`
	PoolManagerStatus PoolManagerStatus `json:"pool_manager_status,omitempty"`
	PoolBalancerType  PoolBalancerType  `json:"pool_balancing_type,omitempty"`
	Endpoint          ForgeEndpoint     `json:"endpoint,omitempty"`
	CreatedAt         time.Time         `json:"created_at,omitempty"`
	UpdatedAt         time.Time         `json:"updated_at,omitempty"`
	Events            []EntityEvent     `json:"events,omitempty"`
	AgentMode         bool              `json:"agent_mode"`
	// Do not serialize sensitive info.
	WebhookSecret string `json:"-"`
}

func (f ForgeInstance) GetCreatedAt() time.Time {
	return f.CreatedAt
}

func (f ForgeInstance) GetEntity() (ForgeEntity, error) {
	if f.ID == "" {
		return ForgeEntity{}, fmt.Errorf("forge instance has no ID")
	}
	return ForgeEntity{
		ID:                f.ID,
		EntityType:        ForgeEntityTypeInstance,
		Owner:             f.Endpoint.Name,
		WebhookSecret:     f.WebhookSecret,
		PoolBalancerType:  f.PoolBalancerType,
		PoolManagerStatus: f.PoolManagerStatus,
		Credentials:       f.Credentials,
		CreatedAt:         f.CreatedAt,
		UpdatedAt:         f.UpdatedAt,
		AgentMode:         f.AgentMode,
	}, nil
}

func (f ForgeInstance) GetID() string {
	return f.ID
}

func (f ForgeInstance) GetBalancerType() PoolBalancerType {
	if f.PoolBalancerType == "" {
		return PoolBalancerTypeRoundRobin
	}
	return f.PoolBalancerType
}

// used by swagger client generated code
// swagger:model ForgeInstances
type ForgeInstances []ForgeInstance

// Users holds information about a particular user
// swagger:model User
type User struct {
	ID        string    `json:"id,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Email     string    `json:"email,omitempty"`
	Username  string    `json:"username,omitempty"`
	FullName  string    `json:"full_name,omitempty"`
	Enabled   bool      `json:"enabled,omitempty"`
	IsAdmin   bool      `json:"is_admin,omitempty"`
	// Do not serialize sensitive info.
	Password   string `json:"-"`
	Generation uint   `json:"-"`
}

// JWTResponse holds the JWT token returned as a result of a
// successful auth
// swagger:model JWTResponse
type JWTResponse struct {
	Token string `json:"token,omitempty"`
}

// swagger:model ControllerInfo
type ControllerInfo struct {
	// ControllerID is the unique ID of this controller. This ID gets generated
	// automatically on controller init.
	ControllerID uuid.UUID `json:"controller_id,omitempty"`
	// Hostname is the hostname of the machine that runs this controller. In the
	// future, this field will be migrated to a separate table that will keep track
	// of each the controller nodes that are part of a cluster. This will happen when
	// we implement controller scale-out capability.
	Hostname string `json:"hostname,omitempty"`
	// MetadataURL is the public metadata URL of the GARM instance. This URL is used
	// by instances to fetch information they need to set themselves up. The URL itself
	// may be made available to runners via a reverse proxy or a load balancer. That
	// means that the user is responsible for telling GARM what the public URL is, by
	// setting this field.
	MetadataURL string `json:"metadata_url,omitempty"`
	// CallbackURL is the URL where instances can send updates back to the controller.
	// This URL is used by instances to send status updates back to the controller. The
	// URL itself may be made available to instances via a reverse proxy or a load balancer.
	// That means that the user is responsible for telling GARM what the public URL is, by
	// setting this field.
	CallbackURL string `json:"callback_url,omitempty"`
	// WebhookURL is the base URL where the controller will receive webhooks from github.
	// When webhook management is used, this URL is used as a base to which the controller
	// UUID is appended and which will receive the webhooks.
	// The URL itself may be made available to instances via a reverse proxy or a load balancer.
	// That means that the user is responsible for telling GARM what the public URL is, by
	// setting this field.
	WebhookURL string `json:"webhook_url,omitempty"`
	// ControllerWebhookURL is the controller specific URL where webhooks will be received.
	// This field holds the WebhookURL defined above to which we append the ControllerID.
	// Functionally it is the same as WebhookURL, but it allows us to safely manage webhooks
	// from GARM without accidentally removing webhooks from other services or GARM controllers.
	ControllerWebhookURL string `json:"controller_webhook_url,omitempty"`
	// AgentURL is the URL where the GARM agent will connect. If set behind a reverse proxy, this
	// URL must be configured to allow websocket connections.
	AgentURL string `json:"agent_url,omitempty"`
	// GARMAgentReleasesURL is the URL from where GARM can fetch garm-agent binaries. This URL must
	// have an API response compatible with the github releases API.
	// The default value for this field is: https://api.github.com/repos/cloudbase/garm-agent/releases
	GARMAgentReleasesURL string `json:"garm_agent_releases_url"`
	// SyncGARMAgentTools enables or disables automatic sync of garm-agent tools.
	SyncGARMAgentTools bool `json:"enable_agent_tools_sync"`
	// GARMAgentVersion is the garm-agent version the controller uses. Empty or
	// "latest" tracks the newest stable release available at GARMAgentReleasesURL.
	// A specific semver version pins the release that gets cached and (when
	// SyncGARMAgentTools is enabled) downloaded, for operators who want to
	// stick with a known good agent version.
	GARMAgentVersion string `json:"garm_agent_version"`
	// AllowInsecureGARMAgent configures deployed garm-agents with
	// force_insecure enabled, permitting them to connect back to GARM over
	// plain http/ws when GARM itself does not use TLS. The agent token is
	// sent in plain text; meant for local development and testing only.
	AllowInsecureGARMAgent bool `json:"allow_insecure_garm_agent"`
	// MinimumJobAgeBackoff is the minimum time in seconds that a job must be in queued state
	// before GARM will attempt to allocate a runner for it. When set to a non zero value,
	// GARM will ignore the job until the job's age is greater than this value. When using
	// the min_idle_runners feature of a pool, this gives enough time for potential idle
	// runners to pick up the job before GARM attempts to allocate a new runner, thus avoiding
	// the need to potentially scale down runners later. When set to 0, pool managers also
	// react to queued webhooks immediately instead of on their next poll.
	MinimumJobAgeBackoff uint `json:"minimum_job_age_backoff,omitempty"`
	// Version is the version of the GARM controller.
	Version string `json:"version,omitempty"`
	// CACertBundle holds a certificate bundle meant to validate the certificate
	// used by GARM itself. This can be just the root certificate that can validate
	// the GARM TLS certificate, a chain or multiple root CAs.
	//
	// swagger:strfmt byte
	CACertBundle []byte `json:"ca_cert_bundle,omitempty"`
	// CachedGARMAgentReleaseFetchedAt is the timestamp when the release index was last fetched from GARMAgentReleasesURL
	CachedGARMAgentReleaseFetchedAt *time.Time `json:"cached_garm_agent_release_fetched_at,omitempty"`
	// CachedGARMAgentReleases stores the cached release index fetched from
	// GARMAgentReleasesURL (a marshaled util.AgentReleaseIndex: the source URL
	// plus the list of releases). This field is not serialized to JSON
	// (internal use only).
	CachedGARMAgentReleases []byte `json:"-"`
	// CachedGARMAgentTools stores the tools of the resolved release (the pinned
	// version, or the latest release when no pin is set), indexed by
	// "os_type/os_arch". This field is not serialized to JSON (internal use only).
	CachedGARMAgentTools map[string]GARMAgentTool `json:"-"`
}

func (c *ControllerInfo) JobBackoff() time.Duration {
	if c.MinimumJobAgeBackoff == 0 {
		return 0
	}

	return time.Duration(c.MinimumJobAgeBackoff) * time.Second
}

// GetCachedAgentTool returns the cached GARM agent tool for the specified OS type and architecture.
// Returns nil if no cache exists, if the cache is older than 24 hours, or if the tool is not found.
func (c *ControllerInfo) GetCachedAgentTool(osType, osArch string) *GARMAgentTool {
	// Check staleness (24 hour threshold)
	if c.CachedGARMAgentReleaseFetchedAt == nil {
		return nil
	}
	if time.Since(*c.CachedGARMAgentReleaseFetchedAt) > 24*time.Hour {
		return nil
	}

	// No parsed tools
	if c.CachedGARMAgentTools == nil {
		return nil
	}

	// Look up tool by "os_type/os_arch" key
	key := osType + "/" + osArch
	tool, ok := c.CachedGARMAgentTools[key]
	if !ok {
		return nil
	}

	return &tool
}

// swagger:model GithubRateLimit
// RunnerRegistration holds the credentials of a runner pre-registered on a
// forge. It is the response of the forge's runner creation API (POST
// /{level}/actions/runners on Forgejo) and carries everything a runner
// instance needs to configure itself without the deprecated register flow.
type RunnerRegistration struct {
	// ID is the runner ID assigned by the forge.
	ID int64 `json:"id"`
	// UUID uniquely identifies the runner on the forge.
	UUID string `json:"uuid"`
	// Token authenticates the runner to the forge. This is the runner token,
	// not the registration token.
	Token string `json:"token"`
	// Ephemeral reports whether the runner was registered as ephemeral.
	Ephemeral bool `json:"ephemeral"`
	// Name is the runner name this registration was created for.
	Name string `json:"name"`
}

type GithubRateLimit struct {
	Limit     int   `json:"limit,omitempty"`
	Used      int   `json:"used,omitempty"`
	Remaining int   `json:"remaining,omitempty"`
	Reset     int64 `json:"reset,omitempty"`
}

func (g GithubRateLimit) ResetIn() time.Duration {
	return time.Until(g.ResetAt())
}

func (g GithubRateLimit) ResetAt() time.Time {
	if g.Reset == 0 {
		return time.Time{}
	}
	return time.Unix(g.Reset, 0)
}

// swagger:model ForgeCredentials
type ForgeCredentials struct {
	ID            uint   `json:"id,omitempty"`
	Name          string `json:"name,omitempty"`
	Description   string `json:"description,omitempty"`
	APIBaseURL    string `json:"api_base_url,omitempty"`
	UploadBaseURL string `json:"upload_base_url,omitempty"`
	BaseURL       string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CABundle []byte        `json:"ca_bundle,omitempty"`
	AuthType ForgeAuthType `json:"auth-type,omitempty"`

	ForgeType EndpointType `json:"forge_type,omitempty"`

	// ReserveUsageEnabled toggles whether or not to allocate a certain
	// percentage of the available rate limit to critical operations such
	// as delete operations for runners that have finished their jobs.
	ReserveUsageEnabled bool `json:"reserve_usage_enabled,omitempty"`
	// ReserveUsagePercentage is the percentage of available rate limit reserved
	// for critical operations. Setting this value too high will negatively impact
	// normal operations, so it is capped at 50%. A value between 5% and 20%
	// should be safe on most setups. Adjust this based on your usage patterns.
	ReserveUsagePercentage int `json:"reserve_usage_percentage,omitempty"`

	Repositories  []Repository     `json:"repositories,omitempty"`
	Organizations []Organization   `json:"organizations,omitempty"`
	Enterprises   []Enterprise     `json:"enterprises,omitempty"`
	Endpoint      ForgeEndpoint    `json:"endpoint,omitempty"`
	CreatedAt     time.Time        `json:"created_at,omitempty"`
	UpdatedAt     time.Time        `json:"updated_at,omitempty"`
	RateLimit     *GithubRateLimit `json:"rate_limit,omitempty"`

	// Do not serialize sensitive info.
	CredentialsPayload []byte `json:"-"`
}

func (g ForgeCredentials) GetID() uint {
	return g.ID
}

// reserveThreshold returns the number of API calls held in reserve for
// critical operations (such as removing runners that finished their jobs).
// Zero when usage reservation is disabled or no rate limit was observed.
func (g ForgeCredentials) reserveThreshold() int {
	if !g.ReserveUsageEnabled || g.RateLimit == nil {
		return 0
	}
	return g.RateLimit.Limit * g.ReserveUsagePercentage / 100
}

// rateLimitReached reports whether the remaining quota has dropped to or
// below the given threshold, and when the quota resets. The reset time is
// returned whenever rate limit info was recorded, regardless of the verdict.
// It is the zero time only when no info is available (Gitea, GHES with rate
// limiting disabled, or no forge response observed yet). When no rate limits
// are available, the credentials are considered unlimited. A quota whose
// reset time has passed is treated as refreshed, even if we have not yet
// observed a fresh response confirming it, otherwise a controller that
// stopped making API calls due to the limit would never notice the reset.
func (g ForgeCredentials) rateLimitReached(threshold int) (bool, time.Time) {
	if g.RateLimit == nil || g.RateLimit.Limit == 0 {
		return false, time.Time{}
	}
	resetAt := g.RateLimit.ResetAt()
	if !time.Now().Before(resetAt) {
		return false, resetAt
	}
	return g.RateLimit.Remaining <= threshold, resetAt
}

// RateLimitReached reports whether these credentials should be considered
// rate limited for normal (non-critical) operations, and when the quota
// resets. When usage reservation is enabled, normal operations are
// considered limited once the remaining quota dips into the reserved
// percentage, keeping the reserve available for critical operations.
func (g ForgeCredentials) RateLimitReached() (bool, time.Time) {
	return g.rateLimitReached(g.reserveThreshold())
}

// CriticalRateLimitReached reports whether even critical operations (such
// as removing runners that finished their jobs) should back off, meaning
// the quota is fully exhausted, and when it resets.
func (g ForgeCredentials) CriticalRateLimitReached() (bool, time.Time) {
	return g.rateLimitReached(0)
}

// CACertPool returns the cert pool to validate this endpoint against. A nil
// pool means no bundle is set and the system trust store applies.
//
// The bundle widens the system trust store rather than replacing it. It
// exists so that a forge serving a certificate signed by an internal CA can
// be reached, not to pin the endpoint to that CA. Replacing the system roots
// would also break every other host GARM reaches for this endpoint, such as
// a public tools metadata URL.
func (g ForgeCredentials) CACertPool() (*x509.CertPool, error) {
	if g.CABundle == nil {
		return nil, nil
	}
	roots, err := x509.SystemCertPool()
	if err != nil {
		return nil, fmt.Errorf("failed to load system cert pool: %w", err)
	}
	if roots == nil {
		// Not expected on any supported platform, but appending to a nil
		// pool would panic.
		roots = x509.NewCertPool()
	}
	if ok := roots.AppendCertsFromPEM(g.CABundle); !ok {
		return nil, fmt.Errorf("failed to parse CA cert")
	}
	return roots, nil
}

// GetBaseTransport returns the HTTP transport for talking to the forge
// these credentials belong to. It trusts the credentials CA bundle and
// runs HTTP/2 health checks. Requests multiplex over a small number of
// HTTP/2 connections. When one dies silently (no FIN or RST reaches us),
// requests on it hang until the kernel gives up retransmitting, which
// takes around 15 minutes. The health checks send a PING frame on any
// connection that received no frames for SendPingTimeout and close the
// connection when the answer does not arrive within PingTimeout, failing
// in-flight requests fast. A healthy peer answers PINGs even while it
// holds a long poll open, so idle but live connections are unaffected.
//
// The transport carries no authentication. Callers that set their own
// Authorization headers (like the scale set client) must use this and not
// the client returned by GetHTTPClient, whose auth wrapper overwrites the
// Authorization header on every request.
func (g ForgeCredentials) GetBaseTransport() (*http.Transport, error) {
	roots, err := g.CACertPool()
	if err != nil {
		return nil, fmt.Errorf("getting CA cert pool: %w", err)
	}

	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	return &http.Transport{
		Proxy:       http.ProxyFromEnvironment,
		DialContext: dialer.DialContext,
		TLSClientConfig: &tls.Config{
			RootCAs:    roots,
			MinVersion: tls.VersionTLS12,
		},
		ForceAttemptHTTP2: true,
		HTTP2: &http.HTTP2Config{
			SendPingTimeout: 30 * time.Second,
			PingTimeout:     15 * time.Second,
		},
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}, nil
}

// urlOrigin returns the scheme and host of rawURL, lowercased and with a
// default port dropped so that "https://example.com" and
// "https://example.com:443" compare equal. It returns the empty string when
// the URL has no usable origin.
func urlOrigin(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" {
		return ""
	}

	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	port := parsed.Port()
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	}
	return scheme + "://" + host
}

// ServesURL reports whether rawURL is served by the forge these credentials
// authenticate against. The scheme and host must match one of the forge
// URLs, so a plain HTTP look-alike of an HTTPS forge is not a match.
func (g ForgeCredentials) ServesURL(rawURL string) bool {
	origin := urlOrigin(rawURL)
	if origin == "" {
		return false
	}

	for _, base := range []string{g.APIBaseURL, g.UploadBaseURL, g.BaseURL} {
		if forgeOrigin := urlOrigin(base); forgeOrigin != "" && forgeOrigin == origin {
			return true
		}
	}
	return false
}

// HTTPClientForURL returns the client to use when fetching rawURL on behalf
// of these credentials.
//
// A URL the forge itself serves gets the authenticated client, so the call
// counts against the quota of the token instead of the much smaller
// anonymous rate limit. Anything else gets an unauthenticated client, since
// an operator supplied URL need not belong to the forge and the forge token
// must not be sent to a third party. Either way the endpoint CA bundle is
// trusted on top of the system trust store.
func (g ForgeCredentials) HTTPClientForURL(ctx context.Context, rawURL string) (*http.Client, error) {
	if g.ServesURL(rawURL) {
		cli, err := g.GetHTTPClient(ctx)
		if err != nil {
			return nil, fmt.Errorf("getting authenticated client: %w", err)
		}
		return cli, nil
	}

	transport, err := g.GetBaseTransport()
	if err != nil {
		return nil, fmt.Errorf("getting base transport: %w", err)
	}
	return &http.Client{Transport: transport}, nil
}

func (g ForgeCredentials) GetHTTPClient(ctx context.Context) (*http.Client, error) {
	httpTransport, err := g.GetBaseTransport()
	if err != nil {
		return nil, fmt.Errorf("getting base transport: %w", err)
	}

	var tc *http.Client
	switch g.AuthType {
	case ForgeAuthTypeApp:
		var app GithubApp
		if err := json.Unmarshal(g.CredentialsPayload, &app); err != nil {
			return nil, fmt.Errorf("failed to unmarshal github app credentials: %w", err)
		}
		if app.AppID == 0 || app.InstallationID == 0 || len(app.PrivateKeyBytes) == 0 {
			return nil, fmt.Errorf("github app credentials are missing required fields")
		}
		itr, err := ghinstallation.New(httpTransport, app.AppID, app.InstallationID, app.PrivateKeyBytes)
		if err != nil {
			return nil, fmt.Errorf("failed to create github app installation transport: %w", err)
		}
		itr.BaseURL = g.APIBaseURL

		tc = &http.Client{Transport: itr}
	default:
		var pat GithubPAT
		if err := json.Unmarshal(g.CredentialsPayload, &pat); err != nil {
			return nil, fmt.Errorf("failed to unmarshal github app credentials: %w", err)
		}
		httpClient := &http.Client{Transport: httpTransport}
		ctx = context.WithValue(ctx, oauth2.HTTPClient, httpClient)

		if pat.OAuth2Token == "" {
			return nil, fmt.Errorf("github credentials are missing the OAuth2 token")
		}

		ts := oauth2.StaticTokenSource(
			&oauth2.Token{AccessToken: pat.OAuth2Token},
		)
		tc = oauth2.NewClient(ctx, ts)
	}

	return tc, nil
}

func (g ForgeCredentials) RootCertificateBundle() (CertificateBundle, error) {
	if len(g.CABundle) == 0 {
		return CertificateBundle{}, nil
	}

	ret, err := garmX509.RawCABundleToMap(g.CABundle)
	if err != nil {
		return CertificateBundle{}, fmt.Errorf("failed to decode bundle: %w", err)
	}

	return CertificateBundle{
		RootCertificates: ret,
	}, nil
}

// used by swagger client generated code
// swagger:model Credentials
type Credentials []ForgeCredentials

// swagger:model Provider
type Provider struct {
	Name         string       `json:"name,omitempty"`
	ProviderType ProviderType `json:"type,omitempty"`
	Description  string       `json:"description,omitempty"`
}

// used by swagger client generated code
// swagger:model Providers
type Providers []Provider

// swagger:model PoolManagerStatus
type PoolManagerStatus struct {
	IsRunning     bool   `json:"running,omitempty"`
	FailureReason string `json:"failure_reason,omitempty"`
}

type RunnerInfo struct {
	Name   string   `json:"name,omitempty"`
	Labels []string `json:"labels,omitempty"`
}

type RunnerPrefix struct {
	Prefix string `json:"runner_prefix,omitempty"`
}

func (p RunnerPrefix) GetRunnerPrefix() string {
	if p.Prefix == "" {
		return DefaultRunnerPrefix
	}
	return p.Prefix
}

// swagger:model Job
type Job struct {
	// ID is the ID of the job.
	ID int64 `json:"id,omitempty"`

	WorkflowJobID int64 `json:"workflow_job_id,omitempty"`
	// RunID is the ID of the workflow run. A run may have multiple jobs.
	RunID int64 `json:"run_id,omitempty"`
	// Action is the specific activity that triggered the event.
	Action string `json:"action,omitempty"`
	// Conclusion is the outcome of the job.
	// Possible values: "success", "failure", "neutral", "cancelled", "skipped",
	// "timed_out", "action_required"
	Conclusion string `json:"conclusion,omitempty"`
	// Status is the phase of the lifecycle that the job is currently in.
	// "queued", "in_progress" and "completed".
	Status string `json:"status,omitempty"`
	// Name is the name if the job that was triggered.
	Name string `json:"name,omitempty"`

	StartedAt   time.Time `json:"started_at,omitempty"`
	CompletedAt time.Time `json:"completed_at,omitempty"`

	GithubRunnerID  int64  `json:"runner_id,omitempty"`
	RunnerName      string `json:"runner_name,omitempty"`
	RunnerGroupID   int64  `json:"runner_group_id,omitempty"`
	RunnerGroupName string `json:"runner_group_name,omitempty"`

	// repository in which the job was triggered.
	RepositoryName  string `json:"repository_name,omitempty"`
	RepositoryOwner string `json:"repository_owner,omitempty"`
	WorkflowRunURL  string `json:"workflow_run_url,omitempty"`

	Labels []string `json:"labels,omitempty"`

	// The entity that received the hook.
	//
	// Webhooks may be configured on the repo, the org and/or the enterprise.
	// If we only configure a repo to use garm, we'll only ever receive a
	// webhook from the repo. But if we configure the parent org of the repo and
	// the parent enterprise of the org to use garm, a webhook will be sent for each
	// entity type, in response to one workflow event. Thus, we will get 3 webhooks
	// with the same run_id and job id. Record all involved entities in the same job
	// if we have them configured in garm.
	RepoID          *uuid.UUID `json:"repo_id,omitempty"`
	OrgID           *uuid.UUID `json:"org_id,omitempty"`
	EnterpriseID    *uuid.UUID `json:"enterprise_id,omitempty"`
	ForgeInstanceID *uuid.UUID `json:"forge_instance_id,omitempty"`

	// PoolID is set when one of the pool's runners picks up the job.
	PoolID *uuid.UUID `json:"pool_id,omitempty"`

	LockedBy uuid.UUID `json:"locked_by,omitempty"`

	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// ScaleSetJob is the informational record of a job GitHub routed to a
// scale set. GitHub schedules these server side, so GARM never acts on
// them. They exist so users can list the jobs a scale set handled and
// see which runner serviced them.
// swagger:model ScaleSetJob
type ScaleSetJob struct {
	ID uint `json:"id,omitempty"`

	// ScaleSetJobID is the job ID assigned by the GitHub actions service.
	ScaleSetJobID string `json:"scaleset_job_id,omitempty"`
	// ScaleSetID is GARM's ID of the scale set that handled the job. It
	// is zero for records migrated from older GARM versions, which never
	// recorded the owning scale set.
	ScaleSetID uint `json:"scaleset_id,omitempty"`

	WorkflowRunID   int64    `json:"workflow_run_id,omitempty"`
	RunnerRequestID int64    `json:"runner_request_id,omitempty"`
	JobWorkflowRef  string   `json:"job_workflow_ref,omitempty"`
	Name            string   `json:"name,omitempty"`
	Status          string   `json:"status,omitempty"`
	Result          string   `json:"result,omitempty"`
	EventName       string   `json:"event_name,omitempty"`
	RequestLabels   []string `json:"request_labels,omitempty"`
	RepositoryName  string   `json:"repository_name,omitempty"`
	RepositoryOwner string   `json:"repository_owner,omitempty"`
	RunnerGroupName string   `json:"runner_group_name,omitempty"`
	RunnerID        int64    `json:"runner_id,omitempty"`
	RunnerName      string   `json:"runner_name,omitempty"`
	WorkflowRunURL  string   `json:"workflow_run_url,omitempty"`

	// Timestamps reported by GitHub for the job's routing funnel.
	QueueTime          time.Time `json:"queue_time,omitempty"`
	ScaleSetAssignTime time.Time `json:"scaleset_assign_time,omitempty"`
	RunnerAssignTime   time.Time `json:"runner_assign_time,omitempty"`
	FinishTime         time.Time `json:"finish_time,omitempty"`

	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

func (j Job) BelongsTo(entity ForgeEntity) bool {
	switch entity.EntityType {
	case ForgeEntityTypeRepository:
		if j.RepoID != nil {
			return entity.ID == j.RepoID.String()
		}
	case ForgeEntityTypeEnterprise:
		if j.EnterpriseID != nil {
			return entity.ID == j.EnterpriseID.String()
		}
	case ForgeEntityTypeOrganization:
		if j.OrgID != nil {
			return entity.ID == j.OrgID.String()
		}
	case ForgeEntityTypeInstance:
		if j.ForgeInstanceID != nil {
			return entity.ID == j.ForgeInstanceID.String()
		}
	default:
		return false
	}
	return false
}

// swagger:model Jobs
// used by swagger client generated code
type Jobs []Job

// swagger:model ScaleSetJobs
// used by swagger client generated code
type ScaleSetJobs []ScaleSetJob

// swagger:model JobsPaginatedResponse
type JobsPaginatedResponse = PaginatedResponse[Job]

// swagger:model ScaleSetJobsPaginatedResponse
type ScaleSetJobsPaginatedResponse = PaginatedResponse[ScaleSetJob]

// ListJobsFilter narrows down and paginates job listings. The zero value
// lists the first page of jobs that are not yet completed.
type ListJobsFilter struct {
	Page     uint64
	PageSize uint64
	// IncludeCompleted also lists jobs that already finished. Without it
	// only queued and in progress jobs are returned.
	IncludeCompleted bool
	// Since and Until bound the listing to jobs recorded inside the given
	// window. A zero value leaves that end of the window open.
	Since time.Time
	Until time.Time
}

// swagger:model InstallWebhookParams
type InstallWebhookParams struct {
	WebhookEndpointType WebhookEndpointType `json:"webhook_endpoint_type,omitempty"`
	InsecureSSL         bool                `json:"insecure_ssl,omitempty"`
}

// swagger:model HookInfo
type HookInfo struct {
	ID          int64    `json:"id,omitempty"`
	URL         string   `json:"url,omitempty"`
	Events      []string `json:"events,omitempty"`
	Active      bool     `json:"active,omitempty"`
	InsecureSSL bool     `json:"insecure_ssl,omitempty"`
}

type CertificateBundle struct {
	RootCertificates map[string][]byte `json:"root_certificates,omitempty"`
}

type UpdateSystemInfoParams struct {
	OSName    string `json:"os_name,omitempty"`
	OSVersion string `json:"os_version,omitempty"`
	AgentID   *int64 `json:"agent_id,omitempty"`
}

// swagger:model ForgeEntity
type ForgeEntity struct {
	ID                string            `json:"id,omitempty"`
	Forge             ForgeEndpoint     `json:"forge"`
	Owner             string            `json:"owner,omitempty"`
	Name              string            `json:"name,omitempty"`
	EntityType        ForgeEntityType   `json:"entity_type,omitempty"`
	Credentials       ForgeCredentials  `json:"credentials"`
	PoolBalancerType  PoolBalancerType  `json:"pool_balancing_type"`
	PoolManagerStatus PoolManagerStatus `json:"pool_manager_status"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
	AgentMode         bool              `json:"agent_mode"`

	WebhookSecret string `json:"-"`
}

func (g ForgeEntity) GetCreatedAt() time.Time {
	return g.CreatedAt
}

func (g ForgeEntity) GetForgeType() (EndpointType, error) {
	if g.Credentials.ForgeType == "" {
		return "", fmt.Errorf("credentials forge type is empty")
	}
	return g.Credentials.ForgeType, nil
}

func (g ForgeEntity) ForgeURL() string {
	baseURL := strings.TrimRight(g.Credentials.BaseURL, "/")

	switch g.Credentials.ForgeType {
	case ForgejoEndpointType:
		return g.Credentials.Endpoint.BaseURL
	case GiteaEndpointType:
		return g.Credentials.Endpoint.APIBaseURL
	default:
		switch g.EntityType {
		case ForgeEntityTypeRepository:
			return fmt.Sprintf("%s/%s/%s", baseURL, g.Owner, g.Name)
		case ForgeEntityTypeOrganization:
			return fmt.Sprintf("%s/%s", baseURL, g.Owner)
		case ForgeEntityTypeEnterprise:
			return fmt.Sprintf("%s/enterprises/%s", baseURL, g.Owner)
		}
	}
	return ""
}

func (g ForgeEntity) GetPoolBalancerType() PoolBalancerType {
	if g.PoolBalancerType == "" {
		return PoolBalancerTypeRoundRobin
	}
	return g.PoolBalancerType
}

func (g ForgeEntity) LabelScope() string {
	switch g.EntityType {
	case ForgeEntityTypeRepository:
		return MetricsLabelRepositoryScope
	case ForgeEntityTypeOrganization:
		return MetricsLabelOrganizationScope
	case ForgeEntityTypeEnterprise:
		return MetricsLabelEnterpriseScope
	case ForgeEntityTypeInstance:
		return MetricsLabelInstanceScope
	}
	return ""
}

func (g ForgeEntity) String() string {
	switch g.EntityType {
	case ForgeEntityTypeRepository:
		return fmt.Sprintf("%s/%s", g.Owner, g.Name)
	case ForgeEntityTypeOrganization, ForgeEntityTypeEnterprise:
		return g.Owner
	case ForgeEntityTypeInstance:
		return g.Credentials.Endpoint.Name
	}
	return ""
}

func (g ForgeEntity) GetIDAsUUID() (uuid.UUID, error) {
	if g.ID == "" {
		return uuid.Nil, nil
	}
	id, err := uuid.Parse(g.ID)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to parse entity ID: %w", err)
	}
	return id, nil
}

// used by swagger client generated code
// swagger:model ForgeEndpoints
type ForgeEndpoints []ForgeEndpoint

// swagger:model ForgeEndpoint
type ForgeEndpoint struct {
	Name          string `json:"name,omitempty"`
	Description   string `json:"description,omitempty"`
	APIBaseURL    string `json:"api_base_url,omitempty"`
	UploadBaseURL string `json:"upload_base_url,omitempty"`
	BaseURL       string `json:"base_url,omitempty"`
	// swagger:strfmt byte
	CACertBundle             []byte    `json:"ca_cert_bundle,omitempty"`
	CreatedAt                time.Time `json:"created_at,omitempty"`
	UpdatedAt                time.Time `json:"updated_at,omitempty"`
	ToolsMetadataURL         string    `json:"tools_metadata_url,omitempty"`
	UseInternalToolsMetadata *bool     `json:"use_internal_tools_metadata,omitempty"`

	EndpointType EndpointType `json:"endpoint_type,omitempty"`
}

type RepositoryFilter struct {
	Owner    string
	Name     string
	Endpoint string
}

type OrganizationFilter struct {
	Name     string
	Endpoint string
}

type EnterpriseFilter struct {
	Name     string
	Endpoint string
}

type ForgeInstanceFilter struct {
	Endpoint string
}

// swagger:model Template
type Template struct {
	ID        uint      `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Name        string              `json:"name"`
	Description string              `json:"description"`
	OSType      commonParams.OSType `json:"os_type"`
	ForgeType   EndpointType        `json:"forge_type,omitempty"`
	// swagger:strfmt byte
	Data  []byte `json:"data"`
	Owner string `json:"owner_id,omitempty"`
}

// used by swagger client generated code
// swagger:model Templates
type Templates []Template

// swagger:model Proxy
type Proxy struct {
	ID        uint      `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Name        string `json:"name"`
	Description string `json:"description,omitempty"`

	// HTTPProxy is the proxy URL used for plain HTTP requests.
	HTTPProxy string `json:"http_proxy,omitempty"`
	// HTTPSProxy is the proxy URL used for HTTPS requests.
	HTTPSProxy string `json:"https_proxy,omitempty"`
	// NoProxy is a comma separated list of hosts, domains or CIDRs for
	// which the proxy should be bypassed.
	NoProxy string `json:"no_proxy,omitempty"`

	// Username is the username used to authenticate to the proxy. If set,
	// it will be composed into the final proxy URLs handed to runners.
	Username string `json:"username,omitempty"`
	// Password is the password used to authenticate to the proxy. This
	// field is never serialized. Secrets are not echoed back via the API.
	Password string `json:"-"`
}

func (p Proxy) GetID() uint {
	return p.ID
}

// HasCredentials returns true if the proxy definition has credentials set.
func (p Proxy) HasCredentials() bool {
	return p.Username != ""
}

// composeProxyURL embeds the proxy credentials (if any) into the given proxy
// URL. The URL is assumed to have been validated at create/update time.
func (p Proxy) composeProxyURL(proxyURL string) string {
	if proxyURL == "" || !p.HasCredentials() {
		return proxyURL
	}
	parsed, err := url.Parse(proxyURL)
	if err != nil {
		return proxyURL
	}
	if p.Password != "" {
		parsed.User = url.UserPassword(p.Username, p.Password)
	} else {
		parsed.User = url.User(p.Username)
	}
	return parsed.String()
}

// ProxyConfig composes the final proxy configuration that gets handed to
// providers as part of the bootstrap params. Credentials, if set, are
// embedded into the proxy URLs.
func (p Proxy) ProxyConfig() commonParams.ProxyConfig {
	return commonParams.ProxyConfig{
		HTTPProxy:  p.composeProxyURL(p.HTTPProxy),
		HTTPSProxy: p.composeProxyURL(p.HTTPSProxy),
		NoProxy:    p.NoProxy,
	}
}

// used by swagger client generated code
// swagger:model Proxies
type Proxies []Proxy

// swagger:model FileObject
type FileObject struct {
	ID          uint      `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Size        int64     `json:"size"`
	Tags        []string  `json:"tags"`
	SHA256      string    `json:"sha256,omitempty"`
	FileType    string    `json:"file_type"`
}

type PaginatedResponse[T any] struct {
	TotalCount   uint64  `json:"total_count"`
	Pages        uint64  `json:"pages"`
	CurrentPage  uint64  `json:"current_page"`
	NextPage     *uint64 `json:"next_page,omitempty"`
	PreviousPage *uint64 `json:"previous_page,omitempty"`
	Results      []T     `json:"results"`
}

// swagger:model FileObjectPaginatedResponse
type FileObjectPaginatedResponse = PaginatedResponse[FileObject]

const (
	// ToolSourceLocal indicates the tool is stored in the internal object store.
	ToolSourceLocal = "local"
	// ToolSourceUpstream indicates the tool is only available from the upstream
	// cached release and has not been downloaded locally.
	ToolSourceUpstream = "upstream"
)

// swagger:model GARMAgentTool
type GARMAgentTool struct {
	ID          uint                `json:"id"`
	Name        string              `json:"name"`
	Size        int64               `json:"size"`
	SHA256SUM   string              `json:"sha256sum"`
	Description string              `json:"description"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
	FileType    string              `json:"file_type"`
	Version     string              `json:"version"`
	OSType      commonParams.OSType `json:"os_type"`
	OSArch      commonParams.OSArch `json:"os_arch"`
	DownloadURL string              `json:"download_url"`
	// Origin defines where the GARM agent tool originated from.
	// When manually uploaded, this field is set to "manual". When synced
	// from a release URL, this will hold the release URL where the tools
	// originated from.
	Origin string `json:"origin"`
	// Source indicates where this tool is currently stored.
	// "local" means the tool is stored in the internal object store.
	// "upstream" means the tool is only available from the upstream
	// cached release and has not been downloaded locally.
	Source string `json:"source"`
}

// Platform returns the "os_type/os_arch" key this tool is indexed under.
func (g GARMAgentTool) Platform() string {
	return string(g.OSType) + "/" + string(g.OSArch)
}

// swagger:model GARMAgentToolsPaginatedResponse
type GARMAgentToolsPaginatedResponse = PaginatedResponse[GARMAgentTool]

// GARMAgentRelease describes one garm-agent release available at the
// controller's releases URL, as recorded in the cached release index.
//
// swagger:model GARMAgentRelease
type GARMAgentRelease struct {
	// Version is the release tag.
	Version string `json:"version"`
	// Prerelease indicates the release is marked as a pre-release upstream.
	Prerelease bool `json:"prerelease"`
	// OSArchs lists the "os_type/os_arch" combinations the release ships
	// agent binaries for.
	OSArchs []string `json:"os_archs,omitempty"`
	// Pinned indicates this is the version the controller is pinned to.
	Pinned bool `json:"pinned"`
	// Latest indicates this is the release "latest" currently resolves to.
	Latest bool `json:"latest"`
	// ReleaseNotes holds the release description as published upstream
	// (typically markdown), so operators can see what changed in a release
	// before pinning to it.
	ReleaseNotes string `json:"release_notes,omitempty"`
	// Assets lists the downloadable binaries the release ships. Checksum
	// files are omitted; the digest of each asset is included instead.
	Assets []GARMAgentReleaseAsset `json:"assets,omitempty"`
}

// GARMAgentReleaseAsset describes one downloadable binary of a garm-agent
// release.
//
// swagger:model GARMAgentReleaseAsset
type GARMAgentReleaseAsset struct {
	// Name is the file name of the asset.
	Name string `json:"name"`
	// Size is the size of the asset in bytes.
	Size uint `json:"size"`
	// Digest is the checksum of the asset as declared upstream (typically
	// "sha256:<hex>").
	Digest string `json:"digest,omitempty"`
	// DownloadURL is the upstream URL the asset can be downloaded from.
	DownloadURL string `json:"download_url"`
}

// swagger:model GARMAgentReleases
type GARMAgentReleases []GARMAgentRelease

// swagger:model MetadataServiceAccessDetails
type MetadataServiceAccessDetails struct {
	CallbackURL string `json:"callback_url"`
	MetadataURL string `json:"metadata_url"`
	AgentURL    string `json:"agent_url"`
}

// swagger:model InstanceMetadata
type InstanceMetadata struct {
	MetadataAccess MetadataServiceAccessDetails `json:"metadata_access"`
	ForgeType      EndpointType                 `json:"forge_type"`
	// RunnerRegistrationURL is the URL the runner needs to configure itself
	// against. This can be a repository, organization, enterprise (github)
	// or system (gitea)
	RunnerRegistrationURL string            `json:"runner_registration_url"`
	RunnerName            string            `json:"runner_name"`
	RunnerLabels          []string          `json:"runner_labels,omitempty"`
	CABundle              map[string][]byte `json:"ca_bundles,omitempty"`
	// ExtraSpecs represents the extra specs set on the pool or scale set. No secrets should
	// be set in extra specs.
	// Also, the instance metadata should never be saved to disk, and the metadata URL is only
	// accessible during setup of the runner. The API returns unauthorized once the runner
	// transitions to failed/idle.
	ExtraSpecs map[string]any `json:"extra_specs,omitempty"`
	// Agent mode indicates whether or not we need to install the GARM agent on the runner.
	AgentMode bool `json:"agent_mode"`
	// AgentTools represents the garm agent download details.
	AgentTools        *GARMAgentTool                         `json:"agent_tools,omitempty"`
	AgentToken        string                                 `json:"agent_token,omitempty"`
	AgentShellEnabled bool                                   `json:"agent_shell_enabled,omitempty"`
	JITEnabled        bool                                   `json:"jit_enabled"`
	RunnerTools       commonParams.RunnerApplicationDownload `json:"runner_tools"`
}

// swagger:model AgentCapabilities
type AgentCapabilities struct {
	Shell bool `json:"has_shell"`
}
