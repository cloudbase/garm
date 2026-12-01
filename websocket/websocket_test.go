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

package websocket

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestHubBroadcastWhileRegistering broadcasts while clients come and go.
// Run with -race: the hub used to iterate its client map without the lock
// that Register and Unregister take, which crashed GARM in production with
// "concurrent map iteration and map write".
func TestHubBroadcastWhileRegistering(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hub := NewHub(ctx)
	require.NoError(t, hub.Start())
	defer hub.Close()

	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_, _ = hub.Write([]byte("log line"))
			}
		}
	}()

	for i := 0; i < 2000; i++ {
		// A zero-value client is not running: writes to it fail and the hub
		// evicts it, exercising the delete path as well.
		client := &Client{id: fmt.Sprintf("client-%d", i)}
		require.NoError(t, hub.Register(client))
		require.NoError(t, hub.Unregister(client))
	}
	close(stop)
	wg.Wait()
}
