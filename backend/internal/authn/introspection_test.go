package authn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestIntrospectorValidatesIssuerAudienceAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost { t.Errorf("method=%s",r.Method) }
		if user, pass, ok := r.BasicAuth(); !ok || user!="api-client" || pass!="secret" {
			t.Errorf("unexpected introspection client authentication")
		}
		if err:=r.ParseForm();err!=nil { t.Error(err) }
		if r.Form.Get("token")!="opaque-token" { t.Errorf("unexpected token value") }
		_ = json.NewEncoder(w).Encode(map[string]any{
			"active":true,"sub":"user-123","iss":"https://issuer.example",
			"aud":[]string{"https://traceroot-api"},"client_id":"web-client",
			"scope":"openid traceroot:read","exp":now.Add(time.Minute).Unix(),
		})
	}))
	defer server.Close()

	introspector, err := NewIntrospector(IntrospectionConfig{
		Endpoint:server.URL,Issuer:"https://issuer.example",Audience:"https://traceroot-api",
		ClientID:"api-client",ClientSecret:"secret",Timeout:time.Second,
	})
	if err!=nil { t.Fatal(err) }
	introspector.now=func()time.Time{return now}
	principal,err:=introspector.Authenticate(context.Background(),"opaque-token")
	if err!=nil { t.Fatal(err) }
	if principal.Subject!="user-123"||principal.ClientID!="web-client"||len(principal.Scopes)!=2 {
		t.Fatalf("unexpected principal: %#v",principal)
	}
}

func TestIntrospectorSupportsClientCredentialsSubject(t *testing.T) {
	now:=time.Now().UTC()
	server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"active":true,"iss":"https://issuer.example","aud":"traceroot","client_id":"collector","exp":now.Add(time.Minute).Unix()})
	}))
	defer server.Close()
	i,err:=NewIntrospector(IntrospectionConfig{Endpoint:server.URL,Issuer:"https://issuer.example",Audience:"traceroot",ClientID:"id",ClientSecret:"secret"})
	if err!=nil { t.Fatal(err) }
	p,err:=i.Authenticate(context.Background(),"machine-token")
	if err!=nil {t.Fatal(err)}
	if p.Subject!="client:collector" {t.Fatalf("unexpected machine subject %q",p.Subject)}
}

func TestIntrospectorRejectsInvalidResponses(t *testing.T) {
	tests:=[]struct{name string;payload string}{
		{"inactive", "{\"active\":false,\"iss\":\"https://issuer.example\",\"aud\":\"api\",\"sub\":\"u\",\"exp\":9999999999}"},
		{"wrong issuer", "{\"active\":true,\"iss\":\"https://evil.example\",\"aud\":\"api\",\"sub\":\"u\",\"exp\":9999999999}"},
		{"wrong audience", "{\"active\":true,\"iss\":\"https://issuer.example\",\"aud\":\"other\",\"sub\":\"u\",\"exp\":9999999999}"},
		{"missing expiry", "{\"active\":true,\"iss\":\"https://issuer.example\",\"aud\":\"api\",\"sub\":\"u\"}"},
		{"expired", "{\"active\":true,\"iss\":\"https://issuer.example\",\"aud\":\"api\",\"sub\":\"u\",\"exp\":1}"},
		{"missing identity", "{\"active\":true,\"iss\":\"https://issuer.example\",\"aud\":\"api\",\"exp\":9999999999}"},
		{"invalid json", "[]"},
		{"oversized", strings.Repeat("x",maxIntrospectionResponseBytes+1)},
	}
	for _,tt:=range tests {
		t.Run(tt.name,func(t *testing.T){
			server:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){_,_=w.Write([]byte(tt.payload))}))
			defer server.Close()
			i,err:=NewIntrospector(IntrospectionConfig{Endpoint:server.URL,Issuer:"https://issuer.example",Audience:"api",ClientID:"id",ClientSecret:"secret"})
			if err!=nil {t.Fatal(err)}
			if _,err:=i.Authenticate(context.Background(),"token");err==nil {t.Fatal("expected invalid introspection response to be rejected")}
		})
	}
}

func TestIntrospectorRejectsNonLoopbackHTTPAndRedirects(t *testing.T) {
	if _,err:=NewIntrospector(IntrospectionConfig{Endpoint:"http://example.com/introspect",Issuer:"https://issuer.example",Audience:"api",ClientID:"id",ClientSecret:"secret"});err==nil {
		t.Fatal("non-loopback HTTP endpoint must be rejected")
	}
	destinationHit:=false
	destination:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){destinationHit=true;_,_=w.Write([]byte("{\"active\":true}"))}))
	defer destination.Close()
	redirect:=httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Redirect(w,r,destination.URL,http.StatusFound)}))
	defer redirect.Close()
	i,err:=NewIntrospector(IntrospectionConfig{Endpoint:redirect.URL,Issuer:"https://issuer.example",Audience:"api",ClientID:"id",ClientSecret:"secret"})
	if err!=nil {t.Fatal(err)}
	if _,err:=i.Authenticate(context.Background(),"token");err==nil {t.Fatal("redirect response must be rejected")}
	if destinationHit {t.Fatal("introspection client followed redirect")}
}


func TestIntrospectorSeparatesInvalidTokenFromProviderFailures(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		want       error
	}{
		{
			name: "provider server error",
			status: http.StatusBadGateway,
			body: "upstream unavailable",
			want: ErrUnavailable,
		},
		{
			name: "introspection client rejected",
			status: http.StatusUnauthorized,
			body: "invalid introspection client credentials",
			want: ErrUnavailable,
		},
		{
			name: "malformed provider JSON",
			status: http.StatusOK,
			body: "{",
			want: ErrUnavailable,
		},
		{
			name: "oversized provider response",
			status: http.StatusOK,
			body: strings.Repeat("x", maxIntrospectionResponseBytes+1),
			want: ErrUnavailable,
		},
		{
			name: "inactive token",
			status: http.StatusOK,
			body: `{"active":false}`,
			want: ErrUnauthenticated,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			i, err := NewIntrospector(IntrospectionConfig{
				Endpoint: server.URL,
				Issuer: "https://issuer.example",
				Audience: "api",
				ClientID: "id",
				ClientSecret: "secret",
				Timeout: time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			_, err = i.Authenticate(context.Background(), "opaque-token")
			if !errors.Is(err, tt.want) {
				t.Fatalf("error=%v, want errors.Is(_, %v)", err, tt.want)
			}
		})
	}
}

func TestIntrospectorClassifiesProviderTimeoutAsUnavailable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		_, _ = w.Write([]byte(`{"active":false}`))
	}))
	defer server.Close()

	i, err := NewIntrospector(IntrospectionConfig{
		Endpoint: server.URL,
		Issuer: "https://issuer.example",
		Audience: "api",
		ClientID: "id",
		ClientSecret: "secret",
		Timeout: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = i.Authenticate(context.Background(), "opaque-token")
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("provider timeout error=%v, want ErrUnavailable", err)
	}
}
