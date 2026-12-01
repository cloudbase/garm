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
)

const (
	// SdNotifyReady tells the service manager that startup is finished.
	SdNotifyReady = "READY=1"
	// SdNotifyStopping tells the service manager that the service is shutting down.
	SdNotifyStopping = "STOPPING=1"

	sdNotifySocketEnv = "NOTIFY_SOCKET"
)

// SdNotify sends state to the service manager, following the sd_notify(3)
// protocol. It returns false and no error if NOTIFY_SOCKET is not set, which
// is the case whenever garm is not started by a service manager that asked
// for notifications.
func SdNotify(state string) (bool, error) {
	socketPath := os.Getenv(sdNotifySocketEnv)
	if socketPath == "" {
		return false, nil
	}

	// A leading @ denotes an abstract socket. The net package translates
	// it to the leading NUL byte the kernel expects.
	conn, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: socketPath, Net: "unixgram"})
	if err != nil {
		return false, fmt.Errorf("connecting to notify socket: %w", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte(state)); err != nil {
		return false, fmt.Errorf("writing to notify socket: %w", err)
	}
	return true, nil
}
