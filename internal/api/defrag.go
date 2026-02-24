package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"kustainer-ui/internal/importer"
)

// buildKeepSet returns the set of GUID directory names that must NOT be deleted.
// It keeps all active extent IDs plus any directory containing .stripe files,
// which indicates it serves as a column-data container for other extents.
// This approach is robust against LZ4 compression fragmenting GUID paths
// in shard manifests, which made regex-based container detection unreliable.
func buildKeepSet(dataDir string, activeExtents map[string]bool) map[string]bool {
	keep := make(map[string]bool, len(activeExtents)*2)

	// All active extents are kept
	for id := range activeExtents {
		keep[id] = true
	}

	// Any directory with .stripe files is a container — keep it regardless
	// of whether it appears in the active extent catalog
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return keep
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if keep[name] {
			continue // already kept as active extent
		}
		// Check for .stripe files — indicates this is a container directory
		dirPath := filepath.Join(dataDir, name)
		dirEntries, err := os.ReadDir(dirPath)
		if err != nil {
			continue
		}
		for _, de := range dirEntries {
			if strings.HasSuffix(de.Name(), ".stripe") {
				keep[name] = true
				break
			}
		}
	}

	return keep
}

// DefragStatus is sent as SSE events during compaction.
type DefragStatus struct {
	Phase      string  `json:"phase"`                 // "scan", "compact", "cleanup", "done", "error"
	Table      string  `json:"table"`                 // Table being processed
	Before     int     `json:"before"`                // Extent count before
	After      int     `json:"after"`                 // Extent count after
	Rows       int     `json:"rows"`                  // Row count
	Elapsed    string  `json:"elapsed"`               // Duration for this table
	Index      int     `json:"index"`                 // Current table index (1-based)
	Total      int     `json:"total"`                 // Total tables to compact
	Message    string  `json:"message"`               // Human-readable status
	SizeBefore float64 `json:"size_before,omitempty"` // Compressed MB before compaction
	SizeAfter  float64 `json:"size_after,omitempty"`  // Compressed MB after compaction
}

// kustainerDataDir returns the path to kustainer's persistent storage
// as visible from kustainer-ui's filesystem. In docker-compose both
// containers share the same host volume:
//
//	kustainer:    ${KUSTAINER_DATA}/data -> /kusto/tmp/Kusto.Personal
//	kustainer-ui: ${KUSTAINER_DATA}     -> /data/state  (Config.DataDir)
//
// So the extent data is at {DataDir}/data/{database}/data/{extent-guid}/.
// Override with KUSTAINER_DATA_DIR env var for non-standard layouts.
func (h *Handler) kustainerDataDir() string {
	if v := os.Getenv("KUSTAINER_DATA_DIR"); v != "" {
		return v
	}
	return filepath.Join(h.Config.DataDir, "data")
}

// extentDataDir returns the path to a database's extent storage directory.
func (h *Handler) extentDataDir(database string) string {
	return filepath.Join(h.kustainerDataDir(), database, "data")
}

// retryManagement executes a management command with exponential backoff.
// Returns the result on success or the last error after all attempts.
func (h *Handler) retryManagement(database, cmd string, maxRetries int, send func(DefragStatus), table string) error {
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt*attempt) * time.Second // 1s, 4s, 9s
			send(DefragStatus{
				Phase:   "compact",
				Table:   table,
				Message: fmt.Sprintf("Retrying %s (attempt %d/%d, waiting %s)...", table, attempt+1, maxRetries+1, backoff),
			})
			time.Sleep(backoff)
		}
		_, err := h.Kusto.ExecuteManagement(database, cmd)
		if err == nil {
			return nil
		}
		lastErr = err
		// Only retry on 520 internal service errors
		if !strings.Contains(err.Error(), "520") && !strings.Contains(err.Error(), "Internal service error") {
			return err
		}
		log.Printf("Defrag: Attempt %d/%d failed for %s: %v", attempt+1, maxRetries+1, table, err)
	}
	return lastErr
}

// DefragDatabase compacts fragmented tables and cleans orphaned extents.
//
// Per-table compaction uses an atomic swap pattern:
//  1. .set TempCompact_X <| X          — copy all rows into a single new extent
//  2. .rename tables X=TempCompact_X, TempCompact_X=X  — atomic swap
//  3. .drop extents <| old table       — tell engine to forget old extents
//  4. .drop table TempCompact_X        — remove temp table
//
// After all tables are compacted, orphaned extent directories are removed
// from the shared persistent volume.
func (h *Handler) DefragDatabase(c *fiber.Ctx) error {
	database := c.Params("name")
	if database == "" {
		return c.Status(400).JSON(fiber.Map{"error": "database name required"})
	}
	minExtents := c.QueryInt("min_extents", 2)

	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")

	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		send := func(status DefragStatus) {
			data, _ := json.Marshal(status)
			fmt.Fprintf(w, "data: %s\n\n", data)
			w.Flush()
		}

		log.Printf("Defrag: Starting compaction for database %s (min_extents=%d)", database, minExtents)

		// Phase 1: Scan for fragmented tables
		send(DefragStatus{Phase: "scan", Message: "Scanning for fragmented tables..."})

		scanQuery := fmt.Sprintf(
			`.show database %s extents | summarize Extents=count(), Rows=sum(RowCount), CompSize=sum(CompressedSize) by TableName | where Extents > %d | order by Extents desc`,
			database, minExtents)

		scanResult, err := h.Kusto.ExecuteQuery(database, scanQuery)
		if err != nil {
			send(DefragStatus{Phase: "error", Message: fmt.Sprintf("Scan failed: %s", err)})
			return
		}

		if len(scanResult.Tables) == 0 || len(scanResult.Tables[0].Rows) == 0 {
			// No fragmented tables — skip to cleanup
			h.defragCleanup(database, send)
			return
		}

		// Build table list, skipping materialized views
		type tableInfo struct {
			Name    string
			Extents int
			Rows    int
			CompMB  float64
		}
		var tables []tableInfo
		for _, row := range scanResult.Tables[0].Rows {
			name := fmt.Sprintf("%v", row[0])
			if strings.HasPrefix(name, "_MV_") {
				continue
			}
			extents := toInt(row[1])
			rows := toInt(row[2])
			compMB := toFloat(row[3]) / 1024 / 1024
			tables = append(tables, tableInfo{Name: name, Extents: extents, Rows: rows, CompMB: compMB})
		}

		if len(tables) == 0 {
			h.defragCleanup(database, send)
			return
		}

		send(DefragStatus{
			Phase:   "scan",
			Total:   len(tables),
			Message: fmt.Sprintf("Found %d fragmented table(s) to compact", len(tables)),
		})

		// Phase 2: Compact each table using atomic swap
		compacted := 0
		errors := 0
		var totalSizeBefore, totalSizeAfter float64
		for i, t := range tables {
			// Brief pause between tables to reduce engine pressure
			if i > 0 {
				time.Sleep(2 * time.Second)
			}
			send(DefragStatus{
				Phase:      "compact",
				Table:      t.Name,
				Before:     t.Extents,
				Rows:       t.Rows,
				SizeBefore: t.CompMB,
				Index:      i + 1,
				Total:      len(tables),
				Message: fmt.Sprintf("Compacting %s (%d extents, %s rows, %.2f MB)...",
					t.Name, t.Extents, formatNumber(t.Rows), t.CompMB),
			})

			start := time.Now()
			tempName := "TempCompact_" + t.Name

			// Ensure no leftover temp table from a previous failed attempt
			h.Kusto.ExecuteManagement(database, fmt.Sprintf(".drop table %s ifexists", tempName))

			// Strategy: query data out, then ingest into a fresh temp table.
			// Kustainer's .set <| Table fails for tables with 3+ extents,
			// but ExecuteQuery (read) and .ingest inline (write) both work
			// independently regardless of extent count.

			// Step 1: Query all data from the source table
			queryResult, queryErr := h.Kusto.ExecuteQuery(database, t.Name)
			if queryErr != nil {
				errors++
				log.Printf("Defrag: ERROR querying %s: %v", t.Name, queryErr)
				send(DefragStatus{
					Phase:   "error",
					Table:   t.Name,
					Before:  t.Extents,
					Rows:    t.Rows,
					Elapsed: time.Since(start).Truncate(time.Millisecond).String(),
					Index:   i + 1,
					Total:   len(tables),
					Message: fmt.Sprintf("Error reading %s: %s", t.Name, queryErr),
				})
				continue
			}

			// Repair: detect and drop broken extents that cause query errors.
			// Kustainer returns exception objects with shard_id when an extent's
			// external container directory is missing (from prior cleanup bugs).
			shardPattern := regexp.MustCompile(`shard_id":"([0-9a-f-]{36})`)
			var brokenIDs []string
			for _, rt := range queryResult.Tables {
				for _, ex := range rt.Exceptions {
					if m := shardPattern.FindStringSubmatch(ex); m != nil {
						brokenIDs = append(brokenIDs, m[1])
					}
				}
			}
			if len(brokenIDs) > 0 {
				for _, bid := range brokenIDs {
					log.Printf("Defrag: Dropping broken extent %s from %s", bid, t.Name)
					h.Kusto.ExecuteManagement(database, fmt.Sprintf(".drop extent %s", bid))
				}
				send(DefragStatus{
					Phase: "compact",
					Table: t.Name,
					Index: i + 1,
					Total: len(tables),
					Message: fmt.Sprintf("Repaired %s: dropped %d broken extent(s), re-querying...",
						t.Name, len(brokenIDs)),
				})
				time.Sleep(1 * time.Second)
				// Re-query after dropping broken extents
				queryResult, queryErr = h.Kusto.ExecuteQuery(database, t.Name)
				if queryErr != nil {
					errors++
					send(DefragStatus{
						Phase:   "error",
						Table:   t.Name,
						Elapsed: time.Since(start).Truncate(time.Millisecond).String(),
						Index:   i + 1,
						Total:   len(tables),
						Message: fmt.Sprintf("Error re-reading %s after repair: %s", t.Name, queryErr),
					})
					continue
				}
			}

			// Find the primary data table in the result
			var dataColumns []struct{ Name, Type string }
			var dataRows [][]interface{}
			for _, rt := range queryResult.Tables {
				if rt.TableName == "PrimaryResult" || rt.TableName == "" || !strings.HasPrefix(rt.TableName, "@") {
					for _, col := range rt.Columns {
						dataColumns = append(dataColumns, struct{ Name, Type string }{
							col.Name, mapADXType(col.DataType, col.Type),
						})
					}
					dataRows = rt.Rows
					break
				}
			}

			if len(dataRows) == 0 {
				errors++
				send(DefragStatus{
					Phase:   "error",
					Table:   t.Name,
					Before:  t.Extents,
					Elapsed: time.Since(start).Truncate(time.Millisecond).String(),
					Index:   i + 1,
					Total:   len(tables),
					Message: fmt.Sprintf("Skipping %s: no data after query (table may be empty)", t.Name),
				})
				continue
			}

			// Step 2: Create temp table with matching schema
			schemaParts := make([]string, len(dataColumns))
			for j, col := range dataColumns {
				schemaParts[j] = fmt.Sprintf("%s: %s", escapeKQLName(col.Name), col.Type)
			}
			createCmd := fmt.Sprintf(".create-merge table %s (%s)",
				escapeKQLName(tempName), strings.Join(schemaParts, ", "))
			if _, createErr := h.Kusto.ExecuteManagement(database, createCmd); createErr != nil {
				errors++
				log.Printf("Defrag: ERROR creating temp table for %s: %v", t.Name, createErr)
				send(DefragStatus{
					Phase:   "error",
					Table:   t.Name,
					Before:  t.Extents,
					Rows:    t.Rows,
					Elapsed: time.Since(start).Truncate(time.Millisecond).String(),
					Index:   i + 1,
					Total:   len(tables),
					Message: fmt.Sprintf("Error creating temp table for %s: %s", t.Name, createErr),
				})
				continue
			}

			// Step 3: Batch-ingest data into temp table
			const ingestBatchSize = 500
			ingestFailed := false
			for batchStart := 0; batchStart < len(dataRows); batchStart += ingestBatchSize {
				batchEnd := batchStart + ingestBatchSize
				if batchEnd > len(dataRows) {
					batchEnd = len(dataRows)
				}
				batch := dataRows[batchStart:batchEnd]

				csvLines := make([]string, len(batch))
				for j, row := range batch {
					csvLines[j] = rowToCSV(row)
				}
				csvData := strings.Join(csvLines, "\n")

				ingestCmd := importer.BuildIngestCommand(tempName, csvData)
				if _, ingestErr := h.Kusto.ExecuteManagement(database, ingestCmd); ingestErr != nil {
					errors++
					ingestFailed = true
					log.Printf("Defrag: ERROR ingesting batch %d-%d for %s: %v",
						batchStart, batchEnd, t.Name, ingestErr)
					h.Kusto.ExecuteManagement(database, fmt.Sprintf(".drop table %s ifexists", tempName))
					send(DefragStatus{
						Phase:   "error",
						Table:   t.Name,
						Before:  t.Extents,
						Rows:    t.Rows,
						Elapsed: time.Since(start).Truncate(time.Millisecond).String(),
						Index:   i + 1,
						Total:   len(tables),
						Message: fmt.Sprintf("Error ingesting %s at row %d: %s", t.Name, batchStart, ingestErr),
					})
					break
				}
			}
			if ingestFailed {
				continue
			}

			// Step 4: Atomic swap — original becomes temp, temp becomes original
			cmd := fmt.Sprintf(".rename tables %s = %s, %s = %s",
				t.Name, tempName, tempName, t.Name)
			err := h.retryManagement(database, cmd, 3, send, t.Name)
			if err != nil {
				errors++
				log.Printf("Defrag: ERROR renaming %s: %v", t.Name, err)
				h.Kusto.ExecuteManagement(database, fmt.Sprintf(".drop table %s ifexists", tempName))
				send(DefragStatus{
					Phase:   "error",
					Table:   t.Name,
					Before:  t.Extents,
					Rows:    t.Rows,
					Elapsed: time.Since(start).Truncate(time.Millisecond).String(),
					Index:   i + 1,
					Total:   len(tables),
					Message: fmt.Sprintf("Error swapping %s: %s", t.Name, err),
				})
				continue
			}

			// Step 5: Drop old extents from the temp table (old data)
			dropCmd := fmt.Sprintf(
				".drop extents <| .show table %s extents | project ExtentId, TableName",
				tempName)
			h.Kusto.ExecuteManagement(database, dropCmd)

			// Step 6: Drop the temp table shell
			h.Kusto.ExecuteManagement(database, fmt.Sprintf(".drop table %s ifexists", tempName))

			elapsed := time.Since(start)

			// Verify extent count and compressed size after compaction
			afterExtents := 1
			var afterCompMB float64
			verifyQuery := fmt.Sprintf(
				".show table %s extents | summarize Ext=count(), CompMB=sum(CompressedSize)/1024/1024",
				t.Name)
			vResult, vErr := h.Kusto.ExecuteQuery(database, verifyQuery)
			if vErr == nil && len(vResult.Tables) > 0 && len(vResult.Tables[0].Rows) > 0 {
				afterExtents = toInt(vResult.Tables[0].Rows[0][0])
				afterCompMB = toFloat(vResult.Tables[0].Rows[0][1])
			}

			totalSizeBefore += t.CompMB
			totalSizeAfter += afterCompMB

			compacted++
			sizeDelta := afterCompMB - t.CompMB
			sizeNote := ""
			if t.CompMB > 0 {
				pct := (sizeDelta / t.CompMB) * 100
				if sizeDelta < 0 {
					sizeNote = fmt.Sprintf(", %.2f → %.2f MB (%.1f%%)", t.CompMB, afterCompMB, pct)
				} else {
					sizeNote = fmt.Sprintf(", %.2f → %.2f MB", t.CompMB, afterCompMB)
				}
			}

			log.Printf("Defrag: Compacted %s: %d → %d extents%s (%s)",
				t.Name, t.Extents, afterExtents, sizeNote, elapsed.Truncate(time.Millisecond))
			send(DefragStatus{
				Phase:      "compact",
				Table:      t.Name,
				Before:     t.Extents,
				After:      afterExtents,
				Rows:       t.Rows,
				Elapsed:    elapsed.Truncate(time.Millisecond).String(),
				SizeBefore: t.CompMB,
				SizeAfter:  afterCompMB,
				Index:      i + 1,
				Total:      len(tables),
				Message: fmt.Sprintf("Compacted %s: %d → %d extents%s (%s)",
					t.Name, t.Extents, afterExtents, sizeNote, elapsed.Truncate(time.Millisecond)),
			})
		}

		// Summary with size totals
		summaryMsg := fmt.Sprintf("Table compaction complete: %d compacted, %d error(s)", compacted, errors)
		if totalSizeBefore > 0 && compacted > 0 {
			delta := totalSizeAfter - totalSizeBefore
			pct := (delta / totalSizeBefore) * 100
			if delta < 0 {
				summaryMsg += fmt.Sprintf(" — %.2f → %.2f MB (%.1f%% reduction)", totalSizeBefore, totalSizeAfter, -pct)
			} else {
				summaryMsg += fmt.Sprintf(" — %.2f → %.2f MB", totalSizeBefore, totalSizeAfter)
			}
		}
		send(DefragStatus{
			Phase:      "compact",
			Total:      len(tables),
			SizeBefore: totalSizeBefore,
			SizeAfter:  totalSizeAfter,
			Message:    summaryMsg,
		})

		// Phase 3: Filesystem cleanup
		h.defragCleanup(database, send)
	})

	return nil
}

// defragCleanup removes orphaned extent directories from the persistent volume.
// It queries the engine for active extent IDs, scans the data directory, and
// deletes any directory whose name is a GUID not in the active set.
func (h *Handler) defragCleanup(database string, send func(DefragStatus)) {
	dataDir := h.extentDataDir(database)

	// Check if we have access to the data directory
	info, err := os.Stat(dataDir)
	if err != nil || !info.IsDir() {
		send(DefragStatus{
			Phase:   "cleanup",
			Message: "No extent data directory — disk cleanup not needed",
		})
		send(DefragStatus{Phase: "done", Message: "Compaction complete."})
		return
	}

	send(DefragStatus{Phase: "cleanup", Message: "Scanning for orphaned extent files..."})

	// Get all active extent IDs from the engine
	extentQuery := fmt.Sprintf(".show database %s extents | project ExtentId", database)
	extentResult, err := h.Kusto.ExecuteQuery(database, extentQuery)
	if err != nil {
		send(DefragStatus{
			Phase:   "error",
			Message: fmt.Sprintf("Failed to query active extents: %s", err),
		})
		send(DefragStatus{Phase: "done", Message: "Compaction complete (cleanup failed)."})
		return
	}

	activeExtents := make(map[string]bool)
	if len(extentResult.Tables) > 0 {
		for _, row := range extentResult.Tables[0].Rows {
			id := fmt.Sprintf("%v", row[0])
			activeExtents[id] = true
		}
	}

	// Build the "keep" set: active extents + container directories they reference.
	keepDirs := buildKeepSet(dataDir, activeExtents)

	log.Printf("Defrag: %d active extents, %d dirs to keep (incl. %d containers)",
		len(activeExtents), len(keepDirs), len(keepDirs)-len(activeExtents))

	// Scan the data directory for extent directories
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		send(DefragStatus{
			Phase:   "error",
			Message: fmt.Sprintf("Failed to read data directory: %s", err),
		})
		send(DefragStatus{Phase: "done", Message: "Compaction complete (cleanup failed)."})
		return
	}

	// Identify orphans — directories with GUID-like names not in keep set
	var orphans []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		// Simple GUID format check: 36 chars with hyphens at positions 8,13,18,23
		if len(name) == 36 && name[8] == '-' && name[13] == '-' && name[18] == '-' && name[23] == '-' {
			if !keepDirs[name] {
				orphans = append(orphans, name)
			}
		}
	}

	if len(orphans) == 0 {
		send(DefragStatus{
			Phase: "cleanup",
			Message: fmt.Sprintf("No orphaned extents found (%d active, %d on disk incl. %d containers)",
				len(activeExtents), len(entries), len(keepDirs)-len(activeExtents)),
		})
		send(DefragStatus{Phase: "done", Message: "Compaction complete — database is fully optimized."})
		return
	}

	send(DefragStatus{
		Phase: "cleanup",
		Message: fmt.Sprintf("Found %d orphaned extent directories to remove (%d active)",
			len(orphans), len(activeExtents)),
	})

	// Remove orphaned directories
	removed := 0
	removeErrors := 0
	var freedBytes int64
	batchStart := time.Now()

	for _, orphanID := range orphans {
		orphanPath := filepath.Join(dataDir, orphanID)

		// Measure size before removal
		var dirSize int64
		filepath.Walk(orphanPath, func(_ string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				dirSize += info.Size()
			}
			return nil
		})

		if err := os.RemoveAll(orphanPath); err != nil {
			removeErrors++
			log.Printf("Defrag: Failed to remove orphan %s: %v", orphanID, err)
		} else {
			removed++
			freedBytes += dirSize
		}

		// Progress update every 1000 removals
		if (removed+removeErrors)%1000 == 0 {
			send(DefragStatus{
				Phase: "cleanup",
				Message: fmt.Sprintf("Cleaning up... %d / %d orphans removed (%.1f MB freed)",
					removed, len(orphans), float64(freedBytes)/1024/1024),
			})
		}
	}

	elapsed := time.Since(batchStart)
	freedMB := float64(freedBytes) / 1024 / 1024

	log.Printf("Defrag: Cleanup complete — removed %d orphans, freed %.1f MB (%s)",
		removed, freedMB, elapsed.Truncate(time.Millisecond))

	send(DefragStatus{
		Phase: "cleanup",
		Message: fmt.Sprintf("Removed %d orphaned extent directories, freed %.1f MB (%s)",
			removed, freedMB, elapsed.Truncate(time.Millisecond)),
	})

	if removeErrors > 0 {
		send(DefragStatus{
			Phase:   "error",
			Message: fmt.Sprintf("%d orphan directories could not be removed", removeErrors),
		})
	}

	send(DefragStatus{
		Phase:   "done",
		Message: fmt.Sprintf("Compaction complete — freed %.1f MB disk space.", freedMB),
	})
}

// DefragStats returns current extent fragmentation stats for a database.
func (h *Handler) DefragStats(c *fiber.Ctx) error {
	database := c.Params("name")
	if database == "" {
		return c.Status(400).JSON(fiber.Map{"error": "database name required"})
	}

	query := fmt.Sprintf(`.show database %s extents | summarize Extents=count(), Rows=sum(RowCount), CompMB=round(sum(CompressedSize)/1024/1024, 1) by TableName`, database)

	result, err := h.Kusto.ExecuteQuery(database, query)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	totalExtents := 0
	totalRows := 0
	totalTables := 0
	fragmentedTables := 0
	allExtents := 0 // includes _MV_ — used for orphan calculation
	var compMB float64

	if len(result.Tables) > 0 {
		for _, row := range result.Tables[0].Rows {
			name := fmt.Sprintf("%v", row[0])
			extents := toInt(row[1])
			rows := toInt(row[2])
			mb := toFloat(row[3])
			allExtents += extents
			if strings.HasPrefix(name, "_MV_") {
				continue
			}
			totalExtents += extents
			totalRows += rows
			compMB += mb
			totalTables++
			if extents > 1 {
				fragmentedTables++
			}
		}
	}

	// Check disk usage if data dir is accessible
	var diskMB float64
	var orphanedDirs int
	dataDir := h.extentDataDir(database)
	if entries, err := os.ReadDir(dataDir); err == nil {
		// Get active extent IDs for container reference scanning
		extentIDQuery := fmt.Sprintf(".show database %s extents | project ExtentId", database)
		activeMap := make(map[string]bool)
		if extentIDResult, err := h.Kusto.ExecuteQuery(database, extentIDQuery); err == nil && len(extentIDResult.Tables) > 0 {
			for _, row := range extentIDResult.Tables[0].Rows {
				activeMap[fmt.Sprintf("%v", row[0])] = true
			}
		}
		keepDirs := buildKeepSet(dataDir, activeMap)

		guidCount := 0
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()
			if len(name) == 36 && name[8] == '-' {
				guidCount++
			}
		}
		orphanedDirs = guidCount - len(keepDirs)
		if orphanedDirs < 0 {
			orphanedDirs = 0
		}

		// Get total directory size
		filepath.Walk(dataDir, func(_ string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				diskMB += float64(info.Size())
			}
			return nil
		})
		diskMB = diskMB / 1024 / 1024
	}

	return c.JSON(fiber.Map{
		"database":          database,
		"total_extents":     totalExtents,
		"total_rows":        totalRows,
		"compressed_mb":     compMB,
		"total_tables":      totalTables,
		"fragmented_tables": fragmentedTables,
		"needs_compaction":  fragmentedTables > 0 || orphanedDirs > 0,
		"orphaned_dirs":     orphanedDirs,
		"disk_mb":           diskMB,
	})
}

// formatNumber adds thousands separators to an integer.
func formatNumber(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var result []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}

// toInt converts interface{} to int (handles JSON number types).
func toInt(v interface{}) int {
	switch val := v.(type) {
	case float64:
		return int(val)
	case int:
		return val
	case int64:
		return int(val)
	case json.Number:
		i, _ := val.Int64()
		return int(i)
	default:
		return 0
	}
}

// toFloat converts interface{} to float64.
func toFloat(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	case json.Number:
		f, _ := val.Float64()
		return f
	default:
		return 0
	}
}

// DatabaseOverview returns summary stats for all databases in a single call.
// Used by the databases page for progressive hydration.
func (h *Handler) DatabaseOverview(c *fiber.Ctx) error {
	// Phase 1: Get database details (single query, fast)
	detailsResult, err := h.Kusto.ExecuteQuery("", ".show databases details")
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	type dbOverview struct {
		Name           string  `json:"name"`
		Tables         int     `json:"tables"`
		ExternalTables int     `json:"external_tables"`
		MVs            int     `json:"materialized_views"`
		TotalSizeMB    float64 `json:"total_size_mb"`
		Persistent     bool    `json:"persistent"`
		AccessMode     string  `json:"access_mode"`
		// Extent stats — populated per-database
		Rows           int     `json:"rows"`
		Extents        int     `json:"extents"`
		FragmentedTbls int     `json:"fragmented_tables"`
		CompressedMB   float64 `json:"compressed_mb"`
		OriginalMB     float64 `json:"original_mb"`
		OldestExtent   string  `json:"oldest_extent"`
		NewestExtent   string  `json:"newest_extent"`
		OrphanedDirs   int     `json:"orphaned_dirs"`
		DiskMB         float64 `json:"disk_mb"`
		Health         string  `json:"health"` // "good", "warn", "critical"
	}

	var databases []dbOverview

	if len(detailsResult.Tables) > 0 {
		for _, row := range detailsResult.Tables[0].Rows {
			name := fmt.Sprintf("%v", row[0])
			db := dbOverview{
				Name:           name,
				Persistent:     fmt.Sprintf("%v", row[1]) != "",
				AccessMode:     fmt.Sprintf("%v", row[4]),
				Tables:         toInt(row[17]),
				ExternalTables: toInt(row[18]),
				MVs:            toInt(row[19]),
				TotalSizeMB:    toFloat(row[14]) / 1024 / 1024,
			}
			databases = append(databases, db)
		}
	}

	// Phase 2: Per-database extent stats
	for i, db := range databases {
		extQuery := fmt.Sprintf(
			`.show database %s extents | summarize `+
				`Extents=count(), Rows=sum(RowCount), `+
				`CompMB=round(sum(CompressedSize)/1024/1024, 1), `+
				`OrigMB=round(sum(OriginalSize)/1024/1024, 1), `+
				`Oldest=min(MinCreatedOn), Newest=max(MaxCreatedOn), `+
				`Fragmented=countif(RowCount < 1000) by TableName`,
			db.Name)

		extResult, err := h.Kusto.ExecuteQuery(db.Name, extQuery)
		if err != nil {
			continue
		}

		if len(extResult.Tables) > 0 {
			for _, row := range extResult.Tables[0].Rows {
				name := fmt.Sprintf("%v", row[0])
				if strings.HasPrefix(name, "_MV_") {
					databases[i].Extents += toInt(row[1])
					continue
				}
				databases[i].Extents += toInt(row[1])
				databases[i].Rows += toInt(row[2])
				databases[i].CompressedMB += toFloat(row[3])
				databases[i].OriginalMB += toFloat(row[4])
			}
			// Oldest/newest from first/last row
			if len(extResult.Tables[0].Rows) > 0 {
				databases[i].OldestExtent = fmt.Sprintf("%v", extResult.Tables[0].Rows[0][5])
				databases[i].NewestExtent = fmt.Sprintf("%v", extResult.Tables[0].Rows[0][6])
			}
		}

		// Fragmented tables (tables with >1 extent)
		fragQuery := fmt.Sprintf(
			`.show database %s extents | summarize Ext=count() by TableName | where Ext > 1 | count`,
			db.Name)
		fragResult, err := h.Kusto.ExecuteQuery(db.Name, fragQuery)
		if err == nil && len(fragResult.Tables) > 0 && len(fragResult.Tables[0].Rows) > 0 {
			databases[i].FragmentedTbls = toInt(fragResult.Tables[0].Rows[0][0])
		}

		// Filesystem orphan check (container-aware)
		dataDir := h.extentDataDir(db.Name)
		if entries, err := os.ReadDir(dataDir); err == nil {
			// Get active extent IDs for container reference scanning
			extIDQuery := fmt.Sprintf(".show database %s extents | project ExtentId", db.Name)
			activeMap := make(map[string]bool)
			if extIDResult, err := h.Kusto.ExecuteQuery(db.Name, extIDQuery); err == nil && len(extIDResult.Tables) > 0 {
				for _, row := range extIDResult.Tables[0].Rows {
					activeMap[fmt.Sprintf("%v", row[0])] = true
				}
			}
			keepDirs := buildKeepSet(dataDir, activeMap)

			guidCount := 0
			for _, entry := range entries {
				if entry.IsDir() {
					n := entry.Name()
					if len(n) == 36 && n[8] == '-' {
						guidCount++
					}
				}
			}
			databases[i].OrphanedDirs = guidCount - len(keepDirs)
			if databases[i].OrphanedDirs < 0 {
				databases[i].OrphanedDirs = 0
			}
		}

		// Disk size (quick stat, not full walk)
		if info, err := dirSize(dataDir); err == nil {
			databases[i].DiskMB = float64(info) / 1024 / 1024
		}

		// Health assessment
		// A few fragmented tables and orphan dirs are normal during operation.
		// Only flag when there's meaningful benefit to running compaction.
		switch {
		case databases[i].OrphanedDirs > 1000 || databases[i].FragmentedTbls > 20:
			databases[i].Health = "critical"
		case databases[i].OrphanedDirs > 100 || databases[i].FragmentedTbls > 5:
			databases[i].Health = "warn"
		default:
			databases[i].Health = "good"
		}
	}

	return c.JSON(databases)
}

// dirSize returns the total size of all files in a directory tree.
func dirSize(path string) (int64, error) {
	var total int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total, err
}
