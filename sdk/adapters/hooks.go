// Package adapters contains optional instrumentation hooks for WatchTower.
package adapters

import (
	"context"
	"encoding/hex"
	"github.com/milvus-io/milvus-proto/go-api/v2/milvuspb"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"strconv"
	"time"
	wt "watchtower.local/sdk/log"
)

type Redis struct{ Resource string }

var _ redis.Hook = Redis{}

func (h Redis) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h Redis) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		f := wt.Get(ctx)
		f.Resource = h.Resource
		ctx, end := wt.Start(wt.With(ctx, f), "out", "redis."+cmd.Name())
		err := next(ctx, cmd)
		if err == redis.Nil {
			end(nil)
		} else {
			end(err)
		}
		return err
	}
}
func (h Redis) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		_, err := wt.Observe(ctx, h.Resource, "redis.pipeline", func(c context.Context) (int, error) { return len(cmds), next(c, cmds) })
		return err
	}
}

const traceKey = "x-watchtower-trace"
const spanKey = "x-watchtower-parent"

func UnaryServer(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	f := wt.Get(ctx)
	md, _ := metadata.FromIncomingContext(ctx)
	tr, sp := md.Get(traceKey), md.Get(spanKey)
	if len(tr) == 1 && len(sp) == 1 && len(tr[0]) == 24 && len(sp[0]) == 24 {
		_, a := hex.DecodeString(tr[0])
		_, b := hex.DecodeString(sp[0])
		if a == nil && b == nil {
			f.Trace = tr[0]
			f.Span = sp[0]
		}
	}
	ctx, end := wt.Start(wt.With(ctx, f), "in", info.FullMethod)
	v, err := handler(ctx, req)
	end(err)
	return v, err
}
func UnaryClient(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	f := wt.Get(ctx)
	if cc != nil {
		f.Resource = cc.Target()
	}
	ctx, end := wt.Start(wt.With(ctx, f), "out", method)
	f = wt.Get(ctx)
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	md.Set(traceKey, f.Trace)
	md.Set(spanKey, f.Span)
	t := time.Now()
	err := invoke(metadata.NewOutgoingContext(ctx, md), method, req, reply, cc, opts...)
	if res, ok := reply.(*milvuspb.SearchResults); ok && err == nil {
		if res.GetStatus().GetErrorCode() != 0 {
			end(wt.Code("MILVUS"))
			return nil
		}
		result := res.GetResults()
		r := wt.Retrieval{Millis: float64(time.Since(t)) / 1e6}
		ids := result.GetIds()
		for i, score := range result.GetScores() {
			var id string
			if v := ids.GetIntId().GetData(); i < len(v) {
				id = strconv.FormatInt(v[i], 10)
			} else if v := ids.GetStrId().GetData(); i < len(v) {
				id = v[i]
			}
			if id != "" {
				r.Candidates = append(r.Candidates, wt.Candidate{ID: id, Vector: i + 1, Score: float64(score)})
			}
		}
		_ = wt.RecordRAG(ctx, "Milvus.Retrieve", r)
	}
	end(err)
	return err
}
