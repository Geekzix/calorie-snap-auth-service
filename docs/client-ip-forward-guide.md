# Go Chi (`v5.3.0+`) Real Client IP & Anti-Spoofing Guide

## Why `middleware.RealIP` is Deprecated
- **Security Vulnerability:** Blindly trusted incoming headers (`X-Forwarded-For`, `X-Real-IP`, `True-Client-IP`), allowing attackers to spoof any IP address to bypass rate limits or forge logs.
- **Mutation Side-Effect:** Overwrote `r.RemoteAddr` directly instead of storing the verified IP in `r.Context()`.

## Usage in Go (`go-chi/chi/v5`)

```go
package main

import (
	"net/http"

	"https://github.com"
	"https://github.com"
)

func main() {
	r := chi.NewRouter()

	// Register ONE middleware matching your infrastructure (see tables below)
	r.Use(middleware.ClientIPFromXFFTrustedProxies(1))

	r.Get("/", func(w http.ResponseWriter, r *http.Request) {
		// Always retrieve the verified IP from context
		clientIP := middleware.GetClientIP(r.Context())
		w.Write([]byte("Real Client IP: " + clientIP))
	})

	http.ListenAndServe(":8080", r)
}
```

---

## A. Kubernetes (K8s) Scenarios

> **Golden Rule for Kubernetes:** Set `externalTrafficPolicy: Local` on your Ingress/Gateway `LoadBalancer` Service (unless using Proxy Protocol), otherwise K8s SNAT will replace the client IP with a Node IP.

| Scenario | Traffic Path | Chi Middleware | Required K8s / Proxy Config |
| :--- | :--- | :--- | :--- |
| **1. Traefik (Ingress or Gateway API)** | `User -> Cloud L4 LB -> Traefik -> Pod` | `middleware.ClientIPFromXFFTrustedProxies(1)` *(or `ClientIPFromHeader("X-Real-IP")`)* | Set `externalTrafficPolicy: Local` on Traefik Service. |
| **2. Ingress-NGINX / Envoy Gateway** | `User -> Cloud L4 LB -> NGINX/Envoy -> Pod` | `middleware.ClientIPFromXFFTrustedProxies(1)` | Set `externalTrafficPolicy: Local` on Ingress Service. |
| **3. L7 Cloud LB + Ingress** | `User -> AWS ALB -> NGINX/Traefik -> Pod` | `middleware.ClientIPFromXFFTrustedProxies(2)` | Enable `use-forwarded-headers: "true"` (NGINX) or `forwardedHeaders.trustedIPs` (Traefik). |
| **4. AWS ALB Controller (Direct)** | `User -> AWS ALB -> Pod` | `middleware.ClientIPFromXFFTrustedProxies(1)` | ALB automatically appends real client IP to the right of `X-Forwarded-For`. |
| **5. Service Mesh (Istio / Linkerd)** | `User -> Ingress -> Envoy Sidecar -> Pod` | `middleware.ClientIPFromXFFTrustedProxies(2)` | Count both Ingress and the Pod sidecar as proxy hops (`N = 2`). |
| **6. Cloudflare + K8s Ingress/Traefik** | `User -> Cloudflare -> Cloud LB -> Traefik -> Pod` | `middleware.ClientIPFromHeader("CF-Connecting-IP")` | Restrict Cloud LB firewall/Security Group to Cloudflare IP ranges only. |
| **7. Cloudflare Tunnel (`cloudflared`)** | `User -> Cloudflare -> cloudflared Pod -> Pod` | `middleware.ClientIPFromHeader("CF-Connecting-IP")` | No open inbound ports needed; `cloudflared` forwards `CF-Connecting-IP`. |

### K8s `LoadBalancer` Service Snippet
```yaml
apiVersion: v1
kind: Service
metadata:
  name: traefik
spec:
  type: LoadBalancer
  externalTrafficPolicy: Local # Preserves real client IP
  ports:
    - name: web
      port: 80
    - name: websecure
      port: 443
```

---

## B. Bare-Metal, VPS & Docker Scenarios

| Scenario | Traffic Path | Chi Middleware | Required Server / Proxy Config |
| :--- | :--- | :--- | :--- |
| **1. Direct Bare-Metal / VM** | `User -> Go App` | `middleware.ClientIPFromRemoteAddr` | None. Reads TCP socket peer address directly. |
| **2. Single Reverse Proxy (Nginx / Caddy)** | `User -> Nginx/Caddy -> Go App` | `middleware.ClientIPFromXFFTrustedProxies(1)` *(or `ClientIPFromHeader("X-Real-IP")`)* | Bind Go app to `127.0.0.1` so users cannot bypass Nginx/Caddy. |
| **3. Docker / Docker Compose** | `User -> Traefik/Nginx Container -> Go Container` | `middleware.ClientIPFromXFFTrustedProxies(1)` | Keep Go container on internal Docker network (do not expose port publicly). |
| **4. Cloudflare + VPS / Docker** | `User -> Cloudflare -> Nginx/Traefik -> Go App` | `middleware.ClientIPFromHeader("CF-Connecting-IP")` | Block ports `80`/`443` on host firewall except for Cloudflare IP ranges. |

---

## C. Why Use Cloudflare in Front of Traefik / Kubernetes?
- **DDoS & WAF Protection:** Blocks attacks and malicious bots at Cloudflare's edge before hitting your cluster CPU/bandwidth.
- **Origin IP Masking:** Hides your server/LoadBalancer IP behind Cloudflare's network.
- **Global CDN Caching:** Serves static assets from edge locations close to users, reducing latency and server load.
- **Managed Edge SSL/TLS:** Handles public certificates automatically.
