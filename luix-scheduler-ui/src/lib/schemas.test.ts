/// <reference types="node" />
import assert from "node:assert/strict";
import { test } from "node:test";
import {
  credentialFitsExecutor,
  isValidExpectedStatus,
  splitProjectGroups,
} from "./schemas.ts";

test("expected status accepts codes and ranges", () => {
  for (const spec of ["", "200", "200,202", "200-299", " 200 - 204 , 404,"]) {
    assert.equal(isValidExpectedStatus(spec), true, spec);
  }
  for (const spec of ["2xx", "300-200", "200-", "99", "600", "200;404"]) {
    assert.equal(isValidExpectedStatus(spec), false, spec);
  }
});

test("project groups may contain spaces", () => {
  assert.deepEqual(splitProjectGroups("Data Team, billing，ops\nweb, "), [
    "Data Team",
    "billing",
    "ops",
    "web",
  ]);
  assert.deepEqual(splitProjectGroups(""), []);
});

test("credentials fit only their executor type", () => {
  assert.equal(credentialFitsExecutor("SSH_PASSWORD", "HTTP"), false);
  assert.equal(credentialFitsExecutor("SSH_PRIVATE_KEY", "SSH_SHELL"), true);
  assert.equal(credentialFitsExecutor("API_KEY", "SSH_SHELL"), false);
  assert.equal(credentialFitsExecutor("NONE", "HTTP"), true);
});
