// Copyright 2025 Cloudbase Solutions SRL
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

package runner

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"strings"
	"text/template"
	"time"

	"github.com/cloudbase/garm-provider-common/cloudconfig"
	"github.com/cloudbase/garm-provider-common/defaults"
	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	commonParams "github.com/cloudbase/garm-provider-common/params"
	"github.com/cloudbase/garm-provider-common/util"
	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/cache"
	"github.com/cloudbase/garm/internal/templates"
	"github.com/cloudbase/garm/params"
	garmUtil "github.com/cloudbase/garm/util"
)

var (
	poolIDLabelprefix     = "runner-pool-id"
	controllerLabelPrefix = "runner-controller-id"
)

var githubSystemdUnitTemplate = `[Unit]
Description=GitHub Actions Runner ({{.ServiceName}})
After=network.target

[Service]
ExecStart=/home/{{.RunAsUser}}/actions-runner/runsvc.sh
User={{.RunAsUser}}
WorkingDirectory=/home/{{.RunAsUser}}/actions-runner
{{- if .HTTPProxy }}
Environment="HTTP_PROXY={{.HTTPProxy}}"
Environment="http_proxy={{.HTTPProxy}}"
{{- end }}
{{- if .HTTPSProxy }}
Environment="HTTPS_PROXY={{.HTTPSProxy}}"
Environment="https_proxy={{.HTTPSProxy}}"
{{- end }}
{{- if .NoProxy }}
Environment="NO_PROXY={{.NoProxy}}"
Environment="no_proxy={{.NoProxy}}"
{{- end }}
KillMode=process
KillSignal=SIGTERM
TimeoutStopSec=5min

[Install]
WantedBy=multi-user.target
`

var giteaSystemdUnitTemplate = `[Unit]
Description=Gitea Runner ({{.ServiceName}})
After=network.target

[Service]
ExecStart=/home/{{.RunAsUser}}/gitea-runner/gitea-runner daemon --once
User={{.RunAsUser}}
WorkingDirectory=/home/{{.RunAsUser}}/gitea-runner
{{- if .HTTPProxy }}
Environment="HTTP_PROXY={{.HTTPProxy}}"
Environment="http_proxy={{.HTTPProxy}}"
{{- end }}
{{- if .HTTPSProxy }}
Environment="HTTPS_PROXY={{.HTTPSProxy}}"
Environment="https_proxy={{.HTTPSProxy}}"
{{- end }}
{{- if .NoProxy }}
Environment="NO_PROXY={{.NoProxy}}"
Environment="no_proxy={{.NoProxy}}"
{{- end }}
KillMode=process
KillSignal=SIGTERM
TimeoutStopSec=5min
Restart=always

[Install]
WantedBy=multi-user.target
`

var forgejoSystemdUnitTemplate = `[Unit]
Description=Forgejo Runner ({{.ServiceName}})
After=network.target

[Service]
ExecStart=/home/{{.RunAsUser}}/forgejo-runner/forgejo-runner one-job --wait --config /home/{{.RunAsUser}}/forgejo-runner/config.yaml
User={{.RunAsUser}}
WorkingDirectory=/home/{{.RunAsUser}}/forgejo-runner
{{- if .HTTPProxy }}
Environment="HTTP_PROXY={{.HTTPProxy}}"
Environment="http_proxy={{.HTTPProxy}}"
{{- end }}
{{- if .HTTPSProxy }}
Environment="HTTPS_PROXY={{.HTTPSProxy}}"
Environment="https_proxy={{.HTTPSProxy}}"
{{- end }}
{{- if .NoProxy }}
Environment="NO_PROXY={{.NoProxy}}"
Environment="no_proxy={{.NoProxy}}"
{{- end }}
KillMode=process
KillSignal=SIGTERM
TimeoutStopSec=5min
Restart=on-failure
RestartSec=5s

[Install]
WantedBy=multi-user.target
`

func validateInstanceState(ctx context.Context) (params.Instance, error) {
	status := auth.InstanceRunnerStatus(ctx)
	if status != params.RunnerPending && status != params.RunnerInstalling {
		return params.Instance{}, runnerErrors.ErrUnauthorized
	}

	instance, err := auth.InstanceParams(ctx)
	if err != nil {
		return params.Instance{}, runnerErrors.ErrUnauthorized
	}
	return instance, nil
}

func (r *Runner) getServiceNameForEntity(entity params.ForgeEntity) (string, error) {
	switch entity.EntityType {
	case params.ForgeEntityTypeEnterprise:
		return fmt.Sprintf("actions.runner.%s", entity.Owner), nil
	case params.ForgeEntityTypeOrganization:
		return fmt.Sprintf("actions.runner.%s", entity.Owner), nil
	case params.ForgeEntityTypeRepository:
		return fmt.Sprintf("actions.runner.%s.%s", entity.Owner, entity.Name), nil
	case params.ForgeEntityTypeInstance:
		return fmt.Sprintf("actions.runner.%s", entity.Credentials.Endpoint.Name), nil
	default:
		return "", errors.New("unknown entity type")
	}
}

func (r *Runner) GetRunnerServiceName(ctx context.Context) (string, error) {
	entity, err := auth.InstanceEntity(ctx)
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to get entity", "error", err)
		return "", runnerErrors.ErrUnauthorized
	}

	serviceName, err := r.getServiceNameForEntity(entity)
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to get service name", "error", err)
		return "", fmt.Errorf("error fetching service name: %w", err)
	}
	return serviceName, nil
}

func getLabelsForInstance(instance params.Instance, forgeType params.EndpointType) []string {
	jitEnabled := len(instance.JitConfiguration) > 0
	if jitEnabled {
		return []string{}
	}

	if instance.ScaleSetID > 0 {
		return []string{}
	}

	pool, ok := cache.GetPoolByID(instance.PoolID)
	if !ok {
		return []string{}
	}
	var labels []string
	for _, val := range pool.Tags {
		labels = append(labels, val.Name)
	}

	labels = append(labels, fmt.Sprintf("%s=%s", controllerLabelPrefix, cache.ControllerInfo().ControllerID.String()))
	labels = append(labels, fmt.Sprintf("%s=%s", poolIDLabelprefix, instance.PoolID))

	if forgeType == params.ForgejoEndpointType {
		// Forgejo runner labels are "name:scheme" pairs.
		labels = forgejoHostLabels(labels)
	}
	return labels
}

// forgejoHostLabels suffixes each label with the "host" label scheme.
func forgejoHostLabels(labels []string) []string {
	out := make([]string, 0, len(labels))
	for _, label := range labels {
		out = append(out, fmt.Sprintf("%s:host", label))
	}
	return out
}

func (r *Runner) getRunnerInstallTemplateContext(instance params.Instance, entity params.ForgeEntity, token string, extraContext map[string]string) (cloudconfig.InstallRunnerParams, error) {
	tools, err := cache.GetGithubToolsCache(entity.ID)
	if err != nil {
		return cloudconfig.InstallRunnerParams{}, fmt.Errorf("failed to get tools: %w", err)
	}

	foundTools, err := util.GetTools(instance.OSType, instance.OSArch, tools)
	if err != nil {
		return cloudconfig.InstallRunnerParams{}, fmt.Errorf("failed to find tools: %w", err)
	}

	installRunnerParams := cloudconfig.InstallRunnerParams{
		FileName:          foundTools.GetFilename(),
		DownloadURL:       foundTools.GetDownloadURL(),
		RunnerUsername:    defaults.DefaultUser,
		RunnerGroup:       defaults.DefaultUser,
		RepoURL:           entity.ForgeURL(),
		MetadataURL:       instance.MetadataURL,
		RunnerName:        instance.Name,
		RunnerLabels:      strings.Join(getLabelsForInstance(instance, entity.Credentials.ForgeType), ","),
		CallbackURL:       instance.CallbackURL,
		CallbackToken:     token,
		TempDownloadToken: foundTools.GetTempDownloadToken(),
		GitHubRunnerGroup: instance.GitHubRunnerGroup,
		ExtraContext:      extraContext,
		CABundle:          string(entity.Credentials.CABundle),
		UseJITConfig:      len(instance.JitConfiguration) > 0,
	}
	return installRunnerParams, nil
}

// getUpstreamToolsForGaps returns upstream cached tools for os/arch combinations
// not already covered by object store tools. If osType and osArch are non-nil,
// only the matching platform is considered (instance-scoped). If nil, all
// platforms are considered (admin-scoped).
func getUpstreamToolsForGaps(objectStoreTools []params.GARMAgentTool, osType *commonParams.OSType, osArch *commonParams.OSArch) []params.GARMAgentTool {
	ctrlInfo := cache.ControllerInfo()

	// Check staleness - don't use cached data older than 24 hours
	if ctrlInfo.CachedGARMAgentReleaseFetchedAt == nil {
		return nil
	}
	if time.Since(*ctrlInfo.CachedGARMAgentReleaseFetchedAt) > 24*time.Hour {
		return nil
	}
	if ctrlInfo.CachedGARMAgentTools == nil {
		return nil
	}

	// Build set of os_type/os_arch keys already covered by object store tools
	covered := make(map[string]bool, len(objectStoreTools))
	for _, tool := range objectStoreTools {
		covered[tool.Platform()] = true
	}

	var result []params.GARMAgentTool
	for key, tool := range ctrlInfo.CachedGARMAgentTools {
		if covered[key] {
			continue
		}
		// For instance-scoped calls, only include matching os/arch
		if osType != nil && osArch != nil {
			if tool.OSType != *osType || tool.OSArch != *osArch {
				continue
			}
		}
		tool.Source = params.ToolSourceUpstream
		result = append(result, tool)
	}
	return result
}

// getInstanceAgentTool retrieves the GARM agent tool for the given instance.
// It first checks the local object store, then falls back to upstream cached tools.
// Returns nil if no tools are available from any source.
func (r *Runner) getInstanceAgentTool(instance params.Instance) *params.GARMAgentTool {
	tags := []string{
		garmAgentFileTag,
		"os_type=" + string(instance.OSType),
		"os_arch=" + string(instance.OSArch),
	}
	files, err := r.store.SearchFileObjectByTags(r.ctx, tags, 0, 1)
	if err == nil && files.TotalCount > 0 {
		downloadURL, err := url.JoinPath(instance.MetadataURL, "tools/garm-agent", fmt.Sprintf("%d", files.Results[0].ID), "download")
		if err == nil {
			tool, err := fileObjectToGARMTool(files.Results[0], downloadURL)
			if err == nil {
				return &tool
			}
		}
	}

	// Fall back to upstream cached tools
	upstreamTools := getUpstreamToolsForGaps(nil, &instance.OSType, &instance.OSArch)
	if len(upstreamTools) > 0 {
		return &upstreamTools[0]
	}
	return nil
}

func (r *Runner) GetInstanceMetadata(ctx context.Context) (params.InstanceMetadata, error) {
	instance, err := validateInstanceState(ctx)
	if err != nil {
		return params.InstanceMetadata{}, runnerErrors.ErrUnauthorized
	}

	var entityGetter params.EntityGetter
	var extraSpecs json.RawMessage
	var enableShell bool
	switch {
	case instance.PoolID != "":
		pool, err := r.store.GetPoolByID(r.ctx, instance.PoolID)
		if err != nil {
			return params.InstanceMetadata{}, fmt.Errorf("failed to get pool: %w", err)
		}
		entityGetter = pool
		extraSpecs = pool.ExtraSpecs
		enableShell = pool.EnableShell
	case instance.ScaleSetID != 0:
		scaleSet, err := r.store.GetScaleSetByID(r.ctx, instance.ScaleSetID)
		if err != nil {
			return params.InstanceMetadata{}, fmt.Errorf("failed to get scale set: %w", err)
		}
		entityGetter = scaleSet
		extraSpecs = scaleSet.ExtraSpecs
		enableShell = scaleSet.EnableShell
	default:
		// This is not actually an unauthorized scenario. This case means that an
		// instance was created but it does not belong to any pool or scale set.
		// This is an internal error state, but it's not something we should expose
		// to a potential runner that is trying to start.
		slog.ErrorContext(ctx, "runner is authentic but does not belong to a pool or scale set", "instance_name", instance.Name, "instance_id", instance.ID)
		return params.InstanceMetadata{}, runnerErrors.ErrUnauthorized
	}

	entity, err := entityGetter.GetEntity()
	if err != nil {
		return params.InstanceMetadata{}, fmt.Errorf("failed to get entity: %w", err)
	}

	dbEntity, err := r.store.GetForgeEntity(ctx, entity.EntityType, entity.ID)
	if err != nil {
		return params.InstanceMetadata{}, fmt.Errorf("failed to get entity: %w", err)
	}

	switch dbEntity.Credentials.ForgeType {
	case params.GiteaEndpointType, params.GithubEndpointType, params.ForgejoEndpointType:
	default:
		return params.InstanceMetadata{}, runnerErrors.NewUnprocessableError("invalid forge type: %s", dbEntity.Credentials.ForgeType)
	}

	ctrlInfo := cache.ControllerInfo()
	ret := params.InstanceMetadata{
		RunnerName:            instance.Name,
		RunnerLabels:          getLabelsForInstance(instance, dbEntity.Credentials.ForgeType),
		RunnerRegistrationURL: dbEntity.ForgeURL(),
		MetadataAccess: params.MetadataServiceAccessDetails{
			CallbackURL: instance.CallbackURL,
			MetadataURL: instance.MetadataURL,
			AgentURL:    ctrlInfo.AgentURL,
		},
		ForgeType:         dbEntity.Credentials.ForgeType,
		JITEnabled:        len(instance.JitConfiguration) > 0,
		AgentMode:         dbEntity.AgentMode,
		AgentShellEnabled: enableShell,
	}

	if dbEntity.AgentMode {
		agentTool := r.getInstanceAgentTool(instance)

		// If we have tools, set agent metadata
		if agentTool != nil {
			ret.AgentTools = agentTool
			agentToken, err := r.GetAgentJWTToken(r.ctx, instance.Name)
			if err != nil {
				return params.InstanceMetadata{}, fmt.Errorf("failed to get agent token: %w", err)
			}
			ret.AgentToken = agentToken
		} else {
			// No tools available from any source, disable agent mode
			slog.WarnContext(ctx, "agent mode enabled but no tools available from any source",
				"runner_name", instance.Name, "pool_id", instance.PoolID, "sync_enabled", ctrlInfo.SyncGARMAgentTools)
			ret.AgentMode = false
		}
	}

	if len(dbEntity.Credentials.Endpoint.CACertBundle) > 0 {
		// We can add other CA bundles here as needed.
		ret.CABundle["forge_ca"] = dbEntity.Credentials.Endpoint.CACertBundle
	}

	if len(extraSpecs) > 0 {
		var specs map[string]any
		if err := json.Unmarshal(extraSpecs, &specs); err != nil {
			return params.InstanceMetadata{}, fmt.Errorf("failed to decode extra specs: %w", err)
		}
		ret.ExtraSpecs = specs
	}

	tools, err := cache.GetGithubToolsCache(dbEntity.ID)
	if err != nil {
		return params.InstanceMetadata{}, fmt.Errorf("failed to find tools: %w", err)
	}

	filtered, err := util.GetTools(instance.OSType, instance.OSArch, tools)
	if err != nil {
		return params.InstanceMetadata{}, fmt.Errorf("no tools available: %w", err)
	}
	ret.RunnerTools = filtered

	return ret, nil
}

func (r *Runner) GetRunnerInstallScript(ctx context.Context) ([]byte, error) {
	instance, err := validateInstanceState(ctx)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(
			ctx, "failed to get instance params")
		return nil, runnerErrors.ErrUnauthorized
	}

	entity, err := auth.InstanceEntity(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance entity: %w", err)
	}

	token, err := auth.InstanceAuthToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get instance token: %w", err)
	}

	var templateID uint
	var specs cloudconfig.CloudConfigSpec
	var extraSpecs json.RawMessage
	var enableShell bool
	switch {
	case instance.PoolID != "":
		pool, err := r.store.GetPoolByID(r.ctx, instance.PoolID)
		if err != nil {
			return nil, fmt.Errorf("failed to get pool for instance: %w", err)
		}
		specs, err = garmUtil.GetCloudConfigSpecFromExtraSpecs(pool.ExtraSpecs)
		if err != nil {
			return nil, fmt.Errorf("failed to extract extra specs from pool: %w", err)
		}
		extraSpecs = pool.ExtraSpecs
		templateID = pool.TemplateID
		enableShell = pool.EnableShell
	case instance.ScaleSetID > 0:
		scaleSet, err := r.store.GetScaleSetByID(r.ctx, instance.ScaleSetID)
		if err != nil {
			return nil, fmt.Errorf("failed to get scale set for instance: %w", err)
		}
		specs, err = garmUtil.GetCloudConfigSpecFromExtraSpecs(scaleSet.ExtraSpecs)
		if err != nil {
			return nil, fmt.Errorf("failed to extract extra specs from scale set: %w", err)
		}
		extraSpecs = scaleSet.ExtraSpecs
		templateID = scaleSet.TemplateID
		enableShell = scaleSet.EnableShell
	default:
		return nil, fmt.Errorf("instance is not part of a pool or scale set")
	}

	if templateID == 0 && len(specs.RunnerInstallTemplate) == 0 {
		return nil, runnerErrors.NewConflictError("pool or scale set has no template associated and no template is defined in extra_specs")
	}

	if specs.ExtraContext == nil {
		specs.ExtraContext = map[string]string{}
	}
	installCtx, err := r.getRunnerInstallTemplateContext(instance, entity, token, specs.ExtraContext)
	if err != nil {
		return nil, fmt.Errorf("failed to get runner install context: %w", err)
	}

	var extraSpecsMap map[string]any
	if extraSpecs != nil {
		if err := json.Unmarshal(extraSpecs, &extraSpecsMap); err == nil {
			if debug, ok := extraSpecsMap["enable_boot_debug"]; ok {
				installCtx.EnableBootDebug = debug.(bool)
			}
		}
	}

	proxyConfig, err := getInstanceProxyConfig(instance)
	if err != nil {
		return nil, fmt.Errorf("error resolving instance proxy: %w", err)
	}

	// Build agent context for the template so templates don't need
	// to fetch metadata and parse it with jq at runtime.
	tplCtx := templates.InstallContext{
		InstallRunnerParams: installCtx,
		HTTPProxy:           proxyConfig.HTTPProxy,
		HTTPSProxy:          proxyConfig.HTTPSProxy,
		NoProxy:             proxyConfig.NoProxy,
	}
	if entity.AgentMode {
		tplCtx.AgentMode = true
		agentTool := r.getInstanceAgentTool(instance)
		if agentTool != nil {
			tplCtx.AgentDownloadURL = agentTool.DownloadURL
			agentToken, err := r.GetAgentJWTToken(r.ctx, instance.Name)
			if err != nil {
				return nil, fmt.Errorf("failed to get agent token: %w", err)
			}
			tplCtx.AgentToken = agentToken
			controllerInfo := cache.ControllerInfo()
			tplCtx.AgentURL = controllerInfo.AgentURL
			tplCtx.AgentShell = fmt.Sprintf("%t", enableShell)
			tplCtx.ForceInsecureGARMAgent = controllerInfo.AllowInsecureGARMAgent
		} else {
			slog.WarnContext(ctx, "agent mode enabled but no tools available",
				"runner_name", instance.Name)
			tplCtx.AgentMode = false
		}
	}

	var tplBytes []byte
	if len(specs.RunnerInstallTemplate) > 0 {
		tplCtx.ExtraContext = specs.ExtraContext
		tplBytes = specs.RunnerInstallTemplate
	} else {
		template, err := r.store.GetTemplate(r.ctx, templateID)
		if err != nil {
			return nil, fmt.Errorf("failed to get template: %w", err)
		}
		tplBytes = template.Data
	}

	installScript, err := templates.RenderRunnerInstallScript(string(tplBytes), tplCtx)
	if err != nil {
		// A render failure is deterministic (the template is broken), so return
		// a bad-request rather than a generic 500 error. A 500 error is opaque
		// to the caller. The install wrapper surfaces this detail as the runner's
		// "failed" status so the instance doesn't hang in "installing" forever.
		return nil, runnerErrors.NewBadRequestError("failed to render runner install script: %s", err)
	}
	return installScript, nil
}

// getInstanceProxyConfig resolves the proxy definition set on the pool or
// scale set the instance belongs to and composes the final proxy config. An
// empty config is returned when no proxy is set. An error is returned when a
// proxy is set but cannot be resolved from the cache.
func getInstanceProxyConfig(instance params.Instance) (commonParams.ProxyConfig, error) {
	var proxyID uint
	switch {
	case instance.PoolID != "":
		if pool, ok := cache.GetPoolByID(instance.PoolID); ok {
			proxyID = pool.ProxyID
		}
	case instance.ScaleSetID > 0:
		if scaleSet, ok := cache.GetScaleSetByID(instance.ScaleSetID); ok {
			proxyID = scaleSet.ProxyID
		}
	}
	if proxyID == 0 {
		return commonParams.ProxyConfig{}, nil
	}

	proxy, ok := cache.GetProxy(proxyID)
	if !ok {
		return commonParams.ProxyConfig{}, fmt.Errorf("proxy %d set on the pool or scale set of instance %s was not found in cache", proxyID, instance.Name)
	}
	return proxy.ProxyConfig(), nil
}

// systemdEscape escapes the percent sign in values rendered into systemd
// unit files. systemd expands % as a specifier; proxy URLs carry percent
// encoded credentials.
func systemdEscape(val string) string {
	return strings.ReplaceAll(val, "%", "%%")
}

func (r *Runner) GenerateSystemdUnitFile(ctx context.Context, runAsUser string) ([]byte, error) {
	entity, err := auth.InstanceEntity(ctx)
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to get entity", "error", err)
		return nil, runnerErrors.ErrUnauthorized
	}

	instance, err := auth.InstanceParams(ctx)
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to get instance params", "error", err)
		return nil, runnerErrors.ErrUnauthorized
	}

	proxyConfig, err := getInstanceProxyConfig(instance)
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to resolve instance proxy", "error", err)
		return nil, fmt.Errorf("error resolving instance proxy: %w", err)
	}

	serviceName, err := r.getServiceNameForEntity(entity)
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to get service name", "error", err)
		return nil, fmt.Errorf("error fetching service name: %w", err)
	}

	var unitTemplate *template.Template
	switch entity.Credentials.ForgeType {
	case params.GithubEndpointType:
		unitTemplate, err = template.New("").Parse(githubSystemdUnitTemplate)
	case params.GiteaEndpointType:
		unitTemplate, err = template.New("").Parse(giteaSystemdUnitTemplate)
	case params.ForgejoEndpointType:
		unitTemplate, err = template.New("").Parse(forgejoSystemdUnitTemplate)
	default:
		slog.ErrorContext(r.ctx, "unknown forge type", "forge_type", entity.Credentials.ForgeType)
		return nil, errors.New("unknown forge type")
	}
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to parse template", "error", err)
		return nil, fmt.Errorf("error parsing template: %w", err)
	}

	if runAsUser == "" {
		runAsUser = defaults.DefaultUser
	}

	data := struct {
		ServiceName string
		RunAsUser   string
		HTTPProxy   string
		HTTPSProxy  string
		NoProxy     string
	}{
		ServiceName: serviceName,
		RunAsUser:   runAsUser,
		HTTPProxy:   systemdEscape(proxyConfig.HTTPProxy),
		HTTPSProxy:  systemdEscape(proxyConfig.HTTPSProxy),
		NoProxy:     systemdEscape(proxyConfig.NoProxy),
	}

	var unitFile bytes.Buffer
	if err := unitTemplate.Execute(&unitFile, data); err != nil {
		slog.ErrorContext(r.ctx, "failed to execute template", "error", err)
		return nil, fmt.Errorf("error executing template: %w", err)
	}
	return unitFile.Bytes(), nil
}

func (r *Runner) GetJITConfigFile(ctx context.Context, file string) ([]byte, error) {
	if !auth.InstanceHasJITConfig(ctx) {
		return nil, runnerErrors.NewNotFoundError("instance not configured for JIT")
	}

	instance, err := validateInstanceState(ctx)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(
			ctx, "failed to get instance params")
		return nil, runnerErrors.ErrUnauthorized
	}
	jitConfig := instance.JitConfiguration
	contents, ok := jitConfig[file]
	if !ok {
		return nil, runnerErrors.NewNotFoundError("could not find file %q", file)
	}

	decoded, err := base64.StdEncoding.DecodeString(contents)
	if err != nil {
		return nil, fmt.Errorf("error decoding file contents: %w", err)
	}

	return decoded, nil
}

func (r *Runner) GetInstanceGithubRegistrationToken(ctx context.Context) (string, error) {
	// Check if this instance already fetched a registration token or if it was configured using
	// the Just In Time runner feature. If we're still using the old way of configuring a runner,
	// we only allow an instance to fetch one token. If the instance fails to bootstrap after a token
	// is fetched, we reset the token fetched field when re-queueing the instance.
	if auth.InstanceTokenFetched(ctx) || auth.InstanceHasJITConfig(ctx) {
		return "", runnerErrors.ErrUnauthorized
	}

	status := auth.InstanceRunnerStatus(ctx)
	if status != params.RunnerPending && status != params.RunnerInstalling {
		return "", runnerErrors.ErrUnauthorized
	}

	instance, err := auth.InstanceParams(ctx)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(
			ctx, "failed to get instance params")
		return "", runnerErrors.ErrUnauthorized
	}

	poolMgr, err := r.getPoolManagerFromInstance(ctx, instance)
	if err != nil {
		return "", fmt.Errorf("error fetching pool manager for instance %s (%s): %w", instance.Name, instance.PoolID, err)
	}

	token, err := poolMgr.GithubRunnerRegistrationToken()
	if err != nil {
		return "", fmt.Errorf("error fetching runner token: %w", err)
	}

	tokenFetched := true
	updateParams := params.UpdateInstanceParams{
		TokenFetched: &tokenFetched,
	}

	if _, err := r.store.UpdateInstance(r.ctx, instance.Name, updateParams); err != nil {
		return "", fmt.Errorf("error setting token_fetched for instance: %w", err)
	}

	if err := r.store.AddInstanceEvent(ctx, instance.Name, params.FetchTokenEvent, params.EventInfo, "runner registration token was retrieved"); err != nil {
		return "", fmt.Errorf("error recording event: %w", err)
	}

	return token, nil
}

// GetInstanceRunnerRegistration pre-registers a runner on the forge for the
// calling instance and returns its credentials (uuid and runner token). This
// is the REST based replacement for the deprecated "register" flow, used on
// forges that support creating runners via their API (Forgejo): the instance
// configures itself with the returned uuid and runner token instead of
// registering with a registration token.
//
// Pre-registering a runner is not idempotent on the forge side (every call
// creates a new runner entry), so the result is cached per instance name and
// bootstrap retries get the same registration back.
func (r *Runner) GetInstanceRunnerRegistration(ctx context.Context) (params.RunnerRegistration, error) {
	status := auth.InstanceRunnerStatus(ctx)
	if status != params.RunnerPending && status != params.RunnerInstalling {
		return params.RunnerRegistration{}, runnerErrors.ErrUnauthorized
	}

	instance, err := auth.InstanceParams(ctx)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(
			ctx, "failed to get instance params")
		return params.RunnerRegistration{}, runnerErrors.ErrUnauthorized
	}

	r.runnerRegistrationsMux.Lock()
	defer r.runnerRegistrationsMux.Unlock()
	if registration, ok := r.runnerRegistrations[instance.Name]; ok {
		return registration, nil
	}

	poolMgr, err := r.getPoolManagerFromInstance(ctx, instance)
	if err != nil {
		return params.RunnerRegistration{}, fmt.Errorf("error fetching pool manager for instance %s (%s): %w", instance.Name, instance.PoolID, err)
	}

	registration, err := poolMgr.RegisterEntityRunner(instance.Name, "runner provisioned by GARM", true)
	if err != nil {
		return params.RunnerRegistration{}, fmt.Errorf("error pre-registering runner: %w", err)
	}

	// Cache before recording the event, so that a failing event write does
	// not make bootstrap retries pre-register a second runner.
	r.runnerRegistrations[instance.Name] = registration

	if err := r.store.AddInstanceEvent(ctx, instance.Name, params.FetchTokenEvent, params.EventInfo, "runner was pre-registered on the forge"); err != nil {
		return params.RunnerRegistration{}, fmt.Errorf("error recording event: %w", err)
	}

	return registration, nil
}

func (r *Runner) GetRootCertificateBundle(ctx context.Context) (params.CertificateBundle, error) {
	instance, err := auth.InstanceParams(ctx)
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(
			ctx, "failed to get instance params")
		return params.CertificateBundle{}, runnerErrors.ErrUnauthorized
	}

	entity, err := auth.InstanceEntity(ctx)
	if err != nil {
		slog.ErrorContext(r.ctx, "failed to get entity", "error", err)
		return params.CertificateBundle{}, runnerErrors.ErrUnauthorized
	}

	bundle, err := entity.Credentials.RootCertificateBundle()
	if err != nil {
		slog.With(slog.Any("error", err)).ErrorContext(
			ctx, "failed to get root CA bundle",
			"instance", instance.Name)
		// The root CA bundle is invalid. Return an empty bundle to the runner and log the event.
		return params.CertificateBundle{
			RootCertificates: make(map[string][]byte),
		}, nil
	}
	return bundle, nil
}

func fileObjectToGARMTool(obj params.FileObject, downloadURL string) (params.GARMAgentTool, error) {
	var version string
	var osType string
	var osArch string
	var origin string
	for _, val := range obj.Tags {
		if strings.HasPrefix(val, "version=") {
			version = val[8:]
		}
		if strings.HasPrefix(val, "os_arch=") {
			osArch = val[8:]
		}
		if strings.HasPrefix(val, "os_type=") {
			osType = val[8:]
		}
		if strings.HasPrefix(val, "origin=") {
			origin = val[7:]
		}
	}
	switch {
	case version == "":
		return params.GARMAgentTool{}, runnerErrors.NewConflictError("missing version for tools %d", obj.ID)
	case osType == "":
		return params.GARMAgentTool{}, runnerErrors.NewConflictError("missing os_type for tools %d", obj.ID)
	case osArch == "":
		return params.GARMAgentTool{}, runnerErrors.NewConflictError("missing os_arch for tools %d", obj.ID)
	}
	res := params.GARMAgentTool{
		ID:          obj.ID,
		Name:        obj.Name,
		Size:        obj.Size,
		SHA256SUM:   obj.SHA256,
		Description: obj.Description,
		CreatedAt:   obj.CreatedAt,
		UpdatedAt:   obj.UpdatedAt,
		FileType:    obj.FileType,
		OSType:      commonParams.OSType(osType),
		OSArch:      commonParams.OSArch(osArch),
		DownloadURL: downloadURL,
		Version:     version,
		Origin:      origin,
		Source:      params.ToolSourceLocal,
	}
	return res, nil
}

// GetGARMTools lists GARM agent tools available to admin users.
// When upstream is false, it lists tools from the local object store.
// When upstream is true, it lists tools from the cached upstream release JSON.
func (r *Runner) GetGARMTools(ctx context.Context, page, pageSize uint64, upstream bool) (params.GARMAgentToolsPaginatedResponse, error) {
	if !auth.IsAdmin(ctx) {
		return params.GARMAgentToolsPaginatedResponse{}, runnerErrors.ErrUnauthorized
	}

	if upstream {
		return r.getUpstreamGARMTools()
	}

	tags := []string{
		garmAgentFileTag,
	}
	metadataURL := cache.ControllerInfo().MetadataURL

	files, err := r.store.SearchFileObjectByTags(r.ctx, tags, page, pageSize)
	if err != nil {
		return params.GARMAgentToolsPaginatedResponse{}, fmt.Errorf("failed to list files: %w", err)
	}

	var tools []params.GARMAgentTool
	for _, val := range files.Results {
		objectIDAsString := fmt.Sprintf("%d", val.ID)
		downloadURL, err := url.JoinPath(metadataURL, "tools/garm-agent", objectIDAsString, "download")
		if err != nil {
			return params.GARMAgentToolsPaginatedResponse{}, fmt.Errorf("failed to construct agent tools download URL: %w", err)
		}
		res, err := fileObjectToGARMTool(val, downloadURL)
		if err != nil {
			return params.GARMAgentToolsPaginatedResponse{}, fmt.Errorf("failed parse tools object: %w", err)
		}
		tools = append(tools, res)
	}

	return params.GARMAgentToolsPaginatedResponse{
		TotalCount:   files.TotalCount,
		Pages:        files.Pages,
		CurrentPage:  files.CurrentPage,
		NextPage:     files.NextPage,
		PreviousPage: files.PreviousPage,
		Results:      tools,
	}, nil
}

// getUpstreamGARMTools returns tools from the cached upstream release JSON.
func (r *Runner) getUpstreamGARMTools() (params.GARMAgentToolsPaginatedResponse, error) {
	upstreamTools := getUpstreamToolsForGaps(nil, nil, nil)
	return params.GARMAgentToolsPaginatedResponse{
		TotalCount:  uint64(len(upstreamTools)),
		Pages:       1,
		CurrentPage: 0,
		Results:     upstreamTools,
	}, nil
}

// GetAgentGARMTools lists GARM agent tools available for an instance, filtered by
// the instance's OS type and architecture. On the last page, upstream cached tools
// are merged to fill gaps for os/arch combos not present in the local object store.
func (r *Runner) GetAgentGARMTools(ctx context.Context, page, pageSize uint64) (params.GARMAgentToolsPaginatedResponse, error) {
	instance, err := validateInstanceState(ctx)
	if err != nil {
		return params.GARMAgentToolsPaginatedResponse{}, runnerErrors.ErrUnauthorized
	}

	tags := []string{
		garmAgentFileTag,
		"os_type=" + string(instance.OSType),
		"os_arch=" + string(instance.OSArch),
	}

	files, err := r.store.SearchFileObjectByTags(r.ctx, tags, page, pageSize)
	if err != nil {
		return params.GARMAgentToolsPaginatedResponse{}, fmt.Errorf("failed to list files: %w", err)
	}

	var tools []params.GARMAgentTool
	for _, val := range files.Results {
		objectIDAsString := fmt.Sprintf("%d", val.ID)
		downloadURL, err := url.JoinPath(instance.MetadataURL, "tools/garm-agent", objectIDAsString, "download")
		if err != nil {
			return params.GARMAgentToolsPaginatedResponse{}, fmt.Errorf("failed to construct agent tools download URL: %w", err)
		}
		res, err := fileObjectToGARMTool(val, downloadURL)
		if err != nil {
			return params.GARMAgentToolsPaginatedResponse{}, fmt.Errorf("failed parse tools object: %w", err)
		}
		tools = append(tools, res)
	}

	// On the last page, merge upstream cached tools that fill gaps
	// (os/arch combos not present in the object store).
	if files.NextPage == nil {
		upstreamTools := getUpstreamToolsForGaps(tools, &instance.OSType, &instance.OSArch)
		tools = append(tools, upstreamTools...)
	}

	return params.GARMAgentToolsPaginatedResponse{
		TotalCount:   files.TotalCount,
		Pages:        files.Pages,
		CurrentPage:  files.CurrentPage,
		NextPage:     files.NextPage,
		PreviousPage: files.PreviousPage,
		Results:      tools,
	}, nil
}

func (r *Runner) ShowGARMTools(ctx context.Context, toolsID uint) (params.GARMAgentTool, error) {
	instance, err := validateInstanceState(ctx)
	if err != nil {
		if !auth.IsAdmin(ctx) {
			return params.GARMAgentTool{}, runnerErrors.ErrUnauthorized
		}
	}

	tools, err := r.store.GetFileObject(r.ctx, toolsID)
	if err != nil {
		return params.GARMAgentTool{}, fmt.Errorf("failed to list files: %w", err)
	}

	var version string
	var osType string
	var osArch string
	var origin string
	var category string
	for _, val := range tools.Tags {
		if strings.HasPrefix(val, "version=") {
			version = val[8:]
		}
		if strings.HasPrefix(val, "os_arch=") {
			osArch = val[8:]
		}
		if strings.HasPrefix(val, "os_type=") {
			osType = val[8:]
		}
		if strings.HasPrefix(val, "origin=") {
			origin = val[7:]
		}
		if strings.HasPrefix(val, "category=") {
			category = val[9:]
		}
	}
	if category != "garm-agent" {
		slog.InfoContext(ctx, "selected object is not marked as garm-agent", "object_id", toolsID, "instance", instance.Name)
		return params.GARMAgentTool{}, runnerErrors.ErrUnauthorized
	}
	if osType != string(instance.OSType) {
		return params.GARMAgentTool{}, runnerErrors.NewBadRequestError("requested tools OS type (%s) does not match instance OS type (%s)", osType, instance.OSType)
	}
	if osArch != string(instance.OSArch) {
		return params.GARMAgentTool{}, runnerErrors.NewBadRequestError("requested tools OS arch (%s) does not match instance OS arch (%s)", osArch, instance.OSArch)
	}
	agentIDAsString := fmt.Sprintf("%d", tools.ID)
	downloadURL, err := url.JoinPath(instance.MetadataURL, "tools/garm-agent", agentIDAsString, "download")
	if err != nil {
		return params.GARMAgentTool{}, fmt.Errorf("failed to construct agent tools download URL: %w", err)
	}
	res := params.GARMAgentTool{
		ID:          tools.ID,
		Name:        tools.Name,
		Size:        tools.Size,
		SHA256SUM:   tools.SHA256,
		Description: tools.Description,
		CreatedAt:   tools.CreatedAt,
		UpdatedAt:   tools.UpdatedAt,
		FileType:    tools.FileType,
		OSType:      commonParams.OSType(osType),
		OSArch:      commonParams.OSArch(osArch),
		DownloadURL: downloadURL,
		Origin:      origin,
	}
	if version != "" {
		res.Version = version
	}
	return res, nil
}

func (r *Runner) GetGARMToolsReadHandler(ctx context.Context, toolsID uint) (io.ReadCloser, error) {
	toolsDetails, err := r.ShowGARMTools(ctx, toolsID)
	if err != nil {
		return nil, fmt.Errorf("failed to validate tools request: %w", err)
	}

	readCloser, err := r.store.OpenFileObjectContent(ctx, toolsDetails.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to open file object: %w", err)
	}
	return readCloser, nil
}
