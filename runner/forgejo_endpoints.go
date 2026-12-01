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
	"fmt"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm-provider-common/util"
	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/params"
)

func (r *Runner) CreateForgejoEndpoint(ctx context.Context, param params.CreateForgejoEndpointParams) (params.ForgeEndpoint, error) {
	if !auth.IsAdmin(ctx) {
		return params.ForgeEndpoint{}, runnerErrors.ErrUnauthorized
	}

	if len(param.CACertBundle) > 0 {
		// deduplicate before storing.
		sanitized, err := util.SanitizeCABundle(param.CACertBundle)
		if err != nil {
			return params.ForgeEndpoint{}, fmt.Errorf("failed to sanitize CA bundle: %w", err)
		}
		param.CACertBundle = sanitized
	}

	if err := param.Validate(); err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("failed to validate forgejo endpoint params: %w", err)
	}

	ep, err := r.store.CreateForgejoEndpoint(ctx, param)
	if err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("failed to create forgejo endpoint: %w", err)
	}

	return ep, nil
}

func (r *Runner) GetForgejoEndpoint(ctx context.Context, name string) (params.ForgeEndpoint, error) {
	if !auth.IsAdmin(ctx) {
		return params.ForgeEndpoint{}, runnerErrors.ErrUnauthorized
	}
	endpoint, err := r.store.GetForgejoEndpoint(ctx, name)
	if err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("failed to get forgejo endpoint: %w", err)
	}

	return endpoint, nil
}

func (r *Runner) DeleteForgejoEndpoint(ctx context.Context, name string) error {
	if !auth.IsAdmin(ctx) {
		return runnerErrors.ErrUnauthorized
	}

	err := r.store.DeleteForgejoEndpoint(ctx, name)
	if err != nil {
		return fmt.Errorf("failed to delete forgejo endpoint: %w", err)
	}

	return nil
}

func (r *Runner) UpdateForgejoEndpoint(ctx context.Context, name string, param params.UpdateForgejoEndpointParams) (params.ForgeEndpoint, error) {
	if !auth.IsAdmin(ctx) {
		return params.ForgeEndpoint{}, runnerErrors.ErrUnauthorized
	}

	if len(param.CACertBundle) > 0 {
		// deduplicate before storing.
		sanitized, err := util.SanitizeCABundle(param.CACertBundle)
		if err != nil {
			return params.ForgeEndpoint{}, fmt.Errorf("failed to sanitize CA bundle: %w", err)
		}
		param.CACertBundle = sanitized
	}

	if err := param.Validate(); err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("failed to validate forgejo endpoint params: %w", err)
	}

	newEp, err := r.store.UpdateForgejoEndpoint(ctx, name, param)
	if err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("failed to update forgejo endpoint: %w", err)
	}
	return newEp, nil
}

func (r *Runner) ListForgejoEndpoints(ctx context.Context) ([]params.ForgeEndpoint, error) {
	if !auth.IsAdmin(ctx) {
		return nil, runnerErrors.ErrUnauthorized
	}

	endpoints, err := r.store.ListForgejoEndpoints(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list forgejo endpoints: %w", err)
	}

	return endpoints, nil
}
