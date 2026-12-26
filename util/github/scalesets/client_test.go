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

package scalesets

import (
	"context"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/go-github/v84/github"
	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/params"
	"github.com/cloudbase/garm/runner/common/mocks"
)

func githubClientWithCABundle(t *testing.T, caBundle []byte) *mocks.GithubClient {
	t.Helper()
	cli := mocks.NewGithubClient(t)
	cli.On("GetEntity").Return(params.ForgeEntity{
		Credentials: params.ForgeCredentials{
			CABundle: caBundle,
		},
	}).Maybe()
	return cli
}

func TestNewClientOwnsTransport(t *testing.T) {
	scaleSetCli, err := NewClient(githubClientWithCABundle(t, nil))
	require.NoError(t, err)

	transport, ok := scaleSetCli.httpClient.Transport.(*http.Transport)
	require.True(t, ok, "expected an owned *http.Transport, not the default")
	require.Same(t, transport, scaleSetCli.longPollClient.Transport, "both clients must share one connection pool")

	require.NotNil(t, transport.HTTP2, "HTTP/2 health checks must be configured")
	require.Positive(t, transport.HTTP2.SendPingTimeout, "health check pings must be enabled")
	require.NotNil(t, transport.TLSClientConfig)
	require.Nil(t, transport.TLSClientConfig.RootCAs, "no CA bundle means the system trust store")

	require.Equal(t, requestTimeout, scaleSetCli.httpClient.Timeout)
	require.Equal(t, longPollRequestTimeout, scaleSetCli.longPollClient.Timeout)
}

func TestNewClientRejectsBadCABundle(t *testing.T) {
	_, err := NewClient(githubClientWithCABundle(t, []byte("not a pem")))
	require.ErrorContains(t, err, "failed to parse CA cert")
}

func TestClientTrustsCredentialCA(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	caBundle := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: srv.Certificate().Raw,
	})

	// The server's CA lives only in the credentials bundle, not in the
	// system trust store. The client built from the credentials connects.
	scaleSetCli, err := NewClient(githubClientWithCABundle(t, caBundle))
	require.NoError(t, err)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	resp, err := scaleSetCli.Do(req)
	require.NoError(t, err)
	resp.Body.Close()

	// A client without the bundle must refuse the connection instead of
	// silently trusting an unknown CA.
	noCACli, err := NewClient(githubClientWithCABundle(t, nil))
	require.NoError(t, err)
	req, err = http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	require.NoError(t, err)
	_, err = noCACli.Do(req) //nolint:bodyclose // the request must fail before a body exists
	require.ErrorContains(t, err, "certificate")
}

// doAgainstStatus dispatches one request through ScaleSetClient.Do against
// a server that answers with the given status and body.
func doAgainstStatus(t *testing.T, status int, body string) error {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, srv.URL, nil)
	require.NoError(t, err)

	cli := &ScaleSetClient{httpClient: srv.Client()}
	resp, err := cli.Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	return err
}

func TestDoDistinguishesRefusals(t *testing.T) {
	// Only a 401 means the credentials were rejected. 403 also covers
	// secondary rate limits and SSO enforcement.
	err := doAgainstStatus(t, http.StatusUnauthorized, "bad credentials")
	require.ErrorIs(t, err, runnerErrors.ErrUnauthorized)
	require.NotErrorIs(t, err, runnerErrors.ErrForbidden)
	require.ErrorContains(t, err, "bad credentials")

	err = doAgainstStatus(t, http.StatusForbidden, "secondary rate limit")
	require.ErrorIs(t, err, runnerErrors.ErrForbidden)
	require.NotErrorIs(t, err, runnerErrors.ErrUnauthorized)
	require.ErrorContains(t, err, "secondary rate limit")
}

func TestDoMapsOtherStatuses(t *testing.T) {
	tests := []struct {
		name   string
		status int
		target error
	}{
		{name: "not found", status: http.StatusNotFound, target: runnerErrors.ErrNotFound},
		{name: "bad request", status: http.StatusBadRequest, target: runnerErrors.ErrBadRequest},
		{name: "conflict", status: http.StatusConflict, target: &runnerErrors.ConflictError{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := doAgainstStatus(t, tt.status, "detail")
			require.ErrorIs(t, err, tt.target)
			require.NotErrorIs(t, err, runnerErrors.ErrUnauthorized)
			require.NotErrorIs(t, err, runnerErrors.ErrForbidden)
		})
	}

	require.NoError(t, doAgainstStatus(t, http.StatusOK, "ok"))
}

func TestDeleteMessageSessionAlreadyGone(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)

	expiresAt := time.Now().Add(time.Hour)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}).SignedString([]byte("test"))
	require.NoError(t, err)
	cli := &ScaleSetClient{
		ghCli:      githubClientWithCABundle(t, nil),
		httpClient: srv.Client(),
		runnerRegistrationToken: &github.RegistrationToken{
			ExpiresAt: &github.Timestamp{Time: expiresAt},
		},
		actionsServiceInfo: &params.ActionsServiceAdminInfoResponse{URL: srv.URL, Token: token},
	}
	id := uuid.New()
	session := &MessageSession{session: &params.RunnerScaleSetSession{
		SessionID:      &id,
		RunnerScaleSet: &params.RunnerScaleSet{ID: 1},
	}}
	require.NoError(t, cli.DeleteMessageSession(context.Background(), session))
}

func TestActionServiceInfoNotFoundIsConflict(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	baseURL, err := url.Parse(srv.URL)
	require.NoError(t, err)

	ghCli := githubClientWithCABundle(t, nil)
	ghCli.On("GithubBaseURL").Return(baseURL)
	cli := &ScaleSetClient{
		ghCli:                   ghCli,
		httpClient:              srv.Client(),
		runnerRegistrationToken: &github.RegistrationToken{Token: github.Ptr("token")},
	}
	_, err = cli.getActionServiceInfo(context.Background())
	require.ErrorIs(t, err, &runnerErrors.ConflictError{})
}

// The runner registration path must resolve against the API base, not the
// host root. On github.com the base carries no path so both forms agree, but
// GHES serves the API under /api/v3 and an absolute reference silently
// discards it, which is a 404 at token exchange time.
func TestActionServiceInfoKeepsAPIBasePath(t *testing.T) {
	for _, tt := range []struct {
		name     string
		basePath string
		wantPath string
	}{
		{"github.com", "/", "/actions/runner-registration"},
		{"ghes", "/api/v3/", "/api/v3/actions/runner-registration"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var gotPath string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				fmt.Fprint(w, `{"url": "https://pipeline.example.com", "token": "actions-token"}`)
			}))
			t.Cleanup(srv.Close)

			baseURL, err := url.Parse(srv.URL + tt.basePath)
			require.NoError(t, err)

			ghCli := githubClientWithCABundle(t, nil)
			ghCli.On("GithubBaseURL").Return(baseURL)
			cli := &ScaleSetClient{
				ghCli:                   ghCli,
				httpClient:              srv.Client(),
				runnerRegistrationToken: &github.RegistrationToken{Token: github.Ptr("token")},
			}

			_, err = cli.getActionServiceInfo(context.Background())
			require.NoError(t, err)
			require.Equal(t, tt.wantPath, gotPath)
		})
	}
}

// The client outlives a single operation, so a token that gets rejected
// before it expires must not be used again.
func TestRejectedAdminTokenIsReplaced(t *testing.T) {
	var issued int
	srv := httptest.NewUnstartedServer(nil)
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/actions/runner-registration" {
			issued++
			token, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
				ID:        fmt.Sprint(issued),
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			}).SignedString([]byte("secret"))
			fmt.Fprintf(w, `{"url": %q, "token": %q}`, srv.URL, token)
			return
		}
		if issued == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"count": 0, "value": []}`)
	})
	srv.Start()
	t.Cleanup(srv.Close)
	baseURL, err := url.Parse(srv.URL + "/")
	require.NoError(t, err)

	ghCli := githubClientWithCABundle(t, nil)
	ghCli.On("GithubBaseURL").Return(baseURL)
	ghCli.On("CreateEntityRegistrationToken", mock.Anything).Return(&github.RegistrationToken{
		Token:     github.Ptr("token"),
		ExpiresAt: &github.Timestamp{Time: time.Now().Add(time.Hour)},
	}, nil, nil).Twice()
	cli, err := NewClient(ghCli)
	require.NoError(t, err)

	_, err = cli.ListRunnerScaleSets(context.Background())
	require.ErrorIs(t, err, runnerErrors.ErrUnauthorized)
	_, err = cli.ListRunnerScaleSets(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, issued)
}
