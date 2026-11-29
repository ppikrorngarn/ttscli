package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	appDirName           = "ttscli"
	configName           = "config.json"
	tempConfigPattern    = "config-*.tmp"
	dirPermission        = 0o700
	CurrentSchemaVersion = 1
)

type Profile struct {
	Provider    string            `json:"provider"`
	Name        string            `json:"name"`
	Credentials map[string]string `json:"credentials"`
	Defaults    map[string]string `json:"defaults"`
}

type Config struct {
	SchemaVersion  int                `json:"schemaVersion"`
	ActiveProvider string             `json:"activeProvider"`
	ActiveProfile  string             `json:"activeProfile"`
	Profiles       map[string]Profile `json:"profiles"`
}

var (
	userConfigDir  = os.UserConfigDir
	executablePath = os.Executable
	fileExists     = func(path string) (bool, error) {
		_, err := os.Stat(path)
		if err == nil {
			return true, nil
		}
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	readFile       = os.ReadFile
	createTempFile = os.CreateTemp
	mkdirAll       = os.MkdirAll
	removeFile     = os.Remove
	renameFile     = os.Rename
)

func Path() (string, error) {
	localPath, err := localPath()
	if err == nil {
		exists, err := fileExists(localPath)
		if err != nil {
			return "", fmt.Errorf("check local config file: %w", err)
		}
		if exists {
			return localPath, nil
		}
	}

	return userPath()
}

func localPath() (string, error) {
	exePath, err := executablePath()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Join(filepath.Dir(exePath), configName), nil
}

func userPath() (string, error) {
	baseDir, err := userConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(baseDir, appDirName, configName), nil
}

// Exists reports whether a configuration file is present at the resolved
// path. LoadConfig returns an empty config when no file exists, so callers
// that need to tell "no config yet" from "readable config" use this probe.
func Exists() (bool, error) {
	path, err := Path()
	if err != nil {
		return false, err
	}
	return fileExists(path)
}

func LoadConfig() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	raw, err := readFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{Profiles: make(map[string]Profile)}, nil
		}
		return Config{}, fmt.Errorf("read config file (%s): %w", path, err)
	}

	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config file (%s): %w", path, err)
	}
	if cfg.SchemaVersion == 0 {
		cfg.SchemaVersion = CurrentSchemaVersion
	}
	if cfg.SchemaVersion > CurrentSchemaVersion {
		return Config{}, fmt.Errorf("config schema version %d is newer than supported (%d); please upgrade ttscli", cfg.SchemaVersion, CurrentSchemaVersion)
	}
	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]Profile)
	}
	return cfg, nil
}

func SaveConfig(cfg Config) error {
	path, err := Path()
	if err != nil {
		return fmt.Errorf("resolve config path: %w", err)
	}
	if err := mkdirAll(filepath.Dir(path), dirPermission); err != nil {
		return fmt.Errorf("create config dir (%s): %w", filepath.Dir(path), err)
	}

	cfg.SchemaVersion = CurrentSchemaVersion
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config file: %w", err)
	}
	raw = append(raw, '\n')

	tmpFile, err := createTempFile(filepath.Dir(path), tempConfigPattern)
	if err != nil {
		return fmt.Errorf("create temp config file (%s): %w", filepath.Dir(path), err)
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(raw); err != nil {
		_ = tmpFile.Close()
		_ = removeFile(tmpPath)
		return fmt.Errorf("write config file (%s): %w", tmpPath, err)
	}
	if err := tmpFile.Close(); err != nil {
		_ = removeFile(tmpPath)
		return fmt.Errorf("close config file (%s): %w", tmpPath, err)
	}
	if err := renameFile(tmpPath, path); err != nil {
		_ = removeFile(tmpPath)
		return fmt.Errorf("finalize config file (%s): %w", path, err)
	}
	return nil
}

func GetProfile(cfg Config, profileKey string) (Profile, error) {
	if _, _, _, err := ParseProfileKey(profileKey); err != nil {
		return Profile{}, err
	}
	profile, ok := cfg.Profiles[profileKey]
	if !ok {
		return Profile{}, fmt.Errorf("profile %q not found", profileKey)
	}
	return profile, nil
}

// ActiveKey returns the "provider:name" key of the active profile, or "" when
// no active profile is set.
func (c Config) ActiveKey() string {
	if c.ActiveProvider == "" || c.ActiveProfile == "" {
		return ""
	}
	return c.ActiveProvider + ":" + c.ActiveProfile
}

// IsActive reports whether p is the active profile.
func (c Config) IsActive(p Profile) bool {
	return c.ActiveKey() != "" && p.Provider == c.ActiveProvider && p.Name == c.ActiveProfile
}

// Lookup validates rawKey and returns the profile stored under it.
func (c Config) Lookup(rawKey string) (Profile, error) {
	key, _, _, err := ParseProfileKey(rawKey)
	if err != nil {
		return Profile{}, err
	}
	profile, ok := c.Profiles[key]
	if !ok {
		return Profile{}, fmt.Errorf("profile %q not found. Run 'ttscli profile list' to see available profiles", key)
	}
	return profile, nil
}

// AddProfile stores p under its "provider:name" key and makes it the active
// profile when none is set. It returns the stored key.
func (c *Config) AddProfile(p Profile) (string, error) {
	key, provider, name, err := BuildProfileKey(p.Provider, p.Name)
	if err != nil {
		return "", err
	}
	if _, exists := c.Profiles[key]; exists {
		return "", fmt.Errorf("profile %q already exists", key)
	}
	p.Provider = provider
	p.Name = name
	if c.Profiles == nil {
		c.Profiles = make(map[string]Profile)
	}
	c.Profiles[key] = p
	if c.ActiveProvider == "" && c.ActiveProfile == "" {
		c.ActiveProvider = provider
		c.ActiveProfile = name
	}
	return key, nil
}

// DeleteProfile removes the profile stored under key. When the deleted
// profile was the active one, the active selection is cleared and another
// remaining profile, if any, is promoted.
func (c *Config) DeleteProfile(key string) error {
	if _, err := c.Lookup(key); err != nil {
		return err
	}
	delete(c.Profiles, key)
	if c.ActiveKey() == key {
		c.ActiveProvider = ""
		c.ActiveProfile = ""
		// Promote the remaining profile with the lowest key so the choice is
		// predictable rather than depending on map iteration order.
		if keys := c.sortedKeys(); len(keys) > 0 {
			p := c.Profiles[keys[0]]
			c.ActiveProvider = p.Provider
			c.ActiveProfile = p.Name
		}
	}
	return nil
}

// sortedKeys returns the profile keys in sorted order.
func (c *Config) sortedKeys() []string {
	keys := make([]string, 0, len(c.Profiles))
	for key := range c.Profiles {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// SetActive makes the profile stored under key the active one.
func (c *Config) SetActive(key string) error {
	profile, err := c.Lookup(key)
	if err != nil {
		return err
	}
	c.ActiveProvider = profile.Provider
	c.ActiveProfile = profile.Name
	return nil
}

func ParseProfileKey(raw string) (key, provider, name string, err error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", "", fmt.Errorf("invalid profile key %q. Expected 'provider:name' (e.g., gcp:default)", raw)
	}
	return raw, parts[0], parts[1], nil
}

func BuildProfileKey(provider, name string) (key, normalizedProvider, normalizedName string, err error) {
	normalizedProvider = strings.TrimSpace(provider)
	normalizedName = strings.TrimSpace(name)

	if normalizedProvider == "" {
		return "", "", "", fmt.Errorf("provider is required")
	}
	if normalizedName == "" {
		return "", "", "", fmt.Errorf("profile name is required")
	}
	if strings.Contains(normalizedProvider, ":") {
		return "", "", "", fmt.Errorf("invalid provider %q. Provider names must not contain ':'", normalizedProvider)
	}
	if strings.Contains(normalizedName, ":") {
		return "", "", "", fmt.Errorf("invalid profile name %q. Profile names must not contain ':'", normalizedName)
	}

	return normalizedProvider + ":" + normalizedName, normalizedProvider, normalizedName, nil
}
