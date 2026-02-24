/**
 * QueryApp.js
 * 
 * Main orchestrator for the query page
 * Coordinates all modules and handles query execution
 */

import { EditorManager } from './EditorManager.js';
import { ResultsManager } from './ResultsManager.js';
import { TableInteractions } from './TableInteractions.js';
import { TabManager } from './TabManager.js';

export const QueryApp = (() => {
    // ========================================================================
    // PRIVATE STATE
    // ========================================================================
    
    let selectedDatabase = '';
    let queryInProgress = false;

    /**
     * Clear all Monaco editor error markers
     */
    function clearEditorMarkers() {
        if (window._monacoEditor && window.monaco) {
            window.monaco.editor.setModelMarkers(window._monacoEditor.getModel(), 'kustainer', []);
        }
    }

    /**
     * Parse error HTML for line/position info and set Monaco squiggly markers.
     * Handles patterns like: (line 1, position 6) or [line:position=1:6]
     */
    function setEditorMarkersFromError(errorHtml, _query) {
        if (!window._monacoEditor || !window.monaco) return;
        
        // Extract text content from HTML
        const tmp = document.createElement('div');
        tmp.innerHTML = errorHtml;
        const errorText = tmp.textContent || '';
        
        // Try multiple patterns ADX uses
        let line = null, col = null, errorMsg = '';
        
        // Pattern 1: (line 1, position 6)
        let m = errorText.match(/\(line\s+(\d+),\s*position\s+(\d+)\)/i);
        if (m) { line = parseInt(m[1]); col = parseInt(m[2]); }
        
        // Pattern 2: [line:position=1:6]
        if (!line) {
            m = errorText.match(/\[line:position=(\d+):(\d+)\]/);
            if (m) { line = parseInt(m[1]); col = parseInt(m[2]); }
        }

        // Extract the short error message (e.g. "Expected: ;")
        m = errorText.match(/\[\w+\]\s*(.+?)(?:\s*\(line|$)/);
        if (m) { errorMsg = m[1].trim(); }
        if (!errorMsg) {
            m = errorText.match(/Syntax error.*?:\s*(.+?)(?:\s*\[|$)/);
            if (m) { errorMsg = m[1].trim(); }
        }
        if (!errorMsg) { errorMsg = 'Syntax error'; }
        
        if (line !== null && col !== null) {
            const model = window._monacoEditor.getModel();
            
            // Offset by statement start position (error line/col are relative to extracted statement)
            const stmtStartLine = window._lastStatementStartLine || 1;
            const stmtStartCol = window._lastStatementStartCol || 1;
            const absLine = stmtStartLine + (line - 1);
            const absCol = (line === 1) ? stmtStartCol + (col - 1) : col;
            
            // For syntax errors, underline the whole statement from start to error position
            // (the error position is where the parser gave up, but the real mistake is earlier)
            const lineContent = model.getLineContent(absLine) || '';
            const isSyntaxError = errorText.includes('SYN') || errorText.toLowerCase().includes('syntax');
            const startCol = isSyntaxError ? (line === 1 ? stmtStartCol : 1) : Math.max(1, absCol);
            const endCol = isSyntaxError ? lineContent.length + 1 : Math.min(absCol + 10, lineContent.length + 1);
            
            window.monaco.editor.setModelMarkers(model, 'kustainer', [{
                severity: window.monaco.MarkerSeverity.Error,
                message: errorMsg,
                startLineNumber: absLine,
                startColumn: startCol,
                endLineNumber: absLine,
                endColumn: endCol
            }]);
            
            // Move cursor to error position and focus editor
            window._monacoEditor.setPosition({ lineNumber: absLine, column: Math.max(1, absCol) });
            window._monacoEditor.revealLineInCenter(absLine);
            debug.log('[markers] Error at editor line', absLine, 'col', absCol, ':', errorMsg);
        }
    }
    
    // ========================================================================
    // QUERY EXECUTION
    // ========================================================================
    
    /**
     * Execute the current query
     */
    async function executeQuery() {
        // Save current tab's query before executing
        TabManager.updateCurrentTabQuery();
        
        let database = getDatabaseSelection();
        const connectionId = getConnectionSelection();
        
        // Auto-default database for flat connections (Sentinel/DataLake have no database concept)
        const connTypeEarly = getConnectionType();
        if (!database && (connTypeEarly === 'sentinel' || connTypeEarly === 'datalake')) {
            database = 'workspace';
        }

        if (!database) {
            alert('Please select a database');
            return;
        }
        
        // Extract the statement at cursor position (like Azure Data Explorer)
        const query = EditorManager.getStatementAtCursor();
        
        if (!query || !query.trim()) {
            console.warn('No query statement at cursor position');
            alert('No query statement found. Place cursor in a query statement and try again.');
            return;
        }
        
        // Store for Export to Local and other features that need the last executed query
        window._lastExecutedQuery = query;

        // Block management commands on read-only connections (Sentinel / Data Lake)
        // Exception: Data Lake supports .show version, .show databases, .show database
        const connType = getConnectionType();
        const trimmedCmd = query.trim();
        if (trimmedCmd.startsWith('.') && (connType === 'sentinel' || connType === 'datalake')) {
            const dlAllowed = ['.show version', '.show databases', '.show database'];
            const isAllowedDL = connType === 'datalake' && dlAllowed.some(cmd => trimmedCmd.startsWith(cmd));
            if (!isAllowedDL) {
                const label = connType === 'sentinel' ? 'Sentinel / Log Analytics' : 'Security Data Lake';
                const hint = connType === 'datalake' ? ' (.show databases and .show version are allowed)' : '';
                if (window.showToast) {
                    window.showToast('error', `Management commands are not supported on ${label} connections${hint}. Use KQL queries instead.`);
                } else {
                    alert(`Management commands are not supported on ${label} connections.`);
                }
                return;
            }
        }

        // Inject query parameter values if the param bar is active
        const finalQuery = (window.QueryParams && window.QueryParams.hasParams())
            ? window.QueryParams.inject(query)
            : query;

        debug.log('Executing query:', { connectionId, database, query: finalQuery });
        
        // Show loading state
        queryInProgress = true;
        updateQueryStatus('Executing...');
        
        try {
            // Use HTMX to execute the query
            const formData = new FormData();
            formData.append('database', database);
            formData.append('query', query);
            if (connectionId && connectionId !== 'local') {
                formData.append('connection_id', connectionId);
            }
            
            const response = await fetch('/api/query', {
                method: 'POST',
                body: formData,
                headers: {
                    'HX-Request': 'true',
                    'HX-Target': 'results'
                }
            });
            
            // Always read the HTML body — Go returns error template HTML even on 4xx/5xx
            const html = await response.text();
            const resultsContainer = document.getElementById('results');
            
            if (resultsContainer) {
                resultsContainer.innerHTML = html;
                
                // innerHTML does NOT execute <script> tags. Manually evaluate
                // them so that window globals (_queryResultData, _graphConfig, etc.)
                // are set and the resultDataReady event is dispatched.
                resultsContainer.querySelectorAll('script').forEach(oldScript => {
                    const newScript = document.createElement('script');
                    // Copy attributes (type, src, etc.)
                    for (const attr of oldScript.attributes) {
                        newScript.setAttribute(attr.name, attr.value);
                    }
                    newScript.textContent = oldScript.textContent;
                    oldScript.replaceWith(newScript);
                });
                
                if (response.ok) {
                    // Trigger HTMX afterSwap event for successful queries
                    const event = new CustomEvent('htmx:afterSwap', {
                        detail: {
                            target: resultsContainer,
                            xhr: { responseText: html }
                        }
                    });
                    document.dispatchEvent(event);
                }
            }

            // Clear or set Monaco error markers
            clearEditorMarkers();
            
            if (!response.ok) {
                // Try to extract line/position from error for Monaco markers
                setEditorMarkersFromError(html, query);
                updateQueryStatus('Error');
            } else {
                updateQueryStatus('Done');
            }
            window.dispatchEvent(new Event('query-executed'));
            
        } catch (error) {
            console.error('Query execution error:', error);
            updateQueryStatus('Error');
            window.dispatchEvent(new Event('query-executed'));
            
            const resultsContainer = document.getElementById('results');
            if (resultsContainer) {
                resultsContainer.innerHTML = '<div class="p-4"><div class="bg-red-50 border border-red-200 rounded-lg p-4"><div class="flex"><svg class="h-5 w-5 text-red-400" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"></path></svg><div class="ml-3"><p class="text-sm text-red-800">' + error.message + '</p></div></div></div></div>';
            }
        } finally {
            queryInProgress = false;
        }
    }
    
    /**
     * Update query status in toolbar
     */
    function updateQueryStatus(status) {
        const statusEl = document.getElementById('query-status');
        if (statusEl) {
            statusEl.textContent = status;
        }
    }
    
    /**
     * Get selected database
     */
    function getDatabaseSelection() {
        // Prefer the Alpine-bound hidden input (works for both local and ADX databases)
        const hidden = document.getElementById('databaseName');
        if (hidden && hidden.value) {
            return hidden.value;
        }
        // Fallback to select dropdown
        const select = document.getElementById('databaseSelect');
        if (select) {
            return select.value;
        }
        return selectedDatabase;
    }
    
    /**
     * Get selected connection ID
     */
    function getConnectionSelection() {
        const input = document.getElementById('connectionId');
        if (input) {
            return input.value;
        }
        return 'local';
    }

    function getConnectionType() {
        const input = document.getElementById('connectionType');
        return input ? input.value : 'local';
    }
    
    // ========================================================================
    // EVENT HANDLERS
    // ========================================================================
    
    /**
     * Handle keyboard shortcuts
     */
    function handleKeyboardShortcuts(e) {
        // Ctrl/Cmd + Enter to execute query
        if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
            e.preventDefault();
            executeQuery();
        }
        
        // F5 to execute query
        if (e.key === 'F5') {
            e.preventDefault();
            executeQuery();
        }
    }
    
    /**
     * Handle database selection change
     */
    function handleDatabaseChange(e) {
        selectedDatabase = e.target.value;
        debug.log('Database changed to:', selectedDatabase);
    }
    
    // ========================================================================
    // INITIALIZATION
    // ========================================================================
    
    /**
     * Initialize global functions for backward compatibility
     */
    function setupGlobalFunctions() {
        // Execute query
        window.executeQuery = () => executeQuery();
        
        // Sort table (backward compatibility)
        window.sortTable = (tableIdx, colIdx, direction) => {
            TableInteractions.sort(tableIdx, colIdx, direction);
        };
        
        debug.log('Global functions registered');
    }
    
    /**
     * Setup event listeners
     */
    function setupEventListeners() {
        // Keyboard shortcuts
        document.addEventListener('keydown', handleKeyboardShortcuts);
        
        // Database selection
        const dbSelect = document.getElementById('databaseSelect');
        if (dbSelect) {
            dbSelect.addEventListener('change', handleDatabaseChange);
            selectedDatabase = dbSelect.value;
        }
        
        debug.log('Event listeners setup complete');
    }
    
    // ========================================================================
    // PUBLIC API
    // ========================================================================
    
    return {
        /**
         * Initialize the query application
         */
        async init() {
            debug.log('QueryApp: Initializing');
            
            // Initialize modules in order
            EditorManager.init();
            
            // Wait for Monaco editor to be fully ready before restoring tabs
            await EditorManager.ready();
            
            TabManager.init();  // Initialize TabManager after Monaco is ready
            ResultsManager.init();
            
            // Setup global functions
            setupGlobalFunctions();
            
            // Setup event listeners
            setupEventListeners();
            
            // Save tab state before navigating away
            window.addEventListener('beforeunload', () => {
                TabManager.updateCurrentTabQuery();
            });
            
            // Auto-save tabs every 5 seconds while editing
            this._autoSaveTimer = setInterval(() => {
                TabManager.updateCurrentTabQuery();
            }, 5000);
            
            debug.log('QueryApp: Initialized successfully');
            debug.log('Ready to execute queries!');
            debug.log('Shortcuts: Ctrl+Enter or F5 to run query');
        },
        
        /**
         * Execute query (public API)
         */
        executeQuery() {
            return executeQuery();
        },
        
        /**
         * Get selected database
         */
        getDatabase() {
            return getDatabaseSelection();
        },
        
        /**
         * Set selected database
         */
        setDatabase(dbName) {
            selectedDatabase = dbName;
            const dbSelect = document.getElementById('databaseSelect');
            if (dbSelect) {
                dbSelect.value = dbName;
            }
        },
        
        /**
         * Check if query is in progress
         */
        isExecuting() {
            return queryInProgress;
        },
        
        /**
         * Destroy and cleanup
         */
        destroy() {
            debug.log('QueryApp: Destroying');
            
            // Clear auto-save timer
            if (this._autoSaveTimer) {
                clearInterval(this._autoSaveTimer);
            }
            
            // Save final state before cleanup
            TabManager.updateCurrentTabQuery();
            
            // Cleanup modules (TabManager.destroy clears DOM only, not storage)
            TabManager.destroy();
            EditorManager.destroy();
            ResultsManager.destroy();
            
            // Remove event listeners
            document.removeEventListener('keydown', handleKeyboardShortcuts);
            
            // Remove global functions
            delete window.executeQuery;
            delete window.sortTable;
            
            debug.log('QueryApp: Destroyed');
        }
    };
})();
