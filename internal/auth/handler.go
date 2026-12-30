package auth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Geekzix/auth-service/internal/middleware"
)

type Handler struct{ register *RegisterService }

func NewAuthHandler(register *RegisterService) *Handler { return &Handler{register: register} }

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in RegisterInput
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeRegisterError(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeRegisterError(w, http.StatusBadRequest, "invalid_request", "Request body must contain one JSON object")
		return
	}
	user, err := h.register.Register(r.Context(), in)
	if errors.Is(err, ErrRegistrationInput) {
		writeRegisterError(w, http.StatusBadRequest, "invalid_request", "Registration details are invalid")
		return
	}
	if errors.Is(err, ErrInvalidPassword) {
		writeRegisterError(w, http.StatusBadRequest, "invalid_password", "Password must be at least 8 characters and include an uppercase letter, a lowercase letter, a number, and a special character")
		return
	}
	if errors.Is(err, ErrInvalidPhone) {
		writeRegisterError(w, http.StatusBadRequest, "invalid_phone", "Enter a valid Myanmar mobile number using 09..., 959..., or +959... format")
		return
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgerrcode.UniqueViolation {
			writeRegisterError(w, http.StatusConflict, "account_exists", "An account with these details already exists")
			return
		}
		writeRegisterError(w, http.StatusInternalServerError, "internal_error", "Could not complete registration")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"id": user.ID.String(), "email": user.Email, "phone": user.Phone, "display_name": user.DisplayName.String, "status": user.Status})
}

func (h *Handler) CheckEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeRegisterError(w, http.StatusBadRequest, "invalid_request", "Invalid request body")
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		writeRegisterError(w, http.StatusBadRequest, "invalid_request", "Request body must contain one JSON object")
		return
	}
	exists, err := h.register.EmailExists(r.Context(), in.Email)
	if errors.Is(err, ErrInvalidEmail) {
		writeRegisterError(w, http.StatusBadRequest, "invalid_email", "A valid email is required")
		return
	}
	if err != nil {
		writeRegisterError(w, http.StatusInternalServerError, "internal_error", "Could not check email")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]bool{"exists": exists})
}

func writeRegisterError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": message})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {}

func (h *Handler) OAuthStart(w http.ResponseWriter, r *http.Request) {}

func (h *Handler) OAuthCallback(w http.ResponseWriter, r *http.Request) {}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	_, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}

	// pass userid to h.service.GetUser(r.Context(), userID)
}

func (h *Handler) LinkOAuthStart(w http.ResponseWriter, r *http.Request) {}

func (h *Handler) UnlinkOAuth(w http.ResponseWriter, r *http.Request) {}
