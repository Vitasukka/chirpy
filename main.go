package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/vitasukka/chirpy/internal/auth"
	"github.com/vitasukka/chirpy/internal/database"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	queries        *database.Queries
	platform       string
	jwtSecret      string
	polkaApiKey    string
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
}

func getBearerToken(headers http.Header) (string, error) {
	authHeader := headers.Get("Authorization")
	if authHeader == "" || !strings.Contains(authHeader, "Bearer") {
		return "", fmt.Errorf("no bearer provided")
	}

	token := strings.ReplaceAll(authHeader, "Bearer ", "")
	return token, nil
}

func getAPIKey(headers http.Header) (string, error) {
	key := headers.Get("Authorization")
	if key == "" || !strings.Contains(key, "ApiKey ") {
		return "", fmt.Errorf("no api key provided")
	}

	key = strings.ReplaceAll(key, "ApiKey ", "")
	return key, nil
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	},
	)
}

func (cfg *apiConfig) handlerCreateUser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	decoder := json.NewDecoder(r.Body)
	reqBody := &userRequest{}

	err := decoder.Decode(reqBody)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "invalid input", 400)
		return
	}

	_, err = cfg.queries.GetUser(r.Context(), reqBody.Email)
	if err == nil {
		log.Println(err)

		writeErrorResponse(w, r, "user already exists", 400)
		return
	}

	if reqBody.Password == "" {
		writeErrorResponse(w, r, "no password provided", 400)
		return
	}

	hashed_passwd, err := auth.HashPassword(reqBody.Password)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "couldnt hash passwd", 500)
		return
	}

	createUserParams := database.CreateUserParams{
		ID:             uuid.New(),
		CreatedAt:      time.Now().UTC(),
		UpdatedAt:      time.Now().UTC(),
		Email:          reqBody.Email,
		HashedPassword: sql.NullString{String: hashed_passwd, Valid: true},
	}

	user, err := cfg.queries.CreateUser(r.Context(), createUserParams)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error creating user", 500)
		return
	}

	respBody, err := json.Marshal(userLoginResponse{
		Id:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed.Bool,
	})
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error creating response", 500)
		return
	}

	w.WriteHeader(201)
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
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if cfg.platform != "dev" {
		writeErrorResponse(w, r, "unathorized", 403)
		return
	}

	cfg.fileserverHits.Store(0)
	_, err := cfg.queries.DeleteUsers(r.Context())
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error deleting users", 500)
		return
	}

	w.WriteHeader(200)
	_, err = w.Write([]byte(""))
	if err != nil {
		log.Println(err)
	}
}

func (cfg *apiConfig) handlerCreateChirp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	token, err := getBearerToken(r.Header)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "no bearer token provieded", 401)
		return
	}

	userId, err := auth.ValidateJWT(token, cfg.jwtSecret)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "invalid token", 401)
		return
	}

	decoder := json.NewDecoder(r.Body)
	data := &chirpRequest{}
	err = decoder.Decode(data)
	if err != nil {
		log.Println(err)
		writeErrorResponse(w, r, "invalid input", 400)
		return
	}

	if data.Body == "" || len(data.Body) > 140 {
		writeErrorResponse(w, r, "invalid chirp size", 400)
		return
	}

	createChirpParams := database.CreateChirpParams{
		ID:        uuid.New(),
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
		Body:      removeProfane(data.Body),
		UserID:    userId,
	}

	chirp, err := cfg.queries.CreateChirp(r.Context(), createChirpParams)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error creating chirp", 500)
		return
	}

	respBody, err := json.Marshal(chirpResponse{
		Id:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserId:    chirp.UserID,
	})
	if err != nil {
		log.Println(err)
		writeErrorResponse(w, r, "error creating response", 500)
		return
	}

	w.WriteHeader(201)
	_, err = w.Write(respBody)
	if err != nil {
		log.Println(err)
	}
}

func (cfg *apiConfig) handlerGetChirps(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	authorIdString := r.URL.Query().Get("author_id")
	var chirps []database.Chirp
	var err error

	if authorIdString == "" {
		chirps, err = cfg.queries.GetChirps(r.Context())
	} else {
		authorId, err := uuid.Parse(authorIdString)
		if err != nil {
			log.Println(err)

			writeErrorResponse(w, r, "invalid author id", 400)
			return
		}
		chirps, err = cfg.queries.GetChirpsByAuthor(r.Context(), authorId)
	}
	if err != nil {
		log.Println(err)
		writeErrorResponse(w, r, "couldnt fetch chrips from db", 500)
		return
	}

	sorting := r.URL.Query().Get("sort")
	if sorting == "desc" {
		sort.Slice(chirps, func(i, j int) bool {
			return chirps[i].CreatedAt.After(chirps[j].CreatedAt)
		})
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
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error creating response", 500)
		return
	}

	w.WriteHeader(200)
	w.Write(respBody)
}

func (cfg *apiConfig) handlerGetChirp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	chirpId := r.PathValue("chirpID")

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

		writeErrorResponse(w, r, "chirp not found", 404)
		return
	}

	resp := chirpResponse{
		Id:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserId:    chirp.UserID,
	}
	respBody, err := json.Marshal(resp)
	if err != nil {
		log.Println(err)
		writeErrorResponse(w, r, "couldnt create valid response", 500)
		return
	}

	w.WriteHeader(200)
	w.Write(respBody)
}

func (cfg *apiConfig) handlerDeleteChirp(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	chirpIdString := r.PathValue("chirpID")
	if chirpIdString == "" {
		writeErrorResponse(w, r, "no chirp id provided", 400)
		return
	}

	chirpId, err := uuid.Parse(chirpIdString)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "not a valid uuid", 400)
		return
	}

	accessToken, err := getBearerToken(r.Header)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "no access token provided", 401)
		return
	}

	userId, err := auth.ValidateJWT(accessToken, cfg.jwtSecret)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "invalid access token", 403)
		return
	}

	chirp, err := cfg.queries.GetChirpById(r.Context(), chirpId)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "chirp not found", 404)
		return
	}

	if chirp.UserID.String() != userId.String() {
		writeErrorResponse(w, r, "unauthorized", 403)
		return
	}

	_, err = cfg.queries.DeleteChirp(r.Context(), chirpId)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error deleting chirp", 500)
		return
	}

	w.Header().Del("Conten-Type")
	w.WriteHeader(204)
	w.Write(nil)
}

func (cfg *apiConfig) handlerLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	decoder := json.NewDecoder(r.Body)
	reqBody := &userRequest{}

	err := decoder.Decode(reqBody)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "invalid input", 400)
		return
	}

	user, err := cfg.queries.GetUser(r.Context(), reqBody.Email)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "user doesnt exists", 404)
		return
	}

	valid, err := auth.CheckPassword(reqBody.Password, user.HashedPassword.String)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error checking password", 500)
		return
	}
	if !valid {
		writeErrorResponse(w, r, "invalid password", 401)
		return
	}

	token, err := auth.MakeJWT(user.ID, cfg.jwtSecret, time.Hour)
	if err != nil {
		writeErrorResponse(w, r, "error creating jwt", 500)
		return
	}

	refreshToken := auth.MakeRefreshToken()
	now := time.Now().UTC()
	createRefreshTokenParams := database.CreateRefreshTokenParams{
		Token:     refreshToken,
		CreatedAt: now,
		UpdatedAt: now,
		UserID:    user.ID,
		ExpiresAt: now.Add(60 * 24 * time.Hour),
	}

	_, err = cfg.queries.CreateRefreshToken(r.Context(), createRefreshTokenParams)
	if err != nil {
		writeErrorResponse(w, r, "error creating refresh token", 500)
		return
	}

	respBody, err := json.Marshal(userLoginResponse{
		Id:           user.ID,
		CreatedAt:    user.CreatedAt,
		UpdatedAt:    user.UpdatedAt,
		Email:        user.Email,
		IsChirpyRed:  user.IsChirpyRed.Bool,
		Token:        token,
		RefreshToken: refreshToken,
	})
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error creating response", 500)
		return
	}

	w.WriteHeader(200)
	w.Write(respBody)
}

func (cfg *apiConfig) handlerRefresh(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	refreshTokenString, err := getBearerToken(r.Header)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, err.Error(), 400)
		return
	}

	refreshToken, err := cfg.queries.GetRefreshToken(r.Context(), refreshTokenString)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "refresh token doesnt exits", 401)
		return
	}

	if refreshToken.ExpiresAt.Before(time.Now().UTC()) || refreshToken.RevokedAt.Valid {
		writeErrorResponse(w, r, auth.TokenExpiredErr, 401)
		return
	}

	user, err := cfg.queries.GetUserByRefreshToken(r.Context(), refreshTokenString)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error retrieving user", 500)
		return
	}

	token, err := auth.MakeJWT(user.ID, cfg.jwtSecret, time.Hour)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error creating new access token", 500)
		return
	}

	respBody, err := json.Marshal(refreshAccessTokenResponse{Token: token})
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "error creating response body", 500)
		return
	}

	w.WriteHeader(200)
	w.Write(respBody)
}

func (cfg *apiConfig) handlerRevoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	refreshTokenString, err := getBearerToken(r.Header)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "no refresh token provided", 400)
		return
	}

	revokeRefreshTokenParams := database.RevokeRefreshTokenParams{
		Token:     refreshTokenString,
		RevokedAt: sql.NullTime{Time: time.Now().UTC(), Valid: true},
	}
	_, err = cfg.queries.RevokeRefreshToken(r.Context(), revokeRefreshTokenParams)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "token doesnt exist", 404)
		return
	}

	w.WriteHeader(204)
	w.Write(nil)
}

func (cfg *apiConfig) handlerUpdateUser(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Conten-Type", "application/json")

	accessToken, err := getBearerToken(r.Header)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "no access token provided", 401)
		return
	}

	userId, err := auth.ValidateJWT(accessToken, cfg.jwtSecret)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "not a valid access token", 401)
		return
	}

	reqParams := &userRequest{}
	decoder := json.NewDecoder(r.Body)
	err = decoder.Decode(reqParams)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "invalid request body", 400)
		return
	}

	hashed_passwd, err := auth.HashPassword(reqParams.Password)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "internal server error", 500)
		return
	}

	user, err := cfg.queries.UpdateUserCredentials(r.Context(), database.UpdateUserCredentialsParams{
		ID:             userId,
		Email:          reqParams.Email,
		HashedPassword: sql.NullString{String: hashed_passwd, Valid: true},
		UpdatedAt:      time.Now().UTC(),
	})
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "couldnt update user credentials", 500)
		return
	}

	respBody, err := json.Marshal(userCredentialsChangedResponse{
		Id:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed.Bool,
	})
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "couldnt create response body", 500)
		return
	}

	w.WriteHeader(200)
	w.Write(respBody)
}

func (cfg *apiConfig) handlerPolkaWebhook(w http.ResponseWriter, r *http.Request) {
	apiKey, err := getAPIKey(r.Header)
	if err != nil {
		log.Println(err)

		writeErrorResponse(w, r, "no api key provided", 401)
		return
	}

	if apiKey != cfg.polkaApiKey {
		writeErrorResponse(w, r, "invalid api key", 401)
		return
	}

	reqBody := &polkaWebhookRequest{}
	decoder := json.NewDecoder(r.Body)
	err = decoder.Decode(reqBody)
	if err != nil {
		log.Println(err)

		w.WriteHeader(400)
		w.Write(nil)
		return
	}

	if reqBody.Event != "user.upgraded" {
		w.WriteHeader(204)
		w.Write(nil)
		return
	}

	userId, err := uuid.Parse(reqBody.Data.UserId)
	if err != nil {
		log.Println(err)
		w.WriteHeader(400)
		w.Write(nil)
		return
	}

	_, err = cfg.queries.UpdateChirpyRedStatus(r.Context(), database.UpdateChirpyRedStatusParams{
		ID:          userId,
		IsChirpyRed: sql.NullBool{Bool: true, Valid: true},
		UpdatedAt:   time.Now().UTC(),
	})
	if err != nil {
		log.Println(err)

		w.WriteHeader(404)
		w.Write(nil)
		return
	}

	w.WriteHeader(204)
	w.Write(nil)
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
		jwtSecret:      os.Getenv("JWT_SECRET"),
		polkaApiKey:    os.Getenv("POLKA_KEY"),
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
	mux.Handle("POST /api/chirps", middleWareLog(http.HandlerFunc(cfg.handlerCreateChirp)))

	mux.Handle("GET /api/chirps/{chirpID}", middleWareLog(http.HandlerFunc(cfg.handlerGetChirp)))
	mux.Handle("DELETE /api/chirps/{chirpID}", middleWareLog(http.HandlerFunc(cfg.handlerDeleteChirp)))

	mux.Handle("POST /api/users", middleWareLog(http.HandlerFunc(cfg.handlerCreateUser)))
	mux.Handle("PUT /api/users", middleWareLog(http.HandlerFunc(cfg.handlerUpdateUser)))

	mux.Handle("POST /api/login", middleWareLog(http.HandlerFunc(cfg.handlerLogin)))

	mux.Handle("POST /api/refresh", middleWareLog(http.HandlerFunc(cfg.handlerRefresh)))

	mux.Handle("POST /api/revoke", middleWareLog(http.HandlerFunc(cfg.handlerRevoke)))

	mux.Handle("POST /api/polka/webhooks", middleWareLog(http.HandlerFunc(cfg.handlerPolkaWebhook)))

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
