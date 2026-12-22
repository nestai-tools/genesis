package indexes

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestInstanceGraphNeo4j(t *testing.T) {
	if os.Getenv("GENESIS_TEST_INDEXES") != "1" {
		t.Skip("requires local Neo4j")
	}
	ctx := t.Context()
	db, err := Open(ctx, "neo4j")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	a, b := uuid.NewString(), uuid.NewString()
	defer func() {
		clean, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		for _, label := range []string{"GenesisInstanceItem", "GenesisInstance"} {
			if _, err := db.graph.rawQuery(clean, State{}, "MATCH (n:"+label+") WHERE n.scope IN $ids DETACH DELETE n", params{"ids": []string{a, b}}); err != nil {
				t.Error(err)
			}
		}
	}()
	items := []InstanceItem{{ID: "room", Kind: "base"}, {ID: "compass", Label: "Compass", Kind: "node"}, {ID: "link", Kind: "relation", From: "room", To: "compass", Label: "contains"}}
	sync := func(scope string, revision int, items []InstanceItem) *InstanceIndex {
		t.Helper()
		got, err := db.SyncInstance(ctx, scope, "published", revision, items)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if s := sync(a, 1, items); s.Written != 3 {
		t.Fatal(s)
	}
	if s := sync(b, 1, items); s.Written != 3 {
		t.Fatal(s)
	}
	if s := sync(a, 1, items); s.Written != 0 || s.Reused != 3 || s.Status != "current" {
		t.Fatal(s)
	}
	items[1].Label = "Revised"
	if s := sync(a, 2, items); s.Written != 1 || s.Reused != 2 {
		t.Fatal(s)
	}
	if _, err := db.SyncInstance(ctx, a, "published", 1, items); err == nil {
		t.Fatal("stale sync succeeded")
	}
	if s := sync(a, 3, nil); s.Removed != 3 {
		t.Fatal(s)
	}
	rows, err := db.graph.rawQuery(ctx, State{}, `MATCH (r:GenesisInstanceItem)-[e:GENESIS_INSTANCE_LINK]->(c:GenesisInstanceItem)
 WHERE r.scope IN $ids RETURN r.scope,e.scope,c.scope,c.label,r.kind,r:Genesis`, params{"ids": []string{a, b}})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	v := rows[0].Values
	if v[0] != b || v[1] != b || v[2] != b || v[3] != "Compass" || v[4] != "base" || v[5] != false {
		t.Fatal(v)
	}
}
