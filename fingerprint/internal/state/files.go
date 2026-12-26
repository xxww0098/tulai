// Package state owns the small, private files shared by the launcher and installer.
package state

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
)

// Read limits both the file type and length before reading untrusted local metadata.
func Read(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("无效的浏览器文件 %s", filepath.Base(path))
	}
	f, err := openShared(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("浏览器文件 %s 过大", filepath.Base(path))
	}
	return data, err
}

// openShared opens a file that another goroutine or process may be replacing
// right now. Windows refuses that open with a sharing violation for as long as
// the replacement holds the entry. The entry is never partial, so the caller
// only has to open it again.
func openShared(path string) (*os.File, error) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		f, err := os.Open(path)
		if err == nil || !inUse(err) || !time.Now().Before(deadline) {
			return f, err
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Write replaces a file in one rename. Each writer stages its own private copy.
func Write(dest string, data []byte) error {
	unchanged := func() bool {
		current, err := Read(dest, int64(len(data)))
		return err == nil && bytes.Equal(current, data)
	}
	if unchanged() {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), "."+filepath.Base(dest)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	// A Windows reader can briefly block replacement. Another writer may have finished.
	for attempt := range 8 {
		if err = os.Rename(tmp.Name(), dest); err == nil || unchanged() {
			return nil
		}
		if attempt < 7 {
			time.Sleep(25 * time.Millisecond)
		}
	}
	return err
}

var ErrBusy = errors.New("浏览器文件已被占用")

// TryLock leaves the lock file in place. Removing it would allow two processes
// to successfully lock different files at the same path.
func TryLock(path string) (func(), error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	name := filepath.Base(path)
	if info, err := root.Lstat(name); err == nil && !info.Mode().IsRegular() {
		return nil, fmt.Errorf("无效的浏览器锁文件 %s", name)
	}
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if errors.Is(err, os.ErrExist) || errors.Is(err, os.ErrNotExist) {
		// Concurrent first creation can return ENOENT from openat on macOS.
		// In both cases another writer has created the stable inode.
		f, err = root.OpenFile(name, os.O_RDWR, 0)
	}
	if err != nil {
		return nil, err
	}
	if err := tryLock(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		unlock(f)
		_ = f.Close()
	}, nil
}

// Lock waits for an OS lock and reports contention once. Process exit also releases it.
func Lock(ctx context.Context, path string, onWait func()) (func(), error) {
	for delay := 5 * time.Millisecond; ; delay = min(2*delay, 200*time.Millisecond) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		release, err := TryLock(path)
		if !errors.Is(err, ErrBusy) {
			return release, err
		}
		if onWait != nil {
			onWait()
			onWait = nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		// Spread simultaneous first launches across the retry interval.
		case <-time.After(delay/2 + rand.N(delay/2)):
		}
	}
}
