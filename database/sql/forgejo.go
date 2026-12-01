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

package sql

import (
	"context"
	"errors"
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/auth"
	"github.com/cloudbase/garm/database/common"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/util/appdefaults"
)

var (
	_ common.ForgejoEndpointStore    = &sqlDatabase{}
	_ common.ForgejoCredentialsStore = &sqlDatabase{}
)

func (s *sqlDatabase) CreateForgejoEndpoint(ctx context.Context, param params.CreateForgejoEndpointParams) (ghEndpoint params.ForgeEndpoint, err error) {
	if param.ToolsMetadataURL == "" {
		param.ToolsMetadataURL = appdefaults.ForgejoRunnerReleasesURL
	}
	defer func() {
		if err == nil {
			s.sendNotify(common.GithubEndpointEntityType, common.CreateOperation, ghEndpoint)
		}
	}()
	var endpoint GithubEndpoint
	err = s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("LOWER(name) = LOWER(?)", param.Name).First(&endpoint).Error; err == nil {
			return fmt.Errorf("forgejo endpoint already exists: %w", runnerErrors.ErrDuplicateEntity)
		}
		endpoint = GithubEndpoint{
			Name:             param.Name,
			Description:      param.Description,
			APIBaseURL:       param.APIBaseURL,
			BaseURL:          param.BaseURL,
			CACertBundle:     param.CACertBundle,
			EndpointType:     params.ForgejoEndpointType,
			ToolsMetadataURL: param.ToolsMetadataURL,
		}
		if param.UseInternalToolsMetadata != nil {
			endpoint.UseInternalToolsMetadata = *param.UseInternalToolsMetadata
		}

		if err := tx.Create(&endpoint).Error; err != nil {
			return fmt.Errorf("error creating forgejo endpoint: %w", err)
		}
		return nil
	})
	if err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("error creating forgejo endpoint: %w", err)
	}
	ghEndpoint, err = s.sqlToCommonGithubEndpoint(endpoint)
	if err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("error converting forgejo endpoint: %w", err)
	}
	return ghEndpoint, nil
}

func (s *sqlDatabase) ListForgejoEndpoints(ctx context.Context) ([]params.ForgeEndpoint, error) {
	var endpoints []GithubEndpoint
	err := s.conn.WithContext(ctx).Where("endpoint_type = ?", params.ForgejoEndpointType).Find(&endpoints).Error
	if err != nil {
		return nil, fmt.Errorf("error fetching forgejo endpoints: %w", err)
	}

	var ret []params.ForgeEndpoint
	for _, ep := range endpoints {
		commonEp, err := s.sqlToCommonGithubEndpoint(ep)
		if err != nil {
			return nil, fmt.Errorf("error converting forgejo endpoint: %w", err)
		}
		ret = append(ret, commonEp)
	}
	return ret, nil
}

func (s *sqlDatabase) UpdateForgejoEndpoint(ctx context.Context, name string, param params.UpdateForgejoEndpointParams) (ghEndpoint params.ForgeEndpoint, err error) {
	var rowsAffected int64
	defer func() {
		if err == nil && rowsAffected > 0 {
			s.sendNotify(common.GithubEndpointEntityType, common.UpdateOperation, ghEndpoint)
		}
	}()
	var endpoint GithubEndpoint
	err = s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("LOWER(name) = LOWER(?) and endpoint_type = ?", name, params.ForgejoEndpointType).First(&endpoint).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return runnerErrors.NewNotFoundError("forgejo endpoint %q not found", name)
			}
			return fmt.Errorf("error fetching forgejo endpoint: %w", err)
		}

		var credsCount int64
		if err := tx.Model(&ForgejoCredentials{}).Where("endpoint_name = ?", endpoint.Name).Count(&credsCount).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("error fetching forgejo credentials: %w", err)
			}
		}

		updates := make(map[string]interface{})

		if param.APIBaseURL != nil && *param.APIBaseURL != endpoint.APIBaseURL {
			updates["api_base_url"] = *param.APIBaseURL
		}

		if param.BaseURL != nil && *param.BaseURL != endpoint.BaseURL {
			updates["base_url"] = *param.BaseURL
		}

		if param.CACertBundle != nil && string(param.CACertBundle) != string(endpoint.CACertBundle) {
			updates["ca_cert_bundle"] = param.CACertBundle
		}

		if param.Description != nil && *param.Description != endpoint.Description {
			updates["description"] = *param.Description
		}
		if param.UseInternalToolsMetadata != nil && *param.UseInternalToolsMetadata != endpoint.UseInternalToolsMetadata {
			updates["use_internal_tools_metadata"] = *param.UseInternalToolsMetadata
		}
		if param.ToolsMetadataURL != "" && param.ToolsMetadataURL != endpoint.ToolsMetadataURL {
			updates["tools_metadata_url"] = param.ToolsMetadataURL
		}

		if credsCount > 0 {
			if _, hasAPIBaseURL := updates["api_base_url"]; hasAPIBaseURL {
				return runnerErrors.NewBadRequestError("cannot update endpoint URLs with existing credentials")
			}
			if _, hasBaseURL := updates["base_url"]; hasBaseURL {
				return runnerErrors.NewBadRequestError("cannot update endpoint URLs with existing credentials")
			}
		}

		if len(updates) > 0 {
			result := tx.Model(&endpoint).Updates(updates)
			if result.Error != nil {
				return fmt.Errorf("error updating forgejo endpoint: %w", result.Error)
			}
			rowsAffected = result.RowsAffected
		}

		return nil
	})
	if err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("error updating forgejo endpoint: %w", err)
	}
	ghEndpoint, err = s.sqlToCommonGithubEndpoint(endpoint)
	if err != nil {
		return params.ForgeEndpoint{}, fmt.Errorf("error converting forgejo endpoint: %w", err)
	}
	return ghEndpoint, nil
}

func (s *sqlDatabase) GetForgejoEndpoint(ctx context.Context, name string) (params.ForgeEndpoint, error) {
	var endpoint GithubEndpoint
	err := s.conn.WithContext(ctx).Where("LOWER(name) = LOWER(?) and endpoint_type = ?", name, params.ForgejoEndpointType).First(&endpoint).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return params.ForgeEndpoint{}, runnerErrors.NewNotFoundError("forgejo endpoint %q not found", name)
		}
		return params.ForgeEndpoint{}, fmt.Errorf("error fetching forgejo endpoint: %w", err)
	}

	return s.sqlToCommonGithubEndpoint(endpoint)
}

func (s *sqlDatabase) DeleteForgejoEndpoint(ctx context.Context, name string) (err error) {
	defer func() {
		if err == nil {
			s.sendNotify(common.GithubEndpointEntityType, common.DeleteOperation, params.ForgeEndpoint{Name: name})
		}
	}()
	err = s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var endpoint GithubEndpoint
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("LOWER(name) = LOWER(?) and endpoint_type = ?", name, params.ForgejoEndpointType).First(&endpoint).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return fmt.Errorf("error fetching forgejo endpoint: %w", err)
		}

		var credsCount int64
		if err := tx.Model(&ForgejoCredentials{}).Where("endpoint_name = ?", endpoint.Name).Count(&credsCount).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("error fetching forgejo credentials: %w", err)
			}
		}

		var repoCnt int64
		if err := tx.Model(&Repository{}).Where("endpoint_name = ?", endpoint.Name).Count(&repoCnt).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("error fetching forgejo repositories: %w", err)
			}
		}

		var orgCnt int64
		if err := tx.Model(&Organization{}).Where("endpoint_name = ?", endpoint.Name).Count(&orgCnt).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("error fetching forgejo organizations: %w", err)
			}
		}

		if credsCount > 0 || repoCnt > 0 || orgCnt > 0 {
			return runnerErrors.NewBadRequestError("cannot delete endpoint with associated entities")
		}

		if err := tx.Unscoped().Delete(&endpoint).Error; err != nil {
			return fmt.Errorf("error deleting forgejo endpoint: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("error deleting forgejo endpoint: %w", err)
	}
	return nil
}

func (s *sqlDatabase) CreateForgejoCredentials(ctx context.Context, param params.CreateForgejoCredentialsParams) (fgCreds params.ForgeCredentials, err error) {
	userID, err := getUIDFromContext(ctx)
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error creating forgejo credentials: %w", err)
	}
	if param.Endpoint == "" {
		return params.ForgeCredentials{}, runnerErrors.NewBadRequestError("endpoint name is required")
	}

	defer func() {
		if err == nil {
			s.sendNotify(common.ForgejoCredentialsEntityType, common.CreateOperation, fgCreds)
		}
	}()
	var creds ForgejoCredentials
	err = s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var endpoint GithubEndpoint
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("LOWER(name) = LOWER(?) and endpoint_type = ?", param.Endpoint, params.ForgejoEndpointType).First(&endpoint).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return runnerErrors.NewNotFoundError("forgejo endpoint %q not found", param.Endpoint)
			}
			return fmt.Errorf("error fetching forgejo endpoint: %w", err)
		}

		if err := tx.Where("LOWER(name) = LOWER(?) and user_id = ?", param.Name, userID).First(&creds).Error; err == nil {
			return fmt.Errorf("forgejo credentials already exists: %w", runnerErrors.ErrDuplicateEntity)
		}

		var data []byte
		var err error
		switch param.AuthType {
		case params.ForgeAuthTypePAT:
			data, err = s.marshalAndSeal(param.PAT)
		default:
			return runnerErrors.NewBadRequestError("invalid auth type %q", param.AuthType)
		}
		if err != nil {
			return fmt.Errorf("error marshaling and sealing credentials: %w", err)
		}

		creds = ForgejoCredentials{
			Name:         param.Name,
			Description:  param.Description,
			EndpointName: &endpoint.Name,
			AuthType:     param.AuthType,
			Payload:      data,
			UserID:       &userID,
		}

		if err := tx.Create(&creds).Error; err != nil {
			return fmt.Errorf("error creating forgejo credentials: %w", err)
		}
		// Skip making an extra query.
		creds.Endpoint = endpoint

		return nil
	})
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error creating forgejo credentials: %w", err)
	}
	fgCreds, err = s.sqlForgejoToCommonForgeCredentials(creds)
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error converting forgejo credentials: %w", err)
	}
	return fgCreds, nil
}

func (s *sqlDatabase) getForgejoCredentialsByName(ctx context.Context, tx *gorm.DB, name string, detailed bool) (ForgejoCredentials, error) {
	tx = tx.WithContext(ctx)
	var creds ForgejoCredentials
	q := tx.Preload("Endpoint")

	if detailed {
		q = q.
			Preload("Repositories").
			Preload("Organizations").
			Preload("Repositories.ForgejoCredentials").
			Preload("Organizations.ForgejoCredentials").
			Preload("Repositories.Credentials").
			Preload("Organizations.Credentials")
	}

	userID, err := getUIDFromContext(ctx)
	if err != nil {
		return ForgejoCredentials{}, fmt.Errorf("error fetching forgejo credentials: %w", err)
	}
	q = q.Where("user_id = ?", userID)

	err = q.Where("LOWER(name) = LOWER(?)", name).First(&creds).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ForgejoCredentials{}, runnerErrors.NewNotFoundError("forgejo credentials %q not found", name)
		}
		return ForgejoCredentials{}, fmt.Errorf("error fetching forgejo credentials: %w", err)
	}

	return creds, nil
}

func (s *sqlDatabase) GetForgejoCredentialsByName(ctx context.Context, name string, detailed bool) (params.ForgeCredentials, error) {
	creds, err := s.getForgejoCredentialsByName(ctx, s.conn, name, detailed)
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error fetching forgejo credentials: %w", err)
	}

	return s.sqlForgejoToCommonForgeCredentials(creds)
}

func (s *sqlDatabase) GetForgejoCredentials(ctx context.Context, id uint, detailed bool) (params.ForgeCredentials, error) {
	var creds ForgejoCredentials
	q := s.conn.WithContext(ctx).Preload("Endpoint")

	if detailed {
		q = q.
			Preload("Repositories").
			Preload("Organizations").
			Preload("Repositories.ForgejoCredentials").
			Preload("Organizations.ForgejoCredentials").
			Preload("Repositories.Credentials").
			Preload("Organizations.Credentials")
	}

	if !auth.IsAdmin(ctx) {
		userID, err := getUIDFromContext(ctx)
		if err != nil {
			return params.ForgeCredentials{}, fmt.Errorf("error fetching forgejo credentials: %w", err)
		}
		q = q.Where("user_id = ?", userID)
	}

	err := q.Where("id = ?", id).First(&creds).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return params.ForgeCredentials{}, runnerErrors.NewNotFoundError("forgejo credentials not found")
		}
		return params.ForgeCredentials{}, fmt.Errorf("error fetching forgejo credentials: %w", err)
	}

	return s.sqlForgejoToCommonForgeCredentials(creds)
}

func (s *sqlDatabase) ListForgejoCredentials(ctx context.Context) ([]params.ForgeCredentials, error) {
	q := s.conn.WithContext(ctx).Preload("Endpoint")
	if !auth.IsAdmin(ctx) {
		userID, err := getUIDFromContext(ctx)
		if err != nil {
			return nil, fmt.Errorf("error fetching forgejo credentials: %w", err)
		}
		q = q.Where("user_id = ?", userID)
	}

	var creds []ForgejoCredentials
	err := q.Preload("Endpoint").Find(&creds).Error
	if err != nil {
		return nil, fmt.Errorf("error fetching forgejo credentials: %w", err)
	}

	var ret []params.ForgeCredentials
	for _, c := range creds {
		commonCreds, err := s.sqlForgejoToCommonForgeCredentials(c)
		if err != nil {
			return nil, fmt.Errorf("error converting forgejo credentials: %w", err)
		}
		ret = append(ret, commonCreds)
	}
	return ret, nil
}

func (s *sqlDatabase) UpdateForgejoCredentials(ctx context.Context, id uint, param params.UpdateForgejoCredentialsParams) (fgCreds params.ForgeCredentials, err error) {
	var rowsAffected int64
	defer func() {
		if err == nil && rowsAffected > 0 {
			s.sendNotify(common.ForgejoCredentialsEntityType, common.UpdateOperation, fgCreds)
		}
	}()
	var creds ForgejoCredentials
	err = s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Endpoint")
		if !auth.IsAdmin(ctx) {
			userID, err := getUIDFromContext(ctx)
			if err != nil {
				return fmt.Errorf("error updating forgejo credentials: %w", err)
			}
			q = q.Where("user_id = ?", userID)
		}

		if err := q.Where("id = ?", id).First(&creds).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return runnerErrors.NewNotFoundError("forgejo credentials not found")
			}
			return fmt.Errorf("error fetching forgejo credentials: %w", err)
		}

		updates := make(map[string]interface{})

		if param.Name != nil && *param.Name != creds.Name {
			updates["name"] = *param.Name
		}
		if param.Description != nil && *param.Description != creds.Description {
			updates["description"] = *param.Description
		}

		var data []byte
		var err error
		switch creds.AuthType {
		case params.ForgeAuthTypePAT:
			if param.PAT != nil {
				data, err = s.marshalAndSeal(param.PAT)
			}
		default:
			return runnerErrors.NewBadRequestError("invalid auth type %q", creds.AuthType)
		}

		if err != nil {
			return fmt.Errorf("error marshaling and sealing credentials: %w", err)
		}
		if len(data) > 0 {
			updates["payload"] = data
		}

		if len(updates) > 0 {
			result := tx.Model(&creds).Omit("Endpoint", "User", "Repositories", "Organizations").Updates(updates)
			if result.Error != nil {
				return fmt.Errorf("error updating forgejo credentials: %w", result.Error)
			}
			rowsAffected = result.RowsAffected
		}
		return nil
	})
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error updating forgejo credentials: %w", err)
	}

	fgCreds, err = s.sqlForgejoToCommonForgeCredentials(creds)
	if err != nil {
		return params.ForgeCredentials{}, fmt.Errorf("error converting forgejo credentials: %w", err)
	}
	return fgCreds, nil
}

func (s *sqlDatabase) DeleteForgejoCredentials(ctx context.Context, id uint) (err error) {
	var creds ForgejoCredentials
	defer func() {
		if err == nil {
			if creds.ID == 0 || creds.Name == "" {
				return
			}
			s.sendNotify(common.ForgejoCredentialsEntityType, common.DeleteOperation, params.ForgeCredentials{ID: creds.ID, Name: creds.Name, ForgeType: params.ForgejoEndpointType})
		}
	}()
	err = s.conn.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).
			Preload("Repositories").
			Preload("Organizations").
			Preload("ForgeInstances")
		if !auth.IsAdmin(ctx) {
			userID, err := getUIDFromContext(ctx)
			if err != nil {
				return fmt.Errorf("error deleting forgejo credentials: %w", err)
			}
			q = q.Where("user_id = ?", userID)
		}

		err := q.First(&creds).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return fmt.Errorf("error fetching forgejo credentials: %w", err)
		}

		if len(creds.Repositories) > 0 {
			return runnerErrors.NewBadRequestError("cannot delete credentials with repositories")
		}
		if len(creds.Organizations) > 0 {
			return runnerErrors.NewBadRequestError("cannot delete credentials with organizations")
		}
		if len(creds.ForgeInstances) > 0 {
			return runnerErrors.NewBadRequestError("cannot delete credentials with forge instances")
		}
		if err := tx.Unscoped().Delete(&creds).Error; err != nil {
			return fmt.Errorf("error deleting forgejo credentials: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("error deleting forgejo credentials: %w", err)
	}
	return nil
}
