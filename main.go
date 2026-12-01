package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/vitasukka/chirpy/internal/database"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	queries        *database.Queries
	platform       string
}

func middleWareLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
	})
}

func writeErrorResponse(w http.ResponseWriter, r *http.Request, errorMsg string, statusCode int) {
	respBody, err := json.Marshal(errorResponse{Error: errorMsg})
	if err != nil {
		log.Println(err)
	}
	w.WriteHeader(statusCode)
	w.Write(respBody)
	return
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	},
	)
}

func (cfg *apiConfig) handlerCreateUser(w http.ResponseWriter, r *http.Request) {

	decoder := json.NewDecoder(r.Body)
	reqBody := &userRequest{}
	var statusCode int
	var respBody []byte

	err := decoder.Decode(reqBody)
	if err != nil {
		log.Println(err)

		statusCode = 400
		respBody, err = json.Marshal(struct {
			Error string `json:"error"`
		}{Error: "invalid input"})

		if err != nil {
			log.Println(err)
		}
	}

	_, err = cfg.queries.GetUser(r.Context(), reqBody.Email)
	if err == nil {
		log.Println(err)

		statusCode = 400
		respBody, err = json.Marshal(struct {
			Error string `json:"error"`
		}{Error: "user already exists"})

		if err != nil {
			log.Println(err)
		}
	}

	createUserParams := database.CreateUserParams{
		ID:        uuid.New(),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Email:     reqBody.Email,
	}

	user, err := cfg.queries.CreateUser(r.Context(), createUserParams)
	if err != nil {
		log.Println(err)

		statusCode = 400
		respBody, err = json.Marshal(struct {
			Error string `json:"error"`
		}{Error: "error creating user"})

		if err != nil {
			log.Println(err)
		}
	} else {
		statusCode = 201
		respBody, err = json.Marshal(userResponse{
			Id:        user.ID,
			CreatedAt: user.CreatedAt,
			UpdatedAt: user.UpdatedAt,
			Email:     user.Email,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, err = w.Write(respBody)
	if err != nil {
		log.Println(err)
	}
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
	if cfg.platform != "dev" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(403)
		return
	}

	cfg.fileserverHits.Store(0)
	_, err := cfg.queries.DeleteUsers(r.Context())
	if err != nil {
		log.Println(err)
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(200)
	_, err = w.Write([]byte(""))
	if err != nil {
		log.Println(err)
	}
}

func (cfg *apiConfig) handlerCreateChirp(w http.ResponseWriter, r *http.Request) {

	decoder := json.NewDecoder(r.Body)
	data := &chirpRequest{}
	err := decoder.Decode(data)
	if err != nil {
		log.Println(err)
		return
	}

	var statusCode int
	var respBody []byte
	if data.Body == "" || len(data.Body) > 140 {

		statusCode = 400
		respBody, err = json.Marshal(struct {
			Error string `json:"error"`
		}{Error: "Chirp is too long"})
		if err != nil {
			log.Println(err)
		}

	}

	createChirpParams := database.CreateChirpParams{
		ID:        uuid.New(),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Body:      removeProfane(data.Body),
		UserID:    data.UserId,
	}

	chirp, err := cfg.queries.CreateChirp(r.Context(), createChirpParams)
	if err != nil {
		log.Println(err)

		statusCode = 400
		respBody, err = json.Marshal(struct {
			Error string `json:"error"`
		}{Error: "error creating chirp"})

		if err != nil {
			log.Println(err)
		}
	} else {
		statusCode = 201
		respBody, err = json.Marshal(chirpResponse{
			Id:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserId:    chirp.UserID,
		})
		if err != nil {
			log.Println(err)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, err = w.Write(respBody)
	if err != nil {
		log.Println(err)
	}
}

func (cfg *apiConfig) handlerGetChirps(w http.ResponseWriter, r *http.Request) {

	chirps, err := cfg.queries.GetChirps(r.Context())
	if err != nil {
		log.Println(err)
	}

	resp := make([]chirpResponse, 0)
	for _, chirp := range chirps {
		resp = append(resp, chirpResponse{
			Id:        chirp.UserID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserId:    chirp.UserID,
		})
	}

	respBody, err := json.Marshal(resp)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(200)
	w.Write(respBody)
}

func (cfg *apiConfig) handlerGetChirp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	var respBody []byte
	chirpId := r.PathValue("userID")

	if chirpId == "" {
		writeErrorResponse(w, r, "no chrip id provided", 400)
		return
	}

	id, err := uuid.Parse(chirpId)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "no valid chrip id provided", 400)
		return
	}

	chirp, err := cfg.queries.GetChirpById(r.Context(), id)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "no valid chrip id provided", 400)
		return
	}

	resp := chirpResponse{
		Id:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserId:    chirp.UserID,
	}
	respBody, err = json.Marshal(resp)
	if err != nil {
		log.Println(err)
		writeErrorResponse(w, r, "couldnt create valid response", 500)
		return
	}

	w.WriteHeader(200)
	w.Write(respBody)
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal(err)
	}

	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal(err)
	}

	dbQueries := database.New(db)
	cfg := &apiConfig{
		fileserverHits: atomic.Int32{},
		queries:        dbQueries,
		platform:       os.Getenv("PLATFORM"),
	}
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

	mux.Handle("GET /api/chirps", middleWareLog(http.HandlerFunc(cfg.handlerGetChirps)))
	mux.Handle("GET /api/chirps/{chirpID}", middleWareLog(http.HandlerFunc(cfg.handlerGetChirp)))
	mux.Handle("POST /api/chirps", middleWareLog(http.HandlerFunc(cfg.handlerCreateChirp)))
	mux.Handle("POST /api/users", middleWareLog(http.HandlerFunc(cfg.handlerCreateUser)))

	server := &http.Server{
		Addr:           "localhost:8080",
		Handler:        mux,
		ReadTimeout:    10 * time.Second,
		WriteTimeout:   10 * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	err = server.ListenAndServe()
	if err != nil {
		fmt.Println(err)
	}
}

func removeProfane(text string) string {
	lower := strings.ToLower(text)
	badWords := []string{"kerfuffle", "sharbert", "fornax"}

	for _, badWord := range badWords {
		for strings.Contains(lower, badWord) {
			i := strings.Index(lower, badWord)
			lhs := text[:i]
			rhs := text[i+len(badWord):]
			text = lhs + "****" + rhs
			lhsLower := lower[:i]
			rhsLower := lower[i+len(badWord):]
			lower = lhsLower + "****" + rhsLower
		}
	}
	return text
}
