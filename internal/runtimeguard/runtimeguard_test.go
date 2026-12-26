package runtimeguard

import "testing"

func TestValidateRejectsBrokenWindowsGo126Releases(t *testing.T) {
	for _, goVersion := range []string{"go1.26", "go1.26.0", "go1.26.1"} {
		if err := Validate("windows", goVersion); err == nil {
			t.Fatalf("Windows %s 未被拒绝", goVersion)
		}
	}
}

func TestValidateAcceptsFixedAndUnrelatedToolchains(t *testing.T) {
	tests := []struct {
		goos      string
		goVersion string
	}{
		{goos: "windows", goVersion: "go1.26.2"},
		{goos: "windows", goVersion: "go1.26.5"},
		{goos: "windows", goVersion: "devel go1.27-abcdef"},
		{goos: "linux", goVersion: "go1.26.1"},
	}
	for _, test := range tests {
		if err := Validate(test.goos, test.goVersion); err != nil {
			t.Fatalf("%s/%s 被错误拒绝：%v", test.goos, test.goVersion, err)
		}
	}
}
