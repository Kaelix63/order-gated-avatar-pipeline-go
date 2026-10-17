package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type order struct {
	UserID      string `json:"user_id"`
	Checkout    string `json:"checkout"`
	Fulfillment string `json:"fulfillment"`
	ReceiptID   string `json:"receipt_id"`
}

func (o order) eligible() bool {
	return o.UserID != "" && o.Checkout == "paid" && o.Fulfillment == "delivered" && o.ReceiptID != ""
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string { return e.Code + ": " + e.Message }

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    *apiError       `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type client struct {
	key  string
	base string
	http *http.Client
}

func (c *client) call(ctx context.Context, method, path, contentType string, body []byte, requestID string) (json.RawMessage, error) {
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.base, "/")+path, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.key)
		req.Header.Set("Content-Type", contentType)
		req.Header.Set("Idempotency-Key", requestID)
		res, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		var env envelope
		decodeErr := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&env)
		res.Body.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf("decode response: %w", decodeErr)
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < 3 {
			delay := time.Duration(1<<attempt) * time.Second
			if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && seconds >= 0 {
				delay = time.Duration(seconds) * time.Second
			}
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
			continue
		}
		if !env.OK {
			if env.Error != nil {
				return nil, env.Error
			}
			return nil, fmt.Errorf("request rejected (%d)", res.StatusCode)
		}
		if res.StatusCode >= 500 {
			return nil, fmt.Errorf("upstream status %d", res.StatusCode)
		}
		return env.Data, nil
	}
	return nil, errors.New("retry limit reached")
}

func imageRef(raw json.RawMessage) (string, error) {
	var data struct {
		Image string `json:"image"`
		URL   string `json:"url"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return "", err
	}
	if data.Image != "" {
		return data.Image, nil
	}
	if data.URL != "" {
		return data.URL, nil
	}
	return "", errors.New("image reference missing from response")
}

func (c *client) jsonCall(ctx context.Context, path string, payload any, id string) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	raw, err := c.call(ctx, http.MethodPost, path, "application/json", body, id)
	if err != nil {
		return "", err
	}
	return imageRef(raw)
}

type pipeline struct{ client *client }

func (p *pipeline) handleAvatar(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		http.Error(w, "invalid form", 400)
		return
	}
	var o order
	if err := json.Unmarshal([]byte(r.FormValue("order")), &o); err != nil {
		http.Error(w, "invalid order", 400)
		return
	}
	orderID := r.PathValue("order_id")
	if orderID == "" || !o.eligible() {
		http.Error(w, "order must be paid, delivered, and receipted", 409)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "file required", 400)
		return
	}
	defer file.Close()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreateFormFile("file", header.Filename)
	if err != nil {
		http.Error(w, "upload form error", 500)
		return
	}
	if _, err = io.Copy(part, io.LimitReader(file, 8<<20)); err != nil {
		http.Error(w, "read error", 500)
		return
	}
	if err = form.WriteField("filename", header.Filename); err != nil {
		http.Error(w, "upload form error", 500)
		return
	}
	if err = form.Close(); err != nil {
		http.Error(w, "upload form error", 500)
		return
	}
	id := orderID + ":" + o.UserID + ":" + o.ReceiptID
	raw, err := p.client.call(r.Context(), http.MethodPost, "/v1/image/upload", form.FormDataContentType(), buf.Bytes(), id+":upload")
	if err != nil {
		pipelineError(w, err)
		return
	}
	image, err := imageRef(raw)
	if err != nil {
		pipelineError(w, err)
		return
	}
	image, err = p.client.jsonCall(r.Context(), "/v1/image/smart_crop", map[string]any{"image": image, "aspect": "1:1"}, id+":crop")
	if err != nil {
		pipelineError(w, err)
		return
	}
	image, err = p.client.jsonCall(r.Context(), "/v1/image/resize", map[string]any{"image": image, "width": 256, "height": 256, "fit": "cover", "format": "webp", "store": true}, id+":resize")
	if err != nil {
		pipelineError(w, err)
		return
	}
	body, _ := json.Marshal(map[string]any{"user_id": o.UserID, "metadata": map[string]string{"avatar": image}})
	_, err = p.client.call(r.Context(), http.MethodPatch, "/v1/auth/user/update/"+url.PathEscape(o.UserID), "application/json", body, id+":user")
	if err != nil {
		pipelineError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"order_id": orderID, "receipt_id": o.ReceiptID, "avatar": image, "status": "ready"})
}

func pipelineError(w http.ResponseWriter, err error) {
	var api *apiError
	if errors.As(err, &api) {
		http.Error(w, api.Error(), http.StatusUnprocessableEntity)
		return
	}
	http.Error(w, "avatar processing failed", http.StatusBadGateway)
}
