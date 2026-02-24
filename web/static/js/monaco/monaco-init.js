import { getCurrentBlock } from '../components/query-block-parser.js';

let currentBlockDecoration = [];

export function initializeMonacoEditor(onReady) {
    // Configure Monaco loader path (it's already loaded in base.html)
    require.config({ paths: { vs: 'https://cdnjs.cloudflare.com/ajax/libs/monaco-editor/0.45.0/min/vs' } });
    
    require(['vs/editor/editor.main'], function () {
        window.monacoEditor = monaco.editor.create(document.getElementById('monaco-editor'), {
            value: '',
            language: 'sql',
            theme: 'vs',
            automaticLayout: true,
            minimap: { enabled: false },
            scrollBeyondLastLine: false,
            fontSize: 14
        });
        
        // Highlight current block on cursor position change
        window.monacoEditor.onDidChangeCursorPosition(() => {
            highlightCurrentBlock();
        });
        
        debug.log('Monaco Editor initialized');
        
        // Call the callback if provided
        if (onReady && typeof onReady === 'function') {
            onReady();
        }
    });
}

function highlightCurrentBlock() {
    if (!window.monacoEditor) return;
    
    const currentBlock = getCurrentBlock(window.monacoEditor);
    
    if (currentBlock) {
        // Remove previous decoration
        currentBlockDecoration = window.monacoEditor.deltaDecorations(currentBlockDecoration, [
            {
                range: new monaco.Range(currentBlock.startLine, 1, currentBlock.endLine, 1),
                options: {
                    isWholeLine: true,
                    className: 'current-query-block',
                    linesDecorationsClassName: 'current-query-block-margin'
                }
            }
        ]);
    } else {
        // Clear decoration
        currentBlockDecoration = window.monacoEditor.deltaDecorations(currentBlockDecoration, []);
    }
}

// Add CSS for the current block highlighting
const style = document.createElement('style');
style.textContent = `
    .current-query-block {
        background-color: rgba(135, 206, 250, 0.08) !important;
    }
    .current-query-block-margin {
        background-color: rgba(135, 206, 250, 0.15) !important;
    }
`;
document.head.appendChild(style);
