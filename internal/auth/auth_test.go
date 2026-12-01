package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswords(t *testing.T) {
	password := "test"
	hashed_password, err := HashPassword(password)
	if err != nil {
		t.Fail()
	}

	valid, err := CheckPassword(password, hashed_password)
	if err != nil {
		t.Fail()
	}

	if !valid {
		t.Fail()
	}

}

func TestJWT(t *testing.T) {
	userId := uuid.New()

	dur, err := time.ParseDuration("1m")
	if err != nil {
		t.Fail()
	}

	token, err := MakeJWT(userId, "superSecret", dur)
	if err != nil {
		t.Fail()
	}

	tUserId, err := ValidateJWT(token, "superSecret")
	if err != nil {
		t.Fail()
	}

	if userId.String() != tUserId.String() {
		t.Fail()
	}

	dur, err = time.ParseDuration("1s")
	if err != nil {
		t.Fail()
	}

	token, err = MakeJWT(userId, "superSecret", dur)
	if err != nil {
		t.Fail()
	}

	time.Sleep(5 * time.Second)

	tUserId, err = ValidateJWT(token, "superSecret")
	if err == nil {
		t.Fail()
	}
}
