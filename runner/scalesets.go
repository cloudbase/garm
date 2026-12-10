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
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"strings"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/util/appdefaults"
	"github.com/cloudbase/garm/util/github"
	"github.com/cloudbase/garm/util/github/scalesets"
)

func (r *Runner) ListAllScaleSets(ctx context.Context) ([]params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return []params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}

	scalesets, err := r.store.ListAllScaleSets(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching pools: %w", err)
	}
	return scalesets, nil
}

func (r *Runner) GetScaleSetByID(ctx context.Context, scaleSet uint) (params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}

	set, err := r.store.GetScaleSetByID(ctx, scaleSet)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error fetching scale set: %w", err)
	}
	return set, nil
}

// ListAllScaleSetJobs lists the whole scale set job ledger. Used by the
// metrics collector, the API serves the filtered and paginated variant.
func (r *Runner) ListAllScaleSetJobs(ctx context.Context) ([]params.ScaleSetJob, error) {
	if !auth.IsAdmin(ctx) {
		return nil, runnerErrors.ErrUnauthorized
	}

	jobs, err := r.store.ListAllScaleSetJobs(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching scale set jobs: %w", err)
	}
	return jobs, nil
}

// ListScaleSetJobs lists the jobs handled by scale sets, filtered and
// paginated. A zero scaleSetID lists jobs across all scale sets.
func (r *Runner) ListScaleSetJobs(ctx context.Context, scaleSetID uint, filter params.ListJobsFilter) (params.ScaleSetJobsPaginatedResponse, error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSetJobsPaginatedResponse{}, runnerErrors.ErrUnauthorized
	}

	jobs, err := r.store.ListScaleSetJobsPaginated(ctx, scaleSetID, filter)
	if err != nil {
		return params.ScaleSetJobsPaginatedResponse{}, fmt.Errorf("error fetching scale set jobs: %w", err)
	}
	return jobs, nil
}

func (r *Runner) DeleteScaleSetByID(ctx context.Context, scaleSetID uint, bypassGHErrors bool) error {
	if !auth.IsAdmin(ctx) {
		return runnerErrors.ErrUnauthorized
	}

	scaleSet, err := r.store.GetScaleSetByID(ctx, scaleSetID)
	if err != nil {
		if !errors.Is(err, runnerErrors.ErrNotFound) {
			return fmt.Errorf("error fetching scale set: %w", err)
		}
		return nil
	}

	if len(scaleSet.Instances) > 0 {
		return runnerErrors.NewBadRequestError("scale set has runners")
	}

	if scaleSet.Enabled {
		return runnerErrors.NewBadRequestError("scale set is enabled; disable it first")
	}

	paramEntity, err := scaleSet.GetEntity()
	if err != nil {
		return fmt.Errorf("error getting entity: %w", err)
	}

	entity, err := r.store.GetForgeEntity(ctx, paramEntity.EntityType, paramEntity.ID)
	if err != nil {
		return fmt.Errorf("error getting entity: %w", err)
	}

	ghCli, err := github.Client(ctx, entity)
	if err != nil {
		return fmt.Errorf("error creating github client: %w", err)
	}

	scalesetCli, err := scalesets.NewClient(ghCli)
	if err != nil {
		return fmt.Errorf("error getting scaleset client: %w", err)
	}

	slog.DebugContext(ctx, "deleting scale set", "scale_set_id", scaleSet.ScaleSetID)
	if err := scalesetCli.DeleteRunnerScaleSet(ctx, scaleSet.ScaleSetID); err != nil {
		if !errors.Is(err, runnerErrors.ErrNotFound) && !bypassGHErrors {
			slog.With(slog.Any("error", err)).ErrorContext(ctx, "failed to delete scale set from github")
			return fmt.Errorf("error deleting scale set from github: %w", err)
		}
		slog.With(slog.Any("error", err)).WarnContext(ctx, "removing scale set despite github error", "scale_set_id", scaleSet.ScaleSetID)
	}
	if err := r.store.DeleteScaleSetByID(ctx, scaleSetID); err != nil {
		return fmt.Errorf("error deleting scale set: %w", err)
	}
	return nil
}

func (r *Runner) UpdateScaleSetByID(ctx context.Context, scaleSetID uint, param params.UpdateScaleSetParams) (params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}

	scaleSet, err := r.store.GetScaleSetByID(ctx, scaleSetID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error fetching scale set: %w", err)
	}

	maxRunners := scaleSet.MaxRunners
	minIdleRunners := scaleSet.MinIdleRunners

	if param.MaxRunners != nil {
		maxRunners = *param.MaxRunners
	}
	if param.MinIdleRunners != nil {
		minIdleRunners = *param.MinIdleRunners
	}

	if param.RunnerBootstrapTimeout != nil && *param.RunnerBootstrapTimeout == 0 {
		return params.ScaleSet{}, runnerErrors.NewBadRequestError("runner_bootstrap_timeout cannot be 0")
	}

	if minIdleRunners > maxRunners {
		return params.ScaleSet{}, runnerErrors.NewBadRequestError("min_idle_runners cannot be larger than max_runners")
	}

	paramEntity, err := scaleSet.GetEntity()
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting entity: %w", err)
	}

	entity, err := r.store.GetForgeEntity(ctx, paramEntity.EntityType, paramEntity.ID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting entity: %w", err)
	}

	if param.TemplateID != nil {
		osType := param.OSType
		if osType == "" {
			osType = scaleSet.OSType
		}
		template, err := r.findTemplate(ctx, entity, osType, param.TemplateID)
		if err != nil {
			return params.ScaleSet{}, fmt.Errorf("failed to find suitable template: %w", err)
		}
		param.TemplateID = &template.ID
	}

	ghCli, err := github.Client(ctx, entity)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating github client: %w", err)
	}

	scalesetCli, err := scalesets.NewClient(ghCli)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting scaleset client: %w", err)
	}

	callback := func(old, newSet params.ScaleSet) error {
		updateParams := scalesets.ScaleSetUpdate{}
		if old.GitHubRunnerGroup != newSet.GitHubRunnerGroup {
			runnerGroup, err := scalesetCli.GetRunnerGroupByName(ctx, newSet.GitHubRunnerGroup)
			if err != nil {
				return fmt.Errorf("error fetching runner group from github: %w", err)
			}
			updateParams.RunnerGroupID = runnerGroup.ID
		}

		if old.DisableUpdate != newSet.DisableUpdate {
			updateParams.RunnerSetting = &scalesets.RunnerSettingPatch{DisableUpdate: newSet.DisableUpdate}
		}

		if old.Name != newSet.Name {
			return renameGitHubScaleSet(ctx, scalesetCli, old, newSet, updateParams)
		}
		if updateParams.RunnerGroupID != 0 || updateParams.RunnerSetting != nil {
			_, err := scalesetCli.UpdateRunnerScaleSet(ctx, newSet.ScaleSetID, updateParams)
			if err != nil {
				return fmt.Errorf("failed to update scaleset in github: %w", err)
			}
		}
		return nil
	}

	newScaleSet, err := r.store.UpdateEntityScaleSet(ctx, entity, scaleSetID, param, callback)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error updating pool: %w", err)
	}
	return newScaleSet, nil
}

// renameGitHubScaleSet binds the update to the existing remote ID. The
// caller's open store transaction rolls back when the remote state is uncertain.
func renameGitHubScaleSet(ctx context.Context, cli *scalesets.ScaleSetClient, old, next params.ScaleSet, update scalesets.ScaleSetUpdate) error {
	if old.ID == 0 || old.ID != next.ID || old.ScaleSetID <= 0 || old.ScaleSetID != next.ScaleSetID {
		return fmt.Errorf("cannot rename a scale set with inconsistent identity")
	}
	if strings.EqualFold(old.Name, next.Name) {
		return runnerErrors.NewBadRequestError("case-only scale set rename is ambiguous")
	}
	// Tags are create-time configuration. Reuse the same label derivation
	// for both names so an explicitly configured old-name tag is retained.
	routing := params.CreateScaleSetParams{Name: old.Name, Labels: make([]string, 0, len(old.Tags))}
	for _, tag := range old.Tags {
		routing.Labels = append(routing.Labels, tag.Name)
	}
	oldLabels, err := scaleSetLabelTypes(routing.GitHubLabels())
	if err != nil {
		return fmt.Errorf("invalid existing scale set labels: %w", err)
	}
	routing.Name = next.Name
	update.Labels = routing.GitHubLabels()
	expectedLabels, err := scaleSetLabelTypes(update.Labels)
	if err != nil {
		return fmt.Errorf("invalid requested scale set labels: %w", err)
	}
	update.Name = next.Name

	before, err := cli.GetRunnerScaleSetByID(ctx, old.ScaleSetID)
	if err != nil {
		return fmt.Errorf("failed to read GitHub scale set before rename: %w", err)
	}
	if before.ID != old.ScaleSetID || before.Name != old.Name || before.RunnerGroupID <= 0 ||
		!matchesScaleSetLabels(oldLabels, before.Labels) {
		return fmt.Errorf("GitHub scale set identity or labels differ from existing configuration; reconcile before renaming")
	}

	// Copy the verification state before issuing PATCH. Labels are compared
	// with a separate, validated map. Statistics and job URLs are not settings.
	expected := params.RunnerScaleSet{
		ID: before.ID, Name: next.Name, RunnerGroupID: before.RunnerGroupID,
		RunnerSetting: before.RunnerSetting,
	}
	if before.Enabled != nil {
		enabled := *before.Enabled
		expected.Enabled = &enabled
	}
	if update.RunnerGroupID != 0 {
		expected.RunnerGroupID = update.RunnerGroupID
	}
	if update.RunnerSetting != nil {
		expected.RunnerSetting.DisableUpdate = update.RunnerSetting.DisableUpdate
	}

	response, patchErr := cli.UpdateRunnerScaleSet(ctx, old.ScaleSetID, update)
	observed, getErr := cli.GetRunnerScaleSetByID(ctx, old.ScaleSetID)
	if getErr != nil {
		return fmt.Errorf("scale set rename outcome unverified: %w", errors.Join(patchErr, getErr))
	}
	if !matchesScaleSetRename(expected, expectedLabels, observed) {
		return errors.Join(patchErr, errors.New("scale set rename was not confirmed by an independent GitHub read"))
	}
	if patchErr == nil && !matchesScaleSetRename(expected, expectedLabels, response) {
		return fmt.Errorf("scale set rename PATCH response disagrees with independently verified state; reconcile before retrying")
	}
	// A lost or undecodable PATCH response can still be resolved without
	// another write when an independent read confirms the full planned state.
	return nil
}

func scaleSetLabelTypes(labels []params.Label) (map[string]string, error) {
	if len(labels) == 0 {
		return nil, fmt.Errorf("scale set labels are missing or empty")
	}
	types := make(map[string]string, len(labels))
	folded := make(map[string]bool, len(labels))
	for _, label := range labels {
		key := strings.ToLower(label.Name)
		if label.Name == "" || strings.TrimSpace(label.Name) != label.Name || label.Type != "System" || folded[key] {
			return nil, fmt.Errorf("invalid label name, type, or duplicate")
		}
		types[label.Name] = label.Type
		folded[key] = true
	}
	return types, nil
}

func matchesScaleSetLabels(expected map[string]string, labels []params.Label) bool {
	actual, err := scaleSetLabelTypes(labels)
	return err == nil && maps.Equal(expected, actual)
}

func matchesScaleSetRename(expected params.RunnerScaleSet, labels map[string]string, actual params.RunnerScaleSet) bool {
	return expected.ID == actual.ID && expected.Name == actual.Name &&
		expected.RunnerGroupID == actual.RunnerGroupID && expected.RunnerSetting == actual.RunnerSetting &&
		reflect.DeepEqual(expected.Enabled, actual.Enabled) && matchesScaleSetLabels(labels, actual.Labels)
}

func (r *Runner) CreateEntityScaleSet(ctx context.Context, entityType params.ForgeEntityType, entityID string, param params.CreateScaleSetParams) (scaleSetRet params.ScaleSet, err error) {
	if !auth.IsAdmin(ctx) {
		return params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}

	if param.RunnerBootstrapTimeout == 0 {
		param.RunnerBootstrapTimeout = appdefaults.DefaultRunnerBootstrapTimeout
	}

	if param.GitHubRunnerGroup == "" {
		param.GitHubRunnerGroup = "Default"
	}

	entity, err := r.store.GetForgeEntity(ctx, entityType, entityID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting entity: %w", err)
	}

	if entity.Credentials.ForgeType != params.GithubEndpointType {
		return params.ScaleSet{}, runnerErrors.NewBadRequestError("scale sets are only supported for github entities")
	}

	template, err := r.findTemplate(ctx, entity, param.OSType, param.TemplateID)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("failed to find suitable template: %w", err)
	}

	param.TemplateID = &template.ID

	ghCli, err := github.Client(ctx, entity)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating github client: %w", err)
	}

	scalesetCli, err := scalesets.NewClient(ghCli)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error getting scaleset client: %w", err)
	}

	runnerGroupID, err := ghCli.GetEntityRunnerGroupIDByName(ctx, param.GitHubRunnerGroup)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("failed to get github runner group for entity %s: %w", entity.ID, err)
	}

	createParam := &params.RunnerScaleSet{
		Name:          param.Name,
		RunnerGroupID: runnerGroupID,
		Labels:        param.GitHubLabels(),
		RunnerSetting: params.RunnerSetting{
			Ephemeral:     true,
			DisableUpdate: param.DisableUpdate,
		},
		Enabled: &param.Enabled,
	}

	runnerScaleSet, err := scalesetCli.CreateRunnerScaleSet(ctx, createParam)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating runner scale set: %w", err)
	}

	defer func() {
		if err != nil {
			if innerErr := scalesetCli.DeleteRunnerScaleSet(ctx, runnerScaleSet.ID); innerErr != nil {
				slog.With(slog.Any("error", innerErr)).ErrorContext(ctx, "failed to cleanup scale set")
			}
		}
	}()
	param.ScaleSetID = runnerScaleSet.ID

	scaleSet, err := r.store.CreateEntityScaleSet(ctx, entity, param)
	if err != nil {
		return params.ScaleSet{}, fmt.Errorf("error creating scale set: %w", err)
	}

	return scaleSet, nil
}

func (r *Runner) ListScaleSetInstances(ctx context.Context, scalesetID uint, outdatedOnly bool) ([]params.Instance, error) {
	if !auth.IsAdmin(ctx) {
		return nil, runnerErrors.ErrUnauthorized
	}

	instances, err := r.store.ListScaleSetInstances(ctx, scalesetID, outdatedOnly)
	if err != nil {
		return []params.Instance{}, fmt.Errorf("error fetching instances: %w", err)
	}
	return instances, nil
}

func (r *Runner) ListEntityScaleSets(ctx context.Context, entityType params.ForgeEntityType, entityID string) ([]params.ScaleSet, error) {
	if !auth.IsAdmin(ctx) {
		return []params.ScaleSet{}, runnerErrors.ErrUnauthorized
	}
	entity := params.ForgeEntity{
		ID:         entityID,
		EntityType: entityType,
	}
	scaleSets, err := r.store.ListEntityScaleSets(ctx, entity)
	if err != nil {
		return nil, fmt.Errorf("error fetching scale sets: %w", err)
	}
	return scaleSets, nil
}
