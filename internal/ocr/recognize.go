package ocr

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxResponse = 16 << 20

type Reader struct {
	config Config
	key    string
	client *http.Client
}

func New(ctx context.Context, c Config) (*Reader, error) {
	if !c.Enabled {
		return nil, errors.New("OCR disabled")
	}
	r := &Reader{config: c}
	if c.Engine == "tesseract" {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "tesseract", "--list-langs")
		cmd.Dir = os.TempDir()
		langs, err := cmd.CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("OCR: tesseract --list-langs: %w", err)
		}
		for _, lang := range strings.Split(c.Languages, "+") {
			if !slices.Contains(strings.Fields(string(langs)), lang) {
				return nil, fmt.Errorf("OCR: missing Tesseract language %s", lang)
			}
		}
		return r, nil
	}
	key, err := c.key()
	if err != nil {
		return nil, err
	}
	r.key = key
	// Do not forward scans through a proxy or follow redirects to other services.
	r.client = &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return r, nil
}

func (r *Reader) Read(ctx context.Context, data []byte, mime string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var text string
	var err error
	if r.config.Engine == "tesseract" {
		cmd := exec.CommandContext(ctx, "tesseract", "stdin", "stdout", "-l", r.config.Languages)
		cmd.Dir = os.TempDir()
		cmd.Stdin = bytes.NewReader(data)
		var out []byte
		out, err = cmd.Output()
		text = string(out)
	} else {
		text, err = r.request(ctx, data, mime)
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if len(text) > 2<<20 || !utf8.ValidString(text) || strings.ContainsRune(text, 0) || !Readable(text) {
		return "", errors.New("no readable text returned, check this page")
	}
	return text, nil
}

// Readable accepts short headings, but rejects broken PDF text layers.
func Readable(s string) bool {
	good, bad := 0, 0
	for _, ch := range s {
		switch {
		case unicode.IsLetter(ch) || unicode.IsDigit(ch):
			good++
		case ch == utf8.RuneError || unicode.Is(unicode.Co, ch) || unicode.IsControl(ch) && !unicode.IsSpace(ch):
			bad++
		}
	}
	return good > 0 && bad*5 < good
}

func (r *Reader) request(ctx context.Context, data []byte, mime string) (string, error) {
	encoded := base64.StdEncoding.EncodeToString(data)
	// PaddleOCR's layout service owns the model and accepts one image per call.
	payload := map[string]any{"file": encoded, "fileType": 1, "visualize": false, "returnMarkdownImages": false}
	if r.config.Engine == "external" {
		payload = map[string]any{"model": r.config.ExternalModel, "document": map[string]string{"type": "image_url", "image_url": "data:" + mime + ";base64," + encoded}, "include_image_base64": false}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.config.URL(), bytes.NewReader(body))
	if err != nil {
		return "", errors.New("OCR: invalid service address")
	}
	req.Header.Set("Content-Type", "application/json")
	if r.key != "" {
		req.Header.Set("Authorization", "Bearer "+r.key)
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return "", errors.New("OCR: cannot connect to the configured service")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("OCR: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(raw) > maxResponse {
		return "", errors.New("OCR: incomplete or oversized response")
	}
	if r.config.Engine == "local" {
		var v struct {
			Code   int `json:"errorCode"`
			Result struct {
				Pages []struct {
					Markdown struct {
						Text string `json:"text"`
					} `json:"markdown"`
				} `json:"layoutParsingResults"`
			} `json:"result"`
		}
		if json.Unmarshal(raw, &v) != nil || v.Code != 0 || len(v.Result.Pages) != 1 {
			return "", errors.New("OCR: expected one PaddleOCR layout result")
		}
		return v.Result.Pages[0].Markdown.Text, nil
	}
	var v struct {
		Pages []struct {
			Markdown string `json:"markdown"`
		} `json:"pages"`
	}
	if json.Unmarshal(raw, &v) != nil || len(v.Pages) != 1 {
		return "", errors.New("OCR: expected one Markdown page")
	}
	return v.Pages[0].Markdown, nil
}
