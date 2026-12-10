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

package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	runnerErrors "github.com/cloudbase/garm-provider-common/errors"
	"github.com/cloudbase/garm/database"
	garmTesting "github.com/cloudbase/garm/internal/testing"
	"github.com/cloudbase/garm/params"
)

// apiBasePath is where the fake serves the REST API. go-github appends
// api/v3/ to any enterprise base whose host is not api.github.com, so this is
// the path the client actually uses and every REST route has to sit under it.
// The runner registration the scale set client exchanges its token at is one
// of those routes, which is what GHES gets wrong when the path is resolved
// against the host root instead of the API base.
const apiBasePath = "/api/v3"

// fakeGithub answers with success for a zero actionsServiceStatus.
type fakeGithub struct {
	actionsServiceStatus int
	deleteStatus         int
	configure            func(*http.ServeMux)
}

func (f fakeGithub) serve(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("POST "+apiBasePath+"/repos/test-owner/test-repo/actions/runners/registration-token", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"token": "registration-token"}`)
	})
	mux.HandleFunc("POST "+apiBasePath+"/actions/runner-registration", func(w http.ResponseWriter, _ *http.Request) {
		if f.actionsServiceStatus != 0 {
			w.WriteHeader(f.actionsServiceStatus)
			return
		}
		fmt.Fprintf(w, `{"url": %q, "token": "actions-token"}`, srv.URL+"/pipeline")
	})
	mux.HandleFunc("DELETE /pipeline/_apis/runtime/runnerscalesets/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(f.deleteStatus)
	})
	if f.configure != nil {
		f.configure(mux)
	}
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestDeleteScaleSetByID(t *testing.T) {
	tests := []struct {
		name    string
		github  fakeGithub
		bypass  bool
		wantErr bool
	}{
		{
			name:   "deleted on github",
			github: fakeGithub{deleteStatus: http.StatusNoContent},
		},
		{
			name:   "already gone from github",
			github: fakeGithub{deleteStatus: http.StatusNotFound},
		},
		{
			name:    "actions service does not resolve the entity",
			github:  fakeGithub{actionsServiceStatus: http.StatusNotFound},
			wantErr: true,
		},
		{
			name:    "github fails the delete",
			github:  fakeGithub{deleteStatus: http.StatusInternalServerError},
			wantErr: true,
		},
		{
			name:   "bypass with an unresolved entity",
			github: fakeGithub{actionsServiceStatus: http.StatusNotFound},
			bypass: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := tt.github.serve(t)

			db, err := database.NewDatabase(context.Background(), garmTesting.GetTestSqliteDBConfig(t))
			require.NoError(t, err)
			ctx := garmTesting.ImpersonateAdminContext(context.Background(), db, t)

			endpoint, err := db.CreateGithubEndpoint(ctx, params.CreateGithubEndpointParams{
				Name:          "fake-github",
				APIBaseURL:    srv.URL + apiBasePath + "/",
				UploadBaseURL: srv.URL + "/api/uploads/",
				BaseURL:       srv.URL,
			})
			require.NoError(t, err)
			creds := garmTesting.CreateTestGithubCredentials(ctx, "fake-github-creds", db, t, endpoint)
			repo, err := db.CreateRepository(ctx, "test-owner", "test-repo", creds, "secret", params.PoolBalancerTypeRoundRobin, false)
			require.NoError(t, err)
			entity, err := repo.GetEntity()
			require.NoError(t, err)
			scaleSet, err := db.CreateEntityScaleSet(ctx, entity, params.CreateScaleSetParams{
				Name:         "test-scaleset",
				ScaleSetID:   1,
				ProviderName: "test-provider",
				MaxRunners:   1,
				Image:        "test-image",
				Flavor:       "test-flavor",
			})
			require.NoError(t, err)

			r := &Runner{ctx: ctx, store: db}
			err = r.DeleteScaleSetByID(ctx, scaleSet.ID, tt.bypass)
			_, getErr := db.GetScaleSetByID(ctx, scaleSet.ID)
			if tt.wantErr {
				require.Error(t, err)
				require.NoError(t, getErr)
			} else {
				require.NoError(t, err)
				require.ErrorIs(t, getErr, runnerErrors.ErrNotFound)
			}
		})
	}
}

func TestUpdateScaleSetRoutingLabels(t *testing.T) {
	const remote = "/pipeline/_apis/runtime/runnerscalesets/7"
	const oldLabel = `{"name":"old","type":"System"}`
	const newLabel = `{"name":"new","type":"System"}`
	const linuxLabel = `{"name":"linux","type":"System"}`

	tests := []struct {
		name              string
		tags              []string
		newName           string
		before            string
		want              string
		patch             string
		readback          string
		patchCode         int
		change            func(*params.RunnerScaleSet)
		allowRunnerUpdate bool
		wantGets          int
		wantPatch         bool
		wantError         bool
	}{
		{name: "unchanged name stays local", newName: "old"},
		{name: "rename only", wantGets: 2, wantPatch: true},
		{name: "rename with explicit disable-update false", allowRunnerUpdate: true, wantGets: 2, wantPatch: true},
		{name: "explicit tag and unordered response", tags: []string{"linux"}, before: oldLabel + "," + linuxLabel, want: newLabel + "," + linuxLabel, readback: linuxLabel + "," + newLabel, wantGets: 2, wantPatch: true},
		{name: "explicit old name", tags: []string{"old"}, want: newLabel + "," + oldLabel, wantGets: 2, wantPatch: true},
		{name: "explicit target name", tags: []string{"new"}, before: oldLabel + "," + newLabel, wantGets: 2, wantPatch: true},
		{name: "unknown remote label holds", before: oldLabel + "," + linuxLabel, wantGets: 1, wantError: true},
		{name: "unknown remote label type holds", before: `{"name":"old","type":"Other"}`, wantGets: 1, wantError: true},
		{name: "case collision holds", tags: []string{"New"}, wantError: true},
		{name: "case-only rename holds", newName: "OLD", wantError: true},
		{name: "PATCH response mismatch", patch: oldLabel, wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees stale labels", readback: oldLabel, wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees wrong ID", change: func(s *params.RunnerScaleSet) { s.ID++ }, wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees wrong group", change: func(s *params.RunnerScaleSet) { s.RunnerGroupID++ }, wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees wrong settings", change: func(s *params.RunnerScaleSet) { s.RunnerSetting.IsElastic = false }, wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees missing enabled", change: func(s *params.RunnerScaleSet) { s.Enabled = nil }, wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees absent labels", readback: "absent", wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees null labels", readback: "null", wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read sees empty labels", readback: "[]", wantGets: 2, wantPatch: true, wantError: true},
		{name: "independent read unavailable", readback: "error", wantGets: 2, wantPatch: true, wantError: true},
		{name: "failed PATCH did not converge", patchCode: http.StatusBadRequest, readback: oldLabel, wantGets: 2, wantPatch: true, wantError: true},
		{name: "ambiguous PATCH independently confirmed", patchCode: http.StatusInternalServerError, wantGets: 2, wantPatch: true},
		{name: "malformed PATCH response independently confirmed", patch: "malformed", wantGets: 2, wantPatch: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			newName := tt.newName
			if newName == "" {
				newName = "new"
			}
			beforeLabels := tt.before
			if beforeLabels == "" {
				beforeLabels = oldLabel
			}
			wantLabels := tt.want
			if wantLabels == "" {
				wantLabels = newLabel
			}
			patchLabels := tt.patch
			if patchLabels == "" {
				patchLabels = wantLabels
			}
			readbackLabels := tt.readback
			if readbackLabels == "" {
				readbackLabels = wantLabels
			}

			enabled := true
			writeSnapshot := func(w http.ResponseWriter, name, labels string, change func(*params.RunnerScaleSet)) {
				set := params.RunnerScaleSet{
					ID: 7, Name: name, RunnerGroupID: 11, Enabled: &enabled,
					RunnerSetting: params.RunnerSetting{Ephemeral: true, IsElastic: true, DisableUpdate: true},
				}
				if tt.allowRunnerUpdate && name == newName {
					set.RunnerSetting.DisableUpdate = false
				}
				if labels != "null" && labels != "[]" && labels != "absent" {
					if err := json.Unmarshal([]byte("["+labels+"]"), &set.Labels); err != nil {
						t.Errorf("decode mock snapshot: %v", err)
						w.WriteHeader(http.StatusInternalServerError)
						return
					}
				}
				if change != nil {
					change(&set)
				}
				// Keep absent, null and explicitly empty collections distinguishable on the wire.
				if labels == "null" || labels == "[]" {
					_ = json.NewEncoder(w).Encode(struct {
						params.RunnerScaleSet
						Labels json.RawMessage `json:"labels"`
					}{set, json.RawMessage(labels)})
					return
				}
				_ = json.NewEncoder(w).Encode(set)
			}

			var mu sync.Mutex
			var gets int
			var patches []string
			gh := fakeGithub{configure: func(mux *http.ServeMux) {
				mux.HandleFunc("GET "+remote, func(w http.ResponseWriter, _ *http.Request) {
					mu.Lock()
					defer mu.Unlock()
					gets++
					switch {
					case gets == 1:
						writeSnapshot(w, "old", beforeLabels, nil)
					case readbackLabels == "error":
						w.WriteHeader(http.StatusServiceUnavailable)
					default:
						writeSnapshot(w, newName, readbackLabels, tt.change)
					}
				})
				mux.HandleFunc("PATCH "+remote, func(w http.ResponseWriter, req *http.Request) {
					mu.Lock()
					defer mu.Unlock()
					if gets != 1 {
						t.Errorf("PATCH should follow one independent pre-read, got %d", gets)
					}
					body, err := io.ReadAll(req.Body)
					if err != nil {
						t.Errorf("read PATCH: %v", err)
					}
					patches = append(patches, string(body))
					switch {
					case tt.patchCode != 0:
						w.WriteHeader(tt.patchCode)
					case patchLabels == "malformed":
						_, _ = io.WriteString(w, "{")
					default:
						writeSnapshot(w, newName, patchLabels, nil)
					}
				})
			}}
			srv := gh.serve(t)
			db, err := database.NewDatabase(context.Background(), garmTesting.GetTestSqliteDBConfig(t))
			require.NoError(t, err)
			ctx := garmTesting.ImpersonateAdminContext(context.Background(), db, t)
			endpoint, err := db.CreateGithubEndpoint(ctx, params.CreateGithubEndpointParams{
				Name: "fake-github", APIBaseURL: srv.URL + apiBasePath + "/",
				UploadBaseURL: srv.URL + "/api/uploads/", BaseURL: srv.URL,
			})
			require.NoError(t, err)
			creds := garmTesting.CreateTestGithubCredentials(ctx, "fake-github-creds", db, t, endpoint)
			repo, err := db.CreateRepository(ctx, "test-owner", "test-repo", creds, "fixture", params.PoolBalancerTypeRoundRobin, false)
			require.NoError(t, err)
			entity, err := repo.GetEntity()
			require.NoError(t, err)
			set, err := db.CreateEntityScaleSet(ctx, entity, params.CreateScaleSetParams{
				Name: "old", ScaleSetID: 7, ProviderName: "test-provider", MaxRunners: 4, MinIdleRunners: 2,
				Image: "test-image", Flavor: "test-flavor", GitHubRunnerGroup: "Default",
				Enabled: true, DisableUpdate: true, Labels: tt.tags,
			})
			require.NoError(t, err)
			localBefore, err := db.GetScaleSetByID(ctx, set.ID)
			require.NoError(t, err)
			r := &Runner{ctx: ctx, store: db}
			update := params.UpdateScaleSetParams{Name: newName}
			if tt.allowRunnerUpdate {
				disable := false
				update.DisableUpdate = &disable
			}
			result, err := r.UpdateScaleSetByID(ctx, set.ID, update)
			if tt.wantError {
				require.Error(t, err)
				require.Zero(t, result.ID)
			} else {
				require.NoError(t, err)
				localBefore.Name = newName
				// GORM advances this audit timestamp when it commits a change.
				require.False(t, result.UpdatedAt.Before(localBefore.UpdatedAt))
				localBefore.UpdatedAt = result.UpdatedAt
				if tt.allowRunnerUpdate {
					localBefore.DisableUpdate = false
				}
				require.Equal(t, localBefore, result)
			}
			localAfter, err := db.GetScaleSetByID(ctx, set.ID)
			require.NoError(t, err)
			require.Equal(t, localBefore, localAfter)

			mu.Lock()
			defer mu.Unlock()
			require.Equal(t, tt.wantGets, gets)
			if tt.wantPatch {
				require.Len(t, patches, 1)
				wantBody := fmt.Sprintf(`{"name":%q,"labels":[%s]}`, newName, wantLabels)
				if tt.allowRunnerUpdate {
					wantBody = fmt.Sprintf(`{"name":%q,"labels":[%s],"RunnerSetting":{"disableUpdate":false}}`, newName, wantLabels)
				}
				require.JSONEq(t, wantBody, patches[0])
			} else {
				require.Empty(t, patches)
			}
		})
	}
}

func TestScaleSetLabelEvidenceIsIndependent(t *testing.T) {
	labels := []params.Label{{Name: "old", Type: "System"}, {Name: "tag", Type: "System"}}
	expected, err := scaleSetLabelTypes(labels)
	require.NoError(t, err)

	labels[0].Name = "changed"
	require.False(t, matchesScaleSetLabels(expected, labels))
	require.True(t, matchesScaleSetLabels(expected, []params.Label{{Name: "tag", Type: "System"}, {Name: "old", Type: "System"}}))
	_, err = scaleSetLabelTypes([]params.Label{{Name: "old", Type: "System"}, {Name: "Old", Type: "System"}})
	require.Error(t, err)
}
