package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const quarantineDirectoryName = "quarantine"

type quarantineRecord struct {
	Format int      `json:"format"`
	ID     string   `json:"id"`
	Local  Metadata `json:"local"`
	Remote Metadata `json:"remote"`
}

// QuarantineVersioned preserves both sides of a confirmed equivocation.
// The normal file and version manifest are never modified.
func (s *Store) QuarantineVersioned(
	ctx context.Context,
	local Metadata,
	remote Metadata,
	remoteReader io.Reader,
) (string, error) {
	if s == nil || ctx == nil || remoteReader == nil {
		return "", errors.New("invalid quarantine request")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if local.Name != remote.Name ||
		local.Version != remote.Version ||
		local.WriterID != remote.WriterID ||
		(local.Size == remote.Size && local.SHA256 == remote.SHA256) {
		return "", ErrInvalidVersionMetadata
	}
	if err := validateVersionedMetadata(local, s.maxBytes); err != nil {
		return "", err
	}
	if err := validateVersionedMetadata(remote, s.maxBytes); err != nil {
		return "", err
	}

	s.mu.RLock()
	stateDir := s.versionStateDir
	enabled := s.versioned
	s.mu.RUnlock()

	if !enabled || stateDir == "" {
		return "", errors.New("versioned storage is not enabled")
	}

	identity, err := json.Marshal(struct {
		Local  Metadata `json:"local"`
		Remote Metadata `json:"remote"`
	}{local, remote})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(identity)
	id := hex.EncodeToString(sum[:])

	root := filepath.Join(stateDir, quarantineDirectoryName)
	if err := os.Mkdir(root, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return "", err
	}
	rootInfo, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 || !rootInfo.IsDir() {
		return "", errors.New("quarantine path is not a real directory")
	}

	finalPath := filepath.Join(root, id)
	if err := verifyQuarantineRecord(finalPath, id, local, remote, s.maxBytes); err == nil {
		return id, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}

	staging, err := os.MkdirTemp(root, ".quarantine-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)

	if err := writeQuarantineContent(
		ctx, filepath.Join(staging, "remote.data"), remoteReader, remote, s.maxBytes,
	); err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !s.versioned || s.versionStateDir != stateDir || s.recoveryRequired {
		return "", errors.New("versioned storage is not ready for quarantine")
	}
	if err := verifyQuarantineRecord(finalPath, id, local, remote, s.maxBytes); err == nil {
		return id, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	current, exists := s.files[local.Name]
	if !exists || current != local {
		return "", ErrVersionConflict
	}

	localPath := filepath.Join(s.root, local.Name)
	info, err := os.Lstat(localPath)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", ErrIntegrity
	}
	source, err := os.Open(localPath)
	if err != nil {
		return "", err
	}
	openedInfo, err := source.Stat()
	if err != nil || !os.SameFile(info, openedInfo) {
		_ = source.Close()
		if err != nil {
			return "", err
		}
		return "", ErrIntegrity
	}
	err = writeQuarantineContent(
		ctx, filepath.Join(staging, "local.data"), source, local, s.maxBytes,
	)
	closeErr := source.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}

	afterInfo, err := os.Lstat(localPath)
	if err != nil {
		return "", err
	}
	if afterInfo.Mode()&os.ModeSymlink != 0 ||
		!afterInfo.Mode().IsRegular() ||
		!os.SameFile(info, afterInfo) ||
		afterInfo.Size() != info.Size() ||
		!afterInfo.ModTime().Equal(info.ModTime()) {
		return "", ErrIntegrity
	}

	record := quarantineRecord{
		Format: versionStateFormat,
		ID:     id,
		Local:  local,
		Remote: remote,
	}
	if err := writeVersionJSON(filepath.Join(staging, "record.json"), record); err != nil {
		return "", err
	}
	if err := syncDirectory(staging); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if err := os.Rename(staging, finalPath); err != nil {
		return "", err
	}
	if err := syncDirectory(root); err != nil {
		return "", err
	}
	return id, nil
}

func writeQuarantineContent(
	ctx context.Context,
	path string,
	source io.Reader,
	metadata Metadata,
	maxBytes int64,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if metadata.Size < 0 || metadata.Size > maxBytes {
		return ErrTooLarge
	}

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		_ = file.Close()
		if !ok {
			_ = os.Remove(path)
		}
	}()

	hasher := sha256.New()
	written, err := io.Copy(
		io.MultiWriter(file, hasher),
		io.LimitReader(contextReader{ctx: ctx, r: source}, metadata.Size),
	)
	if err != nil {
		return err
	}
	if written != metadata.Size {
		return ErrIntegrity
	}

	var extra [1]byte
	n, extraErr := io.ReadFull(contextReader{ctx: ctx, r: source}, extra[:])
	if n != 0 || extraErr != io.EOF {
		if extraErr != nil && extraErr != io.EOF {
			return extraErr
		}
		return ErrIntegrity
	}
	if hex.EncodeToString(hasher.Sum(nil)) != metadata.SHA256 {
		return ErrIntegrity
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	ok = true
	return nil
}

func verifyQuarantineRecord(path, id string, local, remote Metadata, maxBytes int64) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return ErrIntegrity
	}

	var existing quarantineRecord
	if err := readVersionJSON(filepath.Join(path, "record.json"), &existing); err != nil {
		return err
	}
	if existing.Format != versionStateFormat ||
		existing.ID != id ||
		existing.Local != local ||
		existing.Remote != remote {
		return ErrIntegrity
	}
	if err := verifyQuarantineContent(filepath.Join(path, "local.data"), local, maxBytes); err != nil {
		return err
	}
	return verifyQuarantineContent(filepath.Join(path, "remote.data"), remote, maxBytes)
}

func verifyQuarantineContent(path string, metadata Metadata, maxBytes int64) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() ||
		info.Size() != metadata.Size || metadata.Size < 0 || metadata.Size > maxBytes {
		return ErrIntegrity
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	openedInfo, err := file.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(info, openedInfo) {
		return ErrIntegrity
	}

	hasher := sha256.New()
	written, err := io.Copy(hasher, io.LimitReader(file, metadata.Size+1))
	if err != nil {
		return err
	}
	if written != metadata.Size || hex.EncodeToString(hasher.Sum(nil)) != metadata.SHA256 {
		return ErrIntegrity
	}
	return nil
}
