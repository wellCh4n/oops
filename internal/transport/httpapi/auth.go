package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

const authCookieName = "auth_token"

type principalContextKey struct{}

// Principal is the authenticated caller propagated on the request context.
type Principal struct {
	UserID   string
	Username string
	Role     domain.UserRole
}

func (p Principal) IsAdmin() bool {
	return p.Role == domain.UserRoleAdmin
}

// ContextWithPrincipal stores the authenticated principal on ctx.
func ContextWithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, principal)
}

// PrincipalFromContext returns the authenticated principal, if any.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(principalContextKey{}).(Principal)
	return principal, ok
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}
		allowHeaders := r.Header.Get("Access-Control-Request-Headers")
		if strings.TrimSpace(allowHeaders) == "" {
			allowHeaders = "Authorization, Content-Type, Accept, Cache-Control, Last-Event-ID"
		}
		w.Header().Add("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, PATCH, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", allowHeaders)
		w.Header().Set("Access-Control-Expose-Headers", "*")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func jwtAuthMiddleware(jwtManager *crypto.JWTManager, users *service.UserService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if isPublicAPI(r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			token, fromCookie := extractJWTWithSource(r)
			if token == "" || jwtManager == nil || users == nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			claims, err := jwtManager.Parse(token)
			if err != nil {
				if fromCookie {
					clearAuthCookie(w, r)
				}
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			var user *domain.User
			if strings.TrimSpace(claims.UserID) != "" {
				user, err = users.FindByID(r.Context(), claims.UserID)
			} else {
				user, err = users.FindByUsername(r.Context(), claims.Subject)
			}
			if err != nil {
				writeFailureStatus(w, http.StatusServiceUnavailable, "Authentication service temporarily unavailable")
				return
			}
			if user == nil || !user.Enabled {
				if fromCookie {
					clearAuthCookie(w, r)
				}
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			role := user.Role
			if role == "" {
				role = domain.UserRoleUser
			}
			principal := Principal{UserID: user.ID, Username: user.Username, Role: role}
			recordRequestPrincipal(r.Context(), principal)
			next.ServeHTTP(w, r.WithContext(ContextWithPrincipal(r.Context(), principal)))
		})
	}
}

func openAPIAuthMiddleware(users *service.UserService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if header == "" || !strings.HasPrefix(header, "Bearer ") {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
			if token == "" || users == nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			user, err := users.FindByAccessToken(r.Context(), token)
			if err != nil {
				writeFailureStatus(w, http.StatusServiceUnavailable, "Authentication service temporarily unavailable")
				return
			}
			if user == nil || !user.Enabled {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			role := user.Role
			if role == "" {
				role = domain.UserRoleUser
			}
			principal := Principal{UserID: user.ID, Username: user.Username, Role: role}
			recordRequestPrincipal(r.Context(), principal)
			next.ServeHTTP(w, r.WithContext(ContextWithPrincipal(r.Context(), principal)))
		})
	}
}

func requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		principal, ok := PrincipalFromContext(r.Context())
		if !ok || !principal.IsAdmin() {
			writeFailureStatus(w, http.StatusForbidden, "Forbidden")
			return
		}
		next(w, r)
	}
}

func methodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
}

func isPublicAPI(path string) bool {
	return path == "/api/health" ||
		path == "/api/features" ||
		strings.HasPrefix(path, "/api/auth/")
}

func extractJWT(r *http.Request) string {
	token, _ := extractJWTWithSource(r)
	return token
}

func extractJWTWithSource(r *http.Request) (string, bool) {
	header := r.Header.Get("Authorization")
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")), false
	}
	if queryToken := strings.TrimSpace(r.URL.Query().Get("token")); queryToken != "" {
		return queryToken, false
	}
	if cookie, err := r.Cookie(authCookieName); err == nil {
		if token := strings.TrimSpace(cookie.Value); token != "" {
			return token, true
		}
	}
	return "", false
}

func isSecureRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	proto := r.Header.Get("X-Forwarded-Proto")
	if idx := strings.IndexByte(proto, ','); idx >= 0 {
		proto = proto[:idx]
	}
	return strings.EqualFold(strings.TrimSpace(proto), "https")
}

func setAuthCookie(w http.ResponseWriter, r *http.Request, token string, maxAge time.Duration) {
	seconds := int(maxAge.Seconds())
	if seconds <= 0 {
		seconds = int((7 * 24 * time.Hour).Seconds())
	}
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   seconds,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
	})
}

func clearAuthCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0).UTC(),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecureRequest(r),
	})
}

func currentPrincipal(r *http.Request) Principal {
	principal, _ := PrincipalFromContext(r.Context())
	return principal
}
