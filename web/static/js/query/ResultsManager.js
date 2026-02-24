/**
 * ResultsManager.js
 * 
 * Manages query results display and coordinates with other modules:
 * - Initializes table interactions after HTMX swaps
 * - Handles view switching (table/stats/visual)
 * - Updates result statistics
 * - Manages visualization rendering
 */

import { TableInteractions } from './TableInteractions.js';
import { VisualizationManager } from './VisualizationManager.js';
import { GraphVisualizationManager } from './GraphVisualizationManager.js';

export const ResultsManager = (() => {
    // ========================================================================
    // PRIVATE STATE
    // ========================================================================
    
    let currentView = 'table';
    let activeTables = [];
    let resultStats = {
        recordCount: 0,
        tableCount: 0,
        duration: 0
    };
    
    // ========================================================================
    // VIEW MANAGEMENT
    // ========================================================================
    
    /**
     * Switch between table/stats/visual views
     */
    function switchView(viewName) {
        debug.log('Switching to view:', viewName);
        
        const views = ['table', 'stats', 'visual', 'graph'];
        
        views.forEach(view => {
            const viewElement = document.getElementById(`results-${view}-view`);
            const tabButton = document.getElementById(`view-${view}`);
            
            if (viewElement) {
                if (view === viewName) {
                    viewElement.classList.remove('hidden');
                    viewElement.style.display = 'block';
                } else {
                    viewElement.style.display = 'none';
                }
            }
            
            if (tabButton) {
                if (view === viewName) {
                    tabButton.classList.add('border-blue-600', 'text-blue-600', 'font-medium');
                    tabButton.classList.remove('border-transparent', 'text-gray-600');
                } else {
                    tabButton.classList.remove('border-blue-600', 'text-blue-600', 'font-medium');
                    tabButton.classList.add('border-transparent', 'text-gray-600');
                }
            }
        });
        
        currentView = viewName;
        
        // Control overflow on #results: graph and visual views need
        // overflow hidden to prevent scrollbars; table view needs auto.
        const resultsEl = document.getElementById('results');
        if (resultsEl) {
            resultsEl.style.overflow = (viewName === 'graph' || viewName === 'visual') ? 'hidden' : 'auto';
        }
        
        // If switching to visual view, ensure chart is rendered
        if (viewName === 'visual') {
            VisualizationManager.render();
        }
        // If switching to graph view, ensure graph is rendered
        if (viewName === 'graph') {
            GraphVisualizationManager.render();
        }
    }
    
    /**
     * Update result statistics in the toolbar
     */
    function updateStatistics(stats) {
        resultStats = { ...resultStats, ...stats };
        
        const recordCountEl = document.getElementById('record-count');
        const durationEl = document.getElementById('query-duration');
        const statusEl = document.getElementById('query-status');
        
        if (recordCountEl) {
            recordCountEl.textContent = resultStats.recordCount;
        }
        
        if (durationEl && resultStats.duration > 0) {
            durationEl.textContent = `(${resultStats.duration.toFixed(2)} s)`;
        }
        
        if (statusEl) {
            statusEl.textContent = 'Done';
        }
    }
    
    // ========================================================================
    // TABLE INITIALIZATION
    // ========================================================================
    
    /**
     * Initialize all tables in the results area
     */
    function initializeTables() {
        // Find all result tables
        const tables = document.querySelectorAll('table[id^="results-table-"]');
        
        debug.log(`Found ${tables.length} result tables`);
        
        // Destroy old table interactions
        activeTables.forEach(table => {
            if (table._tableInteractions) {
                TableInteractions.destroy();
            }
        });
        
        activeTables = [];
        let totalRecords = 0;
        
        // Initialize each table
        tables.forEach(table => {
            debug.log('Initializing table:', table.id);
            
            // Initialize table interactions
            TableInteractions.init(table);
            table._tableInteractions = true;
            
            activeTables.push(table);
            
            // Count records
            const tbody = table.querySelector('tbody');
            if (tbody) {
                totalRecords += tbody.querySelectorAll('tr').length;
            }
        });
        
        // Update statistics
        updateStatistics({
            recordCount: totalRecords,
            tableCount: tables.length
        });
        
        debug.log(`Initialized ${tables.length} tables with ${totalRecords} total records`);
    }
    
    /**
     * Initialize visualizations if present
     */
    function initializeVisualizations() {
        const chartCanvas = document.getElementById('visualization-chart');
        if (chartCanvas) {
            debug.log('Visualization detected, initializing...');
            VisualizationManager.init(chartCanvas);
        }
    }
    
    /**
     * Initialize all result components after HTMX swap.
     * By this point, inline scripts have executed (QueryApp re-creates them
     * after innerHTML) so window globals are available.
     */
    function initializeNewResults() {
        debug.log('ResultsManager: Initializing new results');
        
        // Initialize tables
        initializeTables();
        
        // Initialize visualizations
        initializeVisualizations();
        
        // Auto-switch view based on query type
        if (window._hasGraphResult) {
            debug.log('ResultsManager: Graph result detected, auto-switching to graph view');
            switchView('graph');
        } else if (window._hasVisualization) {
            debug.log('ResultsManager: Visualization detected, auto-switching to visual view');
            switchView('visual');
        } else {
            switchView('table');
        }
    }
    
    // ========================================================================
    // HTMX INTEGRATION
    // ========================================================================
    
    /**
     * Handle HTMX afterSwap event
     */
    function handleHTMXSwap(event) {
        // Only handle swaps in the results area
        if (event.detail.target.id === 'results') {
            debug.log('HTMX swap detected in results area');
            initializeNewResults();
        }
    }
    
    /**
     * Handle HTMX beforeSwap event for cleanup
     */
    function handleHTMXBeforeSwap(event) {
        if (event.detail.target.id === 'results') {
            debug.log('HTMX beforeSwap: Cleaning up old results');
            
            // Destroy all active table interactions
            activeTables.forEach(table => {
                if (table._tableInteractions) {
                    TableInteractions.destroy();
                }
            });
            
            activeTables = [];
            
            // Destroy previous visualization
            VisualizationManager.destroy();
            
            // Destroy previous graph
            GraphVisualizationManager.destroy();
            
            // Clear visualization globals from previous query
            window._queryResultData = null;
            window._hasVisualization = false;
            window._vizConfig = null;
            window._hasGraphResult = false;
            window._graphConfig = null;
        }
    }
    
    /**
     * Handle editor resize — update graph dimensions if graph view is active
     */
    function handleEditorResized() {
        if (currentView === 'graph') {
            GraphVisualizationManager.resize();
        } else if (currentView === 'visual') {
            VisualizationManager.resize();
        }
    }
    
    // ========================================================================
    // PUBLIC API
    // ========================================================================
    
    return {
        /**
         * Initialize the ResultsManager
         */
        init() {
            debug.log('ResultsManager: Initializing');
            
            // Listen for HTMX events
            document.addEventListener('htmx:afterSwap', handleHTMXSwap);
            document.addEventListener('htmx:beforeSwap', handleHTMXBeforeSwap);
            document.addEventListener('editor-resized', handleEditorResized);
            
            // Make switchView available globally for onclick handlers (temporary)
            window.switchView = (viewName) => this.switchView(viewName);
            
            debug.log('ResultsManager: Initialized successfully');
        },
        
        /**
         * Switch view (public API)
         */
        switchView(viewName) {
            switchView(viewName);
        },
        
        /**
         * Manually trigger results initialization
         */
        initializeResults() {
            initializeNewResults();
        },
        
        /**
         * Get current view
         */
        getCurrentView() {
            return currentView;
        },
        
        /**
         * Get current statistics
         */
        getStatistics() {
            return { ...resultStats };
        },
        
        /**
         * Destroy and cleanup
         */
        destroy() {
            debug.log('ResultsManager: Destroying');
            
            // Remove HTMX event listeners
            document.removeEventListener('htmx:afterSwap', handleHTMXSwap);
            document.removeEventListener('htmx:beforeSwap', handleHTMXBeforeSwap);
            document.removeEventListener('editor-resized', handleEditorResized);
            
            // Cleanup all tables
            activeTables.forEach(table => {
                if (table._tableInteractions) {
                    TableInteractions.destroy();
                }
            });
            
            activeTables = [];
            
            // Cleanup visualization
            VisualizationManager.destroy();
            GraphVisualizationManager.destroy();
            window._queryResultData = null;
            window._hasVisualization = false;
            window._vizConfig = null;
            window._hasGraphResult = false;
            window._graphConfig = null;
            
            // Remove global function
            delete window.switchView;
            
            debug.log('ResultsManager: Destroyed');
        }
    };
})();
