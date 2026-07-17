package handler

import (
	"testing"
	"time"
)

func TestRateLimiter_AllowsUpToCapacityThenBlocks(t *testing.T) {
	rl := newRateLimiter(3, time.Minute)
	for i := 0; i < 3; i++ {
		if ok, _ := rl.allow("1.2.3.4"); !ok {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	ok, retry := rl.allow("1.2.3.4")
	if ok {
		t.Fatal("request over capacity should be blocked")
	}
	if retry <= 0 {
		t.Fatalf("expected a positive Retry-After hint, got %v", retry)
	}
}

func TestRateLimiter_SeparateClientsAreIndependent(t *testing.T) {
	rl := newRateLimiter(1, time.Minute)
	if ok, _ := rl.allow("a"); !ok {
		t.Fatal("client a first request should pass")
	}
	if ok, _ := rl.allow("b"); !ok {
		t.Fatal("client b first request should pass")
	}
	if ok, _ := rl.allow("a"); ok {
		t.Fatal("client a second request should be blocked")
	}
}

func TestRateLimiter_RefillsOverTime(t *testing.T) {
	rl := newRateLimiter(1, 10*time.Millisecond)
	if ok, _ := rl.allow("x"); !ok {
		t.Fatal("first request should pass")
	}
	if ok, _ := rl.allow("x"); ok {
		t.Fatal("immediate second request should be blocked")
	}
	time.Sleep(20 * time.Millisecond)
	if ok, _ := rl.allow("x"); !ok {
		t.Fatal("after the refill window the request should pass again")
	}
}
