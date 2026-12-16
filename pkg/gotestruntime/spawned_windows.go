//go:build windows

package gotestruntime

import (
	"syscall"
	"unsafe"
)

var queryJob = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryInformationJobObject")

// jobAccounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobAccounting struct {
	TotalUserTime, TotalKernelTime                     int64
	ThisPeriodTotalUserTime, ThisPeriodTotalKernelTime int64
	TotalPageFaultCount, TotalProcesses                uint32
	ActiveProcesses, TotalTerminatedProcesses          uint32
}

// startedProgram reports whether the job the runner put this process in
// has held another process. Outside a job, or when the job cannot be read,
// it reads as a child.
func startedProgram() bool {
	const basicAccounting = 1 // JobObjectBasicAccountingInformation
	var info jobAccounting
	ok, _, _ := queryJob.Call(0, basicAccounting, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	return ok == 0 || info.TotalProcesses > 1
}
