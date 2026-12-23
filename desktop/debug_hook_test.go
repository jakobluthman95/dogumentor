//go:build !dgmdebug

package main

import "testing"

func TestReleaseBuildHasNoDebugBridge(t *testing.T) {
	if debugRoutes != nil || len(debugServices) != 0 {
		t.Fatal("the debug bridge must only exist in builds with the dgmdebug tag")
	}
}
