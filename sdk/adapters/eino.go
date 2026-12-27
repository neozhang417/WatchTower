package adapters

import (
	"context"
	"github.com/cloudwego/eino/callbacks"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"io"
	"time"
	wt "watchtower.local/sdk/log"
)

type runKey struct{}
type run struct {
	start time.Time
	end   func(error)
	name  string
}

// Eino captures span names and usage, never raw prompts or model output.
// prices returns input and output CNY prices per million tokens.
func Eino(prices func(string) (float64, float64)) callbacks.Handler {
	start := func(ctx context.Context, info *callbacks.RunInfo) context.Context {
		name, kind := "node", "function"
		if info != nil {
			name = info.Name
			if name == "" {
				name = info.Type
			}
			if string(info.Component) == "Agent" {
				kind = "agent"
			}
		}
		c, end := wt.Start(ctx, kind, name)
		return context.WithValue(c, runKey{}, run{time.Now(), end, name})
	}
	finish := func(ctx context.Context, out *model.CallbackOutput, first time.Duration, err error) {
		r, ok := ctx.Value(runKey{}).(run)
		if !ok {
			return
		}
		if out != nil && out.TokenUsage != nil {
			u := wt.Usage{Model: r.name, Millis: float64(time.Since(r.start)) / 1e6, TTFT: float64(first) / 1e6, Input: out.TokenUsage.PromptTokens, Output: out.TokenUsage.CompletionTokens}
			if out.Config != nil && out.Config.Model != "" {
				u.Model = out.Config.Model
			}
			if prices != nil {
				u.InputPrice, u.OutputPrice = prices(u.Model)
			}
			_ = wt.RecordLLM(ctx, u)
		}
		r.end(err)
	}
	return callbacks.NewHandlerBuilder().OnStartFn(func(ctx context.Context, info *callbacks.RunInfo, _ callbacks.CallbackInput) context.Context {
		return start(ctx, info)
	}).
		OnStartWithStreamInputFn(func(ctx context.Context, info *callbacks.RunInfo, in *schema.StreamReader[callbacks.CallbackInput]) context.Context {
			in.Close()
			return start(ctx, info)
		}).
		OnEndFn(func(ctx context.Context, _ *callbacks.RunInfo, out callbacks.CallbackOutput) context.Context {
			finish(ctx, model.ConvCallbackOutput(out), 0, nil)
			return ctx
		}).
		OnErrorFn(func(ctx context.Context, _ *callbacks.RunInfo, err error) context.Context {
			finish(ctx, nil, 0, err)
			return ctx
		}).
		OnEndWithStreamOutputFn(func(ctx context.Context, _ *callbacks.RunInfo, out *schema.StreamReader[callbacks.CallbackOutput]) context.Context {
			go func() {
				defer out.Close()
				r, ok := ctx.Value(runKey{}).(run)
				if !ok {
					return
				}
				var first time.Duration
				var usage *model.CallbackOutput
				for {
					v, err := out.Recv()
					if err != nil {
						if err == io.EOF {
							err = nil
						}
						finish(ctx, usage, first, err)
						return
					}
					m := model.ConvCallbackOutput(v)
					if m != nil {
						if first == 0 && m.Message != nil && m.Message.Content != "" {
							first = time.Since(r.start)
						}
						if m.TokenUsage != nil {
							usage = m
						}
					}
				}
			}()
			return ctx
		}).Build()
}
