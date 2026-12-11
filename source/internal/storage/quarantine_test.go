package storage

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestQuarantineVersionedPreservesBothSidesAndLiveFile(t *testing.T) {
	store, err := New(t.TempDir(), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnableVersioning("node-a"); err != nil {
		t.Fatal(err)
	}
	if err := store.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}

	localBody := []byte("original local content")
	remoteBody := []byte("conflicting remote content")
	local := Metadata{
		Name: "report.txt", Size: int64(len(localBody)),
		SHA256: versionTestDigest(localBody), Version: 5, WriterID: "node-b",
	}
	remote := Metadata{
		Name: "report.txt", Size: int64(len(remoteBody)),
		SHA256: versionTestDigest(remoteBody), Version: 5, WriterID: "node-b",
	}

	if _, err := store.PutVersioned(
		context.Background(), local.Name, bytes.NewReader(localBody), local,
	); err != nil {
		t.Fatal(err)
	}

	id, err := store.QuarantineVersioned(
		context.Background(), local, remote, bytes.NewReader(remoteBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(id) != 64 {
		t.Fatalf("expected SHA-256 quarantine ID, got %q", id)
	}

	quarantinePath := filepath.Join(store.versionStateDir, quarantineDirectoryName, id)
	for name, want := range map[string][]byte{
		"local.data":  localBody,
		"remote.data": remoteBody,
	} {
		got, err := os.ReadFile(filepath.Join(quarantinePath, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: got %q, want %q", name, got, want)
		}
	}

	live, metadata, err := store.Open(local.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	gotLive, err := os.ReadFile(filepath.Join(store.root, local.Name))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotLive, localBody) || metadata != local {
		t.Fatalf("live file changed: metadata=%+v", metadata)
	}
}

func TestQuarantineVersionedIsIdempotentAndDetectsTampering(t *testing.T) {
	store, err := New(t.TempDir(), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnableVersioning("node-a"); err != nil {
		t.Fatal(err)
	}
	if err := store.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}

	localBody := []byte("local")
	remoteBody := []byte("remote")
	local := Metadata{
		Name: "same.txt", Size: int64(len(localBody)),
		SHA256: versionTestDigest(localBody), Version: 3, WriterID: "node-b",
	}
	remote := Metadata{
		Name: "same.txt", Size: int64(len(remoteBody)),
		SHA256: versionTestDigest(remoteBody), Version: 3, WriterID: "node-b",
	}
	if _, err := store.PutVersioned(
		context.Background(), local.Name, bytes.NewReader(localBody), local,
	); err != nil {
		t.Fatal(err)
	}

	firstID, err := store.QuarantineVersioned(
		context.Background(), local, remote, bytes.NewReader(remoteBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := store.QuarantineVersioned(
		context.Background(), local, remote, bytes.NewReader(remoteBody),
	)
	if err != nil {
		t.Fatal(err)
	}
	if firstID != secondID {
		t.Fatalf("quarantine IDs differ: %s != %s", firstID, secondID)
	}

	remotePath := filepath.Join(
		store.versionStateDir, quarantineDirectoryName, firstID, "remote.data",
	)
	if err := os.WriteFile(remotePath, []byte("tampered"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = store.QuarantineVersioned(
		context.Background(), local, remote, bytes.NewReader(remoteBody),
	)
	if !errors.Is(err, ErrIntegrity) {
		t.Fatalf("expected ErrIntegrity for tampered quarantine, got %v", err)
	}
}

func TestQuarantineVersionedRejectsStaleLocalMetadata(t *testing.T) {
	store, err := New(t.TempDir(), 1024)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnableVersioning("node-a"); err != nil {
		t.Fatal(err)
	}
	if err := store.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}

	oldBody := []byte("old local")
	remoteBody := []byte("same-version conflict")
	oldLocal := Metadata{
		Name: "stale.txt", Size: int64(len(oldBody)),
		SHA256: versionTestDigest(oldBody), Version: 5, WriterID: "node-b",
	}
	remote := Metadata{
		Name: "stale.txt", Size: int64(len(remoteBody)),
		SHA256: versionTestDigest(remoteBody), Version: 5, WriterID: "node-b",
	}
	if _, err := store.PutVersioned(
		context.Background(), oldLocal.Name, bytes.NewReader(oldBody), oldLocal,
	); err != nil {
		t.Fatal(err)
	}

	newBody := []byte("newer local version")
	newer := Metadata{
		Name: oldLocal.Name, Size: int64(len(newBody)),
		SHA256: versionTestDigest(newBody), Version: 6, WriterID: "node-c",
	}
	if _, err := store.PutVersioned(
		context.Background(), newer.Name, bytes.NewReader(newBody), newer,
	); err != nil {
		t.Fatal(err)
	}

	_, err = store.QuarantineVersioned(
		context.Background(), oldLocal, remote, bytes.NewReader(remoteBody),
	)
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected ErrVersionConflict, got %v", err)
	}

	live, metadata, err := store.Open(newer.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer live.Close()
	if metadata != newer {
		t.Fatalf("newer live metadata changed: got %+v want %+v", metadata, newer)
	}
}
