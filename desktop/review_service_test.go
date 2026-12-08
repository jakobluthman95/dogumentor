package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jakobluthman95/dogumentor/internal/review"
)

func startReviews(t *testing.T) (*ReviewService, string) {
	t.Helper()
	cfg, err := os.MkdirTemp("/tmp", "dgmt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(cfg) })
	t.Setenv("XDG_CONFIG_HOME", cfg)
	dir := t.TempDir()
	s := newReviewService(dir)
	if err := s.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.ServiceShutdown() })
	if !review.Running(dir) {
		t.Fatal("review socket not up")
	}
	return s, dir
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAsyncReviewLifecycle(t *testing.T) {
	s, dir := startReviews(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	info := review.AgentInfo{ID: "agent1", Client: "Cursor", Cwd: "/x/proj"}
	up := make(chan bool, 4)
	go review.Attach(ctx, dir, info, nil, func(b bool) { up <- b })
	if !<-up {
		t.Fatal("agent did not connect")
	}

	r, err := review.Submit(dir, &review.Review{Kind: review.Plan, Title: "P", Content: "# P", Agent: info.ID, Client: info.Client})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	got, err := review.Wait(dir, r.ID, time.Second)
	if err != nil || got.Decision != review.Open || time.Since(start) < 900*time.Millisecond {
		t.Fatalf("wait should time out with the review open: %+v %v", got, err)
	}
	if len(s.Pending()) != 1 {
		t.Fatal("the review should be pending while the agent is connected")
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		if err := s.Update(r.ID, []review.Comment{{ID: "c", Quote: "P", Body: "why"}}, ""); err != nil {
			t.Error(err)
		}
		if _, err := s.Submit(r.ID, review.Changes, "", ""); err != nil {
			t.Error(err)
		}
	}()
	got, err = review.Wait(dir, r.ID, 5*time.Second)
	if err != nil || got.Decision != review.Changes || len(got.Comments) != 1 {
		t.Fatalf("wait should return the decision: %+v %v", got, err)
	}

	r2, err := review.Submit(dir, &review.Review{Kind: review.Plan, Title: "P2", Content: "# P2", Agent: info.ID})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	waitFor(t, "dismissal after disconnect", func() bool {
		cur, err := review.Load(dir, r2.ID)
		return err == nil && cur.Decision == review.Dismissed
	})
}

func TestAsyncReviewNeedsConnectedAgent(t *testing.T) {
	_, dir := startReviews(t)
	if _, err := review.Submit(dir, &review.Review{Kind: review.Plan, Content: "# P", Agent: "ghost"}); err == nil {
		t.Fatal("an async review from an unknown agent should be refused")
	}
}

func TestTargetsIncludeConnectedAgents(t *testing.T) {
	s, dir := startReviews(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	up := make(chan bool, 4)
	go review.Attach(ctx, dir, review.AgentInfo{ID: "a2", Client: "Codex", Cwd: "/x/web"}, nil, func(b bool) { up <- b })
	<-up
	found := false
	for _, tg := range s.Targets() {
		if tg.ID == review.TargetAgent+"a2" && tg.Label == "Codex · web · connected" {
			found = true
		}
	}
	if !found {
		t.Fatalf("targets = %+v", s.Targets())
	}
}
