package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.edu/6cc545/cw1/internal/membership"
)

func writeMigrationFixture(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateLegacySecureStateCopiesAndIsIdempotent(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")
	stateDir := filepath.Join(dataDir, "state")

	fixtures := []struct {
		oldName string
		newName string
		data    []byte
	}{
		{"files.json", "files.json", []byte(`{"files":[]}`)},
		{"versioning.json", "versioning.json", []byte(`{"version":2}`)},
		{"file-commit.json", "file-commit.json", []byte(`{"commit":"abc"}`)},
	}

	for _, fixture := range fixtures {
		writeMigrationFixture(t, filepath.Join(legacyDir, fixture.oldName), fixture.data)
	}

	if err := migrateLegacySecureState(dataDir); err != nil {
		t.Fatalf("first migration failed: %v", err)
	}

	for _, fixture := range fixtures {
		got, err := os.ReadFile(filepath.Join(stateDir, fixture.newName))
		if err != nil {
			t.Fatalf("read migrated %s: %v", fixture.newName, err)
		}
		if string(got) != string(fixture.data) {
			t.Errorf("%s: got %q, want %q", fixture.newName, got, fixture.data)
		}

		info, err := os.Stat(filepath.Join(stateDir, fixture.newName))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Errorf("%s permissions = %o, want 600", fixture.newName, info.Mode().Perm())
		}

		// Migration must preserve the legacy source.
		if _, err := os.Stat(filepath.Join(legacyDir, fixture.oldName)); err != nil {
			t.Errorf("legacy source %s was not preserved: %v", fixture.oldName, err)
		}
	}

	if err := migrateLegacySecureState(dataDir); err != nil {
		t.Fatalf("second migration should be idempotent: %v", err)
	}
}

func TestMigrateLegacySecureStateWithoutLegacyDirectory(t *testing.T) {
	dataDir := t.TempDir()

	if err := migrateLegacySecureState(dataDir); err != nil {
		t.Fatalf("migration without legacy state should succeed: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dataDir, "state")); err != nil {
		t.Fatalf("state directory was not created: %v", err)
	} else if !info.IsDir() {
		t.Fatal("state path is not a directory")
	}
}

func TestMigrateLegacySecureStateRejectsConflictingDestination(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")
	stateDir := filepath.Join(dataDir, "state")

	writeMigrationFixture(t, filepath.Join(legacyDir, "files.json"), []byte("legacy"))
	writeMigrationFixture(t, filepath.Join(stateDir, "files.json"), []byte("newer"))

	err := migrateLegacySecureState(dataDir)
	if err == nil || !strings.Contains(err.Error(), "conflicting state") {
		t.Fatalf("expected conflicting destination error, got %v", err)
	}

	got, readErr := os.ReadFile(filepath.Join(stateDir, "files.json"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "newer" {
		t.Fatalf("existing destination was changed: %q", got)
	}
}

func TestMigrateLegacySecureStateRejectsSymlinkSource(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")
	outside := filepath.Join(dataDir, "outside.json")
	link := filepath.Join(legacyDir, "files.json")

	writeMigrationFixture(t, outside, []byte("outside"))
	if err := os.MkdirAll(legacyDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}

	err := migrateLegacySecureState(dataDir)
	if err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("expected symlink source to be rejected, got %v", err)
	}
}

func TestMigrateLegacySecureStateRejectsNonRegularSource(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")

	if err := os.MkdirAll(filepath.Join(legacyDir, "files.json"), 0700); err != nil {
		t.Fatal(err)
	}

	err := migrateLegacySecureState(dataDir)
	if err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("expected non-regular source to be rejected, got %v", err)
	}
}

func TestMigrateLegacySecureStateRejectsOversizedSource(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")
	oversized := make([]byte, maxMigratedVersionStateBytes+1)
	writeMigrationFixture(t, filepath.Join(legacyDir, "files.json"), oversized)

	err := migrateLegacySecureState(dataDir)
	if err == nil || !strings.Contains(err.Error(), "exceeds size limit") {
		t.Fatalf("expected oversized source to be rejected, got %v", err)
	}
}

func TestMigrateMembershipStateMergesAndLoads(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")
	stateDir := filepath.Join(dataDir, "state")

	legacy := []byte(`{"version":1,"local_incarnation":4,"peers":[{"id":"node-b","incarnation":3,"sequence":5}]}`)
	existing := []byte(`{"node-b":[3,7],"node-c":[2,9]}`)
	writeMigrationFixture(t, filepath.Join(legacyDir, "membership.json"), legacy)
	writeMigrationFixture(t, filepath.Join(stateDir, "watermarks.json"), existing)

	if err := migrateLegacySecureState(dataDir); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	// The original legacy source must remain untouched.
	gotLegacy, err := os.ReadFile(filepath.Join(legacyDir, "membership.json"))
	if err != nil || string(gotLegacy) != string(legacy) {
		t.Fatalf("legacy source was changed: %v", err)
	}

	table, err := membership.NewPersistent(8, time.Second, filepath.Join(stateDir, "watermarks.json"))
	if err != nil {
		t.Fatalf("migrated state did not load: %v", err)
	}
	watermarks := table.Watermarks()
	if watermarks["node-b"] != [2]uint64{3, 7} {
		t.Fatalf("node-b watermark = %v, want [3 7]", watermarks["node-b"])
	}
	if watermarks["node-c"] != [2]uint64{2, 9} {
		t.Fatalf("node-c watermark = %v, want [2 9]", watermarks["node-c"])
	}
	if table.Incarnation() != 5 {
		t.Fatalf("local incarnation = %d, want 5", table.Incarnation())
	}

	replay := membership.Announcement{
		ID: "node-b", Address: "https://node-b:9444",
		Incarnation: 3, Sequence: 7,
	}
	if err := table.Accept(replay, "node-b", time.Now()); err != membership.ErrReplay {
		t.Fatalf("replayed announcement error = %v, want ErrReplay", err)
	}

	if err := migrateLegacySecureState(dataDir); err != nil {
		t.Fatalf("second migration failed: %v", err)
	}
}

func TestMigrateLegacySecureStateMergesVersionManifest(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")
	stateDir := filepath.Join(dataDir, "state")

	legacy := []byte(`{"format":1,"clock":7,"files":[{"name":"old.txt","size":3,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":7,"writer_id":"node-a"}]}`)
	current := []byte(`{"format":1,"clock":8,"files":[{"name":"new.txt","size":3,"sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","version":8,"writer_id":"node-a"}]}`)

	writeMigrationFixture(t, filepath.Join(legacyDir, "files.json"), legacy)
	writeMigrationFixture(t, filepath.Join(stateDir, "files.json"), current)

	if err := migrateLegacySecureState(dataDir); err != nil {
		t.Fatalf("migration failed: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(stateDir, "files.json"))
	if err != nil {
		t.Fatal(err)
	}

	manifest, files, err := decodeMigratedVersionManifest(data, maxMigratedVersionStateBytes)
	if err != nil {
		t.Fatalf("merged manifest is invalid: %v", err)
	}
	if manifest.Clock != 8 {
		t.Fatalf("clock = %d, want 8", manifest.Clock)
	}
	if len(files) != 2 {
		t.Fatalf("file count = %d, want 2", len(files))
	}
	if files["old.txt"].Version != 7 || files["new.txt"].Version != 8 {
		t.Fatalf("merged files do not contain both versions: %+v", files)
	}
}

func TestMigrateLegacySecureStateRejectsVersionEquivocation(t *testing.T) {
	dataDir := t.TempDir()
	legacyDir := filepath.Join(dataDir, "files", ".cw2-state")
	stateDir := filepath.Join(dataDir, "state")

	legacy := []byte(`{"format":1,"clock":5,"files":[{"name":"same.txt","size":3,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","version":5,"writer_id":"node-a"}]}`)
	current := []byte(`{"format":1,"clock":5,"files":[{"name":"same.txt","size":3,"sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","version":5,"writer_id":"node-a"}]}`)

	writeMigrationFixture(t, filepath.Join(legacyDir, "files.json"), legacy)
	writeMigrationFixture(t, filepath.Join(stateDir, "files.json"), current)

	err := migrateLegacySecureState(dataDir)
	if err == nil || !strings.Contains(err.Error(), "equivocation") {
		t.Fatalf("expected version equivocation error, got %v", err)
	}

	got, readErr := os.ReadFile(filepath.Join(stateDir, "files.json"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != string(current) {
		t.Fatal("existing destination manifest was changed after equivocation")
	}
}
