package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"sync"
)

// plans keeps reviewed plans between the Plan and Apply calls, so what is
// applied is exactly what the user saw.
type plans[T any] struct {
	mu sync.Mutex
	m  map[string]T
}

func newPlans[T any]() *plans[T] { return &plans[T]{m: map[string]T{}} }

func (p *plans[T]) put(v T) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	id := hex.EncodeToString(b)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.m[id] = v
	return id
}

// take removes and returns a plan: a plan is applied at most once.
func (p *plans[T]) take(id string) (T, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	v, ok := p.m[id]
	if !ok {
		var zero T
		return zero, fmt.Errorf("this review expired; review the change again")
	}
	delete(p.m, id)
	return v, nil
}

var (
	osc8 = regexp.MustCompile("\x1b\\]8;;[^\x1b]*\x1b\\\\")
	sgr  = regexp.MustCompile("\x1b\\[[0-9;]*m")
)

// plain drops terminal hyperlink and color escapes from text written for
// the CLI.
func plain(s string) string { return sgr.ReplaceAllString(osc8.ReplaceAllString(s, ""), "") }
