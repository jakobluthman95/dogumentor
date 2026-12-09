// Package github talks to the GitHub API with GITHUB_TOKEN when it is set,
// and through the gh CLI otherwise.
package github

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/jakobluthman95/dogumentor/internal/gitx"
)

var httpClient = &http.Client{Timeout: 60 * time.Second}

// Token is GITHUB_TOKEN, or "" when gh should be used.
func Token() string { return os.Getenv("GITHUB_TOKEN") }

// BackendName says how GitHub is reached, for messages.
func BackendName() string {
	if Token() != "" {
		return "GitHub API (GITHUB_TOKEN)"
	}
	return "gh CLI (gh auth login)"
}

// REST calls the API with GITHUB_TOKEN. Callers that also support gh use API.
func REST(method, path string, body []byte) ([]byte, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, "https://api.github.com/"+path, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+Token())
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("github %s %s: %w", method, path, err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(out, &e)
		return nil, fmt.Errorf("github %s %s: %s (HTTP %d)", method, path, e.Message, res.StatusCode)
	}
	return out, nil
}

// API calls the REST API with the token, or with gh api when there is none.
func API(method, path string, body []byte) ([]byte, error) {
	if Token() != "" {
		return REST(method, path, body)
	}
	args := []string{"api", "-X", method, path}
	if body != nil {
		args = append(args, "--input", "-")
	}
	out, err := gitx.GH(body, args...)
	if err != nil {
		return nil, fmt.Errorf("gh api %s %s: %w", method, path, err)
	}
	return out, nil
}

// GraphQL runs a query and decodes its data into out.
func GraphQL(query string, variables map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return err
	}
	raw, err := API(http.MethodPost, "graphql", body)
	if err != nil {
		return err
	}
	var res struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	if len(res.Errors) > 0 {
		return errors.New("github graphql: " + res.Errors[0].Message)
	}
	return json.Unmarshal(res.Data, out)
}
