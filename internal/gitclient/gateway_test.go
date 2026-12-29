package gitclient

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/wellch4n/oops/internal/domain"
	"golang.org/x/crypto/ssh"
)

func TestListRemoteBranchesFromTemporaryLocalRepo(t *testing.T) {
	repoDir := t.TempDir()
	repository, err := git.PlainInit(repoDir, false)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	worktree, err := repository.Worktree()
	if err != nil {
		t.Fatalf("worktree: %v", err)
	}
	readme := filepath.Join(repoDir, "README.md")
	if err := os.WriteFile(readme, []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := worktree.Add("README.md"); err != nil {
		t.Fatalf("add: %v", err)
	}
	when := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	if _, err := worktree.Commit("initial commit", &git.CommitOptions{
		Author: &object.Signature{Name: "Oops Tester", Email: "tester@example.com", When: when},
	}); err != nil {
		t.Fatalf("commit: %v", err)
	}
	head, err := repository.Head()
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	if err := repository.Storer.SetReference(head); err != nil {
		t.Fatalf("set head: %v", err)
	}
	cfg, err := repository.Config()
	if err != nil {
		t.Fatalf("config: %v", err)
	}
	cfg.Raw.SetOption("uploadpack", "", "allowFilter", "true")
	if err := repository.Storer.SetConfig(cfg); err != nil {
		t.Fatalf("set config: %v", err)
	}

	gateway := NewGoGitRepositoryGateway()
	branches, err := gateway.ListRemoteBranches(context.Background(), &domain.Environment{Name: "prod"}, repoDir)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(branches) == 0 {
		t.Fatal("expected at least one branch")
	}
	found := false
	for _, branch := range branches {
		if branch.CommitID == "" {
			t.Fatalf("branch %s missing commit id", branch.Name)
		}
		if branch.CommitMessage != nil && *branch.CommitMessage == "initial commit" {
			found = true
			if branch.CommitAuthor == nil || *branch.CommitAuthor != "Oops Tester" {
				t.Fatalf("author = %v", branch.CommitAuthor)
			}
		}
	}
	if !found {
		t.Fatalf("branches = %+v", branches)
	}
}

func TestSSHURLDetectionAndMissingPrivateKey(t *testing.T) {
	if !isSSHURL("git@github.com:org/repo.git") {
		t.Fatal("scp-like url should be ssh")
	}
	if !isSSHURL("ssh://git@github.com/org/repo.git") {
		t.Fatal("ssh:// url should be ssh")
	}
	if isSSHURL("https://github.com/org/repo.git") {
		t.Fatal("https url should not be ssh")
	}

	gateway := NewGoGitRepositoryGateway()
	_, err := gateway.ListRemoteBranches(context.Background(), &domain.Environment{Name: "prod"}, "git@github.com:org/repo.git")
	if err == nil {
		t.Fatal("expected missing private key error")
	}
}

func TestHTTPBasicAuthIsSelectedWhenCredentialsPresent(t *testing.T) {
	auth, err := authMethod(context.Background(), "https://github.com/org/repo.git", false, &domain.GitCredential{Username: "oops", Password: "secret"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	if auth == nil || auth.Name() == "" {
		t.Fatal("expected basic auth")
	}

	auth, err = authMethod(context.Background(), "https://github.com/org/repo.git", false, nil)
	if err != nil {
		t.Fatalf("public auth: %v", err)
	}
	if auth != nil {
		t.Fatal("public repos should list anonymously")
	}
}

func TestSSHAuthUsesRepositoryURLUserNotHTTPSUsername(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	crlfKey := strings.ReplaceAll(strings.TrimSuffix(string(pem.EncodeToMemory(block)), "\n"), "\n", "\r\n")
	cred := &domain.GitCredential{
		Username:   "https-user",
		Password:   "https-token",
		PrivateKey: crlfKey,
	}

	cases := []struct {
		repoURL  string
		wantUser string
	}{
		{repoURL: "git@github.com:TheForty6/website.git", wantUser: "git"},
		{repoURL: "ssh://deploy@gitlab.example.com:2222/group/repo.git", wantUser: "deploy"},
		{repoURL: "ssh://gitlab.example.com/group/repo.git", wantUser: "git"},
	}
	for _, tc := range cases {
		auth, err := authMethod(context.Background(), tc.repoURL, true, cred)
		if err != nil {
			t.Fatalf("authMethod(%q): %v", tc.repoURL, err)
		}
		sshMethod, ok := auth.(gitssh.AuthMethod)
		if !ok {
			t.Fatalf("authMethod(%q) returned %T, want gitssh.AuthMethod", tc.repoURL, auth)
		}
		cfg, err := sshMethod.ClientConfig()
		if err != nil {
			t.Fatalf("ClientConfig(%q): %v", tc.repoURL, err)
		}
		if cfg.User != tc.wantUser {
			t.Fatalf("authMethod(%q).User = %q, want %q", tc.repoURL, cfg.User, tc.wantUser)
		}
		if cfg.Timeout != listTimeout {
			t.Fatalf("authMethod(%q).Timeout = %v, want %v", tc.repoURL, cfg.Timeout, listTimeout)
		}
	}
}
