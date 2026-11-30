package gitbackup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	repoURLKey  = "SKILLVAULT_SYNC_REPO_URL"
	repoDirKey  = "SKILLVAULT_SYNC_REPO_DIR"
	branchKey   = "SKILLVAULT_SYNC_BRANCH"
	machineKey  = "SKILLVAULT_MACHINE_NAME"
	databaseKey = "SKILLVAULT_DB_PATH"
	autoPushKey = "SKILLVAULT_AUTO_PUSH"
	gitNameKey  = "SKILLVAULT_GIT_USER_NAME"
	gitEmailKey = "SKILLVAULT_GIT_USER_EMAIL"
)

type config struct {
	path, repoURL, repoDir, branch, machine, dbPath string
	gitName, gitEmail                               string
	autoPush                                        bool
}

func loadConfig(path, defaultDB string) (config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return config{}, err
	}
	if path == "" {
		path = os.Getenv("SKILLVAULT_SYNC_CONFIG")
	}
	if path == "" {
		path = filepath.Join(home, ".config", "skillvault-sync", "config.env")
	}
	hostname, _ := os.Hostname()
	values := map[string]string{
		repoURLKey:  "",
		repoDirKey:  filepath.Join(home, ".local", "share", "skillvault-sync", "repo"),
		branchKey:   "main",
		machineKey:  hostname,
		databaseKey: defaultDB,
		autoPushKey: "true",
		gitNameKey:  "",
		gitEmailKey: "",
	}
	expandPath := func(value string) string {
		value = os.ExpandEnv(value)
		if value == "~" {
			return home
		}
		if strings.HasPrefix(value, "~/") || strings.HasPrefix(value, "~\\") {
			return filepath.Join(home, value[2:])
		}
		return value
	}
	path = expandPath(path)
	// The configuration path is chosen by the local user through --config or
	// SKILLVAULT_SYNC_CONFIG, matching the Python skillvault-sync tool.
	file, err := os.Open(path) // #nosec G304 G703 -- user-selected local config file
	if err == nil {
		defer file.Close()
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			key, value, ok := strings.Cut(line, "=")
			key = strings.TrimSpace(key)
			if _, known := values[key]; ok && known {
				value = strings.TrimSpace(value)
				if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[0] == value[len(value)-1] {
					value = value[1 : len(value)-1]
				}
				values[key] = value
			}
		}
		if err := scanner.Err(); err != nil {
			return config{}, err
		}
	} else if !os.IsNotExist(err) {
		return config{}, err
	}
	for key := range values {
		if value, ok := os.LookupEnv(key); ok {
			values[key] = value
		}
	}
	for _, key := range []string{repoDirKey, databaseKey} {
		values[key] = expandPath(values[key])
	}
	if values[repoDirKey] == "" || values[databaseKey] == "" || values[branchKey] == "" {
		return config{}, fmt.Errorf("%s, %s and %s must have values", repoDirKey, databaseKey, branchKey)
	}
	repoDir, err := filepath.Abs(values[repoDirKey])
	if err != nil {
		return config{}, err
	}
	dbPath, err := filepath.Abs(values[databaseKey])
	if err != nil {
		return config{}, err
	}
	autoPush := strings.ToLower(values[autoPushKey])
	return config{
		path: path, repoURL: values[repoURLKey], repoDir: repoDir, branch: values[branchKey],
		machine: values[machineKey], dbPath: dbPath, gitName: values[gitNameKey], gitEmail: values[gitEmailKey],
		autoPush: autoPush == "true" || autoPush == "1" || autoPush == "yes",
	}, nil
}

func (cfg config) write(updateRepo bool) error {
	if updateRepo {
		// Preserve the other settings from disk, including any that are
		// temporarily overridden in the current process environment.
		previous, err := os.ReadFile(cfg.path) // #nosec G304 G703 -- user-selected local config file
		if err == nil {
			if strings.ContainsAny(cfg.repoURL, "\r\n") {
				return fmt.Errorf("%s must fit on one line", repoURLKey)
			}
			var body strings.Builder
			for _, line := range strings.Split(strings.TrimRight(string(previous), "\r\n"), "\n") {
				key, _, _ := strings.Cut(line, "=")
				if strings.TrimSpace(key) != repoURLKey {
					body.WriteString(line)
					body.WriteByte('\n')
				}
			}
			fmt.Fprintf(&body, "%s=\"%s\"\n", repoURLKey, cfg.repoURL)
			file, err := os.CreateTemp(filepath.Dir(cfg.path), ".skillvault-config-")
			if err != nil {
				return err
			}
			defer os.Remove(file.Name())
			_, err = file.WriteString(body.String())
			if err := errors.Join(err, file.Close()); err != nil {
				return err
			}
			return os.Rename(file.Name(), cfg.path)
		}
		if !os.IsNotExist(err) {
			return err
		}
	}
	var body strings.Builder
	body.WriteString("# SkillVault Git backup configuration\n")
	for _, setting := range [][2]string{
		{repoURLKey, cfg.repoURL}, {repoDirKey, cfg.repoDir}, {branchKey, cfg.branch},
		{machineKey, cfg.machine}, {databaseKey, cfg.dbPath}, {autoPushKey, fmt.Sprint(cfg.autoPush)},
		{gitNameKey, cfg.gitName}, {gitEmailKey, cfg.gitEmail},
	} {
		if strings.ContainsAny(setting[1], "\r\n") {
			return fmt.Errorf("%s must fit on one line", setting[0])
		}
		fmt.Fprintf(&body, "%s=\"%s\"\n", setting[0], setting[1])
	}
	if err := os.MkdirAll(filepath.Dir(cfg.path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(cfg.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := file.WriteString(body.String()); err != nil {
		return errors.Join(err, file.Close(), os.Remove(cfg.path))
	}
	return file.Close()
}

func (cfg config) writeInitializedConfig(ctx context.Context, updateRepo bool) error {
	if cfg.repoURL == "" {
		return cfg.write(updateRepo)
	}
	origin, err := git(ctx, cfg.repoDir, "config", "--get", "remote.origin.url")
	if err != nil {
		return err
	}
	// Git resolves a local source path from the clone command's working
	// directory and stores it as an absolute origin URL.
	if same, _ := sameFile(origin, cfg.repoURL); same {
		cfg.repoURL = origin
	}
	return cfg.write(updateRepo)
}
