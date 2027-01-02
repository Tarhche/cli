package app

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/workload"
)

// sizeUnits are what a size is said in, each 1024 of the one before.
var sizeUnits = []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}

// sizeText is a size in bytes as it is read: 1.5 GiB.
func sizeText[N int64 | uint64 | float64](size N) string {
	value := float64(size)
	if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return ""
	}

	unit := 0
	for value >= 1024 && unit < len(sizeUnits)-1 {
		value /= 1024
		unit++
	}

	if unit == 0 || value >= 100 {
		return fmt.Sprintf("%.0f %s", value, sizeUnits[unit])
	}

	return strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0") + " " + sizeUnits[unit]
}

// The steps how long ago something was is said in, the longest first.
var agoSteps = []struct {
	name string
	size time.Duration
}{
	{"year", 365 * 24 * time.Hour},
	{"month", 30 * 24 * time.Hour},
	{"week", 7 * 24 * time.Hour},
	{"day", 24 * time.Hour},
	{"hour", time.Hour},
	{"minute", time.Minute},
	{"second", time.Second},
}

// agoText is how long before now a moment was, or how long after it is: 3
// minutes ago. A moment nobody said is nothing.
func agoText(at, now time.Time) string {
	if at.Year() <= 1 {
		return ""
	}

	between := at.Sub(now).Round(time.Second)

	for _, step := range agoSteps {
		if between.Abs() < step.size {
			continue
		}

		count := int(math.Round(between.Abs().Seconds() / step.size.Seconds()))

		switch {
		case step.name == "day" && count == 1 && between < 0:
			return "yesterday"
		case step.name == "day" && count == 1:
			return "tomorrow"
		case between < 0:
			return counted(count, step.name) + " ago"
		default:
			return "in " + counted(count, step.name)
		}
	}

	return "now"
}

// ago is how long ago a moment was, now.
func ago(at time.Time) string {
	return agoText(at, time.Now())
}

// momentText is a moment as it is read where the app runs.
func momentText(at time.Time) string {
	if at.Year() <= 1 {
		return ""
	}

	return at.Local().Format("2 Jan 2006, 15:04:05")
}

// counted is count of what is named name: 1 day, 2 days.
func counted(count int, name string) string {
	if count == 1 {
		return "1 " + name
	}

	return strconv.Itoa(count) + " " + name + "s"
}

// toneOf is the colour something's state is shown in: green for what runs,
// grey for what is done, red for what failed, and blue for what is on its
// way to one of them.
func toneOf(state string) fluidui.Tone {
	switch state {
	case "running", "ready", "up", "healthy", "available", "pulled":
		return fluidui.ToneSuccess
	case "", "stopped", "exited", "completed", "deleted":
		return fluidui.ToneMuted
	case "failed", "dead", "error", "unhealthy":
		return fluidui.ToneDestructive
	default:
		return fluidui.ToneInfo
	}
}

// canStart reports whether something in state can be started.
func canStart(state string) bool {
	return slices.Contains([]string{"stopped", "exited", "completed", "failed", "created"}, state)
}

// canStop reports whether something in state can be stopped.
func canStop(state string) bool {
	return slices.Contains([]string{"running", "starting", "restarting"}, state)
}

// resourcesText is what a VM is given, as it is read: 1 vCPU · 512 MiB · 4
// GiB.
func resourcesText(r workload.Resources) string {
	return strings.Join([]string{counted(int(r.CPUs), "vCPU"), sizeText(r.Memory), sizeText(r.Disk)}, " · ")
}

// share is used as a percentage of limit, 0 when there is none.
func share(used, limit float64) float64 {
	if limit <= 0 || used <= 0 {
		return 0
	}

	return min(100, used/limit*100)
}

// lifetimeText is how long something is kept, as it is read: 1 day, 2 hours.
func lifetimeText(kept time.Duration) string {
	if kept <= 0 {
		return "until it is deleted"
	}

	days := int(kept / (24 * time.Hour))
	hours := int(kept % (24 * time.Hour) / time.Hour)
	minutes := int(kept % time.Hour / time.Minute)

	var parts []string

	if days > 0 {
		parts = append(parts, counted(days, "day"))
	}

	if hours > 0 {
		parts = append(parts, counted(hours, "hour"))
	}

	if minutes > 0 && days == 0 {
		parts = append(parts, counted(minutes, "minute"))
	}

	if len(parts) == 0 {
		return counted(int(kept.Seconds()), "second")
	}

	return strings.Join(parts, ", ")
}

// joined are the parts that say anything, one after another.
func joined(parts ...string) string {
	said := slices.DeleteFunc(slices.Clone(parts), func(part string) bool { return len(part) == 0 })

	return strings.Join(said, " · ")
}

// whenText is a moment, and how long ago it was; nothing for none.
func whenText(at time.Time) string {
	if at.IsZero() {
		return ""
	}

	return momentText(at) + " (" + ago(at) + ")"
}

// suffixed is text and then suffix, nothing when there is nothing to say it
// of.
func suffixed(text, of, suffix string) string {
	if len(of) == 0 {
		return ""
	}

	return text + suffix
}

// trimmed is text with no space around it.
func trimmed(text string) string {
	return strings.TrimSpace(text)
}

// numbersText are numbers, one after another.
func numbersText(numbers []uint) string {
	said := make([]string, len(numbers))
	for i, number := range numbers {
		said[i] = strconv.FormatUint(uint64(number), 10)
	}

	return strings.Join(said, ", ")
}

// labelsText are labels by their names, each name=value.
func labelsText(labels map[string]string) string {
	said := make([]string, 0, len(labels))
	for _, name := range slices.Sorted(maps.Keys(labels)) {
		said = append(said, name+"="+labels[name])
	}

	return strings.Join(said, ", ")
}

// numberText is a number, as it is written.
func numberText(number int) string {
	return strconv.Itoa(number)
}
