package auth

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) Routes(requireAuth func(http.Handler) http.Handler) chi.Router {
	r := chi.NewRouter()

	r.Group(func(r chi.Router) {
		// credential-based auth
		r.Post("/register", h.Register)
		r.Post("/check-email", h.CheckEmail)
		r.Post("/register/request-otp", h.RequestOTP)
		r.Post("/register/verify-otp", h.VerifyOTP)
		r.Post("/login", h.Login)
		r.Post("/refresh", h.Refresh)

		// Oauth2 login & callback
		r.Post("/oauth/{provider}", h.OAuthStart)
		r.Post("/oauth/{provider}/callback", h.OAuthCallback)
	})

	r.Group(func(r chi.Router) {
		r.Use(requireAuth)

		r.Post("/logout", h.Logout)
		r.Get("/me", h.Me)
		r.Post("/link/{provider}", h.LinkOAuthStart)
		r.Delete("/link/{provider}", h.UnlinkOAuth)
	})
	return r
}
