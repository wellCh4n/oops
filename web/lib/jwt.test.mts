import assert from "node:assert/strict"
import test from "node:test"
import { decodeSessionToken, toClientSession } from "./jwt"

function makeToken(payload: Record<string, unknown>): string {
  const header = Buffer.from(JSON.stringify({ alg: "HS256", typ: "JWT" })).toString("base64url")
  const body = Buffer.from(JSON.stringify(payload)).toString("base64url")
  return `${header}.${body}.signature`
}

test("decodeSessionToken parses valid non-expired JWT claims", () => {
  const nowMs = 1_700_000_000_000
  const token = makeToken({
    sub: "admin",
    userId: "u-123",
    role: "ADMIN",
    exp: Math.floor(nowMs / 1000) + 3600,
  })

  const claims = decodeSessionToken(token, nowMs)
  assert.deepEqual(claims, {
    userId: "u-123",
    username: "admin",
    role: "ADMIN",
    exp: Math.floor(nowMs / 1000) + 3600,
  })
  assert.deepEqual(toClientSession(claims), {
    userId: "u-123",
    username: "admin",
    role: "ADMIN",
  })
})

test("decodeSessionToken rejects expired tokens", () => {
  const nowMs = 1_700_000_000_000
  const token = makeToken({
    sub: "admin",
    userId: "u-123",
    role: "ADMIN",
    exp: Math.floor(nowMs / 1000) - 1,
  })

  assert.equal(decodeSessionToken(token, nowMs), null)
})

test("decodeSessionToken rejects malformed or empty-identity tokens", () => {
  assert.equal(decodeSessionToken("not-a-jwt"), null)
  assert.equal(decodeSessionToken("a.!!!.c"), null)
  assert.equal(decodeSessionToken(makeToken({ role: "ADMIN" })), null)
})

test("decodeSessionToken preserves UTF-8 usernames", () => {
  const nowMs = 1_700_000_000_000
  const token = makeToken({
    sub: "张三",
    userId: "u-utf8",
    role: "USER",
    exp: Math.floor(nowMs / 1000) + 3600,
  })

  const claims = decodeSessionToken(token, nowMs)
  assert.equal(claims?.username, "张三")
  assert.equal(claims?.userId, "u-utf8")
})
