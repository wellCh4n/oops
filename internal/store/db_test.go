package store

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
)

func TestInvalidDatabaseConfig(t *testing.T) {
	cfg := config.Defaults()
	_, err := Open(t.Context(), cfg)
	require.Error(t, err)
	require.Error(t, Migrate(t.Context(), cfg))
	_, err = NewMysqlNamedLockRegistry(cfg)
	require.Error(t, err)
}

// A missing scope must never turn an IN query into an unfiltered scan.
func TestEmptyFiltersDoNotQuery(t *testing.T) {
	ctx := t.Context()
	apps := NewApplicationRepository(nil)
	for _, tt := range []struct{ namespaces, names []string }{
		{nil, []string{"app"}}, {[]string{"ns"}, nil},
	} {
		a, err := apps.FindByNamespacesAndNames(ctx, tt.namespaces, tt.names)
		require.NoError(t, err)
		require.Equal(t, []*domain.Application{}, a)
		b, err := apps.FindBuildConfigs(ctx, tt.namespaces, tt.names)
		require.NoError(t, err)
		require.Equal(t, []*domain.ApplicationBuildConfig{}, b)
	}
	users, err := NewUserRepository(nil).FindAllByIDs(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, users)
	p := NewPipelineRepository(nil)
	found, err := p.ExistsByAppAndStatusIn(ctx, "ns", "app", nil)
	require.NoError(t, err)
	require.False(t, found)
	found, err = p.ExistsByEnvironmentAndStatusIn(ctx, "env", nil)
	require.NoError(t, err)
	require.False(t, found)
	list, err := p.FindByStatusIn(ctx, nil)
	require.NoError(t, err)
	require.Empty(t, list)
	list, err = p.FindByNamespaceAndStatusIn(ctx, "ns", nil)
	require.NoError(t, err)
	require.Empty(t, list)
	require.NoError(t, NewAlertStateRepository(nil).SaveAll(ctx, nil))
	_, err = p.FindPage(ctx, "all", "", "", "", 1, 0)
	require.Error(t, err)
}
