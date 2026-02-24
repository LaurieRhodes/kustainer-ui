/**
 * EditorManager.js
 * 
 * Manages the Monaco editor instance:
 * - Initialize Monaco with KQL syntax highlighting
 * - Handle editor resizing
 * - Manage editor content
 * - Provide query execution interface
 */

export const EditorManager = (() => {
    // ========================================================================
    // PRIVATE STATE
    // ========================================================================
    
    let editor = null;
    let resizeHandle = null;
    let editorContainer = null;
    let isResizing = false;
    let startY = 0;
    let startHeight = 0;
    
    // Configuration
    const config = {
        defaultHeight: 300,
        minHeight: 100,
        maxHeight: 800
    };
    
    // ========================================================================
    // MONACO INITIALIZATION
    // ========================================================================
    
    /**
     * Initialize Monaco editor
     */
    function initializeMonaco() {
        const container = document.getElementById('monaco-editor');
        if (!container) {
            console.error('Monaco editor container not found');
            return;
        }
        
        editorContainer = document.getElementById('editor-container');
        
        // Monaco is loaded via CDN, check if available
        if (typeof monaco === 'undefined') {
            console.error('Monaco is not loaded');
            return;
        }
        
        debug.log('Initializing Monaco editor');
        
        // Create editor instance with empty content (TabManager will set content)
        editor = monaco.editor.create(container, {
            value: '',
            language: 'sql', // Use SQL for now, can be enhanced with custom KQL language
            theme: 'vs',
            automaticLayout: true,
            minimap: { enabled: false },
            lineNumbers: 'on',
            scrollBeyondLastLine: false,
            wordWrap: 'on',
            fontSize: 14,
            tabSize: 4,
            // Enable intellisense features
            suggestOnTriggerCharacters: true,
            quickSuggestions: {
                other: true,
                comments: false,
                strings: false
            },
            parameterHints: {
                enabled: true
            },
            suggest: {
                snippetsPreventQuickSuggestions: false,
                showKeywords: true,
                showSnippets: true,
                showFunctions: true,
                showVariables: true,
                showWords: true
            },
            acceptSuggestionOnCommitCharacter: true,
            acceptSuggestionOnEnter: 'on',
            tabCompletion: 'on'
        });
        
        debug.log('Monaco editor initialized');
        
        // Register KQL keywords and operators for better suggestions
        setupKQLSuggestions();
        
        // Listen for cursor position changes to update statement highlighting
        editor.onDidChangeCursorPosition(() => {
            updateStatementHighlight();
        });
        
        // Listen for content changes to detect query parameters
        editor.onDidChangeModelContent(() => {
            if (window.QueryParams) {
                const container = document.getElementById('editor-container');
                if (container) window.QueryParams.detect(editor.getValue(), container);
            }
            updateStatementHighlight();
        });
        
        // Initial highlight
        updateStatementHighlight();
        
        // Make editor and monaco API available globally
        window._monacoEditor = editor;
        if (typeof monaco !== 'undefined') window.monaco = monaco;

        // ── Snippet context menu action ──
        setupSnippetContextMenu();

        // Drag-and-drop .kql file import
        const editorDom = editor.getDomNode();
        if (editorDom) {
            editorDom.addEventListener('dragover', function(e) {
                e.preventDefault();
                e.stopPropagation();
                editorDom.style.outline = '2px dashed #3b82f6';
            });
            editorDom.addEventListener('dragleave', function(e) {
                e.preventDefault();
                editorDom.style.outline = '';
            });
            editorDom.addEventListener('drop', function(e) {
                e.preventDefault();
                e.stopPropagation();
                editorDom.style.outline = '';
                const files = e.dataTransfer && e.dataTransfer.files;
                if (!files || files.length === 0) return;
                const file = files[0];
                if (!file.name.endsWith('.kql') && !file.name.endsWith('.csl') && !file.name.endsWith('.kusto') && !file.name.endsWith('.txt')) {
                    if (window.showToast) window.showToast('error', 'Unsupported file type. Drop a .kql file.');
                    return;
                }
                const reader = new FileReader();
                reader.onload = function(ev) {
                    let content = ev.target.result;
                    // Parse metadata header if present
                    const lines = content.split('\n');
                    let database = null;
                    let _connectionName = null;
                    let metaEnd = 0;
                    for (let i = 0; i < lines.length; i++) {
                        const line = lines[i].trim();
                        if (line === '// ---') { metaEnd = i + 1; break; }
                        if (!line.startsWith('//')) break;
                        const dbMatch = line.match(/^\/\/\s*Database:\s*(.+)/i);
                        if (dbMatch) database = dbMatch[1].trim();
                        const connMatch = line.match(/^\/\/\s*Connection:\s*(.+)/i);
                        if (connMatch) _connectionName = connMatch[1].trim();
                    }
                    // Strip metadata header
                    const queryText = metaEnd > 0 ? lines.slice(metaEnd).join('\n').trim() : content;
                    editor.setValue(queryText);
                    // Apply metadata if found
                    if (database) {
                        const dbSelect = document.getElementById('databaseSelect');
                        if (dbSelect) { dbSelect.value = database; dbSelect.dispatchEvent(new Event('change')); }
                    }
                    if (window.showToast) window.showToast('success', 'Loaded ' + file.name);
                };
                reader.readAsText(file);
            });
        }
    }
    
    /**
     * Setup KQL-specific suggestions
     */
    function setupKQLSuggestions() {
        // Register completion provider for KQL keywords
        monaco.languages.registerCompletionItemProvider('sql', {
            provideCompletionItems: function(model, position) {
                const word = model.getWordUntilPosition(position);
                const range = {
                    startLineNumber: position.lineNumber,
                    endLineNumber: position.lineNumber,
                    startColumn: word.startColumn,
                    endColumn: word.endColumn
                };
                
                const suggestions = [
                    // KQL operators
                    { label: 'where', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'where ', range },
                    { label: 'take', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'take ', range },
                    { label: 'limit', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'limit ', range },
                    { label: 'project', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'project ', range },
                    { label: 'extend', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'extend ', range },
                    { label: 'summarize', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'summarize ', range },
                    { label: 'sort by', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'sort by ', range },
                    { label: 'order by', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'order by ', range },
                    { label: 'top', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'top ', range },
                    { label: 'distinct', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'distinct ', range },
                    { label: 'count', kind: monaco.languages.CompletionItemKind.Function, insertText: 'count()', range },
                    { label: 'join', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'join kind=inner ', range },
                    { label: 'union', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'union ', range },
                    { label: 'render', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'render ', range },
                    { label: 'mv-expand', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'mv-expand ', range },
                    { label: 'parse', kind: monaco.languages.CompletionItemKind.Keyword, insertText: 'parse ', range },
                    
                    // Aggregation functions
                    { label: 'sum', kind: monaco.languages.CompletionItemKind.Function, insertText: 'sum()', range },
                    { label: 'avg', kind: monaco.languages.CompletionItemKind.Function, insertText: 'avg()', range },
                    { label: 'min', kind: monaco.languages.CompletionItemKind.Function, insertText: 'min()', range },
                    { label: 'max', kind: monaco.languages.CompletionItemKind.Function, insertText: 'max()', range },
                    { label: 'dcount', kind: monaco.languages.CompletionItemKind.Function, insertText: 'dcount()', range },
                    { label: 'countif', kind: monaco.languages.CompletionItemKind.Function, insertText: 'countif()', range },
                    { label: 'sumif', kind: monaco.languages.CompletionItemKind.Function, insertText: 'sumif()', range },
                    { label: 'percentile', kind: monaco.languages.CompletionItemKind.Function, insertText: 'percentile()', range },
                    
                    // String functions
                    { label: 'tolower', kind: monaco.languages.CompletionItemKind.Function, insertText: 'tolower()', range },
                    { label: 'toupper', kind: monaco.languages.CompletionItemKind.Function, insertText: 'toupper()', range },
                    { label: 'strcat', kind: monaco.languages.CompletionItemKind.Function, insertText: 'strcat()', range },
                    { label: 'strlen', kind: monaco.languages.CompletionItemKind.Function, insertText: 'strlen()', range },
                    { label: 'substring', kind: monaco.languages.CompletionItemKind.Function, insertText: 'substring()', range },
                    { label: 'split', kind: monaco.languages.CompletionItemKind.Function, insertText: 'split()', range },
                    
                    // DateTime functions
                    { label: 'now', kind: monaco.languages.CompletionItemKind.Function, insertText: 'now()', range },
                    { label: 'ago', kind: monaco.languages.CompletionItemKind.Function, insertText: 'ago()', range },
                    { label: 'startofday', kind: monaco.languages.CompletionItemKind.Function, insertText: 'startofday()', range },
                    { label: 'endofday', kind: monaco.languages.CompletionItemKind.Function, insertText: 'endofday()', range },
                    { label: 'startofweek', kind: monaco.languages.CompletionItemKind.Function, insertText: 'startofweek()', range },
                    { label: 'bin', kind: monaco.languages.CompletionItemKind.Function, insertText: 'bin()', range },
                    
                    // Render options
                    { label: 'render columnchart', kind: monaco.languages.CompletionItemKind.Snippet, insertText: 'render columnchart', range },
                    { label: 'render barchart', kind: monaco.languages.CompletionItemKind.Snippet, insertText: 'render barchart', range },
                    { label: 'render piechart', kind: monaco.languages.CompletionItemKind.Snippet, insertText: 'render piechart', range },
                    { label: 'render linechart', kind: monaco.languages.CompletionItemKind.Snippet, insertText: 'render linechart', range },
                    { label: 'render timechart', kind: monaco.languages.CompletionItemKind.Snippet, insertText: 'render timechart', range },
                    
                    // Common snippets
                    { label: 'take top 10', kind: monaco.languages.CompletionItemKind.Snippet, insertText: '| take 10', range },
                    { label: 'where contains', kind: monaco.languages.CompletionItemKind.Snippet, insertText: '| where ${1:column} contains "${2:value}"', insertTextRules: monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet, range },
                    { label: 'summarize by', kind: monaco.languages.CompletionItemKind.Snippet, insertText: '| summarize count() by ${1:column}', insertTextRules: monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet, range }
                ];
                
                return { suggestions: suggestions };
            }
        });
        
        debug.log('KQL suggestions registered');
    }

    // ========================================================================
    // SNIPPET CONTEXT MENU
    // ========================================================================

    /**
     * Add "Insert Code Snippet" to the Monaco right-click context menu.
     * Opens a picker overlay grouped by folder, filtered to the current
     * connection type.
     */
    function setupSnippetContextMenu() {
        if (!editor) return;

        editor.addAction({
            id: 'insert-code-snippet',
            label: 'Insert Code Snippet...',
            contextMenuGroupId: '9_cutcopypaste',
            contextMenuOrder: 99,
            keybindings: [
                monaco.KeyMod.CtrlCmd | monaco.KeyMod.Shift | monaco.KeyCode.KeyK
            ],
            run: function () {
                _openSnippetPicker();
            }
        });
    }

    /**
     * Fetch snippets and show a floating picker overlay near the cursor.
     */
    function _openSnippetPicker() {
        // Determine current connection type from the hidden input synced by Alpine
        let connType = '';
        let ctEl = document.getElementById('connectionType');
        if (ctEl) {
            let ct = ctEl.value;
            connType = (!ct || ct === 'local') ? 'adx' : ct;
        }

        let url = '/api/snippets/';
        if (connType) url += '?connection_type=' + encodeURIComponent(connType);

        fetch(url)
            .then(function (r) { return r.json(); })
            .then(function (snippets) {
                if (!snippets || snippets.length === 0) {
                    if (window.showToast) window.showToast('info', 'No snippets for this data source. Create some from the Snippets page.');
                    return;
                }
                _showSnippetOverlay(snippets);
            })
            .catch(function () {
                if (window.showToast) window.showToast('error', 'Failed to load snippets');
            });
    }

    /**
     * Render the snippet picker overlay.
     */
    function _showSnippetOverlay(snippets) {
        // Remove any existing overlay
        _closeSnippetOverlay();

        // Group by folder
        let groups = {};
        snippets.forEach(function (sn) {
            let f = sn.folder || 'Ungrouped';
            if (!groups[f]) groups[f] = [];
            groups[f].push(sn);
        });
        let folderNames = Object.keys(groups).sort(function (a, b) {
            if (a === 'Ungrouped') return 1;
            if (b === 'Ungrouped') return -1;
            return a.localeCompare(b);
        });

        // Position near cursor
        let cursorCoords = null;
        if (editor) {
            let pos = editor.getPosition();
            cursorCoords = editor.getScrolledVisiblePosition(pos);
        }
        let editorDom = editor ? editor.getDomNode() : null;
        let editorRect = editorDom ? editorDom.getBoundingClientRect() : { left: 200, top: 200 };

        let left = editorRect.left + (cursorCoords ? cursorCoords.left : 40);
        let top = editorRect.top + (cursorCoords ? cursorCoords.top + cursorCoords.height : 40);

        // Clamp to viewport
        if (left + 320 > window.innerWidth) left = window.innerWidth - 330;
        if (top + 400 > window.innerHeight) top = window.innerHeight - 410;
        if (left < 10) left = 10;
        if (top < 10) top = 10;

        // Build overlay DOM
        let overlay = document.createElement('div');
        overlay.id = 'snippet-picker-overlay';
        overlay.style.cssText = 'position:fixed;z-index:10000;left:' + left + 'px;top:' + top + 'px;width:300px;max-height:380px;background:#fff;border:1px solid #d1d5db;border-radius:8px;box-shadow:0 10px 25px rgba(0,0,0,.15);display:flex;flex-direction:column;font-family:system-ui,sans-serif;';

        // Search header
        let header = document.createElement('div');
        header.style.cssText = 'padding:8px 10px;border-bottom:1px solid #e5e7eb;';
        let searchInput = document.createElement('input');
        searchInput.type = 'text';
        searchInput.placeholder = 'Search snippets...';
        searchInput.style.cssText = 'width:100%;font-size:12px;border:1px solid #d1d5db;border-radius:4px;padding:4px 8px;outline:none;';
        searchInput.addEventListener('focus', function () { searchInput.style.borderColor = '#3b82f6'; });
        searchInput.addEventListener('blur', function () { searchInput.style.borderColor = '#d1d5db'; });
        header.appendChild(searchInput);
        overlay.appendChild(header);

        // Scrollable body
        let body = document.createElement('div');
        body.style.cssText = 'flex:1;overflow-y:auto;';
        overlay.appendChild(body);

        // Footer
        let footer = document.createElement('div');
        footer.style.cssText = 'padding:4px 10px;border-top:1px solid #e5e7eb;display:flex;justify-content:space-between;align-items:center;';
        footer.innerHTML = '<span style="font-size:10px;color:#9ca3af;">' + snippets.length + ' snippets</span><span style="font-size:10px;color:#9ca3af;">Esc to close</span>';
        overlay.appendChild(footer);

        // Render function
        function renderList(filter) {
            body.innerHTML = '';
            let count = 0;
            folderNames.forEach(function (fname) {
                let items = groups[fname].filter(function (sn) {
                    if (!filter) return true;
                    let f = filter.toLowerCase();
                    return sn.name.toLowerCase().indexOf(f) !== -1 ||
                        (sn.description || '').toLowerCase().indexOf(f) !== -1 ||
                        (sn.tags || []).some(function (t) { return t.toLowerCase().indexOf(f) !== -1; });
                });
                if (items.length === 0) return;

                // Folder header
                let fh = document.createElement('div');
                fh.style.cssText = 'padding:3px 10px;font-size:10px;font-weight:600;color:#6b7280;text-transform:uppercase;letter-spacing:0.05em;background:#f9fafb;border-bottom:1px solid #f3f4f6;display:flex;align-items:center;gap:4px;cursor:pointer;user-select:none;';
                let arrow = document.createElement('span');
                arrow.textContent = '\u25BE';
                arrow.style.cssText = 'font-size:9px;transition:transform .15s;';
                fh.appendChild(arrow);
                let flabel = document.createElement('span');
                flabel.textContent = fname;
                fh.appendChild(flabel);
                let fcount = document.createElement('span');
                fcount.textContent = items.length;
                fcount.style.cssText = 'margin-left:auto;font-weight:400;color:#9ca3af;';
                fh.appendChild(fcount);
                body.appendChild(fh);

                let itemContainer = document.createElement('div');
                body.appendChild(itemContainer);

                // Collapse/expand
                fh.addEventListener('click', function () {
                    let hidden = itemContainer.style.display === 'none';
                    itemContainer.style.display = hidden ? '' : 'none';
                    arrow.style.transform = hidden ? '' : 'rotate(-90deg)';
                });

                items.forEach(function (sn) {
                    count++;
                    let row = document.createElement('div');
                    row.style.cssText = 'padding:5px 10px;cursor:pointer;border-bottom:1px solid #f9fafb;transition:background .1s;';
                    row.addEventListener('mouseenter', function () { row.style.background = '#eff6ff'; });
                    row.addEventListener('mouseleave', function () { row.style.background = ''; });

                    let nameEl = document.createElement('div');
                    nameEl.style.cssText = 'font-size:12px;font-weight:500;color:#1f2937;';
                    nameEl.textContent = sn.name;
                    row.appendChild(nameEl);

                    if (sn.description) {
                        let desc = document.createElement('div');
                        desc.style.cssText = 'font-size:10px;color:#6b7280;margin-top:1px;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;';
                        desc.textContent = sn.description;
                        row.appendChild(desc);
                    }

                    // Tags row
                    if ((sn.tags && sn.tags.length) || (sn.variables && sn.variables.length)) {
                        let tagsRow = document.createElement('div');
                        tagsRow.style.cssText = 'display:flex;gap:3px;margin-top:2px;flex-wrap:wrap;';
                        (sn.tags || []).slice(0, 3).forEach(function (t) {
                            let tag = document.createElement('span');
                            tag.style.cssText = 'font-size:9px;padding:0 4px;background:#f3f4f6;color:#6b7280;border-radius:3px;';
                            tag.textContent = t;
                            tagsRow.appendChild(tag);
                        });
                        if (sn.variables && sn.variables.length) {
                            let vbadge = document.createElement('span');
                            vbadge.style.cssText = 'font-size:9px;padding:0 4px;background:#dbeafe;color:#2563eb;border-radius:3px;';
                            vbadge.textContent = sn.variables.length + ' var' + (sn.variables.length > 1 ? 's' : '');
                            tagsRow.appendChild(vbadge);
                        }
                        row.appendChild(tagsRow);
                    }

                    row.addEventListener('click', function () {
                        _insertSnippetFromPicker(sn);
                        _closeSnippetOverlay();
                    });

                    itemContainer.appendChild(row);
                });
            });
            if (count === 0) {
                let empty = document.createElement('div');
                empty.style.cssText = 'padding:16px;text-align:center;font-size:12px;color:#9ca3af;';
                empty.textContent = filter ? 'No matching snippets' : 'No snippets available';
                body.appendChild(empty);
            }
        }

        renderList('');

        // Search filtering
        searchInput.addEventListener('input', function () {
            renderList(searchInput.value);
        });

        // Add to DOM
        document.body.appendChild(overlay);

        // Focus search
        setTimeout(function () { searchInput.focus(); }, 50);

        // Close on Escape or click outside
        function onKey(e) {
            if (e.key === 'Escape') {
                e.preventDefault();
                e.stopPropagation();
                _closeSnippetOverlay();
                document.removeEventListener('keydown', onKey, true);
            }
        }
        document.addEventListener('keydown', onKey, true);

        function onClickOutside(e) {
            if (!overlay.contains(e.target)) {
                _closeSnippetOverlay();
                document.removeEventListener('mousedown', onClickOutside, true);
            }
        }
        // Defer so the current click doesn't immediately close it
        setTimeout(function () {
            document.addEventListener('mousedown', onClickOutside, true);
        }, 100);

        // Store cleanup refs
        overlay._cleanup = function () {
            document.removeEventListener('keydown', onKey, true);
            document.removeEventListener('mousedown', onClickOutside, true);
        };
    }

    /**
     * Insert a snippet, prompting for variables.
     */
    function _insertSnippetFromPicker(sn) {
        if (!editor) return;
        let query = sn.query;

        if (sn.variables && sn.variables.length > 0) {
            for (let i = 0; i < sn.variables.length; i++) {
                let v = sn.variables[i];
                let val = prompt(v.description || ('Value for ' + v.name), v.default || '');
                if (val === null) return; // cancelled
                let escaped = v.name.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
                let re = new RegExp('\\{\\{' + escaped + '\\}\\}', 'g');
                query = query.replace(re, val);
            }
        }

        let selection = editor.getSelection();
        let op = {
            identifier: { major: 1, minor: 1 },
            range: selection,
            text: query,
            forceMoveMarkers: true
        };
        editor.executeEdits('snippet-insert', [op]);
        editor.focus();
    }

    /**
     * Close the snippet picker overlay.
     */
    function _closeSnippetOverlay() {
        let existing = document.getElementById('snippet-picker-overlay');
        if (existing) {
            if (existing._cleanup) existing._cleanup();
            existing.remove();
        }
        if (editor) editor.focus();
    }
    
    // ========================================================================
    // EDITOR RESIZING
    // ========================================================================
    
    /**
     * Handle mousedown on resize handle
     */
    function handleResizeStart(e) {
        isResizing = true;
        startY = e.pageY;
        startHeight = editorContainer.offsetHeight;
        
        document.addEventListener('mousemove', handleResizeMove);
        document.addEventListener('mouseup', handleResizeEnd);
        
        document.body.style.cursor = 'ns-resize';
        
        debug.log('Editor resize started');
    }
    
    /**
     * Handle mouse move during resize
     */
    function handleResizeMove(e) {
        if (!isResizing) return;
        
        const diff = e.pageY - startY;
        const newHeight = startHeight + diff;
        
        if (newHeight >= config.minHeight && newHeight <= config.maxHeight) {
            editorContainer.style.height = newHeight + 'px';
            
            // Trigger Monaco layout update
            if (editor) {
                editor.layout();
            }
        }
    }
    
    /**
     * Handle mouseup to end resize
     */
    function handleResizeEnd() {
        if (!isResizing) return;
        
        isResizing = false;
        document.removeEventListener('mousemove', handleResizeMove);
        document.removeEventListener('mouseup', handleResizeEnd);
        
        document.body.style.cursor = 'default';
        
        // Notify other components (graph view, etc.) that layout changed
        document.dispatchEvent(new CustomEvent('editor-resized'));
        
        debug.log('Editor resize ended. Height:', editorContainer.offsetHeight);
    }
    
    /**
     * Initialize resize handle
     */
    function initializeResizeHandle() {
        resizeHandle = document.getElementById('vertical-resize-handle');
        if (!resizeHandle) {
            console.warn('Resize handle not found');
            return;
        }
        
        resizeHandle.addEventListener('mousedown', handleResizeStart);
        
        debug.log('Resize handle initialized');
    }
    
    // ========================================================================
    // CONTENT MANAGEMENT
    // ========================================================================
    
    /**
     * Get current query text
     */
    function getQueryText() {
        if (!editor) return '';
        return editor.getValue();
    }
    
    /**
     * Get the query statement at the current cursor position
     * Mimics Azure Data Explorer behavior - finds statement boundaries using semicolons
     */
    let _updatingDecorations = false;
    function getStatementAtCursor() {
        if (!editor) return '';
        
        const model = editor.getModel();
        if (!model) return '';
        
        const position = editor.getPosition();
        const lineCount = model.getLineCount();
        const cursorLine = position.lineNumber;
        
        // KQL statements are separated by blank lines (like Azure Data Explorer).
        // A "block" is a contiguous group of non-empty lines.
        // Find the block boundaries around the cursor.
        
        // If cursor is on a blank line, search downward for the next block
        let anchorLine = cursorLine;
        if (model.getLineContent(anchorLine).trim() === '') {
            // Look down first
            while (anchorLine <= lineCount && model.getLineContent(anchorLine).trim() === '') {
                anchorLine++;
            }
            // If nothing below, look up
            if (anchorLine > lineCount) {
                anchorLine = cursorLine;
                while (anchorLine >= 1 && model.getLineContent(anchorLine).trim() === '') {
                    anchorLine--;
                }
            }
            if (anchorLine < 1 || anchorLine > lineCount) {
                return '';
            }
        }
        
        // Walk upward to find the start of this block
        let startLine = anchorLine;
        while (startLine > 1 && model.getLineContent(startLine - 1).trim() !== '') {
            startLine--;
        }
        
        // Walk downward to find the end of this block
        let endLine = anchorLine;
        while (endLine < lineCount && model.getLineContent(endLine + 1).trim() !== '') {
            endLine++;
        }
        
        // Extract the statement
        const lines = [];
        for (let i = startLine; i <= endLine; i++) {
            lines.push(model.getLineContent(i));
        }
        const statement = lines.join('\n').trim();
        
        if (!statement) {
            return '';
        }
        
        // Strip trailing semicolons (some users add them from SQL habit)
        const cleaned = statement.replace(/;\s*$/, '').trim();
        
        // Highlight the block (use guard to prevent recursive deltaDecorations)
        const endCol = model.getLineMaxColumn(endLine);
        if (!_updatingDecorations) {
            _updatingDecorations = true;
            try { highlightStatement(startLine, 1, endLine, endCol); } finally { _updatingDecorations = false; }
        }
        
        // Store start position for error marker offset
        window._lastStatementStartLine = startLine;
        window._lastStatementStartCol = 1;
        
        return cleaned;
    }
    
    /**
     * Highlight a range in the editor (light blue background like Azure Data Explorer)
     */
    function highlightStatement(startLine, startColumn, endLine, endColumn) {
        if (!editor) return;
        
        // Atomically replace previous decorations with new one
        window._statementDecorations = editor.deltaDecorations(
            window._statementDecorations || [], 
            [{
                range: new monaco.Range(startLine, startColumn, endLine, endColumn),
                options: {
                    className: 'active-statement-highlight',
                    isWholeLine: true,
                    linesDecorationsClassName: 'active-statement-gutter'
                }
            }]
        );
        
        // Add CSS for highlighting if not exists
        if (!document.getElementById('statement-highlight-style')) {
            const style = document.createElement('style');
            style.id = 'statement-highlight-style';
            style.textContent = `
                .active-statement-highlight {
                    background-color: rgba(173, 214, 255, 0.15);
                }
                .active-statement-gutter {
                    background-color: #2563eb;
                    width: 3px !important;
                    margin-left: 3px;
                }
            `;
            document.head.appendChild(style);
        }
    }
    
    /**
     * Update statement highlighting on cursor position change
     */
    function updateStatementHighlight() {
        if (!editor || _updatingDecorations) return;
        _updatingDecorations = true;
        try { _updateStatementHighlightInner(); } finally { _updatingDecorations = false; }
    }
    function _updateStatementHighlightInner() {
        const model = editor.getModel();
        if (!model) return;
        
        const lineCount = model.getLineCount();
        const cursorLine = editor.getPosition().lineNumber;
        
        // Find the block of contiguous non-empty lines around the cursor
        let anchorLine = cursorLine;
        if (model.getLineContent(anchorLine).trim() === '') {
            // Cursor on blank line — no block to highlight
            window._statementDecorations = editor.deltaDecorations(
                window._statementDecorations || [], []
            );
            return;
        }
        
        let startLine = anchorLine;
        while (startLine > 1 && model.getLineContent(startLine - 1).trim() !== '') {
            startLine--;
        }
        
        let endLine = anchorLine;
        while (endLine < lineCount && model.getLineContent(endLine + 1).trim() !== '') {
            endLine++;
        }
        
        const endCol = model.getLineMaxColumn(endLine);
        highlightStatement(startLine, 1, endLine, endCol);
    }
    
    /**
     * Set query text
     */
    function setQueryText(text) {
        if (!editor) return;
        editor.setValue(text);
    }
    
    /**
     * Insert text at cursor position
     */
    function insertText(text) {
        if (!editor) return;
        
        const position = editor.getPosition();
        const range = new monaco.Range(
            position.lineNumber,
            position.column,
            position.lineNumber,
            position.column
        );
        
        editor.executeEdits('insert-text', [{
            range: range,
            text: text
        }]);
        
        editor.focus();
    }
    
    /**
     * Get selected text
     */
    function getSelectedText() {
        if (!editor) return '';
        
        const selection = editor.getSelection();
        return editor.getModel().getValueInRange(selection);
    }
    
    // ========================================================================
    // HELPER FUNCTIONS
    // ========================================================================
    
    /**
     * Focus the editor
     */
    function focus() {
        if (editor) {
            editor.focus();
        }
    }
    
    /**
     * Clear the editor
     */
    function clear() {
        if (editor) {
            editor.setValue('');
        }
    }
    
    // ========================================================================
    // PUBLIC API
    // ========================================================================
    
    return {
        /**
         * Initialize the editor manager
         */
        init() {
            debug.log('EditorManager: Initializing');
            
            // Create a promise that resolves when Monaco is ready
            this._ready = new Promise((resolve) => {
                this._resolveReady = resolve;
            });
            
            // Wait for Monaco to be ready
            if (typeof require !== 'undefined') {
                require.config({ paths: { vs: 'https://cdnjs.cloudflare.com/ajax/libs/monaco-editor/0.45.0/min/vs' } });
                require(['vs/editor/editor.main'], () => {
                    initializeMonaco();
                    initializeResizeHandle();
                    this._resolveReady();
                });
            } else {
                // Monaco loaded globally
                initializeMonaco();
                initializeResizeHandle();
                this._resolveReady();
            }
            
            // Make global functions for backward compatibility
            window.insertTableName = (tableName) => {
                if (!editor) return;
                const pos = editor.getPosition();
                const textToInsert = tableName + '\n| ';
                editor.executeEdits('insert-table', [{
                    range: new monaco.Range(pos.lineNumber, pos.column, pos.lineNumber, pos.column),
                    text: textToInsert
                }]);
                // Place cursor after "| "
                const newLine = pos.lineNumber + 1;
                editor.setPosition({ lineNumber: newLine, column: 3 });
                editor.focus();
            };
            window.insertFunctionName = (funcName) => this.insertText(funcName);
            
            debug.log('EditorManager: Initialized');
        },
        
        /**
         * Promise that resolves when Monaco editor is fully initialized
         */
        ready() {
            return this._ready || Promise.resolve();
        },
        
        /**
         * Get query text
         */
        getQuery() {
            return getQueryText();
        },
        
        /**
         * Get statement at cursor position (for execution)
         */
        getStatementAtCursor() {
            return getStatementAtCursor();
        },
        
        /**
         * Set query text
         */
        setQuery(text) {
            setQueryText(text);
        },
        
        /**
         * Insert text at cursor
         */
        insertText(text) {
            insertText(text);
        },
        
        /**
         * Get selected text
         */
        getSelection() {
            return getSelectedText();
        },
        
        /**
         * Focus editor
         */
        focus() {
            focus();
        },
        
        /**
         * Clear editor
         */
        clear() {
            clear();
        },
        
        /**
         * Get editor instance (for advanced use)
         */
        getEditor() {
            return editor;
        },
        
        /**
         * Destroy editor
         */
        destroy() {
            debug.log('EditorManager: Destroying');
            
            if (editor) {
                editor.dispose();
                editor = null;
            }
            
            if (resizeHandle) {
                resizeHandle.removeEventListener('mousedown', handleResizeStart);
            }
            
            document.removeEventListener('mousemove', handleResizeMove);
            document.removeEventListener('mouseup', handleResizeEnd);
            
            delete window._monacoEditor;
            delete window.insertTableName;
            delete window.insertFunctionName;
            
            debug.log('EditorManager: Destroyed');
        }
    };
})();
