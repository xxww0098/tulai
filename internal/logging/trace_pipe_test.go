//go:build unix

package logging

import (
	"bytes"
	"log"
	"os"
	"os/exec"
	"testing"
)

// 文件写入返回 EPIPE 的测试替身无法模拟标准错误管道断开时的进程级 SIGPIPE。
func TestDetachedStderrDoesNotStopQueueLogging(t *testing.T) {
	if os.Getenv("TULAI_LOG_PIPE_CHILD") == "1" {
		if err := Open(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		defer Close()
		log.SetOutput(ConsoleWriter())
		Event(Line{Stage: "queue", Msg: "任务开始"})
		log.Print("启动受管浏览器")
		Event(Line{Stage: "queue", Msg: "任务结束"})
		data, err := os.ReadFile(Path())
		if err != nil || !bytes.Contains(data, []byte("任务结束")) {
			t.Fatalf("日志未写完: %v", err)
		}
		return
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestDetachedStderrDoesNotStopQueueLogging$")
	child.Env = append(os.Environ(), "TULAI_LOG_PIPE_CHILD=1")
	child.Stderr = writer
	if out, err := child.Output(); err != nil {
		t.Fatalf("控制台管道断开时日志不应中断队列: %v\n%s", err, out)
	}
}
