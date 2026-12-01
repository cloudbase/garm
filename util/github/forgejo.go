// Copyright 2025 Cloudbase Solutions SRL
//
//	Licensed under the Apache License, Version 2.0 (the "License"); you may
//	not use this file except in compliance with the License. You may obtain
//	a copy of the License at
//
//	     http://www.apache.org/licenses/LICENSE-2.0
//
//	Unless required by applicable law or agreed to in writing, software
//	distributed under the License is distributed on an "AS IS" BASIS, WITHOUT
//	WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied. See the
//	License for the specific language governing permissions and limitations
//	under the License.

package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/go-github/v84/github"

	"github.com/cloudbase/garm/params"
)

// This file implements the forge specific bits of the Forgejo forge: hook
// management, runner registration and runner bookkeeping.

type createForgejoHookOptions struct {
	Type                string            `json:"type"`
	Config              map[string]string `json:"config"`
	Events              []string          `json:"events"`
	BranchFilter        string            `json:"branch_filter"`
	Active              bool              `json:"active"`
	AuthorizationHeader string            `json:"authorization_header"`
}

// forgejoHookEvents maps the generic events requested by the caller onto the
// Forgejo event names. Forgejo has no GitHub style "workflow_job" event
// carrying queued/in_progress/completed actions; it sends one event per job
// transition (workflow_job_waiting, workflow_job_running, ...). Note that an
// empty events list in CreateHookOption defaults to ["push"] on the Forgejo
// side, so the events must always be listed explicitly.
func forgejoHookEvents(events []string) []string {
	out := []string{}
	for _, ev := range events {
		switch {
		case ev == "workflow_job":
			out = append(out, params.ForgejoWorkflowJobEvents...)
		case strings.HasPrefix(ev, "workflow_job_"):
			out = append(out, ev)
		}
	}
	if len(out) == 0 {
		return params.ForgejoWorkflowJobEvents
	}
	return out
}

func (g *githubClient) createForgejoRepoHook(ctx context.Context, owner, name string, hook *github.Hook) (ret *github.Hook, err error) {
	u := fmt.Sprintf("repos/%v/%v/hooks", owner, name)
	createOpts := &createForgejoHookOptions{
		Type:         "forgejo",
		Events:       forgejoHookEvents(hook.Events),
		Active:       hook.GetActive(),
		BranchFilter: "*",
		Config: map[string]string{
			"content_type": hook.GetConfig().GetContentType(),
			"url":          hook.GetConfig().GetURL(),
			"http_method":  "post",
			"secret":       hook.GetConfig().GetSecret(),
		},
	}

	req, err := g.cli.NewRequest(http.MethodPost, u, createOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to construct request: %w", err)
	}

	hook = new(github.Hook)
	_, err = g.cli.Do(ctx, req, hook)
	if err != nil {
		return nil, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return hook, nil
}

func (g *githubClient) createForgejoOrgHook(ctx context.Context, owner string, hook *github.Hook) (ret *github.Hook, err error) {
	u := fmt.Sprintf("orgs/%v/hooks", owner)
	createOpts := &createForgejoHookOptions{
		Type:         "forgejo",
		Events:       forgejoHookEvents(hook.Events),
		Active:       hook.GetActive(),
		BranchFilter: "*",
		Config: map[string]string{
			"content_type": hook.GetConfig().GetContentType(),
			"url":          hook.GetConfig().GetURL(),
			"http_method":  "post",
			"secret":       hook.GetConfig().GetSecret(),
		},
	}

	req, err := g.cli.NewRequest(http.MethodPost, u, createOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to construct request: %w", err)
	}

	hook = new(github.Hook)
	_, err = g.cli.Do(ctx, req, hook)
	if err != nil {
		return nil, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return hook, nil
}

func (g *githubClient) createForgejoInstanceHook(ctx context.Context, hook *github.Hook) (ret *github.Hook, err error) {
	u := instanceHooksAPIPath
	createOpts := &createForgejoHookOptions{
		Type:         "forgejo",
		Events:       forgejoHookEvents(hook.Events),
		Active:       hook.GetActive(),
		BranchFilter: "*",
		Config: map[string]string{
			"content_type":      hook.GetConfig().GetContentType(),
			"url":               hook.GetConfig().GetURL(),
			"http_method":       "post",
			"secret":            hook.GetConfig().GetSecret(),
			"is_system_webhook": "true",
		},
	}

	req, err := g.cli.NewRequest(http.MethodPost, u, createOpts)
	if err != nil {
		return nil, fmt.Errorf("failed to construct request: %w", err)
	}

	hook = new(github.Hook)
	_, err = g.cli.Do(ctx, req, hook)
	if err != nil {
		return nil, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return hook, nil
}

func (g *githubClient) listForgejoInstanceHooks(ctx context.Context, opts *github.ListOptions) ([]*github.Hook, *github.Response, error) {
	u := instanceHooksAPIPath
	if opts != nil {
		u = fmt.Sprintf("%s?page=%d&limit=%d", u, opts.Page, opts.PerPage)
	}

	req, err := g.cli.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to construct request: %w", err)
	}

	var hooks []*github.Hook
	resp, err := g.cli.Do(ctx, req, &hooks)
	if err != nil {
		return nil, resp, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return hooks, resp, nil
}

func (g *githubClient) getForgejoInstanceHook(ctx context.Context, id int64) (*github.Hook, error) {
	u := fmt.Sprintf("%s/%d", instanceHooksAPIPath, id)

	req, err := g.cli.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to construct request: %w", err)
	}

	hook := new(github.Hook)
	_, err = g.cli.Do(ctx, req, hook)
	if err != nil {
		return nil, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return hook, nil
}

func (g *githubClient) deleteForgejoInstanceHook(ctx context.Context, id int64) (*github.Response, error) {
	u := fmt.Sprintf("%s/%d", instanceHooksAPIPath, id)

	req, err := g.cli.NewRequest(http.MethodDelete, u, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to construct request: %w", err)
	}

	resp, err := g.cli.Do(ctx, req, nil)
	if err != nil {
		return resp, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return resp, nil
}

// registerForgejoEntityRunner pre-registers a runner on a Forgejo forge via
// the REST API (POST /{level}/actions/runners) and returns the runner
// credentials. This is the supported alternative to the deprecated
// "forgejo-runner register" command: the instance only needs the returned
// uuid and runner token to configure itself (server.connections).
func (g *githubClient) RegisterEntityRunner(ctx context.Context, name, description string, ephemeral bool) (params.RunnerRegistration, error) {
	if g.entity.Credentials.ForgeType != params.ForgejoEndpointType {
		return params.RunnerRegistration{}, errors.New("runner pre-registration is only supported on forgejo")
	}

	var u string
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		u = fmt.Sprintf("repos/%v/%v/actions/runners", g.entity.Owner, g.entity.Name)
	case params.ForgeEntityTypeOrganization:
		u = fmt.Sprintf("orgs/%v/actions/runners", g.entity.Owner)
	case params.ForgeEntityTypeInstance:
		u = instanceRunnersAPIPath
	default:
		return params.RunnerRegistration{}, errors.New("invalid entity type")
	}

	createOpts := struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Ephemeral   bool   `json:"ephemeral"`
	}{
		Name:        name,
		Description: description,
		Ephemeral:   ephemeral,
	}

	req, err := g.cli.NewRequest(http.MethodPost, u, &createOpts)
	if err != nil {
		return params.RunnerRegistration{}, fmt.Errorf("failed to construct request: %w", err)
	}

	ret := new(struct {
		ID    int64  `json:"id"`
		UUID  string `json:"uuid"`
		Token string `json:"token"`
	})
	resp, err := g.cli.Do(ctx, req, ret)
	if err != nil {
		return params.RunnerRegistration{}, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	if resp.StatusCode != http.StatusCreated {
		return params.RunnerRegistration{}, fmt.Errorf("unexpected status %d pre-registering runner at %s", resp.StatusCode, req.URL.String())
	}

	return params.RunnerRegistration{
		ID:        ret.ID,
		UUID:      ret.UUID,
		Token:     ret.Token,
		Ephemeral: ephemeral,
		Name:      name,
	}, nil
}

// createForgejoRegistrationToken fetches a runner registration token from a
// Forgejo forge. Unlike GitHub (which uses POST), Forgejo exposes this
// endpoint as a GET returning {"token": "..."}.
func (g *githubClient) createForgejoRegistrationToken(ctx context.Context) (*github.RegistrationToken, *github.Response, error) {
	var u string
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		u = fmt.Sprintf("repos/%v/%v/actions/runners/registration-token", g.entity.Owner, g.entity.Name)
	case params.ForgeEntityTypeOrganization:
		u = fmt.Sprintf("orgs/%v/actions/runners/registration-token", g.entity.Owner)
	case params.ForgeEntityTypeInstance:
		u = instanceRunnersAPIPath + "/registration-token"
	default:
		return nil, nil, errors.New("invalid entity type")
	}

	req, err := g.cli.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to construct request: %w", err)
	}

	token := new(github.RegistrationToken)
	resp, err := g.cli.Do(ctx, req, token)
	if err != nil {
		return nil, resp, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return token, resp, nil
}

func (g *githubClient) listForgejoInstanceRunners(ctx context.Context, opts *github.ListRunnersOptions) (*github.Runners, *github.Response, error) {
	u := instanceRunnersAPIPath
	if opts != nil {
		u = fmt.Sprintf("%s?page=%d&limit=%d", u, opts.Page, opts.PerPage)
	}

	req, err := g.cli.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to construct request: %w", err)
	}

	runners := new(github.Runners)
	resp, err := g.cli.Do(ctx, req, runners)
	if err != nil {
		return nil, resp, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return runners, resp, nil
}

func (g *githubClient) removeForgejoInstanceRunner(ctx context.Context, runnerID int64) (*github.Response, error) {
	u := fmt.Sprintf("%s/%d", instanceRunnersAPIPath, runnerID)

	req, err := g.cli.NewRequest(http.MethodDelete, u, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to construct request: %w", err)
	}

	resp, err := g.cli.Do(ctx, req, nil)
	if err != nil {
		return resp, fmt.Errorf("request failed for %s: %w", req.URL.String(), err)
	}
	return resp, nil
}

func (g *githubClient) createForgejoEntityHook(ctx context.Context, hook *github.Hook) (ret *github.Hook, err error) {
	g.recordOp("CreateHook")
	defer func() {
		if err != nil {
			g.recordOpFailure("CreateHook")
		}
	}()
	switch g.entity.EntityType {
	case params.ForgeEntityTypeRepository:
		ret, err = g.createForgejoRepoHook(ctx, g.entity.Owner, g.entity.Name, hook)
	case params.ForgeEntityTypeOrganization:
		ret, err = g.createForgejoOrgHook(ctx, g.entity.Owner, hook)
	case params.ForgeEntityTypeInstance:
		ret, err = g.createForgejoInstanceHook(ctx, hook)
	default:
		return nil, errors.New("invalid entity type")
	}
	err = parseError(nil, err)
	return ret, err
}

func withForgejoURLs(client *github.Client, apiBaseURL string) (*github.Client, error) {
	if client == nil {
		return nil, errors.New("client is nil")
	}

	if apiBaseURL == "" {
		return nil, errors.New("invalid forgejo URLs")
	}

	parsedBaseURL, err := url.ParseRequestURI(apiBaseURL)
	if err != nil {
		return nil, fmt.Errorf("error parsing forgejo base URL: %w", err)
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
