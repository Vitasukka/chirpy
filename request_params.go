package main

import (
	"github.com/google/uuid"
)

type userRequest struct {
	Password string `json:"password"`
	Email    string `json:"email"`
}

type chirpRequest struct {
	Body   string    `json:"body"`
	UserId uuid.UUID `json:"user_id"`
}
