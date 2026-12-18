// Amazon Delivery Merge Sort Benchmark Workstation — Modular Frontend Controller
// Swiss Editorial / Precision Engineering UI · Zero external JS framework dependencies

const PRESET_STANDARD = [10, 50, 100, 500, 1000, 2500, 5000, 10000, 20000, 40000];
const PRESET_POW2 = [16, 64, 256, 1024, 2048, 4096, 8192, 16384, 32768];

const COLORS = {
  iter: '#1E40AF',
  iterFill: 'rgba(30, 64, 175, 0.08)',
  rec: '#C2410C',
  recFill: 'rgba(194, 65, 12, 0.08)',
  ink: '#0F172A',
  slate: '#334155',
  muted: '#64748B',
  grid: '#E2E8F0',
  axisBorder: '#CBD5E1',
};

const state = {
  config: {
    algorithm: 'both',
    sort_by: 'delivery_time',
    mode: 'batch',
    scenario: 'all',
  },
  activeTab: 'charts',
  chart1: {
    scenario: 'average',
    unit: 'us',
    scale: 'linear',
    instance: null,
  },
  chart2A: {
    variant: 'iterative',
    scale: 'linear',
    instance: null,
  },
  chart2B: {
    variant: 'recursive',
    scale: 'linear',
    instance: null,
  },
  tableFilter: 'all',
  previewSortBy: 'delivery_time',
  datasetAudit: null,
  report: null,
  preview: null,
  isRunning: false,
};

// Number Formatters (Indonesian locale separators for crisp academic tables & charts)
const intFmt = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 });
const dec2Fmt = new Intl.NumberFormat('id-ID', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
const dec3Fmt = new Intl.NumberFormat('id-ID', { minimumFractionDigits: 3, maximumFractionDigits: 3 });

function fmtInt(v) {
  if (v === null || v === undefined || Number.isNaN(v)) return '—';
  return intFmt.format(Math.round(v));
}

function fmtDec2(v) {
  if (v === null || v === undefined || Number.isNaN(v)) return '—';
  return dec2Fmt.format(v);
}

function fmtDec3(v) {
  if (v === null || v === undefined || Number.isNaN(v)) return '—';
  return dec3Fmt.format(v);
}

function scenarioLabel(sc) {
  switch (sc) {
    case 'best': return 'Best Case';
    case 'average': return 'Average Case';
    case 'worst': return 'Worst Case';
    default: return sc;
  }
}

function sortKeyLabel(key) {
  return key === 'distance_km' ? 'Distance_km (Haversine km)' : 'Delivery_Time (menit)';
}

// Initialization
document.addEventListener('DOMContentLoaded', async () => {
  configureChartDefaults();
  renderPseudocodeTables();
  bindUIEvents();
  updateBatchCountLabel();
  await loadInitialData();
});

function configureChartDefaults() {
  if (!window.Chart) return;
  Chart.defaults.font.family = "'Plus Jakarta Sans', -apple-system, BlinkMacSystemFont, sans-serif";
  Chart.defaults.color = COLORS.muted;
  Chart.defaults.devicePixelRatio = Math.max(window.devicePixelRatio || 1, 2);
}

async function loadInitialData() {
  try {
    const [infoRes, resultsRes] = await Promise.all([
      fetch('/api/info'),
      fetch('/api/results'),
    ]);

    if (infoRes.ok) {
      const info = await infoRes.json();
      if (info.dataset) {
        updateDatasetAuditUI(info.dataset);
      }
      if (info.runtime) {
        const badge = document.getElementById('runtimeGoBadge');
        badge.textContent = `${info.runtime.go_version} · ${info.runtime.num_cpu} CPU`;
      }
    }

    if (resultsRes.ok) {
      const data = await resultsRes.json();
      if (data.available && data.report) {
        applyReport(data.report, false);
      } else if (data.preview) {
        state.preview = data.preview;
        renderPreviewTables(data.preview);
      }
    }
  } catch (err) {
    showToast(`Gagal memuat status awal server: ${err.message}`);
  }
}

// UI Event Bindings
function bindUIEvents() {
  // Segmented sidebar controls
  bindSegmented('segAlgorithm', (val) => {
    state.config.algorithm = val;
  });

  bindSegmented('segSortBy', (val) => {
    state.config.sort_by = val;
    const hint = document.getElementById('sortByHint');
    hint.textContent = val === 'distance_km'
      ? 'Mengurutkan jarak tempuh Haversine toko ke tujuan (satuan km).'
      : 'Mengurutkan durasi pengiriman paket (satuan menit).';
  });

  bindSegmented('segMode', (val) => {
    state.config.mode = val;
    document.getElementById('batchSizeSection').classList.toggle('hidden', val !== 'batch');
    document.getElementById('singleSizeSection').classList.toggle('hidden', val !== 'single');
  });

  bindSegmented('segScenario', (val) => {
    state.config.scenario = val;
    const hint = document.getElementById('scenarioHint');
    const descriptions = {
      all: 'Menguji Best (terurut), Average (acak alami CSV), dan Worst Case (anti-merge rekursif).',
      best: 'Best Case: Input terurut menaik — memicu perbandingan minimum ½ n log₂ n.',
      average: 'Average Case: Urutan alami dataset Amazon Delivery (reproducible).',
      worst: 'Worst Case: Permutasi anti-merge rekursif (genap/ganjil) — maks n log₂ n − n + 1.',
    };
    hint.textContent = descriptions[val] || descriptions.all;
  });

  // Preset Buttons
  const btnStd = document.getElementById('btnPresetStandard');
  const btnPow2 = document.getElementById('btnPresetPow2');
  const batchInput = document.getElementById('batchSizesInput');

  btnStd.addEventListener('click', () => {
    batchInput.value = PRESET_STANDARD.join(', ');
    btnStd.classList.add('active');
    btnPow2.classList.remove('active');
    updateBatchCountLabel();
    maybeSwitchCachedPreset('standard');
  });

  btnPow2.addEventListener('click', () => {
    batchInput.value = PRESET_POW2.join(', ');
    btnPow2.classList.add('active');
    btnStd.classList.remove('active');
    updateBatchCountLabel();
    maybeSwitchCachedPreset('power_of_two');
  });

  batchInput.addEventListener('input', () => {
    const sizes = parseSizesText(batchInput.value);
    btnStd.classList.toggle('active', arraysEqual(sizes, PRESET_STANDARD));
    btnPow2.classList.toggle('active', arraysEqual(sizes, PRESET_POW2));
    updateBatchCountLabel();
  });

  // Single Run Quick Chips
  const singleInput = document.getElementById('singleSizeInput');
  document.querySelectorAll('#singleQuickChips button').forEach((chip) => {
    chip.addEventListener('click', () => {
      singleInput.value = chip.dataset.n;
      document.querySelectorAll('#singleQuickChips button').forEach((b) => b.classList.remove('active'));
      chip.classList.add('active');
    });
  });
  singleInput.addEventListener('input', () => {
    document.querySelectorAll('#singleQuickChips button').forEach((b) => {
      b.classList.toggle('active', b.dataset.n === singleInput.value.trim());
    });
  });

  // Run Experiment
  document.getElementById('btnRunExperiment').addEventListener('click', runExperiment);

  // Main Navigation Tabs
  document.querySelectorAll('#mainTabBar .tab-trigger').forEach((tabBtn) => {
    tabBtn.addEventListener('click', () => {
      const target = tabBtn.dataset.tab;
      state.activeTab = target;
      document.querySelectorAll('#mainTabBar .tab-trigger').forEach((b) => {
        b.classList.toggle('active', b === tabBtn);
      });
      ['charts', 'table', 'preview', 'code'].forEach((name) => {
        document.getElementById(`tabPanel-${name}`).classList.toggle('hidden', name !== target);
      });
      if (target === 'charts' && state.report) {
        renderAllCharts();
      }
    });
  });

  // Chart 1 Header Controls
  bindInlineSeg('chart1ScenarioSeg', (val) => {
    state.chart1.scenario = val;
    renderChart1();
  });
  bindInlineSeg('chart1UnitSeg', (val) => {
    state.chart1.unit = val;
    renderChart1();
  });
  bindInlineSeg('chart1ScaleSeg', (val) => {
    state.chart1.scale = val;
    renderChart1();
  });
  document.getElementById('btnExportChart1').addEventListener('click', () => {
    if (!state.chart1.instance) return;
    exportChartPublicationPNG(state.chart1.instance, {
      filename: `grafik-runtime-mergesort-${state.chart1.scenario}-${state.chart1.scale}.png`,
      title: 'Perbandingan Running Time: Merge Sort Iteratif (Bottom-Up) vs Rekursif (Top-Down)',
      subtitle: `Skenario: ${scenarioLabel(state.chart1.scenario)} · Kriteria: ${sortKeyLabel(currentReportSortBy())} · Skala ${state.chart1.scale === 'logarithmic' ? 'Logaritmik' : 'Linear'}`,
    });
  });

  // Chart 2A Header Controls
  bindInlineSeg('chart2AVariantSeg', (val) => {
    state.chart2A.variant = val;
    renderChart2A();
  });
  bindInlineSeg('chart2AScaleSeg', (val) => {
    state.chart2A.scale = val;
    renderChart2A();
  });
  document.getElementById('btnExportChart2A').addEventListener('click', () => {
    if (!state.chart2A.instance) return;
    const varName = state.chart2A.variant === 'iterative' ? 'Merge Sort Iteratif (Bottom-Up)' : 'Merge Sort Rekursif (Top-Down)';
    exportChartPublicationPNG(state.chart2A.instance, {
      filename: `grafik-skenario-${state.chart2A.variant}-${state.chart2A.scale}.png`,
      title: `Perbandingan Skenario Best vs Average vs Worst Case — ${varName}`,
      subtitle: `Kriteria: ${sortKeyLabel(currentReportSortBy())} · Skala ${state.chart2A.scale === 'logarithmic' ? 'Logaritmik' : 'Linear'}`,
    });
  });

  // Chart 2B Header Controls
  bindInlineSeg('chart2BVariantSeg', (val) => {
    state.chart2B.variant = val;
    renderChart2B();
  });
  bindInlineSeg('chart2BScaleSeg', (val) => {
    state.chart2B.scale = val;
    renderChart2B();
  });
  document.getElementById('btnExportChart2B').addEventListener('click', () => {
    if (!state.chart2B.instance) return;
    const varName = state.chart2B.variant === 'iterative' ? 'Iteratif (Bottom-Up)' : 'Rekursif (Top-Down)';
    exportChartPublicationPNG(state.chart2B.instance, {
      filename: `grafik-operasi-dasar-cn-${state.chart2B.variant}.png`,
      title: `Jumlah Operasi Dasar C(n) Empiris vs Kurva Teoritis — Merge Sort ${varName}`,
      subtitle: `Batas Atas: n log₂ n − n + 1 · Batas Bawah: ½ n log₂ n · Kriteria: ${sortKeyLabel(currentReportSortBy())}`,
    });
  });

  // Table Controls & Exports
  bindInlineSeg('tableScenarioFilter', (val) => {
    state.tableFilter = val;
    renderComparisonTable();
  });
  document.getElementById('btnExportCSV').addEventListener('click', exportResultsCSV);
  document.getElementById('btnExportJSON').addEventListener('click', exportResultsJSON);

  // Preview Sort Key Switcher
  bindInlineSeg('previewSortToggle', async (val) => {
    state.previewSortBy = val;
    await fetchPreviewOnly(val);
  });

  // Dataset Audit Popover
  const btnAudit = document.getElementById('btnDatasetAudit');
  const popAudit = document.getElementById('datasetPopover');
  btnAudit.addEventListener('click', (e) => {
    e.stopPropagation();
    popAudit.classList.toggle('hidden');
  });
  document.addEventListener('click', (e) => {
    const wrap = document.getElementById('datasetPopoverWrap');
    if (wrap && !wrap.contains(e.target)) {
      popAudit.classList.add('hidden');
    }
  });

  // CSV Upload
  const fileInput = document.getElementById('csvFileInput');
  document.getElementById('btnUploadCSV').addEventListener('click', () => fileInput.click());
  fileInput.addEventListener('change', handleCSVUpload);

  // Team Info Modal
  const teamModal = document.getElementById('teamModal');
  const closeModal = () => teamModal.classList.add('hidden');
  document.getElementById('btnTeamInfo').addEventListener('click', () => teamModal.classList.remove('hidden'));
  document.getElementById('btnCloseModal').addEventListener('click', closeModal);
  document.getElementById('btnCloseModalFooter').addEventListener('click', closeModal);
  teamModal.addEventListener('click', (e) => {
    if (e.target === teamModal) closeModal();
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      closeModal();
      popAudit.classList.add('hidden');
    }
  });

  // Toast Close
  document.getElementById('btnCloseToast').addEventListener('click', () => {
    document.getElementById('toastBanner').classList.add('hidden');
  });
}

function bindSegmented(containerId, onChange) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.querySelectorAll('.seg-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      container.querySelectorAll('.seg-btn').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      onChange(btn.dataset.val);
    });
  });
}

function bindInlineSeg(containerId, onChange) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.querySelectorAll('button').forEach((btn) => {
    btn.addEventListener('click', () => {
      container.querySelectorAll('button').forEach((b) => b.classList.remove('active'));
      btn.classList.add('active');
      onChange(btn.dataset.val);
    });
  });
}

function setInlineSegActive(containerId, val) {
  const container = document.getElementById(containerId);
  if (!container) return;
  container.querySelectorAll('button').forEach((b) => {
    b.classList.toggle('active', b.dataset.val === val);
  });
}

function parseSizesText(raw) {
  return raw
    .split(/[\s,;]+/)
    .map((t) => parseInt(t.trim(), 10))
    .filter((n) => Number.isFinite(n) && n >= 1);
}

function arraysEqual(a, b) {
  if (a.length !== b.length) return false;
  for (let i = 0; i < a.length; i++) {
    if (a[i] !== b[i]) return false;
  }
  return true;
}

function updateBatchCountLabel() {
  const sizes = parseSizesText(document.getElementById('batchSizesInput').value);
  document.getElementById('batchCountLabel').textContent = `${sizes.length} titik`;
}

function maybeSwitchCachedPreset(presetKey) {
  if (!state.report || !state.report.presets || !state.report.presets[presetKey]) return;
  const cached = state.report.presets[presetKey];
  if (cached.sort_by !== state.config.sort_by || state.config.algorithm !== 'both' || state.config.scenario !== 'all') {
    return;
  }
  const switched = {
    ...state.report,
    config: {
      ...state.report.config,
      sizes: cached.sizes,
      mode: 'batch',
      algorithm: 'both',
      scenario: 'all',
      sort_by: cached.sort_by,
    },
    summary: cached.summary,
    results: cached.results,
  };
  applyReport(switched, false);
}

// Run Benchmark with Live NDJSON Streaming Progress
async function runExperiment() {
  if (state.isRunning) return;

  let sizes = [];
  if (state.config.mode === 'single') {
    const n = parseInt(document.getElementById('singleSizeInput').value, 10);
    if (!Number.isFinite(n) || n < 1) {
      showToast('Masukkan ukuran input tunggal (n >= 1) yang valid.');
      return;
    }
    sizes = [n];
  } else {
    sizes = parseSizesText(document.getElementById('batchSizesInput').value);
    if (sizes.length === 0) {
      showToast('Masukkan minimal satu ukuran input n pada daftar Batch Benchmark.');
      return;
    }
  }

  const payload = {
    algorithm: state.config.algorithm,
    sort_by: state.config.sort_by,
    mode: state.config.mode,
    scenario: state.config.scenario,
    sizes,
  };

  setRunningUI(true);

  try {
    const res = await fetch('/api/benchmark?stream=1', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });

    if (!res.ok) {
      const errData = await res.json().catch(() => ({}));
      throw new Error(errData.error || `HTTP ${res.status}`);
    }

    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buffer = '';

    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });

      let newlineIdx;
      while ((newlineIdx = buffer.indexOf('\n')) !== -1) {
        const line = buffer.slice(0, newlineIdx).trim();
        buffer = buffer.slice(newlineIdx + 1);
        if (!line) continue;

        const msg = JSON.parse(line);
        if (msg.type === 'progress' && msg.data) {
          updateProgressUI(msg.data);
        } else if (msg.type === 'complete' && msg.data) {
          applyReport(msg.data, true);
        }
      }
    }
  } catch (err) {
    showToast(`Eksekusi benchmark gagal: ${err.message}`);
  } finally {
    setRunningUI(false);
  }
}

function setRunningUI(running) {
  state.isRunning = running;
  const btn = document.getElementById('btnRunExperiment');
  const txt = document.getElementById('btnRunText');
  const prog = document.getElementById('progressContainer');
  const fill = document.getElementById('progressBarFill');

  btn.disabled = running;
  txt.textContent = running ? 'Menjalankan Benchmark...' : 'Jalankan Eksperimen';

  if (running) {
    prog.classList.remove('hidden');
    fill.style.width = '4%';
    document.getElementById('progressStatusText').textContent = 'Inisialisasi runtime.GC()...';
    document.getElementById('progressStepCounter').textContent = '0/0';
  } else {
    setTimeout(() => {
      if (!state.isRunning) prog.classList.add('hidden');
    }, 350);
  }
}

function updateProgressUI(ev) {
  const pct = ev.total > 0 ? Math.round((ev.completed / ev.total) * 100) : 0;
  document.getElementById('progressBarFill').style.width = `${pct}%`;
  document.getElementById('progressStatusText').textContent =
    `${scenarioLabel(ev.scenario)} · n = ${fmtInt(ev.current_n)}`;
  document.getElementById('progressStepCounter').textContent = `${ev.completed}/${ev.total}`;
}

// Apply Report to Dashboard State & Render All Views
function applyReport(report, fromLiveRun) {
  state.report = report;

  if (report.dataset_audit) {
    updateDatasetAuditUI(report.dataset_audit);
  }

  // Ensure chart sub-filters match available scenarios/algorithms in the report
  const availableScenarios = [...new Set((report.results || []).map((r) => r.scenario))];
  if (availableScenarios.length > 0 && !availableScenarios.includes(state.chart1.scenario)) {
    state.chart1.scenario = availableScenarios[0];
    setInlineSegActive('chart1ScenarioSeg', state.chart1.scenario);
  }

  const alg = report.config?.algorithm || 'both';
  if (alg === 'iterative') {
    state.chart2A.variant = 'iterative';
    state.chart2B.variant = 'iterative';
    setInlineSegActive('chart2AVariantSeg', 'iterative');
    setInlineSegActive('chart2BVariantSeg', 'iterative');
  } else if (alg === 'recursive') {
    state.chart2A.variant = 'recursive';
    state.chart2B.variant = 'recursive';
    setInlineSegActive('chart2AVariantSeg', 'recursive');
    setInlineSegActive('chart2BVariantSeg', 'recursive');
  }

  if (state.tableFilter !== 'all' && !availableScenarios.includes(state.tableFilter)) {
    state.tableFilter = 'all';
    setInlineSegActive('tableScenarioFilter', 'all');
  }

  updateKPICards(report);
  renderAllCharts();
  renderComparisonTable();

  if (report.preview) {
    state.preview = report.preview;
    state.previewSortBy = report.preview.sort_by || 'delivery_time';
    setInlineSegActive('previewSortToggle', state.previewSortBy);
    renderPreviewTables(report.preview);
  }

  const metaEl = document.getElementById('lastRunMeta');
  const modeStr = report.config?.mode === 'single' ? 'Single Run' : 'Batch Benchmark';
  const durStr = report.summary?.total_duration_ms
    ? ` · ${fmtDec2(report.summary.total_duration_ms / 1000)} dtk`
    : '';
  const savedStr = report.config?.mode === 'batch' ? ' · Tersimpan JSON' : '';
  metaEl.textContent = `${modeStr} · ${report.results?.length || 0} titik uji${durStr}${fromLiveRun ? savedStr : ''}`;
}

function currentReportSortBy() {
  return state.report?.config?.sort_by || state.config.sort_by || 'delivery_time';
}

// Dataset Audit Panel Updates
function updateDatasetAuditUI(audit) {
  state.datasetAudit = audit;

  const dot = document.getElementById('datasetStatusDot');
  dot.className = audit.is_fallback
    ? 'w-2 h-2 rounded-full bg-[#C2410C] inline-block'
    : 'w-2 h-2 rounded-full bg-[#15803D] inline-block';

  const shortSource = audit.is_fallback ? 'Fallback Sintetis' : 'Amazon Delivery';
  document.getElementById('headerDatasetLabel').textContent =
    `${fmtInt(audit.valid_rows)} baris valid · ${shortSource}`;

  const badge = document.getElementById('auditSourceBadge');
  badge.textContent = audit.is_fallback ? 'Sintetis' : 'CSV Valid';
  badge.className = audit.is_fallback ? 'badge-neutral mono-num' : 'badge-valid mono-num';

  document.getElementById('popSource').textContent = audit.source || 'Dataset/amazon_delivery.csv';
  document.getElementById('popRawRows').textContent = fmtInt(audit.raw_rows);
  document.getElementById('popFilteredRows').textContent = fmtInt(audit.filtered_rows);
  document.getElementById('popCorrectedRows').textContent = fmtInt(audit.corrected_neg_coord);
  document.getElementById('popValidRows').textContent = fmtInt(audit.valid_rows);
  document.getElementById('popTimeRange').textContent =
    `${fmtInt(audit.min_delivery_time)} – ${fmtInt(audit.max_delivery_time)} mnt (avg ${fmtDec2(audit.avg_delivery_time)})`;
  document.getElementById('popDistRange').textContent =
    `${fmtDec2(audit.min_distance_km)} – ${fmtDec2(audit.max_distance_km)} km (avg ${fmtDec2(audit.avg_distance_km)})`;

  document.getElementById('sideRawRows').textContent = fmtInt(audit.raw_rows);
  document.getElementById('sideFilteredRows').textContent = fmtInt(audit.filtered_rows);
  document.getElementById('sideValidRows').textContent = fmtInt(audit.valid_rows);
  document.getElementById('sidebarAuditTag').textContent = audit.is_fallback ? 'Fallback' : 'CSV Aktif';
}

// KPI Summary Cards
function updateKPICards(report) {
  const s = report.summary || {};
  const alg = report.config?.algorithm || 'both';

  // KPI 1: Average Speedup Ratio
  const kpiSpeedVal = document.getElementById('kpiSpeedupValue');
  const kpiSpeedSub = document.getElementById('kpiSpeedupSub');
  if (alg === 'both' && s.avg_speedup_ratio > 0) {
    kpiSpeedVal.textContent = `${fmtDec2(s.avg_speedup_ratio)}×`;
    if (s.avg_speedup_ratio >= 1.005) {
      const gain = ((s.avg_speedup_ratio - 1) * 100).toFixed(1);
      kpiSpeedSub.textContent = `Iteratif lebih cepat rata-rata +${gain}%`;
    } else if (s.avg_speedup_ratio <= 0.995) {
      const gain = ((1 / s.avg_speedup_ratio - 1) * 100).toFixed(1);
      kpiSpeedSub.textContent = `Rekursif lebih cepat rata-rata +${gain}%`;
    } else {
      kpiSpeedSub.textContent = 'Performa setara di seluruh titik uji';
    }
  } else {
    kpiSpeedVal.textContent = alg === 'iterative' ? 'Iteratif' : 'Rekursif';
    kpiSpeedSub.textContent = 'Mode algoritma tunggal (tanpa rasio)';
  }

  // KPI 2: Fastest Time at Max n
  document.getElementById('kpiMaxNBadge').textContent = `n = ${fmtInt(s.max_n_tested)}`;
  if (s.fastest_at_max_n_us > 0) {
    const valStr = s.fastest_at_max_n_ms >= 1.0
      ? `${fmtDec2(s.fastest_at_max_n_ms)} ms`
      : `${fmtDec2(s.fastest_at_max_n_us)} µs`;
    document.getElementById('kpiFastestValue').textContent = valStr;
    document.getElementById('kpiFastestSub').textContent =
      `${s.fastest_at_max_n_label || ''} (${fmtInt(s.fastest_at_max_n_us)} µs)`;
  } else {
    document.getElementById('kpiFastestValue').textContent = '—';
    document.getElementById('kpiFastestSub').textContent = 'Durasi pure timing rata-rata';
  }

  // KPI 3: C(n) Empirical vs Theory Accuracy
  if (s.avg_cn_accuracy_pct > 0) {
    document.getElementById('kpiAccuracyValue').textContent = `${fmtDec2(s.avg_cn_accuracy_pct)}%`;
  } else {
    document.getElementById('kpiAccuracyValue').textContent = '100,00%';
  }
  const maxRows = (report.results || []).filter((r) => r.n === s.max_n_tested);
  if (maxRows.length > 0) {
    const sampleRow = maxRows[maxRows.length - 1];
    const empCn = sampleRow.recursive?.comparisons ?? sampleRow.iterative?.comparisons ?? 0;
    document.getElementById('kpiAccuracySub').textContent =
      `C(${fmtInt(s.max_n_tested)}) = ${fmtInt(empCn)} operasi (${sampleRow.scenario})`;
  }

  // KPI 4: Output Match & Call Stack Depth
  const matchBadge = document.getElementById('kpiMatchBadge');
  if (s.all_outputs_match) {
    matchBadge.className = 'badge-valid';
    matchBadge.innerHTML = `
      <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
        <polyline points="20 6 9 17 4 12" />
      </svg>
      <span>${alg === 'both' ? '100% Match' : 'Sorted Valid'}</span>
    `;
  } else {
    matchBadge.className = 'badge-neutral';
    matchBadge.textContent = 'Mismatch';
  }

  const iterDepth = s.max_iterative_depth || (alg !== 'recursive' ? 1 : '—');
  const recDepth = s.max_recursive_depth || '—';
  document.getElementById('kpiStackValue').textContent = `${iterDepth} vs ${recDepth}`;
  document.getElementById('kpiStackSub').textContent =
    `Max stack depth pada n = ${fmtInt(s.max_n_tested)} (Stable Sort)`;
}

// Chart Rendering Helpers
function buildEditorialChartOptions({ xTitle, yTitle, yScaleType, unitSuffix }) {
  const isLog = yScaleType === 'logarithmic';
  return {
    responsive: true,
    maintainAspectRatio: false,
    layout: {
      padding: {
        top: 6,
        right: 10,
        bottom: 2,
        left: 8,
      },
    },
    interaction: {
      mode: 'index',
      intersect: false,
    },
    plugins: {
      legend: {
        display: true,
        position: 'top',
        align: 'end',
        labels: {
          boxWidth: 12,
          boxHeight: 12,
          useBorderRadius: true,
          borderRadius: 2,
          color: COLORS.ink,
          font: {
            family: "'Plus Jakarta Sans', sans-serif",
            size: 12,
            weight: '500',
          },
          padding: 16,
        },
      },
      tooltip: {
        backgroundColor: COLORS.ink,
        titleColor: '#F8FAFC',
        bodyColor: '#F8FAFC',
        borderColor: '#334155',
        borderWidth: 1,
        cornerRadius: 6,
        padding: 11,
        titleFont: {
          family: "'Plus Jakarta Sans', sans-serif",
          size: 12,
          weight: '600',
        },
        bodyFont: {
          family: "'JetBrains Mono', monospace",
          size: 11.5,
        },
        callbacks: {
          title: (items) => {
            if (!items.length) return '';
            return `Ukuran Input n = ${items[0].label}`;
          },
          label: (ctx) => {
            const val = ctx.parsed.y;
            if (val === null || val === undefined) return '';
            const formatted = unitSuffix === 'operasi' ? fmtInt(val) : fmtDec3(val);
            return ` ${ctx.dataset.label}: ${formatted} ${unitSuffix}`;
          },
        },
      },
    },
    scales: {
      x: {
        grid: {
          display: false,
        },
        border: {
          color: COLORS.axisBorder,
        },
        title: {
          display: true,
          text: xTitle,
          color: COLORS.ink,
          font: {
            family: "'Plus Jakarta Sans', sans-serif",
            size: 12,
            weight: '600',
          },
          padding: { top: 8 },
        },
        ticks: {
          color: COLORS.muted,
          font: {
            family: "'JetBrains Mono', monospace",
            size: 11,
          },
        },
      },
      y: {
        type: isLog ? 'logarithmic' : 'linear',
        beginAtZero: !isLog,
        border: {
          display: false,
          dash: [4, 4],
        },
        grid: {
          color: COLORS.grid,
          tickLength: 0,
        },
        title: {
          display: true,
          text: yTitle,
          color: COLORS.ink,
          font: {
            family: "'Plus Jakarta Sans', sans-serif",
            size: 12,
            weight: '600',
          },
          padding: { bottom: 6 },
        },
        ticks: {
          color: COLORS.muted,
          font: {
            family: "'JetBrains Mono', monospace",
            size: 11,
          },
          callback: (value) => {
            if (isLog) {
              // Show crisp 1, 2, 5 multiples on log scale to avoid visual clutter
              const num = Number(value);
              if (num <= 0) return '';
              const exp = Math.floor(Math.log10(num));
              const mantissa = Math.round((num / Math.pow(10, exp)) * 100) / 100;
              if (![1, 2, 5].includes(mantissa)) return '';
            }
            if (unitSuffix === 'operasi') return fmtInt(value);
            return Number(value) >= 100 ? fmtInt(value) : fmtDec2(value);
          },
        },
      },
    },
  };
}

function safeMetricVal(val, scaleType) {
  if (val === null || val === undefined) return null;
  if (scaleType === 'logarithmic' && val <= 0) return 0.01;
  return val;
}

function renderAllCharts() {
  if (!state.report) return;
  renderChart1();
  renderChart2A();
  renderChart2B();
}

// Chart 1: Iterative vs Recursive Running Time
function renderChart1() {
  if (!state.report || !window.Chart) return;
  const ctx = document.getElementById('canvasRuntimeMain').getContext('2d');

  let rows = (state.report.results || []).filter((r) => r.scenario === state.chart1.scenario);
  if (rows.length === 0 && (state.report.results || []).length > 0) {
    state.chart1.scenario = state.report.results[0].scenario;
    setInlineSegActive('chart1ScenarioSeg', state.chart1.scenario);
    rows = state.report.results.filter((r) => r.scenario === state.chart1.scenario);
  }
  rows.sort((a, b) => a.n - b.n);

  const unit = state.chart1.unit; // 'us' | 'ms'
  const unitLabel = unit === 'ms' ? 'ms' : 'µs';
  const scaleType = state.chart1.scale;
  const singlePoint = rows.length === 1;

  document.getElementById('chart1Subtitle').textContent =
    `Skenario: ${scenarioLabel(state.chart1.scenario)} · Kriteria: ${sortKeyLabel(currentReportSortBy())} · Rata-rata Pure Timing`;

  const labels = rows.map((r) => fmtInt(r.n));
  const datasets = [];

  if (rows.some((r) => r.iterative)) {
    datasets.push({
      label: 'Merge Sort Iteratif (Bottom-Up)',
      data: rows.map((r) => {
        if (!r.iterative) return null;
        const v = unit === 'ms' ? r.iterative.avg_ms : r.iterative.avg_us;
        return safeMetricVal(v, scaleType);
      }),
      borderColor: COLORS.iter,
      backgroundColor: COLORS.iterFill,
      borderWidth: 2.2,
      pointBackgroundColor: '#FFFFFF',
      pointBorderColor: COLORS.iter,
      pointBorderWidth: 2,
      pointRadius: singlePoint ? 6 : 3.8,
      pointHoverRadius: 6,
      fill: true,
      tension: 0.18,
    });
  }

  if (rows.some((r) => r.recursive)) {
    datasets.push({
      label: 'Merge Sort Rekursif (Top-Down)',
      data: rows.map((r) => {
        if (!r.recursive) return null;
        const v = unit === 'ms' ? r.recursive.avg_ms : r.recursive.avg_us;
        return safeMetricVal(v, scaleType);
      }),
      borderColor: COLORS.rec,
      backgroundColor: COLORS.recFill,
      borderWidth: 2.2,
      pointStyle: 'rectRot',
      pointBackgroundColor: '#FFFFFF',
      pointBorderColor: COLORS.rec,
      pointBorderWidth: 2,
      pointRadius: singlePoint ? 6.5 : 4.2,
      pointHoverRadius: 6.5,
      fill: true,
      tension: 0.18,
    });
  }

  if (state.chart1.instance) {
    state.chart1.instance.destroy();
  }

  const opts = buildEditorialChartOptions({
    xTitle: 'Ukuran Input Data Pengiriman (n)',
    yTitle: `Waktu Eksekusi (${unitLabel})`,
    yScaleType: scaleType,
    unitSuffix: unitLabel,
  });
  opts.plugins.legend.display = false; // Uses crisp top inline legend bar on Card 1

  state.chart1.instance = new Chart(ctx, {
    type: 'line',
    data: { labels, datasets },
    options: opts,
  });
}

// Chart 2A: Best vs Average vs Worst Case Running Time
function renderChart2A() {
  if (!state.report || !window.Chart) return;
  const ctx = document.getElementById('canvasScenarioTime').getContext('2d');

  const variant = state.chart2A.variant; // 'iterative' | 'recursive'
  const scaleType = state.chart2A.scale;
  const allRows = state.report.results || [];
  const sizes = [...new Set(allRows.map((r) => r.n))].sort((a, b) => a - b);
  const singlePoint = sizes.length === 1;

  const variantTitle = variant === 'iterative' ? 'Merge Sort Iteratif (Bottom-Up)' : 'Merge Sort Rekursif (Top-Down)';
  document.getElementById('chart2ASubtitle').textContent =
    `Varian: ${variantTitle} · Kriteria: ${sortKeyLabel(currentReportSortBy())} · Satuan Mikrodetik (µs)`;

  const getSeries = (sc) => sizes.map((n) => {
    const found = allRows.find((r) => r.n === n && r.scenario === sc);
    const m = found ? found[variant] : null;
    return m ? safeMetricVal(m.avg_us, scaleType) : null;
  });

  const scenarioSpecs = [
    {
      key: 'worst',
      label: 'Worst Case (Permutasi Anti-Merge)',
      color: COLORS.rec,
      dash: [],
      pointStyle: 'circle',
    },
    {
      key: 'average',
      label: 'Average Case (Urutan Alami Dataset)',
      color: COLORS.iter,
      dash: [],
      pointStyle: 'rectRot',
    },
    {
      key: 'best',
      label: 'Best Case (Terurut Menaik)',
      color: COLORS.slate,
      dash: [5, 4],
      pointStyle: 'triangle',
    },
  ];

  const datasets = [];
  for (const spec of scenarioSpecs) {
    const data = getSeries(spec.key);
    if (data.some((v) => v !== null)) {
      datasets.push({
        label: spec.label,
        data,
        borderColor: spec.color,
        backgroundColor: spec.color,
        borderWidth: 2,
        borderDash: spec.dash,
        pointStyle: spec.pointStyle,
        pointBackgroundColor: '#FFFFFF',
        pointBorderColor: spec.color,
        pointBorderWidth: 1.8,
        pointRadius: singlePoint ? 6 : 3.6,
        pointHoverRadius: 6,
        fill: false,
        tension: 0.16,
      });
    }
  }

  if (state.chart2A.instance) {
    state.chart2A.instance.destroy();
  }

  state.chart2A.instance = new Chart(ctx, {
    type: 'line',
    data: {
      labels: sizes.map((n) => fmtInt(n)),
      datasets,
    },
    options: buildEditorialChartOptions({
      xTitle: 'Ukuran Input Data Pengiriman (n)',
      yTitle: 'Waktu Eksekusi (µs)',
      yScaleType: scaleType,
      unitSuffix: 'µs',
    }),
  });
}

// Chart 2B: Basic Operation Count C(n) Empirical vs Theoretical Curves
function renderChart2B() {
  if (!state.report || !window.Chart) return;
  const ctx = document.getElementById('canvasCnTheory').getContext('2d');

  const variant = state.chart2B.variant; // 'recursive' | 'iterative'
  const scaleType = state.chart2B.scale;
  const allRows = state.report.results || [];
  const sizes = [...new Set(allRows.map((r) => r.n))].sort((a, b) => a - b);
  const singlePoint = sizes.length === 1;

  const getEmpCn = (sc) => sizes.map((n) => {
    const found = allRows.find((r) => r.n === n && r.scenario === sc);
    const m = found ? found[variant] : null;
    return m ? safeMetricVal(m.comparisons, scaleType) : null;
  });

  const theoWorst = sizes.map((n) => {
    const row = allRows.find((r) => r.n === n);
    const val = row ? row.theoretical_worst_cn : (n * Math.log2(n) - n + 1);
    return safeMetricVal(Math.round(val), scaleType);
  });

  const theoBest = sizes.map((n) => {
    const row = allRows.find((r) => r.n === n);
    const val = row ? row.theoretical_best_cn : (0.5 * n * Math.log2(n));
    return safeMetricVal(Math.round(val), scaleType);
  });

  const datasets = [];

  const empWorst = getEmpCn('worst');
  if (empWorst.some((v) => v !== null)) {
    datasets.push({
      label: 'C(n) Empiris — Worst Case',
      data: empWorst,
      borderColor: COLORS.rec,
      backgroundColor: COLORS.rec,
      borderWidth: 2.2,
      pointBackgroundColor: '#FFFFFF',
      pointBorderColor: COLORS.rec,
      pointBorderWidth: 2,
      pointRadius: singlePoint ? 6 : 3.8,
      fill: false,
      tension: 0.14,
    });
  }

  datasets.push({
    label: 'Teoritis Maks: n log₂ n − n + 1',
    data: theoWorst,
    borderColor: COLORS.ink,
    backgroundColor: COLORS.ink,
    borderWidth: 1.5,
    borderDash: [6, 4],
    pointRadius: singlePoint ? 4 : 0,
    pointHoverRadius: 4,
    fill: false,
    tension: 0.14,
  });

  const empAvg = getEmpCn('average');
  if (empAvg.some((v) => v !== null)) {
    datasets.push({
      label: 'C(n) Empiris — Average Case',
      data: empAvg,
      borderColor: COLORS.iter,
      backgroundColor: COLORS.iter,
      borderWidth: 2.1,
      pointStyle: 'rectRot',
      pointBackgroundColor: '#FFFFFF',
      pointBorderColor: COLORS.iter,
      pointBorderWidth: 2,
      pointRadius: singlePoint ? 6 : 3.8,
      fill: false,
      tension: 0.14,
    });
  }

  const empBest = getEmpCn('best');
  if (empBest.some((v) => v !== null)) {
    datasets.push({
      label: 'C(n) Empiris — Best Case',
      data: empBest,
      borderColor: COLORS.slate,
      backgroundColor: COLORS.slate,
      borderWidth: 2,
      pointStyle: 'triangle',
      pointBackgroundColor: '#FFFFFF',
      pointBorderColor: COLORS.slate,
      pointBorderWidth: 1.8,
      pointRadius: singlePoint ? 6 : 3.8,
      fill: false,
      tension: 0.14,
    });
  }

  datasets.push({
    label: 'Teoritis Min: ½ n log₂ n',
    data: theoBest,
    borderColor: COLORS.muted,
    backgroundColor: COLORS.muted,
    borderWidth: 1.5,
    borderDash: [3, 3],
    pointRadius: singlePoint ? 4 : 0,
    pointHoverRadius: 4,
    fill: false,
    tension: 0.14,
  });

  if (state.chart2B.instance) {
    state.chart2B.instance.destroy();
  }

  state.chart2B.instance = new Chart(ctx, {
    type: 'line',
    data: {
      labels: sizes.map((n) => fmtInt(n)),
      datasets,
    },
    options: buildEditorialChartOptions({
      xTitle: 'Ukuran Input Data Pengiriman (n)',
      yTitle: 'Jumlah Perbandingan Kunci C(n)',
      yScaleType: scaleType,
      unitSuffix: 'operasi',
    }),
  });
}

// High-Resolution 2x Publication PNG Exporter (Solid White Background + Header + Legend + Footer)
function exportChartPublicationPNG(chart, { filename, title, subtitle }) {
  const srcCanvas = chart.canvas;
  const cssW = srcCanvas.clientWidth || 900;
  const cssH = srcCanvas.clientHeight || 350;
  const scale = 2;

  const padX = 44 * scale;
  const headerH = 104 * scale;
  const footerH = 42 * scale;
  const chartW = Math.max(cssW * scale, 1400);
  const chartH = Math.round((chartW / cssW) * cssH);

  const outCanvas = document.createElement('canvas');
  outCanvas.width = chartW + padX * 2;
  outCanvas.height = headerH + chartH + footerH;

  const ctx = outCanvas.getContext('2d');

  // Solid Pure White Canvas
  ctx.fillStyle = '#FFFFFF';
  ctx.fillRect(0, 0, outCanvas.width, outCanvas.height);

  // Outer Editorial Hairline Frame
  ctx.strokeStyle = '#E2E8F0';
  ctx.lineWidth = 2;
  ctx.strokeRect(1, 1, outCanvas.width - 2, outCanvas.height - 2);

  // Title
  ctx.fillStyle = '#0F172A';
  ctx.font = `600 ${17 * scale}px "Plus Jakarta Sans", sans-serif`;
  ctx.fillText(title, padX, 38 * scale);

  // Subtitle
  ctx.fillStyle = '#64748B';
  ctx.font = `400 ${12 * scale}px "Plus Jakarta Sans", sans-serif`;
  ctx.fillText(subtitle, padX, 60 * scale);

  // Custom Series Legend Strip (ensures legend is always present even when Chart 1 hides built-in legend)
  let legendX = padX;
  const legendY = 83 * scale;
  ctx.font = `500 ${11.5 * scale}px "Plus Jakarta Sans", sans-serif`;
  (chart.data.datasets || []).forEach((ds) => {
    ctx.fillStyle = ds.borderColor || '#0F172A';
    if (ds.borderDash && ds.borderDash.length > 0) {
      ctx.fillRect(legendX, legendY - 5 * scale, 7 * scale, 2.5 * scale);
      ctx.fillRect(legendX + 10 * scale, legendY - 5 * scale, 7 * scale, 2.5 * scale);
    } else {
      ctx.fillRect(legendX, legendY - 7 * scale, 12 * scale, 8 * scale);
    }
    legendX += 19 * scale;
    ctx.fillStyle = '#334155';
    ctx.fillText(ds.label, legendX, legendY);
    legendX += ctx.measureText(ds.label).width + 22 * scale;
  });

  // Divider below header
  ctx.strokeStyle = '#E2E8F0';
  ctx.lineWidth = 1.5;
  ctx.beginPath();
  ctx.moveTo(padX, 96 * scale);
  ctx.lineTo(outCanvas.width - padX, 96 * scale);
  ctx.stroke();

  // Draw High-DPI Chart Canvas
  ctx.drawImage(srcCanvas, padX, headerH, chartW, chartH);

  // Footer Attribution
  ctx.fillStyle = '#64748B';
  ctx.font = `400 ${10.5 * scale}px "JetBrains Mono", monospace`;
  ctx.fillText(
    'Tubes Analisis Kompleksitas Algoritma · S1IF-13-05 / MIH · Amazon Delivery Dataset (Go Benchmark Engine)',
    padX,
    headerH + chartH + 26 * scale
  );

  const link = document.createElement('a');
  link.download = filename;
  link.href = outCanvas.toDataURL('image/png', 1.0);
  link.click();
}

// Comparison Table Rendering
function renderComparisonTable() {
  const tbody = document.getElementById('comparisonTableBody');
  if (!state.report || !state.report.results || state.report.results.length === 0) {
    tbody.innerHTML = `
      <tr>
        <td colspan="9" class="text-center text-[#64748B] py-10">
          Belum ada data eksperimen. Klik "Jalankan Eksperimen" pada panel kiri.
        </td>
      </tr>
    `;
    return;
  }

  let rows = [...state.report.results];
  if (state.tableFilter !== 'all') {
    rows = rows.filter((r) => r.scenario === state.tableFilter);
  }

  const scenarioOrder = { best: 1, average: 2, worst: 3 };
  rows.sort((a, b) => (a.n - b.n) || ((scenarioOrder[a.scenario] || 9) - (scenarioOrder[b.scenario] || 9)));

  tbody.innerHTML = rows.map((r) => {
    const iterTimeCell = r.iterative
      ? `<div class="font-medium text-[#0F172A]">${fmtDec2(r.iterative.avg_us)} µs</div>
         <div class="text-[11px] text-[#64748B]">${fmtDec3(r.iterative.avg_ms)} ms</div>`
      : '<span class="text-[#94A3B8]">—</span>';

    const recTimeCell = r.recursive
      ? `<div class="font-medium text-[#0F172A]">${fmtDec2(r.recursive.avg_us)} µs</div>
         <div class="text-[11px] text-[#64748B]">${fmtDec3(r.recursive.avg_ms)} ms</div>`
      : '<span class="text-[#94A3B8]">—</span>';

    let speedupCell = '<span class="text-[#94A3B8]">—</span>';
    if (r.iterative && r.recursive && r.speedup_ratio > 0) {
      const winner = r.faster_variant === 'iterative'
        ? '<span class="text-[10.5px] text-[#1E40AF] block">Iteratif unggul</span>'
        : r.faster_variant === 'recursive'
          ? '<span class="text-[10.5px] text-[#C2410C] block">Rekursif unggul</span>'
          : '<span class="text-[10.5px] text-[#64748B] block">Setara</span>';
      speedupCell = `<div class="font-semibold text-[#0F172A]">${fmtDec2(r.speedup_ratio)}×</div>${winner}`;
    }

    const iterCn = r.iterative ? fmtInt(r.iterative.comparisons) : '—';
    const recCn = r.recursive ? fmtInt(r.recursive.comparisons) : '—';
    const theoCn = fmtInt(r.theoretical_cn);

    const validBadge = r.output_match
      ? `<span class="badge-valid">
           <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
             <polyline points="20 6 9 17 4 12" />
           </svg>
           <span>Match</span>
         </span>`
      : '<span class="badge-neutral">Invalid</span>';

    return `
      <tr>
        <td class="text-right mono-num font-semibold text-[#0F172A]">${fmtInt(r.n)}</td>
        <td class="text-left">
          <span class="badge-neutral">${scenarioLabel(r.scenario)}</span>
        </td>
        <td class="text-right mono-num">${iterTimeCell}</td>
        <td class="text-right mono-num">${recTimeCell}</td>
        <td class="text-right mono-num">${speedupCell}</td>
        <td class="text-right mono-num text-[#0F172A]">${iterCn}</td>
        <td class="text-right mono-num text-[#0F172A]">${recCn}</td>
        <td class="text-right mono-num text-[#475569]" title="Rumus: ${r.theoretical_formula || ''}">${theoCn}</td>
        <td class="text-center">${validBadge}</td>
      </tr>
    `;
  }).join('');
}

// Preview Top-10 Fastest/Nearest & Top-10 Slowest/Farthest
async function fetchPreviewOnly(sortBy) {
  try {
    const res = await fetch(`/api/preview?sort_by=${encodeURIComponent(sortBy)}`);
    if (!res.ok) return;
    const preview = await res.json();
    state.preview = preview;
    renderPreviewTables(preview);
  } catch (_) {
    // non-fatal
  }
}

function renderPreviewTables(preview) {
  if (!preview) return;
  const byDist = preview.sort_by === 'distance_km';

  document.getElementById('previewSubtitle').textContent =
    `Diurutkan dari ${fmtInt(preview.total_sorted)} data pengiriman Amazon Delivery berdasarkan ${sortKeyLabel(preview.sort_by)}`;

  document.getElementById('previewAscTitle').textContent = byDist
    ? '10 Pengiriman Jarak Terdekat (Ascending #1 – #10)'
    : '10 Pengiriman Waktu Tercepat (Ascending #1 – #10)';

  document.getElementById('previewDescTitle').textContent = byDist
    ? '10 Pengiriman Jarak Terjauh (Urutan Terbesar)'
    : '10 Pengiriman Waktu Terlama (Urutan Terbesar)';

  const renderRows = (items) => (items || []).map((item) => `
    <tr>
      <td class="text-right mono-num text-[#64748B] font-medium">#${fmtInt(item.rank)}</td>
      <td class="text-left mono-num font-medium text-[#0F172A]">${escapeHtml(item.order_id)}</td>
      <td class="text-left text-[#334155]">${escapeHtml(item.category)}</td>
      <td class="text-left text-[#475569]">${escapeHtml(item.area)} · <span class="text-[#64748B]">${escapeHtml(item.traffic)}</span></td>
      <td class="text-left text-[#475569]">${escapeHtml(item.vehicle)}</td>
      <td class="text-right mono-num ${!byDist ? 'font-semibold text-[#1E40AF]' : 'text-[#334155]'}">${fmtInt(item.delivery_time)}</td>
      <td class="text-right mono-num ${byDist ? 'font-semibold text-[#1E40AF]' : 'text-[#334155]'}">${fmtDec2(item.distance_km)}</td>
    </tr>
  `).join('');

  document.getElementById('previewAscBody').innerHTML = renderRows(preview.top_asc);
  document.getElementById('previewDescBody').innerHTML = renderRows(preview.top_desc);
}

// CSV & JSON Exports
function exportResultsCSV() {
  if (!state.report || !state.report.results?.length) {
    showToast('Belum ada hasil benchmark untuk diekspor.');
    return;
  }
  const headers = [
    'n',
    'scenario',
    'sort_by',
    'iterative_avg_us',
    'iterative_avg_ms',
    'recursive_avg_us',
    'recursive_avg_ms',
    'speedup_ratio',
    'cn_iterative',
    'cn_recursive',
    'cn_theoretical',
    'stack_iterative',
    'stack_recursive',
    'output_match',
  ];

  const lines = [headers.join(',')];
  for (const r of state.report.results) {
    lines.push([
      r.n,
      r.scenario,
      r.sort_by,
      r.iterative ? r.iterative.avg_us.toFixed(3) : '',
      r.iterative ? r.iterative.avg_ms.toFixed(6) : '',
      r.recursive ? r.recursive.avg_us.toFixed(3) : '',
      r.recursive ? r.recursive.avg_ms.toFixed(6) : '',
      r.speedup_ratio ? r.speedup_ratio.toFixed(4) : '',
      r.iterative ? r.iterative.comparisons : '',
      r.recursive ? r.recursive.comparisons : '',
      Math.round(r.theoretical_cn),
      r.iterative ? r.iterative.max_stack_depth : '',
      r.recursive ? r.recursive.max_stack_depth : '',
      r.output_match,
    ].join(','));
  }

  downloadBlob(
    new Blob([lines.join('\n')], { type: 'text/csv;charset=utf-8;' }),
    `benchmark_mergesort_${currentReportSortBy()}.csv`
  );
}

function exportResultsJSON() {
  if (!state.report) {
    showToast('Belum ada hasil benchmark untuk diekspor.');
    return;
  }
  downloadBlob(
    new Blob([JSON.stringify(state.report, null, 2)], { type: 'application/json;charset=utf-8;' }),
    'benchmark_results.json'
  );
}

function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

// CSV Dataset Upload Handler
async function handleCSVUpload(e) {
  const file = e.target.files?.[0];
  e.target.value = '';
  if (!file) return;

  const formData = new FormData();
  formData.append('file', file);

  showToast(`Memvalidasi dan memuat dataset "${file.name}"...`);
  try {
    const res = await fetch('/api/upload', {
      method: 'POST',
      body: formData,
    });
    const data = await res.json();
    if (!res.ok) {
      throw new Error(data.error || 'Gagal memproses file CSV');
    }

    if (data.dataset) {
      updateDatasetAuditUI(data.dataset);
    }
    if (data.preview) {
      state.preview = data.preview;
      renderPreviewTables(data.preview);
    }
    showToast(
      `Dataset diperbarui (${file.name}): ${fmtInt(data.dataset.valid_rows)} baris valid dari ${fmtInt(data.dataset.raw_rows)} baris mentah.`
    );
  } catch (err) {
    showToast(`Upload CSV ditolak: ${err.message}`);
  }
}

// Pseudocode Code-Cards Renderer
function renderPseudocodeTables() {
  const iterLines = [
    { code: 'func MergeSortIterative(arr []DeliveryRecord, key SortKey) {' },
    { code: '    n := len(arr)' },
    { code: '    if n <= 1 { return }' },
    { code: '    aux := make([]DeliveryRecord, n) // 1x alokasi O(n)' },
    { code: '' },
    { code: '    for width := 1; width < n; width *= 2 {' },
    { code: '        for left := 0; left < n-width; left += 2 * width {' },
    { code: '            mid := left + width - 1' },
    { code: '            right := min(left + 2*width - 1, n - 1)' },
    { code: '            merge(arr, aux, left, mid, right, key)' },
    { code: '        }' },
    { code: '    }' },
    { code: '}' },
  ];

  const recLines = [
    { code: 'func MergeSortRecursive(arr []DeliveryRecord, key SortKey) {' },
    { code: '    n := len(arr)' },
    { code: '    if n <= 1 { return }' },
    { code: '    aux := make([]DeliveryRecord, n) // 1x alokasi O(n)' },
    { code: '    sortTopDown(arr, aux, 0, n-1, key)' },
    { code: '}' },
    { code: '' },
    { code: 'func sortTopDown(arr, aux []DeliveryRecord, left, right int, key SortKey) {' },
    { code: '    if left >= right { return }' },
    { code: '    mid := left + (right - left) / 2' },
    { code: '    sortTopDown(arr, aux, left, mid, key)' },
    { code: '    sortTopDown(arr, aux, mid+1, right, key)' },
    { code: '    merge(arr, aux, left, mid, right, key)' },
    { code: '}' },
  ];

  const mergeLines = [
    { code: 'func merge(arr, aux []DeliveryRecord, left, mid, right int, key SortKey) {' },
    { code: '    for k := left; k <= right; k++ { aux[k] = arr[k] }' },
    { code: '    i, j := left, mid + 1' },
    { code: '    for k := left; k <= right; k++ {' },
    { code: '        if i > mid {' },
    { code: '            arr[k] = aux[j]; j++' },
    { code: '        } else if j > right {' },
    { code: '            arr[k] = aux[i]; i++' },
    { code: '        } else if keyVal(aux[i], key) <= keyVal(aux[j], key) { // <-- Operasi Dasar C(n)', highlight: true },
    { code: '            arr[k] = aux[i]; i++                                // <-- Stable Sort (<=)', highlight: true },
    { code: '        } else {' },
    { code: '            arr[k] = aux[j]; j++' },
    { code: '        }' },
    { code: '    }' },
    { code: '}' },
  ];

  const fillTable = (id, lines) => {
    const el = document.getElementById(id);
    if (!el) return;
    el.innerHTML = lines.map((ln, idx) => `
      <tr class="${ln.highlight ? 'basic-op-row' : ''}">
        <td class="line-no">${idx + 1}</td>
        <td class="line-code">${escapeHtml(ln.code)}</td>
      </tr>
    `).join('');
  };

  fillTable('codeIterativeTable', iterLines);
  fillTable('codeRecursiveTable', recLines);
  fillTable('codeMergeTable', mergeLines);
}

function showToast(msg) {
  const banner = document.getElementById('toastBanner');
  document.getElementById('toastMessage').textContent = msg;
  banner.classList.remove('hidden');
}

function escapeHtml(str) {
  return String(str ?? '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}
