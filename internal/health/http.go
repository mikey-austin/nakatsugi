package health

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha1"
	"fmt"
	"hash"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/mikey-austin/nakatsugi/internal/core"
)

type HttpChecker struct {
	verifier   CheckVerifier
	reqBuilder CheckRequestBuilder
	client     *http.Client
	timeout    time.Duration
	port       uint16
}

func NewHttpChecker(
	client *http.Client,
	timeout time.Duration,
	port uint16,
	verifier CheckVerifier,
	reqBuilder CheckRequestBuilder) *HttpChecker {

	return &HttpChecker{
		verifier:   verifier,
		reqBuilder: reqBuilder,
		client:     client,
		timeout:    timeout,
		port:       port,
	}
}

func (h *HttpChecker) CheckHealth(addr net.IP) *CheckResult {
	ctx, cancel := context.WithTimeout(context.Background(), h.timeout)
	defer cancel()
	req, err := h.reqBuilder.NewRequest(ctx, addr, h.port)
	if err != nil {
		return NewUnknownCheckResult(err)
	}

	resp, err := h.client.Do(req)
	if e, ok := err.(*url.Error); ok {
		if e.Timeout() {
			return NewTimeoutCheckResult(e)
		}
		return NewErrorCheckResult(e)
	}

	return h.verifier.Verify(resp)
}

type httpHost struct {
	scheme   string
	path     string
	hostname string
	verify   func(*http.Response) (*CheckResult, error)
}

func newHttpHost(table *core.Table) (*httpHost, error) {
	var h httpHost
	var base *core.CheckHttpBase

	if c, ok := table.Check().(core.CheckHttpCode); ok {
		base = &c.CheckHttpBase
		h.verify = func(resp *http.Response) (*CheckResult, error) {
			return h.verifyByCode(int(c.Code()), resp)
		}
	} else if c, ok := table.Check().(core.CheckHttpDigest); ok {
		base = &c.CheckHttpBase
		expected := c.Digest()
		var hash func() hash.Hash
		if len(expected) == md5.Size {
			hash = md5.New
		} else if len(expected) == sha1.Size {
			hash = sha1.New
		} else {
			return nil, fmt.Errorf(
				"expected digest looks wrong; expecting a %d byte MD5 or %d byte SHA1 digest",
				md5.Size, sha1.Size)
		}

		h.verify = func(resp *http.Response) (*CheckResult, error) {
			return h.verifyByDigest(hash, expected, resp)
		}
	} else {
		return nil, fmt.Errorf("not an http based check")
	}

	h.hostname = base.Hostname()
	h.path = base.Path()
	h.scheme = "http"
	if base.IsHttps() {
		h.scheme = "https"
	}

	return &h, nil
}

func (h *httpHost) Verify(resp *http.Response) *CheckResult {
	res, err := h.verify(resp)
	if err != nil {
		return NewUnknownCheckResult(err)
	}
	return res
}

func (h *httpHost) verifyByDigest(
	newHash func() hash.Hash, expected []byte, resp *http.Response) (*CheckResult, error) {

	digest := newHash()
	_, err := io.Copy(digest, resp.Body)
	if err != nil {
		return nil, err
	}

	computed := digest.Sum(nil)
	if bytes.Equal(computed, expected) {
		return NewSuccessfulCheckResult(), nil
	}

	return NewErrorCheckResult(
		fmt.Errorf("health check digest mismatch: expected %x, but got %x", expected, computed)), nil
}

func (h *httpHost) verifyByCode(code int, resp *http.Response) (*CheckResult, error) {
	if resp.StatusCode == code {
		return NewSuccessfulCheckResult(), nil
	}
	return NewErrorCheckResult(
		fmt.Errorf("health check http status code mismatch: expected %d but got %d", code, resp.StatusCode)), nil
}

func (h *httpHost) NewRequest(ctx context.Context, addr net.IP, port uint16) (*http.Request, error) {
	url := url.URL{
		Scheme: h.scheme,
		Host:   net.JoinHostPort(addr.String(), strconv.Itoa(int(port))),
		Path:   h.path,
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url.String(), nil)
	if err != nil {
		return nil, err
	}

	if h.hostname != "" {
		req.Host = h.hostname
	}

	return req, nil
}
