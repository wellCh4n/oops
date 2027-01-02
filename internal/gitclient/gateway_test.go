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
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/wellch4n/oops/internal/domain"
	"golang.org/x/crypto/ssh"
)

func TestListRemoteBranchesAndOnDemandCommitFromTemporaryLocalRepo(t *testing.T) {
	repoDir := t.TempDir()
	repository, err := git.PlainInit(repoDir, false)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	worktree, err := repository.Worktree()
	if err != nil {
		t.Fatalf("worktree: %v", err)
	}
	nestedDir := filepath.Join(repoDir, "a", "b", "c")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	readme := filepath.Join(nestedDir, "README.md")
	if err := os.WriteFile(readme, []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := worktree.Add("a/b/c/README.md"); err != nil {
		t.Fatalf("add: %v", err)
	}
	when := time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)
	firstHash, err := worktree.Commit("initial commit", &git.CommitOptions{
		Author: &object.Signature{Name: "Oops Tester", Email: "tester@example.com", When: when},
	})
	if err != nil {
		t.Fatalf("commit: %v", err)
	}
	head, err := repository.Head()
	if err != nil {
		t.Fatalf("head: %v", err)
	}
	defaultBranch := head.Name().Short()

	// Create a second branch with a distinct commit so we can verify commit metadata
	// is fetched only for the requested branch.
	if err := worktree.Checkout(&git.CheckoutOptions{
		Branch: plumbing.NewBranchReferenceName("feature/demo"),
		Create: true,
	}); err != nil {
		t.Fatalf("checkout feature/demo: %v", err)
	}
	if err := os.WriteFile(readme, []byte("feature change\n"), 0o644); err != nil {
		t.Fatalf("write feature: %v", err)
	}
	if _, err := worktree.Add("a/b/c/README.md"); err != nil {
		t.Fatalf("add feature: %v", err)
	}
	featureHash, err := worktree.Commit("feature commit", &git.CommitOptions{
		Author: &object.Signature{Name: "Feature Dev", Email: "dev@example.com", When: when.Add(time.Hour)},
	})
	if err != nil {
		t.Fatalf("commit feature: %v", err)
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
	env := &domain.Environment{Name: "prod"}

	// 1. Listing without commitBranch only returns branch names + commit SHAs (no packfile).
	plainBranches, err := gateway.ListRemoteBranches(context.Background(), env, repoDir, "")
	if err != nil {
		t.Fatalf("list plain: %v", err)
	}
	if len(plainBranches) != 2 {
		t.Fatalf("expected 2 branches, got %+v", plainBranches)
	}
	for _, b := range plainBranches {
		if b.CommitID == "" {
			t.Fatalf("branch %s missing commit id", b.Name)
		}
		if b.CommitMessage != nil {
			t.Fatalf("expected nil commitMessage for %s when commitBranch is empty, got %q", b.Name, *b.CommitMessage)
		}
	}

	// 2. Listing with commitBranch fetches commit metadata only for that branch (via tree:0).
	branches, err := gateway.ListRemoteBranches(context.Background(), env, repoDir, defaultBranch)
	if err != nil {
		t.Fatalf("list with commitBranch: %v", err)
	}
	byName := make(map[string]domain.GitBranchView, len(branches))
	for _, b := range branches {
		byName[b.Name] = b
	}
	mainView := byName[defaultBranch]
	if mainView.CommitID != firstHash.String() {
		t.Fatalf("default branch commit = %s, want %s", mainView.CommitID, firstHash)
	}
	if mainView.CommitMessage == nil || *mainView.CommitMessage != "initial commit" {
		t.Fatalf("default branch commitMessage = %v, want 'initial commit'", mainView.CommitMessage)
	}
	if mainView.CommitAuthor == nil || *mainView.CommitAuthor != "Oops Tester" {
		t.Fatalf("default branch author = %v", mainView.CommitAuthor)
	}
	featureView := byName["feature/demo"]
	if featureView.CommitID != featureHash.String() {
		t.Fatalf("feature branch commit = %s, want %s", featureView.CommitID, featureHash)
	}
	if featureView.CommitMessage != nil {
		t.Fatalf("non-selected branch should not have commitMessage fetched, got %q", *featureView.CommitMessage)
	}

	// 3. On-demand single-branch commit lookup returns metadata for the requested branch.
	detail, err := gateway.GetRemoteBranchCommit(context.Background(), env, repoDir, "feature/demo")
	if err != nil {
		t.Fatalf("get branch commit: %v", err)
	}
	if detail == nil || detail.CommitID != featureHash.String() {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.CommitMessage == nil || *detail.CommitMessage != "feature commit" {
		t.Fatalf("detail message = %v", detail.CommitMessage)
	}
	if detail.CommitAuthor == nil || *detail.CommitAuthor != "Feature Dev" {
		t.Fatalf("detail author = %v", detail.CommitAuthor)
	}

	// 4. Missing branch returns (nil, nil).
	missing, err := gateway.GetRemoteBranchCommit(context.Background(), env, repoDir, "does-not-exist")
	if err != nil {
		t.Fatalf("missing branch error: %v", err)
	}
	if missing != nil {
		t.Fatalf("expected nil for missing branch, got %+v", missing)
	}

	// 5. No cross-call caching: a freshly pushed commit is visible immediately.
	if err := os.WriteFile(readme, []byte("fresh push\n"), 0o644); err != nil {
		t.Fatalf("write fresh: %v", err)
	}
	if _, err := worktree.Add("a/b/c/README.md"); err != nil {
		t.Fatalf("add fresh: %v", err)
	}
	freshHash, err := worktree.Commit("fresh push commit", &git.CommitOptions{
		Author: &object.Signature{Name: "Feature Dev", Email: "dev@example.com", When: when.Add(2 * time.Hour)},
	})
	if err != nil {
		t.Fatalf("commit fresh: %v", err)
	}
	freshDetail, err := gateway.GetRemoteBranchCommit(context.Background(), env, repoDir, "feature/demo")
	if err != nil {
		t.Fatalf("get fresh commit: %v", err)
	}
	if freshDetail == nil || freshDetail.CommitID != freshHash.String() {
		t.Fatalf("freshDetail = %+v, want %s", freshDetail, freshHash)
	}
	if freshDetail.CommitMessage == nil || *freshDetail.CommitMessage != "fresh push commit" {
		t.Fatalf("freshDetail message = %v", freshDetail.CommitMessage)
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
	_, err := gateway.ListRemoteBranches(context.Background(), &domain.Environment{Name: "prod"}, "git@github.com:org/repo.git", "")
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
