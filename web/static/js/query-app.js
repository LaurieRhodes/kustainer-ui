/**
 * query-app.js
 * 
 * Entry point for the query page application
 * Loads and initializes all modules
 */

import { QueryApp } from './query/QueryApp.js';

// Initialize when DOM is ready
if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', () => {
        debug.log('DOM loaded, initializing QueryApp');
        QueryApp.init();
    });
} else {
    debug.log('DOM already loaded, initializing QueryApp');
    QueryApp.init();
}

// Export for global access if needed
window.QueryApp = QueryApp;
