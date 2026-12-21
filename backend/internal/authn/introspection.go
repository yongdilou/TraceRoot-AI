package authn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidConfig = errors.New("invalid token introspection configuration")
	ErrUnauthenticated = errors.New("access token is not valid")
	ErrUnavailable = errors.New("token introspection service is unavailable")
)

const maxIntrospectionResponseBytes = 32 << 10
const maxBearerTokenBytes = 8 << 10

type Principal struct {
	Subject   string
	Issuer    string
	ClientID  string
	Scopes    []string
	ExpiresAt time.Time
}

type Authenticator interface {
	Authenticate(context.Context, string) (Principal, error)
}

type IntrospectionConfig struct {
	Endpoint     string
	Issuer       string
	Audience     string
	ClientID     string
	ClientSecret string
	Timeout      time.Duration
}

type Introspector struct {
	endpoint     string
	issuer       string
	audience     string
	clientID     string
	clientSecret string
	httpClient   *http.Client
	now          func() time.Time
}

func NewIntrospector(cfg IntrospectionConfig) (*Introspector, error) {
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.Issuer = strings.TrimSpace(cfg.Issuer)
	cfg.Audience = strings.TrimSpace(cfg.Audience)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	if cfg.Endpoint == "" || cfg.Issuer == "" || cfg.Audience == "" ||
		cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, ErrInvalidConfig
	}
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil || endpoint.Host == "" || endpoint.User != nil ||
		endpoint.Fragment != "" || endpoint.RawQuery != "" ||
		!validIntrospectionScheme(endpoint) {
		return nil, fmt.Errorf("%w: endpoint must be HTTPS (or loopback HTTP for local development)", ErrInvalidConfig)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 3 * time.Second
	}
	if cfg.Timeout > 10*time.Second {
		return nil, fmt.Errorf("%w: timeout cannot exceed ten seconds", ErrInvalidConfig)
	}

	client := &http.Client{
		Timeout: cfg.Timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &Introspector{
		endpoint: cfg.Endpoint, issuer: cfg.Issuer, audience: cfg.Audience,
		clientID: cfg.ClientID, clientSecret: cfg.ClientSecret,
		httpClient: client, now: time.Now,
	}, nil
}

func validIntrospectionScheme(endpoint *url.URL) bool {
	if endpoint.Scheme == "https" {
		return true
	}
	if endpoint.Scheme != "http" {
		return false
	}
	host := strings.Trim(endpoint.Hostname(), "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type introspectionResponse struct {
	Active    bool            `json:"active"`
	Subject   string          `json:"sub"`
	Issuer    string          `json:"iss"`
	Audience  json.RawMessage `json:"aud"`
	ClientID  string          `json:"client_id"`
	Scope     string          `json:"scope"`
	ExpiresAt json.Number     `json:"exp"`
	NotBefore json.Number     `json:"nbf"`
	IssuedAt  json.Number     `json:"iat"`
}

func (i *Introspector) Authenticate(ctx context.Context, token string) (Principal, error) {
	if i == nil || i.httpClient == nil {
		return Principal{}, ErrUnavailable
	}
	if token == "" || len(token) > maxBearerTokenBytes ||
		strings.ContainsAny(token, " \t\r\n") {
		return Principal{}, ErrUnauthenticated
	}

	form := url.Values{}
	form.Set("token", token)
	form.Set("token_type_hint", "access_token")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Principal{}, fmt.Errorf("%w: request could not be created", ErrUnavailable)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	req.SetBasicAuth(i.clientID, i.clientSecret)

	resp, err := i.httpClient.Do(req)
	if err != nil {
		return Principal{}, fmt.Errorf("%w: provider request failed", ErrUnavailable)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// A non-200 response describes the introspection service/client configuration,
		// not whether the caller's bearer token is valid.
		return Principal{}, fmt.Errorf("%w: provider returned HTTP %d", ErrUnavailable, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxIntrospectionResponseBytes+1))
	if err != nil || len(body) > maxIntrospectionResponseBytes {
		return Principal{}, fmt.Errorf("%w: provider response could not be read within the size limit", ErrUnavailable)
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var data introspectionResponse
	if err := decoder.Decode(&data); err != nil {
		return Principal{}, fmt.Errorf("%w: provider returned invalid JSON", ErrUnavailable)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return Principal{}, fmt.Errorf("%w: provider returned trailing response data", ErrUnavailable)
	}
	if !data.Active || data.Issuer != i.issuer {
		return Principal{}, ErrUnauthenticated
	}
	audiences, err := parseAudiences(data.Audience)
	if err != nil || !contains(audiences, i.audience) {
		return Principal{}, ErrUnauthenticated
	}
	exp, err := parseUnixClaim(data.ExpiresAt, true)
	if err != nil || !exp.After(i.now()) {
		return Principal{}, ErrUnauthenticated
	}
	if data.NotBefore != "" {
		nbf, err := parseUnixClaim(data.NotBefore, false)
		if err != nil || nbf.After(i.now().Add(30*time.Second)) {
			return Principal{}, ErrUnauthenticated
		}
	}
	if data.IssuedAt != "" {
		iat, err := parseUnixClaim(data.IssuedAt, false)
		if err != nil || iat.After(i.now().Add(30*time.Second)) {
			return Principal{}, ErrUnauthenticated
		}
	}

	subject := strings.TrimSpace(data.Subject)
	clientID := strings.TrimSpace(data.ClientID)
	if subject == "" {
		if clientID == "" || len(clientID) > 256 {
			return Principal{}, ErrUnauthenticated
		}
		subject = "client:" + clientID
	}
	if len(subject) > 256 || strings.ContainsAny(subject, "\r\n\x00") {
		return Principal{}, ErrUnauthenticated
	}

	return Principal{
		Subject: subject, Issuer: data.Issuer, ClientID: clientID,
		Scopes: strings.Fields(data.Scope), ExpiresAt: exp,
	}, nil
}

func parseAudiences(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, errors.New("audience is missing")
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if single == "" {
			return nil, errors.New("audience is empty")
		}
		return []string{single}, nil
	}
	var multiple []string
	if err := json.Unmarshal(raw, &multiple); err != nil || len(multiple) == 0 {
		return nil, errors.New("invalid audience")
	}
	return multiple, nil
}

func parseUnixClaim(number json.Number, required bool) (time.Time, error) {
	if number == "" {
		if required {
			return time.Time{}, errors.New("required timestamp is missing")
		}
		return time.Time{}, nil
	}
	seconds, err := strconv.ParseInt(number.String(), 10, 64)
	if err != nil || seconds <= 0 {
		return time.Time{}, errors.New("invalid timestamp")
	}
	return time.Unix(seconds, 0), nil
}

func contains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
