package route_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jieliapp/jieli/backend/api/middleware"
	"github.com/jieliapp/jieli/backend/api/route"
	"github.com/jieliapp/jieli/backend/model"
	authservice "github.com/jieliapp/jieli/backend/service/auth"
)

func TestMemoryPluginUploadWebAPIAndUnifiedFindRead(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Cleanup(closeModelDB(t))
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "jieli.db")); err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	alice := &model.User{Username: "alice", GitHubID: "gh-alice", APIKeyHash: "init-alice"}
	bob := &model.User{Username: "bob", GitHubID: "gh-bob", APIKeyHash: "init-bob"}
	if err := model.UserDB.Save(alice); err != nil {
		t.Fatalf("save alice: %v", err)
	}
	if err := model.UserDB.Save(bob); err != nil {
		t.Fatalf("save bob: %v", err)
	}
	aliceCred, err := authservice.RotateAPIKey(alice)
	if err != nil {
		t.Fatalf("rotate alice api key: %v", err)
	}
	bobCred, err := authservice.RotateAPIKey(bob)
	if err != nil {
		t.Fatalf("rotate bob api key: %v", err)
	}
	const sessionSecret = "test-session-secret-memories"
	aliceCookie, err := middleware.NewSessionCookie(alice.ID, sessionSecret)
	if err != nil {
		t.Fatalf("alice session cookie: %v", err)
	}
	bobCookie, err := middleware.NewSessionCookie(bob.ID, sessionSecret)
	if err != nil {
		t.Fatalf("bob session cookie: %v", err)
	}

	router := gin.New()
	cfg := route.Config{SessionSecret: sessionSecret}
	route.RegisterWithConfig(router, cfg)
	router.NoRoute(func(c *gin.Context) {
		if route.ServeThreadExport(c, cfg) || route.ServeMemoryExport(c, cfg) {
			return
		}
		c.Status(http.StatusNotFound)
	})

	// 1. Upload topic memory via plugin API.
	uploadBody := `{"provider":"claude_code","repo":"example/widget","repo_url":"https://github.com/example/widget.git","source_id":"dev-a","relative_path":"testing.md","kind":"topic","title":"Testing Ports","content":"# Testing Ports\n\nUse port 18080."}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/plugin/memories/upload", bytes.NewBufferString(uploadBody))
	req.Header.Set("Authorization", "Bearer "+aliceCred.Plaintext)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload memory failed: %d %s", rec.Code, rec.Body.String())
	}
	var uploadResp struct {
		Success bool `json:"success"`
		Data    struct {
			PublicID string `json:"public_id"`
			URL      string `json:"url"`
			Created  bool   `json:"created"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("decode upload resp: %v", err)
	}
	if !uploadResp.Success || !uploadResp.Data.Created || !strings.HasPrefix(uploadResp.Data.PublicID, "T-") {
		t.Fatalf("unexpected upload response: %+v", uploadResp)
	}
	topicID := uploadResp.Data.PublicID

	// 2. Upload MEMORY.md index pointing to testing.md.
	indexBody := `{"provider":"claude_code","repo":"example/widget","source_id":"dev-a","relative_path":"MEMORY.md","kind":"index","content":"- [Testing Ports](testing.md)\n"}`
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/plugin/memories/upload", bytes.NewBufferString(indexBody))
	req.Header.Set("Authorization", "Bearer "+aliceCred.Plaintext)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload index failed: %d %s", rec.Code, rec.Body.String())
	}
	var indexResp struct {
		Data struct {
			PublicID string `json:"public_id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &indexResp); err != nil {
		t.Fatalf("decode index resp: %v", err)
	}

	// 3. Web API list shows 1 topic and 1 index entry for alice; unauthenticated gets 401.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/web/api/memories", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated web memories list, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/web/api/memories?repo=example/widget", nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: aliceCookie})
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("web memories list failed: %d %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Data struct {
			Memories []struct {
				PublicID string `json:"public_id"`
			} `json:"memories"`
			Indexes []struct {
				PublicID string `json:"public_id"`
			} `json:"indexes"`
			Total int `json:"total"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list resp: %v", err)
	}
	if listResp.Data.Total != 1 || len(listResp.Data.Memories) != 1 || listResp.Data.Memories[0].PublicID != topicID {
		t.Fatalf("expected 1 topic in web list, got %+v", listResp.Data)
	}
	if len(listResp.Data.Indexes) != 1 || listResp.Data.Indexes[0].PublicID != indexResp.Data.PublicID {
		t.Fatalf("expected 1 index in web list, got %+v", listResp.Data)
	}

	// 4. Web API detail resolves index link; bob gets 404 (no content leaked).
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/web/api/memories/"+indexResp.Data.PublicID, nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: aliceCookie})
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/memories/"+topicID) {
		t.Fatalf("expected resolved index detail, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/web/api/memories/"+topicID, nil)
	req.AddCookie(&http.Cookie{Name: middleware.SessionCookieName, Value: bobCookie})
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "18080") {
		t.Fatalf("expected 404 without content for bob, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. Private memory export (.md) requires auth and enforces ?repo= constraint.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/memories/"+topicID+".md", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "18080") {
		t.Fatalf("expected 401 without content for unauthenticated memory export, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/memories/"+topicID+".md?repo=example/other", nil)
	req.Header.Set("Authorization", "Bearer "+aliceCred.Plaintext)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "18080") {
		t.Fatalf("expected 404 for wrong repo on memory export, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/memories/"+topicID+".md?repo=example/widget", nil)
	req.Header.Set("Authorization", "Bearer "+aliceCred.Plaintext)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Use port 18080.") {
		t.Fatalf("expected 200 memory export, got %d %s", rec.Code, rec.Body.String())
	}
	directExportBody := rec.Body.String()

	// 6. Unified /plugin/find and /plugin/read match export byte-for-byte.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/plugin/find?q=18080&repo=example/widget", nil)
	req.Header.Set("Authorization", "Bearer "+aliceCred.Plaintext)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), topicID) {
		t.Fatalf("expected unified find hit, got %d %s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/plugin/read?id="+url.QueryEscape("/memories/"+topicID)+"&repo=example/widget", nil)
	req.Header.Set("Authorization", "Bearer "+aliceCred.Plaintext)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != directExportBody {
		t.Fatalf("expected /plugin/read markdown to match direct export, got %d %q vs %q", rec.Code, rec.Body.String(), directExportBody)
	}

	// Bob's API key cannot read Alice's memory via /plugin/read.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/plugin/read?id="+url.QueryEscape(topicID), nil)
	req.Header.Set("Authorization", "Bearer "+bobCred.Plaintext)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "18080") {
		t.Fatalf("expected 404 for bob API key on /plugin/read, got %d %s", rec.Code, rec.Body.String())
	}
}
