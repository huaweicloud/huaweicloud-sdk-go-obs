package obs

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestUploadPartsWithoutCheckpoint(t *testing.T) {
	cp := &UploadCheckpoint{UploadParts: []UploadPartInfo{{PartSize: 2}, {PartSize: 3}}}
	var completed int64
	for _, part := range []int{2, 1} {
		result := &UploadPartOutput{ETag: []string{"first", "second"}[part-1]}
		if err := handleUploadTaskResult(result, cp, part, false, "", nil, &completed, nil); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []string{"first", "second"} {
		if part := cp.UploadParts[i]; !part.IsCompleted || part.Etag != want {
			t.Errorf("part %d: got %+v, want completed with ETag %q", i+1, part, want)
		}
	}
	if completed != 5 {
		t.Errorf("completed bytes = %d, want 5", completed)
	}
}

func TestUploadPartFailureDoesNotMarkComplete(t *testing.T) {
	cp := &UploadCheckpoint{UploadParts: []UploadPartInfo{{PartSize: 2}}}
	var completed int64
	failed := errors.New("part failed")
	if err := handleUploadTaskResult(failed, cp, 1, false, "", nil, &completed, nil); err != failed {
		t.Fatalf("got %v, want %v", err, failed)
	}
	if cp.UploadParts[0].IsCompleted || completed != 0 {
		t.Fatal("failed part counted as completed")
	}
}

func TestUploadCheckpointPersistsBeforeFinalFlush(t *testing.T) {
	path := filepath.Join(t.TempDir(), "upload.xml")
	cp := &UploadCheckpoint{UploadParts: []UploadPartInfo{{PartSize: 2}, {PartSize: 3}}}
	writer := NewCheckpointAsyncWriter(cp, path)
	defer writer.Shutdown()
	var completed int64
	if err := handleUploadTaskResult(&UploadPartOutput{ETag: "one"}, cp, 1, true, path, writer, &completed, nil); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		var saved UploadCheckpoint
		if err := loadCheckpointFile(path, &saved); err == nil && len(saved.UploadParts) == 2 {
			if saved.UploadParts[0].IsCompleted && saved.UploadParts[0].Etag == "one" && !saved.UploadParts[1].IsCompleted {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("first part not persisted before final flush")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := handleUploadTaskResult(&UploadPartOutput{ETag: "two"}, cp, 2, true, path, writer, &completed, nil); err != nil {
		t.Fatal(err)
	}
	if err := writer.SyncFlush(); err != nil {
		t.Fatal(err)
	}
	if cp.UploadParts[1].Etag != "two" || !cp.UploadParts[1].IsCompleted {
		t.Fatal("last part missing after final flush")
	}
}
