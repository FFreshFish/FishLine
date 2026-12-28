package core

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

const lastGoodConfigName = "config.lastgood.yaml"

// ValidateStatic performs Stage 1 of FishLine's dual config validation
// (non-blocking pure-Go structural & schema sanity check before invoking the
// kernel `mihomo -t` verifier).
func ValidateStatic(cfg []byte) error {
	if len(bytes.TrimSpace(cfg)) == 0 {
		return errors.New("config is empty")
	}
	var doc map[string]any
	if err := yaml.Unmarshal(cfg, &doc); err != nil {
		return fmt.Errorf("config YAML parse error: %w", err)
	}
	if len(doc) == 0 {
		return errors.New("config root mapping is empty")
	}
	mode, _ := doc["mode"].(string)
	if mode != "" && mode != "rule" && mode != "global" && mode != "direct" {
		return fmt.Errorf("unsupported proxy mode %q", mode)
	}
	return nil
}

// ValidateDual performs FishLine's two-stage validation:
// Stage 1: instant static structural check (never blocks UI thread);
// Stage 2: direct kernel verification via mihomo -t (or Tester hook).
func (m *Manager) ValidateDual(cfg []byte) error {
	if err := ValidateStatic(cfg); err != nil {
		return err
	}
	dir := m.Dir
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "config.validate.yaml")
	if err := os.WriteFile(tmp, cfg, 0o600); err != nil {
		return err
	}
	defer os.Remove(tmp)
	return m.Test(tmp)
}

// SaveLastGood persists cfg as the last-known-good runtime config snapshot in
// m.Dir so extreme failures or invalid reloads can roll back cleanly.
func (m *Manager) SaveLastGood(cfg []byte) error {
	if m.Dir == "" || len(cfg) == 0 {
		return nil
	}
	if err := os.MkdirAll(m.Dir, 0o700); err != nil {
		return err
	}
	dst := filepath.Join(m.Dir, lastGoodConfigName)
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, cfg, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// LastGood returns the last-known-good runtime config snapshot if present.
func (m *Manager) LastGood() ([]byte, error) {
	if m.Dir == "" {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(m.Dir, lastGoodConfigName))
}

// RollbackLastGood re-applies the last-known-good runtime configuration snapshot.
func (m *Manager) RollbackLastGood() error {
	cfg, err := m.LastGood()
	if err != nil {
		return err
	}
	return m.Apply(cfg)
}
