// Copyright 2026 Cloudbase Solutions SRL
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

package scaleset

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/go-github/v84/github"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/cloudbase/garm/cache"
	dbCommon "github.com/cloudbase/garm/database/common"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common/mocks"
)

type recreateStore struct {
	dbCommon.Store
	scaleSetID    int
	lastMessageID int64
}

func (s *recreateStore) UpdateEntityScaleSet(_ context.Context, _ params.ForgeEntity, _ uint, param params.UpdateScaleSetParams, _ func(old, newSet params.ScaleSet) error) (params.ScaleSet, error) {
	s.scaleSetID = param.ScaleSetID
	return params.ScaleSet{}, nil
}

func (s *recreateStore) SetScaleSetLastMessageID(_ context.Context, _ uint, lastMessageID int64) error {
	s.lastMessageID = lastMessageID
	return nil
}

// A scale set that is missing in GitHub is recreated when the worker starts.
// The message IDs of the old one mean nothing to the new one, so the listener
// must not start polling from there.
func TestListenerStartsFromScratchAfterScaleSetIsRecreated(t *testing.T) {
	srv := httptest.NewServer(nil)
	defer srv.Close()
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/actions/runner-registration":
			fmt.Fprintf(w, `{"url": %q, "token": "actions-token"}`, srv.URL)
		case r.Method == http.MethodGet:
			fmt.Fprint(w, `{"count": 0, "value": []}`)
		default:
			fmt.Fprint(w, `{"id": 2, "name": "test"}`)
		}
	})
	baseURL, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	const orgID = "5a4c4e3f-5b0f-4a0b-9d0b-6f3d1f1f0c01"
	ghCli := mocks.NewGithubClient(t)
	ghCli.On("GetEntity").Return(params.ForgeEntity{})
	ghCli.On("GithubBaseURL").Return(baseURL)
	ghCli.On("GetEntityRunnerGroupIDByName", mock.Anything, mock.Anything).Return(int64(1), nil)
	ghCli.On("CreateEntityRegistrationToken", mock.Anything).Return(&github.RegistrationToken{
		Token:     github.Ptr("token"),
		ExpiresAt: &github.Timestamp{Time: time.Now().Add(time.Hour)},
	}, nil, nil)
	cache.SetGithubClient(orgID, ghCli)
	defer cache.DeleteGithubClient(orgID)

	store := &recreateStore{lastMessageID: 42}
	w := &Worker{
		ctx:   context.Background(),
		store: store,
		scaleSet: params.ScaleSet{
			ID:            1,
			ScaleSetID:    1,
			Name:          "test",
			OrgID:         orgID,
			LastMessageID: 42,
		},
	}
	require.NoError(t, w.ensureScaleSetInGitHub())

	require.Equal(t, 2, store.scaleSetID)
	require.Zero(t, store.lastMessageID)
	require.Equal(t, 2, w.scaleSet.ScaleSetID)
	require.Zero(t, newListener(w.ctx, w).lastMessageID)
}
