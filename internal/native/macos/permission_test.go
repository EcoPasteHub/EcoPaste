//go:build darwin

package macos

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestPermissionCacheReusesAndRefreshesGrants(t *testing.T) {
	var detected permissionState
	calls := 0
	cache := permissionCache{detect: func() permissionState {
		calls++
		return detected
	}}
	for range 20 {
		if got := cache.current(); got != (permissionState{}) {
			t.Fatalf("initial grants = %+v", got)
		}
	}
	if calls != 1 {
		t.Fatalf("cached reads detected permissions %d times, want 1", calls)
	}
	for _, state := range []permissionState{
		{accessibility: true},
		{accessibility: true, fullDiskAccess: true},
		{fullDiskAccess: true},
		{},
	} {
		detected = state
		if !cache.refresh() {
			t.Errorf("permission change to %+v was not reported", state)
		}
		before := calls
		for range 20 {
			if got := cache.current(); got != state {
				t.Fatalf("cached grants = %+v, want %+v", got, state)
			}
		}
		if calls != before {
			t.Error("reading refreshed grants detected permissions again")
		}
		if cache.refresh() {
			t.Error("unchanged grants were reported as changed")
		}
	}
}

func TestPermissionCacheConcurrentReadsAndRefresh(t *testing.T) {
	var calls atomic.Int64
	cache := permissionCache{detect: func() permissionState {
		granted := calls.Add(1)%2 == 0
		return permissionState{accessibility: granted, fullDiskAccess: granted}
	}}
	var workers sync.WaitGroup
	for worker := range 8 {
		workers.Go(func() {
			for range 100 {
				if worker == 0 {
					cache.refresh()
				}
				state := cache.current()
				if state.accessibility != state.fullDiskAccess {
					t.Error("read a partially refreshed permission state")
				}
			}
		})
	}
	workers.Wait()
	if got := calls.Load(); got < 100 || got > 101 {
		t.Errorf("detections = %d, want 100 refreshes and at most one initial read", got)
	}
}

func TestFullDiskAccessGranted(t *testing.T) {
	cases := []struct {
		name    string
		results []error
		want    bool
	}{
		{name: "first probe succeeds", results: []error{nil}, want: true},
		{name: "second probe succeeds", results: []error{errors.New("denied"), nil}, want: true},
		{name: "all probes fail", results: []error{errors.New("denied"), errors.New("missing")}, want: false},
		{name: "no paths", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			index := 0
			paths := make([]string, len(tc.results))
			for i := range paths {
				paths[i] = "probe"
			}
			got := fullDiskAccessGranted(paths, func(string) error {
				result := tc.results[index]
				index++
				return result
			})
			if got != tc.want {
				t.Errorf("fullDiskAccessGranted() = %t, want %t", got, tc.want)
			}
		})
	}
}
