package dataset

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"time"

	"tubes-aka/internal/algorithm"
)

const earthRadiusKm = 6371.0

// Scenario identifies the input distribution used to test Merge Sort.
type Scenario string

const (
	ScenarioBest    Scenario = "best"
	ScenarioAverage Scenario = "average"
	ScenarioWorst   Scenario = "worst"
)

// AuditSummary captures data-cleaning and quality metrics for the loaded dataset.
type AuditSummary struct {
	Source             string  `json:"source"`
	IsFallback         bool    `json:"is_fallback"`
	RawRows            int     `json:"raw_rows"`
	FilteredRows       int     `json:"filtered_rows"`
	FilteredZeroCoord  int     `json:"filtered_zero_coord"`
	FilteredParseError int     `json:"filtered_parse_error"`
	CorrectedNegCoord  int     `json:"corrected_neg_coord"`
	ValidRows          int     `json:"valid_rows"`
	MinDeliveryTime    float64 `json:"min_delivery_time"`
	MaxDeliveryTime    float64 `json:"max_delivery_time"`
	AvgDeliveryTime    float64 `json:"avg_delivery_time"`
	MinDistanceKm      float64 `json:"min_distance_km"`
	MaxDistanceKm      float64 `json:"max_distance_km"`
	AvgDistanceKm      float64 `json:"avg_distance_km"`
	LoadedAt           string  `json:"loaded_at"`
}

// Dataset holds the cleaned Amazon Delivery records and their audit metadata.
type Dataset struct {
	Records []algorithm.DeliveryRecord
	Audit   AuditSummary
}

// HaversineKm calculates the great-circle distance in kilometers between two coordinates.
func HaversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLon := (lon2 - lon1) * math.Pi / 180.0
	rLat1 := lat1 * math.Pi / 180.0
	rLat2 := lat2 * math.Pi / 180.0

	sinLat := math.Sin(dLat / 2.0)
	sinLon := math.Sin(dLon / 2.0)
	a := sinLat*sinLat + math.Cos(rLat1)*math.Cos(rLat2)*sinLon*sinLon
	if a > 1.0 {
		a = 1.0
	}
	if a < 0.0 {
		a = 0.0
	}
	c := 2.0 * math.Atan2(math.Sqrt(a), math.Sqrt(1.0-a))
	return earthRadiusKm * c
}

func cleanCategorical(raw string) string {
	v := strings.TrimSpace(raw)
	if v == "" || strings.EqualFold(v, "nan") || strings.EqualFold(v, "null") || strings.EqualFold(v, "na") {
		return "Unknown"
	}
	return v
}

// LoadFromFile reads and cleans the Amazon Delivery CSV file from disk.
func LoadFromFile(path string) (*Dataset, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	return ParseCSVReader(f, path)
}

// LoadOrFallback loads Dataset/amazon_delivery.csv or gracefully falls back to synthetic records.
func LoadOrFallback(path string) *Dataset {
	ds, err := LoadFromFile(path)
	if err == nil && len(ds.Records) > 0 {
		return ds
	}
	return GenerateSyntheticFallback(10000)
}

// ParseCSVReader parses and cleans an Amazon Delivery CSV stream according to the audit rules.
func ParseCSVReader(r io.Reader, sourceName string) (*Dataset, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true

	header, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("gagal membaca header CSV: %w", err)
	}

	colIdx := make(map[string]int, len(header))
	for i, h := range header {
		cleaned := strings.TrimSpace(strings.TrimPrefix(h, "\xef\xbb\xbf"))
		colIdx[strings.ToLower(cleaned)] = i
	}

	requiredCols := []string{
		"order_id",
		"store_latitude",
		"store_longitude",
		"drop_latitude",
		"drop_longitude",
		"delivery_time",
	}
	for _, req := range requiredCols {
		if _, ok := colIdx[req]; !ok {
			return nil, fmt.Errorf("kolom wajib tidak ditemukan pada CSV: %s", req)
		}
	}

	getCell := func(row []string, name string) string {
		idx, ok := colIdx[name]
		if !ok || idx < 0 || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	records := make([]algorithm.DeliveryRecord, 0, 40500)
	audit := AuditSummary{
		Source:          sourceName,
		IsFallback:      false,
		MinDeliveryTime: math.MaxFloat64,
		MinDistanceKm:   math.MaxFloat64,
		LoadedAt:        time.Now().Format(time.RFC3339),
	}

	var sumTime, sumDist float64

	for {
		row, readErr := reader.Read()
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			audit.RawRows++
			audit.FilteredRows++
			audit.FilteredParseError++
			continue
		}

		// Ignore completely blank trailing lines.
		if len(row) == 0 || (len(row) == 1 && strings.TrimSpace(row[0]) == "") {
			continue
		}
		audit.RawRows++

		orderID := getCell(row, "order_id")
		if orderID == "" {
			orderID = fmt.Sprintf("ROW-%d", audit.RawRows)
		}

		storeLat, err1 := strconv.ParseFloat(getCell(row, "store_latitude"), 64)
		storeLon, err2 := strconv.ParseFloat(getCell(row, "store_longitude"), 64)
		dropLat, err3 := strconv.ParseFloat(getCell(row, "drop_latitude"), 64)
		dropLon, err4 := strconv.ParseFloat(getCell(row, "drop_longitude"), 64)
		delivTime, err5 := strconv.ParseFloat(getCell(row, "delivery_time"), 64)

		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil ||
			math.IsNaN(storeLat) || math.IsNaN(storeLon) || math.IsNaN(dropLat) || math.IsNaN(dropLon) || math.IsNaN(delivTime) ||
			math.IsInf(storeLat, 0) || math.IsInf(storeLon, 0) || math.IsInf(dropLat, 0) || math.IsInf(dropLon, 0) || math.IsInf(delivTime, 0) ||
			delivTime < 0 {
			audit.FilteredRows++
			audit.FilteredParseError++
			continue
		}

		if storeLat == 0 || storeLon == 0 || dropLat == 0 || dropLon == 0 {
			audit.FilteredRows++
			audit.FilteredZeroCoord++
			continue
		}

		if storeLat < 0 || storeLon < 0 || dropLat < 0 || dropLon < 0 {
			audit.CorrectedNegCoord++
		}

		sLat := math.Abs(storeLat)
		sLon := math.Abs(storeLon)
		dLat := math.Abs(dropLat)
		dLon := math.Abs(dropLon)

		distKm := HaversineKm(sLat, sLon, dLat, dLon)

		rec := algorithm.DeliveryRecord{
			OrderID:      orderID,
			Category:     cleanCategorical(getCell(row, "category")),
			Area:         cleanCategorical(getCell(row, "area")),
			Traffic:      cleanCategorical(getCell(row, "traffic")),
			Vehicle:      cleanCategorical(getCell(row, "vehicle")),
			Weather:      cleanCategorical(getCell(row, "weather")),
			DeliveryTime: delivTime,
			DistanceKm:   distKm,
		}
		records = append(records, rec)

		sumTime += delivTime
		sumDist += distKm
		if delivTime < audit.MinDeliveryTime {
			audit.MinDeliveryTime = delivTime
		}
		if delivTime > audit.MaxDeliveryTime {
			audit.MaxDeliveryTime = delivTime
		}
		if distKm < audit.MinDistanceKm {
			audit.MinDistanceKm = distKm
		}
		if distKm > audit.MaxDistanceKm {
			audit.MaxDistanceKm = distKm
		}
	}

	if len(records) == 0 {
		return nil, errors.New("CSV tidak memiliki baris data pengiriman yang valid setelah pembersihan")
	}

	audit.ValidRows = len(records)
	audit.AvgDeliveryTime = sumTime / float64(len(records))
	audit.AvgDistanceKm = sumDist / float64(len(records))

	return &Dataset{
		Records: records,
		Audit:   audit,
	}, nil
}

// GenerateSyntheticFallback creates deterministic logistics delivery records when no CSV file exists.
func GenerateSyntheticFallback(count int) *Dataset {
	if count <= 0 {
		count = 10000
	}
	categories := []string{"Electronics", "Clothing", "Cosmetics", "Toys", "Grocery", "Books", "Snacks", "Shoes"}
	areas := []string{"Metropolitian", "Urban", "Semi-Urban"}
	traffics := []string{"Low", "Medium", "High", "Jam"}
	vehicles := []string{"motorcycle", "scooter", "van"}
	weathers := []string{"Sunny", "Cloudy", "Windy", "Fog", "Stormy"}

	records := make([]algorithm.DeliveryRecord, count)
	audit := AuditSummary{
		Source:          "Generator Sintetis (Fallback Aman)",
		IsFallback:      true,
		RawRows:         count,
		ValidRows:       count,
		MinDeliveryTime: math.MaxFloat64,
		MinDistanceKm:   math.MaxFloat64,
		LoadedAt:        time.Now().Format(time.RFC3339),
	}

	state := uint64(109082500027)
	var sumTime, sumDist float64
	for i := 0; i < count; i++ {
		state = state*6364136223846793005 + 1442695040888963407
		dTime := float64(25 + int((state>>32)%215))
		state = state*6364136223846793005 + 1442695040888963407
		dist := 1.45 + float64((state>>28)%1950)/100.0

		records[i] = algorithm.DeliveryRecord{
			OrderID:      fmt.Sprintf("SYN-%07d", i+1),
			Category:     categories[i%len(categories)],
			Area:         areas[(i/3)%len(areas)],
			Traffic:      traffics[(i/5)%len(traffics)],
			Vehicle:      vehicles[(i/7)%len(vehicles)],
			Weather:      weathers[(i/11)%len(weathers)],
			DeliveryTime: dTime,
			DistanceKm:   dist,
		}

		sumTime += dTime
		sumDist += dist
		if dTime < audit.MinDeliveryTime {
			audit.MinDeliveryTime = dTime
		}
		if dTime > audit.MaxDeliveryTime {
			audit.MaxDeliveryTime = dTime
		}
		if dist < audit.MinDistanceKm {
			audit.MinDistanceKm = dist
		}
		if dist > audit.MaxDistanceKm {
			audit.MaxDistanceKm = dist
		}
	}

	audit.AvgDeliveryTime = sumTime / float64(count)
	audit.AvgDistanceKm = sumDist / float64(count)

	return &Dataset{
		Records: records,
		Audit:   audit,
	}
}

// SampleSlice returns an independent slice of n records. For n <= len(ds.Records), it returns
// the exact prefix of authentic Amazon Delivery records. For n > len(ds.Records), it extends
// deterministically so arbitrary input sizes remain testable without error.
func (ds *Dataset) SampleSlice(n int) []algorithm.DeliveryRecord {
	if n <= 0 || len(ds.Records) == 0 {
		return []algorithm.DeliveryRecord{}
	}
	if n <= len(ds.Records) {
		return algorithm.CloneRecords(ds.Records[:n])
	}

	out := make([]algorithm.DeliveryRecord, n)
	copy(out, ds.Records)
	baseLen := len(ds.Records)
	state := uint64(20261305)
	for i := baseLen; i < n; i++ {
		state = state*6364136223846793005 + 1442695040888963407
		src := ds.Records[i%baseLen]
		jitter := float64(int((state>>40)%11)-5) * 0.01
		if src.DistanceKm+jitter > 0.2 {
			src.DistanceKm += jitter
		}
		src.OrderID = fmt.Sprintf("%s-X%d", src.OrderID, i/baseLen)
		out[i] = src
	}
	return out
}

// BuildScenarioSlice constructs the input slice of size n for Best, Average, or Worst Case.
func (ds *Dataset) BuildScenarioSlice(n int, scenario Scenario, key algorithm.SortKey) []algorithm.DeliveryRecord {
	slice := ds.SampleSlice(n)
	switch scenario {
	case ScenarioBest:
		// Ascending sorted order triggers minimum comparisons (1/2 * n * log2(n) for n = 2^k).
		algorithm.MergeSortRecursive(slice, key)
		return slice
	case ScenarioWorst:
		// Recursive anti-merge permutation triggers maximum comparisons (n * log2(n) - n + 1 for n = 2^k).
		algorithm.MergeSortRecursive(slice, key)
		return algorithm.BuildWorstCaseFromSorted(slice)
	default:
		// Natural order from the Amazon Delivery dataset (reproducible Average Case).
		return slice
	}
}
