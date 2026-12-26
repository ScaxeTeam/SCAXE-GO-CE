//go:build windows

package hoststats

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

type filetime struct {
	LowDateTime  uint32
	HighDateTime uint32
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemTimes       = kernel32.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")

	cpuMu      sync.Mutex
	prevIdle   uint64
	prevKernel uint64
	prevUser   uint64
	hasPrevCPU bool
)

func init() {
	readCPUPercent()
}

func Current() Snapshot {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	snap := Snapshot{
		ProcessRAM:  m.Alloc,
		ProcessHeap: m.Sys,
		CPUModel:    readCPUModel(),
	}
	if cpu, ok := readCPUPercent(); ok {
		snap.CPUPercent = cpu
		snap.CPUKnown = true
	}
	if used, total, percent, ok := readMemoryLoad(); ok {
		snap.RAMUsed = used
		snap.RAMTotal = total
		snap.RAMPercent = percent
		snap.RAMKnown = true
	}
	return snap
}

func readCPUModel() string {
	path, err := syscall.UTF16PtrFromString(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`)
	if err != nil {
		return runtime.GOOS + "/" + runtime.GOARCH
	}
	var key syscall.Handle
	if err := syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, path, 0, syscall.KEY_READ, &key); err != nil {
		return runtime.GOOS + "/" + runtime.GOARCH
	}
	defer syscall.RegCloseKey(key)

	name, err := syscall.UTF16PtrFromString("ProcessorNameString")
	if err != nil {
		return runtime.GOOS + "/" + runtime.GOARCH
	}
	var valueType uint32
	var byteLen uint32
	if err := syscall.RegQueryValueEx(key, name, nil, &valueType, nil, &byteLen); err != nil || byteLen == 0 {
		return runtime.GOOS + "/" + runtime.GOARCH
	}
	buf := make([]uint16, byteLen/2)
	if err := syscall.RegQueryValueEx(key, name, nil, &valueType, (*byte)(unsafe.Pointer(&buf[0])), &byteLen); err != nil {
		return runtime.GOOS + "/" + runtime.GOARCH
	}
	model := strings.TrimSpace(syscall.UTF16ToString(buf))
	if model == "" {
		return runtime.GOOS + "/" + runtime.GOARCH
	}
	return model
}

func readCPUPercent() (float64, bool) {
	var idle, kernel, user filetime
	r1, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r1 == 0 {
		return 0, false
	}

	idleNow := filetimeToUint64(idle)
	kernelNow := filetimeToUint64(kernel)
	userNow := filetimeToUint64(user)

	cpuMu.Lock()
	defer cpuMu.Unlock()

	if !hasPrevCPU {
		prevIdle, prevKernel, prevUser = idleNow, kernelNow, userNow
		hasPrevCPU = true
		return 0, false
	}

	idleDelta := idleNow - prevIdle
	kernelDelta := kernelNow - prevKernel
	userDelta := userNow - prevUser
	prevIdle, prevKernel, prevUser = idleNow, kernelNow, userNow

	totalDelta := kernelDelta + userDelta
	if totalDelta == 0 || idleDelta > totalDelta {
		return 0, false
	}
	return float64(totalDelta-idleDelta) * 100 / float64(totalDelta), true
}

func readMemoryLoad() (used, total uint64, percent float64, ok bool) {
	mem := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&mem)))
	if r1 == 0 || mem.TotalPhys == 0 {
		return 0, 0, 0, false
	}
	used = mem.TotalPhys - mem.AvailPhys
	return used, mem.TotalPhys, float64(used) * 100 / float64(mem.TotalPhys), true
}

func filetimeToUint64(ft filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}
