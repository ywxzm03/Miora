//go:build !darwin || ios

package main

import "mdx/internal/app"

func newDialogService() (app.DialogService, *mygoDialogs) {
	base := &mygoDialogs{}
	return base, base
}
