package cronexpr

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCronSchedule(t *testing.T) {
	assert.True(t, IsValid("0 3 * * *"))
	assert.True(t, IsValid("@daily"))
	assert.False(t, IsValid(""))
	assert.False(t, IsValid("not a cron"))

	base := time.Date(2026, 9, 2, 10, 30, 0, 0, time.UTC)
	runs, err := NextRuns("0 3 * * *", base, 3)
	require.NoError(t, err)
	require.Len(t, runs, 3)
	assert.Equal(t, time.Date(2026, 9, 3, 3, 0, 0, 0, time.UTC), runs[0])
	assert.Equal(t, time.Date(2026, 9, 4, 3, 0, 0, 0, time.UTC), runs[1])

	matched, err := MatchesMinute("0 3 * * *", time.Date(2026, 9, 3, 3, 0, 42, 0, time.UTC))
	require.NoError(t, err)
	assert.True(t, matched)

	matched, err = MatchesMinute("0 3 * * *", time.Date(2026, 9, 3, 3, 1, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.False(t, matched)
}
