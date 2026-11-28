package web

import (
	"context"
	"embed"
	"encoding/json"
	"net/http"
	"strconv"
)

//go:embed templates/*
var templates embed.FS

type Result struct {
	ID           int64    `json:"id"`
	Timestamp    string   `json:"timestamp"`
	DownloadMbps *float64 `json:"download_mbps"`
	UploadMbps   *float64 `json:"upload_mbps"`
	LatencyMs    *float64 `json:"latency_ms"`
	Error        *string  `json:"error"`
}

type Stats struct {
	TotalTests       int     `json:"total_tests"`
	SuccessfulTests  int     `json:"successful_tests"`
	AvgDownloadMbps  float64 `json:"avg_download_mbps"`
	MinDownloadMbps  float64 `json:"min_download_mbps"`
	MaxDownloadMbps  float64 `json:"max_download_mbps"`
	AvgUploadMbps    float64 `json:"avg_upload_mbps"`
	AvgLatencyMs     float64 `json:"avg_latency_ms"`
}

type Store interface {
	GetResults(limit, offset int) ([]Result, error)
	GetStats() (*Stats, error)
}

type TriggerFunc func()

type Server struct {
	store   Store
	trigger TriggerFunc
	port    int
	handler http.Handler
	http    *http.Server
}

func NewServer(store Store, trigger TriggerFunc, port int) *Server {
	s := &Server{
		store:   store,
		trigger: trigger,
		port:    port,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/api/results", s.handleResults)
	mux.HandleFunc("/api/stats", s.handleStats)
	mux.HandleFunc("/api/test", s.handleTriggerTest)
	mux.HandleFunc("/", s.handleDashboard)

	s.handler = mux
	s.http = &http.Server{Addr: ":" + strconv.Itoa(port), Handler: mux}
	return s
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("ok"))
}

func (s *Server) handleResults(w http.ResponseWriter, r *http.Request) {
	limit := 100
	offset := 0

	if v := r.URL.Query().Get("limit"); v != "" {
		if l, err := strconv.Atoi(v); err == nil {
			limit = l
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if o, err := strconv.Atoi(v); err == nil {
			offset = o
		}
	}

	results, err := s.store.GetResults(limit, offset)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.store.GetStats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (s *Server) handleTriggerTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if s.trigger != nil {
		s.trigger()
	}

	w.WriteHeader(http.StatusAccepted)
	w.Write([]byte(`{"status":"triggered"}`))
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	content, err := templates.ReadFile("templates/dashboard.html")
	if err != nil {
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html")
	w.Write(content)
}

func (s *Server) Start() error {
	return s.http.ListenAndServe()
}

// Shutdown stops accepting requests and waits for in-flight ones to finish.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}
