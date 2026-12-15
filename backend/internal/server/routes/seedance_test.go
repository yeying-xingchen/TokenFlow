package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGatewayRoutesRemovedVideoTasks(t *testing.T) {
	router := newGatewayRoutesTestRouter()
	const tasks = "/contents/generations/tasks"
	// A handler that returns 404 still exposes a route. Check registration as
	// well as dispatch for every former alias, including wildcard matches.
	for _, route := range router.Routes() {
		require.NotContains(t, route.Path, tasks, "%s %s", route.Method, route.Path)
	}
	for _, prefix := range []string{"/api/v3", "/v3", "/v1", ""} {
		for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
			path := prefix + tasks
			if method != http.MethodPost {
				path += "/task-1"
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			require.Equal(t, http.StatusNotFound, w.Code, "%s %s", method, path)
		}
	}
}
