package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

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
			token := extractJWT(r)
			if token == "" || jwtManager == nil || users == nil {
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
			claims, err := jwtManager.Parse(token)
			if err != nil {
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
	header := r.Header.Get("Authorization")
	if strings.HasPrefix(header, "Bearer ") {
		return strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if queryToken := strings.TrimSpace(r.URL.Query().Get("token")); queryToken != "" {
		return queryToken
	}
	if cookie, err := r.Cookie("auth_token"); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func currentPrincipal(r *http.Request) Principal {
	principal, _ := PrincipalFromContext(r.Context())
	return principal
}
