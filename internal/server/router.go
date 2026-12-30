package server

import (
	"net/http"
	"time"

	"github.com/Geekzix/auth-service/internal/auth"
	"github.com/Geekzix/auth-service/internal/config"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RouterDeps struct {
	AuthHandler    *auth.Handler
	JWKSHandler    http.HandlerFunc
	AuthMiddleware func(http.Handler) http.Handler
	AllowOrigins   []string
	Db             *pgxpool.Pool
	ApiCfg         *config.APIConfig
}

func NewRouter(deps *RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	/*
	* author: orion
	* Client IP Middleware Configuration (go-chi v5.3.0+)
	* Note: Always read IP via middleware.GetClientIP(r.Context()), never r.RemoteAddr.
	*
	* Pick ONE matching your deployment topology:
	* 1. Direct Bare-Metal / VM (No proxy):
	*    r.Use(middleware.ClientIPFromRemoteAddr)
	* 2. Single Proxy (Nginx, Caddy, Docker Traefik, AWS ALB, or K8s Ingress/Traefik with 1 hop):
	*    r.Use(middleware.ClientIPFromXFFTrustedProxies(1))
	*    K8s Note: Requires `externalTrafficPolicy: Local` on the LoadBalancer Service.
	* 3. Multiple Proxies (e.g., AWS ALB -> Traefik -> Pod, or K8s Ingress -> Istio/Linkerd Sidecar):
	*    r.Use(middleware.ClientIPFromXFFTrustedProxies(2)) // Set N = exact number of trusted proxy hops
	* 4. Behind Cloudflare (VPS, Docker, K8s Ingress, or Cloudflare Tunnel):
	*    r.Use(middleware.ClientIPFromHeader("CF-Connecting-IP"))
	*    Security Note: Firewall origin ports (80/443) to ONLY allow Cloudflare IPs so header cannot be spoofed.
	* r.Use(middleware.ClientIPFromXFFTrustedProxies(1))
	 */

	r.Use(middleware.ClientIPFromHeader(deps.ApiCfg.ClientIPHeader))
	r.Use(middleware.Timeout(30 * time.Second))

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   deps.AllowOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Content-Type", "Authorization", deps.ApiCfg.ClientIPHeader},
		AllowCredentials: true,
		MaxAge:           300, // for CORS preflight cache, under the hood map to Access-Control-Max-Age Response Header
	}))

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status" : "ok"}`))
	})

	r.Get("/.well-known/jwks.json", deps.JWKSHandler)

	r.Route("/api/v1", func(r chi.Router) {
		r.Mount("/auth", deps.AuthHandler.Routes(deps.AuthMiddleware))
	})

	return r
}
