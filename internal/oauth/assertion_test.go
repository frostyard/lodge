package oauth

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ory/fosite"
)

type unreachedProvider struct {
	fosite.OAuth2Provider
	t *testing.T
}

func (p unreachedProvider) NewAccessRequest(context.Context, *http.Request, fosite.Session) (fosite.AccessRequester, error) {
	p.t.Fatal("request reached fosite's token handler")
	return nil, nil
}

func (p unreachedProvider) NewRevocationRequest(context.Context, *http.Request) error {
	p.t.Fatal("request reached fosite's revocation handler")
	return nil
}

func TestPublicClientEndpointsRejectAssertionFields(t *testing.T) {
	for _, route := range []string{RouteToken, RouteRevoke} {
		for _, encoding := range []string{"urlencoded", "multipart"} {
			for _, field := range []string{"client_assertion", "client_assertion_type"} {
				t.Run(route+"/"+encoding+"/"+field, func(t *testing.T) {
					form := url.Values{field: {""}, "client_id": {"public-client"}}
					body, contentType := publicClientTestBody(t, encoding, form)
					assertPublicClientRefusal(t, route, body, contentType, "client assertions are not supported")
				})
			}
			t.Run(route+"/"+encoding+"/oversized", func(t *testing.T) {
				form := url.Values{"padding": {strings.Repeat("x", MaxBody+1)}}
				body, contentType := publicClientTestBody(t, encoding, form)
				assertPublicClientRefusal(t, route, body, contentType, "the request cannot be read")
			})
		}
	}
	for _, encoding := range []string{"urlencoded", "multipart"} {
		t.Run(encoding+"/foreign-resource", func(t *testing.T) {
			body, contentType := publicClientTestBody(t, encoding, url.Values{"resource": {"https://elsewhere.example"}})
			assertPublicClientRefusal(t, RouteToken, body, contentType, "the resource parameter is not lodge's")
		})
	}
}

func publicClientTestBody(t *testing.T, encoding string, form url.Values) (io.Reader, string) {
	t.Helper()
	if encoding == "urlencoded" {
		return strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name, values := range form {
		for _, value := range values {
			if err := writer.WriteField(name, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}

func assertPublicClientRefusal(t *testing.T, route string, body io.Reader, contentType, description string) {
	t.Helper()
	server := &Server{
		issuer:   func() string { return "https://lodge.example" },
		provider: unreachedProvider{t: t},
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/oauth/"+route, body)
	r.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	server.ServeOAuth(w, r, route)

	var out oauthError
	if err := jsonUnmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("invalid OAuth JSON: %v (%s)", err, w.Body)
	}
	if w.Code != http.StatusBadRequest || out.Error != "invalid_request" || out.ErrorDescription != description {
		t.Errorf("got %d %s, want 400 invalid_request with description %q", w.Code, w.Body, description)
	}
}
