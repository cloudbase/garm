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
	"encoding/base64"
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

type wakeStore struct {
	dbCommon.Store
	created chan string
}

func (s *wakeStore) ControllerInfo(context.Context) (params.ControllerInfo, error) {
	return params.ControllerInfo{}, nil
}

func (s *wakeStore) CreateScaleSetInstance(_ context.Context, _ uint, param params.CreateInstanceParams) (params.Instance, error) {
	s.created <- param.Name
	return params.Instance{ID: param.Name, Name: param.Name, Status: param.Status, RunnerStatus: param.RunnerStatus}, nil
}

func TestScaleUpDoesNotWaitForTheTick(t *testing.T) {
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/actions/runner-registration" {
			fmt.Fprintf(w, `{"url": %q, "token": "actions-token"}`, srv.URL)
			return
		}
		fmt.Fprintf(w, `{"runner": {"id": 1}, "encodedJITConfig": %q}`, base64.StdEncoding.EncodeToString([]byte("{}")))
	})
	srv.Start()
	defer srv.Close()
	baseURL, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	ghCli := mocks.NewGithubClient(t)
	ghCli.On("GetEntity").Return(params.ForgeEntity{})
	ghCli.On("GithubBaseURL").Return(baseURL)
	ghCli.On("CreateEntityRegistrationToken", mock.Anything).Return(&github.RegistrationToken{
		Token:     github.Ptr("token"),
		ExpiresAt: &github.Timestamp{Time: time.Now().Add(time.Hour)},
	}, nil, nil)

	const orgID = "5a4c4e3f-5b0f-4a0b-9d0b-6f3d1f1f0c03"
	cache.SetGithubClient(orgID, ghCli)
	defer cache.DeleteGithubClient(orgID)
	cache.SetGithubToolsCache(params.ForgeEntity{ID: orgID}, nil)
	defer cache.DeleteGithubToolsCache(orgID)

	scaleSet := params.ScaleSet{ID: 1, ScaleSetID: 1, OrgID: orgID, Enabled: true, MaxRunners: 5}
	store := &wakeStore{created: make(chan string, 5)}
	w := &Worker{
		ctx:         context.Background(),
		store:       store,
		scaleSet:    scaleSet,
		runners:     map[string]params.Instance{},
		quit:        make(chan struct{}),
		autoScaleCh: make(chan struct{}, 1),
	}
	defer close(w.quit)
	go w.handleAutoScale()

	// The first tick is 5 seconds away. By now the loop is waiting for it.
	time.Sleep(1200 * time.Millisecond)
	scaleSet.DesiredRunnerCount = 2
	w.handleScaleSetEvent(dbCommon.ChangePayload{Operation: dbCommon.UpdateOperation, Payload: scaleSet})

	for range 2 {
		select {
		case <-store.created:
		case <-time.After(2 * time.Second):
			t.Fatal("no runner was created before the next tick")
		}
	}

	// A second event for the same count must not create more.
	w.handleScaleSetEvent(dbCommon.ChangePayload{Operation: dbCommon.UpdateOperation, Payload: scaleSet})
	select {
	case <-store.created:
		t.Fatal("created more runners than desired")
	case <-time.After(1500 * time.Millisecond):
	}
}
