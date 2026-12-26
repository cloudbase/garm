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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-github/v84/github"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/cloudbase/garm/cache"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common/mocks"
)

func TestScaleSetClientIsReused(t *testing.T) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte("secret"))
	require.NoError(t, err)

	var registrations, requests atomic.Int32
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/actions/runner-registration" {
			registrations.Add(1)
			fmt.Fprintf(w, `{"url": %q, "token": %q}`, srv.URL, token)
			return
		}
		requests.Add(1)
		fmt.Fprint(w, `{"count": 0, "value": []}`)
	})
	srv.Start()
	defer srv.Close()
	baseURL, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	newGithubClient := func() *mocks.GithubClient {
		ghCli := mocks.NewGithubClient(t)
		ghCli.On("GetEntity").Return(params.ForgeEntity{})
		ghCli.On("GithubBaseURL").Return(baseURL)
		ghCli.On("CreateEntityRegistrationToken", mock.Anything).Return(&github.RegistrationToken{
			Token:     github.Ptr("token"),
			ExpiresAt: &github.Timestamp{Time: time.Now().Add(time.Hour)},
		}, nil, nil)
		return ghCli
	}

	const orgID = "5a4c4e3f-5b0f-4a0b-9d0b-6f3d1f1f0c02"
	cache.SetGithubClient(orgID, newGithubClient())
	defer cache.DeleteGithubClient(orgID)
	w := &Worker{scaleSet: params.ScaleSet{OrgID: orgID}}

	list := func() {
		cli, err := w.GetScaleSetClient()
		if err == nil {
			_, err = cli.ListRunnerScaleSets(context.Background())
		}
		if err != nil {
			t.Error(err)
		}
	}

	var wg sync.WaitGroup
	for range 10 {
		wg.Go(list)
	}
	wg.Wait()
	require.EqualValues(t, 10, requests.Load())
	require.EqualValues(t, 1, registrations.Load())

	// The entity worker installs a new client when the credentials change.
	// The old token must not outlive them.
	cache.SetGithubClient(orgID, newGithubClient())
	list()
	list()
	require.EqualValues(t, 2, registrations.Load())
}
