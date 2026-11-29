package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jieliapp/jieli/backend/common"
)

func TestNewServerShouldGuideAgentFetchesForPlainMemoryRoutesAndServeBrowserSPA(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server := NewServerWithFrontend(common.DefaultConfig(), testFrontendAssets())

	// Non-browser curl fetch gets 401 agent hint instead of SPA shell.
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/memories/T-519effc2-9212-4aa1-830b-36df206f03d2", nil)
	request.Header.Set("User-Agent", "curl/8.7.1")
	request.Header.Set("Accept", "*/*")
	server.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected agent hint 401, got %d body %s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(recorder.Body.String(), "SPA SHELL") {
		t.Fatalf("expected agent hint, got frontend shell")
	}
	if !strings.Contains(recorder.Body.String(), "jieli-read") || !strings.Contains(recorder.Body.String(), "/memories/T-519effc2-9212-4aa1-830b-36df206f03d2.md") {
		t.Fatalf("expected jieli-read hint, got %s", recorder.Body.String())
	}

	// Browser request receives SPA shell.
	browserRec := httptest.NewRecorder()
	browserReq := httptest.NewRequest(http.MethodGet, "/memories/T-519effc2-9212-4aa1-830b-36df206f03d2", nil)
	browserReq.Header.Set("User-Agent", "Mozilla/5.0")
	browserReq.Header.Set("Accept", "text/html,application/xhtml+xml")
	server.ServeHTTP(browserRec, browserReq)
	if browserRec.Code != http.StatusOK || !strings.Contains(browserRec.Body.String(), "SPA SHELL") {
		t.Fatalf("expected SPA shell for browser memory route, got %d %s", browserRec.Code, browserRec.Body.String())
	}
}
