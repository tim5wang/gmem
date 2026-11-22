package sqlite

import (
	"context"
	"testing"

	"github.com/tim5wang/gmem/recall"
	"github.com/tim5wang/gmem/store"
)

func TestRecallSeparatesStrongEvidenceFromFragments(t *testing.T) {
	ctx := context.Background()
	db := openTest(t)
	writer := recall.NewWriter(db.Ports())
	// Write through the existing representation. The new recall behavior
	// reads the same FTS rows, including their old tokenization.
	documents := map[string]string{
		"camel":    "CountActiveUsers 返回活跃用户计数",
		"snake":    "rotate_api_token 负责替换认证令牌",
		"weak":     "运行时可以配置参数和设置任务超时",
		"syntax":   "a_b 是端口配置字段",
		"flat":     "ab 是二进制格式",
		"file-one": "pkg/one/config.go 存储启动配置",
		"file-two": "pkg/two/config.go 存储请求配置",
		"chinese":  "认证由本地代理完成",
	}
	for id, body := range documents {
		if _, err := writer.PutMemory(ctx, store.Memory{
			ID: id, Scope: store.ScopeUser, Kind: store.KindSemantic, Content: body, TCreated: 10, TValid: 10,
		}); err != nil {
			t.Fatal(err)
		}
	}
	r := recall.New(db.Ports(), recall.Config{}, nil)
	for _, test := range []struct{ query, want string }{
		{"count_active_users", "camel"},
		{"RotateAPIToken", "snake"},
		{"PostgreSQL VACUUM 参数如何设置", ""},
		{"a_b", "syntax"},
		{"ab", "flat"},
		{"pkg/two/config.go 配置", "file-two"},
		{"config.go 启动", "file-one"},
		{"认证", "chinese"},
	} {
		t.Run(test.query, func(t *testing.T) {
			result, err := r.Recall(ctx, recall.RecallRequest{
				Query: test.query, Scope: store.ScopeUser, Budget: recall.Budget{PerLane: 1},
				Lanes: []recall.LaneName{recall.LaneLexical},
			})
			if err != nil {
				t.Fatal(err)
			}
			if test.want == "" {
				if len(result.Items) != 0 || result.Status != recall.StatusInsufficient {
					t.Fatalf("weak evidence returned: %+v", result)
				}
			} else if len(result.Items) != 1 || result.Items[0].Memory.ID != test.want {
				t.Fatalf("items = %+v; want %q", result.Items, test.want)
			}
		})
	}
}
