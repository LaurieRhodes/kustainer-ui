/**
 * TableInteractions.js
 * 
 * Handles all table interactions:
 * - Column resizing (drag column borders)
 * - Column reordering (drag-and-drop headers)
 * - Column sorting (click sort buttons)
 * 
 * Uses event delegation to work with dynamically loaded content (HTMX).
 */

export const TableInteractions = (() => {
    // ========================================================================
    // PRIVATE STATE
    // ========================================================================
    
    let resizeState = null;
    let dragState = null;
    let activeTable = null;
    
    // Configuration
    const config = {
        minColumnWidth: 50,
        dragOpacity: 0.4,
        dropHighlightClass: 'bg-blue-100'
    };
    
    // ========================================================================
    // COLUMN RESIZING
    // ========================================================================
    
    /**
     * Handle mousedown on column resizer
     */
    function handleResizeStart(e) {
        // Only handle .column-resizer elements
        if (!e.target.classList.contains('column-resizer')) {
            return;
        }
        
        e.preventDefault();
        e.stopPropagation();
        
        const th = e.target.parentElement;
        
        resizeState = {
            startX: e.pageX,
            startWidth: th.offsetWidth,
            column: th,
            tableIndex: th.dataset.tableIndex,
            colIndex: th.dataset.colIndex
        };
        
        // Add global listeners for drag
        document.addEventListener('mousemove', handleResizeMove);
        document.addEventListener('mouseup', handleResizeEnd);
        
        // Change cursor
        document.body.style.cursor = 'col-resize';
        
        debug.log('Column resize started:', resizeState);
    }
    
    /**
     * Handle mouse move during resize
     */
    function handleResizeMove(e) {
        if (!resizeState) return;
        
        const diff = e.pageX - resizeState.startX;
        const newWidth = resizeState.startWidth + diff;
        
        if (newWidth >= config.minColumnWidth) {
            resizeState.column.style.width = newWidth + 'px';
            resizeState.column.style.minWidth = newWidth + 'px';
        }
    }
    
    /**
     * Handle mouseup to end resize
     */
    function handleResizeEnd(_e) {
        if (!resizeState) return;
        
        debug.log('Column resize ended. Final width:', resizeState.column.offsetWidth);
        
        // Cleanup
        resizeState = null;
        document.removeEventListener('mousemove', handleResizeMove);
        document.removeEventListener('mouseup', handleResizeEnd);
        document.body.style.cursor = 'default';
    }
    
    // ========================================================================
    // COLUMN DRAG-AND-DROP REORDERING
    // ========================================================================
    
    /**
     * Handle dragstart on column header
     */
    function handleDragStart(e) {
        // Only handle sortable headers (not resizers)
        if (!e.target.classList.contains('sortable-header') || 
            e.target.classList.contains('column-resizer')) {
            return;
        }
        
        dragState = {
            srcElement: e.target,
            srcIndex: parseInt(e.target.dataset.colIndex),
            tableIndex: parseInt(e.target.dataset.tableIndex)
        };
        
        e.target.style.opacity = config.dragOpacity;
        e.dataTransfer.effectAllowed = 'move';
        e.dataTransfer.setData('text/html', e.target.innerHTML);
        
        debug.log('Column drag started:', dragState);
    }
    
    /**
     * Handle dragover event
     */
    function handleDragOver(e) {
        if (!dragState) return;
        
        if (e.preventDefault) {
            e.preventDefault();
        }
        
        e.dataTransfer.dropEffect = 'move';
        return false;
    }
    
    /**
     * Handle dragenter event
     */
    function handleDragEnter(e) {
        if (!dragState) return;
        
        const target = e.target.closest('.sortable-header');
        if (target && target !== dragState.srcElement) {
            target.classList.add(config.dropHighlightClass);
        }
    }
    
    /**
     * Handle dragleave event
     */
    function handleDragLeave(e) {
        if (!dragState) return;
        
        const target = e.target.closest('.sortable-header');
        if (target) {
            target.classList.remove(config.dropHighlightClass);
        }
    }
    
    /**
     * Handle drop event
     */
    function handleDrop(e) {
        if (!dragState) return;
        
        if (e.stopPropagation) {
            e.stopPropagation();
        }
        
        const target = e.target.closest('.sortable-header');
        if (!target || target === dragState.srcElement) {
            return false;
        }
        
        const tgtIndex = parseInt(target.dataset.colIndex);
        const tableIndex = dragState.tableIndex;
        
        debug.log(`Reordering columns in table ${tableIndex}: ${dragState.srcIndex} -> ${tgtIndex}`);
        
        // Perform the reorder
        reorderColumns(tableIndex, dragState.srcIndex, tgtIndex);
        
        // Cleanup
        target.classList.remove(config.dropHighlightClass);
        
        return false;
    }
    
    /**
     * Handle dragend event
     */
    function handleDragEnd(_e) {
        if (!dragState) return;
        
        // Reset opacity
        dragState.srcElement.style.opacity = '1';
        
        // Remove all drop highlights
        document.querySelectorAll('.sortable-header').forEach(header => {
            header.classList.remove(config.dropHighlightClass);
        });
        
        dragState = null;
        debug.log('Column drag ended');
    }
    
    /**
     * Reorder columns in the table
     */
    function reorderColumns(tableIdx, srcIdx, tgtIdx) {
        const table = document.getElementById(`results-table-${tableIdx}`);
        if (!table) {
            console.error(`Table not found: results-table-${tableIdx}`);
            return;
        }
        
        const headerRow = document.getElementById(`header-row-${tableIdx}`);
        const tbody = document.getElementById(`tbody-${tableIdx}`);
        
        if (!headerRow || !tbody) {
            console.error('Header row or tbody not found');
            return;
        }
        
        // Reorder header
        const headers = Array.from(headerRow.querySelectorAll('th'));
        const srcHeader = headers[srcIdx];
        const tgtHeader = headers[tgtIdx];
        
        if (!srcHeader || !tgtHeader) {
            console.error('Source or target header not found');
            return;
        }
        
        if (srcIdx < tgtIdx) {
            tgtHeader.after(srcHeader);
        } else {
            tgtHeader.before(srcHeader);
        }
        
        // Reorder all body rows
        tbody.querySelectorAll('tr').forEach(row => {
            const cells = Array.from(row.querySelectorAll('td'));
            const srcCell = cells[srcIdx];
            const tgtCell = cells[tgtIdx];
            
            if (srcCell && tgtCell) {
                if (srcIdx < tgtIdx) {
                    tgtCell.after(srcCell);
                } else {
                    tgtCell.before(srcCell);
                }
            }
        });
        
        // Update data-col-index attributes
        headerRow.querySelectorAll('th').forEach((th, newIdx) => {
            th.dataset.colIndex = newIdx;
        });
        
        tbody.querySelectorAll('tr').forEach(row => {
            row.querySelectorAll('td').forEach((td, newIdx) => {
                td.dataset.col = newIdx;
            });
        });
        
        debug.log('Column reorder complete');
    }
    
    // ========================================================================
    // COLUMN SORTING
    // ========================================================================
    
    /**
     * Sort table by column
     */
    function sortTable(tableIdx, colIdx, direction) {
        debug.log(`Sorting table ${tableIdx}, column ${colIdx}, direction: ${direction}`);
        
        const tbody = document.getElementById(`tbody-${tableIdx}`);
        if (!tbody) {
            console.error(`Table body not found: tbody-${tableIdx}`);
            return;
        }
        
        const rows = Array.from(tbody.querySelectorAll('tr'));
        
        rows.sort((a, b) => {
            const aCells = a.querySelectorAll('td');
            const bCells = b.querySelectorAll('td');
            
            if (colIdx >= aCells.length || colIdx >= bCells.length) {
                return 0;
            }
            
            const aCell = aCells[colIdx].textContent.trim();
            const bCell = bCells[colIdx].textContent.trim();
            
            // Try parsing as number first
            const aNum = parseFloat(aCell);
            const bNum = parseFloat(bCell);
            
            if (!isNaN(aNum) && !isNaN(bNum)) {
                return direction === 'asc' ? aNum - bNum : bNum - aNum;
            }
            
            // Try parsing as datetime
            const aDate = new Date(aCell);
            const bDate = new Date(bCell);
            
            if (!isNaN(aDate.getTime()) && !isNaN(bDate.getTime()) && aCell.match(/\d{4}-\d{2}-\d{2}/)) {
                return direction === 'asc' ? aDate - bDate : bDate - aDate;
            }
            
            // Fall back to string comparison
            return direction === 'asc' ? aCell.localeCompare(bCell) : bCell.localeCompare(aCell);
        });
        
        rows.forEach(row => tbody.appendChild(row));
        debug.log(`Sorted ${rows.length} rows`);
    }
    
    /**
     * Handle sort button clicks via event delegation
     */
    function handleSortClick(e) {
        const button = e.target.closest('[data-action="sort"]');
        if (!button) return;
        
        e.preventDefault();
        e.stopPropagation();
        
        const tableIdx = parseInt(button.dataset.table);
        const colIdx = parseInt(button.dataset.col);
        const direction = button.dataset.dir;
        
        sortTable(tableIdx, colIdx, direction);
    }
    
    // ========================================================================
    // PUBLIC API
    // ========================================================================
    
    return {
        /**
         * Initialize table interactions for a specific table
         */
        init(tableElement) {
            if (!tableElement) {
                console.error('TableInteractions.init: No table element provided');
                return;
            }
            
            activeTable = tableElement;
            
            debug.log('Initializing TableInteractions for table:', tableElement.id);
            
            // Attach event listeners using delegation
            // Resize handlers
            tableElement.addEventListener('mousedown', handleResizeStart);
            
            // Drag-and-drop handlers
            tableElement.addEventListener('dragstart', handleDragStart);
            tableElement.addEventListener('dragover', handleDragOver);
            tableElement.addEventListener('dragenter', handleDragEnter);
            tableElement.addEventListener('dragleave', handleDragLeave);
            tableElement.addEventListener('drop', handleDrop);
            tableElement.addEventListener('dragend', handleDragEnd);
            
            // Sort button clicks
            tableElement.addEventListener('click', handleSortClick);
            
            debug.log('TableInteractions initialized successfully');
        },
        
        /**
         * Destroy and cleanup
         */
        destroy() {
            if (!activeTable) return;
            
            // Remove all event listeners
            activeTable.removeEventListener('mousedown', handleResizeStart);
            activeTable.removeEventListener('dragstart', handleDragStart);
            activeTable.removeEventListener('dragover', handleDragOver);
            activeTable.removeEventListener('dragenter', handleDragEnter);
            activeTable.removeEventListener('dragleave', handleDragLeave);
            activeTable.removeEventListener('drop', handleDrop);
            activeTable.removeEventListener('dragend', handleDragEnd);
            activeTable.removeEventListener('click', handleSortClick);
            
            // Cleanup global listeners if any
            document.removeEventListener('mousemove', handleResizeMove);
            document.removeEventListener('mouseup', handleResizeEnd);
            
            activeTable = null;
            resizeState = null;
            dragState = null;
            
            debug.log('TableInteractions destroyed');
        },
        
        /**
         * Manual sort (for external calls)
         */
        sort(tableIdx, colIdx, direction) {
            sortTable(tableIdx, colIdx, direction);
        }
    };
})();
