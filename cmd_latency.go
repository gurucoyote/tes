//go:build windows

package main

// A sensor for the felt sluggishness: one process, many rounds, no live lines
// on the screen. Every round measures how long a UIA tree walk of the target
// takes, writes one JSON line, and at the end a single summary line with p50,
// p95, the maximum and the round count. A screen reader reader must not sit in
// front of a ticking number (Martin, 12.11.2026), so nothing is printed per
// round; the file is for the report, the line is for the answer.
//
// Without --in/--pick a round measures the top level window list, which is the
// outlier that started this ticket (3964 ms for the window list).
//
// Limit: it measures the UIA tree, not the keystroke path. A keyboard hook
// would be a separate step.

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	wa "github.com/hnakamur/w32uiautomation"
)

type latencyFlags struct {
	in       string
	pick     string
	interval int
	minutes  int
	rounds   int
	depth    int
	out      string
}

var latency latencyFlags

func newLatencyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "latency",
		Short: "Measure how long a UIA tree walk takes, round after round",
		Long: `Measure the UIA answer time of a window over a longer run.

Each round walks the tree of the target window (or the top level window list
without a target), measures the time and appends one JSON line to --out. Nothing
is printed per round, because a live number in front of a screen reader is
unreadable. At the end one line follows with p50, p95, the maximum and the round
count.

  chen latency --in Outlook --interval 5 --minutes 30 --out latency.jsonl
  chen latency --pick pid:7200 --interval 10 --minutes 60 --out latency.jsonl
  chen latency --rounds 5 --interval 1 --out probe.jsonl

The number covers the UIA tree, not the keyboard path.`,
		Example: `  chen latency --in Outlook --minutes 30 --out latency.jsonl
  scripts/latency-report.py latency.jsonl`,
		RunE: func(c *cobra.Command, args []string) error {
			return runLatency()
		},
	}
	f := cmd.Flags()
	f.StringVar(&latency.in, "in", "", "window title part")
	f.StringVar(&latency.pick, "pick", "", "window number, title part or pid:N")
	f.IntVar(&latency.interval, "interval", 5, "seconds between rounds")
	f.IntVar(&latency.minutes, "minutes", 30, "how long to measure")
	f.IntVar(&latency.rounds, "rounds", 0, "stop after this many rounds instead of --minutes")
	f.IntVar(&latency.depth, "depth", 6, "tree depth per round")
	f.StringVar(&latency.out, "out", "", "JSON lines per round, appended")
	return cmd
}

// latencySample is one round as it lands in the file.
type latencySample struct {
	Time   string `json:"time"`
	Window string `json:"window"`
	PID    int    `json:"pid"`
	Nodes  int    `json:"nodes"`
	MS     int64  `json:"ms"`
	Error  string `json:"error,omitempty"`
}

func runLatency() error {
	if latency.out == "" {
		return fmt.Errorf("latency: --out is required, the rounds go to a file")
	}
	if latency.interval <= 0 {
		return fmt.Errorf("latency: --interval must be positive")
	}
	if latency.rounds == 0 && latency.minutes <= 0 {
		return fmt.Errorf("latency: give --minutes or --rounds")
	}

	file, err := os.OpenFile(latency.out, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("latency: open out: %w", err)
	}
	defer file.Close()

	spec := latency.pick
	if spec == "" {
		spec = latency.in
	}

	deadline := time.Time{}
	if latency.rounds == 0 {
		deadline = time.Now().Add(time.Duration(latency.minutes) * time.Minute)
	}

	var samples []latencySample
	enc := json.NewEncoder(file)
	for round := 1; ; round++ {
		if latency.rounds > 0 && round > latency.rounds {
			break
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			break
		}

		s := measureRound(spec)
		samples = append(samples, s)
		if err := enc.Encode(s); err != nil {
			return fmt.Errorf("latency: write: %w", err)
		}

		if !deadline.IsZero() || latency.rounds > 0 {
			if latency.rounds > 0 && round == latency.rounds {
				break
			}
			if !deadline.IsZero() && time.Now().Add(time.Duration(latency.interval)*time.Second).After(deadline) {
				break
			}
		}
		time.Sleep(time.Duration(latency.interval) * time.Second)
	}

	fmt.Fprintln(os.Stdout, latencySummary(samples, latency.out))
	return nil
}

// measureRound runs one walk and times it. A window that vanished is not an
// error of the sensor: the sample says so and the run continues, because a
// restart of the program is exactly what should show up in the numbers.
func measureRound(spec string) latencySample {
	s := latencySample{Time: time.Now().Format("2006-01-02T15:04:05")}
	start := time.Now()

	if spec == "" {
		n := 0
		scanWindows(uiaRoot, uiaWalker, func(w winRef) bool {
			n++
			return true
		})
		s.Window = "(window list)"
		s.Nodes = n
		s.MS = time.Since(start).Milliseconds()
		return s
	}

	target, err := resolveWindowSpec(uiaRoot, uiaWalker, spec)
	if err != nil || target == nil {
		s.Window = spec
		s.Error = "window not found"
		s.MS = time.Since(start).Milliseconds()
		return s
	}
	defer target.Release()

	if nd, err := cachedNode(target); err == nil {
		s.Window = nd.name
		s.PID = int(nd.pid)
	}
	s.Nodes = countTree(target, latency.depth)
	s.MS = time.Since(start).Milliseconds()
	return s
}

// countTree walks like read does, but counts instead of printing. The cache
// fetch per node is part of the measurement: that is what makes chen slow when
// a provider is slow.
func countTree(root *wa.IUIAutomationElement, maxDepth int) int {
	nodes := 0
	var walk func(e *wa.IUIAutomationElement, depth int)
	walk = func(e *wa.IUIAutomationElement, depth int) {
		if depth > maxDepth {
			return
		}
		children := []*wa.IUIAutomationElement{}
		for ch, err := uiaWalker.GetFirstChildElement(e); err == nil && ch != nil; {
			children = append(children, ch)
			if len(children) >= 5000 {
				break
			}
			next, nerr := uiaWalker.GetNextSiblingElement(ch)
			if nerr != nil {
				break
			}
			ch = next
		}
		defer func() {
			for _, ch := range children {
				ch.Release()
			}
		}()
		for _, child := range children {
			nodes++
			_, _ = cachedNode(child)
			walk(child, depth+1)
		}
	}
	walk(root, 1)
	return nodes
}

// latencySummary is the one line at the end: percentiles over all samples.
func latencySummary(samples []latencySample, out string) string {
	if len(samples) == 0 {
		return "latency: no rounds"
	}
	values := make([]int64, 0, len(samples))
	failed := 0
	var maxAt string
	var max int64
	for _, s := range samples {
		if s.Error != "" {
			failed++
		}
		values = append(values, s.MS)
		if s.MS > max {
			max = s.MS
			maxAt = s.Time
		}
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	line := fmt.Sprintf("latency: rounds=%d p50=%dms p95=%dms max=%dms",
		len(values), percentile(values, 50), percentile(values, 95), max)
	if maxAt != "" {
		line += " max_at=" + maxAt
	}
	if failed > 0 {
		line += " rounds_without_window=" + strconv.Itoa(failed)
	}
	if out != "" {
		line += " out=" + out
	}
	return line
}

func percentile(sorted []int64, p int) int64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := (p*len(sorted) + 99) / 100
	if idx < 1 {
		idx = 1
	}
	if idx > len(sorted) {
		idx = len(sorted)
	}
	return sorted[idx-1]
}
