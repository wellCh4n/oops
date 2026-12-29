package gitclient

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	gitssh "github.com/go-git/go-git/v5/plumbing/transport/ssh"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/domain"
	"golang.org/x/crypto/ssh"
)

const (
	branchRefPrefix  = "refs/heads/"
	sshSchemePrefix  = "ssh://"
	listTimeout      = 15 * time.Second
	cacheTTL         = 60 * time.Second
	maxMessageLength = 200
	defaultSSHUser   = "git"
)

type cachedBranches struct {
	expires  time.Time
	branches []domain.GitBranchView
}

// GoGitRepositoryGateway lists remote refs from the OOPS process with go-git.
type GoGitRepositoryGateway struct {
	mu    sync.Mutex
	cache map[string]cachedBranches
}

// NewGoGitRepositoryGateway constructs a git repository gateway.
func NewGoGitRepositoryGateway() *GoGitRepositoryGateway {
	return &GoGitRepositoryGateway{cache: make(map[string]cachedBranches)}
}

func (g *GoGitRepositoryGateway) ListRemoteBranches(ctx context.Context, env *domain.Environment, repositoryURL string) ([]domain.GitBranchView, error) {
	envName := ""
	if env != nil {
		envName = env.Name
	}
	key := envName + "|" + repositoryURL
	if cached, ok := g.cached(key); ok {
		return cached, nil
	}
	branches, err := g.fetchRemoteBranches(ctx, env, repositoryURL)
	if err != nil {
		return nil, err
	}
	g.store(key, branches)
	return branches, nil
}

func (g *GoGitRepositoryGateway) cached(key string) ([]domain.GitBranchView, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	entry, ok := g.cache[key]
	if !ok || time.Now().After(entry.expires) {
		return nil, false
	}
	return cloneBranches(entry.branches), true
}

func (g *GoGitRepositoryGateway) store(key string, branches []domain.GitBranchView) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cache[key] = cachedBranches{expires: time.Now().Add(cacheTTL), branches: cloneBranches(branches)}
}

func (g *GoGitRepositoryGateway) fetchRemoteBranches(ctx context.Context, env *domain.Environment, repositoryURL string) ([]domain.GitBranchView, error) {
	var credential *domain.GitCredential
	if env != nil {
		credential = env.GitCredential
	}
	repositoryURL = normalizeRepositoryURL(repositoryURL)
	overSSH := isSSHURL(repositoryURL)
	auth, err := authMethod(repositoryURL, overSSH, credential)
	if err != nil {
		return nil, err
	}

	listCtx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	remote := git.NewRemote(memory.NewStorage(), &config.RemoteConfig{
		Name: "origin",
		URLs: []string{repositoryURL},
	})
	refs, err := remote.ListContext(listCtx, &git.ListOptions{Auth: auth})
	if err != nil {
		envName := ""
		if env != nil {
			envName = env.Name
		}
		log.Printf("Failed to list remote branches of %s in environment %s: %v", repositoryURL, envName, err)
		return nil, apperr.Wrap(describeFailure(repositoryURL, err), err)
	}

	tips := make(map[string]plumbing.Hash)
	for _, ref := range refs {
		name := ref.Name().String()
		if strings.HasPrefix(name, branchRefPrefix) && !ref.Hash().IsZero() {
			branch := strings.TrimPrefix(name, branchRefPrefix)
			if _, exists := tips[branch]; !exists {
				tips[branch] = ref.Hash()
			}
		}
	}

	commits := fetchTipCommits(ctx, repositoryURL, tips, auth)
	views := make([]domain.GitBranchView, 0, len(tips))
	for name, hash := range tips {
		views = append(views, toView(name, hash, commits[hash]))
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Name < views[j].Name })
	return views, nil
}

func fetchTipCommits(ctx context.Context, repositoryURL string, tips map[string]plumbing.Hash, auth transport.AuthMethod) map[plumbing.Hash]*commitMeta {
	commits := make(map[plumbing.Hash]*commitMeta)
	if len(tips) == 0 {
		return commits
	}

	if localPath, ok := localRepositoryPath(repositoryURL); ok {
		repository, err := git.PlainOpen(localPath)
		if err != nil {
			log.Printf("Could not read tip commits of %s, branches will carry the SHA only: %v", repositoryURL, err)
			return commits
		}
		return readCommits(repository, tips)
	}

	seen := make(map[plumbing.Hash]struct{})
	refSpecs := make([]config.RefSpec, 0, len(tips))
	for branch, hash := range tips {
		if _, exists := seen[hash]; exists {
			continue
		}
		seen[hash] = struct{}{}
		refSpecs = append(refSpecs, config.RefSpec("refs/heads/"+branch+":refs/tips/"+hash.String()))
	}

	fetchCtx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	store := memory.NewStorage()
	remote := git.NewRemote(store, &config.RemoteConfig{
		Name: "origin",
		URLs: []string{repositoryURL},
	})
	err := remote.FetchContext(fetchCtx, &git.FetchOptions{
		RemoteURL: repositoryURL,
		RefSpecs:  refSpecs,
		Depth:     1,
		Auth:      auth,
		Tags:      git.NoTags,
	})
	repository, repoErr := git.Open(store, nil)
	if repoErr != nil {
		log.Printf("Could not read tip commits of %s, branches will carry the SHA only: %v", repositoryURL, repoErr)
		return commits
	}
	if err != nil && err != git.NoErrAlreadyUpToDate {
		log.Printf("Could not read tip commits of %s, branches will carry the SHA only: %v", repositoryURL, err)
		return commits
	}
	return readCommits(repository, tips)
}

func localRepositoryPath(repositoryURL string) (string, bool) {
	if strings.HasPrefix(repositoryURL, "file://") {
		return strings.TrimPrefix(repositoryURL, "file://"), true
	}
	if info, err := os.Stat(repositoryURL); err == nil && info.IsDir() {
		return repositoryURL, true
	}
	return "", false
}

func readCommits(repository *git.Repository, tips map[string]plumbing.Hash) map[plumbing.Hash]*commitMeta {
	commits := make(map[plumbing.Hash]*commitMeta)
	seen := make(map[plumbing.Hash]struct{})
	for _, hash := range tips {
		if _, exists := seen[hash]; exists {
			continue
		}
		seen[hash] = struct{}{}
		commit, err := repository.CommitObject(hash)
		if err != nil {
			continue
		}
		commits[hash] = &commitMeta{
			Message:     abbreviate(firstLine(commit.Message), maxMessageLength),
			Author:      commit.Author.Name,
			CommittedAt: commit.Committer.When,
		}
	}
	return commits
}

type commitMeta struct {
	Message     string
	Author      string
	CommittedAt time.Time
}

func toView(name string, hash plumbing.Hash, commit *commitMeta) domain.GitBranchView {
	view := domain.GitBranchView{Name: name, CommitID: hash.String()}
	if commit == nil {
		return view
	}
	message := commit.Message
	author := commit.Author
	committedAt := commit.CommittedAt
	view.CommitMessage = &message
	if author != "" {
		view.CommitAuthor = &author
	}
	if !committedAt.IsZero() {
		view.CommittedAt = &committedAt
	}
	return view
}

func normalizeRepositoryURL(repositoryURL string) string {
	trimmed := strings.TrimSpace(repositoryURL)
	if strings.Contains(trimmed, "://") || isSSHURL(trimmed) {
		return trimmed
	}
	if info, err := os.Stat(trimmed); err == nil && info.IsDir() {
		absolute, absErr := filepath.Abs(trimmed)
		if absErr == nil {
			return "file://" + absolute
		}
	}
	return trimmed
}

func isSSHURL(repositoryURL string) bool {
	url := strings.TrimSpace(repositoryURL)
	return strings.HasPrefix(url, sshSchemePrefix) || (!strings.Contains(url, "://") && strings.Contains(url, "@") && strings.Contains(url, ":"))
}

func authMethod(repositoryURL string, overSSH bool, credential *domain.GitCredential) (transport.AuthMethod, error) {
	if overSSH {
		if credential == nil || strings.TrimSpace(credential.PrivateKey) == "" {
			return nil, apperr.New("The repository is cloned over SSH, but the environment has no git private key configured.")
		}
		return sshAuth(repositoryURL, credential)
	}
	if credential == nil || credential.IsEmpty() {
		return nil, nil
	}
	username := strings.TrimSpace(credential.Username)
	password := strings.TrimSpace(credential.Password)
	if username == "" && password == "" {
		return nil, nil
	}
	return &githttp.BasicAuth{Username: username, Password: password}, nil
}

func sshAuth(repositoryURL string, credential *domain.GitCredential) (transport.AuthMethod, error) {
	normalized := strings.ReplaceAll(credential.PrivateKey, "\r\n", "\n")
	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	keys, err := gitssh.NewPublicKeys(sshUser(repositoryURL), []byte(normalized), "")
	if err != nil {
		return nil, apperr.Wrap("Failed to parse the environment git private key: "+err.Error(), err)
	}
	keys.HostKeyCallback = ssh.InsecureIgnoreHostKey()
	return keys, nil
}

func sshUser(repositoryURL string) string {
	if ep, err := transport.NewEndpoint(repositoryURL); err == nil {
		if user := strings.TrimSpace(ep.User); user != "" {
			return user
		}
	}
	return defaultSSHUser
}

func describeFailure(repositoryURL string, err error) string {
	reason := strings.ToLower(err.Error())
	if strings.Contains(reason, "repository not found") || strings.Contains(reason, "not found") {
		return "Repository not found: " + repositoryURL
	}
	if strings.Contains(reason, "auth") || strings.Contains(reason, "credential") || strings.Contains(reason, "403") {
		return "Git authentication failed, check the git credential of the environment."
	}
	return fmt.Sprintf("Failed to read branches from %s: %s", repositoryURL, err.Error())
}

func firstLine(message string) string {
	message = strings.ReplaceAll(message, "\r\n", "\n")
	if index := strings.IndexByte(message, '\n'); index >= 0 {
		return strings.TrimSpace(message[:index])
	}
	return strings.TrimSpace(message)
}

func abbreviate(message string, max int) string {
	if utf8.RuneCountInString(message) <= max {
		return message
	}
	runes := []rune(message)
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}

func cloneBranches(branches []domain.GitBranchView) []domain.GitBranchView {
	out := make([]domain.GitBranchView, len(branches))
	copy(out, branches)
	return out
}
