package main

import (
	"net/http"
	"testing"
	"time"
)

func TestIPFailureTracker(t *testing.T) {
	t.Run("a fresh source may log in", func(t *testing.T) {
		tr := newIPFailureTracker()
		if !tr.allow("10.0.0.1") {
			t.Fatal("blocked a source with no failures")
		}
	})

	t.Run("a few failures stay allowed", func(t *testing.T) {
		tr := newIPFailureTracker()
		for i := 0; i < ipFailureThreshold-1; i++ {
			tr.recordFailure("10.0.0.2")
		}
		if !tr.allow("10.0.0.2") {
			t.Fatalf("blocked after %d failures, threshold is %d", ipFailureThreshold-1, ipFailureThreshold)
		}
	})

	t.Run("the threshold blocks", func(t *testing.T) {
		tr := newIPFailureTracker()
		for i := 0; i < ipFailureThreshold; i++ {
			tr.recordFailure("10.0.0.3")
		}
		if tr.allow("10.0.0.3") {
			t.Fatal("did not block at the failure threshold")
		}
	})

	t.Run("a success clears the record", func(t *testing.T) {
		tr := newIPFailureTracker()
		for i := 0; i < ipFailureThreshold-1; i++ {
			tr.recordFailure("10.0.0.4")
		}
		tr.recordSuccess("10.0.0.4")
		for i := 0; i < ipFailureThreshold-1; i++ {
			tr.recordFailure("10.0.0.4")
		}
		if !tr.allow("10.0.0.4") {
			t.Fatal("failures from before the success still counted toward the threshold")
		}
	})

	t.Run("an expired window unlocks", func(t *testing.T) {
		tr := newIPFailureTracker()
		for i := 0; i < ipFailureThreshold; i++ {
			tr.recordFailure("10.0.0.5")
		}
		tr.mu.Lock()
		tr.fails["10.0.0.5"] = &failureRecord{
			count:     ipFailureThreshold,
			firstFail: time.Now().Add(-2 * ipFailureWindow),
			blocked:   time.Now().Add(-time.Minute),
		}
		tr.mu.Unlock()
		if !tr.allow("10.0.0.5") {
			t.Fatal("still blocked after both window and block passed")
		}
	})

	t.Run("sources are independent", func(t *testing.T) {
		tr := newIPFailureTracker()
		for i := 0; i < ipFailureThreshold*2; i++ {
			tr.recordFailure("10.0.0.6")
		}
		if !tr.allow("10.0.0.7") {
			t.Fatal("one source's failures blocked another")
		}
	})
}

func TestRequestIPUsesTheSocket(t *testing.T) {
	r := http.Request{RemoteAddr: "192.168.1.50:44321", Header: http.Header{}}
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := requestIP(&r); got != "192.168.1.50" {
		t.Errorf("requestIP = %q, want the socket address host %q", got, "192.168.1.50")
	}
	r.RemoteAddr = "unix-socket-peer"
	if got := requestIP(&r); got != "unix-socket-peer" {
		t.Errorf("requestIP = %q, want the raw RemoteAddr when there is no port", got)
	}
}
