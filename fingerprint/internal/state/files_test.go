package state

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestLockWaitCancellationAndReuse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "owner.lock")
	owner, err := TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if release, err := TryLock(path); !errors.Is(err, ErrBusy) {
		if release != nil {
			release()
		}
		t.Fatalf("concurrent owner got %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	waiting := make(chan struct{}, 1)
	acquired := make(chan error, 1)
	go func() {
		release, err := Lock(ctx, path, func() { waiting <- struct{}{} })
		if release != nil {
			release()
		}
		acquired <- err
	}()
	select {
	case <-waiting:
	case <-ctx.Done():
		t.Fatal("missing wait progress")
	}
	cancel()
	if err := <-acquired; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled waiter acquired lock: %v", err)
	}
	owner()
	next, err := Lock(t.Context(), path, func() { t.Fatal("exited owner still holds lock") })
	if err != nil {
		t.Fatal(err)
	}
	next()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stable lock file disappeared: %v", err)
	}
}

func TestConcurrentReplacementsReadWholeFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "record.json")
	const size = 16384
	if err := Write(path, bytes.Repeat([]byte{1}, size)); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			payload := bytes.Repeat([]byte{byte(i + 1)}, size)
			for range 8 {
				if err := Write(path, payload); err != nil {
					t.Error(err)
					return
				}
				data, err := Read(path, size)
				if err != nil || len(data) != size || !bytes.Equal(data, bytes.Repeat(data[:1], size)) {
					t.Errorf("partial replacement: %d bytes, err %v", len(data), err)
					return
				}
			}
		})
	}
	wg.Wait()
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("temporary files: %v, %v", files, err)
	}
	if _, err := Read(path, size-1); err == nil {
		t.Fatal("oversized metadata accepted")
	}
	if _, err := Read(dir, size); err == nil {
		t.Fatal("directory accepted as file")
	}
}

func TestMetadataAndLockRefuseSymbolicLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "file")
	link := filepath.Join(dir, "link")
	if err := Write(target, []byte("original")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
	if _, err := Read(link, 1024); err == nil {
		t.Fatal("metadata followed link")
	}
	if release, err := TryLock(link); err == nil {
		release()
		t.Fatal("lock followed link")
	}
	if err := Write(link, []byte("replacement")); err != nil {
		t.Fatal(err)
	}
	if data, err := Read(target, 1024); err != nil || string(data) != "original" {
		t.Fatalf("replaced symlink target: %q, %v", data, err)
	}
}
