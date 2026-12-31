package boxd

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
	"os"
	"strings"
)

type testLogger interface {
	Log(args ...any)
}

type dockerClient struct {
	http    *http.Client
	baseURL string
	host    string
}

type createBody struct {
	Image       string            `json:"Image"`
	Env         []string          `json:"Env,omitempty"`
	Cmd         []string          `json:"Cmd,omitempty"`
	Labels      map[string]string `json:"Labels"`
	HostConfig  hostConfig        `json:"HostConfig"`
	Healthcheck *healthCheck      `json:"Healthcheck,omitempty"`
}

type healthCheck struct {
	Test     []string `json:"Test"`
	Interval int64    `json:"Interval"`
	Timeout  int64    `json:"Timeout"`
	Retries  int      `json:"Retries"`
}

func newHealthCheck(hc HealthCheck) *healthCheck {
	return &healthCheck{
		Test:     hc.Test,
		Interval: hc.Interval.Nanoseconds(),
		Timeout:  hc.Timeout.Nanoseconds(),
		Retries:  hc.Retries,
	}
}

type hostConfig struct {
	PortBindings map[string][]portBinding `json:"PortBindings"`
	Tmpfs        map[string]string        `json:"Tmpfs,omitempty"`
}

type portBinding struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

type createResponse struct {
	ID string `json:"Id"`
}

type inspectResponse struct {
	ID    string `json:"Id"`
	State struct {
		Status string `json:"Status"`
		Health struct {
			Status string `json:"Status"`
		} `json:"Health"`
	} `json:"State"`
	NetworkSettings struct {
		Ports map[string][]struct {
			HostPort string `json:"HostPort"`
		} `json:"Ports"`
	} `json:"NetworkSettings"`
}

const (
	defaultSocketPath = "/var/run/docker.sock"
	defaultBaseURL    = "http://docker"
)

func newDockerClient() *dockerClient {
	socketPath := defaultSocketPath
	baseURL := defaultBaseURL

	if host := os.Getenv("DOCKER_HOST"); host != "" {
		switch {
		case strings.HasPrefix(host, "unix://"):
			socketPath = strings.TrimPrefix(host, "unix://")
		case strings.HasPrefix(host, "tcp://"):
			addr := strings.TrimPrefix(host, "tcp://")
			hostname, _, _ := strings.Cut(addr, ":")
			return &dockerClient{
				http:    &http.Client{},
				baseURL: "http://" + addr,
				host:    hostname,
			}
		}
	}

	return &dockerClient{
		baseURL: baseURL,
		host:    "localhost",
		http: &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return net.Dial("unix", socketPath)
				},
			},
		},
	}
}

// Start's error wraps one of these when it couldn't connect to Docker.
var (
	ErrNoDocker     = errors.New("boxd: can't reach Docker")
	ErrNoPermission = errors.New("boxd: no permission to use Docker")
)

// statusError is an error Docker answered with.
type statusError struct {
	error
	status int
}

func isStatus(err error, status int) bool {
	e, ok := errors.AsType[statusError](err)
	return ok && e.status == status
}

func (d *dockerClient) doRaw(ctx context.Context, method, path, contentType string, body io.Reader) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, d.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := d.http.Do(req)
	if e, ok := errors.AsType[*net.OpError](err); ok && e.Op == "dial" {
		if errors.Is(err, os.ErrPermission) {
			return nil, fmt.Errorf("%w: %w", ErrNoPermission, err)
		}
		return nil, fmt.Errorf("%w: %w", ErrNoDocker, err)
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return nil, statusError{fmt.Errorf("boxd: %s %s -> %d: %s", method, path, resp.StatusCode, b), resp.StatusCode}
	}
	return resp, nil
}

func (d *dockerClient) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var r io.Reader
	var ct string
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
		ct = "application/json"
	}
	return d.doRaw(ctx, method, path, ct, r)
}

func (d *dockerClient) hasImage(ctx context.Context, image string) bool {
	resp, err := d.do(ctx, http.MethodGet, "/images/"+image+"/json", nil)
	if err != nil {
		return false // if it's not just missing, the pull fails too and says why
	}
	_ = resp.Body.Close()
	return true
}

func (d *dockerClient) pull(ctx context.Context, image string) error {
	name := image[strings.LastIndex(image, "/")+1:] // the registry before it can have a port
	if !strings.ContainsAny(name, ":@") {
		image += ":latest" // without a tag, Docker's API pulls all of them
	}
	resp, err := d.do(ctx, http.MethodPost, "/images/create?fromImage="+url.QueryEscape(image), nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	// Docker answers 200 before it pulls, and sends what goes wrong after that
	// as a message.
	dec := json.NewDecoder(resp.Body)
	for {
		var msg struct {
			Error string `json:"error"`
		}
		err := dec.Decode(&msg)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if msg.Error != "" {
			return fmt.Errorf("boxd: pull error: %s", msg.Error)
		}
	}
}

func (d *dockerClient) create(ctx context.Context, platform, name string, body createBody) (string, error) {
	resp, err := d.do(ctx, http.MethodPost, "/containers/create?platform="+platform+"&name="+name, body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result createResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	return result.ID, nil
}

func (d *dockerClient) start(ctx context.Context, id string) error {
	resp, err := d.do(ctx, http.MethodPost, "/containers/"+id+"/start", nil)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

func (d *dockerClient) inspect(ctx context.Context, id string) (inspectResponse, error) {
	resp, err := d.do(ctx, http.MethodGet, "/containers/"+id+"/json", nil)
	if err != nil {
		return inspectResponse{}, err
	}
	defer resp.Body.Close()

	var result inspectResponse
	return result, json.NewDecoder(resp.Body).Decode(&result)
}

func (d *dockerClient) logs(ctx context.Context, id string) (io.ReadCloser, error) {
	resp, err := d.do(ctx, http.MethodGet, "/containers/"+id+"/logs?follow=true&stdout=1&stderr=1&timestamps=0", nil)
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

func (d *dockerClient) build(ctx context.Context, tar io.Reader, dockerfile string, noCache bool, logOutput bool, platform string, t testLogger) (string, error) {
	path := "/build?dockerfile=" + dockerfile + "&rm=true&platform=" + platform
	// The label makes it an image of boxd's own, even if you built the same
	// Dockerfile yourself, so that removing it never removes yours.
	path += "&labels=" + url.QueryEscape(`{"boxd":""}`)
	if noCache {
		path += "&nocache=1"
	}

	resp, err := d.doRaw(ctx, http.MethodPost, path, "application/x-tar", tar)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var imageID string
	dec := json.NewDecoder(resp.Body)
	for {
		var msg struct {
			Stream string `json:"stream"`
			Error  string `json:"error"`
		}
		if err := dec.Decode(&msg); err != nil {
			break
		}
		if msg.Error != "" {
			return "", fmt.Errorf("boxd: build error: %s", msg.Error)
		}
		if logOutput && strings.TrimSpace(msg.Stream) != "" {
			t.Log("[build]", strings.TrimRight(msg.Stream, "\n"))
		}
		if after, ok := strings.CutPrefix(msg.Stream, "Successfully built "); ok {
			imageID = strings.TrimSpace(after)
		}
	}
	if imageID == "" {
		return "", fmt.Errorf("boxd: build did not produce an image ID")
	}
	return imageID, nil
}

func (d *dockerClient) remove(ctx context.Context, id string) error {
	resp, err := d.do(ctx, http.MethodDelete, "/containers/"+id+"?force=true&v=true", nil)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}

func (d *dockerClient) removeImage(ctx context.Context, id string) error {
	resp, err := d.do(ctx, http.MethodDelete, "/images/"+id+"?force=true", nil)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.Body.Close()
}
