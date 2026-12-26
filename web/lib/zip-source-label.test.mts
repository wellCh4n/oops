import assert from "node:assert/strict"
import { describe, it } from "node:test"
import { zipSourceLabel } from "./zip-source-label"

describe("zipSourceLabel", () => {
  it("returns the last path segment and drops the query string", () => {
    assert.equal(
      zipSourceLabel("https://bucket.example/uploads/app-src.zip?X-Amz-Signature=abc"),
      "app-src.zip",
    )
  })

  it("returns the original value when there is no slash", () => {
    assert.equal(zipSourceLabel("archive.zip"), "archive.zip")
    assert.equal(zipSourceLabel("archive.zip?token=1"), "archive.zip")
  })

  it("keeps a trailing slash instead of inventing an empty name", () => {
    assert.equal(zipSourceLabel("https://bucket.example/uploads/?sig=1"), "https://bucket.example/uploads/")
  })
})
