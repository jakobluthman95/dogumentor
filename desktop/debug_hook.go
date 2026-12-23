package main

import (
	"net/http"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// debugRoutes and debugServices are only set in local builds made with the
// dgmdebug tag (make desktop-dev-install); see debug_bridge.go. Release
// builds never have them.
var (
	debugRoutes   func(mux *http.ServeMux)
	debugServices []application.Service
)
