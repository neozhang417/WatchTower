package adapters

import (
	"context"
	"encoding/json"
	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/milvus-io/milvus-proto/go-api/v2/milvuspb"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	wt "watchtower.local/sdk/log"
)

func TestHooks(t *testing.T) {
	var mu sync.Mutex
	counts := map[string]int{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var events []wt.Event
		if err := json.NewDecoder(r.Body).Decode(&events); err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		for _, e := range events {
			counts[e.Kind]++
		}
	}))
	defer srv.Close()
	t.Setenv("WATCHTOWER_URL", srv.URL)
	t.Setenv("WATCHTOWER_DYNAMIC_DEBUG", "off")
	t.Setenv("WATCHTOWER_LOGS_ONLY", "0")
	t.Setenv("WATCHTOWER_SPOOL_DIR", "")
	closeSDK := wt.Init("WatchTower", "server")
	ctx, end := wt.Start(context.Background(), "agent", "demo")
	h := Eino(nil)
	info := &callbacks.RunInfo{Name: "chat"}
	x := h.OnStart(ctx, info, nil)
	h.OnEnd(x, info, &model.CallbackOutput{Config: &model.Config{Model: "test"}, TokenUsage: &model.TokenUsage{PromptTokens: 100, CompletionTokens: 2}})
	hook := Redis{"cache"}.ProcessHook(func(context.Context, redis.Cmder) error { return redis.Nil })
	if hook(ctx, redis.NewCmd(ctx, "get", "fixture")) != redis.Nil {
		t.Fatal("redis result changed")
	}
	err := UnaryClient(ctx, "/milvus/Search", nil, &milvuspb.SearchResults{}, nil, func(c context.Context, s string, in, out any, cc *grpc.ClientConn, opts ...grpc.CallOption) error {
		md, _ := metadata.FromOutgoingContext(c)
		_, err := UnaryServer(metadata.NewIncomingContext(context.Background(), md), nil, &grpc.UnaryServerInfo{FullMethod: s}, func(sc context.Context, _ any) (any, error) {
			if wt.Get(sc).Parent != wt.Get(c).Span || wt.Get(sc).Trace != wt.Get(ctx).Trace {
				t.Error("grpc context lost")
			}
			return nil, nil
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	end(nil)
	closeSDK()
	mu.Lock()
	defer mu.Unlock()
	for kind, n := range map[string]int{"in": 1, "out": 2, "function": 1, "rag": 1, "llm": 1, "agent": 1} {
		if counts[kind] != n {
			t.Fatal(counts)
		}
	}
}
