//go:build !windows

package cmd

import "errors"

func shellOpen(string) error { return errors.ErrUnsupported }
