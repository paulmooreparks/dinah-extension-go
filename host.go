package extension

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Source struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}
type Workspace struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Path    string   `json:"path"`
	Sources []Source `json:"sources"`
}
type Scope struct {
	URL       string    `json:"url"`
	Token     string    `json:"token"`
	Workspace Workspace `json:"workspace"`
}
type Host struct {
	Scope  Scope
	Client *http.Client
}
type HostRequest struct {
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input"`
}
type HostResponse struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}
type RunInput struct {
	Program        string   `json:"program"`
	Args           []string `json:"args"`
	Cwd            string   `json:"cwd"`
	Stdin          string   `json:"stdin,omitempty"`
	Explanation    string   `json:"explanation"`
	TimeoutSeconds int      `json:"timeoutSeconds,omitempty"`
}
type RunResult struct {
	Stdout       string `json:"stdout"`
	Stderr       string `json:"stderr"`
	ExitCode     int    `json:"exitCode"`
	Truncated    bool   `json:"truncated"`
	Milliseconds int64  `json:"milliseconds"`
}
type FileInput struct {
	Path           string `json:"path"`
	Text           string `json:"text,omitempty"`
	ExpectedSHA256 string `json:"expectedSha256,omitempty"`
}
type FileResult struct {
	Text   string `json:"text"`
	SHA256 string `json:"sha256"`
}
type TerminalInput struct {
	Cwd     string   `json:"cwd"`
	Program string   `json:"program"`
	Args    []string `json:"args"`
}

func (h *Host) Call(ctx context.Context, tool string, input, output any) error {
	u, err := url.Parse(h.Scope.URL)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || h.Scope.Token == "" {
		return errors.New("invalid host scope")
	}
	data, err := json.Marshal(input)
	if err != nil {
		return err
	}
	body, err := json.Marshal(HostRequest{Tool: tool, Input: data})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", u.String(), bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.Scope.Token)
	req.Header.Set("Content-Type", "application/json")
	client := h.Client
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("host redirects are not allowed") }}
	}
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	var result HostResponse
	if err = json.NewDecoder(io.LimitReader(response.Body, 10<<20)).Decode(&result); err != nil {
		return fmt.Errorf("host %s response: %w", tool, err)
	}
	if result.Error != "" {
		return errors.New(result.Error)
	}
	if response.StatusCode != 200 {
		return fmt.Errorf("host %s returned HTTP %d", tool, response.StatusCode)
	}
	if output != nil {
		return json.Unmarshal(result.Result, output)
	}
	return nil
}
func (h *Host) Run(ctx context.Context, in RunInput) (RunResult, error) {
	var out RunResult
	err := h.Call(ctx, "host.run", in, &out)
	return out, err
}

// Model is one of the person's configured models that can answer as a player
// (host.models).
type Model struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Name     string `json:"name"`
	// Unit is what the provider's costs are counted in, such as tokens.
	Unit string `json:"unit"`
	// Local says the model runs on this computer, so nothing leaves it.
	Local bool `json:"local"`
}

// AskInput asks one model for an answer as a player (host.ask).
type AskInput struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	System   string `json:"system"`
	Input    string `json:"input"`
	// JSON asks for an answer in JSON only.
	JSON bool `json:"json,omitempty"`
	// MaxTokens bounds the answer; zero leaves the host's default.
	MaxTokens int `json:"maxTokens,omitempty"`
}

// Cost is what a call used, in the provider's unit. Unknown says the provider
// did not report it.
type Cost struct {
	Unit    string `json:"unit"`
	In      int    `json:"in"`
	Out     int    `json:"out"`
	Unknown bool   `json:"unknown,omitempty"`
}

// AskResult is a model's answer and what it cost. Error is set, with Cost,
// when the call failed after spending, so a failed call is still counted.
type AskResult struct {
	Text     string `json:"text"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Cost     Cost   `json:"cost"`
	Error    string `json:"error,omitempty"`
}

// DataInput is one operation on the extension's private data (host.data):
// read, write, list or delete. Name is a document's name; Document is the
// JSON written by write.
type DataInput struct {
	Op       string          `json:"op"`
	Name     string          `json:"name,omitempty"`
	Document json.RawMessage `json:"document,omitempty"`
}

// DataResult is a document read, or the names listed.
type DataResult struct {
	Document json.RawMessage `json:"document,omitempty"`
	Names    []string        `json:"names,omitempty"`
	Found    bool            `json:"found"`
}

// Models lists the person's configured models that can answer as a player.
func (h *Host) Models(ctx context.Context) ([]Model, error) {
	var out []Model
	err := h.Call(ctx, "host.models", struct{}{}, &out)
	return out, err
}

// Ask asks one model for an answer as a player. It waits as long as ctx
// allows, so a seat's whole clock fits. A call that failed after spending
// returns its result, cost included, with the error.
func (h *Host) Ask(ctx context.Context, in AskInput) (AskResult, error) {
	var out AskResult
	host := *h
	if host.Client == nil {
		// The action's context bounds the call; the default client's own
		// limit would end a seat's clock early.
		host.Client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("host redirects are not allowed") }}
	}
	err := host.Call(ctx, "host.ask", in, &out)
	if err == nil && out.Error != "" {
		err = errors.New(out.Error)
	}
	return out, err
}

// ReadData reads a document of the extension's private data; found is false
// when there is none by that name.
func (h *Host) ReadData(ctx context.Context, name string) (document json.RawMessage, found bool, err error) {
	var out DataResult
	err = h.Call(ctx, "host.data", DataInput{Op: "read", Name: name}, &out)
	return out.Document, out.Found, err
}

// WriteData writes a JSON document to the extension's private data.
func (h *Host) WriteData(ctx context.Context, name string, document json.RawMessage) error {
	return h.Call(ctx, "host.data", DataInput{Op: "write", Name: name, Document: document}, nil)
}

// ListData lists the names of the extension's private documents.
func (h *Host) ListData(ctx context.Context) ([]string, error) {
	var out DataResult
	err := h.Call(ctx, "host.data", DataInput{Op: "list"}, &out)
	return out.Names, err
}

// DeleteData deletes a document of the extension's private data; deleting one
// that does not exist is not an error.
func (h *Host) DeleteData(ctx context.Context, name string) error {
	return h.Call(ctx, "host.data", DataInput{Op: "delete", Name: name}, nil)
}
