package storage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"example.edu/6cc545/cw1/internal/config"
)

// EnableVersioning activates persistent file versions for this node.
// It retains the legacy state directory inside the store root.
func (s *Store) EnableVersioning(nodeID string) error {
	if s == nil || s.maxBytes < 1 || s.root == "" {
		return errors.New("invalid storage configuration")
	}
	if !config.ValidID(nodeID) {
		return errors.New("valid node ID is required for versioned storage")
	}

	stateDir, err := prepareVersionStateDir(s.root)
	if err != nil {
		return err
	}
	return s.enableVersioningAt(nodeID, stateDir)
}

// EnableVersioningAt enables durable versions in a separate state directory.
// It must be called before Recover and before the store serves requests.
func (s *Store) EnableVersioningAt(nodeID, statePath string) error {
	if s == nil || s.maxBytes < 1 || s.root == "" {
		return errors.New("invalid storage configuration")
	}
	if !config.ValidID(nodeID) {
		return errors.New("valid node ID is required for versioned storage")
	}
	if statePath == "" {
		return errors.New("version state directory is required")
	}

	stateDir, err := filepath.Abs(statePath)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(s.root, stateDir)
	if err != nil {
		return err
	}
	if relative == "." ||
		(relative != ".." &&
			!filepath.IsAbs(relative) &&
			!strings.HasPrefix(relative, ".."+string(os.PathSeparator))) {
		return errors.New("version state directory must be outside the file store")
	}
	if err := os.Mkdir(stateDir, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	info, err := os.Lstat(stateDir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return errors.New("version-state path must be a directory, not a symlink")
	}

	return s.enableVersioningAt(nodeID, stateDir)
}

func (s *Store) enableVersioningAt(nodeID, stateDir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.versioned {
		if s.nodeID == nodeID && s.versionStateDir == stateDir {
			return nil
		}
		return errors.New("versioning is already enabled with different node or state")
	}

	s.nodeID = nodeID
	s.versionStateDir = stateDir
	s.recoveryRequired = true
	s.versioned = true
	return nil
}

// VersioningEnabled reports whether durable versioning is enabled for this store.
func (s *Store) VersioningEnabled() bool {
	if s == nil {
		return false
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.versioned
}
