package gitclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/format/packfile"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/capability"
	"github.com/go-git/go-git/v5/plumbing/protocol/packp/sideband"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/plumbing/transport"
	"github.com/go-git/go-git/v5/plumbing/transport/client"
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
	maxCacheEntries  = 500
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
	if !ok {
		return nil, false
	}
	if time.Now().After(entry.expires) {
		delete(g.cache, key)
		return nil, false
	}
	return cloneBranches(entry.branches), true
}

func (g *GoGitRepositoryGateway) store(key string, branches []domain.GitBranchView) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for k, v := range g.cache {
		if now.After(v.expires) {
			delete(g.cache, k)
		}
	}
	if _, exists := g.cache[key]; !exists && len(g.cache) >= maxCacheEntries {
		var oldestKey string
		var oldestExp time.Time
		for k, v := range g.cache {
			if oldestKey == "" || v.expires.Before(oldestExp) {
				oldestKey = k
				oldestExp = v.expires
			}
		}
		if oldestKey != "" {
			delete(g.cache, oldestKey)
		}
	}
	g.cache[key] = cachedBranches{expires: now.Add(cacheTTL), branches: cloneBranches(branches)}
}

func (g *GoGitRepositoryGateway) fetchRemoteBranches(ctx context.Context, env *domain.Environment, repositoryURL string) ([]domain.GitBranchView, error) {
	var credential *domain.GitCredential
	if env != nil {
		credential = env.GitCredential
	}
	repositoryURL = normalizeRepositoryURL(repositoryURL)
	overSSH := isSSHURL(repositoryURL)

	listCtx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	auth, err := authMethod(listCtx, repositoryURL, overSSH, credential)
	if err != nil {
		return nil, err
	}

	ep, err := transport.NewEndpoint(repositoryURL)
	if err != nil {
		return nil, g.failList(env, repositoryURL, err)
	}
	c, err := client.NewClient(ep)
	if err != nil {
		return nil, g.failList(env, repositoryURL, err)
	}
	session, err := openUploadPackSession(listCtx, c, ep, auth)
	if err != nil {
		return nil, g.failList(env, repositoryURL, err)
	}
	defer session.Close()

	ar, err := session.AdvertisedReferencesContext(listCtx)
	if err != nil {
		if errors.Is(err, transport.ErrEmptyRemoteRepository) {
			return []domain.GitBranchView{}, nil
		}
		return nil, g.failList(env, repositoryURL, err)
	}

	tips := make(map[string]plumbing.Hash)
	for name, hash := range ar.References {
		if strings.HasPrefix(name, branchRefPrefix) && !hash.IsZero() {
			branch := strings.TrimPrefix(name, branchRefPrefix)
			if _, exists := tips[branch]; !exists {
				tips[branch] = hash
			}
		}
	}

	commits := fetchTipCommits(ctx, repositoryURL, session, ar, tips)
	views := make([]domain.GitBranchView, 0, len(tips))
	for name, hash := range tips {
		views = append(views, toView(name, hash, commits[hash]))
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Name < views[j].Name })
	return views, nil
}

func openUploadPackSession(
	ctx context.Context,
	c transport.Transport,
	ep *transport.Endpoint,
	auth transport.AuthMethod,
) (transport.UploadPackSession, error) {
	type result struct {
		session transport.UploadPackSession
		err     error
	}
	ch := make(chan result, 1)
	go func() {
		s, err := c.NewUploadPackSession(ep, auth)
		ch <- result{session: s, err: err}
	}()
	select {
	case r := <-ch:
		return r.session, r.err
	case <-ctx.Done():
		go func() {
			if r := <-ch; r.session != nil {
				_ = r.session.Close()
			}
		}()
		return nil, ctx.Err()
	}
}

func (g *GoGitRepositoryGateway) failList(env *domain.Environment, repositoryURL string, err error) error {
	envName := ""
	if env != nil {
		envName = env.Name
	}
	slog.Warn("Failed to list remote git branches", "repository", repositoryURL, "env", envName, "error", err)
	return apperr.Wrap(describeFailure(repositoryURL, err), err)
}

func fetchTipCommits(
	ctx context.Context,
	repositoryURL string,
	session transport.UploadPackSession,
	ar *packp.AdvRefs,
	tips map[string]plumbing.Hash,
) map[plumbing.Hash]*commitMeta {
	commits := make(map[plumbing.Hash]*commitMeta)
	if len(tips) == 0 {
		return commits
	}

	if !ar.Capabilities.Supports(capability.Shallow) || !ar.Capabilities.Supports(capability.Filter) {
		slog.Debug("Git remote does not advertise shallow+filter capabilities, branches will carry SHA only", "repository", repositoryURL)
		return commits
	}

	wants := uniqueHashes(tips)
	req := packp.NewUploadPackRequestFromCapabilities(ar.Capabilities)
	req.Wants = wants
	req.Depth = packp.DepthCommits(1)
	_ = req.Capabilities.Set(capability.Shallow)
	req.Filter = packp.FilterBlobNone()
	_ = req.Capabilities.Set(capability.Filter)
	if ar.Capabilities.Supports(capability.NoProgress) {
		_ = req.Capabilities.Set(capability.NoProgress)
	}

	fetchCtx, cancel := context.WithTimeout(ctx, listTimeout)
	defer cancel()

	resp, err := session.UploadPack(fetchCtx, req)
	if err != nil {
		slog.Warn("Could not read tip commits, branches will carry SHA only", "repository", repositoryURL, "error", err)
		return commits
	}
	defer resp.Close()

	store := memory.NewStorage()
	if err := packfile.UpdateObjectStorage(store, demuxSideband(req.Capabilities, resp)); err != nil {
		slog.Warn("Could not read tip commits, branches will carry SHA only", "repository", repositoryURL, "error", err)
		return commits
	}
	return readCommits(store, tips)
}

func uniqueHashes(tips map[string]plumbing.Hash) []plumbing.Hash {
	seen := make(map[plumbing.Hash]struct{}, len(tips))
	wants := make([]plumbing.Hash, 0, len(tips))
	for _, hash := range tips {
		if _, exists := seen[hash]; exists {
			continue
		}
		seen[hash] = struct{}{}
		wants = append(wants, hash)
	}
	sort.Slice(wants, func(i, j int) bool { return wants[i].String() < wants[j].String() })
	return wants
}

func demuxSideband(caps *capability.List, reader io.Reader) io.Reader {
	switch {
	case caps.Supports(capability.Sideband):
		return sideband.NewDemuxer(sideband.Sideband, reader)
	case caps.Supports(capability.Sideband64k):
		return sideband.NewDemuxer(sideband.Sideband64k, reader)
	default:
		return reader
	}
}

func readCommits(s storer.EncodedObjectStorer, tips map[string]plumbing.Hash) map[plumbing.Hash]*commitMeta {
	commits := make(map[plumbing.Hash]*commitMeta)
	seen := make(map[plumbing.Hash]struct{})
	for _, hash := range tips {
		if _, exists := seen[hash]; exists {
			continue
		}
		seen[hash] = struct{}{}
		commit, err := object.GetCommit(s, hash)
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

func authMethod(ctx context.Context, repositoryURL string, overSSH bool, credential *domain.GitCredential) (transport.AuthMethod, error) {
	if overSSH {
		if credential == nil || strings.TrimSpace(credential.PrivateKey) == "" {
			return nil, apperr.New("The repository is cloned over SSH, but the environment has no git private key configured.")
		}
		return sshAuth(ctx, repositoryURL, credential)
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

type timedSSHAuth struct {
	*gitssh.PublicKeys
	timeout time.Duration
}

func (a *timedSSHAuth) ClientConfig() (*ssh.ClientConfig, error) {
	cfg, err := a.PublicKeys.ClientConfig()
	if err != nil {
		return nil, err
	}
	cfg.Timeout = a.timeout
	return cfg, nil
}

func sshAuth(ctx context.Context, repositoryURL string, credential *domain.GitCredential) (transport.AuthMethod, error) {
	normalized := strings.ReplaceAll(credential.PrivateKey, "\r\n", "\n")
	if !strings.HasSuffix(normalized, "\n") {
		normalized += "\n"
	}
	keys, err := gitssh.NewPublicKeys(sshUser(repositoryURL), []byte(normalized), "")
	if err != nil {
		return nil, apperr.Wrap("Failed to parse the environment git private key: "+err.Error(), err)
	}
	keys.HostKeyCallback = ssh.InsecureIgnoreHostKey()
	timeout := listTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining > 0 && remaining < timeout {
			timeout = remaining
		}
	}
	return &timedSSHAuth{PublicKeys: keys, timeout: timeout}, nil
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
	if errors.Is(err, transport.ErrAuthenticationRequired) || errors.Is(err, transport.ErrAuthorizationFailed) {
		return "Git authentication failed, check the git credential of the environment."
	}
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
