//go:build !windows

package fingerprint

type processJob struct{}

func attachProcessJob(int) *processJob { return nil }

func (*processJob) Close() {}
