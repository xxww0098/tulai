// Package fingerprint adapts managed browser sessions to Tulai's page actions and local handles.
package fingerprint

import (
	"errors"
	"strconv"
	"strings"
	"sync"

	"github.com/xxww0098/tulai/fingerprint/kernel"
)

var registry sync.Map

func Endpoint(port int) string                   { return "fingerprint://" + strconv.Itoa(port) }
func Register(port int, process *kernel.Process) { registry.Store(Endpoint(port), process) }
func Unregister(port int, process *kernel.Process) {
	registry.CompareAndDelete(Endpoint(port), process)
}

func Find(endpoint string) (*kernel.Process, error) {
	value, ok := registry.Load(strings.TrimSpace(endpoint))
	if !ok {
		return nil, errors.New("账号窗口尚未打开")
	}
	p := value.(*kernel.Process)
	if !p.Alive() {
		return nil, errors.New("账号窗口已关闭")
	}
	return p, nil
}
