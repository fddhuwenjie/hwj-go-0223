package crowdfund

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPWorkflowAndStrictJSON(t *testing.T) {
	service, clock, deadline := newProject(t, 1000)
	handler := NewHTTPHandler(service)
	pledge := httptest.NewRecorder()
	handler.ServeHTTP(pledge, httptest.NewRequest(http.MethodPost, "/projects/project-1/pledges", strings.NewReader(`{"user_id":"alice","request_id":"p1","delta_cents":1000}`)))
	if pledge.Code != http.StatusOK {
		t.Fatalf("pledge=%d %s", pledge.Code, pledge.Body.String())
	}
	bad := httptest.NewRecorder()
	handler.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/projects/project-1/pledges", strings.NewReader(`{"user_id":"bob","request_id":"p2","delta_cents":1,"extra":true}`)))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad=%d", bad.Code)
	}
	clock.Set(deadline)
	settle := httptest.NewRecorder()
	handler.ServeHTTP(settle, httptest.NewRequest(http.MethodPost, "/projects/project-1/settlement", strings.NewReader(`{"request_id":"s1"}`)))
	if settle.Code != http.StatusOK || !strings.Contains(settle.Body.String(), `"succeeded"`) {
		t.Fatalf("settle=%d %s", settle.Code, settle.Body.String())
	}
}
