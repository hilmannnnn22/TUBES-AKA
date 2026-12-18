package algorithm

// SortKey defines the sorting criterion for Amazon Delivery records.
type SortKey string

const (
	KeyDeliveryTime SortKey = "delivery_time"
	KeyDistanceKm   SortKey = "distance_km"
)

// NormalizeSortKey returns a validated SortKey, defaulting to KeyDeliveryTime.
func NormalizeSortKey(raw string) SortKey {
	if SortKey(raw) == KeyDistanceKm {
		return KeyDistanceKm
	}
	return KeyDeliveryTime
}

// DeliveryRecord represents a cleaned logistics delivery entry from the Amazon Delivery dataset.
type DeliveryRecord struct {
	OrderID      string  `json:"order_id"`
	Category     string  `json:"category"`
	Area         string  `json:"area"`
	Traffic      string  `json:"traffic"`
	Vehicle      string  `json:"vehicle"`
	Weather      string  `json:"weather,omitempty"`
	DeliveryTime float64 `json:"delivery_time"`
	DistanceKm   float64 `json:"distance_km"`
}

// SortStats stores exact empirical complexity metrics collected during the instrumented pass.
type SortStats struct {
	Comparisons   int64 `json:"comparisons"`
	Writes        int64 `json:"writes"`
	MaxStackDepth int   `json:"max_stack_depth"`
	MergeCalls    int64 `json:"merge_calls"`
}

func recordKey(r DeliveryRecord, byDistance bool) float64 {
	if byDistance {
		return r.DistanceKm
	}
	return r.DeliveryTime
}

// CloneRecords creates an independent shallow copy of a DeliveryRecord slice.
func CloneRecords(src []DeliveryRecord) []DeliveryRecord {
	if src == nil {
		return nil
	}
	dst := make([]DeliveryRecord, len(src))
	copy(dst, src)
	return dst
}

// MergeSortIterative sorts arr ascending in-place using Bottom-Up Iterative Merge Sort.
// Pure implementation without instrumentation counters for unbiased nanosecond benchmarking.
// Complexity: Time Theta(n log n), Auxiliary Space O(n), Stable Sort.
func MergeSortIterative(arr []DeliveryRecord, key SortKey) {
	n := len(arr)
	if n <= 1 {
		return
	}
	aux := make([]DeliveryRecord, n)
	byDistance := key == KeyDistanceKm

	for width := 1; width < n; width *= 2 {
		for left := 0; left < n-width; left += 2 * width {
			mid := left + width - 1
			right := left + 2*width - 1
			if right >= n {
				right = n - 1
			}
			mergePure(arr, aux, left, mid, right, byDistance)
		}
	}
}

// MergeSortRecursive sorts arr ascending in-place using Top-Down Recursive Merge Sort.
// Pure implementation without instrumentation counters for unbiased nanosecond benchmarking.
// Complexity: Time Theta(n log n), Auxiliary Space O(n) + Stack O(log n), Stable Sort.
func MergeSortRecursive(arr []DeliveryRecord, key SortKey) {
	n := len(arr)
	if n <= 1 {
		return
	}
	aux := make([]DeliveryRecord, n)
	byDistance := key == KeyDistanceKm
	sortRecursivePure(arr, aux, 0, n-1, byDistance)
}

func sortRecursivePure(arr, aux []DeliveryRecord, left, right int, byDistance bool) {
	if left >= right {
		return
	}
	mid := left + (right-left)/2
	sortRecursivePure(arr, aux, left, mid, byDistance)
	sortRecursivePure(arr, aux, mid+1, right, byDistance)
	mergePure(arr, aux, left, mid, right, byDistance)
}

func mergePure(arr, aux []DeliveryRecord, left, mid, right int, byDistance bool) {
	for k := left; k <= right; k++ {
		aux[k] = arr[k]
	}

	i := left
	j := mid + 1
	for k := left; k <= right; k++ {
		if i > mid {
			arr[k] = aux[j]
			j++
		} else if j > right {
			arr[k] = aux[i]
			i++
		} else if recordKey(aux[i], byDistance) <= recordKey(aux[j], byDistance) {
			// Using <= preserves original relative order of equal keys (stable sort).
			arr[k] = aux[i]
			i++
		} else {
			arr[k] = aux[j]
			j++
		}
	}
}

// MergeSortIterativeInstrumented executes Bottom-Up Merge Sort while recording exact
// key comparison count C(n), element write count, and call stack depth (1).
func MergeSortIterativeInstrumented(arr []DeliveryRecord, key SortKey) SortStats {
	stats := SortStats{MaxStackDepth: 1}
	n := len(arr)
	if n <= 1 {
		return stats
	}
	aux := make([]DeliveryRecord, n)
	byDistance := key == KeyDistanceKm

	for width := 1; width < n; width *= 2 {
		for left := 0; left < n-width; left += 2 * width {
			mid := left + width - 1
			right := left + 2*width - 1
			if right >= n {
				right = n - 1
			}
			mergeInstrumented(arr, aux, left, mid, right, byDistance, &stats)
		}
	}
	return stats
}

// MergeSortRecursiveInstrumented executes Top-Down Merge Sort while recording exact
// key comparison count C(n), element write count, and maximum recursion stack depth.
func MergeSortRecursiveInstrumented(arr []DeliveryRecord, key SortKey) SortStats {
	stats := SortStats{MaxStackDepth: 1}
	n := len(arr)
	if n <= 1 {
		return stats
	}
	aux := make([]DeliveryRecord, n)
	byDistance := key == KeyDistanceKm
	sortRecursiveInstrumented(arr, aux, 0, n-1, 1, byDistance, &stats)
	return stats
}

func sortRecursiveInstrumented(arr, aux []DeliveryRecord, left, right, depth int, byDistance bool, stats *SortStats) {
	if depth > stats.MaxStackDepth {
		stats.MaxStackDepth = depth
	}
	if left >= right {
		return
	}
	mid := left + (right-left)/2
	sortRecursiveInstrumented(arr, aux, left, mid, depth+1, byDistance, stats)
	sortRecursiveInstrumented(arr, aux, mid+1, right, depth+1, byDistance, stats)
	mergeInstrumented(arr, aux, left, mid, right, byDistance, stats)
}

func mergeInstrumented(arr, aux []DeliveryRecord, left, mid, right int, byDistance bool, stats *SortStats) {
	stats.MergeCalls++
	for k := left; k <= right; k++ {
		aux[k] = arr[k]
		stats.Writes++
	}

	i := left
	j := mid + 1
	for k := left; k <= right; k++ {
		if i > mid {
			arr[k] = aux[j]
			j++
			stats.Writes++
		} else if j > right {
			arr[k] = aux[i]
			i++
			stats.Writes++
		} else {
			stats.Comparisons++
			if recordKey(aux[i], byDistance) <= recordKey(aux[j], byDistance) {
				arr[k] = aux[i]
				i++
			} else {
				arr[k] = aux[j]
				j++
			}
			stats.Writes++
		}
	}
}

// BuildWorstCaseFromSorted constructs the anti-merge (worst-case interleaving) permutation
// from an already ascending-sorted slice. At each level it separates even indices into the
// left subarray and odd indices into the right subarray recursively, forcing every merge
// step to alternate until the very last element (C(n) = n*log2(n) - n + 1 for n = 2^k).
func BuildWorstCaseFromSorted(sorted []DeliveryRecord) []DeliveryRecord {
	out := CloneRecords(sorted)
	antiMergeInPlace(out)
	return out
}

func antiMergeInPlace(arr []DeliveryRecord) {
	n := len(arr)
	if n <= 2 {
		return
	}
	mid := (n - 1) / 2
	temp := make([]DeliveryRecord, n)
	copy(temp, arr)

	leftIdx := 0
	rightIdx := mid + 1
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			arr[leftIdx] = temp[i]
			leftIdx++
		} else {
			arr[rightIdx] = temp[i]
			rightIdx++
		}
	}
	antiMergeInPlace(arr[:mid+1])
	antiMergeInPlace(arr[mid+1:])
}

// IsSorted checks whether arr is sorted in non-decreasing order by the given SortKey.
func IsSorted(arr []DeliveryRecord, key SortKey) bool {
	byDistance := key == KeyDistanceKm
	for i := 1; i < len(arr); i++ {
		if recordKey(arr[i], byDistance) < recordKey(arr[i-1], byDistance) {
			return false
		}
	}
	return true
}

// EqualOutputs checks whether two sorted slices are 100% identical in order and identity,
// verifying both sorting equivalence and stability across equal keys.
func EqualOutputs(a, b []DeliveryRecord) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].OrderID != b[i].OrderID ||
			a[i].DeliveryTime != b[i].DeliveryTime ||
			a[i].DistanceKm != b[i].DistanceKm {
			return false
		}
	}
	return true
}
