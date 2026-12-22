//go:build !darwin || purego

package main

import "github.com/wailsapp/wails/v3/pkg/application"

func keepRunningWhenHidden(*application.WebviewWindow) {}
