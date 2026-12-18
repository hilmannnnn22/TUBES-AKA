package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"tubes-aka/internal/algorithm"
	"tubes-aka/internal/benchmark"
	"tubes-aka/internal/dataset"
)

type TeamMember struct {
	Name string `json:"name"`
	NIM  string `json:"nim"`
}

type AppServer struct {
	mu          sync.RWMutex
	datasetPath string
	outputPath  string
	webDir      string
	ds          *dataset.Dataset
	lastReport  *benchmark.Report
}

func main() {
	runBenchCLI := flag.Bool("benchmark", false, "Jalankan full benchmark CLI pada Dataset/amazon_delivery.csv lalu simpan ke Dataset/benchmark_results.json")
	port := flag.String("port", "8080", "Port HTTP server localhost")
	datasetPath := flag.String("dataset", filepath.Join("Dataset", "amazon_delivery.csv"), "Lokasi file CSV dataset Amazon Delivery")
	outputPath := flag.String("output", filepath.Join("Dataset", "benchmark_results.json"), "Lokasi file JSON output hasil benchmark")
	sortBy := flag.String("sort", "delivery_time", "Kriteria pengurutan default untuk mode CLI (-benchmark): delivery_time atau distance_km")
	flag.Parse()

	log.SetFlags(0)

	ds := dataset.LoadOrFallback(*datasetPath)
	printDatasetBanner(ds)

	if *runBenchCLI {
		runCLIBenchmark(ds, *sortBy, *outputPath)
		return
	}

	srv := &AppServer{
		datasetPath: *datasetPath,
		outputPath:  *outputPath,
		webDir:      "web",
		ds:          ds,
	}

	if existing, err := benchmark.LoadReportJSON(*outputPath); err == nil {
		srv.lastReport = existing
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/info", srv.handleInfo)
	mux.HandleFunc("/api/results", srv.handleResults)
	mux.HandleFunc("/api/preview", srv.handlePreview)
	mux.HandleFunc("/api/benchmark", srv.handleBenchmark)
	mux.HandleFunc("/api/upload", srv.handleUpload)

	fs := http.FileServer(http.Dir(srv.webDir))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSONError(w, http.StatusNotFound, "Endpoint API tidak ditemukan")
			return
		}
		w.Header().Set("Cache-Control", "no-store, must-revalidate")
		fs.ServeHTTP(w, r)
	})

	addr := ":" + strings.TrimPrefix(*port, ":")
	fmt.Println("------------------------------------------------------------------------")
	fmt.Printf("  Server Web & API Aktif : http://localhost%s\n", addr)
	fmt.Printf("  Kelas / Dosen          : S1IF-13-05 / MIH\n")
	fmt.Printf("  Tekan Ctrl+C untuk menghentikan server.\n")
	fmt.Println("------------------------------------------------------------------------")

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("Gagal menjalankan HTTP server pada %s: %v", addr, err)
	}
}

func printDatasetBanner(ds *dataset.Dataset) {
	a := ds.Audit
	fmt.Println("========================================================================")
	fmt.Println("  TUBES ANALISIS KOMPLEKSITAS ALGORITMA — MERGE SORT LOGISTICS ENGINE")
	fmt.Println("  Bottom-Up Iterative vs Top-Down Recursive · Amazon Delivery Dataset")
	fmt.Println("========================================================================")
	fmt.Printf("  Sumber Dataset         : %s\n", a.Source)
	fmt.Printf("  Baris Mentah / Valid   : %d mentah -> %d valid (%d disaring, %d koor negatif dikoreksi)\n",
		a.RawRows, a.ValidRows, a.FilteredRows, a.CorrectedNegCoord)
	fmt.Printf("  Rentang Delivery_Time  : %.0f - %.0f menit (rata-rata %.1f menit)\n",
		a.MinDeliveryTime, a.MaxDeliveryTime, a.AvgDeliveryTime)
	fmt.Printf("  Rentang Distance_km    : %.2f - %.2f km (rata-rata %.2f km)\n",
		a.MinDistanceKm, a.MaxDistanceKm, a.AvgDistanceKm)
}

func runCLIBenchmark(ds *dataset.Dataset, sortBy, outputPath string) {
	fmt.Println("------------------------------------------------------------------------")
	fmt.Printf("  Menjalankan Full Benchmark Suite (Kriteria: %s)...\n", sortBy)
	start := time.Now()

	report := benchmark.RunFullCLISuite(ds, sortBy)
	if err := benchmark.SaveReportJSON(outputPath, report); err != nil {
		log.Fatalf("Gagal menyimpan hasil benchmark ke %s: %v", outputPath, err)
	}

	fmt.Println("------------------------------------------------------------------------")
	fmt.Printf("  %-8s %-9s %13s %13s %9s %13s %13s %7s\n",
		"n", "Skenario", "Iteratif(us)", "Rekursif(us)", "Speedup", "C(n) Iter", "C(n) Rek", "Match")
	fmt.Println("------------------------------------------------------------------------")
	for _, r := range report.Results {
		var iterUs, recUs float64
		var iterCn, recCn int64
		if r.Iterative != nil {
			iterUs = r.Iterative.AvgUs
			iterCn = r.Iterative.Comparisons
		}
		if r.Recursive != nil {
			recUs = r.Recursive.AvgUs
			recCn = r.Recursive.Comparisons
		}
		fmt.Printf("  %-8d %-9s %13.2f %13.2f %8.2fx %13d %13d %7t\n",
			r.N, r.Scenario, iterUs, recUs, r.SpeedupRatio, iterCn, recCn, r.OutputMatch)
	}
	fmt.Println("------------------------------------------------------------------------")
	fmt.Printf("  Preset Pangkat 2 (2^k) : %d titik uji selesai (100%% Match: %t)\n",
		len(report.Presets["power_of_two"].Results), report.Presets["power_of_two"].Summary.AllOutputsMatch)
	fmt.Printf("  Total Durasi Eksekusi  : %.2f detik\n", time.Since(start).Seconds())
	fmt.Printf("  Output Tersimpan       : %s\n", outputPath)
	fmt.Println("========================================================================")
}

func (s *AppServer) handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Metode HTTP tidak didukung")
		return
	}
	s.mu.RLock()
	audit := s.ds.Audit
	hasSaved := s.lastReport != nil
	s.mu.RUnlock()

	payload := map[string]any{
		"project": map[string]any{
			"course":     "Analisis Kompleksitas Algoritma",
			"semester":   "Semester Ganjil 2026/2027",
			"topic":      "Logistik & Pengiriman — Pengurutan Data Pengiriman Paket Amazon",
			"class_code": "S1IF-13-05",
			"lecturer":   "MIH",
			"iterative":  "Merge Sort Iteratif (Bottom-Up) — O(n log n)",
			"recursive":  "Merge Sort Rekursif (Top-Down) — O(n log n)",
			"members": []TeamMember{
				{Name: "Hilman Aniq Almunawa", NIM: "109082500027"},
				{Name: "Yusuf Hibatullah", NIM: "109082500164"},
				{Name: "Batara Raditya Wijaya", NIM: "109082500084"},
			},
		},
		"dataset": audit,
		"presets": map[string][]int{
			"standard":     benchmark.PresetStandard,
			"power_of_two": benchmark.PresetPowerOfTwo,
		},
		"runtime": map[string]any{
			"go_version": runtime.Version(),
			"os":         runtime.GOOS,
			"arch":       runtime.GOARCH,
			"num_cpu":    runtime.NumCPU(),
		},
		"has_saved_results": hasSaved,
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *AppServer) handleResults(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Metode HTTP tidak didukung")
		return
	}
	s.mu.RLock()
	rep := s.lastReport
	ds := s.ds
	s.mu.RUnlock()

	if rep != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"available": true,
			"report":    rep,
		})
		return
	}

	preview := benchmark.BuildPreview(ds, len(ds.Records), algorithm.KeyDeliveryTime)
	writeJSON(w, http.StatusOK, map[string]any{
		"available": false,
		"preview":   preview,
	})
}

func (s *AppServer) handlePreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "Metode HTTP tidak didukung")
		return
	}
	s.mu.RLock()
	ds := s.ds
	s.mu.RUnlock()

	key := algorithm.NormalizeSortKey(r.URL.Query().Get("sort_by"))
	n := len(ds.Records)
	if rawN := r.URL.Query().Get("n"); rawN != "" {
		if parsed, err := strconv.Atoi(rawN); err == nil && parsed > 0 {
			n = parsed
		}
	}

	preview := benchmark.BuildPreview(ds, n, key)
	writeJSON(w, http.StatusOK, preview)
}

func (s *AppServer) handleBenchmark(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Metode HTTP tidak didukung")
		return
	}

	var cfg benchmark.Config
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&cfg); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Payload JSON konfigurasi tidak valid")
		return
	}

	s.mu.RLock()
	ds := s.ds
	prevReport := s.lastReport
	s.mu.RUnlock()

	streamMode := r.URL.Query().Get("stream") == "1"
	flusher, canFlush := w.(http.Flusher)

	if streamMode && canFlush {
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)

		enc := json.NewEncoder(w)
		var streamMu sync.Mutex

		report := benchmark.Run(ds, cfg, func(ev benchmark.ProgressEvent) {
			streamMu.Lock()
			defer streamMu.Unlock()
			_ = enc.Encode(map[string]any{
				"type": "progress",
				"data": ev,
			})
			flusher.Flush()
		})

		s.persistReportIfNeeded(report, prevReport)

		_ = enc.Encode(map[string]any{
			"type": "complete",
			"data": report,
		})
		flusher.Flush()
		return
	}

	report := benchmark.Run(ds, cfg, nil)
	s.persistReportIfNeeded(report, prevReport)
	writeJSON(w, http.StatusOK, report)
}

func (s *AppServer) persistReportIfNeeded(report *benchmark.Report, prevReport *benchmark.Report) {
	if prevReport != nil && len(prevReport.Presets) > 0 && len(report.Presets) == 0 {
		copied := make(map[string]*benchmark.SuiteSet, len(prevReport.Presets))
		for k, v := range prevReport.Presets {
			copied[k] = v
		}
		if report.Config.Mode == "batch" && report.Config.Algorithm == "both" && report.Config.Scenario == "all" {
			if equalIntSlice(report.Config.Sizes, benchmark.PresetStandard) {
				copied["standard"] = &benchmark.SuiteSet{
					Name:    "Preset Standar (10 .. 40.000)",
					Sizes:   report.Config.Sizes,
					SortBy:  report.Config.SortBy,
					Summary: report.Summary,
					Results: report.Results,
				}
			} else if equalIntSlice(report.Config.Sizes, benchmark.PresetPowerOfTwo) {
				copied["power_of_two"] = &benchmark.SuiteSet{
					Name:    "Preset Pangkat 2 (16 .. 32.768)",
					Sizes:   report.Config.Sizes,
					SortBy:  report.Config.SortBy,
					Summary: report.Summary,
					Results: report.Results,
				}
			}
		}
		report.Presets = copied
	}

	s.mu.Lock()
	s.lastReport = report
	s.mu.Unlock()

	if report.Config.Mode == "batch" {
		if err := benchmark.SaveReportJSON(s.outputPath, report); err != nil {
			log.Printf("Peringatan: gagal menyimpan %s: %v", s.outputPath, err)
		}
	}
}

func (s *AppServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "Metode HTTP tidak didukung")
		return
	}

	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeJSONError(w, http.StatusBadRequest, "Ukuran atau format file upload tidak valid (maks 64 MB)")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "File CSV tidak ditemukan pada field 'file'")
		return
	}
	defer file.Close()

	rawBytes, err := io.ReadAll(io.LimitReader(file, 64<<20))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca konten file CSV")
		return
	}

	parsedDS, err := dataset.ParseCSVReader(bytes.NewReader(rawBytes), s.datasetPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("Validasi CSV gagal (%s): %v", header.Filename, err))
		return
	}

	if err := os.MkdirAll(filepath.Dir(s.datasetPath), 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyiapkan direktori Dataset")
		return
	}
	if err := os.WriteFile(s.datasetPath, rawBytes, 0o644); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyimpan file ke Dataset/amazon_delivery.csv")
		return
	}

	s.mu.Lock()
	s.ds = parsedDS
	s.mu.Unlock()

	preview := benchmark.BuildPreview(parsedDS, len(parsedDS.Records), algorithm.KeyDeliveryTime)
	writeJSON(w, http.StatusOK, map[string]any{
		"message":       "Dataset berhasil diperbarui dan dimuat ulang ke memori",
		"uploaded_file": header.Filename,
		"dataset":       parsedDS.Audit,
		"preview":       preview,
	})
}

func equalIntSlice(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{
		"error": msg,
	})
}
