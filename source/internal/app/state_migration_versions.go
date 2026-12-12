package app

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"example.edu/6cc545/cw1/internal/config"
	"example.edu/6cc545/cw1/internal/storage"
)

type migratedVersionManifest struct {
	Format int                `json:"format"`
	Clock  uint64             `json:"clock"`
	Files  []storage.Metadata `json:"files"`
}

func decodeMigratedVersionManifest(data []byte, maxBytes int64) (migratedVersionManifest, map[string]storage.Metadata, error) {
	var manifest migratedVersionManifest

	if maxBytes <= 0 || int64(len(data)) > maxBytes {
		return manifest, nil, errors.New("version manifest exceeds size limit")
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&manifest); err != nil {
		return manifest, nil, err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return manifest, nil, errors.New("version manifest contains trailing data")
	}

	if manifest.Format != 1 || len(manifest.Files) > 4096 {
		return manifest, nil, errors.New("invalid version manifest")
	}

	files := make(map[string]storage.Metadata, len(manifest.Files))

	for _, metadata := range manifest.Files {
		if storage.ValidateName(metadata.Name) != nil ||
			metadata.Size < 0 ||
			metadata.Version == 0 ||
			metadata.Version > manifest.Clock ||
			!config.ValidID(metadata.WriterID) ||
			len(metadata.SHA256) != 64 ||
			metadata.SHA256 != strings.ToLower(metadata.SHA256) {
			return manifest, nil, errors.New("invalid version metadata")
		}

		if _, err := hex.DecodeString(metadata.SHA256); err != nil {
			return manifest, nil, errors.New("invalid version digest")
		}

		if _, exists := files[metadata.Name]; exists {
			return manifest, nil, errors.New("duplicate version metadata")
		}

		files[metadata.Name] = metadata
	}

	return manifest, files, nil
}

func migrateVersionManifestState(source, destination string, maxSize int64) error {
	legacyData, err := readMigrationFile(source, maxSize)
	if err != nil {
		return err
	}

	currentData, err := readMigrationFile(destination, maxSize)
	if errors.Is(err, os.ErrNotExist) {
		return installMigratedState(destination, legacyData, maxSize)
	}
	if err != nil {
		return err
	}

	if bytes.Equal(legacyData, currentData) {
		return nil
	}

	legacy, legacyFiles, legacyErr := decodeMigratedVersionManifest(legacyData, maxSize)
	current, currentFiles, currentErr := decodeMigratedVersionManifest(currentData, maxSize)

	if legacyErr != nil || currentErr != nil {
		return errors.New("destination contains conflicting state")
	}

	merged := make(map[string]storage.Metadata, len(legacyFiles)+len(currentFiles))

	for name, metadata := range legacyFiles {
		merged[name] = metadata
	}

	for name, incoming := range currentFiles {
		existing, exists := merged[name]
		if !exists || incoming.Version > existing.Version ||
			(incoming.Version == existing.Version && incoming.WriterID > existing.WriterID) {
			merged[name] = incoming
			continue
		}

		if incoming.Version == existing.Version && incoming.WriterID == existing.WriterID {
			if incoming.Size != existing.Size || incoming.SHA256 != existing.SHA256 {
				return fmt.Errorf("destination contains same-writer version equivocation for %q", name)
			}
			if incoming.ModifiedUnix > existing.ModifiedUnix {
				merged[name] = incoming
			}
		}
	}

	if len(merged) > 4096 {
		return errors.New("merged version manifest exceeds file limit")
	}

	clock := legacy.Clock
	if current.Clock > clock {
		clock = current.Clock
	}

	records := make([]storage.Metadata, 0, len(merged))
	for _, metadata := range merged {
		records = append(records, metadata)
	}
	sort.Slice(records, func(i, j int) bool {
		return records[i].Name < records[j].Name
	})

	result := migratedVersionManifest{
		Format: 1,
		Clock:  clock,
		Files:  records,
	}

	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if int64(len(data)) > maxSize {
		return errors.New("merged version manifest exceeds size limit")
	}

	dir := filepath.Dir(destination)
	temp, err := os.CreateTemp(dir, ".version-migration-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if err := temp.Chmod(0600); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tempName, destination); err != nil {
		return err
	}

	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()

	return directory.Sync()
}
