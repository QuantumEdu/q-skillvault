package gitbackup

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var gitHTTPURL = regexp.MustCompile(`(?i)https?://[^[:space:]'"<>]+`)

var githubSCP = regexp.MustCompile(`(?i)^git@github\.com:([^:]+)$`)

// GitHub accepts several URLs for the same repository. For other hosts, keep
// the URL intact because the port, account, and path can identify distinct repos.
func remoteKey(remote string) string {
	if match := githubSCP.FindStringSubmatch(remote); match != nil {
		remote = "ssh://git@github.com/" + match[1]
	}
	parsed, err := url.Parse(remote)
	if err != nil || !strings.EqualFold(parsed.Hostname(), "github.com") ||
		parsed.ForceQuery || parsed.RawQuery != "" || parsed.Fragment != "" {
		return remote
	}
	switch parsed.Scheme {
	case "https":
		if port := parsed.Port(); port != "" && port != "443" {
			return remote
		}
	case "ssh":
		if port := parsed.Port(); port != "" && port != "22" || parsed.User.Username() != "git" {
			return remote
		}
	default:
		return remote
	}
	path := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(parsed.EscapedPath(), "/"), "/"), ".git")
	owner, repository, ok := strings.Cut(path, "/")
	if !ok || owner == "" || repository == "" || strings.Contains(repository, "/") {
		return remote
	}
	return "https://github.com/" + strings.ToLower(path)
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	// Arguments go directly to Git without a shell. The ext transport is
	// disabled so a configured remote cannot run arbitrary commands.
	command := exec.CommandContext(ctx, "git", append([]string{"-c", "protocol.ext.allow=never"}, args...)...) // #nosec G204 -- fixed executable and argument vector
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		detail := gitHTTPURL.ReplaceAllString(string(output), "[remote URL]")
		// Git may print URLs containing credentials. Keep them out of errors.
		return "", fmt.Errorf("git: %w: %s", err, strings.TrimSpace(detail))
	}
	return strings.TrimSpace(string(output)), nil
}

func (cfg config) init(ctx context.Context, updateRepo bool) error {
	if _, err := git(ctx, "", "check-ref-format", "refs/heads/"+cfg.branch); err != nil {
		return fmt.Errorf("invalid backup branch: %w", err)
	}
	if _, err := os.Lstat(filepath.Join(cfg.repoDir, ".git")); err == nil {
		if err := cfg.checkRepository(ctx); err != nil {
			return err
		}
		return cfg.writeInitializedConfig(ctx, updateRepo)
	} else if !os.IsNotExist(err) {
		return err
	}
	if cfg.repoURL == "" {
		return fmt.Errorf("set %s or pass --repo to clone your backup repository", repoURLKey)
	}
	if err := os.MkdirAll(cfg.repoDir, 0700); err != nil {
		return err
	}
	if _, err := git(ctx, "", "clone", "--", cfg.repoURL, cfg.repoDir); err != nil {
		return err
	}
	if _, err := git(ctx, cfg.repoDir, "rev-parse", "--verify", "HEAD"); err != nil {
		// A remote can have a backup branch even when its symbolic HEAD
		// points to a branch that was deleted or never created.
		remoteRef := "refs/remotes/origin/" + cfg.branch
		if _, err := git(ctx, cfg.repoDir, "show-ref", "--verify", "--quiet", remoteRef); err == nil {
			if _, err := git(ctx, cfg.repoDir, "switch", "--track", "origin/"+cfg.branch); err != nil {
				return err
			}
		} else if _, err := git(ctx, cfg.repoDir, "symbolic-ref", "HEAD", "refs/heads/"+cfg.branch); err != nil {
			return err
		}
		return cfg.writeInitializedConfig(ctx, updateRepo)
	}
	branch, err := git(ctx, cfg.repoDir, "branch", "--show-current")
	if err != nil {
		return err
	}
	if branch != cfg.branch {
		if _, err := git(ctx, cfg.repoDir, "switch", "--track", "origin/"+cfg.branch); err != nil {
			return err
		}
	}
	return cfg.writeInitializedConfig(ctx, updateRepo)
}

func (cfg config) checkRepository(ctx context.Context) error {
	path, err := git(ctx, cfg.repoDir, "rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("backup repository is unavailable, run skillvault sync git init: %w", err)
	}
	same, err := sameFile(path, cfg.repoDir)
	if err != nil {
		return err
	}
	if !same {
		return errors.New("configured backup directory is not the root of the Git checkout")
	}
	branch, err := git(ctx, cfg.repoDir, "branch", "--show-current")
	if err != nil {
		return err
	}
	if branch != cfg.branch {
		return fmt.Errorf("backup checkout is on branch %q, expected %q", branch, cfg.branch)
	}
	if cfg.repoURL != "" {
		origin, err := git(ctx, cfg.repoDir, "config", "--get", "remote.origin.url")
		if err != nil {
			return err
		}
		if origin != cfg.repoURL && remoteKey(origin) != remoteKey(cfg.repoURL) {
			same, _ := sameFile(origin, cfg.repoURL)
			if !same {
				return errors.New("backup checkout origin differs from the configured repository")
			}
		}
	}
	return nil
}

// A SQLite write lock serializes Git and catalog updates by this command.
// The operating system releases it on exit, including after interruption.
func (cfg config) withRepoLock(ctx context.Context, action func() error) error {
	if err := cfg.checkRepository(ctx); err != nil {
		return err
	}
	gitDir, err := git(ctx, cfg.repoDir, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return err
	}
	conn, err := openDatabase(filepath.Join(gitDir, "skillvault-sync.lock.db"), "rwc")
	if err != nil {
		return err
	}
	defer conn.Close()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("lock backup repository: %w", err)
	}
	defer tx.Rollback()
	return action()
}

func (cfg config) pull(ctx context.Context) error {
	ref := "refs/heads/" + cfg.branch
	_, err := git(ctx, cfg.repoDir, "ls-remote", "--exit-code", "--heads", "origin", ref)
	var status *exec.ExitError
	if errors.As(err, &status) && status.ExitCode() == 2 {
		// A newly initialized backup remote may still have no commits.
		return nil
	}
	if err != nil {
		return err
	}
	_, err = git(ctx, cfg.repoDir, "pull", "--ff-only", "--no-rebase", "origin", ref)
	return err
}

func (cfg config) exportSnapshot(ctx context.Context, note string, push bool) error {
	same, err := sameFile(cfg.dbPath, filepath.Join(cfg.repoDir, "vault.db"))
	if err != nil {
		return err
	}
	if same {
		return errors.New("the backup repository cannot contain the active database")
	}
	stage, err := os.MkdirTemp(cfg.repoDir, ".skillvault-snapshot-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	working := filepath.Join(stage, "vault.db")
	if err := snapshot(ctx, cfg.dbPath, working); err != nil {
		return err
	}
	if err := migrateDatabase(working); err != nil {
		return err
	}
	stagingRoot, err := os.OpenRoot(stage)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	catalog, err := buildCatalog(ctx, stagingRoot, working, now)
	if closeErr := stagingRoot.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(working, 0600); err != nil {
		return err
	}
	if err := publishCatalog(cfg.repoDir, filepath.Base(stage), catalog.dated); err != nil {
		return err
	}
	if !push || !cfg.autoPush {
		return nil
	}
	paths := []string{"vault.db", "README.md", "data/projects.json", "data/entries.json", catalog.dated}
	tracked, err := git(ctx, cfg.repoDir, "ls-files", "--", "data/entries/")
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(cfg.repoDir, "data", "entries"))
	if err != nil {
		return err
	}
	if tracked != "" || len(entries) > 0 {
		paths = append(paths, "data/entries")
	}
	if _, err := git(ctx, cfg.repoDir, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return err
	}
	var commit []string
	if cfg.gitName != "" {
		commit = append(commit, "-c", "user.name="+cfg.gitName)
	}
	if cfg.gitEmail != "" {
		commit = append(commit, "-c", "user.email="+cfg.gitEmail)
	}
	// Git stores commit messages as UTF-8. Preserve readable notes while
	// keeping arbitrary control characters out of the command arguments.
	message := sanitizeCommitMessage(cfg.machine, note, now.Format("20060102-150405"), catalog)
	commit = append(commit, "commit", "--only", "-m", message, "--")
	if _, err := git(ctx, cfg.repoDir, append(commit, paths...)...); err != nil {
		return err
	}
	_, err = git(ctx, cfg.repoDir, "push", "origin", "HEAD:refs/heads/"+cfg.branch)
	return err
}

func sanitizeCommitMessage(machine, note, timestamp string, catalog catalogResult) string {
	// Keep the subject format written by the Python skillvault-sync tool.
	message := fmt.Sprintf("backup(%s): snapshot %s (%d entries, %d projects)",
		machine, timestamp, catalog.entries, catalog.projects)
	if note != "" {
		message += " — " + note
	}
	var clean strings.Builder
	for _, r := range message {
		if r == 0 || (r < 32 && r != 9 && r != 10) || r == 127 {
			continue
		}
		clean.WriteRune(r)
	}
	return strings.TrimSpace(clean.String())
}

func publishCatalog(repoDir, stage, dated string) (publishErr error) {
	repo, err := os.OpenRoot(repoDir)
	if err != nil {
		return err
	}
	defer repo.Close()
	for _, dir := range []string{"data", "exports"} {
		if err := repo.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := repo.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("backup path %s must be a directory", dir)
		}
	}
	entries := "data/entries"
	oldEntries := filepath.Join(stage, "previous-entries")
	paths := []string{"data/projects.json", "data/entries.json", dated, "README.md", "vault.db"}
	previous := make(map[string]string, len(paths))
	if err := repo.Mkdir(filepath.Join(stage, "previous"), 0700); err != nil {
		return err
	}
	for i, path := range paths {
		info, err := repo.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("backup path %s must be a regular file", path)
		}
		copyPath := filepath.Join(stage, "previous", fmt.Sprint(i))
		if err := repo.Link(path, copyPath); err != nil {
			return err
		}
		previous[path] = copyPath
	}
	var movedOldEntries, publishedEntries bool
	var published []string
	defer func() {
		if publishErr == nil {
			return
		}
		for i := len(published) - 1; i >= 0; i-- {
			path := published[i]
			if copyPath, ok := previous[path]; ok {
				publishErr = errors.Join(publishErr, repo.Rename(copyPath, path))
			} else {
				publishErr = errors.Join(publishErr, repo.Remove(path))
			}
		}
		if publishedEntries {
			publishErr = errors.Join(publishErr, repo.Rename(entries, filepath.Join(stage, entries)))
		}
		if movedOldEntries {
			publishErr = errors.Join(publishErr, repo.Rename(oldEntries, entries))
		}
	}()
	if info, err := repo.Lstat(entries); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("backup path %s must be a directory", entries)
		}
		if err := repo.Rename(entries, oldEntries); err != nil {
			return err
		}
		movedOldEntries = true
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := repo.Rename(filepath.Join(stage, entries), entries); err != nil {
		return err
	}
	publishedEntries = true
	for _, path := range paths {
		if err := repo.Rename(filepath.Join(stage, path), path); err != nil {
			return err
		}
		published = append(published, path)
	}
	return nil
}
