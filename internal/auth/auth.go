package auth

import (
	"fmt"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func HashPassword(password string) (string, error) {
	return argon2id.CreateHash(password, argon2id.DefaultParams)
}

func CheckPassword(password, hash string) (bool, error) {
	return argon2id.ComparePasswordAndHash(password, hash)
}

func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	fmt.Println(time.Now().UTC())
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		ExpiresAt: jwt.NewNumericDate(time.Now().UTC().Add(expiresIn)),
		Subject:   userID.String(),
	})

	return token.SignedString([]byte(tokenSecret))
}

func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	token, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, func(t *jwt.Token) (any, error) {
		exp, err := t.Claims.GetExpirationTime()
		if err != nil {
			fmt.Println(err)
			return nil, err
		}

		if exp.Before(time.Now().UTC()) {
			return nil, jwt.ErrTokenExpired
		}

		return []byte(tokenSecret), nil
	})
	if err != nil {
		fmt.Println(err)

		return uuid.Nil, err
	}

	subj, err := token.Claims.GetSubject()
	if err != nil {
		fmt.Println(err)

		return uuid.Nil, err
	}

	return uuid.Parse(subj)
}
