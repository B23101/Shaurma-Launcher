package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"shaurma-launcher-backend/internal/crashguard"
	"shaurma-launcher-backend/internal/launchlog"
	"shaurma-launcher-backend/internal/procmetrics"
)

// Діагностика продуктивності: нічого не показує гравцю, лише пише докази в launcher.log (компонент "perf")
// і зрідка зберігає знімок купи поруч із логами. Вона фіксує три речі:
//   - різкий стрибок пам'яті (процес лаунчера або його дерево з WebView2);
//   - перерву в роботі самого лаунчера (GC, нестача CPU, блокування);
//   - фриз інтерфейсу, про який повідомляє фронтенд (ReportUIStall).
//
// До кожного запису додається, які виклики фронтенд→бекенд виконувались у цей час і що робили горутини.
const (
	perfTick          = 2 * time.Second
	perfSpikeBytes    = 150 << 20
	perfSpikeWindow   = 20 * time.Second
	perfSpikeCooldown = time.Minute
	perfHeapGrowth    = 40 << 20
	perfProfileEvery  = 10 * time.Minute
	perfStallLate     = 1500 * time.Millisecond
	perfStallCooldown = 30 * time.Second
	perfSleepGap      = 30 * time.Second
	perfTreeEvery     = 5
	perfSlowCall      = time.Second
	perfDoneKeep      = 64
	perfDoneMin       = 30 * time.Millisecond
	perfUIReportGap   = time.Second
	perfLinesMax      = 10
)

type perfCall struct {
	method string
	start  time.Time
	end    time.Time
}

var perfCalls = struct {
	sync.Mutex
	seq      uint64
	inflight map[uint64]perfCall
	done     []perfCall
}{inflight: map[uint64]perfCall{}}

// perfCallBegin реєструє виклик методу з фронтенду; повернена функція викликається по завершенню.
func perfCallBegin(method string) func() {
	if method == "ReportUIStall" {
		return func() {}
	}
	start := time.Now()
	perfCalls.Lock()
	perfCalls.seq++
	id := perfCalls.seq
	perfCalls.inflight[id] = perfCall{method: method, start: start}
	perfCalls.Unlock()
	return func() {
		end := time.Now()
		perfCalls.Lock()
		c := perfCalls.inflight[id]
		delete(perfCalls.inflight, id)
		c.end = end
		if end.Sub(c.start) >= perfDoneMin {
			perfCalls.done = append(perfCalls.done, c)
			if len(perfCalls.done) > perfDoneKeep {
				perfCalls.done = perfCalls.done[len(perfCalls.done)-perfDoneKeep:]
			}
		}
		perfCalls.Unlock()
		if d := end.Sub(start); d >= perfSlowCall {
			launchlog.Info("perf", "виклик %s тривав %d мс", method, d.Milliseconds())
		}
	}
}

// perfCallLines — виклики, що ще виконуються або завершились після since; найдовші першими.
func perfCallLines(since time.Time) []string {
	now := time.Now()
	type item struct {
		dur  time.Duration
		text string
	}
	var items []item
	perfCalls.Lock()
	for _, c := range perfCalls.inflight {
		d := now.Sub(c.start)
		items = append(items, item{d, fmt.Sprintf("%s — ще виконується, %d мс", c.method, d.Milliseconds())})
	}
	for _, c := range perfCalls.done {
		if c.end.Before(since) {
			continue
		}
		d := c.end.Sub(c.start)
		items = append(items, item{d, fmt.Sprintf("%s — %d мс, завершився %d мс тому", c.method, d.Milliseconds(), now.Sub(c.end).Milliseconds())})
	}
	perfCalls.Unlock()
	sort.Slice(items, func(i, j int) bool { return items[i].dur > items[j].dur })
	if len(items) > perfLinesMax {
		items = items[:perfLinesMax]
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.text
	}
	return out
}

func perfLogCalls(since time.Time) {
	lines := perfCallLines(since)
	if len(lines) == 0 {
		launchlog.Warn("perf", "  виклики до бекенду в цей час не виконувались")
		return
	}
	launchlog.Warn("perf", "  виклики до бекенду в цей час:")
	for _, l := range lines {
		launchlog.Warn("perf", "    %s", l)
	}
}

// perfGoroutineGroups групує горутини за станом і першою функцією коду лаунчера в стеку.
func perfGoroutineGroups(limit int) []string {
	buf := make([]byte, 1<<20)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) || len(buf) >= 16<<20 {
			buf = buf[:n]
			break
		}
		buf = make([]byte, len(buf)*2)
	}
	groups := map[string]int{}
	for _, blk := range strings.Split(string(buf), "\n\n") {
		lines := strings.Split(strings.TrimSpace(blk), "\n")
		if len(lines) < 2 || !strings.HasPrefix(lines[0], "goroutine ") {
			continue
		}
		state := ""
		if i, j := strings.Index(lines[0], "["), strings.Index(lines[0], "]"); i >= 0 && j > i {
			state = lines[0][i+1 : j]
			if k := strings.Index(state, ","); k >= 0 {
				state = state[:k]
			}
		}
		first, origin := "", ""
		for i := 1; i < len(lines); i += 2 {
			fn := lines[i]
			if strings.HasPrefix(fn, "created by ") {
				continue
			}
			if k := strings.LastIndex(fn, "("); k > 0 {
				fn = fn[:k]
			}
			if first == "" {
				first = fn
			}
			if !strings.HasPrefix(fn, "runtime.") && !strings.HasPrefix(fn, "sync.") &&
				!strings.HasPrefix(fn, "internal/") && !strings.HasPrefix(fn, "syscall.") {
				origin = fn
				break
			}
		}
		if origin == "" {
			origin = first
		}
		if strings.HasSuffix(origin, ".perfGoroutineGroups") {
			continue
		}
		groups[state+" @ "+origin]++
	}
	type kv struct {
		key string
		n   int
	}
	list := make([]kv, 0, len(groups))
	for k, n := range groups {
		list = append(list, kv{k, n})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].n > list[j].n })
	if len(list) > limit {
		list = list[:limit]
	}
	out := make([]string, len(list))
	for i, e := range list {
		out[i] = fmt.Sprintf("%d× %s", e.n, e.key)
	}
	return out
}

func perfLogGoroutines() {
	launchlog.Warn("perf", "  горутини за станом і місцем у коді:")
	for _, g := range perfGoroutineGroups(6) {
		launchlog.Warn("perf", "    %s", g)
	}
}

type perfSample struct {
	at      time.Time
	cur     uint64 // процес лаунчера; якщо ОС не дає — пам'ять Go
	private uint64
	goTotal uint64
	heap    uint64
	stacks  uint64
	gor     int
	numGC   uint32
	pauseNs uint64
	tree    uint64 // лаунчер + дочірні процеси (WebView2), оновлюється раз на perfTreeEvery тіків
}

func perfTake(tree uint64) perfSample {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s := perfSample{
		at:      time.Now(),
		private: processPrivateBytes(),
		goTotal: ms.Sys - ms.HeapReleased,
		heap:    ms.HeapAlloc,
		stacks:  ms.StackSys,
		gor:     runtime.NumGoroutine(),
		numGC:   ms.NumGC,
		pauseNs: ms.PauseTotalNs,
		tree:    tree,
	}
	s.cur = s.private
	if s.cur == 0 {
		s.cur = s.goTotal
	}
	return s
}

func perfMB(v uint64) float64 { return float64(v) / (1 << 20) }

func perfDeltaMB(a, b uint64) float64 { return (float64(a) - float64(b)) / (1 << 20) }

var (
	perfMu          sync.Mutex
	perfLastSample  perfSample
	perfUILast      time.Time
	perfProfileLast time.Time
)

func perfSetLast(s perfSample) {
	perfMu.Lock()
	perfLastSample = s
	perfMu.Unlock()
}

// startPerfWatch запускає фоновий збір доказів про фризи й стрибки пам'яті.
func (a *App) startPerfWatch() {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		defer crashguard.Recover("startPerfWatch")
		tk := time.NewTicker(perfTick)
		defer tk.Stop()
		var (
			ring                 []perfSample
			tree                 uint64
			n                    int
			lastSpike, lastStall time.Time
			prev                 = time.Now()
		)
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
			}
			now := time.Now()
			gap := now.Sub(prev)
			prev = now
			if n%perfTreeEvery == 0 {
				tree, _ = procmetrics.TreeMemory(os.Getpid())
			}
			n++
			s := perfTake(tree)
			perfSetLast(s)

			if gap >= perfSleepGap {
				ring = nil
			}
			if len(ring) > 0 {
				if late := gap - perfTick; late >= perfStallLate && gap < perfSleepGap && now.Sub(lastStall) >= perfStallCooldown {
					lastStall = now
					perfReportStall(gap, late, ring[len(ring)-1], s)
				}
			}
			ring = append(ring, s)
			cut := now.Add(-perfSpikeWindow)
			for len(ring) > 1 && ring[0].at.Before(cut) {
				ring = ring[1:]
			}

			base := ring[0]
			for _, r := range ring {
				if r.cur < base.cur {
					base = r
				}
			}
			treeBase := uint64(0)
			for _, r := range ring {
				if r.tree > 0 && (treeBase == 0 || r.tree < treeBase) {
					treeBase = r.tree
				}
			}
			procGrew := s.cur > base.cur && s.cur-base.cur >= perfSpikeBytes
			treeGrew := treeBase > 0 && s.tree > treeBase && s.tree-treeBase >= perfSpikeBytes
			if (procGrew || treeGrew) && now.Sub(lastSpike) >= perfSpikeCooldown {
				lastSpike = now
				a.perfReportSpike(base, treeBase, s)
			}
		}
	}()
}

func (a *App) perfReportSpike(base perfSample, treeBase uint64, cur perfSample) {
	span := cur.at.Sub(base.at).Seconds()
	procDelta := perfDeltaMB(cur.cur, base.cur)
	heapDelta := perfDeltaMB(cur.heap, base.heap)
	nativeDelta := 0.0
	if cur.private > 0 && base.private > 0 {
		nativeDelta = perfDeltaMB(cur.private-min(cur.private, cur.goTotal), base.private-min(base.private, base.goTotal))
	}
	treeDelta := 0.0
	if treeBase > 0 {
		treeDelta = perfDeltaMB(cur.tree, treeBase)
	}

	launchlog.Warn("perf", "стрибок пам'яті за %.0f с: процес %+.0f МБ (%.0f → %.0f МБ), з WebView2 %+.0f МБ (%.0f МБ зараз)",
		span, procDelta, perfMB(base.cur), perfMB(cur.cur), treeDelta, perfMB(cur.tree))
	launchlog.Warn("perf", "  Go-купа %+.1f МБ, пам'ять Go від ОС %+.1f МБ, стеки %+.1f МБ, поза Go %+.1f МБ, горутин %d → %d, GC +%d",
		heapDelta, perfDeltaMB(cur.goTotal, base.goTotal), perfDeltaMB(cur.stacks, base.stacks), nativeDelta,
		base.gor, cur.gor, cur.numGC-base.numGC)

	switch {
	case heapDelta >= 0.6*procDelta && heapDelta >= 20:
		launchlog.Warn("perf", "  висновок: приріст у Go-купі (живі об'єкти)")
	case nativeDelta >= 0.6*procDelta && nativeDelta >= 20:
		launchlog.Warn("perf", "  висновок: приріст поза Go (нативні бібліотеки, оболонка, cgo)")
	case treeDelta-procDelta >= 0.6*treeDelta && treeDelta >= 50:
		launchlog.Warn("perf", "  висновок: ріст у дочірніх процесах (WebView2), а не в самому лаунчері")
	default:
		launchlog.Warn("perf", "  висновок: приріст змішаний, див. розподіл вище")
	}

	perfLogCalls(base.at)
	perfLogGoroutines()

	perfMu.Lock()
	canProfile := time.Since(perfProfileLast) >= perfProfileEvery
	if canProfile && cur.heap > base.heap && cur.heap-base.heap >= perfHeapGrowth {
		perfProfileLast = time.Now()
	} else {
		canProfile = false
	}
	perfMu.Unlock()
	if canProfile {
		if path := a.writeHeapProfile(); path != "" {
			launchlog.Warn("perf", "  знімок купи: %s (go tool pprof -sample_index=inuse_space)", path)
		}
	}
}

func perfReportStall(gap, late time.Duration, prev, cur perfSample) {
	gcPause := time.Duration(cur.pauseNs - prev.pauseNs)
	launchlog.Warn("perf", "лаунчер не виконувався ~%d мс (тік мав прийти за %d мс, прийшов за %d мс)",
		late.Milliseconds(), perfTick.Milliseconds(), gap.Milliseconds())
	launchlog.Warn("perf", "  GC за цей час: %d циклів, паузи разом %d мс; пам'ять процесу %.0f МБ, Go-купа %.1f МБ, горутин %d",
		cur.numGC-prev.numGC, gcPause.Milliseconds(), perfMB(cur.cur), perfMB(cur.heap), cur.gor)
	if gcPause >= late/2 {
		launchlog.Warn("perf", "  висновок: затримку спричинили паузи збирача сміття")
	} else {
		launchlog.Warn("perf", "  висновок: GC не пояснює затримку — процес не отримував процесор (навантаження ОС чи інших програм) або був заблокований")
	}
	perfLogCalls(prev.at)
	perfLogGoroutines()
}

// ReportUIStall — фронтенд повідомляє про фриз головного потоку інтерфейсу; пишеться лише в лог.
func (a *App) ReportUIStall(kind string, durationMs int) {
	switch kind {
	case "longtask", "loop":
	default:
		kind = "?"
	}
	if durationMs < 0 {
		durationMs = 0
	}
	if durationMs > 600000 {
		durationMs = 600000
	}
	perfMu.Lock()
	if time.Since(perfUILast) < perfUIReportGap {
		perfMu.Unlock()
		return
	}
	perfUILast = time.Now()
	s := perfLastSample
	perfMu.Unlock()

	dur := time.Duration(durationMs) * time.Millisecond
	launchlog.Warn("perf", "інтерфейс завис на %d мс (%s)", durationMs, kind)
	if !s.at.IsZero() {
		launchlog.Warn("perf", "  пам'ять процесу %.0f МБ (з WebView2 %.0f МБ), Go-купа %.1f МБ, горутин %d",
			perfMB(s.cur), perfMB(s.tree), perfMB(s.heap), s.gor)
	}
	since := time.Now().Add(-dur - time.Second)
	if len(perfCallLines(since)) == 0 {
		launchlog.Warn("perf", "  виклики до бекенду в цей час не виконувались — навантаження в самому інтерфейсі (JS чи малювання)")
		return
	}
	perfLogCalls(since)
}
