package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"io"
	"os"
	"path/filepath"

	"example.edu/6cc545/cw1/internal/config"
)

const (
	maxMigratedVersionStateBytes = 2 << 20
	maxMigratedMembershipBytes   = 32 << 10
)

type stateMigrationFile struct {
	oldName string
	newName string
	maxSize int64
}

func migrateLegacySecureState(dataDir string) error {
	absolute, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(absolute, 0700); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	dataInfo, err := os.Lstat(absolute)
	if err != nil {
		return err
	}
	if dataInfo.Mode()&os.ModeSymlink != 0 || !dataInfo.IsDir() {
		return errors.New("data path must be a real directory")
	}

	legacyDir := filepath.Join(absolute, "files", ".cw2-state")
	stateDir := filepath.Join(absolute, "state")

	if err := os.Mkdir(stateDir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return fmt.Errorf("create external state directory: %w", err)
	}
	info, err := os.Lstat(stateDir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("external state path must be a real directory")
	}

	legacyInfo, err := os.Lstat(legacyDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if legacyInfo.Mode()&os.ModeSymlink != 0 || !legacyInfo.IsDir() {
		return errors.New("legacy state path must be a real directory")
	}

	files := []stateMigrationFile{
		{"files.json", "files.json", maxMigratedVersionStateBytes},
		{"versioning.json", "versioning.json", maxMigratedVersionStateBytes},
		{"file-commit.json", "file-commit.json", maxMigratedVersionStateBytes},
	}

	for _, item := range files {
		source := filepath.Join(legacyDir, item.oldName)
		destination := filepath.Join(stateDir, item.newName)

		data, err := readMigrationFile(source, item.maxSize)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read legacy state %s: %w", item.oldName, err)
		}

		var migrateErr error
		if item.oldName == "files.json" {
			migrateErr = migrateVersionManifestState(source, destination, item.maxSize)
		} else {
			migrateErr = installMigratedState(destination, data, item.maxSize)
		}
		if migrateErr != nil {
			return fmt.Errorf("migrate state %s: %w", item.oldName, migrateErr)
		}
	}

	if err := migrateMembershipState(legacyDir, stateDir); err != nil {
		return fmt.Errorf("migrate membership state: %w", err)
	}

	return nil
}

func readMigrationFile(path string, maxSize int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, errors.New("state source must be a regular file")
	}
	if info.Size() < 0 || info.Size() > maxSize {
		return nil, errors.New("state source exceeds size limit")
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return nil, errors.New("state source changed while opening")
	}

	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxSize {
		return nil, errors.New("state source exceeds size limit")
	}
	return data, nil
}

func installMigratedState(destination string, data []byte, maxSize int64) error {
	if existing, err := readMigrationFile(destination, maxSize); err == nil {
		if !bytes.Equal(existing, data) {
			return errors.New("destination contains conflicting state")
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	dir := filepath.Dir(destination)
	temp, err := os.CreateTemp(dir, ".state-migration-*.tmp")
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

	// Linking installs the completed file atomically without replacing a
	// destination that another process may have created in the meantime.
	if err := os.Link(tempName, destination); err != nil {
		if errors.Is(err, os.ErrExist) {
			existing, readErr := readMigrationFile(destination, maxSize)
			if readErr == nil && bytes.Equal(existing, data) {
				return nil
			}
			if readErr != nil {
				return readErr
			}
			return errors.New("destination contains conflicting state")
		}
		return err
	}

	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}

type migratedMembershipState struct {
	Version          int                      `json:"version"`
	LocalIncarnation uint64                   `json:"local_incarnation,omitempty"`
	Peers            []migratedMembershipPeer `json:"peers"`
}

type migratedMembershipPeer struct {
	ID          string `json:"id"`
	Incarnation uint64 `json:"incarnation"`
	Sequence    uint64 `json:"sequence"`
}

func readMembershipState(path string) (map[string][2]uint64, uint64, error) {
	data, err := readMigrationFile(path, maxMigratedMembershipBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string][2]uint64{}, 0, nil
		}
		return nil, 0, err
	}

	decode := func(data []byte, target any) error {
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(target); err != nil {
			return err
		}
		if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			return errors.New("membership state contains trailing data")
		}
		return nil
	}

	var structured migratedMembershipState
	if err := decode(data, &structured); err == nil {
		if structured.Version != 1 || len(structured.Peers) > 128 {
			return nil, 0, errors.New("invalid structured membership state")
		}
		result := make(map[string][2]uint64, len(structured.Peers))
		for _, peer := range structured.Peers {
			if !config.ValidID(peer.ID) || peer.Incarnation == 0 || peer.Sequence == 0 {
				return nil, 0, errors.New("invalid saved membership watermark")
			}
			if _, exists := result[peer.ID]; exists {
				return nil, 0, errors.New("duplicate saved membership identity")
			}
			result[peer.ID] = [2]uint64{peer.Incarnation, peer.Sequence}
		}
		return result, structured.LocalIncarnation, nil
	}

	var legacy map[string][2]uint64
	if err := decode(data, &legacy); err != nil || legacy == nil {
		return nil, 0, errors.New("unrecognised membership state format")
	}
	if len(legacy) > 128 {
		return nil, 0, errors.New("membership state exceeds peer limit")
	}
	for id, watermark := range legacy {
		if !config.ValidID(id) || watermark[0] == 0 || watermark[1] == 0 {
			return nil, 0, errors.New("invalid legacy membership watermark")
		}
	}
	return legacy, 0, nil
}

func migrateMembershipState(legacyDir, stateDir string) error {
	legacyPath := filepath.Join(legacyDir, "membership.json")
	destination := filepath.Join(stateDir, "watermarks.json")

	legacy, legacyIncarnation, err := readMembershipState(legacyPath)
	if err != nil {
		return fmt.Errorf("read legacy membership: %w", err)
	}
	current, currentIncarnation, err := readMembershipState(destination)
	if err != nil {
		return fmt.Errorf("read existing watermarks: %w", err)
	}

	legacyInfo, legacyErr := os.Lstat(legacyPath)
	currentInfo, currentErr := os.Lstat(destination)
	if errors.Is(legacyErr, os.ErrNotExist) && errors.Is(currentErr, os.ErrNotExist) {
		return nil
	}
	if legacyErr != nil && !errors.Is(legacyErr, os.ErrNotExist) {
		return legacyErr
	}
	if currentErr != nil && !errors.Is(currentErr, os.ErrNotExist) {
		return currentErr
	}
	_ = legacyInfo
	_ = currentInfo

	merged := make(map[string][2]uint64, len(legacy)+len(current))
	for id, watermark := range legacy {
		merged[id] = watermark
	}
	for id, watermark := range current {
		old, exists := merged[id]
		if !exists || watermark[0] > old[0] ||
			(watermark[0] == old[0] && watermark[1] > old[1]) {
			merged[id] = watermark
		}
	}
	if len(merged) > 128 {
		return errors.New("merged membership state exceeds peer limit")
	}

	ids := make([]string, 0, len(merged))
	for id := range merged {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	result := migratedMembershipState{
		Version:          1,
		LocalIncarnation: legacyIncarnation,
		Peers:            make([]migratedMembershipPeer, 0, len(ids)),
	}
	if currentIncarnation > result.LocalIncarnation {
		result.LocalIncarnation = currentIncarnation
	}
	for _, id := range ids {
		w := merged[id]
		result.Peers = append(result.Peers, migratedMembershipPeer{
			ID: id, Incarnation: w[0], Sequence: w[1],
		})
	}
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	if int64(len(data)) > maxMigratedMembershipBytes {
		return errors.New("merged membership state exceeds size limit")
	}

	temp, err := os.CreateTemp(stateDir, ".membership-migration-*.tmp")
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
	dir, err := os.Open(stateDir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
