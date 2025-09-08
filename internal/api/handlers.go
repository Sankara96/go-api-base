package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"nuage-go-api/internal/model"
	"nuage-go-api/internal/queue"
)

// /healthz
func Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 300*time.Millisecond)
	defer cancel()

	pgOK := DB.PingContext(ctx) == nil
	rdOK := RDB.Ping(ctx).Err() == nil

	code := http.StatusOK
	if !pgOK || !rdOK {
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{
		"status":  "Nuage Go API is ready",
		"postgres": pgOK,
		"redis":    rdOK,
	})
}

// /upload
func UploadHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reqID := r.URL.Query().Get("requestIdentifier")
		if reqID == "" {
			http.Error(w, "missing requestIdentifier", http.StatusBadRequest)
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "file: "+err.Error(), http.StatusBadRequest)
			return
		}
		defer file.Close()

		dst := filepath.Join(os.TempDir(), reqID+"_"+header.Filename)
		out, _ := os.Create(dst)
		defer out.Close()
		io.Copy(out, file)

		// enqueue durable job
		payload := map[string]interface{}{"zip_path": dst}
		if err := queue.Enqueue(r.Context(), db, "upload", reqID, payload); err != nil {
			http.Error(w, "enqueue: "+err.Error(), http.StatusTooManyRequests)
			return
		}

		writeJSON(w, http.StatusAccepted, model.RequestResponse{RequestIdentifier: reqID, Status: "FILE_RECEIVED"})
	}
}

// /rebalance
func RebalanceHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in model.RebalanceRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if in.RequestIdentifier == "" {
			in.RequestIdentifier = fmt.Sprintf("reb-%d", time.Now().UnixNano())
		}

		if err := queue.Enqueue(r.Context(), db, "rebalance", in.RequestIdentifier, in); err != nil {
			http.Error(w, "enqueue: "+err.Error(), http.StatusTooManyRequests)
			return
		}

		writeJSON(w, http.StatusAccepted, model.RebalanceResponse{
			RequestIdentifier: in.RequestIdentifier,
			Status:            "REBALANCE_ACCEPTED",
		})
	}
}

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
