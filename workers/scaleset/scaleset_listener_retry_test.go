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
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-github/v84/github"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common/mocks"
	"github.com/cloudbase/garm/util/github/scalesets"
)

type retryHelper struct {
	scaleSetHelper
	client        *scalesets.ScaleSetClient
	lastMessageID atomic.Int64
}

func (h *retryHelper) GetScaleSet() params.ScaleSet { return params.ScaleSet{ID: 1, ScaleSetID: 1} }
func (h *retryHelper) Owner() string                { return "test" }
func (h *retryHelper) GetScaleSetClient() (*scalesets.ScaleSetClient, error) {
	return h.client, nil
}
func (h *retryHelper) HandleJobsAvailable([]params.ScaleSetJobMessage) error { return nil }
func (h *retryHelper) SetDesiredRunnerCount(int) error                       { return nil }
func (h *retryHelper) SetLastMessageID(id int64) error {
	h.lastMessageID.Store(id)
	return nil
}

// startRetryListener starts a listener against a broker that keeps returning
// the same message until it is processed. Acquiring its job fails the first
// "failures" times. The returned counter holds the number of attempts.
func startRetryListener(t *testing.T, failures int32) (*scaleSetListener, *retryHelper, *atomic.Int32) {
	t.Helper()

	var attempts atomic.Int32
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/actions/runner-registration":
			fmt.Fprintf(w, `{"url": %q, "token": "actions-token"}`, srv.URL)
		case r.URL.Path == "/queue" && r.URL.Query().Get("lastMessageId") == "":
			fmt.Fprint(w, `{"messageId": 7, "messageType": "RunnerScaleSetJobMessages", "statistics": {},
				"body": "[{\"messageType\": \"JobAvailable\", \"runnerRequestId\": 1}]"}`)
		case r.URL.Path == "/queue":
			<-r.Context().Done()
		case r.URL.Path == "/_apis/runtime/runnerscalesets/1/acquirejobs":
			if attempts.Add(1) <= failures {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprint(w, `{"count": 1, "value": [1]}`)
		case r.Method == http.MethodPost:
			fmt.Fprintf(w, `{"sessionId": "5a4c4e3f-5b0f-4a0b-9d0b-6f3d1f1f0c01", "runnerScaleSet": {"id": 1},
				"messageQueueUrl": "%s/queue", "messageQueueAccessToken": "queue-token"}`, srv.URL)
		}
	})
	srv.Start()
	t.Cleanup(srv.Close)
	baseURL, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	ghCli := mocks.NewGithubClient(t)
	ghCli.On("GetEntity").Return(params.ForgeEntity{})
	ghCli.On("GithubBaseURL").Return(baseURL)
	ghCli.On("CreateEntityRegistrationToken", mock.Anything).Return(&github.RegistrationToken{
		Token:     github.Ptr("token"),
		ExpiresAt: &github.Timestamp{Time: time.Now().Add(time.Hour)},
	}, nil, nil)
	client, err := scalesets.NewClient(ghCli)
	require.NoError(t, err)

	helper := &retryHelper{client: client}
	listener := newListener(context.Background(), helper)
	require.NoError(t, listener.Start())
	t.Cleanup(func() { _ = listener.Stop() })
	return listener, helper, &attempts
}

func TestListenerWaitsBeforeRetryingMessage(t *testing.T) {
	listener, helper, attempts := startRetryListener(t, 1000000)

	time.Sleep(messageRetryMinDelay / 2)
	require.EqualValues(t, 1, attempts.Load())
	require.Zero(t, helper.lastMessageID.Load())

	// Stopping must not wait for the delay to elapse.
	exited := listener.Wait()
	require.NoError(t, listener.Stop())
	select {
	case <-exited:
	case <-time.After(messageRetryMinDelay / 4):
		t.Fatal("listener did not stop while waiting to retry")
	}
}

func TestListenerProcessesMessageAfterRetry(t *testing.T) {
	_, helper, attempts := startRetryListener(t, 1)

	require.Eventually(t, func() bool { return helper.lastMessageID.Load() == 7 }, 10*time.Second, 10*time.Millisecond)
	require.EqualValues(t, 2, attempts.Load())
}
