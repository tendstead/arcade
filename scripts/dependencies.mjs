import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const read = (path) => JSON.parse(readFileSync(root + path, "utf8"));
const run = (bin, args) =>
  execFileSync(bin, args, { cwd: root, encoding: "utf8" }).trim();
const install = (bin, args) =>
  execFileSync(bin, args, { cwd: root, stdio: "inherit" });
const mode = process.argv[2];
if (!["update", "local", "check", "lock"].includes(mode))
  throw Error("Expected update, local, check or lock");
const manifest = read("web/package.json");
const names = Object.keys({
  ...manifest.dependencies,
  ...manifest.devDependencies,
});
const refresh = mode === "update" || mode === "check";
const targets = new Map();

if (refresh) {
  // Resolve the stable version inside the TypeScript 6 line before installing anything.
  const versions = JSON.parse(
    run("npm", [
      "view",
      "typescript@6",
      "version",
      "--json",
      "--prefer-online",
    ]),
  );
  const ts = [versions]
    .flat()
    .filter((v) => /^6\.\d+\.\d+$/.test(v))
    .sort((a, b) => a.localeCompare(b, "en", { numeric: true }))
    .at(-1);
  if (!ts) throw Error("No stable TypeScript 6 found");
  targets.set("typescript", ts);
  // Check even pinned and missing dependencies on a clean checkout.
  for (const name of names) {
    if (name === "typescript") continue;
    const latest = run("npm", [
      "view",
      name + "@latest",
      "version",
      "--prefer-online",
    ]);
    if (!/^\d+\.\d+\.\d+$/.test(latest))
      throw Error("Expected stable release for " + name);
    targets.set(name, latest);
  }
  if (mode === "update") {
    // Resolve peer dependencies together. npm keeps existing devDependencies in their section.
    install("npm", [
      "--prefix",
      "web",
      "install",
      "--save-exact",
      "--no-fund",
      "--no-audit",
      ...[...targets].map(([name, version]) => name + "@" + version),
    ]);
    install("go", ["get", "-u", "./..."]);
    install("go", ["mod", "tidy"]);
  }
}

const pkg = read("web/package.json");
const lock = read("web/package-lock.json").packages;
const issues = [];
for (const name of names) {
  const locked = lock["node_modules/" + name]?.version;
  const section = name in pkg.dependencies ? "dependencies" : "devDependencies";
  if (!locked || lock[""][section]?.[name] !== pkg[section][name])
    issues.push(name + " manifest differs from lockfile");
  if (mode === "lock") continue;
  const installed = read("web/node_modules/" + name + "/package.json").version;
  if (!locked || locked !== installed)
    issues.push(name + " installation differs from lockfile");
  if (targets.has(name) && locked !== targets.get(name))
    issues.push(name + " needs " + targets.get(name));
}
if (
  !/^6\.\d+\.\d+$/.test(pkg.devDependencies.typescript) ||
  pkg.devDependencies.typescript !== lock["node_modules/typescript"].version ||
  Object.entries(lock).some(
    ([path, p]) => path.endsWith("/typescript") && /^7\./.test(p.version),
  )
) {
  issues.push(
    "Pin TypeScript to the current stable 6.x release. TypeScript 7 is excluded.",
  );
}
if (refresh) {
  const modules = JSON.parse(run("go", ["mod", "edit", "-json"])).Require.map(
    (m) => m.Path,
  );
  const stale = run("go", [
    "list",
    "-mod=readonly",
    "-m",
    "-u",
    "-f",
    "{{if .Update}}{{.Path}} needs {{.Update.Version}}{{end}}",
    ...modules,
  ]);
  if (stale) issues.push(stale);
}
if (issues.length)
  throw Error(
    issues.join("\n") + "\nRun make update-deps in a connected environment.",
  );
console.log("Dependency check passed (" + mode + ")");
