package indexes

import (
	"context"
	"errors"
	"fmt"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j"
	"github.com/nestai-tools/genesis/internal/wire"
)

// InstanceItem represents a private node, a reference (ID only), or an
// edge. Never add the Genesis label to these records: public navigation
// and collection operate on that label independently of private instances.
type InstanceItem struct {
	ID, Kind, Label, Type, From, To string
	Data                            []byte // GNS1 record, absent for references.
}

type InstanceIndex struct {
	Status   string `json:"status"`
	Scope    string `json:"scope,omitempty"`
	Revision int    `json:"revision,omitempty"`
	Written  int    `json:"written"`
	Removed  int    `json:"removed"`
	Reused   int    `json:"reused"`
	Error    string `json:"error,omitempty"`
}

// SyncInstance updates only changed private records. The marker lock,
// diff and writes share a transaction. An older sync cannot roll it back.
func (r *Runtime) SyncInstance(ctx context.Context, namespace, generation string, revision int, items []InstanceItem) (*InstanceIndex, error) {
	if r.graph == nil || namespace == "" || generation == "" || revision < 1 {
		return nil, errors.New("invalid Neo4j instance sync")
	}
	rows := map[string]params{}
	for _, v := range items {
		if v.ID == "" || rows[v.ID] != nil || (v.From == "") != (v.To == "") {
			return nil, errors.New("invalid or duplicate instance record")
		}
		sum, err := wire.Digest(v)
		if err != nil {
			return nil, err
		}
		rows[v.ID] = params{"id": v.ID, "kind": v.Kind, "label": v.Label, "type": v.Type, "data": v.Data, "from": v.From, "to": v.To, "sha": sum}
	}
	for _, v := range items {
		if v.From != "" && (rows[v.From] == nil || rows[v.To] == nil || rows[v.From]["from"] != "" || rows[v.To]["from"] != "") {
			return nil, fmt.Errorf("unknown endpoint of %s", v.ID)
		}
	}
	for _, q := range []string{
		"CREATE CONSTRAINT genesis_instance_scope_v1 IF NOT EXISTS FOR (m:GenesisInstance) REQUIRE m.scope IS UNIQUE",
		"CREATE CONSTRAINT genesis_instance_item_v1 IF NOT EXISTS FOR (n:GenesisInstanceItem) REQUIRE (n.scope,n.id) IS UNIQUE",
	} {
		if _, err := r.graph.rawQuery(ctx, State{}, q, nil); err != nil {
			return nil, err
		}
	}
	session := r.graph.driver.NewSession(ctx, neo4j.SessionConfig{DatabaseName: "neo4j"})
	defer session.Close(ctx)
	result, err := session.ExecuteWrite(ctx, func(tx neo4j.ManagedTransaction) (any, error) {
		p := map[string]any{"scope": namespace, "generation": generation, "revision": revision}
		run := func(query string) ([]*neo4j.Record, error) {
			res, err := tx.Run(ctx, query, p)
			if err != nil {
				return nil, err
			}
			return res.Collect(ctx)
		}
		marker, err := run(`MERGE (m:GenesisInstance {scope:$scope})
    SET m.lease=coalesce(m.lease,0)+1 RETURN coalesce(m.revision,0),m.generation`)
		if err != nil {
			return nil, err
		}
		prior := marker[0].Values[0].(int64)
		if prior > int64(revision) || prior == int64(revision) && marker[0].Values[1] != generation {
			return nil, errors.New("newer or conflicting graph revision in Neo4j")
		}
		existing, err := run(`MATCH (n:GenesisInstanceItem {scope:$scope}) RETURN n.id AS id,n.sha AS sha,false AS rel
   UNION ALL MATCH (:GenesisInstanceItem {scope:$scope})-[e:GENESIS_INSTANCE_LINK {scope:$scope}]->() RETURN e.id AS id,e.sha AS sha,true AS rel`)
		if err != nil {
			return nil, err
		}
		status := &InstanceIndex{Status: "synced", Scope: namespace, Revision: revision}
		unchanged := map[string]bool{}
		removeNodes, removeEdges := []string{}, []string{}
		for _, item := range existing {
			id, ok := item.Values[0].(string)
			if !ok {
				return nil, errors.New("invalid instance index record")
			}
			if row := rows[id]; row != nil && row["sha"] == item.Values[1] {
				unchanged[id] = true
				status.Reused++
			} else if item.Values[2] == true {
				removeEdges = append(removeEdges, id)
			} else if rows[id] == nil || rows[id]["from"] != "" {
				removeNodes = append(removeNodes, id)
			}
		}
		var nodes, edges []params
		for _, item := range items {
			if unchanged[item.ID] {
				continue
			}
			if item.From == "" {
				nodes = append(nodes, rows[item.ID])
			} else {
				edges = append(edges, rows[item.ID])
			}
		}
		status.Written = len(nodes) + len(edges)
		status.Removed = len(removeNodes) + len(removeEdges)
		if prior == int64(revision) && status.Written+status.Removed == 0 {
			status.Status = "current"
		}
		for _, op := range []struct {
			count  int
			values any
			query  string
		}{
			{len(removeEdges), removeEdges, `MATCH (:GenesisInstanceItem {scope:$scope})-[e:GENESIS_INSTANCE_LINK {scope:$scope}]->() WHERE e.id IN $rows DELETE e`},
			{len(removeNodes), removeNodes, `UNWIND $rows AS id MATCH (n:GenesisInstanceItem {scope:$scope,id:id}) DELETE n`},
			{len(nodes), nodes, `UNWIND $rows AS row MERGE (n:GenesisInstanceItem {scope:$scope,id:row.id}) SET n+=row`},
			{len(edges), edges, `UNWIND $rows AS row MATCH (a:GenesisInstanceItem {scope:$scope,id:row.from}),(b:GenesisInstanceItem {scope:$scope,id:row.to}) CREATE (a)-[e:GENESIS_INSTANCE_LINK {scope:$scope}]->(b) SET e+=row`},
		} {
			if op.count == 0 {
				continue
			}
			p["rows"] = op.values
			if _, err = run(op.query); err != nil {
				return nil, err
			}
		}
		_, err = run("MATCH (m:GenesisInstance {scope:$scope}) SET m.revision=$revision,m.generation=$generation")
		return status, err
	})
	if err != nil {
		return nil, err
	}
	return result.(*InstanceIndex), nil
}
