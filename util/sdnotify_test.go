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

package util

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func listenNotifySocket(t *testing.T, name string) *net.UnixConn {
	t.Helper()

	conn, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: name, Net: "unixgram"})
	if err != nil {
		t.Fatalf("failed to listen on %q: %v", name, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readNotifyMessage(t *testing.T, conn *net.UnixConn) string {
	t.Helper()

	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatalf("failed to set read deadline: %v", err)
	}
	buf := make([]byte, 128)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("failed to read notification: %v", err)
	}
	return string(buf[:n])
}

func TestSdNotify(t *testing.T) {
	tests := []struct {
		name       string
		socketName func(t *testing.T) string
		linuxOnly  bool
	}{
		{
			name: "filesystem socket",
			socketName: func(t *testing.T) string {
				// A relative name keeps the path below the length limit
				// of sun_path, whatever the temporary directory is.
				t.Chdir(t.TempDir())
				return "notify.sock"
			},
		},
		{
			name: "abstract socket",
			socketName: func(_ *testing.T) string {
				return fmt.Sprintf("@garm-sdnotify-test-%d-%d", os.Getpid(), time.Now().UnixNano())
			},
			linuxOnly: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.linuxOnly && runtime.GOOS != "linux" {
				t.Skip("abstract sockets are only available on linux")
			}

			socketName := tc.socketName(t)
			conn := listenNotifySocket(t, socketName)
			t.Setenv(sdNotifySocketEnv, socketName)

			for _, state := range []string{SdNotifyReady, SdNotifyStopping} {
				sent, err := SdNotify(state)
				if err != nil {
					t.Fatalf("SdNotify(%q) returned an error: %v", state, err)
				}
				if !sent {
					t.Fatalf("SdNotify(%q) reported that nothing was sent", state)
				}
				if got := readNotifyMessage(t, conn); got != state {
					t.Errorf("expected notification %q, got %q", state, got)
				}
			}
		})
	}
}

func TestSdNotifyNoSocket(t *testing.T) {
	// An empty NOTIFY_SOCKET is treated like an unset one.
	t.Setenv(sdNotifySocketEnv, "")

	sent, err := SdNotify(SdNotifyReady)
	if err != nil {
		t.Fatalf("expected no error without NOTIFY_SOCKET, got: %v", err)
	}
	if sent {
		t.Fatal("expected nothing to be sent without NOTIFY_SOCKET")
	}
}

func TestSdNotifyUnreachableSocket(t *testing.T) {
	t.Setenv(sdNotifySocketEnv, filepath.Join(t.TempDir(), "missing.sock"))

	sent, err := SdNotify(SdNotifyReady)
	if err == nil {
		t.Fatal("expected an error for a socket nobody listens on")
	}
	if sent {
		t.Fatal("expected nothing to be sent to a socket nobody listens on")
	}
}
