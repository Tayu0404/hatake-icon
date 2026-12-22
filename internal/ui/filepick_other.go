//go:build !windows && (!linux || android)

package ui

func nativeFileDialog(any, fileRequest) (string, error) { return "", errNoNativeDialog }
