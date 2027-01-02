package app

import (
	"context"
	"fmt"
	"time"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/Tarhche/cli/internal/desktop"
	"github.com/Tarhche/cli/internal/workload"
)

const (
	// samplePoll is how often what a container uses is sampled again, while
	// it is shown.
	samplePoll = 5 * time.Second

	// historyPoll is how often what was used over the last hour is read
	// again.
	historyPoll = 30 * time.Second
)

// meter is how much of something is used.
type meter struct {
	name string

	// full is how full it is, of 100; less than nothing has no end to be
	// full at.
	full float64

	// said is what it says of itself: 120 MiB of 512 MiB.
	said string
}

// element draws a meter, in the colour of how full it is.
func (m meter) element() fluidui.Element {
	parts := []fluidui.Element{quiet(m.name), fluidui.Text(m.said).FontSize(sizeHeading).Weight(600).Truncate().Fluid()}

	if m.full >= 0 {
		bar := progress(m.full).AccessibleName(m.name)

		switch {
		case m.full > 90:
			bar = bar.Tone(fluidui.ToneDestructive)
		case m.full > 70:
			bar = bar.Tone(fluidui.ToneWarning)
		}

		parts = append(parts, bar)
	}

	return card("", parts...).Basis(fluidui.Px(200)).Grow(1)
}

// meters are meters beside each other, while there is room.
func meters(all ...meter) fluidui.Element {
	drawn := make([]fluidui.Element, len(all))
	for i, m := range all {
		drawn[i] = m.element()
	}

	return fluidui.FlexRow(drawn...).Wrap().Gap(12).Fluid().NoShrink()
}

// percentText is a percentage, as it is read.
func percentText(percent float64) string {
	return fmt.Sprintf("%.1f%%", percent)
}

// ofText is how much of something is used: 120 MiB of 512 MiB.
func ofText(used, limit uint64) string {
	return sizeText(used) + " of " + sizeText(limit)
}

// vmStats is what a VM uses now, as its node last sampled it, and over the
// last hour.
func vmStats(s scope, active fluidui.Ref[bool], now fluidui.Ref[workload.VMManifest], way desktop.Way) fluidui.Element {
	uuid := now.Get().Metadata.UUID
	usage := readWhile(s, historyPoll, active, ask(s.app, way, func(ctx context.Context, c *workload.Client) (workload.Usage, error) {
		return c.VMUsage(ctx, uuid, workload.Span{})
	}))

	uses := slot(s, fluidui.Computed(now, func(vm workload.VMManifest) *workload.VMStats { return vm.Status.Stats }), func(_ scope, stats *workload.VMStats) fluidui.Element {
		if stats == nil {
			return quiet("It uses nothing while it does not run.")
		}

		return column(10,
			meters(
				meter{name: "CPU", full: stats.CPUPercent, said: percentText(stats.CPUPercent)},
				meter{name: "Memory", full: share(float64(stats.MemoryUsed), float64(stats.MemoryLimit)), said: ofText(stats.MemoryUsed, stats.MemoryLimit)},
				meter{name: "Disk", full: share(float64(stats.DiskUsed), float64(stats.DiskTotal)), said: ofText(stats.DiskUsed, stats.DiskTotal)},
			),
			quiet(sizeText(stats.NetworkRx)+" received and "+sizeText(stats.NetworkTx)+" sent since it started; sampled "+ago(stats.SampledAt)+".").Fluid(),
		)
	})

	return scrolling(uses, heading("The last hour"), usageHistory(s, usage))
}

// containerStats is what a container uses now, and over the last hour.
func containerStats(s scope, active fluidui.Ref[bool], vm, id string, way desktop.Way) fluidui.Element {
	sample := readWhile(s, samplePoll, active, ask(s.app, way, func(ctx context.Context, c *workload.Client) (workload.ContainerStats, error) {
		return c.ContainerStats(ctx, vm, id)
	}))
	usage := readWhile(s, historyPoll, active, ask(s.app, way, func(ctx context.Context, c *workload.Client) (workload.Usage, error) {
		return c.ContainerUsage(ctx, vm, id, workload.Span{})
	}))

	uses := slot[reading[workload.ContainerStats]](s, sample.state, func(_ scope, r reading[workload.ContainerStats]) fluidui.Element {
		stats := r.Value

		switch {
		case !r.Ready && len(r.Failure) > 0:
			return body("What it uses could not be read: " + r.Failure).Tone(fluidui.ToneDestructive).Fluid()
		case !r.Ready:
			return waiting("")
		case stats.SampledAt.IsZero():
			return quiet("It uses nothing while it does not run.")
		}

		return column(10,
			meters(
				meter{name: "CPU", full: stats.CPUPercent, said: percentText(stats.CPUPercent)},
				meter{name: "Memory", full: share(float64(stats.MemoryUsed), float64(stats.MemoryLimit)), said: ofText(stats.MemoryUsed, stats.MemoryLimit)},
				meter{name: "Processes", full: -1, said: fmt.Sprint(stats.PIDs)},
			),
			quiet(sizeText(stats.NetworkRx)+" received and "+sizeText(stats.NetworkTx)+" sent, "+sizeText(stats.BlockRead)+" read and "+sizeText(stats.BlockWrite)+" written; sampled "+ago(stats.SampledAt)+".").Fluid(),
		)
	})

	return scrolling(uses, heading("The last hour"), usageHistory(s, usage))
}

// usageHistory is how busy something was over the last hour, and how much
// memory it held.
func usageHistory(s scope, usage *query[workload.Usage]) fluidui.Element {
	return slot[reading[workload.Usage]](s, usage.state, func(_ scope, r reading[workload.Usage]) fluidui.Element {
		points := r.Value.Points

		switch {
		case !r.Ready && len(r.Failure) > 0:
			return body("What it used could not be read: " + r.Failure).Tone(fluidui.ToneDestructive).Fluid()
		case !r.Ready:
			return waiting("")
		case len(points) == 0:
			return quiet("Nothing was sampled over the last hour.")
		}

		labels := make([]string, len(points))
		busy, held := make([]float64, len(points)), make([]float64, len(points))
		most, limit := 0.0, 0.0
		peak := uint64(0)

		for i, point := range points {
			labels[i] = point.At.Local().Format("15:04")
			busy[i], held[i] = point.CPUPercent, float64(point.MemoryUsed)
			most, peak, limit = max(most, point.CPUPercent), max(peak, point.MemoryUsed), max(limit, float64(point.MemoryLimit))
		}

		return fluidui.FlexRow(
			history("CPU, at most "+percentText(most), "CPU", labels, busy, 100, percentText),
			history("Memory, at most "+sizeText(peak), "Memory", labels, held, limit, func(v float64) string { return sizeText(v) }),
		).Wrap().Gap(12).Fluid().NoShrink()
	})
}

// history draws what was used of something, up to most.
func history(title, name string, labels []string, values []float64, most float64, format func(float64) string) fluidui.Element {
	none := 0.0
	options := fluidui.ChartOptions{
		Type: fluidui.ChartArea, Labels: labels, Series: []fluidui.ChartSeries{{Key: name, Label: name, Values: values}},
		Min: &none, ValueFormat: format, HideLegend: true,
	}

	if most > 0 {
		options.Max = &most
	}

	return card("", body(title).Weight(500), fluidui.NewChart(fluidui.ChartProps{Options: options}).AccessibleName(title).Fluid().Height(fluidui.Px(180)).NoShrink()).
		Basis(fluidui.Px(300)).Grow(1).MinWidth(fluidui.Px(0))
}
