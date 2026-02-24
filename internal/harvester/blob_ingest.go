package harvester

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
)

// BlobIngestionStats tracks progress during blob import.
type BlobIngestionStats struct {
	BlobsTotal      int `json:"blobs_total"`
	BlobsProcessed  int `json:"blobs_processed"`
	RecordsIngested int `json:"records_ingested"`
}

// IngestBlobContainer downloads blobs from a container and ingests them
// into the Raw table. The update policy in Kustainer handles the transform
// from Raw → Final table automatically.
//
// The pipeline:
//  1. List blobs (with date filtering)
//  2. For each blob: download → read JSON lines → batch into records array
//  3. .set-or-append into the Raw table
//  4. Kustainer's update policy fires the expand function
func (e *Engine) IngestBlobContainer(
	ctx context.Context,
	blobClient *BlobClient,
	ingester *Ingester,
	dbName string,
	containerCfg BlobContainerConfig,
	schema *SchemaInfo,
	runID string,
	progressFn func(BlobIngestionStats),
) (int, error) {

	if schema.RawTable == "" {
		return 0, fmt.Errorf("schema has no raw table defined")
	}

	// Step 1: List blobs with date filtering
	log.Printf("[Blob] Listing blobs in %s (from=%s, to=%s)", containerCfg.Name, containerCfg.DateFrom, containerCfg.DateTo)

	var allBlobs []BlobItem
	var err error

	// If we have a date range, use date-prefixed listing for efficiency
	if containerCfg.DateFrom != "" {
		prefixes := BuildDatePrefixes(containerCfg.DateFrom, containerCfg.DateTo)
		for _, prefix := range prefixes {
			select {
			case <-ctx.Done():
				return 0, ctx.Err()
			default:
			}
			blobs, err := blobClient.ListBlobs(containerCfg.Name, prefix)
			if err != nil {
				log.Printf("[Blob] Warning: failed to list with prefix %s: %v", prefix, err)
				continue
			}
			allBlobs = append(allBlobs, blobs...)
		}
	} else {
		allBlobs, err = blobClient.ListBlobs(containerCfg.Name, "")
		if err != nil {
			return 0, fmt.Errorf("list blobs: %w", err)
		}
		// Post-filter by date
		allBlobs = FilterBlobsByDateRange(allBlobs, containerCfg.DateFrom, containerCfg.DateTo)
	}

	// Filter to only .json files
	var jsonBlobs []BlobItem
	for _, b := range allBlobs {
		if strings.HasSuffix(strings.ToLower(b.Name), ".json") {
			jsonBlobs = append(jsonBlobs, b)
		}
	}

	log.Printf("[Blob] Found %d JSON blobs to process", len(jsonBlobs))

	if len(jsonBlobs) == 0 {
		return 0, nil
	}

	stats := BlobIngestionStats{
		BlobsTotal: len(jsonBlobs),
	}

	// Step 2: Process each blob
	totalRecords := 0
	for _, blob := range jsonBlobs {
		select {
		case <-ctx.Done():
			return totalRecords, ctx.Err()
		default:
		}

		count, err := e.processBlob(ctx, blobClient, ingester, dbName, containerCfg.Name, blob, schema)
		if err != nil {
			log.Printf("[Blob] Error processing %s: %v", blob.Name, err)
			// Continue with next blob rather than failing the entire import
			continue
		}

		totalRecords += count
		stats.BlobsProcessed++
		stats.RecordsIngested = totalRecords

		if progressFn != nil {
			progressFn(stats)
		}
	}

	log.Printf("[Blob] Finished: %d records from %d blobs", totalRecords, stats.BlobsProcessed)
	return totalRecords, nil
}

// processBlob downloads a single blob and ingests its records into the Raw table.
// Azure diagnostic log blobs contain JSON lines (one event per line) or a single
// JSON object with a "records" array. We handle both formats.
func (e *Engine) processBlob(
	ctx context.Context,
	blobClient *BlobClient,
	ingester *Ingester,
	dbName string,
	container string,
	blob BlobItem,
	schema *SchemaInfo,
) (int, error) {

	reader, err := blobClient.DownloadBlob(container, blob.Name)
	if err != nil {
		return 0, fmt.Errorf("download %s: %w", blob.Name, err)
	}
	defer reader.Close()

	// Read all events from the blob. Azure diagnostic logs can be either:
	// a) JSON lines: one JSON object per line (each is an individual event)
	// b) JSON array wrapper: {"records": [...]} wrapping an array of events
	//
	// We collect individual events and batch them into the "records" array
	// format that the Raw table expects for the update policy to expand.

	var events []json.RawMessage
	scanner := bufio.NewScanner(reader)

	// Increase scanner buffer for large lines (some events can be >64KB)
	const maxLineSize = 4 * 1024 * 1024 // 4MB
	scanner.Buffer(make([]byte, 0, maxLineSize), maxLineSize)

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		default:
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		// Try to detect if this is a {"records":[...]} wrapper
		if strings.HasPrefix(line, "{") {
			var wrapper struct {
				Records json.RawMessage `json:"records"`
			}
			if err := json.Unmarshal([]byte(line), &wrapper); err == nil && wrapper.Records != nil {
				// This is a records wrapper — extract the array
				var records []json.RawMessage
				if err := json.Unmarshal(wrapper.Records, &records); err == nil {
					events = append(events, records...)
					continue
				}
			}
			// Not a wrapper — treat as individual event
			events = append(events, json.RawMessage(line))
		}
	}

	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("read blob %s: %w", blob.Name, err)
	}

	if len(events) == 0 {
		return 0, nil
	}

	// Step 3: Batch events and ingest via .set-or-append
	// The Raw table has a single "records" column of type dynamic.
	// We wrap each batch in a records array and use .set-or-append with
	// a print statement that constructs the dynamic value.
	const batchSize = 500
	ingested := 0

	for i := 0; i < len(events); i += batchSize {
		select {
		case <-ctx.Done():
			return ingested, ctx.Err()
		default:
		}

		end := i + batchSize
		if end > len(events) {
			end = len(events)
		}
		batch := events[i:end]

		// Build the records JSON array
		recordsJSON, err := json.Marshal(batch)
		if err != nil {
			log.Printf("[Blob] Error marshaling batch: %v", err)
			continue
		}

		// Use .set-or-append to push into Raw table
		// The print expression constructs a single row with records as dynamic array
		cmd := fmt.Sprintf(".set-or-append %s <| print records = dynamic(%s)",
			schema.RawTable, string(recordsJSON))

		if _, err := ingester.ExecuteCommand(dbName, cmd); err != nil {
			log.Printf("[Blob] Error ingesting batch of %d records: %v", len(batch), err)
			continue
		}

		ingested += len(batch)
	}

	log.Printf("[Blob] Processed %s: %d events", blob.Name, ingested)
	return ingested, nil
}
