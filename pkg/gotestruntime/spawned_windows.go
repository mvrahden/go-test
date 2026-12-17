//go:build windows

package gotestruntime

import (
	"os"
	"slices"
	"syscall"
	"time"
	"unsafe"
)

var queryJob = syscall.NewLazyDLL("kernel32.dll").NewProc("QueryInformationJobObject")

// Information classes of QueryInformationJobObject.
const (
	jobBasicAccounting = 1
	jobProcessIDs      = 3
)

// jobAccounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobAccounting struct {
	TotalUserTime, TotalKernelTime                     int64
	ThisPeriodTotalUserTime, ThisPeriodTotalKernelTime int64
	TotalPageFaultCount, TotalProcesses                uint32
	ActiveProcesses, TotalTerminatedProcesses          uint32
}

// jobProcesses is JOBOBJECT_BASIC_PROCESS_ID_LIST.
type jobProcesses struct {
	Assigned, Listed uint32
	IDs              [64]uintptr
}

// jobAtStart is how many processes the job the runner put this process in
// had held before any test ran: the process and the host of its console. 0
// when that is not known.
var jobAtStart uint32

// adoptWait bounds the wait for the runner to put this process in its job,
// which it does right after starting it.
const adoptWait = 250 * time.Millisecond

// noteStart keeps jobAtStart.
func noteStart() {
	for began := time.Now(); !inOwnJob(); time.Sleep(time.Millisecond) {
		if time.Since(began) > adoptWait {
			return
		}
	}
	jobAtStart = jobTotal()
}

// inOwnJob reports whether this process is in a job its parent is not in. The
// parent's own job, which this process starts out in, is not the runner's.
func inOwnJob() bool {
	var list jobProcesses
	ok, _, _ := queryJob.Call(0, jobProcessIDs, uintptr(unsafe.Pointer(&list)), unsafe.Sizeof(list), 0)
	return ok != 0 && !slices.Contains(list.IDs[:min(int(list.Listed), len(list.IDs))], uintptr(os.Getppid()))
}

// jobTotal is how many processes this process's job has held, the ended ones
// included; 0 when it cannot be read.
func jobTotal() uint32 {
	var info jobAccounting
	ok, _, _ := queryJob.Call(0, jobBasicAccounting, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
	if ok == 0 {
		return 0
	}
	return info.TotalProcesses
}

// startedProgram reports whether the job has held another process since the
// start. When the start or the job is not known, it reads as a child.
func startedProgram() bool {
	return jobAtStart == 0 || jobTotal() != jobAtStart
}
