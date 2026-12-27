package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"lentera/checkspec"
)

// client calls the CLI API of the app with the saved token.
type client struct {
	url   string
	token string
	http  *http.Client
}

func newClient(cfg Config) *client {
	return &client{url: strings.TrimRight(cfg.URL, "/"), token: cfg.Token, http: &http.Client{Timeout: 30 * time.Second}}
}

// user is the owner of the token.
type user struct {
	Name string `json:"name"`
}

// outcome is the answer of the app to a posted result.
type outcome struct {
	Passed    bool `json:"passed"`
	Completed bool `json:"completed"`
	XP        int  `json:"xp"`
}

func (c *client) user(ctx context.Context) (user, error) {
	var u user
	err := c.do(ctx, http.MethodGet, "/api/cli/user", nil, &u)
	return u, err
}

func (c *client) checks(ctx context.Context, course, lesson string) (checkspec.Lesson, error) {
	var l checkspec.Lesson
	err := c.do(ctx, http.MethodGet, lessonPath(course, lesson)+"/checks", nil, &l)
	return l, err
}

func (c *client) postResult(ctx context.Context, course, lesson string, result checkspec.Result) (outcome, error) {
	var o outcome
	err := c.do(ctx, http.MethodPost, lessonPath(course, lesson)+"/results", result, &o)
	return o, err
}

func lessonPath(course, lesson string) string {
	return "/api/cli/courses/" + url.PathEscape(course) + "/lessons/" + url.PathEscape(lesson)
}

func (c *client) do(ctx context.Context, method, path string, body, into any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.url+path, reader)
	if err != nil {
		return fmt.Errorf("the app URL %q is not valid: %w", c.url, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cannot reach %s. Start the app or check the URL: %w", c.url, errors.Unwrap(err))
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return fmt.Errorf("read the answer of the app: %w", err)
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return errors.New("the app does not accept the token. Make a new token in Settings and run lentera login again")
	case res.StatusCode == http.StatusNotFound:
		return errors.New("the app has no project lesson with this name. Copy the command from the lesson page")
	case res.StatusCode == http.StatusUnprocessableEntity:
		return fmt.Errorf("the app did not accept the result: %s", validationMessage(data))
	case res.StatusCode >= 300:
		return fmt.Errorf("the app answered %s", res.Status)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("the app answered with a body that is not JSON. Check the URL %s", c.url)
	}
	return nil
}

func validationMessage(data []byte) string {
	var body struct {
		Message string              `json:"message"`
		Errors  map[string][]string `json:"errors"`
	}
	if json.Unmarshal(data, &body) != nil {
		return strings.TrimSpace(string(data))
	}
	var messages []string
	for _, list := range body.Errors {
		messages = append(messages, list...)
	}
	sort.Strings(messages)
	if len(messages) == 0 {
		return body.Message
	}
	return strings.Join(messages, " ")
}
