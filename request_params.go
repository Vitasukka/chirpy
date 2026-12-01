package main

import (
	"github.com/google/uuid"
)

type userRequest struct {
	Email string `json:"email"`
}

type chirpRequest struct {
	Body   string    `json:"body"`
	UserId uuid.UUID `json:"user_id"`
}
