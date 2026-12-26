package runtimeguard

import (
	"fmt"
	"runtime"
	"strings"
)

func Check() error {
	return Validate(runtime.GOOS, runtime.Version())
}

func Validate(goos, goVersion string) error {
	if goos != "windows" {
		return nil
	}

	fields := strings.Fields(goVersion)
	if len(fields) == 0 {
		return nil
	}
	switch fields[0] {
	case "go1.26", "go1.26.0", "go1.26.1":
		return fmt.Errorf(
			"unsupported Windows Go runtime %s: rebuild SCAXE-GO with Go 1.26.2 or newer",
			fields[0],
		)
	default:
		return nil
	}
}
