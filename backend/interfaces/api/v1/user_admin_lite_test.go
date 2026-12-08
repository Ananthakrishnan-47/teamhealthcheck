package v1_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/agopalakrishnan/teams360/backend/domain/user"
	v1 "github.com/agopalakrishnan/teams360/backend/interfaces/api/v1"
)

// liteUsersRepo serves FindAllLite only; any other call panics on the nil
// embedded interface, so the handler must not need more than the lite query.
type liteUsersRepo struct {
	user.Repository
	users []*user.User
}

func (r liteUsersRepo) FindAllLite(context.Context) ([]*user.User, error) { return r.users, nil }

// The Manage Members picker shows each person's email, so the lite listing
// carries it, and still nothing heavier (team IDs, reports-to, timestamps).
func TestListUsersLiteIncludesEmailAndNothingHeavier(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := v1.NewUserAdminHandler(liteUsersRepo{users: []*user.User{
		{ID: "u1", Username: "priya", Name: "Priya", Email: "priya@test.com", HierarchyLevelID: "level-2", TeamIDs: []string{"kabini"}},
		{ID: "u2", Username: "noemail", Name: "No Email", HierarchyLevelID: "level-5"},
	}}, nil)
	r := gin.New()
	r.GET("/admin/users/lite", h.ListUsersLite)

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin/users/lite", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d; body %s", w.Code, w.Body.String())
	}

	var resp struct {
		Users []map[string]any `json:"users"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(resp.Users) != 2 {
		t.Fatalf("got %d users, want 2", len(resp.Users))
	}
	want := map[string]any{"id": "u1", "username": "priya", "fullName": "Priya", "email": "priya@test.com", "hierarchyLevel": "level-2"}
	if len(resp.Users[0]) != len(want) {
		t.Errorf("fields = %v, want exactly %v", resp.Users[0], want)
	}
	for k, v := range want {
		if resp.Users[0][k] != v {
			t.Errorf("%s = %v, want %v", k, resp.Users[0][k], v)
		}
	}
	if resp.Users[1]["email"] != "" {
		t.Errorf("a user with no email should get an empty string, got %v", resp.Users[1]["email"])
	}
}
