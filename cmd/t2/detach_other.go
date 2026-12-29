//go:build !darwin && !linux

package main

import "github.com/bezmoradi/t2/internal/hotkeys"

func startDetached() error { return hotkeys.Supported() }

func runDetached() error { return hotkeys.Supported() }
