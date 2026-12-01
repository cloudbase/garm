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
	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/params"
)

func (r *Runner) ListForgejoCredentials(ctx context.Context) ([]params.ForgeCredentials, error) {
	if !auth.IsAdmin(ctx) {
		return nil, runnerErrors.ErrUnauthorized
	}

	// Get the credentials from the store. The cache is always updated after the database successfully
	// commits the transaction that created/updated the credentials.
	creds, err := r.store.ListForgejoCredentials(ctx)
	if err != nil {
		return nil, fmt.Errorf("error fetching forgejo credentials: %w", err)
	}
	return creds, nil
}

func (r *Runner) CreateForgejoCredentials(ctx context.Context, param params.CreateForgejoCredentialsParams) (params.ForgeCredentials, error) {
	if !auth.IsAdmin(ctx) {
		return params.ForgeCredentials{}, runnerErrors.ErrUnauthorized
	}

	if err := param.Validate(); err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error failed to validate forgejo credentials params: %w", err)
	}

	creds, err := r.store.CreateForgejoCredentials(ctx, param)
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error failed to create forgejo credentials: %w", err)
	}

	return creds, nil
}

func (r *Runner) GetForgejoCredentials(ctx context.Context, id uint) (params.ForgeCredentials, error) {
	if !auth.IsAdmin(ctx) {
		return params.ForgeCredentials{}, runnerErrors.ErrUnauthorized
	}

	creds, err := r.store.GetForgejoCredentials(ctx, id, true)
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error failed to get forgejo credentials: %w", err)
	}

	return creds, nil
}

func (r *Runner) DeleteForgejoCredentials(ctx context.Context, id uint) error {
	if !auth.IsAdmin(ctx) {
		return runnerErrors.ErrUnauthorized
	}

	if err := r.store.DeleteForgejoCredentials(ctx, id); err != nil {
		return fmt.Errorf("error failed to delete forgejo credentials: %w", err)
	}

	return nil
}

func (r *Runner) UpdateForgejoCredentials(ctx context.Context, id uint, param params.UpdateForgejoCredentialsParams) (params.ForgeCredentials, error) {
	if !auth.IsAdmin(ctx) {
		return params.ForgeCredentials{}, runnerErrors.ErrUnauthorized
	}

	if err := param.Validate(); err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error failed to validate forgejo credentials params: %w", err)
	}

	newCreds, err := r.store.UpdateForgejoCredentials(ctx, id, param)
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error failed to update forgejo credentials: %w", err)
	}

	return newCreds, nil
}
