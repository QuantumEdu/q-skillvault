package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitBackupAcrossTwoVaults(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("Git is required")
	}
	bin := buildSkillvaultBinary(t)
	dir := t.TempDir()
	remote := filepath.Join(dir, "backup remote.git")
	env := append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	workingDir := ""
	run := func(name string, extraEnv []string, success bool, want string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(env, extraEnv...)
		cmd.Dir = workingDir
		out, err := cmd.CombinedOutput()
		if (err == nil) != success || !strings.Contains(string(out), want) {
			t.Fatalf("%v: got %v and %q, want success=%t and %q", args, err, out, success, want)
		}
		return string(out)
	}
	run("git", nil, true, "", "init", "--bare", "--initial-branch=main", remote)
	type device struct {
		vault, checkout, config string
	}
	create := func(name, configuredRemote string) device {
		t.Helper()
		d := device{
			vault:    filepath.Join(dir, "vault "+name),
			checkout: filepath.Join(dir, "checkout "+name),
			config:   filepath.Join(dir, name+".env"),
		}
		// An existing config.env uses the same quoting and keys as the Python tool.
		config := fmt.Sprintf("SKILLVAULT_SYNC_REPO_URL=\"%s\"\nSKILLVAULT_SYNC_REPO_DIR=\"%s\"\n"+
			"SKILLVAULT_GIT_USER_NAME='SkillVault Test'\nSKILLVAULT_GIT_USER_EMAIL='skillvault@example.invalid'\n",
			filepath.ToSlash(configuredRemote), filepath.ToSlash(d.checkout))
		if err := os.WriteFile(d.config, []byte(config), 0600); err != nil {
			t.Fatal(err)
		}
		return d
	}
	skillvault := func(d device, success bool, want string, args ...string) string {
		t.Helper()
		return run(bin, []string{"SKILLVAULT_HOME=" + d.vault, "SKILLVAULT_SYNC_CONFIG=" + d.config},
			success, want, args...)
	}
	a, b := create("a", remote), create("b", filepath.Join(dir, "previous.git"))
	skillvault(a, true, "skillvault sync git", "sync", "git", "--help")
	skillvault(a, true, "missing", "sync", "git", "status")
	skillvault(a, true, "Backup checkout:", "sync", "git", "init")
	if _, err := os.Stat(a.vault); !os.IsNotExist(err) {
		t.Fatalf("git init should not create the active vault: %v", err)
	}
	skillvault(a, true, "initialized", "setup")
	skillvault(a, true, "alpha-guide", "add-entry", "--title", "Alpha Guide", "--type", "skill", "--summary", "Alpha guidance")
	// A failed push leaves a local commit and a usable checkout for retry.
	run("git", nil, true, "", "-C", a.checkout, "config", "remote.origin.pushurl", filepath.Join(dir, "missing.git"))
	skillvault(a, false, "Could not read from remote", "sync", "git", "snapshot")
	run("git", nil, true, "backup(", "-C", a.checkout, "log", "-1", "--format=%s")
	run("git", nil, true, "", "-C", a.checkout, "config", "--unset", "remote.origin.pushurl")
	skillvault(a, true, "", "sync", "git")
	run("git", nil, true, "Alpha Guide", "--git-dir", remote, "show", "main:data/entries/alpha-guide.md")
	run("git", nil, true, "Alpha Guide", "--git-dir", remote, "show", "main:data/entries.json")
	run("git", nil, true, "alpha-guide.md", "--git-dir", remote, "show", "main:README.md")
	run("git", nil, true, "skillvault-backup-", "--git-dir", remote, "ls-tree", "main:exports")

	run("git", nil, true, "", "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/missing-default")
	workingDir = dir
	skillvault(b, true, "Backup checkout:", "sync", "git", "--config", b.config, "init", "--repo", "./backup remote.git")
	workingDir = ""
	run("git", nil, true, "", "--git-dir", remote, "symbolic-ref", "HEAD", "refs/heads/main")
	remoteSnapshot := filepath.Join(b.checkout, "vault.db")
	skillvault(b, false, "pass --yes", "sync", "git", "apply", "--unified", remoteSnapshot)
	skillvault(b, true, "Restored vault:", "sync", "git", "apply", "--unified", remoteSnapshot, "--yes")
	skillvault(b, true, "Alpha guidance", "read", "alpha-guide")
	skillvault(b, true, "beta-guide", "add-entry", "--title", "Beta Guide", "--type", "skill", "--summary", "Beta guidance")
	skillvault(b, true, "Merged", "sync", "git", "sync", "--note", `a "quoted" note; on B`)
	run("git", nil, true, `(2 entries, 0 projects) — a "quoted" note; on B`, "--git-dir", remote, "log", "-1", "--format=%s", "main")

	// Attachment backup is an opt-in, local-only snapshot. Restoring on a
	// third device must recover the exact bytes without changing the remote.
	payload := []byte{0, 1, 2, 0xff, 0x0a}
	attachment := filepath.Join(dir, "attachment.bin")
	if err := os.WriteFile(attachment, payload, 0600); err != nil {
		t.Fatal(err)
	}
	skillvault(a, true, "Saved artifact:", "save-artifact", "--title", "Binary Artifact", "--file", attachment)
	beforeObjects := run("git", nil, true, "", "--git-dir", remote, "rev-parse", "main")
	skillvault(a, false, "requires --no-push", "sync", "git", "snapshot", "--include-objects")
	bundleOut := skillvault(a, true, "Object snapshot:", "sync", "git", "snapshot", "--include-objects", "--no-push")
	_, bundle, ok := strings.Cut(bundleOut, "Object snapshot: ")
	if !ok {
		t.Fatalf("local bundle path missing: %q", bundleOut)
	}
	bundle = strings.TrimSpace(bundle)
	if status := run("git", nil, true, "", "-C", a.checkout, "status", "--porcelain"); status != "" {
		t.Fatalf("artifact snapshot touched checkout: %q", status)
	}
	if after := run("git", nil, true, "", "--git-dir", remote, "rev-parse", "main"); after != beforeObjects {
		t.Fatal("attachment snapshot unexpectedly changed remote branch")
	}
	snapshot := filepath.Join(bundle, "vault.db")
	archive := filepath.Join(bundle, "vault.objects.zip")
	c := create("c", remote) // No initialized checkout or active vault.
	// A syntactically valid ZIP whose member bytes disagree with SQLite
	// must fail before creating an active database.
	var altered bytes.Buffer
	original, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(&altered)
	if err := writer.SetComment(original.Comment); err != nil {
		t.Fatal(err)
	}
	for _, file := range original.File {
		member, err := writer.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := member.Write(bytes.Repeat([]byte{0x42}, len(payload))); err != nil {
			t.Fatal(err)
		}
	}
	if err := original.Close(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	tampered := filepath.Join(dir, "tampered.zip")
	if err := os.WriteFile(tampered, altered.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	skillvault(c, false, "does not match its recorded size or SHA-256", "sync", "git", "apply",
		"--unified", snapshot, "--objects", tampered, "--yes")
	if _, err := os.Stat(filepath.Join(c.vault, "vault.db")); !os.IsNotExist(err) {
		t.Fatalf("failed restore modified destination database: %v", err)
	}

	skillvault(c, true, "Restored vault and objects:", "sync", "git", "apply",
		"--unified", snapshot, "--objects", archive, "--yes")
	var restored string
	if err := filepath.WalkDir(filepath.Join(c.vault, "objects"), func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			restored = path
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(restored); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("restored attachment: got %x, err %v", got, err)
	}
	skillvault(c, true, "Restored vault and objects:", "sync", "git", "apply",
		"--unified", snapshot, "--objects", archive, "--yes")
	if err := os.WriteFile(restored, []byte("local file"), 0600); err != nil {
		t.Fatal(err)
	}
	skillvault(c, false, "refusing to overwrite existing artifact", "sync", "git", "apply",
		"--unified", snapshot, "--objects", archive, "--yes")
	if got, err := os.ReadFile(restored); err != nil || string(got) != "local file" {
		t.Fatalf("conflicting attachment was modified: %q, %v", got, err)
	}
	skillvault(c, false, "does not match", "sync", "git", "apply",
		"--unified", remoteSnapshot, "--objects", archive, "--yes")
	run(bin, []string{"SKILLVAULT_HOME=" + c.vault, "SKILLVAULT_SYNC_CONFIG=" + c.config,
		"SKILLVAULT_DB_PATH=" + filepath.Join(dir, "other.db")}, false, "check SKILLVAULT_DB_PATH",
		"sync", "git", "apply", "--unified", snapshot, "--objects", archive, "--yes")

	skillvault(a, true, "", "sync", "git", "pull")
	skillvault(a, true, "1 checkout only, 1 shared", "sync", "git", "status")
	merged := filepath.Join(dir, "merged database.db")
	skillvault(a, true, "+1 new entries", "sync", "git", "unify", "--out", merged)
	skillvault(a, true, "Pre-apply backup:", "sync", "git", "apply", "--unified", merged, "--yes")
	skillvault(a, true, "Beta guidance", "read", "beta-guide")
	before := run("git", nil, true, "", "--git-dir", remote, "rev-parse", "main")
	skillvault(a, true, "", "sync", "git", "snapshot", "--no-push")
	after := run("git", nil, true, "", "--git-dir", remote, "rev-parse", "main")
	if before != after {
		t.Fatal("--no-push changed the remote branch")
	}
}
