"use strict";

// Shared temp-directory helper for the npm test suite (issue #702).
//
// makeTempDir() creates a unique directory and registers it in a
// process-wide set; cleanupTempDirs() removes every registered directory.
// Cleanup is wired to process "exit", so it runs after each test file
// finishes whether its tests pass, fail, or call process.exit(). node --test
// runs every test file in its own process, which makes the exit hook a
// per-file cleanup without changing any test signature.
//
// A process-exit hook is used instead of TestContext.after() because
// package.json supports Node >= 18 while t.after() only exists from Node
// 18.8 onward; the exit hook behaves the same on every supported version.
//
// Cleanup must tolerate platform error-code variance: Node's fs.rmSync is
// implemented with std::filesystem::remove_all, and libc++ (macOS) reports
// ENOTEMPTY where libstdc++ (Linux) reports EACCES for read-only trees
// (https://github.com/nodejs/node/pull/66065). On POSIX any rmSync failure
// therefore triggers a permission-repair retry, not just EACCES/EPERM.

const fs = require("fs");
const os = require("os");
const path = require("path");

const tracked = new Set();

// makeTempDir creates a unique directory named <prefix><random> under parent
// (default: the system temp directory) and registers it for cleanup.
function makeTempDir(prefix, parent = os.tmpdir()) {
  const dir = fs.mkdtempSync(path.join(parent, prefix));
  tracked.add(dir);
  return dir;
}

// cleanupTempDirs removes every directory created through makeTempDir in
// this process. Removal is best effort: cleanup must never change the test
// result, and directories already removed by a test are ignored.
function cleanupTempDirs() {
  for (const dir of tracked) {
    removeTree(dir);
  }
  tracked.clear();
}

function removeTree(dir) {
  const options = { recursive: true, force: true, maxRetries: 3, retryDelay: 50 };
  try {
    fs.rmSync(dir, options);
    return;
  } catch {
    // Fall through to the permission-repair retry on POSIX below.
  }
  // Windows locks and read-only attributes are covered by rmSync's own
  // retries and read-only clearing; chmod is advisory there.
  if (process.platform === "win32") {
    return;
  }
  // Tests may leave POSIX directories read-only (chmod 0o555). Repair the
  // permission bits and retry once, regardless of the error code: libc++
  // surfaces the child's EACCES as the parent's ENOTEMPTY (see header).
  try {
    makeTreeWritable(dir);
    fs.rmSync(dir, options);
  } catch {
    // best effort: a stuck directory must not mask the test result
  }
}

function makeTreeWritable(dir) {
  fs.chmodSync(dir, 0o755);
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.isDirectory()) {
      makeTreeWritable(path.join(dir, entry.name));
    }
  }
}

process.on("exit", cleanupTempDirs);

module.exports = { makeTempDir, cleanupTempDirs };

// Self-tests run only when the test runner executes this file directly;
// requiring the helper from another test file must not register them there.
if (require.main === module) {
  const test = require("node:test");
  const assert = require("node:assert");
  const { spawnSync } = require("child_process");

  test("makeTempDir creates unique directories under the system temp dir", () => {
    const a = makeTempDir("gc-temp-helper-");
    const b = makeTempDir("gc-temp-helper-");
    assert.notStrictEqual(a, b);
    assert.strictEqual(path.dirname(a), os.tmpdir());
    assert.ok(fs.statSync(a).isDirectory());
    assert.ok(fs.statSync(b).isDirectory());
    cleanupTempDirs();
    assert.strictEqual(fs.existsSync(a), false);
    assert.strictEqual(fs.existsSync(b), false);
  });

  test("makeTempDir supports a nested parent directory", () => {
    const root = makeTempDir("gc-temp-helper-parent-");
    const child = makeTempDir("child-", root);
    assert.strictEqual(path.dirname(child), root);
    cleanupTempDirs();
    assert.strictEqual(fs.existsSync(root), false);
    assert.strictEqual(fs.existsSync(child), false);
  });

  test("cleanupTempDirs tolerates directories removed by the test itself", () => {
    const dir = makeTempDir("gc-temp-helper-gone-");
    fs.rmSync(dir, { recursive: true, force: true });
    cleanupTempDirs(); // must not throw
  });

  test("cleanupTempDirs removes read-only directories on POSIX", { skip: process.platform === "win32" }, () => {
    const root = makeTempDir("gc-temp-helper-readonly-");
    const inner = path.join(root, "inner");
    fs.mkdirSync(inner);
    fs.writeFileSync(path.join(inner, "file"), "x");
    fs.chmodSync(inner, 0o555);
    fs.chmodSync(root, 0o555);
    cleanupTempDirs();
    assert.strictEqual(fs.existsSync(root), false);
  });

  // Node's rmSync (std::filesystem::remove_all) reports different error codes
  // for read-only trees depending on the C++ standard library: libstdc++
  // (Linux) says EACCES, libc++ (macOS) says ENOTEMPTY. Inject each code to
  // pin the repair path on every platform without needing that platform.
  for (const code of ["ENOTEMPTY", "EACCES", "EPERM"]) {
    test(`cleanup repairs the tree after an injected rmSync ${code}`, () => {
      const dir = makeTempDir("gc-temp-helper-inject-");
      const realRmSync = fs.rmSync;
      let injected = false;
      fs.rmSync = (target, opts) => {
        if (!injected && target === dir) {
          injected = true;
          const error = new Error(`injected ${code}`);
          error.code = code;
          throw error;
        }
        return realRmSync(target, opts);
      };
      try {
        cleanupTempDirs();
        if (process.platform === "win32") {
          // win32 relies on rmSync's own retries; no chmod repair is attempted.
          assert.strictEqual(fs.existsSync(dir), true);
          realRmSync(dir, { recursive: true, force: true });
        } else {
          assert.strictEqual(fs.existsSync(dir), false);
        }
      } finally {
        fs.rmSync = realRmSync;
      }
    });
  }

  test("a failing test process still cleans up its temp directories", () => {
    const scratch = makeTempDir("gc-temp-helper-fail-");
    const script = path.join(scratch, "fail.js");
    fs.writeFileSync(script, [
      `const { makeTempDir } = require(${JSON.stringify(__filename)});`,
      'const dir = makeTempDir("gc-temp-helper-child-");',
      "console.log(dir);",
      'throw new Error("deliberate failure");',
    ].join("\n"));
    const result = spawnSync(process.execPath, [script], { encoding: "utf8", timeout: 20000 });
    assert.strictEqual(result.status, 1, "the child must fail");
    const dir = result.stdout.trim();
    assert.ok(dir.length > 0, "the child must print its temp dir");
    assert.strictEqual(fs.existsSync(dir), false, "exit cleanup must run on failure");
    cleanupTempDirs();
  });
}
