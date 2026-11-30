package main

import (
	"fmt"
	"log"
	"net/http"
	"sync/atomic"
	"time"
)

type apiConfig struct {
	fileserverHits atomic.Int32
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	},
	)
}

func (cfg *apiConfig) handlerMetrics(w http.ResponseWriter, r *http.Request) {
	n := cfg.fileserverHits.Load()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(200)
	_, err := w.Write([]byte(fmt.Sprintf(
		`<html>  
					<body>    
						<h1>Welcome, Chirpy Admin</h1>
						<p>Chirpy has been visited %d times!</p>
					</body>
				</html>`, n)))
	if err != nil {
		log.Println(err)
	}
}

func (cfg *apiConfig) handlerMetricsReset(w http.ResponseWriter, r *http.Request) {
	cfg.fileserverHits.Store(0)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(200)
	_, err := w.Write([]byte(""))
	if err != nil {
		log.Println(err)
	}
}

func main() {
	cfg := &apiConfig{fileserverHits: atomic.Int32{}}
	cfg.fileserverHits.Store(0)
	mux := http.NewServeMux()

	mux.Handle("/app/",
		cfg.middlewareMetricsInc(
			middleWareLog(
				http.StripPrefix("/app/", http.FileServer(http.Dir("/home/lukas/chirpy"))),
			),
		),
	)

	mux.Handle("GET /admin/metrics", middleWareLog(http.HandlerFunc(cfg.handlerMetrics)))
	mux.Handle("POST /admin/reset", middleWareLog(http.HandlerFunc(cfg.handlerMetricsReset)))

	mux.Handle("GET /api/healthz", middleWareLog(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(200)
			_, err := w.Write([]byte("OK"))
			if err != nil {
				fmt.Println(err)
			}
		})),
	)
	server := &http.Server{
		Addr:           "localhost:8080",
		Handler:        mux,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	err := server.ListenAndServe()
	if err != nil {
		fmt.Println(err)
	}
}

func middleWareLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}
