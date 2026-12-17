"use strict";

// Focused coverage for the shared install-metadata helpers introduced for
// issue #691: the discovery cache invalidation used after a verified
// self-update, and the npm prefix derivation that keeps an env-prefixed
// global install from being rediscovered as npm-local.

const test = require("node:test");
const assert = require("node:assert");
const fs = require("fs");
const path = require("path");
const pkgName = require("../package.json").name;
const {
  clearDiscoveryCache,
  ensureInstallMetadata,
  METADATA_FILE,
  readInstallMetadata,
  resolveNpmPrefix,
  stateDir,
} = require("../lib/install-metadata");
const { healthCheckEnvironment } = require("../lib/update");
const { makeTempDir } = require("./helpers/temp-dir");

function tempDir(prefix) {
  return makeTempDir(prefix);
}

// Mirrors the layout npm itself uses on the host so ensureInstallMetadata can
// write its metadata into a real directory without faking a platform.
function hostPackageRoot(prefix) {
  const modules = process.platform === "win32"
    ? path.join(prefix, "node_modules")
    : path.join(prefix, "lib", "node_modules");
  return path.join(modules, ...pkgName.split("/"));
}

function hostModulesRoot(prefix) {
  return process.platform === "win32"
    ? path.join(prefix, "node_modules")
    : path.join(prefix, "lib", "node_modules");
}

function discoveryCacheFile(state) {
  return path.join(state, "discovery-cache.json");
}

test("clearDiscoveryCache removes the state-dir cache so the next launch rediscovers", () => {
  const state = tempDir("gc-clear-cache-");
  const cache = discoveryCacheFile(state);
  fs.writeFileSync(cache, JSON.stringify({
    packageRoot: "/somewhere",
    version: "1.2.3",
    discoveredAt: Date.now(),
    discovered: { schema: 1, distribution: "npm-local", global: false },
  }));
  assert.strictEqual(fs.existsSync(cache), true);

  clearDiscoveryCache({ GC_STATE_DIR: state });

  assert.strictEqual(fs.existsSync(cache), false);
  // The surrounding state directory survives: only the cache entry is dropped.
  assert.strictEqual(fs.existsSync(state), true);
});

test("clearDiscoveryCache tolerates a missing cache and an undeletable cache entry", () => {
  const state = tempDir("gc-clear-cache-missing-");
  // Missing cache: an invocation before any discovery must not throw.
  assert.doesNotThrow(() => clearDiscoveryCache({ GC_STATE_DIR: state }));

  // A directory occupying the cache path makes unlink fail on every
  // platform (EISDIR/EPERM); invalidation is best-effort and must stay quiet.
  const cache = discoveryCacheFile(state);
  fs.mkdirSync(cache);
  assert.doesNotThrow(() => clearDiscoveryCache({ GC_STATE_DIR: state }));
  assert.strictEqual(fs.statSync(cache).isDirectory(), true);
});

test("clearDiscoveryCache and stateDir follow the platform-specific state root", () => {
  const root = tempDir("gc-clear-cache-platform-");

  // GC_STATE_DIR is the explicit override on every platform.
  assert.strictEqual(stateDir({ GC_STATE_DIR: root }, "win32"), root);
  assert.strictEqual(stateDir({ GC_STATE_DIR: root }, "linux"), root);

  // Windows defaults under LOCALAPPDATA/gitcode-cli.
  const appData = path.join(root, "appdata");
  assert.strictEqual(stateDir({ LOCALAPPDATA: appData }, "win32"), path.join(appData, "gitcode-cli"));
  const winCache = path.join(appData, "gitcode-cli", "discovery-cache.json");
  fs.mkdirSync(path.dirname(winCache), { recursive: true });
  fs.writeFileSync(winCache, "{}");
  clearDiscoveryCache({ LOCALAPPDATA: appData }, "win32");
  assert.strictEqual(fs.existsSync(winCache), false);

  // POSIX defaults under XDG_STATE_HOME/gitcode-cli.
  const xdg = path.join(root, "xdg");
  assert.strictEqual(stateDir({ XDG_STATE_HOME: xdg }, "linux"), path.join(xdg, "gitcode-cli"));
  const posixCache = path.join(xdg, "gitcode-cli", "discovery-cache.json");
  fs.mkdirSync(path.dirname(posixCache), { recursive: true });
  fs.writeFileSync(posixCache, "{}");
  clearDiscoveryCache({ XDG_STATE_HOME: xdg }, "linux");
  assert.strictEqual(fs.existsSync(posixCache), false);

  // GC_STATE_DIR wins over the platform default, so clearing must hit the
  // override and leave the default location alone.
  const override = path.join(root, "override");
  fs.mkdirSync(override, { recursive: true });
  fs.writeFileSync(path.join(override, "discovery-cache.json"), "{}");
  clearDiscoveryCache({ GC_STATE_DIR: override, LOCALAPPDATA: appData }, "win32");
  assert.strictEqual(fs.existsSync(path.join(override, "discovery-cache.json")), false);
});

test("ensureInstallMetadata caches discovery and clearDiscoveryCache forces rediscovery", () => {
  const prefix = tempDir("gc-metadata-cache-");
  const state = path.join(prefix, "state");
  const packageRoot = hostPackageRoot(prefix);
  fs.mkdirSync(packageRoot, { recursive: true });

  const calls = [];
  const runner = (command, args) => {
    calls.push(args.join(" "));
    // discoverGlobalInstall asks for `root -g` then `prefix -g`; answering
    // with the layout that contains packageRoot classifies it as a global
    // npm install.
    const stdout = args.includes("root") ? hostModulesRoot(prefix) : prefix;
    return { status: 0, stdout: `${stdout}\n` };
  };
  const env = { GC_STATE_DIR: state };
  const options = {
    env,
    npm: { command: process.execPath, prefix: [], metadataPath: "npm-stub" },
    runner,
    version: "1.2.3",
  };

  const first = ensureInstallMetadata(packageRoot, "1.2.3", options);
  assert.strictEqual(first.distribution, "npm");
  assert.strictEqual(first.global, true);
  assert.strictEqual(first.prefix, prefix);
  assert.strictEqual(calls.length, 2, "discovery runs root -g and prefix -g once");
  const cache = discoveryCacheFile(state);
  assert.strictEqual(fs.existsSync(cache), true);
  const cacheBody = JSON.parse(fs.readFileSync(cache, "utf8"));
  assert.strictEqual(cacheBody.packageRoot, packageRoot);
  assert.strictEqual(cacheBody.version, "1.2.3");
  assert.strictEqual(cacheBody.discovered.distribution, "npm");

  // A reinstall wipes the package-root metadata (--ignore-scripts); the
  // state-dir cache must answer without paying two npm subprocesses again.
  fs.rmSync(path.join(packageRoot, METADATA_FILE));
  const cached = ensureInstallMetadata(packageRoot, "1.2.3", options);
  assert.strictEqual(cached.distribution, "npm");
  assert.strictEqual(calls.length, 2, "a cache hit must not rediscover");

  // After a verified update the cache is dropped, so the next launch
  // rediscovers instead of reusing a stale channel decision.
  clearDiscoveryCache(env);
  assert.strictEqual(fs.existsSync(cache), false);
  const refreshed = ensureInstallMetadata(packageRoot, "1.2.3", options);
  assert.strictEqual(refreshed.distribution, "npm");
  assert.strictEqual(calls.length, 4, "clearing the cache forces a fresh discovery");
  assert.strictEqual(fs.existsSync(cache), true);
  assert.strictEqual(readInstallMetadata(packageRoot).distribution, "npm");
});

test("resolveNpmPrefix prefers recorded metadata and accepts either env spelling", () => {
  // The recorded prefix is the tree the exact install just populated, so it
  // wins over an inherited variable (which may point at a different tree).
  assert.strictEqual(
    resolveNpmPrefix({ prefix: "/recorded/prefix" }, { NPM_CONFIG_PREFIX: "/env/prefix" }),
    "/recorded/prefix"
  );
  // Surrounding whitespace is not part of the prefix.
  assert.strictEqual(resolveNpmPrefix({ prefix: "  /padded/prefix  " }, {}), "/padded/prefix");
  // A blank recorded prefix must not shadow the environment variable.
  assert.strictEqual(
    resolveNpmPrefix({ prefix: "   " }, { npm_config_prefix: "/env/prefix" }),
    "/env/prefix"
  );
  // npm normalizes the variable name; both shell spellings must resolve.
  assert.strictEqual(resolveNpmPrefix({}, { npm_config_prefix: "/lower" }), "/lower");
  assert.strictEqual(resolveNpmPrefix({}, { NPM_CONFIG_PREFIX: "/upper" }), "/upper");
  // Whitespace-only or empty inherited values are treated as unset.
  assert.strictEqual(resolveNpmPrefix({}, { NPM_CONFIG_PREFIX: "  " }), "");
  assert.strictEqual(resolveNpmPrefix({}, { NPM_CONFIG_PREFIX: "" }), "");
  // Non-string metadata and missing metadata never throw.
  assert.strictEqual(resolveNpmPrefix({ prefix: 42 }, { NPM_CONFIG_PREFIX: "/env" }), "/env");
  assert.strictEqual(resolveNpmPrefix(null, {}), "");
  assert.strictEqual(resolveNpmPrefix(undefined, {}), "");
  // An omitted env falls back to the ambient process env, which npm populates
  // with a prefix while running its own scripts; only the type is guaranteed.
  assert.strictEqual(typeof resolveNpmPrefix(undefined), "string");
});

test("healthCheckEnvironment injects the derived prefix but keeps credentials out", () => {
  // Env-only prefix: the fresh wrapper's rediscovery must see this tree.
  const envOnly = healthCheckEnvironment(
    { prefix: "" },
    {
      PATH: "/bin",
      NPM_CONFIG_PREFIX: "/env/prefix",
      npm_config_registry: "https://untrusted.example",
      NPM_TOKEN: "npm-secret",
      GC_TOKEN: "gitcode-secret",
    }
  );
  assert.strictEqual(envOnly.npm_config_prefix, "/env/prefix");
  assert.strictEqual(envOnly.GC_NO_UPDATE_CHECK, "1");
  assert.strictEqual(envOnly.PATH, "/bin");
  for (const key of ["NPM_CONFIG_PREFIX", "npm_config_registry", "NPM_TOKEN", "GC_TOKEN"]) {
    assert.strictEqual(envOnly[key], undefined, `${key} must not leak into the child`);
  }

  // Recorded prefix wins over a conflicting inherited value.
  const recorded = healthCheckEnvironment(
    { prefix: "/recorded/prefix" },
    { NPM_CONFIG_PREFIX: "/env/prefix" }
  );
  assert.strictEqual(recorded.npm_config_prefix, "/recorded/prefix");

  // Nothing recorded and nothing inherited: no key at all rather than an
  // empty npm_config_prefix that npm would interpret as the current dir.
  assert.ok(!("npm_config_prefix" in healthCheckEnvironment({}, { PATH: "/bin" })));
  assert.ok(!("npm_config_prefix" in healthCheckEnvironment({ prefix: "" }, { NPM_CONFIG_PREFIX: "  " })));
});
