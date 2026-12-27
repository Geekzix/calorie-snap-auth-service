package auth

import (
	"net/http"

	"github.com/Geekzix/auth-service/internal/middleware"
)

type Handler struct{}

func NewAuthHandler() *Handler {
	return &Handler{}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {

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
