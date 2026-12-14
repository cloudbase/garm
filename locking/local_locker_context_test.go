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

package locking

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestLocalLockerLockWithContextAlreadyCanceled(t *testing.T) {
	t.Parallel()

	mux := &keyMutex{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := mux.LockWithContext(ctx, "canceled-key", "holder-1")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}

	if ident, ok := mux.LockedBy("canceled-key"); ok || ident != "" {
		t.Fatalf("expected key to remain unlocked, got ident=%q ok=%v", ident, ok)
	}

	if !mux.TryLock("canceled-key", "holder-2") {
		t.Fatalf("expected TryLock to succeed after canceled LockWithContext")
	}
	mux.Unlock("canceled-key", true)
}

func TestLocalLockerLockWithContextUncontendedAndTimeout(t *testing.T) {
	t.Parallel()

	mux := &keyMutex{}
	if err := mux.LockWithContext(context.Background(), "ctx-key", "holder-1"); err != nil {
		t.Fatalf("expected uncontended LockWithContext to succeed, got %v", err)
	}

	ident, ok := mux.LockedBy("ctx-key")
	if !ok || ident != "holder-1" {
		t.Fatalf("expected LockedBy=(holder-1, true), got (%q, %v)", ident, ok)
	}

	timeoutCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := mux.LockWithContext(timeoutCtx, "ctx-key", "holder-2")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}

	ident, ok = mux.LockedBy("ctx-key")
	if !ok || ident != "holder-1" {
		t.Fatalf("expected holder-1 to retain lock after waiter timeout, got (%q, %v)", ident, ok)
	}

	mux.Unlock("ctx-key", true)
	if ident, ok := mux.LockedBy("ctx-key"); ok || ident != "" {
		t.Fatalf("expected key to be unlocked, got (%q, %v)", ident, ok)
	}
}

func TestLocalLockerConcurrentLockedByNoRace(t *testing.T) {
	t.Parallel()

	mux := &keyMutex{}
	const key = "race-key"
	const iterations = 200

	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		for range iterations {
			mux.Lock(key, "locker-a")
			mux.Unlock(key, false)
		}
	}()

	go func() {
		defer wg.Done()
		for range iterations {
			if mux.TryLock(key, "locker-b") {
				mux.Unlock(key, false)
			}
		}
	}()

	go func() {
		defer wg.Done()
		for range iterations * 2 {
			ident, ok := mux.LockedBy(key)
			if ok && ident != "locker-a" && ident != "locker-b" {
				t.Errorf("unexpected lock identifier: %q", ident)
			}
		}
	}()

	wg.Wait()
	mux.Delete(key)
}
