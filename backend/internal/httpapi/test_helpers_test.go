package httpapi

import (
	"context"
	"net/http"

	"github.com/yongdilou/TraceRoot-AI/backend/internal/authn"
)

type testSystemAdminAuthenticator struct{}

func (testSystemAdminAuthenticator) Authenticate(_ context.Context, token string) (authn.Principal, error) {
	if token != "traceroot-test-token" {
		return authn.Principal{}, authn.ErrUnauthenticated
	}
	return authn.Principal{
		Subject: "test-system-admin",
		Issuer: "https://test-issuer.invalid",
		ClientID: "httpapi-tests",
	}, nil
}

// newTestRouter injects a test-only, non-production identity into requests.
// Production builds do not compile this helper.
func newTestRouter(deps Dependencies) http.Handler {
	deps.Authenticator = testSystemAdminAuthenticator{}
	deps.SystemAdminSubjects = append(deps.SystemAdminSubjects, "test-system-admin")
	router := NewRouter(deps)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := r.Clone(r.Context())
		request.Header = r.Header.Clone()
		if request.Header.Get("Authorization") == "" {
			request.Header.Set("Authorization", "Bearer traceroot-test-token")
		}
		router.ServeHTTP(w, request)
	})
}
