package benchmark

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"tubes-aka/internal/algorithm"
	"tubes-aka/internal/dataset"
)

const MaxAllowedSize = 200000

// PresetStandard and PresetPowerOfTwo define the two required input-size presets.
var (
	PresetStandard   = []int{10, 50, 100, 500, 1000, 2500, 5000, 10000, 20000, 40000}
	PresetPowerOfTwo = []int{16, 64, 256, 1024, 2048, 4096, 8192, 16384, 32768}
)

// Config specifies the user-selected experiment parameters.
type Config struct {
	Algorithm string `json:"algorithm"` // "iterative" | "recursive" | "both"
	SortBy    string `json:"sort_by"`   // "delivery_time" | "distance_km"
	Mode      string `json:"mode"`      // "batch" | "single"
	Scenario  string `json:"scenario"`  // "best" | "average" | "worst" | "all"
	Sizes     []int  `json:"sizes"`
}

// AlgoMetrics stores timing and instrumented complexity measurements for one algorithm variant.
type AlgoMetrics struct {
	Repetitions   int     `json:"repetitions"`
	AvgNs         float64 `json:"avg_ns"`
	MedianNs      float64 `json:"median_ns"`
	MinNs         int64   `json:"min_ns"`
	AvgUs         float64 `json:"avg_us"`
	MedianUs      float64 `json:"median_us"`
	AvgMs         float64 `json:"avg_ms"`
	MedianMs      float64 `json:"median_ms"`
	Comparisons   int64   `json:"comparisons"`
	Writes        int64   `json:"writes"`
	MaxStackDepth int     `json:"max_stack_depth"`
	MergeCalls    int64   `json:"merge_calls"`
	SortedValid   bool    `json:"sorted_valid"`
}

// PointResult represents one row in the comparison table for a specific (n, scenario) pair.
type PointResult struct {
	N                  int          `json:"n"`
	Scenario           string       `json:"scenario"`
	SortBy             string       `json:"sort_by"`
	Iterative          *AlgoMetrics `json:"iterative,omitempty"`
	Recursive          *AlgoMetrics `json:"recursive,omitempty"`
	SpeedupRatio       float64      `json:"speedup_ratio"` // RecursiveAvgNs / IterativeAvgNs (>1 means Iterative is faster)
	FasterVariant      string       `json:"faster_variant"`
	TheoreticalCn      float64      `json:"theoretical_cn"`
	TheoreticalBestCn  float64      `json:"theoretical_best_cn"`
	TheoreticalWorstCn float64      `json:"theoretical_worst_cn"`
	TheoreticalFormula string       `json:"theoretical_formula"`
	OutputMatch        bool         `json:"output_match"`
}

// RankedRecord holds a sorted delivery record with its 1-based rank for preview inspection.
type RankedRecord struct {
	Rank int `json:"rank"`
	algorithm.DeliveryRecord
}

// PreviewData exposes the top 10 fastest/nearest and top 10 slowest/farthest records.
type PreviewData struct {
	SortBy      string         `json:"sort_by"`
	TotalSorted int            `json:"total_sorted"`
	OutputMatch bool           `json:"output_match"`
	TopAsc      []RankedRecord `json:"top_asc"`
	TopDesc     []RankedRecord `json:"top_desc"`
}

// SummaryKPI aggregates high-level dashboard metrics across all executed points.
type SummaryKPI struct {
	AvgSpeedupRatio     float64 `json:"avg_speedup_ratio"`
	MaxNTested          int     `json:"max_n_tested"`
	FastestAtMaxNUs     float64 `json:"fastest_at_max_n_us"`
	FastestAtMaxNMs     float64 `json:"fastest_at_max_n_ms"`
	FastestAtMaxNLabel  string  `json:"fastest_at_max_n_label"`
	AvgCnAccuracyPct    float64 `json:"avg_cn_accuracy_pct"`
	AllOutputsMatch     bool    `json:"all_outputs_match"`
	TotalPoints         int     `json:"total_points"`
	MaxIterativeDepth   int     `json:"max_iterative_depth"`
	MaxRecursiveDepth   int     `json:"max_recursive_depth"`
	TotalDurationMs     float64 `json:"total_duration_ms"`
}

// Report represents a complete experiment execution payload.
type Report struct {
	GeneratedAt  string               `json:"generated_at"`
	Config       Config               `json:"config"`
	DatasetAudit dataset.AuditSummary `json:"dataset_audit"`
	Summary      SummaryKPI           `json:"summary"`
	Results      []PointResult        `json:"results"`
	Preview      PreviewData          `json:"preview"`
	Presets      map[string]*SuiteSet `json:"presets,omitempty"`
}

// SuiteSet stores pre-computed results for a named preset across Best, Average, and Worst cases.
type SuiteSet struct {
	Name    string        `json:"name"`
	Sizes   []int         `json:"sizes"`
	SortBy  string        `json:"sort_by"`
	Summary SummaryKPI    `json:"summary"`
	Results []PointResult `json:"results"`
}

// ProgressEvent is emitted after each (scenario, n) point during streaming execution.
type ProgressEvent struct {
	Completed int         `json:"completed"`
	Total     int         `json:"total"`
	CurrentN  int         `json:"current_n"`
	Scenario  string      `json:"scenario"`
	Point     PointResult `json:"point"`
}

// RepetitionsForSize implements the automatic anti-bias repetition schedule:
// 30x for n <= 100, 15x for n <= 1000, and 7x for n > 1000.
func RepetitionsForSize(n int) int {
	if n <= 100 {
		return 30
	}
	if n <= 1000 {
		return 15
	}
	return 7
}

// NormalizeConfig validates and normalizes incoming benchmark parameters.
func NormalizeConfig(cfg Config, maxDatasetRows int) Config {
	switch cfg.Algorithm {
	case "iterative", "recursive", "both":
	default:
		cfg.Algorithm = "both"
	}

	cfg.SortBy = string(algorithm.NormalizeSortKey(cfg.SortBy))

	switch cfg.Mode {
	case "single", "batch":
	default:
		cfg.Mode = "batch"
	}

	switch cfg.Scenario {
	case "best", "average", "worst", "all":
	default:
		cfg.Scenario = "all"
	}

	cleaned := make([]int, 0, len(cfg.Sizes))
	seen := make(map[int]bool, len(cfg.Sizes))
	for _, s := range cfg.Sizes {
		if s < 1 {
			continue
		}
		if s > MaxAllowedSize {
			s = MaxAllowedSize
		}
		if !seen[s] {
			seen[s] = true
			cleaned = append(cleaned, s)
		}
	}
	if len(cleaned) == 0 {
		if cfg.Mode == "single" {
			defN := 10000
			if maxDatasetRows > 0 && maxDatasetRows < defN {
				defN = maxDatasetRows
			}
			cleaned = []int{defN}
		} else {
			cleaned = append(cleaned, PresetStandard...)
		}
	}
	sortIntsInsertion(cleaned)
	if cfg.Mode == "single" && len(cleaned) > 1 {
		cleaned = cleaned[:1]
	}
	cfg.Sizes = cleaned
	return cfg
}

func sortIntsInsertion(a []int) {
	for i := 1; i < len(a); i++ {
		v := a[i]
		j := i - 1
		for j >= 0 && a[j] > v {
			a[j+1] = a[j]
			j--
		}
		a[j+1] = v
	}
}

// TheoreticalBest returns 1/2 * n * log2(n).
func TheoreticalBest(n int) float64 {
	if n <= 1 {
		return 0
	}
	fn := float64(n)
	return 0.5 * fn * math.Log2(fn)
}

// TheoreticalWorst returns n * log2(n) - n + 1.
func TheoreticalWorst(n int) float64 {
	if n <= 1 {
		return 0
	}
	fn := float64(n)
	return fn*math.Log2(fn) - fn + 1.0
}

// TheoreticalAverage computes the expected number of Merge Sort comparisons on a random permutation:
// E(n) = E(ceil(n/2)) + E(floor(n/2)) + n - L/(R+1) - R/(L+1), asymptotically n*log2(n) - 1.2645*n.
func TheoreticalAverage(n int) float64 {
	memo := make(map[int]float64, 32)
	var calc func(int) float64
	calc = func(m int) float64 {
		if m <= 1 {
			return 0
		}
		if v, ok := memo[m]; ok {
			return v
		}
		left := (m + 1) / 2
		right := m / 2
		fl := float64(left)
		fr := float64(right)
		res := calc(left) + calc(right) + float64(m) - fl/(fr+1.0) - fr/(fl+1.0)
		memo[m] = res
		return res
	}
	return calc(n)
}

func theoreticalForScenario(n int, scenario dataset.Scenario) (float64, string) {
	switch scenario {
	case dataset.ScenarioBest:
		return TheoreticalBest(n), "0.5 * n * log2(n)"
	case dataset.ScenarioWorst:
		return TheoreticalWorst(n), "n * log2(n) - n + 1"
	default:
		return TheoreticalAverage(n), "n * log2(n) - 1.2645n"
	}
}

// subBatchCountForSize determines how many pre-cloned independent copies are sorted per
// timed sample so sub-millisecond inputs (n < 40000) exceed the Windows OS timer tick
// (~0.5 ms) without introducing any copy overhead inside the [start, time.Since] window.
func subBatchCountForSize(n int) int {
	if n <= 0 {
		return 1
	}
	b := 40000 / n
	if b < 1 {
		return 1
	}
	if b > 2500 {
		return 2500
	}
	return b
}

func sortFloat64sInsertion(a []float64) {
	for i := 1; i < len(a); i++ {
		v := a[i]
		j := i - 1
		for j >= 0 && a[j] > v {
			a[j+1] = a[j]
			j--
		}
		a[j+1] = v
	}
}

func measureAlgorithm(
	baseInput []algorithm.DeliveryRecord,
	key algorithm.SortKey,
	pureFn func([]algorithm.DeliveryRecord, algorithm.SortKey),
	instFn func([]algorithm.DeliveryRecord, algorithm.SortKey) algorithm.SortStats,
) (*AlgoMetrics, []algorithm.DeliveryRecord) {
	n := len(baseInput)
	reps := RepetitionsForSize(n)
	subBatch := subBatchCountForSize(n)

	// Phase 1: Pure Timing (1x warm-up + reps timed iterations, fresh copies + runtime.GC() before each)
	warmup := algorithm.CloneRecords(baseInput)
	pureFn(warmup, key)

	samples := make([]float64, reps)
	var sumNs float64
	batches := make([][]algorithm.DeliveryRecord, subBatch)

	for r := 0; r < reps; r++ {
		for b := 0; b < subBatch; b++ {
			batches[b] = algorithm.CloneRecords(baseInput)
		}
		runtime.GC()
		start := time.Now()
		for b := 0; b < subBatch; b++ {
			pureFn(batches[b], key)
		}
		elapsedPerRunNs := float64(time.Since(start).Nanoseconds()) / float64(subBatch)
		samples[r] = elapsedPerRunNs
		sumNs += elapsedPerRunNs
	}

	sortFloat64sInsertion(samples)
	avgNs := sumNs / float64(reps)
	var medianNs float64
	if reps%2 == 1 {
		medianNs = samples[reps/2]
	} else {
		medianNs = (samples[reps/2-1] + samples[reps/2]) / 2.0
	}
	minNs := int64(math.Round(samples[0]))

	// Phase 2: Separate Instrumented Pass (1x) to record exact C(n), writes, and call stack depth
	instSlice := algorithm.CloneRecords(baseInput)
	stats := instFn(instSlice, key)
	valid := algorithm.IsSorted(instSlice, key)

	metrics := &AlgoMetrics{
		Repetitions:   reps,
		AvgNs:         avgNs,
		MedianNs:      medianNs,
		MinNs:         minNs,
		AvgUs:         avgNs / 1e3,
		MedianUs:      medianNs / 1e3,
		AvgMs:         avgNs / 1e6,
		MedianMs:      medianNs / 1e6,
		Comparisons:   stats.Comparisons,
		Writes:        stats.Writes,
		MaxStackDepth: stats.MaxStackDepth,
		MergeCalls:    stats.MergeCalls,
		SortedValid:   valid,
	}
	return metrics, instSlice
}

// Run executes the configured benchmark suite and optionally emits step-by-step progress callbacks.
func Run(ds *dataset.Dataset, rawCfg Config, onProgress func(ProgressEvent)) *Report {
	started := time.Now()
	cfg := NormalizeConfig(rawCfg, len(ds.Records))
	key := algorithm.NormalizeSortKey(cfg.SortBy)

	var scenarios []dataset.Scenario
	switch cfg.Scenario {
	case "best":
		scenarios = []dataset.Scenario{dataset.ScenarioBest}
	case "average":
		scenarios = []dataset.Scenario{dataset.ScenarioAverage}
	case "worst":
		scenarios = []dataset.Scenario{dataset.ScenarioWorst}
	default:
		scenarios = []dataset.Scenario{dataset.ScenarioBest, dataset.ScenarioAverage, dataset.ScenarioWorst}
	}

	totalSteps := len(scenarios) * len(cfg.Sizes)
	results := make([]PointResult, 0, totalSteps)
	completed := 0

	for _, sc := range scenarios {
		for _, n := range cfg.Sizes {
			baseInput := ds.BuildScenarioSlice(n, sc, key)
			theoCn, formula := theoreticalForScenario(n, sc)

			pt := PointResult{
				N:                  n,
				Scenario:           string(sc),
				SortBy:             string(key),
				TheoreticalCn:      theoCn,
				TheoreticalBestCn:  TheoreticalBest(n),
				TheoreticalWorstCn: TheoreticalWorst(n),
				TheoreticalFormula: formula,
			}

			var iterOut, recOut []algorithm.DeliveryRecord

			if cfg.Algorithm == "iterative" || cfg.Algorithm == "both" {
				pt.Iterative, iterOut = measureAlgorithm(
					baseInput,
					key,
					algorithm.MergeSortIterative,
					algorithm.MergeSortIterativeInstrumented,
				)
			}
			if cfg.Algorithm == "recursive" || cfg.Algorithm == "both" {
				pt.Recursive, recOut = measureAlgorithm(
					baseInput,
					key,
					algorithm.MergeSortRecursive,
					algorithm.MergeSortRecursiveInstrumented,
				)
			}

			switch cfg.Algorithm {
			case "both":
				pt.OutputMatch = pt.Iterative.SortedValid && pt.Recursive.SortedValid && algorithm.EqualOutputs(iterOut, recOut)
				if pt.Iterative.AvgNs > 0 {
					pt.SpeedupRatio = pt.Recursive.AvgNs / pt.Iterative.AvgNs
				} else if pt.Recursive.AvgNs == 0 {
					pt.SpeedupRatio = 1.0
				}
				if pt.Iterative.AvgNs < pt.Recursive.AvgNs {
					pt.FasterVariant = "iterative"
				} else if pt.Recursive.AvgNs < pt.Iterative.AvgNs {
					pt.FasterVariant = "recursive"
				} else {
					pt.FasterVariant = "tie"
				}
			case "iterative":
				pt.OutputMatch = pt.Iterative.SortedValid
				pt.FasterVariant = "iterative"
			case "recursive":
				pt.OutputMatch = pt.Recursive.SortedValid
				pt.FasterVariant = "recursive"
			}

			results = append(results, pt)
			completed++
			if onProgress != nil {
				onProgress(ProgressEvent{
					Completed: completed,
					Total:     totalSteps,
					CurrentN:  n,
					Scenario:  string(sc),
					Point:     pt,
				})
			}
		}
	}

	totalDurationMs := float64(time.Since(started).Nanoseconds()) / 1e6
	summary := buildSummary(results, totalDurationMs)

	previewN := len(ds.Records)
	if len(cfg.Sizes) > 0 && cfg.Mode == "single" {
		previewN = cfg.Sizes[len(cfg.Sizes)-1]
	}
	preview := BuildPreview(ds, previewN, key)

	return &Report{
		GeneratedAt:  time.Now().Format(time.RFC3339),
		Config:       cfg,
		DatasetAudit: ds.Audit,
		Summary:      summary,
		Results:      results,
		Preview:      preview,
	}
}

func buildSummary(results []PointResult, totalDurationMs float64) SummaryKPI {
	kpi := SummaryKPI{
		AllOutputsMatch: len(results) > 0,
		TotalPoints:     len(results),
		TotalDurationMs: totalDurationMs,
	}
	if len(results) == 0 {
		return kpi
	}

	var sumSpeedup float64
	var countSpeedup int
	var sumAcc float64
	var countAcc int

	maxN := 0
	for _, r := range results {
		if r.N > maxN {
			maxN = r.N
		}
		if !r.OutputMatch {
			kpi.AllOutputsMatch = false
		}
		if r.Iterative != nil && r.Iterative.MaxStackDepth > kpi.MaxIterativeDepth {
			kpi.MaxIterativeDepth = r.Iterative.MaxStackDepth
		}
		if r.Recursive != nil && r.Recursive.MaxStackDepth > kpi.MaxRecursiveDepth {
			kpi.MaxRecursiveDepth = r.Recursive.MaxStackDepth
		}
		if r.SpeedupRatio > 0 {
			sumSpeedup += r.SpeedupRatio
			countSpeedup++
		}
		if r.TheoreticalCn > 0 {
			emp := float64(0)
			if r.Recursive != nil {
				emp = float64(r.Recursive.Comparisons)
			} else if r.Iterative != nil {
				emp = float64(r.Iterative.Comparisons)
			}
			if emp > 0 {
				dev := math.Abs(emp-r.TheoreticalCn) / r.TheoreticalCn
				acc := math.Max(0, (1.0-dev)*100.0)
				sumAcc += acc
				countAcc++
			}
		}
	}

	kpi.MaxNTested = maxN
	if countSpeedup > 0 {
		kpi.AvgSpeedupRatio = sumSpeedup / float64(countSpeedup)
	}
	if countAcc > 0 {
		kpi.AvgCnAccuracyPct = sumAcc / float64(countAcc)
	}

	bestNsAtMax := math.MaxFloat64
	bestLabel := ""
	for _, r := range results {
		if r.N != maxN {
			continue
		}
		if r.Iterative != nil && r.Iterative.AvgNs < bestNsAtMax {
			bestNsAtMax = r.Iterative.AvgNs
			bestLabel = fmt.Sprintf("Iteratif · %s", r.Scenario)
		}
		if r.Recursive != nil && r.Recursive.AvgNs < bestNsAtMax {
			bestNsAtMax = r.Recursive.AvgNs
			bestLabel = fmt.Sprintf("Rekursif · %s", r.Scenario)
		}
	}
	if bestNsAtMax < math.MaxFloat64 {
		kpi.FastestAtMaxNUs = bestNsAtMax / 1e3
		kpi.FastestAtMaxNMs = bestNsAtMax / 1e6
		kpi.FastestAtMaxNLabel = bestLabel
	}

	return kpi
}

// BuildPreview sorts n records with both Merge Sort variants and extracts the 10 fastest/nearest
// and 10 slowest/farthest delivery records.
func BuildPreview(ds *dataset.Dataset, n int, key algorithm.SortKey) PreviewData {
	if n <= 0 || n > len(ds.Records) {
		n = len(ds.Records)
	}
	iterSlice := ds.SampleSlice(n)
	recSlice := algorithm.CloneRecords(iterSlice)

	algorithm.MergeSortIterative(iterSlice, key)
	algorithm.MergeSortRecursive(recSlice, key)

	match := algorithm.IsSorted(iterSlice, key) && algorithm.EqualOutputs(iterSlice, recSlice)

	limit := 10
	if len(iterSlice) < limit {
		limit = len(iterSlice)
	}

	topAsc := make([]RankedRecord, 0, limit)
	for i := 0; i < limit; i++ {
		topAsc = append(topAsc, RankedRecord{
			Rank:           i + 1,
			DeliveryRecord: iterSlice[i],
		})
	}

	topDesc := make([]RankedRecord, 0, limit)
	for i := 0; i < limit; i++ {
		idx := len(iterSlice) - 1 - i
		topDesc = append(topDesc, RankedRecord{
			Rank:           idx + 1,
			DeliveryRecord: iterSlice[idx],
		})
	}

	return PreviewData{
		SortBy:      string(key),
		TotalSorted: len(iterSlice),
		OutputMatch: match,
		TopAsc:      topAsc,
		TopDesc:     topDesc,
	}
}

// RunFullCLISuite executes both Preset Standar and Preset Pangkat 2 across Best, Average, and Worst
// cases so Dataset/benchmark_results.json contains complete empirical data for all presets.
func RunFullCLISuite(ds *dataset.Dataset, sortBy string) *Report {
	key := string(algorithm.NormalizeSortKey(sortBy))

	stdReport := Run(ds, Config{
		Algorithm: "both",
		SortBy:    key,
		Mode:      "batch",
		Scenario:  "all",
		Sizes:     PresetStandard,
	}, nil)

	pow2Report := Run(ds, Config{
		Algorithm: "both",
		SortBy:    key,
		Mode:      "batch",
		Scenario:  "all",
		Sizes:     PresetPowerOfTwo,
	}, nil)

	stdReport.Presets = map[string]*SuiteSet{
		"standard": {
			Name:    "Preset Standar (10 .. 40.000)",
			Sizes:   PresetStandard,
			SortBy:  key,
			Summary: stdReport.Summary,
			Results: stdReport.Results,
		},
		"power_of_two": {
			Name:    "Preset Pangkat 2 (16 .. 32.768)",
			Sizes:   PresetPowerOfTwo,
			SortBy:  key,
			Summary: pow2Report.Summary,
			Results: pow2Report.Results,
		},
	}
	return stdReport
}

// SaveReportJSON writes the benchmark report atomically to disk as formatted JSON.
func SaveReportJSON(path string, report *Report) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o644); err == nil {
		if renameErr := os.Rename(tmpPath, path); renameErr == nil {
			return nil
		}
		_ = os.Remove(tmpPath)
	}
	return os.WriteFile(path, data, 0o644)
}

// LoadReportJSON loads an existing benchmark report from disk if available.
func LoadReportJSON(path string) (*Report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, err
	}
	return &report, nil
}
