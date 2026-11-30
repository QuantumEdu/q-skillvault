package gitbackup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckoutSnapshotRequiresRegularFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.db")
	if err := checkCheckoutSnapshot(path); !os.IsNotExist(err) {
		t.Fatalf("missing snapshot: %v", err)
	}
	valid := filepath.Join(dir, "regular.db")
	if err := os.WriteFile(valid, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkCheckoutSnapshot(valid); err != nil {
		t.Fatalf("regular snapshot: %v", err)
	}
	for _, name := range []string{path, valid + "-wal"} {
		if err := os.Symlink(valid, name); err != nil {
			t.Skipf("symlinks not available: %v", err)
		}
	}
	for _, name := range []string{path, valid} {
		if err := checkCheckoutSnapshot(name); err == nil || !strings.Contains(err.Error(), "must be a regular file") {
			t.Fatalf("snapshot with a symlink: %v", err)
		}
	}
}

func TestRemoteKeyMatchesEquivalentURLs(t *testing.T) {
	repository := "https://github.com/QuantumEdu/private-backup.git"
	for _, remote := range []string{
		"https://github.com/QuantumEdu/private-backup",
		"https://token@GitHub.com/QuantumEdu/private-backup.git/",
		"ssh://git@github.com/QuantumEdu/private-backup.git",
		"git@github.com:QuantumEdu/private-backup.git",
		"https://github.com:443/quantumedu/private-backup",
	} {
		if remoteKey(remote) != remoteKey(repository) {
			t.Errorf("remoteKey(%q) = %q, want %q", remote, remoteKey(remote), remoteKey(repository))
		}
	}
	for _, remote := range []string{
		"https://github.com/QuantumEdu/other-backup.git",
		"https://gitlab.com/QuantumEdu/private-backup.git",
		"ssh://git@github.com:2222/QuantumEdu/private-backup.git",
		"https://github.com:8443/QuantumEdu/private-backup.git",
		"http://github.com/QuantumEdu/private-backup.git",
		"C:/QuantumEdu/private-backup.git",
	} {
		if remoteKey(remote) == remoteKey(repository) {
			t.Errorf("remoteKey(%q) matched %q", remote, repository)
		}
	}
	for _, pair := range [][2]string{
		{"/backup.git", "backup.git"},
		{"/backup.git", "/backup"},
		{"user@host:backup.git", "user@host:/backup.git"},
		{"ssh://alice@host/backup.git", "ssh://bob@host/backup.git"},
	} {
		if remoteKey(pair[0]) == remoteKey(pair[1]) {
			t.Errorf("distinct remotes %q and %q matched", pair[0], pair[1])
		}
	}
}
