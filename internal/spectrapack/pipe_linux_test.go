package spectrapack

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestOpenRejectsNamedPipeWithoutWaitingForAWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "music-visuals.zip")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	outcome := make(chan error, 1)
	go func() {
		_, err := Open(path)
		outcome <- err
	}()
	select {
	case err := <-outcome:
		if !errors.Is(err, errNotRegularPack) {
			t.Fatalf("want not a regular file, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("opening a pack blocked on a pipe")
	}
}
