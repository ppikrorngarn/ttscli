package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stubConfigDeps() func() {
	oldUserConfigDir := userConfigDir
	oldExecutablePath := executablePath
	oldFileExists := fileExists
	oldReadFile := readFile
	oldWriteFile := writeFile
	oldMkdirAll := mkdirAll
	oldRemoveFile := removeFile
	oldRenameFile := renameFile

	userConfigDir = func() (string, error) {
		return filepath.Join(string(filepath.Separator), "tmp", "usercfg"), nil
	}
	executablePath = func() (string, error) {
		return filepath.Join(string(filepath.Separator), "tmp", "app", "ttscli"), nil
	}
	fileExists = func(path string) (bool, error) {
		return false, nil
	}
	readFile = func(path string) ([]byte, error) {
		return nil, os.ErrNotExist
	}
	writeFile = func(path string, data []byte, perm os.FileMode) error {
		return nil
	}
	mkdirAll = func(path string, perm os.FileMode) error {
		return nil
	}
	removeFile = func(path string) error {
		return nil
	}
	renameFile = func(oldpath, newpath string) error {
		return nil
	}

	return func() {
		userConfigDir = oldUserConfigDir
		executablePath = oldExecutablePath
		fileExists = oldFileExists
		readFile = oldReadFile
		writeFile = oldWriteFile
		mkdirAll = oldMkdirAll
		removeFile = oldRemoveFile
		renameFile = oldRenameFile
	}
}

// Path tests

func TestPathPrefersLocalConfigNextToBinaryWhenExists(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	localCfg := filepath.Join(string(filepath.Separator), "tmp", "app", configName)
	fileExists = func(path string) (bool, error) {
		return filepath.Clean(path) == filepath.Clean(localCfg), nil
	}

	got, err := Path()
	if err != nil {
		t.Fatalf("Path returned error: %v", err)
	}
	want := localCfg
	if got != want {
		t.Fatalf("unexpected path: got=%q want=%q", got, want)
	}
}

func TestPathFallsBackToUserPathWhenLocalConfigMissing(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	got, err := Path()
	if err != nil {
		t.Fatalf("Path returned error: %v", err)
	}
	want := filepath.Join(string(filepath.Separator), "tmp", "usercfg", appDirName, configName)
	if got != want {
		t.Fatalf("unexpected path: got=%q want=%q", got, want)
	}
}

// Exists tests

func TestExistsTrueWhenUserConfigPresent(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	userCfg := filepath.Join(string(filepath.Separator), "tmp", "usercfg", appDirName, configName)
	fileExists = func(path string) (bool, error) {
		return filepath.Clean(path) == filepath.Clean(userCfg), nil
	}

	exists, err := Exists()
	if err != nil {
		t.Fatalf("Exists returned error: %v", err)
	}
	if !exists {
		t.Error("expected Exists to report the config file as present")
	}
}

func TestExistsFalseWhenNoConfigFile(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	// fileExists returns false by default in stub.
	exists, err := Exists()
	if err != nil {
		t.Fatalf("Exists returned error: %v", err)
	}
	if exists {
		t.Error("expected Exists to report no config file")
	}
}

func TestExistsPathError(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	userConfigDir = func() (string, error) {
		return "", errors.New("config dir failed")
	}

	_, err := Exists()
	if err == nil {
		t.Fatal("expected error when the config path cannot be resolved")
	}
}

func TestExistsStatError(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	fileExists = func(path string) (bool, error) {
		return false, errors.New("permission denied")
	}

	_, err := Exists()
	if err == nil {
		t.Fatal("expected error when the config file cannot be statted")
	}
}

// LoadConfig tests

func TestLoadConfigFileNotFoundReturnsEmpty(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	// readFile returns ErrNotExist by default in stub.
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("expected no error for missing config file, got: %v", err)
	}
	if cfg.Profiles == nil {
		t.Error("expected Profiles map to be initialized")
	}
	if len(cfg.Profiles) != 0 {
		t.Errorf("expected empty profiles, got: %v", cfg.Profiles)
	}
}

func TestLoadConfigValidJSON(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	raw, _ := json.Marshal(Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	})
	readFile = func(path string) ([]byte, error) { return raw, nil }

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ActiveProvider != "gcp" || cfg.ActiveProfile != "default" {
		t.Errorf("unexpected active profile: %s:%s", cfg.ActiveProvider, cfg.ActiveProfile)
	}
	if _, ok := cfg.Profiles["gcp:default"]; !ok {
		t.Error("expected gcp:default profile to be loaded")
	}
}

func TestLoadConfigNilProfilesInitialized(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	readFile = func(path string) ([]byte, error) {
		return []byte(`{"activeProvider":"gcp","activeProfile":"default"}`), nil
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Profiles == nil {
		t.Error("expected Profiles to be initialized even when absent from JSON")
	}
}

func TestLoadConfigAssumesCurrentSchemaVersionWhenMissing(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	readFile = func(path string) ([]byte, error) {
		return []byte(`{"activeProvider":"gcp","activeProfile":"default","profiles":{}}`), nil
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.SchemaVersion != CurrentSchemaVersion {
		t.Errorf("expected schemaVersion to default to %d, got %d", CurrentSchemaVersion, cfg.SchemaVersion)
	}
}

func TestLoadConfigRejectsNewerSchemaVersion(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	readFile = func(path string) ([]byte, error) {
		return []byte(`{"schemaVersion":99,"profiles":{}}`), nil
	}

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for unsupported schema version")
	}
	if !strings.Contains(err.Error(), "newer than supported") {
		t.Errorf("expected upgrade-hint error, got: %v", err)
	}
}

func TestLoadConfigInvalidJSON(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	readFile = func(path string) ([]byte, error) { return []byte(`{invalid`), nil }

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestLoadConfigReadError(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	readFile = func(path string) ([]byte, error) {
		return nil, errors.New("permission denied")
	}

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for read failure")
	}
	expectedPath := filepath.FromSlash("/tmp/usercfg/ttscli/config.json")
	if !strings.Contains(err.Error(), expectedPath) {
		t.Errorf("expected error to include config path, got: %v", err)
	}
}

func TestLoadConfigParseError(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	readFile = func(path string) ([]byte, error) {
		return []byte(`{invalid`), nil
	}

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
	expectedPath := filepath.FromSlash("/tmp/usercfg/ttscli/config.json")
	if !strings.Contains(err.Error(), expectedPath) {
		t.Errorf("expected error to include config path, got: %v", err)
	}
}

func TestLoadConfigStringCredentials(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	readFile = func(path string) ([]byte, error) {
		return []byte(`{"profiles":{"gcp:default":{"provider":"gcp","name":"default","credentials":{"apiKey":"my-key"}}}}`), nil
	}

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := cfg.Profiles["gcp:default"].Credentials["apiKey"]; got != "my-key" {
		t.Errorf("expected apiKey to load as a string, got %q", got)
	}
}

func TestLoadConfigNonStringCredential(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	for name, value := range map[string]string{
		"number": `123`,
		"bool":   `true`,
		"object": `{"nested":"x"}`,
		"array":  `["x"]`,
	} {
		readFile = func(path string) ([]byte, error) {
			return []byte(`{"profiles":{"gcp:default":{"provider":"gcp","name":"default","credentials":{"apiKey":` + value + `}}}}`), nil
		}

		_, err := LoadConfig()
		if err == nil {
			t.Fatalf("%s: expected error for non-string credential value", name)
		}
		var typeErr *json.UnmarshalTypeError
		if !errors.As(err, &typeErr) {
			t.Errorf("%s: expected JSON type error, got: %v", name, err)
		}
		expectedPath := filepath.FromSlash("/tmp/usercfg/ttscli/config.json")
		if !strings.Contains(err.Error(), expectedPath) {
			t.Errorf("%s: expected error to include config path, got: %v", name, err)
		}
	}
}

func TestParseProfileKeyValid(t *testing.T) {
	key, provider, name, err := ParseProfileKey("gcp:default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "gcp:default" || provider != "gcp" || name != "default" {
		t.Fatalf("unexpected parse result: key=%q provider=%q name=%q", key, provider, name)
	}
}

func TestParseProfileKeyInvalid(t *testing.T) {
	tests := []string{"", "gcp", ":default", "gcp:", "gcp:work:extra"}
	for _, raw := range tests {
		_, _, _, err := ParseProfileKey(raw)
		if err == nil {
			t.Fatalf("expected error for %q", raw)
		}
		if !strings.Contains(err.Error(), "invalid profile key") {
			t.Fatalf("expected invalid profile key error for %q, got: %v", raw, err)
		}
	}
}

func TestBuildProfileKeyValid(t *testing.T) {
	key, provider, name, err := BuildProfileKey(" gcp ", " work ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "gcp:work" || provider != "gcp" || name != "work" {
		t.Fatalf("unexpected build result: key=%q provider=%q name=%q", key, provider, name)
	}
}

func TestBuildProfileKeyInvalid(t *testing.T) {
	tests := []struct {
		provider string
		name     string
		want     string
	}{
		{provider: "", name: "work", want: "provider is required"},
		{provider: "gcp", name: "", want: "profile name is required"},
		{provider: "gc:p", name: "work", want: "invalid provider"},
		{provider: "gcp", name: "wo:rk", want: "invalid profile name"},
	}

	for _, tt := range tests {
		_, _, _, err := BuildProfileKey(tt.provider, tt.name)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("expected %q error for provider=%q name=%q, got: %v", tt.want, tt.provider, tt.name, err)
		}
	}
}

func TestGetProfileRejectsInvalidProfileKey(t *testing.T) {
	cfg := Config{
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	}

	_, err := GetProfile(cfg, "gcp")
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid profile key error, got: %v", err)
	}
}

// SaveConfig tests

func TestSaveConfigSuccess(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	var writtenPath string
	var writtenData []byte
	var writtenPerm os.FileMode
	var dirPerm os.FileMode
	var renameSrc, renameDst string
	writeFile = func(path string, data []byte, perm os.FileMode) error {
		writtenPath = path
		writtenData = data
		writtenPerm = perm
		return nil
	}
	mkdirAll = func(_ string, perm os.FileMode) error {
		dirPerm = perm
		return nil
	}
	renameFile = func(oldpath, newpath string) error {
		renameSrc = oldpath
		renameDst = newpath
		return nil
	}

	cfg := Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	}
	if err := SaveConfig(cfg); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasSuffix(writtenPath, ".tmp") {
		t.Errorf("expected writeFile to target a .tmp path, got %q", writtenPath)
	}
	if renameSrc != writtenPath {
		t.Errorf("expected rename from tmp path %q, got src %q", writtenPath, renameSrc)
	}
	if renameDst == "" || strings.HasSuffix(renameDst, ".tmp") {
		t.Errorf("expected rename target to be final config path, got %q", renameDst)
	}
	if renameDst+".tmp" != renameSrc {
		t.Errorf("expected tmp path to be final path + \".tmp\": src=%q dst=%q", renameSrc, renameDst)
	}
	var parsed Config
	if err := json.Unmarshal(writtenData, &parsed); err != nil {
		t.Fatalf("written data is not valid JSON: %v", err)
	}
	if parsed.ActiveProvider != "gcp" {
		t.Errorf("unexpected active provider in saved data: %q", parsed.ActiveProvider)
	}
	if parsed.SchemaVersion != CurrentSchemaVersion {
		t.Errorf("expected schemaVersion %d in saved data, got %d", CurrentSchemaVersion, parsed.SchemaVersion)
	}
	if writtenPerm != 0o600 {
		t.Errorf("expected config file perm 0o600, got %o", writtenPerm)
	}
	if dirPerm != 0o700 {
		t.Errorf("expected config dir perm 0o700, got %o", dirPerm)
	}
}

func TestSaveConfigMkdirError(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	mkdirAll = func(path string, perm os.FileMode) error {
		return errors.New("mkdir failed")
	}

	err := SaveConfig(Config{Profiles: map[string]Profile{}})
	if err == nil {
		t.Fatal("expected error when mkdir fails")
	}
	expectedPath := filepath.FromSlash("/tmp/usercfg/ttscli")
	if !strings.Contains(err.Error(), expectedPath) {
		t.Errorf("expected error to include config dir path, got: %v", err)
	}
}

func TestSaveConfigPathError(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	userConfigDir = func() (string, error) {
		return "", errors.New("config dir failed")
	}

	err := SaveConfig(Config{Profiles: map[string]Profile{}})
	if err == nil || !strings.Contains(err.Error(), "resolve config path") {
		t.Fatalf("expected resolve config path error, got: %v", err)
	}
}

func TestSaveConfigWriteError(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	writeFile = func(path string, data []byte, perm os.FileMode) error {
		return errors.New("write failed")
	}

	err := SaveConfig(Config{Profiles: map[string]Profile{}})
	if err == nil {
		t.Fatal("expected error when write fails")
	}
	expectedPath := filepath.FromSlash("/tmp/usercfg/ttscli/config.json.tmp")
	if !strings.Contains(err.Error(), expectedPath) {
		t.Errorf("expected error to include tmp file path, got: %v", err)
	}
}

func TestSaveConfigRenameErrorCleansUpTmp(t *testing.T) {
	reset := stubConfigDeps()
	defer reset()

	var writtenPath string
	var removed string
	writeFile = func(path string, data []byte, perm os.FileMode) error {
		writtenPath = path
		return nil
	}
	renameFile = func(oldpath, newpath string) error {
		return errors.New("rename failed")
	}
	removeFile = func(path string) error {
		removed = path
		return nil
	}

	err := SaveConfig(Config{Profiles: map[string]Profile{}})
	if err == nil {
		t.Fatal("expected error when rename fails")
	}
	if !strings.Contains(err.Error(), "finalize config file") {
		t.Errorf("expected finalize error wrapping, got: %v", err)
	}
	expectedPath := filepath.FromSlash("/tmp/usercfg/ttscli/config.json")
	if !strings.Contains(err.Error(), expectedPath) {
		t.Errorf("expected error to include config path, got: %v", err)
	}
	if removed == "" || removed != writtenPath {
		t.Errorf("expected tmp file %q to be removed, got %q", writtenPath, removed)
	}
}

// GetProfile tests

func TestGetProfileFound(t *testing.T) {
	cfg := Config{
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	}
	profile, err := GetProfile(cfg, "gcp:default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if profile.Provider != "gcp" || profile.Name != "default" {
		t.Errorf("unexpected profile: %+v", profile)
	}
}

func TestGetProfileNotFound(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	_, err := GetProfile(cfg, "gcp:nonexistent")
	if err == nil {
		t.Fatal("expected error for missing profile")
	}
}

// Config profile-method tests

func TestActiveKey(t *testing.T) {
	tests := []struct {
		name     string
		provider string
		profile  string
		want     string
	}{
		{name: "both set", provider: "gcp", profile: "default", want: "gcp:default"},
		{name: "provider missing", profile: "default", want: ""},
		{name: "profile missing", provider: "gcp", want: ""},
		{name: "neither set", want: ""},
	}
	for _, tt := range tests {
		cfg := Config{ActiveProvider: tt.provider, ActiveProfile: tt.profile}
		if got := cfg.ActiveKey(); got != tt.want {
			t.Errorf("%s: ActiveKey() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestIsActive(t *testing.T) {
	cfg := Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
			"gcp:work":    {Provider: "gcp", Name: "work"},
		},
	}
	if !cfg.IsActive(cfg.Profiles["gcp:default"]) {
		t.Error("expected the active profile to be reported active")
	}
	if cfg.IsActive(cfg.Profiles["gcp:work"]) {
		t.Error("expected a different profile to be reported inactive")
	}
	if cfg.IsActive(Profile{Provider: "azure", Name: "default"}) {
		t.Error("expected a different provider with the same name to be inactive")
	}
	if (Config{}).IsActive(Profile{}) {
		t.Error("expected no active profile to match nothing")
	}
}

func TestLookupFound(t *testing.T) {
	cfg := Config{
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	}
	profile, err := cfg.Lookup("gcp:default")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if profile.Provider != "gcp" || profile.Name != "default" {
		t.Errorf("unexpected profile: %+v", profile)
	}
}

func TestLookupNotFound(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	_, err := cfg.Lookup("gcp:nonexistent")
	want := `profile "gcp:nonexistent" not found. Run 'ttscli profile list' to see available profiles`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestLookupInvalidKey(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	for _, raw := range []string{"", "gcp", "gcp:"} {
		_, err := cfg.Lookup(raw)
		if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
			t.Fatalf("expected invalid profile key error for %q, got: %v", raw, err)
		}
	}
}

func TestAddProfileSetsActiveWhenNone(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	key, err := cfg.AddProfile(Profile{Provider: "gcp", Name: "work"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "gcp:work" {
		t.Errorf("expected key gcp:work, got %q", key)
	}
	if _, ok := cfg.Profiles["gcp:work"]; !ok {
		t.Error("expected profile to be stored under gcp:work")
	}
	if cfg.ActiveProvider != "gcp" || cfg.ActiveProfile != "work" {
		t.Errorf("expected first profile to become active, got %s:%s", cfg.ActiveProvider, cfg.ActiveProfile)
	}
}

func TestAddProfileKeepsExistingActive(t *testing.T) {
	cfg := Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	}
	if _, err := cfg.AddProfile(Profile{Provider: "gcp", Name: "work"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ActiveProvider != "gcp" || cfg.ActiveProfile != "default" {
		t.Errorf("expected active profile to stay gcp:default, got %s:%s", cfg.ActiveProvider, cfg.ActiveProfile)
	}
}

func TestAddProfileNormalizesAndInitializesMap(t *testing.T) {
	var cfg Config
	key, err := cfg.AddProfile(Profile{Provider: " gcp ", Name: " work "})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "gcp:work" {
		t.Errorf("expected normalized key gcp:work, got %q", key)
	}
	stored := cfg.Profiles["gcp:work"]
	if stored.Provider != "gcp" || stored.Name != "work" {
		t.Errorf("expected normalized stored profile, got %+v", stored)
	}
}

func TestAddProfileRejectsDuplicate(t *testing.T) {
	cfg := Config{
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	}
	_, err := cfg.AddProfile(Profile{Provider: "gcp", Name: "default"})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("expected already exists error, got: %v", err)
	}
}

func TestAddProfileRejectsInvalidProfile(t *testing.T) {
	tests := []struct {
		provider string
		name     string
		want     string
	}{
		{provider: "", name: "work", want: "provider is required"},
		{provider: "gcp", name: "", want: "profile name is required"},
		{provider: "gc:p", name: "work", want: "invalid provider"},
		{provider: "gcp", name: "wo:rk", want: "invalid profile name"},
	}
	for _, tt := range tests {
		var cfg Config
		_, err := cfg.AddProfile(Profile{Provider: tt.provider, Name: tt.name})
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("expected %q error for provider=%q name=%q, got: %v", tt.want, tt.provider, tt.name, err)
		}
	}
}

func TestDeleteProfileRemoves(t *testing.T) {
	cfg := Config{
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
			"gcp:work":    {Provider: "gcp", Name: "work"},
		},
	}
	if err := cfg.DeleteProfile("gcp:work"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := cfg.Profiles["gcp:work"]; ok {
		t.Error("expected gcp:work to be removed")
	}
	if _, ok := cfg.Profiles["gcp:default"]; !ok {
		t.Error("expected gcp:default to remain")
	}
}

func TestDeleteProfileInvalidKey(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	err := cfg.DeleteProfile("gcp")
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid profile key error, got: %v", err)
	}
}

func TestDeleteProfileNotFound(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	err := cfg.DeleteProfile("gcp:nonexistent")
	want := `profile "gcp:nonexistent" not found. Run 'ttscli profile list' to see available profiles`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestDeleteProfileActivePromotesRemaining(t *testing.T) {
	cfg := Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
			"gcp:work":    {Provider: "gcp", Name: "work"},
		},
	}
	if err := cfg.DeleteProfile("gcp:default"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ActiveKey() != "gcp:work" {
		t.Errorf("expected active profile promoted to gcp:work, got %q", cfg.ActiveKey())
	}
}

func TestDeleteProfileLastActiveClears(t *testing.T) {
	cfg := Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
		},
	}
	if err := cfg.DeleteProfile("gcp:default"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ActiveKey() != "" {
		t.Errorf("expected active profile cleared, got %q", cfg.ActiveKey())
	}
}

func TestDeleteProfileInactiveKeepsActive(t *testing.T) {
	cfg := Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
			"gcp:work":    {Provider: "gcp", Name: "work"},
		},
	}
	if err := cfg.DeleteProfile("gcp:work"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ActiveKey() != "gcp:default" {
		t.Errorf("expected active profile unchanged, got %q", cfg.ActiveKey())
	}
}

func TestSetActive(t *testing.T) {
	cfg := Config{
		ActiveProvider: "gcp",
		ActiveProfile:  "default",
		Profiles: map[string]Profile{
			"gcp:default": {Provider: "gcp", Name: "default"},
			"gcp:work":    {Provider: "gcp", Name: "work"},
		},
	}
	if err := cfg.SetActive("gcp:work"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ActiveProvider != "gcp" || cfg.ActiveProfile != "work" {
		t.Errorf("expected active profile gcp:work, got %s:%s", cfg.ActiveProvider, cfg.ActiveProfile)
	}
}

func TestSetActiveNotFound(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	err := cfg.SetActive("gcp:nonexistent")
	want := `profile "gcp:nonexistent" not found. Run 'ttscli profile list' to see available profiles`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestSetActiveInvalidKey(t *testing.T) {
	cfg := Config{Profiles: map[string]Profile{}}
	err := cfg.SetActive("invalid-format")
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid profile key error, got: %v", err)
	}
}
