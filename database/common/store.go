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

package common

import (
	"context"
	"io"
	"time"

	commonParams "github.com/cloudbase/garm-provider-common/params"
	"github.com/cloudbase/garm/params"
)

type GithubEndpointStore interface {
	CreateGithubEndpoint(ctx context.Context, param params.CreateGithubEndpointParams) (params.ForgeEndpoint, error)
	GetGithubEndpoint(ctx context.Context, name string) (params.ForgeEndpoint, error)
	ListGithubEndpoints(ctx context.Context) ([]params.ForgeEndpoint, error)
	UpdateGithubEndpoint(ctx context.Context, name string, param params.UpdateGithubEndpointParams) (params.ForgeEndpoint, error)
	DeleteGithubEndpoint(ctx context.Context, name string) error
}

type GithubCredentialsStore interface {
	CreateGithubCredentials(ctx context.Context, param params.CreateGithubCredentialsParams) (params.ForgeCredentials, error)
	GetGithubCredentials(ctx context.Context, id uint, detailed bool) (params.ForgeCredentials, error)
	GetGithubCredentialsByName(ctx context.Context, name string, detailed bool) (params.ForgeCredentials, error)
	ListGithubCredentials(ctx context.Context) ([]params.ForgeCredentials, error)
	UpdateGithubCredentials(ctx context.Context, id uint, param params.UpdateGithubCredentialsParams) (params.ForgeCredentials, error)
	DeleteGithubCredentials(ctx context.Context, id uint) error
}

type RepoStore interface {
	CreateRepository(ctx context.Context, owner, name string, credentials params.ForgeCredentials, webhookSecret string, poolBalancerType params.PoolBalancerType, agentMode bool) (param params.Repository, err error)
	GetRepository(ctx context.Context, owner, name, endpointName string) (params.Repository, error)
	GetRepositoryByID(ctx context.Context, repoID string) (params.Repository, error)
	ListRepositories(ctx context.Context, filter params.RepositoryFilter) ([]params.Repository, error)
	DeleteRepository(ctx context.Context, repoID string) error
	UpdateRepository(ctx context.Context, repoID string, param params.UpdateEntityParams) (params.Repository, error)
}

type OrgStore interface {
	CreateOrganization(ctx context.Context, name string, credentials params.ForgeCredentials, webhookSecret string, poolBalancerType params.PoolBalancerType, agentMode bool) (org params.Organization, err error)
	GetOrganization(ctx context.Context, name, endpointName string) (params.Organization, error)
	GetOrganizationByID(ctx context.Context, orgID string) (params.Organization, error)
	ListOrganizations(ctx context.Context, filter params.OrganizationFilter) ([]params.Organization, error)
	DeleteOrganization(ctx context.Context, orgID string) error
	UpdateOrganization(ctx context.Context, orgID string, param params.UpdateEntityParams) (params.Organization, error)
}

type EnterpriseStore interface {
	CreateEnterprise(ctx context.Context, name string, credentialsName params.ForgeCredentials, webhookSecret string, poolBalancerType params.PoolBalancerType, agentMode bool) (params.Enterprise, error)
	GetEnterprise(ctx context.Context, name, endpointName string) (params.Enterprise, error)
	GetEnterpriseByID(ctx context.Context, enterpriseID string) (params.Enterprise, error)
	ListEnterprises(ctx context.Context, filter params.EnterpriseFilter) ([]params.Enterprise, error)
	DeleteEnterprise(ctx context.Context, enterpriseID string) error
	UpdateEnterprise(ctx context.Context, enterpriseID string, param params.UpdateEntityParams) (params.Enterprise, error)
}

type ForgeInstanceStore interface {
	CreateForgeInstance(ctx context.Context, endpointName string, credentials params.ForgeCredentials, webhookSecret string, poolBalancerType params.PoolBalancerType, agentMode bool) (params.ForgeInstance, error)
	GetForgeInstance(ctx context.Context, endpointName string) (params.ForgeInstance, error)
	GetForgeInstanceByID(ctx context.Context, forgeInstanceID string) (params.ForgeInstance, error)
	ListForgeInstances(ctx context.Context, filter params.ForgeInstanceFilter) ([]params.ForgeInstance, error)
	DeleteForgeInstance(ctx context.Context, forgeInstanceID string) error
	UpdateForgeInstance(ctx context.Context, forgeInstanceID string, param params.UpdateEntityParams) (params.ForgeInstance, error)
}

type PoolStore interface {
	// Probably a bad idea without some king of filter or at least pagination
	// nolint:golangci-lint,godox
	// TODO: add filter/pagination
	ListAllPools(ctx context.Context) ([]params.Pool, error)
	GetPoolByID(ctx context.Context, poolID string) (params.Pool, error)
	DeletePoolByID(ctx context.Context, poolID string) error

	ListPoolInstances(ctx context.Context, poolID string, oudatedOnly bool) ([]params.Instance, error)

	PoolInstanceCount(ctx context.Context, poolID string) (int64, error)
	FindPoolsMatchingAllTags(ctx context.Context, entityType params.ForgeEntityType, entityID string, tags []string) ([]params.Pool, error)
}

type UserStore interface {
	GetUser(ctx context.Context, user string) (params.User, error)
	GetUserByID(ctx context.Context, userID string) (params.User, error)
	GetAdminUser(ctx context.Context) (params.User, error)

	CreateUser(ctx context.Context, user params.NewUserParams) (params.User, error)
	UpdateUser(ctx context.Context, user string, param params.UpdateUserParams) (params.User, error)
	HasAdminUser(ctx context.Context) bool
}

type InstanceStore interface {
	CreateInstance(ctx context.Context, poolID string, param params.CreateInstanceParams) (params.Instance, error)
	DeleteInstance(ctx context.Context, poolID string, instanceNameOrID string) error
	DeleteInstanceByName(ctx context.Context, instanceName string) error
	UpdateInstance(ctx context.Context, instanceNameOrID string, param params.UpdateInstanceParams) (params.Instance, error)
	// ForceUpdateInstance functions identically to UpdateInstance with one important distinction. It does not
	// validate the agent ID or instance status or runner status transitions. This function must only be used in
	// recovery scenarios, where GARM crashed or was restarted while runners were going through a transitory
	// state like "creating", "deleting", etc. In such cases, we cannot simply pick up where we left off, and
	// we must set the instance in "pending_delete" or some other state that allows us to recover.
	// An instance in "creating" state is currently being serviced by a call by GARM to the external provider.
	// If GARM is just starting up and we see one in "creating", it means that the process that was creating it
	// was most likely interrupted before it finished and we must clean it up.
	ForceUpdateInstance(ctx context.Context, instanceName string, param params.UpdateInstanceParams) (params.Instance, error)

	// Probably a bad idea without some king of filter or at least pagination
	//
	// nolint:golangci-lint,godox
	// TODO: add filter/pagination
	ListAllInstances(ctx context.Context) ([]params.Instance, error)

	GetInstance(ctx context.Context, instanceNameOrID string) (params.Instance, error)
	AddInstanceEvent(ctx context.Context, instanceNameOrID string, event params.EventType, eventLevel params.EventLevel, eventMessage string) error
}

type JobsStore interface {
	CreateOrUpdateJob(ctx context.Context, job params.Job) (params.Job, error)
	ListEntityJobsByStatus(ctx context.Context, entityType params.ForgeEntityType, entityID string, status params.JobStatus) ([]params.Job, error)
	ListJobsByStatus(ctx context.Context, status params.JobStatus) ([]params.Job, error)
	ListAllJobs(ctx context.Context) ([]params.Job, error)
	ListJobs(ctx context.Context, filter params.ListJobsFilter) (params.JobsPaginatedResponse, error)

	GetJobByID(ctx context.Context, jobID int64) (params.Job, error)
	DeleteJob(ctx context.Context, jobID int64) error
	UnlockJob(ctx context.Context, jobID int64, entityID string) error
	LockJob(ctx context.Context, jobID int64, entityID string) error
	BreakLockJobIsQueued(ctx context.Context, jobID int64) error

	DeleteInactionableJobs(ctx context.Context, olderThan time.Duration) error
}

// ScaleSetJobsStore manages the informational ledger of jobs GitHub routed
// to scale sets. GARM records these as it sees them on each scale set's
// message queue. Nothing acts on them.
type ScaleSetJobsStore interface {
	CreateOrUpdateScaleSetJob(ctx context.Context, job params.ScaleSetJob) (params.ScaleSetJob, error)
	ListScaleSetJobs(ctx context.Context, scaleSetID uint) ([]params.ScaleSetJob, error)
	ListAllScaleSetJobs(ctx context.Context) ([]params.ScaleSetJob, error)
	// ListScaleSetJobsPaginated filters and paginates the scale set job
	// ledger. A zero scaleSetID lists jobs across all scale sets.
	ListScaleSetJobsPaginated(ctx context.Context, scaleSetID uint, filter params.ListJobsFilter) (params.ScaleSetJobsPaginatedResponse, error)
	DeleteOldScaleSetJobs(ctx context.Context, olderThan time.Duration) error
}

type EntityPoolStore interface {
	CreateEntityPool(ctx context.Context, entity params.ForgeEntity, param params.CreatePoolParams) (params.Pool, error)
	GetEntityPool(ctx context.Context, entity params.ForgeEntity, poolID string) (params.Pool, error)
	DeleteEntityPool(ctx context.Context, entity params.ForgeEntity, poolID string) error
	UpdateEntityPool(ctx context.Context, entity params.ForgeEntity, poolID string, param params.UpdatePoolParams) (params.Pool, error)

	ListEntityPools(ctx context.Context, entity params.ForgeEntity) ([]params.Pool, error)
	ListEntityInstances(ctx context.Context, entity params.ForgeEntity) ([]params.Instance, error)
}

type ControllerStore interface {
	ControllerInfo(ctx context.Context) (params.ControllerInfo, error)
	InitController(ctx context.Context) (params.ControllerInfo, error)
	UpdateController(ctx context.Context, info params.UpdateControllerParams) (params.ControllerInfo, error)
	HasEntitiesWithAgentModeEnabled(ctx context.Context) (bool, error)
	UpdateCachedGARMAgentReleases(ctx context.Context, index []byte, fetchedAt time.Time) error
}

type ScaleSetsStore interface {
	ListAllScaleSets(ctx context.Context) ([]params.ScaleSet, error)
	CreateEntityScaleSet(ctx context.Context, entity params.ForgeEntity, param params.CreateScaleSetParams) (scaleSet params.ScaleSet, err error)
	ListEntityScaleSets(ctx context.Context, entity params.ForgeEntity) ([]params.ScaleSet, error)
	UpdateEntityScaleSet(ctx context.Context, entity params.ForgeEntity, scaleSetID uint, param params.UpdateScaleSetParams, callback func(old, newSet params.ScaleSet) error) (updatedScaleSet params.ScaleSet, err error)
	GetScaleSetByID(ctx context.Context, scaleSet uint) (params.ScaleSet, error)
	DeleteScaleSetByID(ctx context.Context, scaleSetID uint) (err error)
	SetScaleSetLastMessageID(ctx context.Context, scaleSetID uint, lastMessageID int64) error
	SetScaleSetDesiredRunnerCount(ctx context.Context, scaleSetID uint, desiredRunnerCount int) error
}

type ScaleSetInstanceStore interface {
	ListScaleSetInstances(ctx context.Context, scalesetID uint, outdatedOnly bool) ([]params.Instance, error)
	CreateScaleSetInstance(ctx context.Context, scaleSetID uint, param params.CreateInstanceParams) (instance params.Instance, err error)
}

type GiteaEndpointStore interface {
	CreateGiteaEndpoint(ctx context.Context, param params.CreateGiteaEndpointParams) (ghEndpoint params.ForgeEndpoint, err error)
	ListGiteaEndpoints(ctx context.Context) ([]params.ForgeEndpoint, error)
	DeleteGiteaEndpoint(ctx context.Context, name string) (err error)
	GetGiteaEndpoint(ctx context.Context, name string) (params.ForgeEndpoint, error)
	UpdateGiteaEndpoint(ctx context.Context, name string, param params.UpdateGiteaEndpointParams) (ghEndpoint params.ForgeEndpoint, err error)
}

type GiteaCredentialsStore interface {
	CreateGiteaCredentials(ctx context.Context, param params.CreateGiteaCredentialsParams) (gtCreds params.ForgeCredentials, err error)
	GetGiteaCredentialsByName(ctx context.Context, name string, detailed bool) (params.ForgeCredentials, error)
	GetGiteaCredentials(ctx context.Context, id uint, detailed bool) (params.ForgeCredentials, error)
	ListGiteaCredentials(ctx context.Context) ([]params.ForgeCredentials, error)
	UpdateGiteaCredentials(ctx context.Context, id uint, param params.UpdateGiteaCredentialsParams) (gtCreds params.ForgeCredentials, err error)
	DeleteGiteaCredentials(ctx context.Context, id uint) (err error)
}

type ForgejoEndpointStore interface {
	CreateForgejoEndpoint(ctx context.Context, param params.CreateForgejoEndpointParams) (params.ForgeEndpoint, error)
	ListForgejoEndpoints(ctx context.Context) ([]params.ForgeEndpoint, error)
	GetForgejoEndpoint(ctx context.Context, name string) (params.ForgeEndpoint, error)
	UpdateForgejoEndpoint(ctx context.Context, name string, param params.UpdateForgejoEndpointParams) (params.ForgeEndpoint, error)
	DeleteForgejoEndpoint(ctx context.Context, name string) error
}

type ForgejoCredentialsStore interface {
	CreateForgejoCredentials(ctx context.Context, param params.CreateForgejoCredentialsParams) (params.ForgeCredentials, error)
	ListForgejoCredentials(ctx context.Context) ([]params.ForgeCredentials, error)
	GetForgejoCredentials(ctx context.Context, id uint, detailed bool) (params.ForgeCredentials, error)
	GetForgejoCredentialsByName(ctx context.Context, name string, detailed bool) (params.ForgeCredentials, error)
	UpdateForgejoCredentials(ctx context.Context, id uint, param params.UpdateForgejoCredentialsParams) (params.ForgeCredentials, error)
	DeleteForgejoCredentials(ctx context.Context, id uint) error
}

type TemplateStore interface {
	ListTemplates(ctx context.Context, osType *commonParams.OSType, forgeType *params.EndpointType, partialName *string) ([]params.Template, error)
	CreateTemplate(ctx context.Context, param params.CreateTemplateParams) (template params.Template, err error)
	GetTemplate(ctx context.Context, id uint) (params.Template, error)
	GetTemplateByName(ctx context.Context, name string) (params.Template, error)
	UpdateTemplate(ctx context.Context, id uint, param params.UpdateTemplateParams) (template params.Template, err error)
	DeleteTemplate(ctx context.Context, id uint) (err error)
}

type ProxyStore interface {
	ListProxies(ctx context.Context) ([]params.Proxy, error)
	CreateProxy(ctx context.Context, param params.CreateProxyParams) (proxy params.Proxy, err error)
	GetProxy(ctx context.Context, id uint) (params.Proxy, error)
	GetProxyByName(ctx context.Context, name string) (params.Proxy, error)
	UpdateProxy(ctx context.Context, id uint, param params.UpdateProxyParams) (proxy params.Proxy, err error)
	DeleteProxy(ctx context.Context, id uint) (err error)
}

type FileObjectStore interface {
	ListFileObjects(ctx context.Context, page, pageSize uint64) (params.FileObjectPaginatedResponse, error)
	SearchFileObjectByTags(ctx context.Context, tags []string, page, pageSize uint64) (params.FileObjectPaginatedResponse, error)
	GetFileObject(ctx context.Context, objID uint) (params.FileObject, error)
	CreateFileObject(ctx context.Context, param params.CreateFileObjectParams, reader io.Reader) (fileObjParam params.FileObject, err error)
	UpdateFileObject(ctx context.Context, objID uint, param params.UpdateFileObjectParams) (params.FileObject, error)
	DeleteFileObject(ctx context.Context, objID uint) error
	DeleteFileObjectsByTags(ctx context.Context, tags []string) (int64, error)
	OpenFileObjectContent(ctx context.Context, objID uint) (io.ReadCloser, error)
}

//go:generate go run github.com/vektra/mockery/v2@latest
type Store interface {
	RepoStore
	OrgStore
	EnterpriseStore
	ForgeInstanceStore
	PoolStore
	UserStore
	InstanceStore
	JobsStore
	ScaleSetJobsStore
	GithubEndpointStore
	GithubCredentialsStore
	ControllerStore
	EntityPoolStore
	ScaleSetsStore
	ScaleSetInstanceStore
	GiteaEndpointStore
	GiteaCredentialsStore
	ForgejoEndpointStore
	ForgejoCredentialsStore
	TemplateStore
	ProxyStore
	FileObjectStore

	ControllerInfo(ctx context.Context) (params.ControllerInfo, error)
	InitController(ctx context.Context) (params.ControllerInfo, error)
	GetForgeEntity(ctx context.Context, entityType params.ForgeEntityType, entityID string) (params.ForgeEntity, error)
	AddEntityEvent(ctx context.Context, entity params.ForgeEntity, event params.EventType, eventLevel params.EventLevel, statusMessage string, maxEvents int) error
	SetEntityPoolManagerStatus(ctx context.Context, entity params.ForgeEntity, param params.PoolManagerStatus) error
}
