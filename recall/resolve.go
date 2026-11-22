package recall

import (
	"context"
	"fmt"

	"github.com/tim5wang/gmem/store"
)

// resolveMemories 把融合出的 ID 解析成"该请求语境下正确的记忆版本"。
//
// 当前召回按 ID 读当前版本，历史召回优先按候选 ID 批量读取有效版本。
// 未实现 MemoryLookup 的 Store 使用 ListMemories 保持历史查询兼容。
func (r *Recaller) resolveMemories(ctx context.Context, req RecallRequest, ids []string) (map[string]store.Memory, []DroppedItem, error) {
	out := make(map[string]store.Memory, len(ids))
	var dropped []DroppedItem

	if len(ids) == 0 {
		return out, nil, nil
	}
	if req.AsOf == nil {
		for _, id := range ids {
			m, err := r.ports.Store.GetMemory(ctx, id)
			if err != nil {
				dropped = append(dropped, DroppedItem{
					ID: id, Reason: fmt.Sprintf("GetMemory: %v（索引与主表不一致，或已无当前版本）", err),
				})
				continue
			}
			out[id] = m
		}
		return out, dropped, nil
	}

	asOf := *req.AsOf
	query := store.MemoryQuery{Scope: req.Scope, Kinds: req.Kinds, AsOf: &asOf}
	var all []store.Memory
	var err error
	if lookup, ok := r.ports.Store.(store.MemoryLookup); ok {
		all, err = lookup.ListMemoriesByID(ctx, query, ids)
	} else {
		all, err = r.ports.Store.ListMemories(ctx, query)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("recall: list memories as_of=%d: %w", asOf, err)
	}
	byID := make(map[string]store.Memory, len(all))
	for _, m := range all {
		// 同一 ID 在该时刻最多应有一个有效版本；若后端返回多个，取版本号最大的那个
		// （系统时间轴上最后写入的版本），并保持确定性。
		if old, ok := byID[m.ID]; !ok || m.Version > old.Version {
			byID[m.ID] = m
		}
	}
	for _, id := range ids {
		m, ok := byID[id]
		if !ok {
			dropped = append(dropped, DroppedItem{
				ID:     id,
				Reason: fmt.Sprintf("as_of=%d 时该 ID 没有有效版本（索引存在但当时未创建或已过期）", asOf),
			})
			continue
		}
		out[id] = m
	}
	return out, dropped, nil
}
