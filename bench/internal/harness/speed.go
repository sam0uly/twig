package harness

import (
	"sort"
	"testing"
	"time"
)

// SpeedRow is one file's timing and allocation result per engine. Times are
// nanoseconds per line; allocations are heap allocations per line, measured
// with testing.AllocsPerRun.
type SpeedRow struct {
	Suite string               `json:"suite"`
	File  string               `json:"file"`
	Lines int                  `json:"lines"`
	Bytes int                  `json:"bytes"`
	NS    [EngineCount]float64 `json:"ns_per_line"`
	Alloc [EngineCount]float64 `json:"allocs_per_line"`
	Known [EngineCount]bool    `json:"known"`
}

// MeasureMedian times fn, calibrating a batch iteration count for targetDur
// and returning the median nanoseconds per unit returned by fn over runs
// samples. Median of an odd number of samples is used; an even number averages
// the two middle samples.
func MeasureMedian(runs int, targetDur time.Duration, fn func() int) float64 {
	if runs < 1 {
		runs = 1
	}
	if targetDur <= 0 {
		targetDur = 100 * time.Millisecond
	}
	// Calibrate batch size until one batch takes at least 25ms.
	iters := 1
	for {
		start := time.Now()
		for range iters {
			fn()
		}
		dt := time.Since(start)
		if dt >= 25*time.Millisecond || iters >= 1<<20 {
			if dt > 0 {
				iters = max(1, int(float64(iters)*float64(targetDur)/float64(dt)))
			}
			break
		}
		iters *= 4
	}
	samples := make([]float64, runs)
	for r := range runs {
		start := time.Now()
		total := 0
		for range iters {
			total += fn()
		}
		dt := time.Since(start)
		if total > 0 {
			samples[r] = float64(dt.Nanoseconds()) / float64(total)
		}
	}
	sort.Float64s(samples)
	if runs%2 == 0 {
		return (samples[runs/2-1] + samples[runs/2]) / 2
	}
	return samples[runs/2]
}

// AllocsPerLine returns steady-state heap allocations per line for fn.
func AllocsPerLine(fn func() int) float64 {
	n := 0
	allocs := testing.AllocsPerRun(10, func() {
		n = fn()
	})
	if n == 0 {
		return 0
	}
	return allocs / float64(n)
}

// SpeedReport is the output of a speed run.
type SpeedReport struct {
	Rows []SpeedRow `json:"rows"`
	// GeometricMeanRatio[e] is the geometric mean of crayon/engine ns-per-line
	// over files where both engines know the language. Ratio > 1 means crayon
	// is faster; it is 0 for the crayon column itself and when no overlap exists.
	GeometricMeanRatio [EngineCount]float64 `json:"geomean_crayon_over_engine"`
	OverlapFiles       [EngineCount]int     `json:"overlap_files"`
}

// RunSpeed measures every engine over files. warmup calls each tokenizer once
// per file before timing so lazy tables and caches are initialized.
func RunSpeed(files []File, runs int, targetDur time.Duration) SpeedReport {
	rep := SpeedReport{}
	ratioLogs := [EngineCount][]float64{}
	for i := range files {
		f := &files[i]
		row := SpeedRow{
			Suite: f.Suite,
			File:  f.Name,
			Lines: len(f.Lines),
			Bytes: len(f.Src),
		}
		for e := 0; e < EngineCount; e++ {
			fn, ok := Tokenizer(e, f)
			if !ok {
				continue
			}
			row.Known[e] = true
			fn() // warm up
			row.Alloc[e] = AllocsPerLine(fn)
			row.NS[e] = MeasureMedian(runs, targetDur, fn)
		}
		for e := 1; e < EngineCount; e++ {
			if row.Known[EngineCrayon] && row.Known[e] && row.NS[e] > 0 && row.NS[EngineCrayon] > 0 {
				ratioLogs[e] = append(ratioLogs[e], row.NS[e]/row.NS[EngineCrayon])
			}
		}
		rep.Rows = append(rep.Rows, row)
	}
	for e := 1; e < EngineCount; e++ {
		rep.OverlapFiles[e] = len(ratioLogs[e])
		if len(ratioLogs[e]) > 0 {
			sum := 0.0
			for _, r := range ratioLogs[e] {
				sum += logRatio(r)
			}
			rep.GeometricMeanRatio[e] = expFloat(sum / float64(len(ratioLogs[e])))
		}
	}
	return rep
}
