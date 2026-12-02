package main

import (
	"time"

	"github.com/google/uuid"
)

type chirpResponse struct {
	Id        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserId    uuid.UUID `json:"user_id"`
}

type userResponse struct {
	Id          uuid.UUID `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	IsChirpyRed bool      `json:"is_chirpy_red"`
}

type userLoginResponse struct {
	userCredentialsChangedResponse
	Token        string `json:"token"`
	RefreshToken string `json:"refresh_token"`
}

type userCredentialsChangedResponse struct {
	userResponse
	Email string `json:"email"`
}

type refreshAccessTokenResponse struct {
	Token string `json:"token"`
}

type errorResponse struct {
	Error string `json:"error"`
}
