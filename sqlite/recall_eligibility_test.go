package sqlite

import (
	"context"
	"testing"

	"github.com/tim5wang/gmem/recall"
	"github.com/tim5wang/gmem/store"
)

type recallTestEmbedder struct{}

func (recallTestEmbedder) Embed(context.Context, []string) ([][]float32, error) {
	return [][]float32{{1, 0}}, nil
}

func TestRecallFiltersBeforeLaneBudget(t *testing.T) {
	ctx := context.Background()
	db := openTest(t)
	writer := recall.NewWriter(db.Ports())
	for _, item := range []struct {
		id      string
		kind    store.MemoryKind
		scope   store.Scope
		content string
		vector  []float32
	}{
		{"retired", store.KindSemantic, store.ScopeUser, "认证", []float32{1, 0}},
		{"wrong-kind", store.KindProcedural, store.ScopeUser, "认证", []float32{1, 0}},
		{"wrong-scope", store.KindSemantic, store.ScopeProject, "认证", []float32{1, 0}},
		{"valid", store.KindSemantic, store.ScopeUser, "认证通过本地令牌完成", []float32{0.5, 0.5}},
	} {
		_, err := writer.Put(ctx, recall.WriteBundle{
			Memory:  store.Memory{ID: item.id, Scope: item.scope, Kind: item.kind, Content: item.content, TCreated: 10, TValid: 10},
			Vectors: []store.Vector{{ID: item.id, Scope: item.scope, Values: item.vector}},
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Store().InvalidateMemory(ctx, "retired", 20); err != nil {
		t.Fatal(err)
	}
	recaller := recall.New(db.Ports(), recall.Config{}, recallTestEmbedder{})
	before, after := int64(19), int64(20)
	for _, test := range []struct {
		name string
		lane recall.LaneName
		asOf *int64
		want string
	}{
		{"current lexical", recall.LaneLexical, nil, "valid"},
		{"current vector", recall.LaneVector, nil, "valid"},
		{"historical before invalidation", recall.LaneLexical, &before, "retired"},
		{"historical at invalidation", recall.LaneLexical, &after, "valid"},
		{"historical vector fallback", recall.LaneVector, &after, "valid"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result, err := recaller.Recall(ctx, recall.RecallRequest{
				Query: "认证", Scope: store.ScopeUser, Kinds: []store.MemoryKind{store.KindSemantic},
				AsOf: test.asOf, Budget: recall.Budget{PerLane: 1}, Lanes: []recall.LaneName{test.lane},
			})
			if err != nil || len(result.Items) != 1 || result.Items[0].Memory.ID != test.want {
				t.Fatalf("recall = %+v, %v; want %q", result, err, test.want)
			}
			if test.asOf != nil && test.lane == recall.LaneVector {
				for _, contribution := range result.Items[0].Contributions {
					if contribution.Lane == recall.LaneVector {
						t.Fatal("current vector contributed to a historical result")
					}
				}
			}
		})
	}
	current, err := db.Store().GetMemory(ctx, "retired")
	if err != nil || current.TInvalid != 20 || current.RecallCount != 0 {
		t.Fatalf("direct evidence changed: %+v, %v", current, err)
	}
}
