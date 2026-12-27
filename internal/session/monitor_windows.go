package session

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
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

	iphlpapiDLL     = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetIfTable  = iphlpapiDLL.NewProc("GetIfTable")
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

// MIB_IFROW matches the fixed Windows IP Helper ABI (860 bytes).
type mibIfRow struct {
	Name            [256]uint16
	Index           uint32
	Type            uint32
	Mtu             uint32
	Speed           uint32
	PhysAddrLen     uint32
	PhysAddr        [8]byte
	AdminStatus     uint32
	OperStatus      uint32
	LastChange      uint32
	InOctets        uint32
	InUcastPkts     uint32
	InNUcastPkts    uint32
	InDiscards      uint32
	InErrors        uint32
	InUnknownProtos uint32
	OutOctets       uint32
	OutUcastPkts    uint32
	OutNUcastPkts   uint32
	OutDiscards     uint32
	OutErrors       uint32
	OutQLen         uint32
	DescrLen        uint32
	Descr           [256]byte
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
	out := &boundedOutput{limit: 32 << 10}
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
	result := ServerMetrics{
		CPUPercent:  -1,
		NetRxPerSec: -1,
		NetTxPerSec: -1,
		Load1:       -1,
	}
	next := monitorState{at: now}
	valid := false

	if total, idle, ok := sampleWindowsCPU(); ok {
		valid = true
		next.hasCPU = true
		next.cpuTotal = total
		next.cpuIdle = idle
		if prev.hasCPU && total > prev.cpuTotal && idle >= prev.cpuIdle {
			dTotal := float64(total - prev.cpuTotal)
			dIdle := float64(idle - prev.cpuIdle)
			result.CPUPercent = clampPercent((1 - dIdle/dTotal) * 100)
		}
	}

	if used, total, ok := sampleWindowsMemory(); ok {
		valid = true
		result.MemUsed = used
		result.MemTotal = total
		result.MemPercent = clampPercent(float64(used) / float64(total) * 100)
	}

	if label, used, total, ok := sampleWindowsSystemDisk(); ok {
		valid = true
		result.DiskLabel = label
		result.DiskUsed = used
		result.DiskTotal = total
		result.DiskPercent = clampPercent(float64(used) / float64(total) * 100)
	}

	if rx, tx, ok := sampleWindowsNetwork(); ok {
		next.hasNet = true
		next.netRx = rx
		next.netTx = tx
		if prev.hasNet {
			dt := now.Sub(prev.at).Seconds()
			if dt > 0 {
				if rx >= prev.netRx {
					result.NetRxPerSec = float64(rx-prev.netRx) / dt
				} else {
					result.NetRxPerSec = 0
				}
				if tx >= prev.netTx {
					result.NetTxPerSec = float64(tx-prev.netTx) / dt
				} else {
					result.NetTxPerSec = 0
				}
			}
		}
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

func sampleWindowsCPU() (total, idle uint64, ok bool) {
	var idleFT, kernelFT, userFT windows.Filetime
	r1, _, _ := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idleFT)),
		uintptr(unsafe.Pointer(&kernelFT)),
		uintptr(unsafe.Pointer(&userFT)),
	)
	if r1 == 0 {
		return 0, 0, false
	}
	// On Windows, kernel time includes idle time.
	idle = filetimeToUint64(idleFT)
	total = filetimeToUint64(kernelFT) + filetimeToUint64(userFT)
	return total, idle, total > 0
}

func sampleWindowsMemory() (used, total uint64, ok bool) {
	var st memoryStatusEx
	st.Length = uint32(unsafe.Sizeof(st))
	r1, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st)))
	if r1 == 0 || st.TotalPhys == 0 {
		return 0, 0, false
	}
	avail := min(st.AvailPhys, st.TotalPhys)
	return st.TotalPhys - avail, st.TotalPhys, true
}

func sampleWindowsSystemDisk() (label string, used, total uint64, ok bool) {
	drive := strings.TrimSpace(os.Getenv("SystemDrive"))
	if len(drive) != 2 || drive[1] != ':' {
		drive = "C:"
	}
	root := filepath.Clean(drive + `\`)
	ptr, err := windows.UTF16PtrFromString(root)
	if err != nil {
		return "", 0, 0, false
	}
	var freeCaller, totalBytes, freeTotal uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeCaller, &totalBytes, &freeTotal); err != nil || totalBytes == 0 {
		return "", 0, 0, false
	}
	free := min(freeTotal, totalBytes)
	return root, totalBytes - free, totalBytes, true
}

func sampleWindowsNetwork() (rx, tx uint64, ok bool) {
	const (
		ifTypeLoopback   = 24
		ifTypeTunnel     = 131
		operStatusUp     = 4 // IF_OPER_STATUS_CONNECTED / OPERATIONAL
		errorInsuffBuf   = 122
	)
	var size uint32
	ret, _, _ := procGetIfTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if ret != errorInsuffBuf || size < 4 {
		return 0, 0, false
	}
	buf := make([]byte, size)
	ret, _, _ = procGetIfTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if ret != 0 {
		return 0, 0, false
	}
	count := *(*uint32)(unsafe.Pointer(&buf[0]))
	rowSize := unsafe.Sizeof(mibIfRow{})
	if uintptr(len(buf)) < 4+uintptr(count)*rowSize {
		return 0, 0, false
	}
	rows := unsafe.Slice((*mibIfRow)(unsafe.Pointer(&buf[4])), count)
	for i := range rows {
		r := &rows[i]
		if r.Type == ifTypeLoopback || r.Type == ifTypeTunnel || r.PhysAddrLen == 0 || r.OperStatus < operStatusUp {
			continue
		}
		rx += uint64(r.InOctets)
		tx += uint64(r.OutOctets)
		ok = true
	}
	return rx, tx, ok
}

func sampleWindowsUptime() uint64 {
	r1, _, _ := procGetTickCount64.Call()
	return uint64(r1) / 1000
}
