package hoststats

import "fmt"

type Snapshot struct {
	CPUPercent  float64
	CPUKnown    bool
	CPUModel    string
	RAMPercent  float64
	RAMUsed     uint64
	RAMTotal    uint64
	RAMKnown    bool
	ProcessRAM  uint64
	ProcessHeap uint64
}

func FormatBytes(bytes uint64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := uint64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}
