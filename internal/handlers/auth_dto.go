package handlers

import (
	"net/mail"
	"strings"
)

type SignupRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Phone    string `json:"phone"`
}

type SignupResponse struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
}

func (req SignupRequest) Validate() error {
	if req.Name == "" {
		return &ValidationError{
			Field: "name",
			Msg:   "must not be empty",
		}
	}
	if _, err := mail.ParseAddress(req.Email); err != nil {

		return &ValidationError{
			Field: "email",
			Msg:   "must be a valid email address",
		}
	}
	if len(req.Password) < 8 {
		return &ValidationError{
			Field: "password",
			Msg:   "must be at least 8 characters long",
		}
	}

	if err := validatePhone(req.Phone); err != nil {
		return err
	}

	return nil
}

func validatePhone(phoneNumber string) error {
	rest, ok := strings.CutPrefix(phoneNumber, "+")

	if rest == "" {
		return &ValidationError{
			Field: "phone",
			Msg:   "must not be empty",
		}
	}

	if !ok {
		return &ValidationError{
			Field: "phone",
			Msg:   "must start with + sign",
		}
	}

	if len(rest) < 10 || len(rest) > 15 {
		return &ValidationError{
			Field: "phone",
			Msg:   "must be between 10 and 15 digits after + sign",
		}
	}

	if rest[0] == '0' {
		return &ValidationError{
			Field: "phone",
			Msg:   "must not start with 0 after + sign",
		}
	}

	for _, r := range rest {
		if r < '0' || r > '9' {
			return &ValidationError{
				Field: "phone",
				Msg:   "must contain only digits after + sign",
			}
		}
	}
	return nil
}

type SigninRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (req SigninRequest) Validate() error {
	if _, err := mail.ParseAddress(req.Email); err != nil {

		return &ValidationError{
			Field: "email",
			Msg:   "must be a valid email address",
		}
	}

	return nil
}

type SigninResponse struct {
	Token     string
	ExpiresIn int
}

type UserDataResponse struct {
	Name  string
	Email string
}
