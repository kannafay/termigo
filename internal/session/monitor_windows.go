package session

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32DLL              = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes       = kernel32DLL.NewProc("GetSystemTimes")
	procGlobalMemoryStatusEx = kernel32DLL.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64       = kernel32DLL.NewProc("GetTickCount64")
	procGetLogicalDrives     = kernel32DLL.NewProc("GetLogicalDrives")
	procGetDriveTypeW        = kernel32DLL.NewProc("GetDriveTypeW")
	procGetPerformanceInfo   = kernel32DLL.NewProc("K32GetPerformanceInfo")
)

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

// PERFORMANCE_INFORMATION matches Windows x64 ABI (104 bytes).
type performanceInformation struct {
	Cb                uint32
	_                 uint32
	CommitTotal       uintptr
	CommitLimit       uintptr
	CommitPeak        uintptr
	PhysicalTotal     uintptr
	PhysicalAvailable uintptr
	SystemCache       uintptr
	KernelTotal       uintptr
	KernelPaged       uintptr
	KernelNonpaged    uintptr
	PageSize          uintptr
	HandleCount       uint32
	ProcessCount      uint32
	ThreadCount       uint32
	_                 uint32
}

func runWSLMonitorScript(ctx context.Context, wslPath, distro string) (string, error) {
	if wslPath == "" || distro == "" {
		return "", errors.New("当前本地终端不支持资源监控")
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, wslPath, "-d", distro, "--", "sh", "-c", monitorScriptBody)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW,
	}
	out := &boundedOutput{limit: 64 << 10}
	cmd.Stdout = out
	err := cmd.Run()
	if cmdCtx.Err() != nil {
		return "", errors.New("采集服务器资源超时")
	}
	if err != nil && out.Len() == 0 {
		return "", errors.New("当前本地终端不支持资源监控")
	}
	return out.String(), nil
}

func collectLocalMetrics(prev monitorState, now time.Time) (ServerMetrics, monitorState, error) {
	result := newBaseMetrics()
	next := monitorState{at: now}
	valid := false

	result.CPUCores = runtime.NumCPU()

	if total, idle, user, sys, ok := sampleWindowsCPU(); ok {
		valid = true
		next.hasCPU = true
		next.cpuTotal = total
		next.cpuIdle = idle
		next.cpuUser = user
		next.cpuSys = sys
		if prev.hasCPU && total > prev.cpuTotal && idle >= prev.cpuIdle {
			dTotal := float64(total - prev.cpuTotal)
			dIdle := float64(idle - prev.cpuIdle)
			result.CPUPercent = clampPercent((1 - dIdle/dTotal) * 100)
			if user >= prev.cpuUser {
				result.CPUUserPercent = clampPercent(float64(user-prev.cpuUser) / dTotal * 100)
			}
			if sys >= prev.cpuSys {
				result.CPUSysPercent = clampPercent(float64(sys-prev.cpuSys) / dTotal * 100)
			}
		}
	}

	if mem, ok := sampleWindowsMemory(); ok {
		valid = true
		result.MemUsed = mem.used
		result.MemTotal = mem.total
		result.MemAvail = mem.avail
		result.MemPercent = clampPercent(float64(mem.used) / float64(mem.total) * 100)
		if mem.commitTotal > 0 {
			result.SwapUsed = mem.commitUsed
			result.SwapTotal = mem.commitTotal
			result.SwapPercent = clampPercent(float64(mem.commitUsed) / float64(mem.commitTotal) * 100)
			result.SwapKind = "commit"
		}
	}

	if perf, ok := sampleWindowsPerformanceInfo(); ok {
		if perf.systemCache > 0 && perf.systemCache <= result.MemTotal {
			result.MemCached = perf.systemCache
		}
		if perf.commitTotal > 0 {
			result.SwapUsed = perf.commitUsed
			result.SwapTotal = perf.commitTotal
			result.SwapPercent = clampPercent(float64(perf.commitUsed) / float64(perf.commitTotal) * 100)
			result.SwapKind = "commit"
		}
		result.ProcsTotal = perf.procsTotal
	}

	if disks := sampleWindowsDisks(); len(disks) > 0 {
		valid = true
		result.Disks = disks
		primary := disks[0]
		result.DiskLabel = primary.Mount
		result.DiskUsed = primary.Used
		result.DiskTotal = primary.Total
		result.DiskPercent = primary.Percent
	}

	if rx, tx, ifaces, ok := sampleWindowsNetwork(); ok {
		next.hasNet = true
		next.netRx = rx
		next.netTx = tx
		next.netIfaces = ifaces
		result.NetRxTotal = rx
		result.NetTxTotal = tx
		dt := now.Sub(prev.at).Seconds()
		if prev.hasNet && dt > 0 {
			result.NetRxPerSec, result.NetTxPerSec = sumNetRate(ifaces, prev.netIfaces, rx, tx, prev.netRx, prev.netTx, dt)
		}
		result.NetInterfaces = buildNetMetrics(ifaces, prev.netIfaces, prev.hasNet, dt, true)
	}

	if up := sampleWindowsUptime(); up > 0 {
		result.UptimeSeconds = up
	}

	if !valid {
		return ServerMetrics{}, prev, errors.New("无法读取本机资源信息")
	}
	return result, next, nil
}

func filetimeToUint64(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

func sampleWindowsCPU() (total, idle, user, sys uint64, ok bool) {
	var idleFT, kernelFT, userFT windows.Filetime
	r1, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idleFT)),
		uintptr(unsafe.Pointer(&kernelFT)),
		uintptr(unsafe.Pointer(&userFT)),
	)
	if r1 == 0 {
		return 0, 0, 0, 0, false
	}
	// On Windows, kernel time includes idle time.
	idle = filetimeToUint64(idleFT)
	kernel := filetimeToUint64(kernelFT)
	user = filetimeToUint64(userFT)
	if kernel > idle {
		sys = kernel - idle
	}
	total = kernel + user
	return total, idle, user, sys, total > 0
}

type windowsMemSample struct {
	used        uint64
	total       uint64
	avail       uint64
	commitUsed  uint64
	commitTotal uint64
}

func sampleWindowsMemory() (windowsMemSample, bool) {
	var st memoryStatusEx
	st.Length = uint32(unsafe.Sizeof(st))
	r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st)))
	if r1 == 0 || st.TotalPhys == 0 {
		return windowsMemSample{}, false
	}
	avail := min(st.AvailPhys, st.TotalPhys)
	commitAvail := min(st.AvailPageFile, st.TotalPageFile)
	return windowsMemSample{
		used:        st.TotalPhys - avail,
		total:       st.TotalPhys,
		avail:       avail,
		commitUsed:  st.TotalPageFile - commitAvail,
		commitTotal: st.TotalPageFile,
	}, true
}

type windowsPerfSample struct {
	systemCache uint64
	commitUsed  uint64
	commitTotal uint64
	procsTotal  int
}

func sampleWindowsPerformanceInfo() (windowsPerfSample, bool) {
	var info performanceInformation
	size := uint32(unsafe.Sizeof(info))
	info.Cb = size
	r1, _, _ := procGetPerformanceInfo.Call(uintptr(unsafe.Pointer(&info)), uintptr(size))
	if r1 == 0 || info.PageSize == 0 {
		return windowsPerfSample{}, false
	}
	page := uint64(info.PageSize)
	return windowsPerfSample{
		systemCache: uint64(info.SystemCache) * page,
		commitUsed:  uint64(info.CommitTotal) * page,
		commitTotal: uint64(info.CommitLimit) * page,
		procsTotal:  int(info.ProcessCount),
	}, true
}

func windowsSystemDriveRoot() string {
	drive := strings.TrimSpace(os.Getenv("SystemDrive"))
	if len(drive) != 2 || drive[1] != ':' {
		drive = "C:"
	}
	return strings.ToUpper(filepath.Clean(drive + `\`))
}

func sampleWindowsDisk(root string) (DiskMetric, bool) {
	ptr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return DiskMetric{}, false
	}
	var freeCaller, totalBytes, freeTotal uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeCaller, &totalBytes, &freeTotal); err != nil || totalBytes == 0 {
		return DiskMetric{}, false
	}
	free := min(freeTotal, totalBytes)
	used := totalBytes - free
	var label, fsType string
	var volName [261]uint16
	var fsName [261]uint16
	if err := windows.GetVolumeInformation(ptr, &volName[0], uint32(len(volName)), nil, nil, nil, &fsName[0], uint32(len(fsName))); err == nil {
		label = strings.TrimSpace(windows.UTF16ToString(volName[:]))
		fsType = strings.TrimSpace(windows.UTF16ToString(fsName[:]))
	}
	return DiskMetric{
		Mount:      root,
		Label:      label,
		Filesystem: fsType,
		Used:       used,
		Total:      totalBytes,
		Percent:    clampPercent(float64(used) / float64(totalBytes) * 100),
	}, true
}

func sampleWindowsDisks() []DiskMetric {
	const driveFixed = 3

	sysRoot := windowsSystemDriveRoot()
	mask, _, _ := procGetLogicalDrives.Call()
	var disks []DiskMetric
	if mask != 0 {
		for i := range 26 {
			if mask&(1<<uint(i)) == 0 {
				continue
			}
			root := string(rune('A'+i)) + `:\`
			ptr, err := windows.UTF16PtrFromString(root)
			if err != nil {
				continue
			}
			driveType, _, _ := procGetDriveTypeW.Call(uintptr(unsafe.Pointer(ptr)))
			if driveType != driveFixed {
				continue
			}
			if metric, ok := sampleWindowsDisk(root); ok {
				disks = append(disks, metric)
			}
		}
	}
	if len(disks) == 0 {
		if metric, ok := sampleWindowsDisk(sysRoot); ok {
			disks = append(disks, metric)
		}
	}
	slices.SortFunc(disks, func(a, b DiskMetric) int {
		if a.Mount == sysRoot && b.Mount != sysRoot {
			return -1
		}
		if b.Mount == sysRoot && a.Mount != sysRoot {
			return 1
		}
		return strings.Compare(a.Mount, b.Mount)
	})
	return disks
}

func sampleWindowsNetwork() (rx, tx uint64, ifaces map[string]netCounters, ok bool) {
	const (
		ifTypeLoopback   = 24
		ifTypeTunnel     = 131
		flagFilterIface  = 1 << 1
		operStatusUp     = 1 // IfOperStatusUp
	)
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &table); err != nil || table == nil {
		return 0, 0, nil, false
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))

	rows := unsafe.Slice(&table.Table[0], table.NumEntries)
	ifaces = make(map[string]netCounters)
	for i := range rows {
		r := &rows[i]
		if r.Type == ifTypeLoopback || r.Type == ifTypeTunnel || r.PhysicalAddressLength == 0 || r.OperStatus != operStatusUp {
			continue
		}
		if r.InterfaceAndOperStatusFlags&flagFilterIface != 0 {
			continue
		}
		name := strings.TrimSpace(windows.UTF16ToString(r.Alias[:]))
		if name == "" {
			name = strings.TrimSpace(windows.UTF16ToString(r.Description[:]))
		}
		rx += r.InOctets
		tx += r.OutOctets
		ok = true
		if name != "" {
			prev := ifaces[name]
			prev.rx += r.InOctets
			prev.tx += r.OutOctets
			ifaces[name] = prev
		}
	}
	return rx, tx, ifaces, ok
}

func sampleWindowsUptime() uint64 {
	r1, _, _ := procGetTickCount64.Call()
	return uint64(r1) / 1000
}
