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
	"golang.org/x/sync/singleflight"
)

const (
	branchRefPrefix  = "refs/heads/"
	sshSchemePrefix  = "ssh://"
	listTimeout      = 15 * time.Second
	maxMessageLength = 200
	defaultSSHUser   = "git"
)

// GoGitRepositoryGateway lists remote refs and reads tip commit metadata with go-git.
// Results are never cached across calls so freshly pushed commits are visible immediately;
// identical concurrent in-flight calls are coalesced via singleflight.
type GoGitRepositoryGateway struct {
	flights singleflight.Group
}

// NewGoGitRepositoryGateway constructs a git repository gateway.
func NewGoGitRepositoryGateway() *GoGitRepositoryGateway {
	return &GoGitRepositoryGateway{}
}

// ListRemoteBranches returns every remote branch (refs/heads/*) with its tip commit SHA.
// When commitBranch is non-empty and exists on the remote, its tip commit metadata is also
// fetched in the same upload-pack session using --filter=tree:0 and depth=1.
func (g *GoGitRepositoryGateway) ListRemoteBranches(
	ctx context.Context,
	env *domain.Environment,
	repositoryURL string,
	commitBranch string,
) ([]domain.GitBranchView, error) {
	commitBranch = strings.TrimSpace(commitBranch)
	key := flightKey("list", env, repositoryURL, commitBranch)
	raw, err := g.doFlight(ctx, key, func(callCtx context.Context) (any, error) {
		return g.fetchRemoteBranches(callCtx, env, repositoryURL, commitBranch)
	})
	if err != nil {
		return nil, err
	}
	return cloneBranches(raw.([]domain.GitBranchView)), nil
}

// GetRemoteBranchCommit fetches the tip SHA and commit metadata for a single remote branch.
// It returns (nil, nil) when the branch does not exist on the remote.
func (g *GoGitRepositoryGateway) GetRemoteBranchCommit(
	ctx context.Context,
	env *domain.Environment,
	repositoryURL string,
	branch string,
) (*domain.GitBranchView, error) {
	branch = strings.TrimSpace(branch)
	if branch == "" {
		return nil, apperr.New("Branch is required")
	}
	key := flightKey("commit", env, repositoryURL, branch)
	raw, err := g.doFlight(ctx, key, func(callCtx context.Context) (any, error) {
		return g.fetchRemoteBranchCommit(callCtx, env, repositoryURL, branch)
	})
	if err != nil {
		return nil, err
	}
	view := raw.(*domain.GitBranchView)
	if view == nil {
		return nil, nil
	}
	copied := *view
	return &copied, nil
}

func (g *GoGitRepositoryGateway) doFlight(
	ctx context.Context,
	key string,
	fn func(context.Context) (any, error),
) (any, error) {
	ch := g.flights.DoChan(key, func() (any, error) {
		callCtx, cancel := context.WithTimeout(context.Background(), listTimeout)
		defer cancel()
		return fn(callCtx)
	})
	select {
	case res := <-ch:
		return res.Val, res.Err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func flightKey(kind string, env *domain.Environment, repositoryURL, branch string) string {
	envName := ""
	if env != nil {
		envName = env.Name
	}
	return kind + "|" + envName + "|" + normalizeRepositoryURL(repositoryURL) + "|" + branch
}

func (g *GoGitRepositoryGateway) openSession(
	ctx context.Context,
	env *domain.Environment,
	repositoryURL string,
) (string, transport.UploadPackSession, *packp.AdvRefs, error) {
	var credential *domain.GitCredential
	if env != nil {
		credential = env.GitCredential
	}
	normalizedURL := normalizeRepositoryURL(repositoryURL)
	overSSH := isSSHURL(normalizedURL)

	auth, err := authMethod(ctx, normalizedURL, overSSH, credential)
	if err != nil {
		return normalizedURL, nil, nil, err
	}

	ep, err := transport.NewEndpoint(normalizedURL)
	if err != nil {
		return normalizedURL, nil, nil, g.failList(env, normalizedURL, err)
	}
	c, err := client.NewClient(ep)
	if err != nil {
		return normalizedURL, nil, nil, g.failList(env, normalizedURL, err)
	}
	session, err := openUploadPackSession(ctx, c, ep, auth)
	if err != nil {
		return normalizedURL, nil, nil, g.failList(env, normalizedURL, err)
	}

	ar, err := session.AdvertisedReferencesContext(ctx)
	if err != nil {
		_ = session.Close()
		if errors.Is(err, transport.ErrEmptyRemoteRepository) {
			return normalizedURL, nil, nil, nil
		}
		return normalizedURL, nil, nil, g.failList(env, normalizedURL, err)
	}
	return normalizedURL, session, ar, nil
}

func (g *GoGitRepositoryGateway) fetchRemoteBranches(
	ctx context.Context,
	env *domain.Environment,
	repositoryURL string,
	commitBranch string,
) ([]domain.GitBranchView, error) {
	normalizedURL, session, ar, err := g.openSession(ctx, env, repositoryURL)
	if err != nil {
		return nil, err
	}
	if ar == nil {
		return []domain.GitBranchView{}, nil
	}
	defer session.Close()

	tips := make(map[string]plumbing.Hash)
	for name, hash := range ar.References {
		if strings.HasPrefix(name, branchRefPrefix) && !hash.IsZero() {
			branch := strings.TrimPrefix(name, branchRefPrefix)
			if _, exists := tips[branch]; !exists {
				tips[branch] = hash
			}
		}
	}

	var targetHash plumbing.Hash
	var targetMeta *commitMeta
	if commitBranch != "" {
		if hash, ok := tips[commitBranch]; ok {
			targetHash = hash
			targetMeta = fetchSingleTipCommit(ctx, normalizedURL, session, ar, hash)
		}
	}

	views := make([]domain.GitBranchView, 0, len(tips))
	for name, hash := range tips {
		var meta *commitMeta
		if targetMeta != nil && hash == targetHash {
			meta = targetMeta
		}
		views = append(views, toView(name, hash, meta))
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Name < views[j].Name })
	return views, nil
}

func (g *GoGitRepositoryGateway) fetchRemoteBranchCommit(
	ctx context.Context,
	env *domain.Environment,
	repositoryURL string,
	branch string,
) (*domain.GitBranchView, error) {
	normalizedURL, session, ar, err := g.openSession(ctx, env, repositoryURL)
	if err != nil {
		return nil, err
	}
	if ar == nil {
		return nil, nil
	}
	defer session.Close()

	hash, ok := ar.References[branchRefPrefix+branch]
	if !ok || hash.IsZero() {
		return nil, nil
	}
	meta := fetchSingleTipCommit(ctx, normalizedURL, session, ar, hash)
	view := toView(branch, hash, meta)
	return &view, nil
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

func fetchSingleTipCommit(
	ctx context.Context,
	repositoryURL string,
	session transport.UploadPackSession,
	ar *packp.AdvRefs,
	hash plumbing.Hash,
) *commitMeta {
	if hash.IsZero() {
		return nil
	}

	if !ar.Capabilities.Supports(capability.Shallow) || !ar.Capabilities.Supports(capability.Filter) {
		slog.Debug("Git remote does not advertise shallow+filter capabilities, branch will carry SHA only", "repository", repositoryURL)
		return nil
	}

	req := packp.NewUploadPackRequestFromCapabilities(ar.Capabilities)
	req.Wants = []plumbing.Hash{hash}
	req.Depth = packp.DepthCommits(1)
	_ = req.Capabilities.Set(capability.Shallow)
	req.Filter = packp.FilterTreeDepth(0)
	_ = req.Capabilities.Set(capability.Filter)
	if ar.Capabilities.Supports(capability.NoProgress) {
		_ = req.Capabilities.Set(capability.NoProgress)
	}

	resp, err := session.UploadPack(ctx, req)
	if err != nil {
		slog.Warn("Could not read tip commit, branch will carry SHA only", "repository", repositoryURL, "commit", hash.String(), "error", err)
		return nil
	}
	defer resp.Close()

	store := memory.NewStorage()
	if err := packfile.UpdateObjectStorage(store, demuxSideband(req.Capabilities, resp)); err != nil {
		slog.Warn("Could not read tip commit, branch will carry SHA only", "repository", repositoryURL, "commit", hash.String(), "error", err)
		return nil
	}
	return readCommit(store, hash)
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

func readCommit(s storer.EncodedObjectStorer, hash plumbing.Hash) *commitMeta {
	commit, err := object.GetCommit(s, hash)
	if err != nil {
		return nil
	}
	return &commitMeta{
		Message:     abbreviate(firstLine(commit.Message), maxMessageLength),
		Author:      commit.Author.Name,
		CommittedAt: commit.Committer.When,
	}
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
