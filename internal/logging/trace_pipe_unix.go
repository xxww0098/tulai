//go:build unix

package logging

import (
	"io"

	"golang.org/x/sys/unix"
)

// os.File.Write 对标准错误的 EPIPE 会触发 SIGPIPE，终止仍在跑任务的桌面进程。
// 仅对这份可选的控制台副本直接写入，让错误返回给 traceWriter，不改变进程信号处理。
func (w consoleMirror) Write(p []byte) (int, error) {
	n, err := unix.Write(int(w.Fd()), p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	return max(n, 0), err
}
