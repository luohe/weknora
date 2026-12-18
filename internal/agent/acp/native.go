package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/Tencent/WeKnora/internal/agent/operations"
	"github.com/Tencent/WeKnora/internal/types"
)

type promptContextKey struct{}

// IsNativePrompt identifies a prompt created by the ACP bridge, never by a
// client-supplied header or request field.
func IsNativePrompt(ctx context.Context) bool {
	marked, _ := ctx.Value(promptContextKey{}).(bool)
	return marked
}

type bridge struct {
	router   http.Handler
	dispatch *operations.HandlerDispatcher
}

func (b bridge) call(ctx context.Context, id identity, method, path string, payload any) (*operations.Response, error) {
	var body []byte
	if payload != nil {
		body, _ = json.Marshal(payload)
	}
	return b.dispatch.Dispatch(ctx, operations.Identity{UserID: id.user, TenantID: id.tenant, Language: id.language}, operations.Call{
		Method: method, Path: path, Body: body,
	})
}

func (b bridge) prompt(ctx context.Context, id identity, session string, body []byte) (*http.Response, error) {
	// As with agent operations, native auth revalidates the web user and the
	// resolved workspace when the router receives the in-process request.
	ctx = types.WithInternalDispatch(ctx, types.InternalDispatch{UserID: id.user, TenantID: id.tenant})
	ctx = context.WithValue(ctx, promptContextKey{}, true)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/agent-chat/"+session, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.RemoteAddr = "192.0.2.1:0"
	req.Header.Set("Accept-Language", id.language)
	req.Header.Set("Content-Type", "application/json")

	reader, writer := io.Pipe()
	w := &streamWriter{header: make(http.Header), ready: make(chan *http.Response, 1), body: reader, writer: writer}
	go func() {
		defer writer.Close()
		b.router.ServeHTTP(w, req)
		w.WriteHeader(http.StatusOK)
	}()
	select {
	case response := <-w.ready:
		return response, nil
	case <-ctx.Done():
		reader.Close()
		return nil, ctx.Err()
	}
}

type streamWriter struct {
	header http.Header
	ready  chan *http.Response
	body   io.ReadCloser
	writer io.Writer
	wrote  bool
}

func (w *streamWriter) Header() http.Header { return w.header }
func (w *streamWriter) WriteHeader(status int) {
	if !w.wrote {
		w.wrote = true
		w.ready <- &http.Response{Header: w.header.Clone(), StatusCode: status, Body: w.body}
	}
}
func (w *streamWriter) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.writer.Write(p)
}
func (w *streamWriter) Flush() { w.WriteHeader(http.StatusOK) }

func nativeFailure(status int, body []byte) *rpcError {
	e := &rpcError{Code: -32000, Message: "Native Agent request failed"}
	if status >= 400 && status < 500 {
		var envelope struct {
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		_ = json.Unmarshal(body, &envelope)
		if envelope.Message != "" {
			e.Message = envelope.Message
		} else if envelope.Error != "" {
			e.Message = envelope.Error
		}
	}
	e.Data = map[string]any{"status": status}
	return e
}

func createdSession(resp *operations.Response) (string, error) {
	var envelope struct {
		Data struct{ ID string } `json:"data"`
	}
	if err := json.Unmarshal(resp.Body, &envelope); err != nil || !validID(envelope.Data.ID) {
		return "", errors.New("missing native session ID")
	}
	return envelope.Data.ID, nil
}
