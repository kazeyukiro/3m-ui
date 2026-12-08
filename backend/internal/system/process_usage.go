package system

import (
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

// ProcessUsage is CPU + memory for a single OS process (panel or Mihomo core).
//
// CPU percentages use the same capacity as the system card (cgroup CFS quota or
// online CPUs). Memory is reported on the **cgroup working-set** basis used by
// the system card and by systemd's MemoryCurrent: when the panel and core share
// one unit, SampleProcessUsagePair splits that cgroup figure by PSS share so the
// two rows sum to the service total instead of double-counting shared pages.
type ProcessUsage struct {
	PID           int     `json:"pid"`
	CPUPercent    float64 `json:"cpu_percent"`
	MemoryUsed    float64 `json:"memory_used"`    // bytes (cgroup share, or RSS fallback)
	MemoryPercent float64 `json:"memory_percent"` // 0–100 of system/cgroup total

	// pss is the proportional set size, kept unexported because it is an
	// input to the split rather than a figure the dashboard renders. Zero
	// means /proc/<pid>/smaps_rollup was unreadable; callers then weigh by
	// MemoryUsed (RSS).
	pss float64
}

// procSmapsRollupPath resolves the kernel's per-process memory rollup. A
// variable so tests can point it at a fixture; the real file is aggregated by
// the kernel and costs one read per PID per poll.
var procSmapsRollupPath = func(pid int) string {
	return "/proc/" + strconv.Itoa(pid) + "/smaps_rollup"
}

// readProcessPss returns the proportional set size of pid in bytes.
//
// PSS is the only per-process memory figure that can be added: every mapped
// page is divided by the number of processes mapping it, so shared libraries
// and the core's own file mappings are counted once in total. RSS counts them
// once per process, which is why the panel and the core used to add up to
// roughly twice the container's real usage.
func readProcessPss(pid int) (float64, bool) {
	data, err := os.ReadFile(procSmapsRollupPath(pid))
	if err != nil {
		return 0, false
	}
	for _, line := range strings.Split(string(data), "\n") {
		// Exact prefix: Pss_Anon / Pss_File / Pss_Shmem also start with "Pss".
		if !strings.HasPrefix(line, "Pss:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return 0, false
		}
		kb, err := strconv.ParseFloat(fields[1], 64)
		if err != nil {
			return 0, false
		}
		return kb * 1024, true
	}
	return 0, false
}

// procBaseline is one process CPU counter reading, differenced against the
// previous one to get a rate.
type procBaseline struct {
	// Cumulative user+system CPU seconds consumed by the PID.
	total float64
	at    time.Time
	pct   float64
}

const (
	// procBaselineWindow: see sampleCPU — one short wait buys a real delta so
	// the first render does not read 0%.
	procBaselineWindow = 120 * time.Millisecond
	// procBaselineTTL: how long an unseen PID keeps its delta state before it
	// is dropped, bounding the map on hosts that churn PIDs.
	procBaselineTTL = 5 * time.Minute
)

var (
	procCPUMu    sync.Mutex
	procCPUBase  = map[int32]*procBaseline{}
	procCPUSweep time.Time
)

// dropProcBaseline removes state for a PID that no longer exists, so a
// restarted core does not resume from the previous incarnation's counter.
func dropProcBaseline(pid int32) {
	procCPUMu.Lock()
	delete(procCPUBase, pid)
	procCPUMu.Unlock()
}

// reapProcBaselines discards state for PIDs that have not been sampled within
// procBaselineTTL. Swept lazily (at most once a minute) because every call site
// already holds the lock.
func reapProcBaselines(now time.Time) {
	if !procCPUSweep.IsZero() && now.Sub(procCPUSweep) < time.Minute {
		return
	}
	for pid, b := range procCPUBase {
		if now.Sub(b.at) >= procBaselineTTL {
			delete(procCPUBase, pid)
		}
	}
	procCPUSweep = now
}

// processCPUTotal returns cumulative CPU seconds genuinely spent on the CPU for
// the given handle.
//
// Only user+system are counted. The TimesStat also carries an Iowait field,
// but for a process gopsutil derives it from block-I/O delay ticks, which is
// waiting rather than consuming — adding it inflates the figure for I/O heavy
// workloads.
func processCPUTotal(p *process.Process) (float64, bool) {
	t, err := p.Times()
	if err != nil || t == nil {
		return 0, false
	}
	return t.User + t.System, true
}

// SampleProcessUsage returns CPU/memory for pid.
//
// CPU is deliberately measured by differencing /proc/<pid>/stat ourselves.
// gopsutil's Process.CPUPercent() cannot be used because it returns
// 100 * lifetimeCPUTime / uptime: an average over the process' entire history,
// not what it is doing now. A panel that has been up for a week reports a flat
// near-constant number that lags real spikes by hours, and when the start time
// cannot be resolved (BootTime from sysinfo disagrees with /proc/stat inside
// some containers/gVisor) totalTime goes negative and the call silently yields
// 0. Validate either way.
func SampleProcessUsage(pid int) ProcessUsage {
	out := sampleProcessUsageRaw(pid)
	// Single-process path: this row claims its own PSS, capped by the cgroup
	// working set, so it never exceeds system Memory.Used and never absorbs
	// the cache or other tenants' pages the cgroup also holds.
	applyCgroupMemoryShares([]*ProcessUsage{&out})
	return out
}

// SampleProcessUsagePair samples panel and core together and splits the unit's
// cgroup working-set memory by PSS share. Shared library pages are no longer
// double-counted; when the two processes are what fills the cgroup,
// panel.MemoryUsed + core.MemoryUsed matches systemd MemoryCurrent (and the
// system card's Used).
func SampleProcessUsagePair(panelPID, corePID int) (panel, core ProcessUsage) {
	panel = sampleProcessUsageRaw(panelPID)
	core = sampleProcessUsageRaw(corePID)
	applyCgroupMemoryShares([]*ProcessUsage{&panel, &core})
	return panel, core
}

// sampleProcessUsageRaw fills CPU and raw RSS; memory fields are adjusted by
// applyCgroupMemoryShares.
func sampleProcessUsageRaw(pid int) ProcessUsage {
	out := ProcessUsage{PID: pid}
	if pid <= 0 {
		return out
	}
	p, err := process.NewProcess(int32(pid))
	if err != nil {
		return out
	}
	if mi, err := p.MemoryInfo(); err == nil && mi != nil {
		out.MemoryUsed = float64(mi.RSS)
	}
	if pss, ok := readProcessPss(pid); ok && pss > 0 {
		out.pss = pss
	}
	out.CPUPercent = sampleProcessCPU(p)
	return out
}

// memoryWeight returns the share weight for one process. PSS is preferred
// because it already divides shared pages; RSS is only a fallback for hosts
// where smaps_rollup cannot be read (hidepid mounts, unprivileged cores).
func memoryWeight(u *ProcessUsage) float64 {
	if u.pss > 0 {
		return u.pss
	}
	return u.MemoryUsed
}

// applyCgroupMemoryShares rewrites MemoryUsed/MemoryPercent so the values use
// the same cgroup working set as sampleMemory(). Only a relative weight comes
// from the processes — the absolute bytes come from the cgroup.
//
// Two fallbacks, in order:
//   - No readable cgroup, but the system card describes a container: reuse its
//     Used figure as the pool. On LXC, /sys/fs/cgroup may expose no accounting
//     at all while lxcfs still answers /proc/meminfo, and without this the two
//     cards describe different pools (the original contradiction).
//   - Neither available (bare metal): keep RSS against the system total, which
//     is the same convention the system card uses for its own denominator.
func applyCgroupMemoryShares(procs []*ProcessUsage) {
	if len(procs) == 0 {
		return
	}
	total := memoryTotalForPercent()
	cg := readServiceCgroupMemory()
	info, ok := memoryFromCgroup(cg, total)
	if !ok || info.Used <= 0 {
		if stats := GetSystemStats(); stats != nil && runningInContainer() && stats.Memory.Used > 0 {
			info = stats.Memory
			ok = true
		}
	}
	if !ok || info.Used <= 0 {
		for _, u := range procs {
			if u == nil || u.PID <= 0 {
				continue
			}
			if total > 0 && u.MemoryUsed > 0 {
				u.MemoryPercent = clampPercent(u.MemoryUsed / total * 100)
			}
		}
		return
	}
	if info.Total > 0 {
		total = info.Total
	}
	applyMemoryShares(procs, info.Used, total)
}

// applyMemoryShares distributes used bytes across procs by weight, capped at
// each process' own weight. Kept separate from the cgroup lookup so the
// arithmetic is testable without a mounted hierarchy.
//
// The cap matters: a cgroup's working set also holds page cache and, in a
// shared container, unrelated processes. Dividing all of it by weight alone
// hands those bytes to the panel — on a 2GB container a 12MB process showed
// 2.2GB. Each row therefore claims at most its own PSS (or RSS when PSS is
// unavailable), which also means the rows sum to the working set only when the
// two processes really are what fills it.
func applyMemoryShares(procs []*ProcessUsage, used, total float64) {
	var weightSum float64
	for _, u := range procs {
		if u == nil || u.PID <= 0 {
			continue
		}
		weightSum += memoryWeight(u)
	}

	if weightSum <= 0 {
		// No weights: give the whole working set to the first live PID.
		for _, u := range procs {
			if u != nil && u.PID > 0 {
				u.MemoryUsed = used
				if total > 0 {
					u.MemoryPercent = clampPercent(u.MemoryUsed / total * 100)
				}
				return
			}
		}
		return
	}

	for _, u := range procs {
		if u == nil || u.PID <= 0 {
			continue
		}
		weight := memoryWeight(u)
		share := used * weight / weightSum
		// Never claim more than the process actually holds. The leftover is
		// cache or another tenant's memory, not this row's.
		if weight > 0 && share > weight {
			share = weight
		}
		u.MemoryUsed = share
		if total > 0 {
			u.MemoryPercent = clampPercent(u.MemoryUsed / total * 100)
		}
	}
}

// memoryTotalForPercent returns the memory total the dashboard displays for
// system memory, so per-process percentages are expressed against the same
// denominator. GetSystemStats is TTL-cached, so this costs nothing extra on a
// dashboard poll that already samples system memory.
func memoryTotalForPercent() float64 {
	if stats := GetSystemStats(); stats != nil {
		return stats.Memory.Total
	}
	return 0
}

// sampleProcessCPU returns pid's CPU use since the previous sample, as a
// percentage of the available CPU capacity.
func sampleProcessCPU(p *process.Process) float64 {
	pid := p.Pid
	capacity := cpuCapacity()
	if capacity <= 0 {
		return 0
	}

	now := time.Now()
	total, ok := processCPUTotal(p)
	if !ok {
		// The PID is gone (or no longer readable). Drop its baseline: if that
		// PID ever comes back it belongs to a different process.
		dropProcBaseline(pid)
		return 0
	}

	procCPUMu.Lock()
	defer procCPUMu.Unlock()
	reapProcBaselines(now)

	prev := procCPUBase[pid]
	cur := &procBaseline{total: total, at: now}
	procCPUBase[pid] = cur
	if prev != nil {
		cur.pct = prev.pct
	}

	if prev == nil {
		// No baseline yet: sample twice over a short window so even the first
		// render carries a measured value.
		time.Sleep(procBaselineWindow)
		second := time.Now()
		total2, ok := processCPUTotal(p)
		if !ok {
			dropProcBaselineLocked(pid)
			return 0
		}
		cur.total, cur.at = total2, second
		prev = &procBaseline{total: total, at: now}
	}

	elapsed := cur.at.Sub(prev.at).Seconds()
	delta := cur.total - prev.total
	if elapsed <= 0 {
		return clampPercent(cur.pct)
	}
	if delta < 0 {
		// The PID was recycled: these counters belong to a different process
		// now, so there is no valid delta. Report the last real reading rather
		// than something fabricated; the baseline was already reset above, so
		// the next call differences against this PID's actual start.
		return clampPercent(cur.pct)
	}
	// A zero delta is a legitimate "this process was idle". Only negative
	// deltas are impossible; echoing the previous value instead of reporting 0
	// would leave the card stuck at whatever it last peaked at, because a
	// tickless kernel accrues nothing for a fully sleeping process.
	cur.pct = delta / elapsed / capacity * 100
	return clampPercent(cur.pct)
}

func dropProcBaselineLocked(pid int32) {
	delete(procCPUBase, pid)
}
