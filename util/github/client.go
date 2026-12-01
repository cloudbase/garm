// Copyright 2024 Cloudbase Solutions SRL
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

package github

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/go-github/v84/github"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/cache"
	"github.com/cloudbase/garm/metrics"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common"
)

type githubClient struct {
	*github.ActionsService
	org        *github.OrganizationsService
	repo       *github.RepositoriesService
	enterprise *github.EnterpriseService
	rateLimit  *github.RateLimitService

	entity params.ForgeEntity
	cli    *github.Client

	// limits holds the most recent rate limit values observed on any
	// response from this client, including error responses. Rate limited
	// (403/429) responses also carry these headers, so this stays accurate
	// while the quota is exhausted.
	mux    sync.Mutex
	limits params.GithubRateLimit
}

func (g *githubClient) ListEntityHooks(ctx context.Context, opts *github.ListOptions) (ret []*github.Hook, response *github.Response, err error) {
	g.recordOp("ListHooks")
	defer func() {
		if err != nil {
			g.recordOpFailure("ListHooks")
		}
	}()
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, response, err = g.repo.ListHooks(ctx, g.entity.Owner, g.entity.Name, opts)
	case params.ForgeEntityTypeOrganization:
		ret, response, err = g.org.ListHooks(ctx, g.entity.Owner, opts)
	case params.ForgeEntityTypeInstance:
		if g.entity.Credentials.ForgeType == params.ForgejoEndpointType {
			ret, response, err = g.listForgejoInstanceHooks(ctx, opts)
		} else {
			ret, response, err = g.listGiteaInstanceHooks(ctx, opts)
		}
	default:
		return nil, nil, fmt.Errorf("invalid entity type: %s", g.entity.EntityType)
	}
	if response != nil {
		g.recordLimits(response.Rate)
	}
	err = parseError(response, err)
	return ret, response, err
}

func (g *githubClient) GetEntityHook(ctx context.Context, id int64) (ret *github.Hook, err error) {
	g.recordOp("GetHook")
	defer func() {
		if err != nil {
			g.recordOpFailure("GetHook")
		}
	}()
	var response *github.Response
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, response, err = g.repo.GetHook(ctx, g.entity.Owner, g.entity.Name, id)
	case params.ForgeEntityTypeOrganization:
		ret, response, err = g.org.GetHook(ctx, g.entity.Owner, id)
	case params.ForgeEntityTypeInstance:
		if g.entity.Credentials.ForgeType == params.ForgejoEndpointType {
			ret, err = g.getForgejoInstanceHook(ctx, id)
		} else {
			ret, err = g.getGiteaInstanceHook(ctx, id)
		}
	default:
		return nil, errors.New("invalid entity type")
	}

	if response != nil {
		g.recordLimits(response.Rate)
	}
	err = parseError(response, err)
	return ret, err
}

func (g *githubClient) createGithubEntityHook(ctx context.Context, hook *github.Hook) (ret *github.Hook, err error) {
	g.recordOp("CreateHook")
	defer func() {
		if err != nil {
			g.recordOpFailure("CreateHook")
		}
	}()
	var response *github.Response
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, response, err = g.repo.CreateHook(ctx, g.entity.Owner, g.entity.Name, hook)
	case params.ForgeEntityTypeOrganization:
		ret, response, err = g.org.CreateHook(ctx, g.entity.Owner, hook)
	default:
		return nil, errors.New("invalid entity type")
	}
	if response != nil {
		g.recordLimits(response.Rate)
	}
	err = parseError(response, err)
	return ret, err
}

func (g *githubClient) CreateEntityHook(ctx context.Context, hook *github.Hook) (ret *github.Hook, err error) {
	switch g.entity.Credentials.ForgeType {
	case params.GithubEndpointType:
		return g.createGithubEntityHook(ctx, hook)
	case params.GiteaEndpointType:
		return g.createGiteaEntityHook(ctx, hook)
	case params.ForgejoEndpointType:
		return g.createForgejoEntityHook(ctx, hook)
	default:
		return nil, errors.New("invalid entity type")
	}
}

func (g *githubClient) DeleteEntityHook(ctx context.Context, id int64) (ret *github.Response, err error) {
	g.recordOp("DeleteHook")
	defer func() {
		if err != nil {
			g.recordOpFailure("DeleteHook")
		}
	}()
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, err = g.repo.DeleteHook(ctx, g.entity.Owner, g.entity.Name, id)
	case params.ForgeEntityTypeOrganization:
		ret, err = g.org.DeleteHook(ctx, g.entity.Owner, id)
	case params.ForgeEntityTypeInstance:
		if g.entity.Credentials.ForgeType == params.ForgejoEndpointType {
			ret, err = g.deleteForgejoInstanceHook(ctx, id)
		} else {
			ret, err = g.deleteGiteaInstanceHook(ctx, id)
		}
	default:
		return nil, errors.New("invalid entity type")
	}
	if ret != nil {
		g.recordLimits(ret.Rate)
	}
	err = parseError(ret, err)
	return ret, err
}

func (g *githubClient) PingEntityHook(ctx context.Context, id int64) (ret *github.Response, err error) {
	g.recordOp("PingHook")
	defer func() {
		if err != nil {
			g.recordOpFailure("PingHook")
		}
	}()
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, err = g.repo.PingHook(ctx, g.entity.Owner, g.entity.Name, id)
	case params.ForgeEntityTypeOrganization:
		ret, err = g.org.PingHook(ctx, g.entity.Owner, id)
	case params.ForgeEntityTypeInstance:
		return nil, fmt.Errorf("ping hook is not supported for instance-level entities")
	default:
		return nil, errors.New("invalid entity type")
	}

	if ret != nil {
		g.recordLimits(ret.Rate)
	}
	err = parseError(ret, err)
	return ret, err
}

func (g *githubClient) ListEntityRunners(ctx context.Context, opts *github.ListRunnersOptions) (*github.Runners, *github.Response, error) {
	var ret *github.Runners
	var response *github.Response
	var err error

	g.recordOp("ListEntityRunners")
	defer func() {
		if err != nil {
			g.recordOpFailure("ListEntityRunners")
		}
	}()

	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, response, err = g.ListRunners(ctx, g.entity.Owner, g.entity.Name, opts)
	case params.ForgeEntityTypeOrganization:
		ret, response, err = g.ListOrganizationRunners(ctx, g.entity.Owner, opts)
	case params.ForgeEntityTypeEnterprise:
		ret, response, err = g.enterprise.ListRunners(ctx, g.entity.Owner, opts)
	case params.ForgeEntityTypeInstance:
		if g.entity.Credentials.ForgeType == params.ForgejoEndpointType {
			ret, response, err = g.listForgejoInstanceRunners(ctx, opts)
		} else {
			ret, response, err = g.listGiteaInstanceRunners(ctx, opts)
		}
	default:
		return nil, nil, errors.New("invalid entity type")
	}
	if response != nil {
		g.recordLimits(response.Rate)
	}
	err = parseError(response, err)
	return ret, response, err
}

func (g *githubClient) ListEntityRunnerApplicationDownloads(ctx context.Context) ([]*github.RunnerApplicationDownload, *github.Response, error) {
	var ret []*github.RunnerApplicationDownload
	var response *github.Response
	var err error

	g.recordOp("ListEntityRunnerApplicationDownloads")
	defer func() {
		if err != nil {
			g.recordOpFailure("ListEntityRunnerApplicationDownloads")
		}
	}()

	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, response, err = g.ListRunnerApplicationDownloads(ctx, g.entity.Owner, g.entity.Name)
	case params.ForgeEntityTypeOrganization:
		ret, response, err = g.ListOrganizationRunnerApplicationDownloads(ctx, g.entity.Owner)
	case params.ForgeEntityTypeEnterprise:
		ret, response, err = g.enterprise.ListRunnerApplicationDownloads(ctx, g.entity.Owner)
	case params.ForgeEntityTypeInstance:
		return nil, nil, fmt.Errorf("listing runner application downloads is not supported for instance-level entities")
	default:
		return nil, nil, errors.New("invalid entity type")
	}
	if response != nil {
		g.recordLimits(response.Rate)
	}
	err = parseError(response, err)
	return ret, response, err
}

func (g *githubClient) GetWorkflowJobByID(ctx context.Context, owner, repo string, jobID int64) (*github.WorkflowJob, *github.Response, error) {
	var ret *github.WorkflowJob
	var response *github.Response
	var err error

	g.recordOp("GetWorkflowJobByID")
	defer func() {
		if err != nil {
			g.recordOpFailure("GetWorkflowJobByID")
		}
	}()

	ret, response, err = g.ActionsService.GetWorkflowJobByID(ctx, owner, repo, jobID)
	if response != nil {
		g.recordLimits(response.Rate)
	}
	err = parseError(response, err)
	return ret, response, err
}

func parseError(response *github.Response, err error) error {
	// Some wrappers have no response to pass along; a nil error is then the
	// only sign of success.
	if response == nil && err == nil {
		return nil
	}

	var statusCode int
	if response != nil {
		statusCode = response.StatusCode
	}

	switch statusCode {
	case http.StatusNotFound:
		return runnerErrors.ErrNotFound
	case http.StatusUnauthorized:
		return runnerErrors.ErrUnauthorized
	case http.StatusForbidden:
		// Also sent for secondary rate limits and missing permissions, so
		// not the same as a 401. The original error carries the reason.
		return runnerErrors.NewForbiddenError("forbidden: %v", err)
	case http.StatusUnprocessableEntity:
		return runnerErrors.ErrBadRequest
	default:
		if statusCode >= 100 && statusCode < 300 && err == nil {
			return nil
		}
		if err != nil {
			errResp := &github.ErrorResponse{}
			if errors.As(err, &errResp) && errResp.Response != nil {
				switch errResp.Response.StatusCode {
				case http.StatusNotFound:
					return runnerErrors.ErrNotFound
				case http.StatusUnauthorized:
					return runnerErrors.ErrUnauthorized
				case http.StatusForbidden:
					return runnerErrors.NewForbiddenError("forbidden: %v", err)
				case http.StatusUnprocessableEntity:
					return runnerErrors.ErrBadRequest
				default:
					// ugly hack. Gitea returns 500 if we try to remove a runner that does not exist.
					if strings.Contains(err.Error(), "does not exist") {
						return runnerErrors.ErrNotFound
					}
					return err
				}
			}
			return err
		}
		return errors.New("unknown error")
	}
}

func (g *githubClient) RemoveEntityRunner(ctx context.Context, runnerID int64) error {
	var response *github.Response
	var err error

	g.recordOp("RemoveEntityRunner")
	defer func() {
		if err != nil {
			g.recordOpFailure("RemoveEntityRunner")
		}
	}()

	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		response, err = g.RemoveRunner(ctx, g.entity.Owner, g.entity.Name, runnerID)
	case params.ForgeEntityTypeOrganization:
		response, err = g.RemoveOrganizationRunner(ctx, g.entity.Owner, runnerID)
	case params.ForgeEntityTypeEnterprise:
		response, err = g.enterprise.RemoveRunner(ctx, g.entity.Owner, runnerID)
	case params.ForgeEntityTypeInstance:
		if g.entity.Credentials.ForgeType == params.ForgejoEndpointType {
			response, err = g.removeForgejoInstanceRunner(ctx, runnerID)
		} else {
			response, err = g.removeGiteaInstanceRunner(ctx, runnerID)
		}
	default:
		return errors.New("invalid entity type")
	}
	if response != nil {
		g.recordLimits(response.Rate)
	}

	if err := parseError(response, err); err != nil {
		return fmt.Errorf("error removing runner %d: %w", runnerID, err)
	}

	return nil
}

// runnersDisabledError converts a 404 from the runner registration
// endpoints into a conflict. GitHub answers 404 on them until self hosted
// runners are enabled on the entity, which would otherwise read as the
// entity itself being gone.
func (g *githubClient) runnersDisabledError(err error) error {
	if !errors.Is(err, runnerErrors.ErrNotFound) {
		return err
	}
	return runnerErrors.NewConflictError(
		"runner registration returned 404 for %s. On GitHub this usually means self hosted runners are not enabled on the entity", g.entity.String())
}

func (g *githubClient) CreateEntityRegistrationToken(ctx context.Context) (*github.RegistrationToken, *github.Response, error) {
	var ret *github.RegistrationToken
	var response *github.Response
	var err error

	g.recordOp("CreateEntityRegistrationToken")
	defer func() {
		if err != nil {
			g.recordOpFailure("CreateEntityRegistrationToken")
		}
	}()

	if g.entity.Credentials.ForgeType == params.ForgejoEndpointType {
		ret, response, err = g.createForgejoRegistrationToken(ctx)
		if response != nil {
			g.recordLimits(response.Rate)
		}
		err = g.runnersDisabledError(parseError(response, err))
		return ret, response, err
	}

	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, response, err = g.CreateRegistrationToken(ctx, g.entity.Owner, g.entity.Name)
	case params.ForgeEntityTypeOrganization:
		ret, response, err = g.CreateOrganizationRegistrationToken(ctx, g.entity.Owner)
	case params.ForgeEntityTypeEnterprise:
		ret, response, err = g.enterprise.CreateRegistrationToken(ctx, g.entity.Owner)
	case params.ForgeEntityTypeInstance:
		ret, response, err = g.createGiteaInstanceRegistrationToken(ctx)
	default:
		return nil, nil, errors.New("invalid entity type")
	}
	if response != nil {
		g.recordLimits(response.Rate)
	}
	err = g.runnersDisabledError(parseError(response, err))
	return ret, response, err
}

func (g *githubClient) getOrganizationRunnerGroupIDByName(ctx context.Context, entity params.ForgeEntity, rgName string) (int64, error) {
	opts := github.ListOrgRunnerGroupOptions{
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}

	for {
		g.recordOp("ListOrganizationRunnerGroups")
		runnerGroups, ghResp, err := g.ListOrganizationRunnerGroups(ctx, entity.Owner, &opts)
		if ghResp != nil {
			g.recordLimits(ghResp.Rate)
		}
		if err := parseError(ghResp, err); err != nil {
			g.recordOpFailure("ListOrganizationRunnerGroups")
			return 0, fmt.Errorf("error fetching runners: %w", err)
		}

		for _, runnerGroup := range runnerGroups.RunnerGroups {
			if runnerGroup.Name != nil && *runnerGroup.Name == rgName {
				return *runnerGroup.ID, nil
			}
		}
		if ghResp.NextPage == 0 {
			break
		}
		opts.Page = ghResp.NextPage
	}
	return 0, runnerErrors.NewNotFoundError("runner group %s not found", rgName)
}

func (g *githubClient) getEnterpriseRunnerGroupIDByName(ctx context.Context, entity params.ForgeEntity, rgName string) (int64, error) {
	opts := github.ListEnterpriseRunnerGroupOptions{
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}

	for {
		g.recordOp("ListRunnerGroups")
		runnerGroups, ghResp, err := g.enterprise.ListRunnerGroups(ctx, entity.Owner, &opts)
		if ghResp != nil {
			g.recordLimits(ghResp.Rate)
		}
		if err := parseError(ghResp, err); err != nil {
			g.recordOpFailure("ListRunnerGroups")
			return 0, fmt.Errorf("error fetching runners: %w", err)
		}
		for _, runnerGroup := range runnerGroups.RunnerGroups {
			if runnerGroup.Name != nil && *runnerGroup.Name == rgName {
				return *runnerGroup.ID, nil
			}
		}
		if ghResp.NextPage == 0 {
			break
		}
		opts.Page = ghResp.NextPage
	}
	return 0, runnerErrors.NewNotFoundError("runner group not found")
}

func (g *githubClient) GetEntityRunnerGroupIDByName(ctx context.Context, runnerGroupName string) (int64, error) {
	var rgID int64 = 1

	if g.entity.EntityType == params.ForgeEntityTypeRepository {
		// This is a repository. Runner groups are supported at the org and
		// enterprise levels. Return the default runner group id, early.
		return rgID, nil
	}

	var ok bool
	var err error
	// attempt to get the runner group ID from cache. Cache will invalidate after 1 hour.
	if runnerGroupName != "" && !strings.EqualFold(runnerGroupName, "default") {
		rgID, ok = cache.GetEntityRunnerGroup(g.entity.ID, runnerGroupName)
		if !ok || rgID == 0 {
			switch g.entity.EntityType {
			case params.ForgeEntityTypeOrganization:
				rgID, err = g.getOrganizationRunnerGroupIDByName(ctx, g.entity, runnerGroupName)
			case params.ForgeEntityTypeEnterprise:
				rgID, err = g.getEnterpriseRunnerGroupIDByName(ctx, g.entity, runnerGroupName)
			}

			if err != nil {
				return 0, fmt.Errorf("getting runner group ID: %w", err)
			}
		}
		// set cache. Avoid getting the same runner group for more than once an hour.
		cache.SetEntityRunnerGroup(g.entity.ID, runnerGroupName, rgID)
	}
	return rgID, nil
}

func (g *githubClient) GetEntityJITConfig(ctx context.Context, instance string, pool params.Pool, labels []string) (jitConfigMap map[string]string, runner *github.Runner, err error) {
	rgID, err := g.GetEntityRunnerGroupIDByName(ctx, pool.GitHubRunnerGroup)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get runner group: %w", err)
	}
	slog.DebugContext(ctx, "using runner group", "group_name", pool.GitHubRunnerGroup, "runner_group_id", rgID)
	req := github.GenerateJITConfigRequest{
		Name:          instance,
		RunnerGroupID: rgID,
		Labels:        labels,
		// nolint:golangci-lint,godox
		// TODO(gabriel-samfira): Should we make this configurable?
		WorkFolder: github.Ptr("_work"),
	}

	g.recordOp("GetEntityJITConfig")

	var ret *github.JITRunnerConfig
	var response *github.Response

	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, response, err = g.GenerateRepoJITConfig(ctx, g.entity.Owner, g.entity.Name, &req)
	case params.ForgeEntityTypeOrganization:
		ret, response, err = g.GenerateOrgJITConfig(ctx, g.entity.Owner, &req)
	case params.ForgeEntityTypeEnterprise:
		ret, response, err = g.enterprise.GenerateEnterpriseJITConfig(ctx, g.entity.Owner, &req)
	}
	if response != nil {
		g.recordLimits(response.Rate)
	}
	if err != nil {
		g.recordOpFailure("GetEntityJITConfig")
		return nil, nil, fmt.Errorf("failed to get JIT config: %w", g.runnersDisabledError(parseError(response, err)))
	}

	defer func(run *github.Runner) {
		if err != nil && run != nil {
			innerErr := g.RemoveEntityRunner(ctx, run.GetID())
			slog.With(slog.Any("error", innerErr)).ErrorContext(
				ctx, "failed to remove runner",
				"runner_id", run.GetID(), string(g.entity.EntityType), g.entity.String())
		}
	}(ret.Runner)

	decoded, err := base64.StdEncoding.DecodeString(*ret.EncodedJITConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to decode JIT config: %w", err)
	}

	var jitConfig map[string]string
	if err := json.Unmarshal(decoded, &jitConfig); err != nil {
		return nil, nil, fmt.Errorf("failed to unmarshal JIT config: %w", err)
	}

	return jitConfig, ret.Runner, nil
}

func (g *githubClient) RateLimit(ctx context.Context) (*github.RateLimits, error) {
	g.recordOp("GetRateLimit")
	limits, resp, err := g.rateLimit.Get(ctx)
	if err != nil {
		g.recordOpFailure("GetRateLimit")
	}
	if err := parseError(resp, err); err != nil {
		return nil, fmt.Errorf("getting rate limit: %w", err)
	}
	return limits, nil
}

func (g *githubClient) GetEntity() params.ForgeEntity {
	return g.entity
}

func (g *githubClient) GithubBaseURL() *url.URL {
	return g.cli.BaseURL
}

// LastRateLimit returns the most recent rate limit values this client has
// observed on forge API responses. The second return value is false when no
// rate limit information was observed yet, or when the forge does not report
// rate limits (Gitea, or GHES with rate limiting disabled).
func (g *githubClient) LastRateLimit() (params.GithubRateLimit, bool) {
	g.mux.Lock()
	defer g.mux.Unlock()

	if g.limits.Limit == 0 {
		return params.GithubRateLimit{}, false
	}
	return g.limits, true
}

// endpointLabel returns the value used for the "endpoint" metrics label:
// the name of the endpoint the client's credentials belong to, falling
// back to the credentials base URL.
func (g *githubClient) endpointLabel() string {
	endpoint := g.entity.Credentials.Endpoint.Name
	if endpoint == "" {
		endpoint = g.entity.Credentials.BaseURL
	}
	return endpoint
}

func (g *githubClient) recordOp(operation string) {
	metrics.GithubOperationCount.WithLabelValues(
		operation,             // label: operation
		g.entity.LabelScope(), // label: scope
		g.endpointLabel(),     // label: endpoint
	).Inc()
}

func (g *githubClient) recordOpFailure(operation string) {
	metrics.GithubOperationFailedCount.WithLabelValues(
		operation,             // label: operation
		g.entity.LabelScope(), // label: scope
		g.endpointLabel(),     // label: endpoint
	).Inc()
}

func (g *githubClient) recordLimits(core github.Rate) {
	// A zero limit means the forge did not send rate limit headers (Gitea,
	// or GHES with rate limiting disabled). There is nothing to record, and
	// recording the zero value would read as an exhausted quota.
	if core.Limit == 0 {
		return
	}
	limit := params.GithubRateLimit{
		Limit:     core.Limit,
		Used:      core.Used,
		Remaining: core.Remaining,
		Reset:     core.Reset.Unix(),
	}

	g.mux.Lock()
	g.limits = limit
	g.mux.Unlock()

	cache.SetCredentialsRateLimit(g.entity.Credentials.ID, limit)

	// Record Prometheus metrics
	credID := fmt.Sprintf("%d", g.entity.Credentials.ID)
	credName := g.entity.Credentials.Name
	endpoint := g.endpointLabel()

	labels := map[string]string{
		"credential_name": credName,
		"credential_id":   credID,
		"endpoint":        endpoint,
	}

	metrics.GithubRateLimitLimit.With(labels).Set(float64(core.Limit))
	metrics.GithubRateLimitRemaining.With(labels).Set(float64(core.Remaining))
	metrics.GithubRateLimitUsed.With(labels).Set(float64(core.Used))
	metrics.GithubRateLimitResetTimestamp.With(labels).Set(float64(core.Reset.Unix()))
}

func NewRateLimitClient(ctx context.Context, credentials params.ForgeCredentials) (common.RateLimitClient, error) {
	httpClient, err := credentials.GetHTTPClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching http client: %w", err)
	}

	slog.DebugContext(
		ctx, "creating rate limit client",
		"base_url", credentials.APIBaseURL,
		"upload_url", credentials.UploadBaseURL)

	ghClient, err := github.NewClient(httpClient).WithEnterpriseURLs(
		credentials.APIBaseURL, credentials.UploadBaseURL)
	if err != nil {
		return nil, fmt.Errorf("error fetching github client: %w", err)
	}
	cli := &rateLimitClient{
		cli:         ghClient,
		credentials: credentials,
	}

	return cli, nil
}

// rateLimitClient is a minimal, credential-scoped client used to query rate
// limits outside the context of any entity. Besides the limits themselves,
// it surfaces the token expiration the forge reports on the response.
type rateLimitClient struct {
	cli         *github.Client
	credentials params.ForgeCredentials
}

func (r *rateLimitClient) endpointLabel() string {
	endpoint := r.credentials.Endpoint.Name
	if endpoint == "" {
		endpoint = r.credentials.BaseURL
	}
	return endpoint
}

func (r *rateLimitClient) RateLimit(ctx context.Context) (*github.RateLimits, time.Time, error) {
	metrics.GithubOperationCount.WithLabelValues(
		"GetRateLimit",    // label: operation
		"",                // label: scope
		r.endpointLabel(), // label: endpoint
	).Inc()
	limits, resp, err := r.cli.RateLimit.Get(ctx)
	if err != nil {
		metrics.GithubOperationFailedCount.WithLabelValues(
			"GetRateLimit",    // label: operation
			"",                // label: scope
			r.endpointLabel(), // label: endpoint
		).Inc()
	}
	if err := parseError(resp, err); err != nil {
		return nil, time.Time{}, fmt.Errorf("getting rate limit: %w", err)
	}

	var tokenExpiration time.Time
	if resp != nil {
		tokenExpiration = resp.TokenExpiration.Time
	}
	return limits, tokenExpiration, nil
}

func withGiteaURLs(client *github.Client, apiBaseURL string) (*github.Client, error) {
	if client == nil {
		return nil, errors.New("client is nil")
	}

	if apiBaseURL == "" {
		return nil, errors.New("invalid gitea URLs")
	}

	parsedBaseURL, err := url.ParseRequestURI(apiBaseURL)
	if err != nil {
		return nil, fmt.Errorf("error parsing gitea base URL: %w", err)
	}

	if !strings.HasSuffix(parsedBaseURL.Path, "/") {
		parsedBaseURL.Path += "/"
	}

	if !strings.HasSuffix(parsedBaseURL.Path, "/api/v1/") {
		parsedBaseURL.Path += "api/v1/"
	}

	client.BaseURL = parsedBaseURL
	client.UploadURL = parsedBaseURL

	return client, nil
}

func Client(ctx context.Context, entity params.ForgeEntity) (common.GithubClient, error) {
	httpClient, err := entity.Credentials.GetHTTPClient(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching http client: %w", err)
	}

	slog.DebugContext(
		ctx, "creating client for entity",
		"entity", entity.String(), "base_url", entity.Credentials.APIBaseURL,
		"upload_url", entity.Credentials.UploadBaseURL)

	ghClient := github.NewClient(httpClient)
	switch entity.Credentials.ForgeType {
	case params.GithubEndpointType:
		ghClient, err = ghClient.WithEnterpriseURLs(entity.Credentials.APIBaseURL, entity.Credentials.UploadBaseURL)
	case params.GiteaEndpointType:
		ghClient, err = withGiteaURLs(ghClient, entity.Credentials.APIBaseURL)
	case params.ForgejoEndpointType:
		ghClient, err = withForgejoURLs(ghClient, entity.Credentials.APIBaseURL)
	}

	if err != nil {
		return nil, fmt.Errorf("error fetching github client: %w", err)
	}

	cli := &githubClient{
		ActionsService: ghClient.Actions,
		org:            ghClient.Organizations,
		repo:           ghClient.Repositories,
		enterprise:     ghClient.Enterprise,
		rateLimit:      ghClient.RateLimit,
		cli:            ghClient,
		entity:         entity,
	}

	// The rate limit probe is advisory. It must not block construction. An
	// unreachable forge would stall every caller for the full dial timeout
	// (30s), and at startup pool managers are constructed serially, so one
	// dead endpoint would hold up tools for every entity. Probe in the
	// background, detached from the caller's context lifetime (callers may
	// cancel right after construction) but bounded by its own deadline.
	go func() {
		probeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		limits, err := cli.RateLimit(probeCtx)
		if err == nil && limits != nil {
			core := limits.GetCore()
			if core != nil {
				cli.recordLimits(*core)
			}
		}
	}()

	return cli, nil
}
