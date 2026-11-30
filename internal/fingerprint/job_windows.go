//go:build windows

package fingerprint

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type jobObjectBasicAccountingInfo struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

type processJob struct {
	mu     sync.Mutex
	handle windows.Handle
}

// attachProcessJob binds the launched driver process tree to a Windows Job Object
// configured with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE so no orphaned chrome.exe
// can outlive tulai crashes, updates, or early node.exe exits.
func attachProcessJob(pid int) *processJob {
	if pid <= 0 {
		return nil
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	defer windows.CloseHandle(proc)
	if err := windows.AssignProcessToJobObject(job, proc); err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	return &processJob{handle: job}
}

func jobActiveProcesses(h windows.Handle) (uint32, bool) {
	var acct jobObjectBasicAccountingInfo
	err := windows.QueryInformationJobObject(
		h,
		windows.JobObjectBasicAccountingInformation,
		uintptr(unsafe.Pointer(&acct)),
		uint32(unsafe.Sizeof(acct)),
		nil,
	)
	if err != nil {
		return 0, false
	}
	return acct.ActiveProcesses, true
}

// Close waits briefly for Chromium child processes to finish flushing profile locks,
// then terminates any remaining processes in the job before closing the job handle.
func (j *processJob) Close() {
	if j == nil {
		return
	}
	j.mu.Lock()
	h := j.handle
	j.handle = 0
	j.mu.Unlock()
	if h == 0 {
		return
	}
	defer windows.CloseHandle(h)

	graceDeadline := time.Now().Add(1500 * time.Millisecond)
	for {
		active, ok := jobActiveProcesses(h)
		if !ok || active == 0 {
			return
		}
		if time.Now().After(graceDeadline) {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	_ = windows.TerminateJobObject(h, 1)
	killDeadline := time.Now().Add(2000 * time.Millisecond)
	for {
		active, ok := jobActiveProcesses(h)
		if !ok || active == 0 || time.Now().After(killDeadline) {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}
