package dataset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tubes-aka/internal/algorithm"
)

func TestParseCSVPreprocessingRules(t *testing.T) {
	sampleCSV := strings.Join([]string{
		"Order_ID,Store_Latitude,Store_Longitude,Drop_Latitude,Drop_Longitude,Traffic,Vehicle,Area,Delivery_Time,Category,Weather",
		"ord1, 22.745049 , 75.892471 , 22.765049 , 75.912471 , High , motorcycle , Urban , 120 , Clothing , Sunny ",
		"ord2, 0.0 , 0.0 , 0.05 , 0.05 , Low , scooter , Urban , 90 , Books , Cloudy",
		"ord3, -12.913041 , 77.683237 , 13.043041 , 77.813237 , NaN ,  , Metropolitian , 165 , Electronics , NaN ",
		"ord4, invalid , 77.1 , 12.1 , 77.2 , Low , van , Urban , 80 , Toys , Windy",
	}, "\n")

	ds, err := ParseCSVReader(strings.NewReader(sampleCSV), "unit-test.csv")
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if ds.Audit.RawRows != 4 {
		t.Fatalf("expected RawRows=4, got %d", ds.Audit.RawRows)
	}
	if ds.Audit.FilteredZeroCoord != 1 {
		t.Fatalf("expected FilteredZeroCoord=1, got %d", ds.Audit.FilteredZeroCoord)
	}
	if ds.Audit.FilteredParseError != 1 {
		t.Fatalf("expected FilteredParseError=1, got %d", ds.Audit.FilteredParseError)
	}
	if ds.Audit.CorrectedNegCoord != 1 {
		t.Fatalf("expected CorrectedNegCoord=1, got %d", ds.Audit.CorrectedNegCoord)
	}
	if ds.Audit.ValidRows != 2 {
		t.Fatalf("expected ValidRows=2, got %d", ds.Audit.ValidRows)
	}

	r0 := ds.Records[0]
	if r0.Traffic != "High" || r0.Vehicle != "motorcycle" || r0.Area != "Urban" {
		t.Fatalf("trimming failed: %+v", r0)
	}

	r1 := ds.Records[1]
	if r1.Traffic != "Unknown" || r1.Vehicle != "Unknown" || r1.Weather != "Unknown" {
		t.Fatalf("NaN/empty to Unknown mapping failed: %+v", r1)
	}
	if r1.DistanceKm <= 0 || r1.DistanceKm > 30.0 {
		t.Fatalf("negative coordinate math.Abs Haversine fix failed: got %.2f km", r1.DistanceKm)
	}
}

func TestRealAmazonDeliveryDatasetIfPresent(t *testing.T) {
	csvPath := filepath.Join("..", "..", "Dataset", "amazon_delivery.csv")
	if _, err := os.Stat(csvPath); err != nil {
		t.Skip("Dataset/amazon_delivery.csv not found in relative test path")
	}

	ds, err := LoadFromFile(csvPath)
	if err != nil {
		t.Fatalf("failed loading real Amazon Delivery CSV: %v", err)
	}
	if ds.Audit.RawRows != 43739 {
		t.Fatalf("expected 43739 raw rows, got %d", ds.Audit.RawRows)
	}
	if ds.Audit.ValidRows < 40000 || ds.Audit.ValidRows > 40300 {
		t.Fatalf("unexpected valid row count: %d", ds.Audit.ValidRows)
	}
	if ds.Audit.MaxDistanceKm > 25.0 {
		t.Fatalf("expected max Haversine distance < 25 km after math.Abs fix, got %.4f km", ds.Audit.MaxDistanceKm)
	}

	// Verify scenario builders produce sorted Best Case and high-comparison Worst Case.
	best := ds.BuildScenarioSlice(256, ScenarioBest, algorithm.KeyDistanceKm)
	if !algorithm.IsSorted(best, algorithm.KeyDistanceKm) {
		t.Fatalf("ScenarioBest slice is not sorted")
	}
	worst := ds.BuildScenarioSlice(256, ScenarioWorst, algorithm.KeyDistanceKm)
	bestStats := algorithm.MergeSortRecursiveInstrumented(algorithm.CloneRecords(best), algorithm.KeyDistanceKm)
	worstStats := algorithm.MergeSortRecursiveInstrumented(algorithm.CloneRecords(worst), algorithm.KeyDistanceKm)
	if worstStats.Comparisons <= bestStats.Comparisons {
		t.Fatalf("expected worst comparisons (%d) > best comparisons (%d)",
			worstStats.Comparisons, bestStats.Comparisons)
	}
}
