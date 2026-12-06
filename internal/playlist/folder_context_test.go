package playlist

import (
	"context"
	"errors"
	"testing"
)

func TestFolderContextCanceledBeforeWalk(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	paths, skipped, err := FolderContext(ctx, t.TempDir(), true)
	if !errors.Is(err, context.Canceled) || len(paths) != 0 || skipped != 0 {
		t.Fatalf("got paths=%v skipped=%d err=%v", paths, skipped, err)
	}
}
