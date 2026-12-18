package api

import (
	"strings"
	"testing"
)

func TestRefinementPermissions(t *testing.T) {
	s := fixture(t, Options{Write: true})
	setupBook(t, s)
	const path = "workspaces/books/actions"
	for _, id := range []string{"refine.accept", "refine.withdraw", "refine.registry"} {
		hit(t, s, 403, "POST", path, `{"action":"`+id+`","input":{}}`)
	}
	hit(t, s, 403, "POST", path, `{"action":"refine.run","ai":true,"input":{"mode":"auto-apply"}}`)
	hit(t, s, 400, "POST", path, `{"action":"refine.run","input":{"mode":"auto-apply","score":99}}`)
	hit(t, s, 422, "POST", path, `{"action":"refine.run","input":{"mode":"auto-apply"}}`)
	if got := hit(t, s, 200, "POST", path, `{"action":"refine.run","input":{"mode":"off"}}`); !strings.Contains(got, "off") {
		t.Fatal(got)
	}
	hit(t, s, 200, "POST", path, `{"action":"refine.list"}`)
}
