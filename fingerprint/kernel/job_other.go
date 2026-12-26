//go:build !windows

package kernel

type processJob struct{}

func attachProcessJob(int) *processJob { return nil }

func (*processJob) Close() {}
