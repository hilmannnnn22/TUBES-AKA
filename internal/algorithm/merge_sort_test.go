package algorithm

import (
	"fmt"
	"math"
	"testing"
)

func makeSyntheticRecords(n int) []DeliveryRecord {
	records := make([]DeliveryRecord, n)
	// Deterministic LCG sequence with intentionally repeated values to test stability.
	state := uint64(20262027)
	for i := 0; i < n; i++ {
		state = state*6364136223846793005 + 1442695040888963407
		timeBucket := float64((state>>32)%25 + 10) // repeated delivery times in [10..34]
		distVal := float64((state>>20)%5000) / 100.0
		records[i] = DeliveryRecord{
			OrderID:      fmt.Sprintf("ORD-%05d", i),
			Category:     "Electronics",
			Area:         "Urban",
			Traffic:      "Medium",
			Vehicle:      "motorcycle",
			DeliveryTime: timeBucket,
			DistanceKm:   distVal,
		}
	}
	return records
}

func makeDistinctSortedRecords(n int) []DeliveryRecord {
	records := make([]DeliveryRecord, n)
	for i := 0; i < n; i++ {
		val := float64(i + 1)
		records[i] = DeliveryRecord{
			OrderID:      fmt.Sprintf("DIST-%05d", i+1),
			Category:     "Books",
			Area:         "Metropolitian",
			Traffic:      "Low",
			Vehicle:      "scooter",
			DeliveryTime: val,
			DistanceKm:   val * 0.5,
		}
	}
	return records
}

func TestMergeSortCorrectnessAndEquivalence(t *testing.T) {
	sizes := []int{0, 1, 2, 15, 16, 100}
	keys := []SortKey{KeyDeliveryTime, KeyDistanceKm}

	for _, key := range keys {
		for _, n := range sizes {
			t.Run(fmt.Sprintf("key=%s_n=%d", key, n), func(t *testing.T) {
				base := makeSyntheticRecords(n)

				iterPure := CloneRecords(base)
				recPure := CloneRecords(base)
				iterInst := CloneRecords(base)
				recInst := CloneRecords(base)

				MergeSortIterative(iterPure, key)
				MergeSortRecursive(recPure, key)
				statsIter := MergeSortIterativeInstrumented(iterInst, key)
				statsRec := MergeSortRecursiveInstrumented(recInst, key)

				if !IsSorted(iterPure, key) {
					t.Fatalf("iterative pure output is not sorted for n=%d, key=%s", n, key)
				}
				if !IsSorted(recPure, key) {
					t.Fatalf("recursive pure output is not sorted for n=%d, key=%s", n, key)
				}
				if !EqualOutputs(iterPure, recPure) {
					t.Fatalf("iterative and recursive outputs differ for n=%d, key=%s", n, key)
				}
				if !EqualOutputs(iterPure, iterInst) || !EqualOutputs(recPure, recInst) {
					t.Fatalf("instrumented output differs from pure output for n=%d, key=%s", n, key)
				}

				if statsIter.MaxStackDepth != 1 {
					t.Fatalf("expected iterative stack depth 1, got %d", statsIter.MaxStackDepth)
				}
				if n >= 1 {
					expectedDepth := int(math.Ceil(math.Log2(float64(n)))) + 1
					if n == 1 {
						expectedDepth = 1
					}
					if statsRec.MaxStackDepth != expectedDepth {
						t.Fatalf("expected recursive stack depth %d for n=%d, got %d",
							expectedDepth, n, statsRec.MaxStackDepth)
					}
				}
			})
		}
	}
}

func TestMergeSortStabilityExplicit(t *testing.T) {
	input := []DeliveryRecord{
		{OrderID: "A-1", DeliveryTime: 120, DistanceKm: 8.5},
		{OrderID: "B-1", DeliveryTime: 90, DistanceKm: 4.2},
		{OrderID: "A-2", DeliveryTime: 120, DistanceKm: 3.1},
		{OrderID: "C-1", DeliveryTime: 60, DistanceKm: 9.0},
		{OrderID: "B-2", DeliveryTime: 90, DistanceKm: 7.7},
		{OrderID: "A-3", DeliveryTime: 120, DistanceKm: 1.5},
		{OrderID: "B-3", DeliveryTime: 90, DistanceKm: 2.0},
	}
	expectedOrder := []string{"C-1", "B-1", "B-2", "B-3", "A-1", "A-2", "A-3"}

	iterArr := CloneRecords(input)
	recArr := CloneRecords(input)

	MergeSortIterative(iterArr, KeyDeliveryTime)
	MergeSortRecursive(recArr, KeyDeliveryTime)

	if !EqualOutputs(iterArr, recArr) {
		t.Fatalf("iterative and recursive stability order mismatch")
	}
	for i, wantID := range expectedOrder {
		if iterArr[i].OrderID != wantID {
			t.Fatalf("stability broken at index %d: want %s, got %s", i, wantID, iterArr[i].OrderID)
		}
	}
}

func TestWorstCaseExactComparisonsPowerOfTwo(t *testing.T) {
	cases := []struct {
		n      int
		wantCn int64
	}{
		{n: 8, wantCn: 17},
		{n: 16, wantCn: 49},
		{n: 32, wantCn: 129},
		{n: 64, wantCn: 321},
	}

	for _, tc := range cases {
		t.Run(fmt.Sprintf("n=%d", tc.n), func(t *testing.T) {
			formulaCn := int64(math.Round(float64(tc.n)*math.Log2(float64(tc.n)) - float64(tc.n) + 1))
			if formulaCn != tc.wantCn {
				t.Fatalf("formula sanity check failed: got %d, want %d", formulaCn, tc.wantCn)
			}

			sorted := makeDistinctSortedRecords(tc.n)
			worstInput := BuildWorstCaseFromSorted(sorted)

			iterSlice := CloneRecords(worstInput)
			recSlice := CloneRecords(worstInput)

			iterStats := MergeSortIterativeInstrumented(iterSlice, KeyDeliveryTime)
			recStats := MergeSortRecursiveInstrumented(recSlice, KeyDeliveryTime)

			if iterStats.Comparisons != tc.wantCn {
				t.Fatalf("iterative worst-case C(%d) = %d, want exact %d",
					tc.n, iterStats.Comparisons, tc.wantCn)
			}
			if recStats.Comparisons != tc.wantCn {
				t.Fatalf("recursive worst-case C(%d) = %d, want exact %d",
					tc.n, recStats.Comparisons, tc.wantCn)
			}
			if !IsSorted(iterSlice, KeyDeliveryTime) || !EqualOutputs(iterSlice, recSlice) {
				t.Fatalf("worst-case output invalid for n=%d", tc.n)
			}
		})
	}
}

func TestBestCaseExactComparisonsPowerOfTwo(t *testing.T) {
	sizes := []int{8, 16, 32, 64, 128}

	for _, n := range sizes {
		t.Run(fmt.Sprintf("n=%d", n), func(t *testing.T) {
			wantCn := int64(math.Round(0.5 * float64(n) * math.Log2(float64(n))))
			bestInput := makeDistinctSortedRecords(n)

			iterSlice := CloneRecords(bestInput)
			recSlice := CloneRecords(bestInput)

			iterStats := MergeSortIterativeInstrumented(iterSlice, KeyDistanceKm)
			recStats := MergeSortRecursiveInstrumented(recSlice, KeyDistanceKm)

			if iterStats.Comparisons != wantCn {
				t.Fatalf("iterative best-case C(%d) = %d, want exact %d",
					n, iterStats.Comparisons, wantCn)
			}
			if recStats.Comparisons != wantCn {
				t.Fatalf("recursive best-case C(%d) = %d, want exact %d",
					n, recStats.Comparisons, wantCn)
			}
			if !EqualOutputs(iterSlice, recSlice) {
				t.Fatalf("best-case outputs differ for n=%d", n)
			}
		})
	}
}
