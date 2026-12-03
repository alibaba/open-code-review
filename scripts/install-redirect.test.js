// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

"use strict";

const assert = require("node:assert/strict");
const { EventEmitter } = require("node:events");
const https = require("node:https");
const { Readable } = require("node:stream");
const { test } = require("node:test");
const { downloadText } = require("./install");

function serve(t, responses) {
  const requested = [];
  t.mock.method(https, "get", (url, receive) => {
    new URL(url);
    requested.push(url);
    const response = responses[requested.length - 1];
    assert.ok(response, `unexpected request: ${url}`);
    const stream = Readable.from([response.body || ""]);
    stream.statusCode = response.status || 200;
    stream.headers = response.location ? { location: response.location } : {};
    process.nextTick(() => receive(stream));
    return new EventEmitter();
  });
  return requested;
}

for (const [name, location, expected] of [
  ["root-relative", "/assets/sha256sum.txt", "https://mirror.example/assets/sha256sum.txt"],
  ["path-relative", "../assets/sha256sum.txt", "https://mirror.example/releases/assets/sha256sum.txt"],
  ["query-relative", "?download=1", "https://mirror.example/releases/v1/sha256sum.txt?download=1"],
  ["protocol-relative", "//cdn.example/sha256sum.txt", "https://cdn.example/sha256sum.txt"],
  ["absolute", "https://cdn.example/sha256sum.txt", "https://cdn.example/sha256sum.txt"],
]) {
  test(`installer follows ${name} redirects`, async (t) => {
    const initial = "https://mirror.example/releases/v1/sha256sum.txt";
    const requested = serve(t, [{ status: 302, location }, { body: "checksum\n" }]);
    assert.equal(await downloadText(initial), "checksum\n");
    assert.deepEqual(requested, [initial, expected]);
  });
}

test("installer resolves each redirect against its immediate predecessor", async (t) => {
  const requested = serve(t, [
    { status: 301, location: "https://cdn.example/releases/v2/asset" },
    { status: 307, location: "../v3/asset" },
    { status: 308, location: "?download=1" },
    { body: "binary contents" },
  ]);
  assert.equal(await downloadText("https://mirror.example/start"), "binary contents");
  assert.deepEqual(requested, [
    "https://mirror.example/start",
    "https://cdn.example/releases/v2/asset",
    "https://cdn.example/releases/v3/asset",
    "https://cdn.example/releases/v3/asset?download=1",
  ]);
});

test("installer rejects HTTPS downgrades without sending another request", async (t) => {
  const requested = serve(t, [{ status: 302, location: "http://cdn.example/asset" }]);
  await assert.rejects(downloadText("https://mirror.example/asset"), /Refusing non-HTTPS download/);
  assert.equal(requested.length, 1);
});

test("installer rejects malformed redirect locations", async (t) => {
  const requested = serve(t, [{ status: 302, location: "https://[invalid" }]);
  await assert.rejects(downloadText("https://mirror.example/asset"), /Invalid URL/);
  assert.equal(requested.length, 1);
});

test("installer keeps the redirect limit for relative loops", async (t) => {
  const requested = serve(t, Array.from({ length: 10 }, () => ({ status: 302, location: "/asset" })));
  await assert.rejects(downloadText("https://mirror.example/asset"), /Too many redirects/);
  assert.equal(requested.length, 10);
});
