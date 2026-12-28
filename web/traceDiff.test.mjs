import { test } from "node:test";
import assert from "node:assert/strict";
import { compare } from "./src/features/traces/traceDiff.ts";

function call(Span, Name, Parent = "", extra = {}) {
  return {
    ID: 1,
    Kind: "function",
    Service: "rag",
    Span,
    Name,
    Parent,
    At: 110,
    Value: 10,
    ...extra,
  };
}

function snapshot(Payload, Span = "", Phase = "input", Message = "") {
  return call(Span, "", "", {
    Kind: "log",
    Message,
    Extra: { Phase, Payload },
  });
}

function stat(diff, key) {
  const { a, b } = diff.stats.find((s) => s.label === key);
  return [a, b];
}

test("match repeated names by parent path and start order, independent of end order and span ID", () => {
  const before = [
    call("a", "plan"),
    call("b", "review"),
    call("c", "rank", "a", { At: 130, Value: 5 }),
    call("d", "rank", "a", { At: 170, Value: 55 }),
    call("e", "rank", "b"),
    snapshot("plan", "d"),
    snapshot("review", "e"),
  ];
  const after = [
    call("w", "review"),
    call("x", "plan"),
    call("y", "rank", "x"),
    call("z", "rank", "w"),
    snapshot("review", "z"),
    snapshot("plan", "y"),
  ];
  const result = compare(before, after);
  assert.equal(result.nodes.length, 5);
  const pairs = new Map(result.nodes.map(({ a, b }) => [a.Span, b?.Span]));
  assert.deepEqual(
    pairs,
    new Map([
      ["a", "x"],
      ["b", "w"],
      ["c", undefined],
      ["d", "y"],
      ["e", "z"],
    ]),
  );
  assert.deepEqual(result.snapshots.items, []);
  assert.deepEqual(stat(result, "调用跨度 ms"), [70, 10]);
});

test("different services and call kinds are additions and removals", () => {
  const a = [call("a", "op"), call("b", "op", "", { Kind: "out" })];
  const b = [
    call("c", "op", "", { Service: "worker" }),
    call("d", "op", "", { Kind: "in" }),
  ];
  const { nodes } = compare(a, b);
  assert.equal(nodes.length, 4);
  assert.ok(nodes.every((p) => Boolean(p.a) !== Boolean(p.b)));
});

test("orphan and cyclic spans remain distinct from roots and do not loop", () => {
  const a = [
    call("x", "start", "missing"),
    call("y", "start", "z"),
    call("z", "finish", "y"),
  ];
  const diff = compare(a, [call("r", "start")]);
  assert.equal(diff.nodes.length, 4);
  assert.match(diff.nodes.find((p) => p.a?.Span === "x").label, /父节点缺失/);
  assert.equal(
    diff.nodes.filter((p) => p.label.includes("父子关系异常")).length,
    2,
  );
  assert.equal(diff.nodes.find((p) => p.b).a, undefined);
});

test("JSON compares by key, escapes paths and separates null from absence", () => {
  const a = { "a/b~": [null, false, "x"], left: null, keep: { n: 1, m: 2 } };
  const b = { keep: { m: 2, n: 1 }, "a/b~": [null, true], right: null };
  const { items, limited } = compare([snapshot(a)], [snapshot(b)]).snapshots;
  assert.equal(limited, false);
  assert.deepEqual(
    items.map(({ path, a, b }) => [path, a, b]),
    [
      ["/a~1b~0/1", "false", "true"],
      ["/a~1b~0/2", '"x"', undefined],
      ["/left", "null", undefined],
      ["/right", undefined, "null"],
    ],
  );
  const special = JSON.parse(
    '{"__proto__":"value","constructor":"overridden"}',
  );
  const added = compare([snapshot({})], [snapshot(special)]).snapshots.items;
  assert.deepEqual(
    added.map((x) => x.path),
    ["/__proto__", "/constructor"],
  );
});

test("snapshot phases and repeated steps retain their own identities", () => {
  const a = [
    snapshot(1),
    snapshot(1, "", "step", "rank"),
    snapshot(2, "", "step", "rank"),
    snapshot(3, "", "output"),
  ];
  const b = [
    snapshot(1),
    snapshot(1, "", "step", "rank"),
    snapshot(3, "", "step", "rank"),
  ];
  const diff = compare(a, b).snapshots.items;
  assert.equal(diff.length, 2);
  assert.match(diff[0].label, /rank #2/);
  assert.deepEqual([diff[0].a, diff[0].b], ["2", "3"]);
  assert.match(diff[1].label, /输出/);
  assert.equal(diff[1].b, undefined);
});

test("snapshot truncation is reported only beyond 500 changes", () => {
  for (const n of [500, 501]) {
    const { items, limited } = compare(
      [snapshot([])],
      [snapshot(Array(n).fill(false))],
    ).snapshots;
    assert.equal(items.length, 500);
    assert.equal(limited, n > 500);
  }
});

test("RAG preserves duplicate documents, zero scores, rank changes and removals", () => {
  const rag = (Candidates, Source) =>
    call("", "hybrid", "", {
      Kind: "rag",
      Extra: {
        Status: Source === "fallback" ? "DEGRADED" : "SUCCESS",
        Payload: { Candidates, Decision: { Source } },
      },
    });
  const first = {
    ID: "doc",
    Score: 0,
    Vector: 2,
    BM25: 3,
    Fused: 1,
    Selected: true,
  };
  const a = rag([first, { ID: "doc", Score: 0.1 }, { ID: "old" }], "document");
  const b = rag(
    [{ ID: "new" }, { ...first, Fused: 2, Selected: false }],
    "fallback",
  );
  const diff = compare([a], [b]);
  assert.deepEqual(stat(diff, "RAG 降级"), [0, 1]);
  const { ids, before, after } = diff.retrievals[0];
  assert.equal(ids.length, 4);
  assert.deepEqual(
    ids.map((k) => [before.docs.get(k)?.id, after.docs.get(k)?.id]),
    [
      ["doc", "doc"],
      ["doc #2", undefined],
      ["old", undefined],
      [undefined, "new"],
    ],
  );
  assert.equal(before.docs.get(ids[0]).value, "1 / 3 / 2 / 1 / 0 / 采用");
  assert.equal(after.docs.get(ids[0]).value, "2 / 3 / 2 / 2 / 0 / 未采用");
  assert.equal(after.source, "fallback");
});

test("model usage and retries avoid counting completion logs twice", () => {
  const llm = (Name, usage) =>
    call("", Name, "", {
      Kind: "llm",
      Extra: { Payload: { Model: Name, ...usage } },
    });
  const diff = compare(
    [
      llm("m1", { Input: 3, Output: 1 }),
      llm("m2", { Input: 0, Output: 5 }),
      call("a", "retry", "", { Extra: { Status: "RETRY", Retries: 2 } }),
      call("b", "retry", "", { Extra: { Status: "RETRY" } }),
      call("a", "retry", "", {
        Kind: "log",
        Extra: { Completion: true, Retries: 2 },
      }),
      call("c", "fallback", "", { Extra: { Status: "DEGRADED" } }),
    ],
    [],
  );
  assert.deepEqual(stat(diff, "输入 Token"), [3, null]);
  assert.deepEqual(stat(diff, "输出 Token"), [6, null]);
  assert.deepEqual(stat(diff, "总 Token"), [9, null]);
  assert.deepEqual(stat(diff, "重试次数"), [3, 0]);
  assert.deepEqual(stat(diff, "降级调用"), [1, 0]);
  assert.equal(diff.models.length, 2);
});

test("omitted token fields follow zero defaults of the ingestion API", () => {
  const llm = (usage) =>
    call("", "demo", "", {
      Kind: "llm",
      Extra: { Payload: { Model: "demo", ...usage } },
    });
  const diff = compare([llm({ Input: 12 })], [llm({ Output: 7 })]);
  assert.deepEqual(stat(diff, "输入 Token"), [12, 0]);
  assert.deepEqual(stat(diff, "输出 Token"), [0, 7]);
  assert.deepEqual(stat(diff, "总 Token"), [12, 7]);
});
