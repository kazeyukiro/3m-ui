package system

import (
	"os"
	"path/filepath"
	"testing"
)

// smaps_rollup also carries Pss_Anon / Pss_File / Pss_Shmem, whose names share
// the "Pss" prefix. Only the aggregate line may be read, or the weight comes
// from whichever sub-field happens to appear first.
func TestReadProcessPssParsesRollup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "smaps_rollup")
	content := "Rss:       4096 kB\n" +
		"Pss:       2048 kB\n" +
		"Pss_Anon:  1024 kB\n" +
		"Pss_File:  1024 kB\n" +
		"Pss_Shmem:    0 kB\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	prev := procSmapsRollupPath
	procSmapsRollupPath = func(int) string { return path }
	t.Cleanup(func() { procSmapsRollupPath = prev })

	pss, ok := readProcessPss(1234)
	if !ok {
		t.Fatal("expected Pss to parse")
	}
	if pss != 2048*1024 {
		t.Fatalf("pss = %d, want %d", int64(pss), 2048*1024)
	}
}

func TestReadProcessPssRejectsMissingOrMalformed(t *testing.T) {
	dir := t.TempDir()
	prev := procSmapsRollupPath
	t.Cleanup(func() { procSmapsRollupPath = prev })

	procSmapsRollupPath = func(int) string { return filepath.Join(dir, "missing") }
	if _, ok := readProcessPss(1); ok {
		t.Fatal("missing file must not parse")
	}

	path := filepath.Join(dir, "smaps_rollup")
	if err := os.WriteFile(path, []byte("Rss: 4096 kB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	procSmapsRollupPath = func(int) string { return path }
	if _, ok := readProcessPss(1); ok {
		t.Fatal("file without a Pss line must not parse")
	}

	if err := os.WriteFile(path, []byte("Pss: notanumber kB\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := readProcessPss(1); ok {
		t.Fatal("malformed Pss must not parse")
	}
}

// With PSS available, the split follows it rather than RSS. The old RSS split
// gave roughly half of the working set to each process because both mapped the
// same runtime and rule files; PSS charges those pages once, so a process that
// only touches a small part of the shared set gets a correspondingly small
// share.
func TestApplyMemorySharesWeighsByPss(t *testing.T) {
	panel := &ProcessUsage{PID: 1, MemoryUsed: 48 << 20, pss: 8 << 20}
	core := &ProcessUsage{PID: 2, MemoryUsed: 45 << 20, pss: 12 << 20}

	applyMemoryShares([]*ProcessUsage{panel, core}, 20<<20, 128<<20)

	if want := float64(8 << 20); diff(panel.MemoryUsed, want) > 1024 {
		t.Fatalf("panel share = %d, want %d (PSS-weighted)", int64(panel.MemoryUsed), int64(want))
	}
	if want := float64(12 << 20); diff(core.MemoryUsed, want) > 1024 {
		t.Fatalf("core share = %d, want %d (PSS-weighted)", int64(core.MemoryUsed), int64(want))
	}
	if sum := panel.MemoryUsed + core.MemoryUsed; diff(sum, 20<<20) > 1024 {
		t.Fatalf("shares sum to %d, want the cgroup working set 20MB", int64(sum))
	}
	// clampPercent rounds to one decimal, so 6.25 arrives as 6.3.
	if want := 6.25; diff(panel.MemoryPercent, want) > 0.06 {
		t.Fatalf("panel percent = %.2f, want %.2f of 128MB", panel.MemoryPercent, want)
	}
}

// Without smaps_rollup (hidepid, unreadable core) the RSS fallback must still
// divide the same cgroup figure instead of leaving the raw RSS in place.
func TestApplyMemorySharesFallsBackToRSS(t *testing.T) {
	panel := &ProcessUsage{PID: 1, MemoryUsed: 10 << 20}
	core := &ProcessUsage{PID: 2, MemoryUsed: 10 << 20}

	applyMemoryShares([]*ProcessUsage{panel, core}, 4<<20, 128<<20)

	if diff(panel.MemoryUsed, 2<<20) > 1024 || diff(core.MemoryUsed, 2<<20) > 1024 {
		t.Fatalf("equal RSS must split evenly, got %d / %d", int64(panel.MemoryUsed), int64(core.MemoryUsed))
	}
}

func TestApplyMemorySharesGivesWholeSetToFirstWithoutWeights(t *testing.T) {
	panel := &ProcessUsage{PID: 1}
	core := &ProcessUsage{PID: 2}

	applyMemoryShares([]*ProcessUsage{nil, panel, core}, 7<<20, 128<<20)

	if diff(panel.MemoryUsed, 7<<20) > 1024 {
		t.Fatalf("panel = %d, want the whole set", int64(panel.MemoryUsed))
	}
	if core.MemoryUsed != 0 {
		t.Fatalf("core should stay zero without a weight, got %d", int64(core.MemoryUsed))
	}
}

func diff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

// End-to-end: with a container cgroup that carries no cap, the two process
// rows must be bounded by what the processes actually hold. The fixture's
// working set (110MB) is larger than their PSS (20MB) because a real cgroup
// also holds page cache, so the rows report their PSS instead of dividing all
// 110MB between them.
func TestProcessRowsSumToContainerWorkingSet(t *testing.T) {
	t.Setenv(panelContainerEnvVar, "1")
	f := newCgroupFixture(t)
	f.mount("cgroup2", "/lxc/1000")
	f.selfV2("/lxc/1000")
	f.cgroupV2("", usageSM, reclSM, 0)

	panel := &ProcessUsage{PID: 1, MemoryUsed: 48 << 20, pss: 8 << 20}
	core := &ProcessUsage{PID: 2, MemoryUsed: 45 << 20, pss: 12 << 20}
	applyCgroupMemoryShares([]*ProcessUsage{panel, core})

	if sum := panel.MemoryUsed + core.MemoryUsed; diff(sum, 20<<20) > 1024 {
		t.Fatalf("rows sum to %d, want their 20MB PSS", int64(sum))
	}
	if sum := panel.MemoryUsed + core.MemoryUsed; sum > wantUsed {
		t.Fatalf("rows sum to %d, above the working set %d", int64(sum), int64(wantUsed))
	}
	if core.MemoryUsed <= panel.MemoryUsed {
		t.Fatalf("the process with the larger PSS must get the larger share: %d / %d",
			int64(panel.MemoryUsed), int64(core.MemoryUsed))
	}
}

// When the working set is smaller than the PSS sum (the cgroup already
// discounted inactive file pages), the rows are scaled down so they still add
// up to the figure the system card shows.
func TestProcessRowsScaleToWorkingSetWhenSmallerThanPss(t *testing.T) {
	panel := &ProcessUsage{PID: 1, pss: 8 << 20}
	core := &ProcessUsage{PID: 2, pss: 12 << 20}

	applyMemoryShares([]*ProcessUsage{panel, core}, 10<<20, 128<<20)

	if sum := panel.MemoryUsed + core.MemoryUsed; diff(sum, 10<<20) > 1024 {
		t.Fatalf("rows sum to %d, want the 10MB working set", int64(sum))
	}
	if diff(panel.MemoryUsed, 4<<20) > 1024 || diff(core.MemoryUsed, 6<<20) > 1024 {
		t.Fatalf("expected 4MB / 6MB, got %d / %d", int64(panel.MemoryUsed), int64(core.MemoryUsed))
	}
}
