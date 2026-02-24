/* exported debug */
/**
 * Debug logger — controlled by localStorage.getItem('debug') === 'true'.
 * Usage:  import or load debug.js, then call debug.log(...) instead of console.log(...)
 * Enable: localStorage.setItem('debug', 'true')  in the browser console
 */
const debug = {
    get enabled() { try { return localStorage.getItem('debug') === 'true'; } catch { return false; } },
    log(...args)  { if (this.enabled) console.log('[debug]', ...args); },
    time(label)   { if (this.enabled) console.time(label); },
    timeEnd(label){ if (this.enabled) console.timeEnd(label); },
};
