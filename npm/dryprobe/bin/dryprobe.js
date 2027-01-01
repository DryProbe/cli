#!/usr/bin/env node
"use strict";

const { spawnSync } = require("child_process");
const fs = require("fs");
const path = require("path");

function platformPackage() {
  const platform = process.platform;
  const arch = process.arch;
  const goos = platform === "win32" ? "windows" : platform;
  const goarch = arch === "x64" ? "amd64" : arch;
  return {
    name: `@dryprobe/cli-${goos}-${goarch}`,
    bin: platform === "win32" ? "dryprobe.exe" : "dryprobe",
  };
}

function resolveBinary() {
  const spec = platformPackage();
  try {
    const pkgJson = require.resolve(`${spec.name}/package.json`);
    const bin = path.join(path.dirname(pkgJson), spec.bin);
    if (fs.existsSync(bin)) {
      return bin;
    }
  } catch (err) {
    // Fall through to the error below.
  }
  console.error(
    `dryprobe: no binary for ${process.platform}-${process.arch}. Reinstall dryprobe so the optional platform package can be downloaded.`
  );
  process.exit(1);
}

const bin = resolveBinary();
const result = spawnSync(bin, process.argv.slice(2), { stdio: "inherit" });
if (result.error) {
  console.error(`dryprobe: ${result.error.message}`);
  process.exit(1);
}
process.exit(result.status === null ? 1 : result.status);
