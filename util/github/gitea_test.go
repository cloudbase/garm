// Copyright 2026 Cloudbase Solutions SRL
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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v84/github"
	"github.com/stretchr/testify/require"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/params"
)

// newGiteaTestClient returns a client for a Gitea entity of the given
// type, backed by a server that answers every request with the given status
// and body. The path of the last request is stored in gotPath.
func newGiteaTestClient(t *testing.T, entityType params.ForgeEntityType, status int, body string, gotPath *string) *githubClient {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*gotPath = r.Method + " " + r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	ghClient, err := withGiteaURLs(github.NewClient(srv.Client()), srv.URL)
	require.NoError(t, err)

	return &githubClient{
		org:  ghClient.Organizations,
		repo: ghClient.Repositories,
		cli:  ghClient,
		entity: params.ForgeEntity{
			EntityType: entityType,
			Owner:      "test-org",
			Name:       "test-repo",
			Credentials: params.ForgeCredentials{
				ForgeType: params.GiteaEndpointType,
			},
		},
	}
}

func TestCreateGiteaEntityHook(t *testing.T) {
	hook := &github.Hook{
		Active: github.Ptr(true),
		Events: []string{"workflow_job"},
		Config: &github.HookConfig{
			ContentType: github.Ptr("json"),
			URL:         github.Ptr("https://garm.example.com/webhooks"),
		},
	}

	tests := []struct {
		name       string
		entityType params.ForgeEntityType
		path       string
	}{
		{name: "repository", entityType: params.ForgeEntityTypeRepository, path: "POST /api/v1/repos/test-org/test-repo/hooks"},
		{name: "organization", entityType: params.ForgeEntityTypeOrganization, path: "POST /api/v1/orgs/test-org/hooks"},
		{name: "instance", entityType: params.ForgeEntityTypeInstance, path: "POST /api/v1/admin/hooks"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotPath string
			g := newGiteaTestClient(t, tt.entityType, http.StatusCreated, `{"id": 42, "active": true}`, &gotPath)

			ret, err := g.CreateEntityHook(context.Background(), hook)
			require.NoError(t, err)
			require.Equal(t, tt.path, gotPath)
			require.Equal(t, int64(42), ret.GetID())
			require.True(t, ret.GetActive())
		})
	}
}

func TestCreateGiteaEntityHookMapsStatuses(t *testing.T) {
	tests := []struct {
		name   string
		status int
		target error
	}{
		{name: "not found", status: http.StatusNotFound, target: runnerErrors.ErrNotFound},
		{name: "unauthorized", status: http.StatusUnauthorized, target: runnerErrors.ErrUnauthorized},
		{name: "forbidden", status: http.StatusForbidden, target: runnerErrors.ErrForbidden},
		{name: "unprocessable", status: http.StatusUnprocessableEntity, target: runnerErrors.ErrBadRequest},
	}

	for _, entityType := range []params.ForgeEntityType{
		params.ForgeEntityTypeRepository,
		params.ForgeEntityTypeOrganization,
		params.ForgeEntityTypeInstance,
	} {
		for _, tt := range tests {
			t.Run(string(entityType)+" "+tt.name, func(t *testing.T) {
				var gotPath string
				g := newGiteaTestClient(t, entityType, tt.status, `{"message": "boom"}`, &gotPath)

				ret, err := g.CreateEntityHook(context.Background(), &github.Hook{})
				require.ErrorIs(t, err, tt.target)
				require.Nil(t, ret)
			})
		}
	}
}

func TestGetGiteaInstanceHook(t *testing.T) {
	var gotPath string
	g := newGiteaTestClient(t, params.ForgeEntityTypeInstance, http.StatusOK, `{"id": 42}`, &gotPath)

	ret, err := g.GetEntityHook(context.Background(), 42)
	require.NoError(t, err)
	require.Equal(t, "GET /api/v1/admin/hooks/42", gotPath)
	require.Equal(t, int64(42), ret.GetID())
}
