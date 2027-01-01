package container

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/codifystudios/tidefly/internal/plane/infra/runtime"
)

func (h *Handler) Logs(w http.ResponseWriter, r *http.Request) {
	t := targetOf(r)
	tail := r.URL.Query().Get("tail")
	if tail == "" {
		tail = "100"
	}
	since := r.URL.Query().Get("since")
	timestamps, _ := strconv.ParseBool(r.URL.Query().Get("timestamps"))

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	ctx := r.Context()
	logs, err := t.rt.ContainerLogs(ctx, t.ID, runtime.LogOptions{
		Follow: true, Tail: tail, Since: since, Timestamps: timestamps,
	})
	if err != nil {
		sendError(w, flusher, err)
		return
	}
	defer func() {
		if err := logs.Close(); err != nil {
			h.log.Error("streams", "failed to close logs", err)
		}
	}()

	hdr := make([]byte, 8)
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		if _, err := io.ReadFull(logs, hdr); err != nil {
			if err == io.EOF || errors.Is(err, io.ErrUnexpectedEOF) {
				_, _ = fmt.Fprintf(w, "event: done\ndata: {}\n\n")
				flusher.Flush()
			}
			return
		}
		size := binary.BigEndian.Uint32(hdr[4:])
		if size == 0 {
			continue
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(logs, payload); err != nil {
			return
		}
		streamType := "stdout"
		if hdr[0] == 2 {
			streamType = "stderr"
		}
		data, _ := json.Marshal(map[string]string{"stream": streamType, "line": string(payload)})
		if _, err := fmt.Fprintf(w, "event: log\ndata: %s\n\n", data); err != nil {
			return
		}
		flusher.Flush()
	}
}

func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	t := targetOf(r)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	ctx := r.Context()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stats, err := t.rt.ContainerStats(ctx, t.ID)
			if err != nil {
				sendError(w, flusher, err)
				return
			}
			data, _ := json.Marshal(statsOf(stats))
			if _, err := fmt.Fprintf(w, "event: stats\ndata: %s\n\n", data); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// sendError ends a stream with what went wrong.
func sendError(w io.Writer, flusher http.Flusher, err error) {
	data, _ := json.Marshal(map[string]string{"error": err.Error()})
	_, _ = fmt.Fprintf(w, "event: error\ndata: %s\n\n", data)
	flusher.Flush()
}

// ── Stats parsing ─────────────────────────────────────────────────────────────

type statsEntry struct {
	CPUPercent   float64 `json:"cpu_percent"`
	MemUsageMB   float64 `json:"mem_usage_mb"`
	MemLimitMB   float64 `json:"mem_limit_mb"`
	MemPercent   float64 `json:"mem_percent"`
	NetworkRxMB  float64 `json:"network_rx_mb"`
	NetworkTxMB  float64 `json:"network_tx_mb"`
	BlockReadMB  float64 `json:"block_read_mb"`
	BlockWriteMB float64 `json:"block_write_mb"`
	PIDs         int     `json:"pids"`
}

func statsOf(s runtime.Stats) statsEntry {
	const mb = 1024 * 1024
	return statsEntry{
		CPUPercent:   s.CPUPercent,
		MemUsageMB:   float64(s.MemUsage) / mb,
		MemLimitMB:   float64(s.MemLimit) / mb,
		MemPercent:   s.MemPercent,
		NetworkRxMB:  float64(s.NetworkRx) / mb,
		NetworkTxMB:  float64(s.NetworkTx) / mb,
		BlockReadMB:  float64(s.BlockRead) / mb,
		BlockWriteMB: float64(s.BlockWrite) / mb,
		PIDs:         int(s.PIDs),
	}
}
