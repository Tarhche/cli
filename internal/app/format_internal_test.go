package app

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload"
)

func TestSizeText(t *testing.T) {
	t.Parallel()

	for size, want := range map[float64]string{
		0: "0 B", 1023: "1023 B", 1024: "1 KiB", 1536: "1.5 KiB", 150 * 1024: "150 KiB", 4 << 30: "4 GiB",
		-1: "", math.NaN(): "", math.Inf(1): "", 1 << 60: "1024 PiB",
	} {
		assert.Equal(t, want, sizeText(size), "%v", size)
	}
}

func TestAgoText(t *testing.T) {
	t.Parallel()

	now := time.Date(2027, time.January, 2, 12, 0, 0, 0, time.UTC)

	for between, want := range map[time.Duration]string{
		0: "now", -200 * time.Millisecond: "now", -time.Second: "1 second ago", -90 * time.Second: "2 minutes ago", -3 * time.Hour: "3 hours ago",
		-24 * time.Hour: "yesterday", 24 * time.Hour: "tomorrow", -48 * time.Hour: "2 days ago", -8 * 24 * time.Hour: "1 week ago",
		-60 * 24 * time.Hour: "2 months ago", -800 * 24 * time.Hour: "2 years ago", 5 * time.Minute: "in 5 minutes",
	} {
		assert.Equal(t, want, agoText(now.Add(between), now), "%s", between)
	}

	assert.Empty(t, agoText(time.Time{}, now), "a moment nobody said")
}

func TestMomentText(t *testing.T) {
	t.Parallel()

	at := time.Date(2027, time.January, 2, 12, 4, 5, 0, time.Local)

	assert.Equal(t, "2 Jan 2027, 12:04:05", momentText(at))
	assert.Empty(t, momentText(time.Time{}))
	assert.Empty(t, whenText(time.Time{}))
	assert.Contains(t, whenText(time.Now().Add(-time.Hour)), "(1 hour ago)")
}

func TestToneOf(t *testing.T) {
	t.Parallel()

	assert.Equal(t, fluidui.ToneSuccess, toneOf("running"))
	assert.Equal(t, fluidui.ToneMuted, toneOf("exited"))
	assert.Equal(t, fluidui.ToneMuted, toneOf(""))
	assert.Equal(t, fluidui.ToneDestructive, toneOf("failed"))
	assert.Equal(t, fluidui.ToneInfo, toneOf("starting"))
}

func TestCanStart(t *testing.T) {
	t.Parallel()

	assert.True(t, canStart("stopped"))
	assert.False(t, canStart("running"))
	assert.True(t, canStop("running"))
	assert.False(t, canStop("stopped"))
	assert.False(t, canStart("deleting"))
	assert.False(t, canStop("deleting"))
}

func TestResourcesText(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "1 vCPU · 512 MiB · 4 GiB", resourcesText(workload.Resources{CPUs: 1, Memory: 512 << 20, Disk: 4 << 30}))
	assert.Equal(t, "2 vCPUs · 1 GiB · 4 GiB", resourcesText(workload.Resources{CPUs: 2, Memory: 1 << 30, Disk: 4 << 30}))
}

func TestShare(t *testing.T) {
	t.Parallel()

	assert.InDelta(t, 50, share(1, 2), 0)
	assert.InDelta(t, 100, share(3, 2), 0, "never more than all of it")
	assert.Zero(t, share(3, 0), "of no limit")
}

func TestLifetimeText(t *testing.T) {
	t.Parallel()

	for kept, want := range map[time.Duration]string{
		0: "until it is deleted", 24 * time.Hour: "1 day", 26 * time.Hour: "1 day, 2 hours", 26*time.Hour + 5*time.Minute: "1 day, 2 hours",
		90 * time.Minute: "1 hour, 30 minutes", 45 * time.Second: "45 seconds",
	} {
		assert.Equal(t, want, lifetimeText(kept), "%s", kept)
	}
}

func TestWords(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "a · b", joined("a", "", "b"))
	assert.Equal(t, "3 items", suffixed("3", "3", " items"))
	assert.Empty(t, suffixed("3", "", " items"))
	assert.Equal(t, "80, 8080", numbersText([]uint{80, 8080}))
	assert.Equal(t, "a=1, b=2", labelsText(map[string]string{"b": "2", "a": "1"}))
	assert.Equal(t, "Not found", sentence("not found"))
	assert.Empty(t, sentence(""))
	assert.Equal(t, "Reading it: not found", joinedSentence("Reading it", "not found"))
	assert.Equal(t, "Not found", joinedSentence("", "not found"))
	assert.Equal(t, "12.5%", percentText(12.5))
	assert.Equal(t, "1 KiB of 2 KiB", ofText(1024, 2048))
}
