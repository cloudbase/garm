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
package entity

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	dbCommon "github.com/cloudbase/garm/database/common"
	"github.com/cloudbase/garm/params"
)

func TestCredentialsUpdateIgnoresSameIDOfOtherForge(t *testing.T) {
	githubCreds := params.ForgeCredentials{ID: 1, Name: "github", ForgeType: params.GithubEndpointType}
	giteaCreds := params.ForgeCredentials{ID: 1, Name: "gitea", ForgeType: params.GiteaEndpointType}

	controller, err := NewController(context.Background(), nil, nil)
	require.NoError(t, err)
	githubWorker := &Worker{Entity: params.ForgeEntity{ID: "github-org", Credentials: githubCreds}}
	giteaWorker := &Worker{Entity: params.ForgeEntity{ID: "gitea-org", Credentials: giteaCreds}}
	controller.Entities.Store(githubWorker.Entity.ID, githubWorker)
	controller.Entities.Store(giteaWorker.Entity.ID, giteaWorker)

	giteaCreds.Description = "updated"
	controller.handleCredentialsUpdateEvent(dbCommon.ChangePayload{
		EntityType: dbCommon.GiteaCredentialsEntityType,
		Operation:  dbCommon.UpdateOperation,
		Payload:    giteaCreds,
	})

	require.Equal(t, githubCreds, githubWorker.Entity.Credentials)
	require.Equal(t, giteaCreds, giteaWorker.Entity.Credentials)
}
