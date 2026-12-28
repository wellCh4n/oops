package gitclient

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/wellch4n/oops/internal/domain"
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
	auth, err := authMethod(false, &domain.GitCredential{Username: "oops", Password: "secret"})
	if err != nil {
		t.Fatalf("auth: %v", err)
	}
	if auth == nil || auth.Name() == "" {
		t.Fatal("expected basic auth")
	}

	auth, err = authMethod(false, nil)
	if err != nil {
		t.Fatalf("public auth: %v", err)
	}
	if auth != nil {
		t.Fatal("public repos should list anonymously")
	}
}
