package main

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func avatarRequest(t *testing.T, checkout string) *http.Request {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	m.WriteField("order", `{"user_id":"u1","checkout":"`+checkout+`","fulfillment":"delivered","receipt_id":"r1"}`)
	f, err := m.CreateFormFile("file", "avatar.png")
	if err != nil {
		t.Fatal(err)
	}
	f.Write([]byte("image bytes"))
	m.Close()
	r := httptest.NewRequest(http.MethodPost, "/orders/o1/avatar", &b)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.SetPathValue("order_id", "o1")
	return r
}

func TestAvatarOrderDecision(t *testing.T) {
	for _, tc := range []struct {
		checkout string
		status   int
		calls    int
	}{
		{"pending", 409, 0}, {"paid", 200, 4},
	} {
		t.Run(tc.checkout, func(t *testing.T) {
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				paths := []string{"/v1/image/upload", "/v1/image/smart_crop", "/v1/image/resize", "/v1/auth/user/update/u1"}
				methods := []string{"POST", "POST", "POST", "PATCH"}
				if calls > len(paths) || r.URL.Path != paths[calls-1] || r.Method != methods[calls-1] {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Idempotency-Key") == "" {
					t.Error("missing shared credential or request ID")
				}
				if calls == 4 {
					var payload struct {
						UserID   string            `json:"user_id"`
						Metadata map[string]string `json:"metadata"`
					}
					json.NewDecoder(r.Body).Decode(&payload)
					if payload.UserID != "u1" {
						t.Errorf("user_id: %q", payload.UserID)
					}
					if payload.Metadata["avatar"] != "optimized" {
						t.Errorf("avatar: %v", payload.Metadata)
					}
				}
				io.WriteString(w, `{"ok":true,"data":{"image":"optimized"},"metadata":{}}`)
			}))
			defer upstream.Close()
			p := &pipeline{client: &client{key: "test-key", base: upstream.URL, http: upstream.Client()}}
			w := httptest.NewRecorder()
			p.handleAvatar(w, avatarRequest(t, tc.checkout))
			if w.Code != tc.status || calls != tc.calls {
				t.Fatalf("status=%d calls=%d body=%s", w.Code, calls, w.Body.String())
			}
			if tc.status == 200 && !strings.Contains(w.Body.String(), `"status":"ready"`) {
				t.Fatal(w.Body.String())
			}
		})
	}
}

func TestBusinessRejection(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(422)
		io.WriteString(w, `{"ok":false,"error":{"code":"INVALID_ARGUMENT","message":"invalid image"},"metadata":{}}`)
	}))
	defer upstream.Close()
	p := &pipeline{client: &client{key: "test-key", base: upstream.URL, http: upstream.Client()}}
	w := httptest.NewRecorder()
	p.handleAvatar(w, avatarRequest(t, "paid"))
	if w.Code != 422 || !strings.Contains(w.Body.String(), "invalid image") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}
