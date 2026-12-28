package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
)

// OOPS_TEST_MYSQL_DSN must point to a test database. The test migrates it
// and cleans up its own randomly named rows, leaving the schema in place.
func TestMySQL(t *testing.T) {
	dsn := os.Getenv("OOPS_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set OOPS_TEST_MYSQL_DSN to run MySQL integration tests")
	}
	cfg := config.Defaults()
	cfg.Database.DSN = dsn
	ctx := t.Context()
	require.NoError(t, Migrate(ctx, cfg))
	require.NoError(t, Migrate(ctx, cfg))
	db, err := Open(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	t.Run("identity", func(t *testing.T) { testIdentity(t, db) })
	t.Run("encrypted columns", func(t *testing.T) { testSecrets(t, db) })
	t.Run("aggregate", func(t *testing.T) { testAggregate(t, db) })
	t.Run("locked updates", func(t *testing.T) { testLocked(t, db) })
	t.Run("pipeline", func(t *testing.T) { testPipeline(t, db) })
	t.Run("named locks", func(t *testing.T) {
		a, err := NewMysqlNamedLockRegistry(cfg)
		require.NoError(t, err)
		defer a.Close()
		b, err := NewMysqlNamedLockRegistry(cfg)
		require.NoError(t, err)
		defer b.Close()
		name := "oops:test:" + crypto.NewNanoID()
		a.Release(ctx, name)
		require.True(t, a.TryAcquire(ctx, name))
		require.True(t, a.TryAcquire(ctx, name))
		require.False(t, b.TryAcquire(ctx, name))
		a.Release(ctx, name)
		require.True(t, b.TryAcquire(ctx, name))
		require.False(t, a.TryAcquire(ctx, name))
		require.NoError(t, b.Close())
		require.Eventually(t, func() bool { return a.TryAcquire(ctx, name) }, 2*time.Second, 10*time.Millisecond)
		require.Equal(t, []string{name}, a.HeldLocks())
		a.validate()
		require.True(t, a.IsHeld(name))

		// Simulate losing the underlying session without calling Release.
		a.mu.Lock()
		err = a.conn.Close()
		a.mu.Unlock()
		require.NoError(t, err)
		a.validate()
		require.Empty(t, a.HeldLocks())
		require.Eventually(t, func() bool { return a.TryAcquire(ctx, name) }, 2*time.Second, 10*time.Millisecond)
	})
}

func cleanupSQL(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := db.Exec(query, args...); err != nil {
			t.Error(err)
		}
	})
}

func testIdentity(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	key := crypto.NewNanoID()
	users := NewUserRepository(db)
	email := key + "@example.org"
	user, err := users.Save(ctx, &domain.User{Username: key, Email: email, Enabled: true, Role: domain.UserRoleAdmin, AccessToken: &key})
	require.NoError(t, err)
	cleanupSQL(t, db, "DELETE FROM `user` WHERE id=?", user.ID)
	require.Regexp(t, "^[a-z0-9]{24}$", user.ID)
	require.False(t, user.CreatedTime.IsZero())
	_, err = users.Save(ctx, user)
	require.NoError(t, err)
	for _, f := range []struct {
		find  func(context.Context, string) (*domain.User, error)
		query string
	}{
		{users.FindByID, user.ID}, {users.FindByUsername, key}, {users.FindByEmail, email}, {users.FindByUsernameOrEmail, email}, {users.FindByAccessToken, key},
	} {
		got, err := f.find(ctx, f.query)
		require.NoError(t, err)
		require.Equal(t, user.ID, got.ID)
		require.True(t, got.Enabled)
	}
	all, err := users.FindAllByIDs(ctx, []string{user.ID, key})
	require.NoError(t, err)
	require.Len(t, all, 1)
	page, err := users.FindPage(ctx, strings.ToUpper(key), 0, 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, user.ID, page.Data[0].ID)
	has, err := users.ExistsByRole(ctx, user.Role)
	require.NoError(t, err)
	require.True(t, has)
	before, err := users.CountEnabledByRole(ctx, user.Role)
	require.NoError(t, err)
	user.Enabled = false
	_, err = users.Save(ctx, user)
	require.NoError(t, err)
	after, err := users.CountEnabledByRole(ctx, user.Role)
	require.NoError(t, err)
	require.Equal(t, before-1, after)

	accounts := NewExternalAccountRepository(db)
	a, err := accounts.Save(ctx, &domain.ExternalAccount{Email: email, Provider: domain.ProviderFeishu, ProviderUserID: key, UserID: user.ID})
	require.NoError(t, err)
	cleanupSQL(t, db, "DELETE FROM external_account WHERE id=?", a.ID)
	got, err := accounts.FindByProviderAndProviderUserID(ctx, a.Provider, key)
	require.NoError(t, err)
	require.Equal(t, a.ID, got.ID)
	got, err = accounts.FindByProviderAndUserID(ctx, a.Provider, user.ID)
	require.NoError(t, err)
	require.Equal(t, a.ID, got.ID)
	require.NoError(t, users.DeleteByID(ctx, user.ID))
	missing, err := users.FindByID(ctx, user.ID)
	require.NoError(t, err)
	require.Nil(t, missing)

	namespaces := NewNamespaceRepository(db)
	ns, err := namespaces.Save(ctx, &domain.Namespace{Name: key})
	require.NoError(t, err)
	cleanupSQL(t, db, "DELETE FROM namespace WHERE id=?", ns.ID)
	n, err := namespaces.FindByName(ctx, key)
	require.NoError(t, err)
	require.Equal(t, ns.ID, n.ID)
}

func testSecrets(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	key := crypto.NewNanoID()
	cipher, err := crypto.NewCipher(key)
	require.NoError(t, err)
	envs := NewEnvironmentRepository(db, cipher)
	env, err := envs.Save(ctx, &domain.Environment{Name: key,
		KubernetesApiServer: &domain.KubernetesApiServer{URL: "https://api", Token: "token"},
		ImageRepository:     &domain.ImageRepository{URL: "repo", Username: "who", Password: "password"},
		GitCredential:       &domain.GitCredential{PrivateKey: "private"}})
	require.NoError(t, err)
	cleanupSQL(t, db, "DELETE FROM environment WHERE id=?", env.ID)
	var token, password, git string
	require.NoError(t, db.QueryRow("SELECT api_server_token,image_repository_password,git_credential FROM environment WHERE id=?", env.ID).Scan(&token, &password, &git))
	require.NotEqual(t, "token", token)
	require.NotEqual(t, "password", password)
	require.NotContains(t, git, "private")
	got, err := envs.FindByName(ctx, key)
	require.NoError(t, err)
	require.Equal(t, env, got)
	env.GitCredential = nil
	env.ImageRepository = nil
	_, err = envs.Save(ctx, env)
	require.NoError(t, err)
	got, err = envs.FindByID(ctx, env.ID)
	require.NoError(t, err)
	require.Equal(t, env, got)
	require.NoError(t, envs.DeleteByID(ctx, env.ID))

	domains := NewDomainRepository(db, cipher)
	expiry := time.Now().Truncate(time.Microsecond)
	d, err := domains.Save(ctx, &domain.Domain{Host: key + ".example.org", HTTPS: true, CertMode: new(domain.DomainCertModeUploaded), CertPEM: new("cert"), KeyPEM: new("key"), CertNotAfter: &expiry})
	require.NoError(t, err)
	cleanupSQL(t, db, "DELETE FROM domain WHERE id=?", d.ID)
	var cert, pem string
	require.NoError(t, db.QueryRow("SELECT cert_pem,key_pem FROM domain WHERE id=?", d.ID).Scan(&cert, &pem))
	require.NotEqual(t, "cert", cert)
	require.NotEqual(t, "key", pem)
	loaded, err := domains.FindByID(ctx, d.ID)
	require.NoError(t, err)
	require.Equal(t, d.CertPEM, loaded.CertPEM)
	require.Equal(t, d.KeyPEM, loaded.KeyPEM)
	require.True(t, expiry.Equal(*loaded.CertNotAfter))
	require.True(t, loaded.HTTPS)
	exists, err := domains.ExistsByHost(ctx, d.Host)
	require.NoError(t, err)
	require.True(t, exists)
	require.NoError(t, domains.DeleteByID(ctx, d.ID))
	exists, err = domains.ExistsByID(ctx, d.ID)
	require.NoError(t, err)
	require.False(t, exists)
}

func cleanupApp(t *testing.T, db *sql.DB, ns, name string) {
	t.Helper()
	t.Cleanup(func() {
		if err := NewApplicationRepository(db).DeleteAggregate(context.Background(), ns, name); err != nil {
			t.Error(err)
		}
	})
}

func testAggregate(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	ns, name, env := crypto.NewNanoID(), crypto.NewNanoID(), crypto.NewNanoID()
	apps := NewApplicationRepository(db)
	owner, other := crypto.NewNanoID(), crypto.NewNanoID()
	app := &domain.Application{Namespace: ns, Name: name, Owner: other, Description: "search" + ns,
		BuildConfig: &domain.ApplicationBuildConfig{
			SourceType: domain.SourceTypeGit, SourceConfig: domain.NewGitSourceConfig("git-url"),
			DockerFileConfig:   &domain.DockerFileConfig{Type: domain.DockerFileTypeBuiltin, Path: "Dockerfile"},
			EnvironmentConfigs: []domain.BuildEnvironmentConfig{{Environment: env, BuildVariables: []domain.BuildVariable{{Name: "X", Value: "x"}}}},
		},
		RuntimeSpec: &domain.ApplicationRuntimeSpec{EnvironmentConfigs: []domain.RuntimeEnvironmentConfig{{Environment: env, CPULimit: "1"}}},
		ServiceConfig: &domain.ApplicationServiceConfig{Port: new(8080), InternalPorts: []int{9090},
			EnvironmentConfigs: []domain.ServiceEnvironmentConfig{{Environment: env, Host: name + ".example.org"}}},
		ExpertConfig: &domain.ApplicationExpertConfig{EnvironmentConfigs: []domain.ExpertEnvironmentConfig{{Environment: env, NodeNames: []string{"node-a"}}}},
	}
	app.BindEnvironments([]string{env})
	app.SetCollaboratorUserIDs([]string{owner})
	saved, err := apps.SaveAggregate(ctx, app)
	require.NoError(t, err)
	cleanupApp(t, db, ns, name)
	require.Equal(t, "git-url", saved.BuildConfig.Repository())
	require.Equal(t, "x", saved.BuildConfig.BuildVariablesOf(env)[0].Value)
	require.Equal(t, 9090, saved.ServiceConfig.InternalPorts[0])
	require.Equal(t, "node-a", saved.ExpertConfig.EnvironmentConfigs[0].NodeNames[0])
	require.Equal(t, []string{owner}, saved.CollaboratorUserIDs())
	require.Equal(t, []string{env}, saved.EnvironmentNames())
	bound, err := apps.FindByEnvironmentWithRuntimeSpec(ctx, env)
	require.NoError(t, err)
	require.Len(t, bound, 1)
	require.Equal(t, saved.RuntimeSpec, bound[0].RuntimeSpec)
	require.Nil(t, bound[0].BuildConfig)
	builds, err := apps.FindBuildConfigs(ctx, []string{ns}, []string{name})
	require.NoError(t, err)
	require.Equal(t, []*domain.ApplicationBuildConfig{saved.BuildConfig}, builds)
	matches, err := apps.FindServiceConfigsByHostLikeExcludingSelf(ctx, name, ns, name)
	require.NoError(t, err)
	require.Empty(t, matches)
	matches, err = apps.FindServiceConfigsByHostLikeExcludingSelf(ctx, name, ns, "other")
	require.NoError(t, err)
	require.Len(t, matches, 1)
	names, err := apps.FindByNameContainingIgnoreCase(ctx, strings.ToUpper(name))
	require.NoError(t, err)
	require.Len(t, names, 1)
	others, err := apps.FindByNamespacesAndNames(ctx, []string{ns}, []string{name})
	require.NoError(t, err)
	require.Len(t, others, 1)
	duplicate := *saved
	duplicate.Description = "should roll back"
	duplicate.Environments = []domain.ApplicationEnvironment{}
	duplicate.Collaborators = []domain.ApplicationCollaborator{{UserID: owner}, {UserID: owner}}
	_, err = apps.SaveAggregate(ctx, &duplicate)
	require.Error(t, err)
	loaded, err := apps.FindAggregate(ctx, ns, name)
	require.NoError(t, err)
	require.Equal(t, saved, loaded)
	basic, err := apps.SaveBasic(ctx, saved)
	require.NoError(t, err)
	unchanged, err := apps.SaveAggregate(ctx, basic)
	require.NoError(t, err)
	require.Equal(t, saved, unchanged)
	replaced, err := apps.SaveAggregate(ctx, saved)
	require.NoError(t, err)
	require.NotEqual(t, saved.Collaborators[0].ID, replaced.Collaborators[0].ID)
	require.Equal(t, saved.Environments[0].ID, replaced.Environments[0].ID)
	basic.Collaborators = []domain.ApplicationCollaborator{}
	cleared, err := apps.SaveAggregate(ctx, basic)
	require.NoError(t, err)
	require.Empty(t, cleared.Collaborators)
	require.Len(t, cleared.Environments, 1)
	_, err = apps.SaveAggregate(ctx, saved)
	require.NoError(t, err)

	owned, err := apps.SaveBasic(ctx, &domain.Application{Namespace: ns, Name: crypto.NewNanoID(), Description: app.Description, Owner: owner})
	require.NoError(t, err)
	cleanupApp(t, db, ns, owned.Name)
	page, err := apps.FindPageByNamespaceAndKeywordOrderedByOwner(ctx, "", strings.ToUpper(app.Description), owner, "", 1, 1)
	require.NoError(t, err)
	require.Equal(t, 2, page.TotalPages)
	require.Equal(t, owned.ID, page.Data[0].ID)
	pipeline, err := NewPipelineRepository(db).Save(ctx, domain.NewPipeline(ns, name, env, domain.SourceTypeGit, "", "", owner))
	require.NoError(t, err)
	cleanupSQL(t, db, "DELETE FROM pipeline WHERE id=?", pipeline.ID)
	page, err = apps.FindPageByNamespaceAndKeywordOrderedByOwner(ctx, "all", app.Description, owner, "", 1, 2)
	require.NoError(t, err)
	require.Equal(t, saved.ID, page.Data[0].ID)
	page, err = apps.FindPageByNamespaceAndKeywordOrderedByOwner(ctx, ns, "", owner, owner, 1, 2)
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Equal(t, owned.ID, page.Data[0].ID)

	alerts := NewAlertStateRepository(db)
	state := &domain.ApplicationAlertState{Namespace: ns, ApplicationName: name, Environment: env, Metric: domain.ResourceMetricCPU, Firing: true, FiringSince: new(time.Now().Truncate(time.Microsecond))}
	require.NoError(t, alerts.SaveAll(ctx, []*domain.ApplicationAlertState{state}))
	findAlert := func() *domain.ApplicationAlertState {
		states, err := alerts.FindAll(ctx)
		require.NoError(t, err)
		for _, s := range states {
			if s.ApplicationName == name {
				return s
			}
		}
		return nil
	}
	first := findAlert()
	require.NotNil(t, first)
	require.True(t, first.Firing)
	require.True(t, state.FiringSince.Equal(*first.FiringSince))
	state.Firing = false
	require.NoError(t, alerts.SaveAll(ctx, []*domain.ApplicationAlertState{state}))
	second := findAlert()
	require.False(t, second.Firing)
	require.Equal(t, first.ID, second.ID)
	// The invalid final item must also roll back the preceding batch.
	state.Firing = true
	batch := make([]*domain.ApplicationAlertState, 501)
	for i := range 500 {
		batch[i] = state
	}
	require.Error(t, alerts.SaveAll(ctx, batch))
	require.False(t, findAlert().Firing)
	to := crypto.NewNanoID()
	require.NoError(t, apps.MigrateNamespace(ctx, ns, to, name))
	cleanupApp(t, db, to, name)
	require.Equal(t, to, findAlert().Namespace)
	moved, err := apps.FindAggregate(ctx, to, name)
	require.NoError(t, err)
	require.Equal(t, saved.ID, moved.ID)
	for _, table := range childTables {
		found, err := exists(ctx, db, table+byApp, to, name)
		require.NoError(t, err)
		require.True(t, found, table)
	}
	require.NoError(t, apps.DeleteAggregate(ctx, to, name))
	for _, table := range childTables {
		found, err := exists(ctx, db, table+byApp, to, name)
		require.NoError(t, err)
		require.False(t, found, table)
	}
	missing, err := apps.FindAggregate(ctx, to, name)
	require.NoError(t, err)
	require.Nil(t, missing)
}

func testLocked(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	ns, name := crypto.NewNanoID(), crypto.NewNanoID()
	r := NewApplicationRepository(db)
	missing, err := r.UpdateExpertConfigLocked(ctx, ns, name, nil)
	require.NoError(t, err)
	require.False(t, missing.ApplicationFound)
	_, err = r.SaveBasic(ctx, &domain.Application{Namespace: ns, Name: name})
	require.NoError(t, err)
	cleanupApp(t, db, ns, name)
	created, err := r.UpdateExpertConfigLocked(ctx, ns, name, func(c *domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error) {
		require.Nil(t, c)
		return &domain.ApplicationExpertConfig{}, nil
	})
	require.NoError(t, err)
	require.True(t, created.Updated)
	require.Equal(t, ns, created.ExpertConfig.Namespace)
	noop, err := r.UpdateExpertConfigLocked(ctx, ns, name, func(c *domain.ApplicationExpertConfig) (*domain.ApplicationExpertConfig, error) { return nil, nil })
	require.NoError(t, err)
	require.False(t, noop.Updated)
	require.Equal(t, created.ExpertConfig.ID, noop.ExpertConfig.ID)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			_, err := r.UpdateRuntimeSpecLocked(ctx, ns, name, func(c *domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error) {
				n := 1
				if c != nil {
					n += *c.EnvironmentConfigs[0].Replicas
				}
				return &domain.ApplicationRuntimeSpec{EnvironmentConfigs: []domain.RuntimeEnvironmentConfig{{Environment: "test", Replicas: &n}}}, nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	failure := errors.New("updater failed")
	_, err = r.UpdateRuntimeSpecLocked(ctx, ns, name, func(c *domain.ApplicationRuntimeSpec) (*domain.ApplicationRuntimeSpec, error) {
		c.EnvironmentConfigs = nil
		return c, failure
	})
	require.ErrorIs(t, err, failure)
	app, err := r.FindAggregate(ctx, ns, name)
	require.NoError(t, err)
	require.Equal(t, 4, *app.RuntimeSpec.EnvironmentConfigs[0].Replicas)
}

func testPipeline(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	ns, name, env, operator := crypto.NewNanoID(), crypto.NewNanoID(), crypto.NewNanoID(), crypto.NewNanoID()
	repo := NewPipelineRepository(db)
	p := domain.NewPipeline(ns, name, env, domain.SourceTypeGit, domain.DeployModeImmediate, domain.RolloutStrategyCanary, operator)
	p.PublishConfig = &domain.PublishConfig{Type: domain.SourceTypeGit, Repository: "git", Branch: "main"}
	p.BuildConfig = &domain.PipelineBuildConfig{BuildVariables: []domain.BuildVariable{{Name: "X", Value: "1"}}}
	p, err := repo.Save(ctx, p)
	require.NoError(t, err)
	cleanupSQL(t, db, "DELETE FROM pipeline WHERE id=?", p.ID)
	require.Len(t, p.ID, 24)
	load := func() *domain.Pipeline {
		got, err := repo.FindByNamespaceAndApplicationNameAndID(ctx, ns, name, p.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		return got
	}
	require.Equal(t, p.PublishConfig, load().PublishConfig)
	require.Equal(t, p.BuildConfig, load().BuildConfig)
	page, err := repo.FindPage(ctx, "ALL", name, env, operator, 1, 10)
	require.NoError(t, err)
	require.Equal(t, p.ID, page.Data[0].ID)
	page, err = repo.FindPage(ctx, ns, "all", " ", "", 2, 1)
	require.NoError(t, err)
	require.Equal(t, int64(1), page.Total)
	require.Empty(t, page.Data)
	latest, err := repo.FindLatestByStatus(ctx, ns, name, p.Status)
	require.NoError(t, err)
	require.Equal(t, p.ID, latest.ID)
	statuses := []domain.PipelineStatus{p.Status, domain.PipelineStatusRunning}
	found, err := repo.ExistsByAppAndStatusIn(ctx, ns, name, statuses)
	require.NoError(t, err)
	require.True(t, found)
	found, err = repo.ExistsByEnvironmentAndStatusIn(ctx, env, statuses)
	require.NoError(t, err)
	require.True(t, found)
	list, err := repo.FindByNamespaceAndStatusIn(ctx, ns, statuses)
	require.NoError(t, err)
	require.Len(t, list, 1)
	check := func(want int64) func(int64, error) {
		return func(n int64, err error) { t.Helper(); require.NoError(t, err); require.Equal(t, want, n) }
	}
	const running = domain.PipelineStatusRunning
	const deploying = domain.PipelineStatusDeploying
	const rolling = domain.PipelineStatusRollingOut
	const paused = domain.PipelineStatusPaused
	check(1)(repo.UpdateStatusIfMatch(ctx, p.ID, p.Status, running, nil))
	check(0)(repo.UpdateStatusIfMatch(ctx, p.ID, p.Status, deploying, nil))
	check(1)(repo.UpdateStatusIfMatchAndRolloutState(ctx, p.ID, running, nil, deploying, nil))
	state := &domain.RolloutState{TotalReplicas: 5, TargetReplicas: 1, PreviousRevision: "Rev", PreviousArtifact: "image:v1"}
	check(1)(repo.UpdateStatusAndRolloutIfMatch(ctx, p.ID, deploying, rolling, state, new("rolling"), nil))
	require.Equal(t, state, load().RolloutState)
	require.Equal(t, "rolling", load().Message)
	stale := *state
	stale.PreviousRevision = "rev"
	check(0)(repo.UpdateStatusIfMatchAndRolloutState(ctx, p.ID, rolling, &stale, paused, nil))
	check(0)(repo.UpdateStatusIfMatchAndRolloutState(ctx, p.ID, rolling, nil, paused, nil))
	check(1)(repo.UpdateStatusIfMatchAndRolloutState(ctx, p.ID, rolling, state, paused, nil))
	require.Nil(t, load().FinishedTime)
	check(1)(repo.UpdateStatusAndRolloutIfMatch(ctx, p.ID, paused, deploying, nil, nil, nil))
	require.Nil(t, load().RolloutState)
	require.Empty(t, load().Message)
	finished := time.Now().Truncate(time.Microsecond)
	check(1)(repo.UpdateStatusAndMessageIfMatch(ctx, p.ID, deploying, domain.PipelineStatusError, "boom", &finished))
	require.True(t, finished.Equal(*load().FinishedTime))
	require.Equal(t, "boom", load().Message)
	check(0)(repo.UpdateStatusAndMessageIfMatch(ctx, p.ID, deploying, domain.PipelineStatusError, "lost", nil))
	require.Equal(t, "boom", load().Message)
	check(1)(repo.MigrateNamespace(ctx, ns, "new-"+ns, name))
	ns = "new-" + ns
	require.True(t, finished.Equal(*load().FinishedTime))
}
