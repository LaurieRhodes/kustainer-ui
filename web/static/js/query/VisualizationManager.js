/**
 * VisualizationManager.js
 * 
 * Renders query result visualizations driven by the KQL render operator.
 * Supports: columnchart, barchart, linechart, areachart, stackedareachart,
 *           piechart, scatterchart, timechart, anomalychart, card.
 *
 * Data flow:
 *   Go backend detects the render annotation → passes VizConfig to template
 *   → template serialises config + result data into JS globals
 *   → this module reads both and builds a Chart.js (or custom) visualization.
 */

export const VisualizationManager = (() => {
    // ========================================================================
    // PRIVATE STATE
    // ========================================================================

    let currentChart = null;
    let _chartCanvas = null;

    // D3 colour palette (Tableau10) — much richer than 6 hardcoded colours
    const PALETTE = [
        '#4e79a7', '#f28e2b', '#e15759', '#76b7b2', '#59a14f',
        '#edc948', '#b07aa1', '#ff9da7', '#9c755f', '#bab0ac',
        '#5778a4', '#e49444', '#d1615d', '#85b6b2', '#6a9f58',
        '#e7ca60', '#a87c9f', '#f1a2a9', '#967662', '#b8b0a8'
    ];

    // ========================================================================
    // COLUMN TYPE HELPERS
    // ========================================================================

    /**
     * Resolve the effective type string from a column object.
     * The template provides both 'type' (DataType) and 'columnType' (ColumnType).
     * The emulator may populate either or both.
     */
    function resolveType(col) {
        return col.type || col.columnType || '';
    }

    function isNumeric(type) {
        if (!type) return false;
        const t = type.toLowerCase();
        return ['int32', 'int64', 'long', 'real', 'double', 'decimal', 'float', 'int'].some(n => t.includes(n));
    }

    function isDatetime(type) {
        if (!type) return false;
        const t = type.toLowerCase();
        return t.includes('datetime') || t.includes('date') || t.includes('timespan');
    }

    function isString(type) {
        if (!type) return false;
        const t = type.toLowerCase();
        return t.includes('string') || t.includes('guid');
    }


    function parseNumeric(val) {
        if (val === null || val === undefined || val === '') return null;
        const n = Number(val);
        return isNaN(n) ? null : n;
    }

    function parseDate(val) {
        if (val === null || val === undefined || val === '') return null;
        const d = new Date(val);
        return isNaN(d.getTime()) ? null : d;
    }

    // ========================================================================
    // COLUMN ROLE DETECTION (Kusto auto-detection rules)
    // ========================================================================

    /**
     * Determine column roles for a given visualization type.
     * Returns { xIdx, yIdxs, seriesIdxs }
     */
    function detectColumnRoles(vizType, columns, config) {
        const n = columns.length;
        if (n === 0) return { xIdx: -1, yIdxs: [], seriesIdxs: [] };

        // Explicit config overrides auto-detection
        let xIdx = -1;
        let yIdxs = [];
        let seriesIdxs = [];

        // Resolve explicit xcolumn
        if (config.XColumn) {
            xIdx = columns.findIndex(c => c.name === config.XColumn);
        }

        // Resolve explicit ycolumns (comma-separated)
        if (config.YColumns) {
            const names = String(config.YColumns).split(',').map(s => s.trim());
            yIdxs = names.map(name => columns.findIndex(c => c.name === name)).filter(i => i >= 0);
        }

        // Resolve explicit series
        if (config.Series) {
            const names = String(config.Series).split(',').map(s => s.trim());
            seriesIdxs = names.map(name => columns.findIndex(c => c.name === name)).filter(i => i >= 0);
        }

        // Auto-detect based on visualization type
        const vt = (vizType || '').toLowerCase();

        if (vt === 'timechart' || vt === 'anomalychart') {
            // x = first datetime column
            if (xIdx < 0) {
                xIdx = columns.findIndex(c => isDatetime(resolveType(c)));
                if (xIdx < 0) xIdx = 0; // fallback
            }
            // y = all numeric columns not already assigned
            if (yIdxs.length === 0) {
                yIdxs = columns.map((c, i) => i)
                    .filter(i => i !== xIdx && !seriesIdxs.includes(i) && isNumeric(resolveType(columns[i])));
            }
            // series = string columns not already assigned
            if (seriesIdxs.length === 0) {
                seriesIdxs = columns.map((c, i) => i)
                    .filter(i => i !== xIdx && !yIdxs.includes(i) && isString(resolveType(columns[i])));
            }
        } else if (vt === 'piechart') {
            // First column = labels (colour axis), second numeric = values
            if (xIdx < 0) xIdx = 0;
            if (yIdxs.length === 0) {
                const numIdx = columns.findIndex((c, i) => i !== xIdx && isNumeric(resolveType(c)));
                if (numIdx >= 0) yIdxs = [numIdx];
            }
        } else if (vt === 'scatterchart') {
            // x = first numeric, y = second numeric
            const numerics = columns.map((c, i) => i).filter(i => isNumeric(resolveType(columns[i])));
            if (xIdx < 0 && numerics.length >= 1) xIdx = numerics[0];
            if (yIdxs.length === 0 && numerics.length >= 2) yIdxs = [numerics[1]];
            // Additional numerics as extra y series
            if (yIdxs.length === 1 && numerics.length > 2) {
                yIdxs = numerics.slice(1);
            }
        } else {
            // columnchart, barchart, linechart, areachart, stackedareachart
            // x = first column
            if (xIdx < 0) xIdx = 0;
            // y = all numeric columns
            if (yIdxs.length === 0) {
                yIdxs = columns.map((c, i) => i)
                    .filter(i => i !== xIdx && !seriesIdxs.includes(i) && isNumeric(resolveType(columns[i])));
            }
            // series = string columns not x or y
            if (seriesIdxs.length === 0) {
                seriesIdxs = columns.map((c, i) => i)
                    .filter(i => i !== xIdx && !yIdxs.includes(i) && isString(resolveType(columns[i])));
            }
        }

        return { xIdx, yIdxs, seriesIdxs };
    }

    // ========================================================================
    // DATASET BUILDERS
    // ========================================================================

    /**
     * Build Chart.js data structure for standard charts (bar, line, area, column).
     * Handles multi-series via the series columns.
     */
    function buildStandardData(rows, columns, roles) {
        const { xIdx, yIdxs, seriesIdxs } = roles;

        // If we have series columns, group rows by the combined series key
        if (seriesIdxs.length > 0 && yIdxs.length === 1) {
            return buildSeriesGroupedData(rows, columns, xIdx, yIdxs[0], seriesIdxs);
        }

        // No series grouping — one dataset per y column
        const labels = rows.map(row => row[xIdx] !== null ? String(row[xIdx]) : '');
        const datasets = yIdxs.map((yIdx, di) => ({
            label: columns[yIdx].name,
            data: rows.map(row => parseNumeric(row[yIdx])),
            backgroundColor: PALETTE[di % PALETTE.length] + '99',
            borderColor: PALETTE[di % PALETTE.length],
            borderWidth: 1.5,
            fill: false
        }));

        return { labels, datasets };
    }

    /**
     * Build grouped data: one dataset per unique series value.
     * Each series contributes one line/bar set.
     */
    function buildSeriesGroupedData(rows, columns, xIdx, yIdx, seriesIdxs) {
        // Collect unique x-values (ordered by first appearance)
        const xLabelsSet = new Set();
        rows.forEach(row => xLabelsSet.add(String(row[xIdx] ?? '')));
        const labels = Array.from(xLabelsSet);

        // Collect unique series keys
        const seriesMap = new Map(); // seriesKey → { xLabel → value }
        rows.forEach(row => {
            const seriesKey = seriesIdxs.map(si => String(row[si] ?? '')).join(' | ');
            if (!seriesMap.has(seriesKey)) seriesMap.set(seriesKey, new Map());
            const xLabel = String(row[xIdx] ?? '');
            seriesMap.get(seriesKey).set(xLabel, parseNumeric(row[yIdx]));
        });

        const datasets = [];
        let colourIdx = 0;
        for (const [seriesKey, valueMap] of seriesMap) {
            datasets.push({
                label: seriesKey,
                data: labels.map(l => valueMap.get(l) ?? null),
                backgroundColor: PALETTE[colourIdx % PALETTE.length] + '99',
                borderColor: PALETTE[colourIdx % PALETTE.length],
                borderWidth: 1.5,
                fill: false
            });
            colourIdx++;
        }

        return { labels, datasets };
    }

    /**
     * Build data for pie charts.
     */
    function buildPieData(rows, columns, roles) {
        const { xIdx, yIdxs } = roles;
        const yIdx = yIdxs[0] || 1;

        const labels = rows.map(row => String(row[xIdx] ?? ''));
        const data = rows.map(row => parseNumeric(row[yIdx]));
        const bgColours = labels.map((_, i) => PALETTE[i % PALETTE.length] + 'cc');
        const borderColours = labels.map((_, i) => PALETTE[i % PALETTE.length]);

        return {
            labels,
            datasets: [{
                data,
                backgroundColor: bgColours,
                borderColor: borderColours,
                borderWidth: 1
            }]
        };
    }

    /**
     * Build data for scatter charts.
     */
    function buildScatterData(rows, columns, roles) {
        const { xIdx, yIdxs, seriesIdxs } = roles;

        if (seriesIdxs.length > 0) {
            // Group scatter points by series
            const seriesMap = new Map();
            rows.forEach(row => {
                const seriesKey = seriesIdxs.map(si => String(row[si] ?? '')).join(' | ');
                if (!seriesMap.has(seriesKey)) seriesMap.set(seriesKey, []);
                seriesMap.get(seriesKey).push({
                    x: parseNumeric(row[xIdx]),
                    y: parseNumeric(row[yIdxs[0]])
                });
            });

            const datasets = [];
            let colourIdx = 0;
            for (const [key, points] of seriesMap) {
                datasets.push({
                    label: key,
                    data: points,
                    backgroundColor: PALETTE[colourIdx % PALETTE.length] + '99',
                    borderColor: PALETTE[colourIdx % PALETTE.length],
                    pointRadius: 4
                });
                colourIdx++;
            }
            return { datasets };
        }

        // No series — one dataset per y column
        const datasets = yIdxs.map((yIdx, di) => ({
            label: columns[yIdx].name,
            data: rows.map(row => ({
                x: parseNumeric(row[xIdx]),
                y: parseNumeric(row[yIdx])
            })),
            backgroundColor: PALETTE[di % PALETTE.length] + '99',
            borderColor: PALETTE[di % PALETTE.length],
            pointRadius: 4
        }));

        return { datasets };
    }

    /**
     * Build data for time charts — uses Date objects on x-axis.
     */
    function buildTimeData(rows, columns, roles) {
        const { xIdx, yIdxs, seriesIdxs } = roles;

        if (seriesIdxs.length > 0 && yIdxs.length === 1) {
            // Group by series, each dataset is { x: Date, y: number }[]
            const seriesMap = new Map();
            rows.forEach(row => {
                const seriesKey = seriesIdxs.map(si => String(row[si] ?? '')).join(' | ');
                if (!seriesMap.has(seriesKey)) seriesMap.set(seriesKey, []);
                seriesMap.get(seriesKey).push({
                    x: parseDate(row[xIdx]),
                    y: parseNumeric(row[yIdxs[0]])
                });
            });

            const datasets = [];
            let colourIdx = 0;
            for (const [key, points] of seriesMap) {
                datasets.push({
                    label: key,
                    data: points.filter(p => p.x !== null),
                    borderColor: PALETTE[colourIdx % PALETTE.length],
                    backgroundColor: PALETTE[colourIdx % PALETTE.length] + '33',
                    borderWidth: 2,
                    pointRadius: 0,
                    tension: 0.1,
                    fill: false
                });
                colourIdx++;
            }
            return { datasets };
        }

        // No series grouping — one dataset per y column, x is time
        const datasets = yIdxs.map((yIdx, di) => ({
            label: columns[yIdx].name,
            data: rows.map(row => ({
                x: parseDate(row[xIdx]),
                y: parseNumeric(row[yIdx])
            })).filter(p => p.x !== null),
            borderColor: PALETTE[di % PALETTE.length],
            backgroundColor: PALETTE[di % PALETTE.length] + '33',
            borderWidth: 2,
            pointRadius: 0,
            tension: 0.1,
            fill: false
        }));

        return { datasets };
    }

    // ========================================================================
    // CHART TYPE MAPPING & OPTIONS
    // ========================================================================

    /**
     * Map Kusto render type → Chart.js config.
     * Returns { chartType, extraOptions, dataBuilder }
     */
    function resolveChartConfig(vizType, config) {
        const vt = (vizType || 'columnchart').toLowerCase();
        const kind = (config.Kind || config.kind || 'default').toLowerCase();
        const stacked = kind === 'stacked' || kind === 'stacked100';
        const stacked100 = kind === 'stacked100';

        const baseOpts = {
            responsive: true,
            maintainAspectRatio: false,
            animation: { duration: 300 },
            plugins: {
                legend: { display: true, position: 'top', labels: { boxWidth: 12, padding: 8, font: { size: 11 } } },
                title: { display: false },
                tooltip: { mode: 'index', intersect: false }
            }
        };

        switch (vt) {
            case 'columnchart':
                return {
                    chartType: 'bar',
                    dataBuilder: 'standard',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { stacked, grid: { display: false } },
                            y: { stacked, beginAtZero: true }
                        }
                    },
                    stacked100
                };

            case 'barchart':
                return {
                    chartType: 'bar',
                    dataBuilder: 'standard',
                    options: {
                        ...baseOpts,
                        indexAxis: 'y',
                        scales: {
                            x: { stacked, beginAtZero: true },
                            y: { stacked, grid: { display: false } }
                        }
                    },
                    stacked100
                };

            case 'linechart':
                return {
                    chartType: 'line',
                    dataBuilder: 'standard',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { grid: { display: false } },
                            y: { beginAtZero: true }
                        },
                        elements: { point: { radius: 2 }, line: { tension: 0.1 } }
                    }
                };

            case 'areachart':
                return {
                    chartType: 'line',
                    dataBuilder: 'standard',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { stacked, grid: { display: false } },
                            y: { stacked, beginAtZero: true }
                        },
                        elements: { point: { radius: 0 }, line: { tension: 0.2 } }
                    },
                    fillArea: true,
                    stacked100
                };

            case 'stackedareachart':
                return {
                    chartType: 'line',
                    dataBuilder: 'standard',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { stacked: true, grid: { display: false } },
                            y: { stacked: true, beginAtZero: true }
                        },
                        elements: { point: { radius: 0 }, line: { tension: 0.2 } }
                    },
                    fillArea: true
                };

            case 'piechart':
                return {
                    chartType: 'pie',
                    dataBuilder: 'pie',
                    options: {
                        ...baseOpts,
                        plugins: { ...baseOpts.plugins, legend: { display: true, position: 'right', labels: { boxWidth: 12, padding: 6, font: { size: 11 } } } }
                    }
                };

            case 'scatterchart':
                return {
                    chartType: 'scatter',
                    dataBuilder: 'scatter',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { type: 'linear' },
                            y: { beginAtZero: true }
                        }
                    }
                };

            case 'timechart':
                return {
                    chartType: 'line',
                    dataBuilder: 'time',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { type: 'time', grid: { display: false }, time: { tooltipFormat: 'PPpp' } },
                            y: { beginAtZero: true }
                        },
                        elements: { point: { radius: 0 }, line: { tension: 0.1 } }
                    }
                };

            case 'anomalychart':
                // Render like timechart — anomaly overlay is a Phase 3 enhancement
                return {
                    chartType: 'line',
                    dataBuilder: 'time',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { type: 'time', grid: { display: false }, time: { tooltipFormat: 'PPpp' } },
                            y: { beginAtZero: true }
                        },
                        elements: { point: { radius: 1 }, line: { tension: 0.1 } }
                    }
                };

            default:
                // Fall back to column chart
                return {
                    chartType: 'bar',
                    dataBuilder: 'standard',
                    options: {
                        ...baseOpts,
                        scales: {
                            x: { grid: { display: false } },
                            y: { beginAtZero: true }
                        }
                    }
                };
        }
    }

    /**
     * Apply render properties from VizConfig to Chart.js options.
     */
    function applyRenderProperties(options, config) {
        // Title
        const title = config.Title || config.title;
        if (title) {
            options.plugins.title = { display: true, text: title, font: { size: 14 } };
        }

        // Axis titles
        const xtitle = config.XTitle || config.xtitle;
        if (xtitle && options.scales && options.scales.x) {
            options.scales.x.title = { display: true, text: xtitle };
        }
        const ytitle = config.YTitle || config.ytitle;
        if (ytitle && options.scales && options.scales.y) {
            options.scales.y.title = { display: true, text: ytitle };
        }

        // Y-axis bounds (emulator sends "NaN" string for unset values)
        const ymin = config.YMin ?? config.Ymin ?? config.ymin;
        const ymax = config.YMax ?? config.Ymax ?? config.ymax;
        if (ymin !== undefined && ymin !== null && ymin !== 'NaN' && !isNaN(Number(ymin)) && options.scales && options.scales.y) {
            options.scales.y.min = Number(ymin);
        }
        if (ymax !== undefined && ymax !== null && ymax !== 'NaN' && !isNaN(Number(ymax)) && options.scales && options.scales.y) {
            options.scales.y.max = Number(ymax);
        }

        // Axis scale (linear / log)
        const xaxis = config.XAxis || config.xaxis;
        if (xaxis === 'log' && options.scales && options.scales.x && options.scales.x.type !== 'time') {
            options.scales.x.type = 'logarithmic';
        }
        const yaxis = config.YAxis || config.yaxis;
        if (yaxis === 'log' && options.scales && options.scales.y) {
            options.scales.y.type = 'logarithmic';
        }

        // Legend
        const legend = config.Legend || config.legend;
        if (legend === 'hidden') {
            options.plugins.legend = { display: false };
        }

        return options;
    }

    /**
     * Normalise datasets for stacked100 — each x-position sums to 100%.
     */
    function normaliseStacked100(datasets, labelsLength) {
        for (let i = 0; i < labelsLength; i++) {
            let total = 0;
            datasets.forEach(ds => { total += (ds.data[i] || 0); });
            if (total > 0) {
                datasets.forEach(ds => {
                    ds.data[i] = ((ds.data[i] || 0) / total) * 100;
                });
            }
        }
    }

    // ========================================================================
    // CARD VISUALIZATION (custom HTML, not Chart.js)
    // ========================================================================

    function renderCard(container, rows, columns) {
        if (!rows || rows.length === 0 || !columns || columns.length === 0) {
            container.innerHTML = '<div class="text-center text-gray-400 py-8">No data for card</div>';
            return;
        }

        const row = rows[0]; // Card uses first row only
        let html = '<div class="flex flex-wrap gap-4 justify-center items-center p-6">';

        columns.forEach((col, i) => {
            const val = row[i];
            const displayVal = val !== null ? String(val) : '—';
            const isNum = isNumeric(resolveType(col));
            html += `
                <div class="bg-white border border-gray-200 rounded-lg p-6 min-w-[160px] text-center shadow-sm">
                    <div class="text-xs text-gray-500 uppercase tracking-wide mb-2">${col.name}</div>
                    <div class="${isNum ? 'text-3xl font-bold text-blue-700' : 'text-lg font-semibold text-gray-900'}">${displayVal}</div>
                </div>`;
        });

        html += '</div>';
        container.innerHTML = html;
    }

    // ========================================================================
    // MAIN RENDER FUNCTION
    // ========================================================================

    /**
     * Read visualization metadata from DOM (set by Go template).
     */
    function readVizMetadata() {
        const meta = document.getElementById('viz-metadata');
        if (!meta) return { hasViz: false, config: {} };

        const hasViz = meta.dataset.hasViz === 'true';
        let config = {};
        if (hasViz && meta.dataset.vizConfig) {
            try {
                config = JSON.parse(meta.dataset.vizConfig);
            } catch (e) {
                console.error('VisualizationManager: Failed to parse viz config:', e);
            }
        }
        return { hasViz, config };
    }

    /**
     * Extract result data from the DOM table (columns with types + row values).
     * Reads column names and types from data attributes on <th> elements.
     */
    function extractResultData() {
        const table = document.querySelector('table[id^="results-table-"]');
        if (!table) return null;

        // Read columns from header
        const headers = table.querySelectorAll('thead th[data-col-name]');
        const columns = [];
        headers.forEach(th => {
            columns.push({
                name: th.dataset.colName || '',
                type: th.dataset.colType || 'String'
            });
        });

        // Read rows from tbody
        const tbody = table.querySelector('tbody');
        if (!tbody) return { columns, rows: [] };

        const rows = [];
        tbody.querySelectorAll('tr').forEach(tr => {
            const row = [];
            tr.querySelectorAll('td').forEach(td => {
                row.push(td.textContent.trim());
            });
            rows.push(row);
        });

        return { columns, rows };
    }

    function renderVisualization(typeOverride) {
        // Prefer JS globals set by the template <script> block (JSON-parsed, preserves types).
        // Fall back to DOM extraction if globals aren't available.
        let hasViz = window._hasVisualization;
        let vizConfig = window._vizConfig || {};
        let resultData = null;

        if (hasViz === undefined) {
            // Globals not set — read from DOM metadata element
            const meta = readVizMetadata();
            hasViz = meta.hasViz;
            vizConfig = meta.config;
        }

        // If a type override is provided (from chart picker), treat as visualisation
        if (typeOverride) {
            hasViz = true;
            vizConfig = { ...vizConfig, Visualization: typeOverride };
        }

        if (!hasViz) {
            debug.log('VisualizationManager: No visualization annotation detected');
            return;
        }

        // Try structured result data from window global first
        if (window._queryResultData && window._queryResultData.tables && window._queryResultData.tables.length > 0) {
            const table = window._queryResultData.tables[0];
            if (table && table.columns && table.rows && table.rows.length > 0) {
                resultData = table;
            }
        }

        // Fall back to DOM table extraction
        if (!resultData) {
            resultData = extractResultData();
        }

        if (!resultData || !resultData.rows || resultData.rows.length === 0) {
            debug.log('VisualizationManager: No result data to visualize');
            return;
        }

        const vizType = (vizConfig.Visualization || vizConfig.visualization || 'columnchart').toLowerCase();
        highlightActiveType(vizType);

        debug.log('VisualizationManager: Rendering', vizType, 'with', resultData.rows.length, 'rows,', resultData.columns.length, 'columns');

        // Card visualization is custom HTML — render in the canvas container
        if (vizType === 'card') {
            const canvasContainer = document.getElementById('visualization-chart')?.parentElement;
            if (canvasContainer) {
                // Hide canvas, show card content
                const canvas = document.getElementById('visualization-chart');
                if (canvas) canvas.style.display = 'none';
                // Remove previous card
                const oldCard = canvasContainer.querySelector('.card-container');
                if (oldCard) oldCard.remove();
                // Create card container
                const cardDiv = document.createElement('div');
                cardDiv.className = 'card-container w-full h-full';
                canvasContainer.appendChild(cardDiv);
                renderCard(cardDiv, resultData.rows, resultData.columns);
            }
            return;
        }

        // Show canvas (may have been hidden by card)
        const canvasEl = document.getElementById('visualization-chart');
        if (canvasEl) canvasEl.style.display = 'block';
        // Remove any card overlay
        const oldCard = canvasEl?.parentElement?.querySelector('.card-container');
        if (oldCard) oldCard.remove();

        // Chart.js visualizations
        const canvas = document.getElementById('visualization-chart');
        if (!canvas) {
            console.error('VisualizationManager: No canvas element found');
            return;
        }

        // Destroy previous chart
        if (currentChart) {
            currentChart.destroy();
            currentChart = null;
        }

        // Resolve chart configuration
        const chartCfg = resolveChartConfig(vizType, vizConfig);
        const roles = detectColumnRoles(vizType, resultData.columns, vizConfig);

        debug.log('VisualizationManager: Column roles', { x: roles.xIdx, y: roles.yIdxs, series: roles.seriesIdxs });

        // Build data based on chart type
        let chartData;
        switch (chartCfg.dataBuilder) {
            case 'pie':
                chartData = buildPieData(resultData.rows, resultData.columns, roles);
                break;
            case 'scatter':
                chartData = buildScatterData(resultData.rows, resultData.columns, roles);
                break;
            case 'time':
                chartData = buildTimeData(resultData.rows, resultData.columns, roles);
                break;
            default:
                chartData = buildStandardData(resultData.rows, resultData.columns, roles);
        }

        // Apply area fill if needed
        if (chartCfg.fillArea && chartData.datasets) {
            chartData.datasets.forEach(ds => { ds.fill = true; });
        }

        // Apply stacked100 normalisation
        if (chartCfg.stacked100 && chartData.labels && chartData.datasets) {
            normaliseStacked100(chartData.datasets, chartData.labels.length);
        }

        // Apply render properties (title, axes, bounds, legend)
        let options = applyRenderProperties(chartCfg.options, vizConfig);

        // Single-dataset charts (except pie) don't need a legend
        if (chartData.datasets && chartData.datasets.length === 1 && vizType !== 'piechart') {
            options.plugins.legend = { display: false };
        }

        // Render
        try {
            currentChart = new Chart(canvas, {
                type: chartCfg.chartType,
                data: chartData,
                options: options
            });
            debug.log('VisualizationManager: Chart rendered successfully');
        } catch (error) {
            console.error('VisualizationManager: Failed to render chart:', error);
        }
    }

    // ========================================================================
    // PUBLIC API
    // ========================================================================
    // AUTO-DETECTION
    // ========================================================================

    /**
     * Auto-detect the best chart type from the result data columns.
     * Heuristics:
     *   - datetime X → timechart
     *   - 1 string + 1 numeric → columnchart
     *   - 1 string + multiple numeric → columnchart (grouped)
     *   - 2+ numeric, no string → scatterchart
     *   - 1 string + 1 numeric (few rows) → piechart
     */
    function autoDetectChartType(columns) {
        if (!columns || columns.length === 0) return 'columnchart';

        const stringCols = columns.filter(c => isString(resolveType(c)));
        const numericCols = columns.filter(c => isNumeric(resolveType(c)));
        const datetimeCols = columns.filter(c => isDatetime(resolveType(c)));

        if (datetimeCols.length > 0 && numericCols.length > 0) return 'timechart';
        if (stringCols.length >= 1 && numericCols.length >= 1) return 'columnchart';
        if (numericCols.length >= 2 && stringCols.length === 0) return 'scatterchart';
        return 'columnchart';
    }

    // ========================================================================
    // CHART PICKER
    // ========================================================================

    let activeChartType = null;

    /**
     * Wire up the chart type picker toolbar buttons.
     */
    function wireChartPicker() {
        const buttons = document.querySelectorAll('.chart-type-btn');
        buttons.forEach(btn => {
            btn.addEventListener('click', () => {
                const type = btn.dataset.chartType;
                if (type) renderWithType(type);
            });
        });

        // PNG export
        const exportBtn = document.getElementById('chart-export-png');
        if (exportBtn) {
            exportBtn.addEventListener('click', exportPNG);
        }
    }

    /**
     * Highlight the active chart type button.
     */
    function highlightActiveType(type) {
        activeChartType = type;
        document.querySelectorAll('.chart-type-btn').forEach(btn => {
            const isActive = btn.dataset.chartType === type;
            btn.classList.toggle('bg-blue-100', isActive);
            btn.classList.toggle('border-blue-300', isActive);
            btn.classList.toggle('text-blue-700', isActive);
            btn.classList.toggle('border-transparent', !isActive);
        });
    }

    // ========================================================================
    // RENDER WITH TYPE (interactive)
    // ========================================================================

    /**
     * Render the current result data as the specified chart type.
     * Used by the chart picker — does NOT require a render annotation.
     */
    function renderWithType(type) {
        const resultData = getResultData();
        if (!resultData) {
            console.warn('VisualizationManager: No result data for renderWithType');
            return;
        }

        // Build a synthetic vizConfig
        const config = { Visualization: type };
        window._vizConfig = config;
        window._hasVisualization = true;

        renderVisualization(type);
    }

    /**
     * Get result data from window global or DOM extraction.
     */
    function getResultData() {
        if (window._queryResultData && window._queryResultData.tables && window._queryResultData.tables.length > 0) {
            const table = window._queryResultData.tables[0];
            if (table && table.columns && table.rows && table.rows.length > 0) {
                return table;
            }
        }
        return extractResultData();
    }

    // ========================================================================
    // PNG EXPORT
    // ========================================================================

    function exportPNG() {
        if (!currentChart) {
            console.warn('VisualizationManager: No chart to export');
            return;
        }
        const url = currentChart.toBase64Image();
        const link = document.createElement('a');
        link.download = 'chart.png';
        link.href = url;
        link.click();
    }

    // ========================================================================
    // RESIZE
    // ========================================================================

    function resize() {
        if (currentChart) {
            currentChart.resize();
        }
    }

    // ========================================================================
    // PUBLIC API
    // ========================================================================

    return {
        /**
         * Initialize — find canvas, wire picker, render if annotation present.
         */
        init(canvas) {
            _chartCanvas = canvas;
            wireChartPicker();

            // If render annotation exists, render immediately
            if (window._hasVisualization) {
                renderVisualization();
            }
        },

        /**
         * Render or re-render the current visualization.
         * If no render annotation, auto-detects best type and renders.
         */
        render() {
            const resultData = getResultData();
            if (!resultData) return;

            if (window._hasVisualization) {
                renderVisualization();
            } else if (activeChartType) {
                // User previously picked a type — re-render with it
                renderWithType(activeChartType);
            } else {
                // Auto-detect and render
                const type = autoDetectChartType(resultData.columns);
                renderWithType(type);
            }
        },

        /**
         * Render with a specific chart type (called by picker).
         */
        renderWithType,

        /**
         * Resize chart to fit container.
         */
        resize,

        /**
         * Export chart as PNG.
         */
        exportPNG,

        /**
         * Get the current active chart type.
         */
        getCurrentType() {
            return activeChartType;
        },

        /**
         * Destroy the chart and clean up.
         */
        destroy() {
            if (currentChart) {
                currentChart.destroy();
                currentChart = null;
            }
            _chartCanvas = null;
            activeChartType = null;
            debug.log('VisualizationManager: Destroyed');
        }
    };
})();
