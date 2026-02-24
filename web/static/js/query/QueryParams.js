/**
 * QueryParams — detects and manages KQL query_parameters declarations.
 * Shows an inline parameter bar when parameters are found in the editor.
 */
const QueryParams = (function() {
    let params = [];
    let barEl = null;

    // Parse declare query_parameters(...) from query text
    function parse(text) {
        const match = text.match(/declare\s+query_parameters\s*\(([^)]+)\)/i);
        if (!match) return [];
        
        const inner = match[1];
        const result = [];
        
        // Split on commas not inside parens/brackets (handles nested types)
        let depth = 0;
        let current = '';
        for (let i = 0; i < inner.length; i++) {
            const ch = inner[i];
            if (ch === '(' || ch === '[') depth++;
            else if (ch === ')' || ch === ']') depth--;
            else if (ch === ',' && depth === 0) {
                result.push(parseParam(current.trim()));
                current = '';
                continue;
            }
            current += ch;
        }
        if (current.trim()) result.push(parseParam(current.trim()));
        
        return result.filter(Boolean);
    }
    
    // Parse a single param: name:type = default
    function parseParam(s) {
        const m = s.match(/^(\w+)\s*:\s*(\w+)\s*(?:=\s*(.+))?$/);
        if (!m) return null;
        return {
            name: m[1],
            type: m[2].toLowerCase(),
            default: m[3] ? m[3].trim() : '',
            value: m[3] ? m[3].trim() : ''
        };
    }
    
    // Get the appropriate HTML input for a param type
    function inputType(kqlType) {
        switch (kqlType) {
            case 'int': case 'long': return 'number';
            case 'real': case 'double': case 'decimal': return 'number';
            case 'bool': case 'boolean': return 'checkbox';
            case 'datetime': return 'datetime-local';
            default: return 'text';
        }
    }
    
    function placeholderFor(kqlType) {
        switch (kqlType) {
            case 'timespan': return 'e.g. 1h, 30m, 7d';
            case 'datetime': return 'e.g. 2025-01-01';
            case 'string': return 'text value';
            case 'int': case 'long': return '0';
            case 'real': case 'double': return '0.0';
            default: return '';
        }
    }

    // Build or update the parameter bar
    function render(container) {
        if (!barEl) {
            barEl = document.createElement('div');
            barEl.id = 'param-bar';
            barEl.style.cssText = 'display:none; padding:6px 12px; background:#f0f7ff; border-bottom:1px solid #bfdbfe; font-size:13px; overflow-x:auto; white-space:nowrap;';
            container.parentNode.insertBefore(barEl, container);
        }
        
        if (params.length === 0) {
            barEl.style.display = 'none';
            return;
        }
        
        barEl.style.display = 'flex';
        barEl.style.alignItems = 'center';
        barEl.style.gap = '12px';
        barEl.style.flexWrap = 'wrap';
        
        let html = '<span style="font-weight:600;color:#1e40af;font-size:12px;margin-right:4px;">Parameters</span>';
        
        params.forEach((p, i) => {
            const itype = inputType(p.type);
            const escaped = (p.value || '').replace(/"/g, '&quot;');
            
            if (itype === 'checkbox') {
                const checked = (p.value === 'true' || p.value === '1') ? 'checked' : '';
                html += '<label style="display:inline-flex;align-items:center;gap:4px;font-size:12px;color:#374151;">'
                    + '<span style="font-weight:500;">' + p.name + '</span>'
                    + '<input type="checkbox" ' + checked + ' data-param-idx="' + i + '" onchange="QueryParams.updateValue(' + i + ', this.checked ? \'true\' : \'false\')">'
                    + '</label>';
            } else {
                const width = itype === 'datetime-local' ? '180px' : itype === 'number' ? '80px' : '120px';
                html += '<label style="display:inline-flex;align-items:center;gap:4px;font-size:12px;color:#374151;">'
                    + '<span style="font-weight:500;">' + p.name + '</span>'
                    + '<span style="color:#9ca3af;font-size:11px;">(' + p.type + ')</span>'
                    + '<input type="' + itype + '" value="' + escaped + '" placeholder="' + placeholderFor(p.type) + '" '
                    + 'data-param-idx="' + i + '" '
                    + 'style="width:' + width + ';padding:2px 6px;border:1px solid #d1d5db;border-radius:4px;font-size:12px;font-family:monospace;" '
                    + 'onchange="QueryParams.updateValue(' + i + ', this.value)" '
                    + 'oninput="QueryParams.updateValue(' + i + ', this.value)">'
                    + '</label>';
            }
        });
        
        barEl.innerHTML = html;
    }
    
    // Inject current param values into a query string, replacing defaults
    function inject(queryText) {
        if (params.length === 0) return queryText;
        
        return queryText.replace(
            /declare\s+query_parameters\s*\([^)]+\)/i,
            function(_match) {
                const parts = params.map(function(p) {
                    let val = p.value || p.default;
                    // Quote strings if not already quoted
                    if (p.type === 'string' && val && !val.startsWith("'") && !val.startsWith('"')) {
                        val = "'" + val.replace(/'/g, "\\'") + "'";
                    }
                    return val ? p.name + ':' + p.type + ' = ' + val : p.name + ':' + p.type;
                });
                return 'declare query_parameters(' + parts.join(', ') + ')';
            }
        );
    }

    return {
        // Called when editor content changes
        detect: function(text, container) {
            const newParams = parse(text);
            
            // Preserve existing user values if param names match
            const oldMap = {};
            params.forEach(function(p) { oldMap[p.name] = p.value; });
            
            newParams.forEach(function(p) {
                if (oldMap[p.name] !== undefined) {
                    p.value = oldMap[p.name];
                }
            });
            
            params = newParams;
            render(container);
        },
        
        // Called from inline onchange handlers
        updateValue: function(idx, val) {
            if (params[idx]) params[idx].value = val;
        },
        
        // Inject parameter values into query before execution
        inject: inject,
        
        // Check if parameters are active
        hasParams: function() { return params.length > 0; },
        
        // Get current params (for debugging)
        getParams: function() { return params; }
    };
})();

// Export for global access (inline event handlers)
window.QueryParams = QueryParams;
