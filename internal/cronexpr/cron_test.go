package cronexpr

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCronSchedule(t *testing.T) {
	assert.True(t, IsValid("0 3 * * *"))
	assert.True(t, IsValid("0 0 3 * * *"))
	assert.True(t, IsValid("@daily"))
	assert.True(t, IsValid("0 3 * * 7"))
	assert.True(t, IsValid("0 3 L * *"))
	assert.True(t, IsValid("0 3 L-2 * *"))
	assert.True(t, IsValid("0 3 LW * *"))
	assert.True(t, IsValid("0 3 15W * *"))
	assert.True(t, IsValid("0 3 * * 5L"))
	assert.True(t, IsValid("0 3 * * MON#2"))
	assert.True(t, IsValid("0 3 ? * MON-FRI"))
	assert.False(t, IsValid(""))
	assert.False(t, IsValid("not a cron"))
	assert.False(t, IsValid("99 * * *"))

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

func TestSpringDomAndDowSemantics(t *testing.T) {
	// 2026-06-01 is a Monday. 2026-05-01 is Friday, 2026-05-04 is Monday.
	// Spring AND-s day-of-month and day-of-week: "0 3 1 * 1" must fire ONLY on Monday the 1st.
	base := time.Date(2026, 4, 30, 0, 0, 0, 0, time.UTC)
	runs, err := NextRuns("0 3 1 * 1", base, 2)
	require.NoError(t, err)
	require.Len(t, runs, 2)
	assert.Equal(t, time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC), runs[0])
	assert.Equal(t, time.Monday, runs[0].Weekday())
	assert.Equal(t, 1, runs[0].Day())
	assert.Equal(t, time.Monday, runs[1].Weekday())
	assert.Equal(t, 1, runs[1].Day())
}

func TestSpringSundaySevenAndSpecialModifiers(t *testing.T) {
	// 2026-09-06 is Sunday.
	runs, err := NextRuns("0 3 * * 7", time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), 1)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	assert.Equal(t, time.Date(2026, 9, 6, 3, 0, 0, 0, time.UTC), runs[0])

	// L = last day of Feb 2026 (28th) and Mar 2026 (31st).
	runs, err = NextRuns("0 3 L * *", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), 2)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 2, 28, 3, 0, 0, 0, time.UTC), runs[0])
	assert.Equal(t, time.Date(2026, 3, 31, 3, 0, 0, 0, time.UTC), runs[1])

	// LW = last weekday of Feb 2026 (Feb 28 is Saturday -> Feb 27 Friday).
	runs, err = NextRuns("0 3 LW * *", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), 1)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 2, 27, 3, 0, 0, 0, time.UTC), runs[0])

	// 1W in Feb 2026 (Feb 1 is Sunday -> Feb 2 Monday).
	runs, err = NextRuns("0 3 1W * *", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), 1)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 2, 2, 3, 0, 0, 0, time.UTC), runs[0])

	// 5L = last Friday of Feb 2026 (Feb 27).
	runs, err = NextRuns("0 3 * * 5L", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), 1)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 2, 27, 3, 0, 0, 0, time.UTC), runs[0])

	// MON#2 = 2nd Monday of Feb 2026 (Feb 2 is 1st Mon, Feb 9 is 2nd Mon).
	runs, err = NextRuns("0 3 * * MON#2", time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), 1)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 2, 9, 3, 0, 0, 0, time.UTC), runs[0])
}
