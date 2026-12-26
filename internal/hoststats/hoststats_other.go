//go:build !windows

package hoststats

import (
	"os"
	"runtime"
	"strings"
)

func Current() Snapshot {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	percent := float64(0)
	if m.Sys > 0 {
		percent = float64(m.Alloc) * 100 / float64(m.Sys)
	}
	return Snapshot{
		RAMPercent:  percent,
		RAMUsed:     m.Alloc,
		RAMTotal:    m.Sys,
		RAMKnown:    m.Sys > 0,
		ProcessRAM:  m.Alloc,
		ProcessHeap: m.Sys,
		CPUModel:    readCPUModel(),
	}
}

func readCPUModel() string {
	if runtime.GOOS == "linux" {
		if b, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			lines := strings.Split(string(b), "\n")
			for _, line := range lines {
				key, value, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				key = strings.TrimSpace(strings.ToLower(key))
				if key == "model name" || key == "hardware" || key == "processor" {
					model := strings.TrimSpace(value)
					if model != "" {
						return model
					}
				}
			}
		}
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}
