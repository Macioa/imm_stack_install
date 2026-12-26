/**
 * Renders testdata/golden from the ImmutableStack TS generators, so the Go port is compared with
 * what the TS tool writes (TestMatchesTS). Run it on a throwaway extract of the ported commit,
 * never on the ImmutableStack checkout: it replaces two modules of the extract with stubs.
 *
 *   git -C <ImmutableStack> archive <commit> generators readers utils injectors composite runners tsconfig.json package.json | tar -x -C <extract>
 *   bun internal/gen/release/testdata/ts_golden.ts <extract> internal/gen/release/testdata
 *
 * The stubs: generators/index (plain file writes, no formatter or history log) and utils/settings
 * (no gitDom, so the README has no repository links).
 */
import { cpSync, existsSync, mkdirSync, readdirSync, rmSync, writeFileSync } from "fs";
import { join, resolve } from "path";

const [src, testdata] = process.argv.slice(2).map((p) => resolve(p));
const out = join(testdata, "golden");

writeFileSync(
  join(src, "generators/index.ts"),
  `import { mkdirSync, writeFileSync, existsSync } from "fs";
import { join } from "path";
const generateFile = async ({ filename, dir, content }: any, _caller: any = null) => {
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, filename), content, "utf8");
  return [join(dir, filename)];
};
const generateFiles = (files: any[], caller: string) =>
  Promise.all(files.map(([dir, filename, content]) => generateFile({ dir, filename, content }, caller)));
const generateFileOnce = async (file: any, caller: any = null) =>
  existsSync(join(file.dir, file.filename)) ? [] : generateFile(file, caller);
export { generateFile, generateFiles, generateFileOnce };
`,
);
writeFileSync(
  join(src, "utils/settings/index.ts"),
  `const getSetting = async (_key: string) => undefined;
const readSettings = async () => ({});
const updateSetting = async () => undefined;
const clearSettings = async () => undefined;
const clearSettingsCache = () => undefined;
const resyncOS = async () => undefined;
export { clearSettings, clearSettingsCache, readSettings, resyncOS, updateSetting, getSetting };
`,
);

rmSync(out, { recursive: true, force: true });
cpSync(join(testdata, "fixture"), out, { recursive: true });

const UmbrellaDir = out,
  AppDir = join(UmbrellaDir, "apps"),
  DockerDir = join(UmbrellaDir, "docker"),
  appData: any = {
    AppName: "my_app",
    AppNameSnake: "my_app",
    AppNameCamel: "MyApp",
    AppNameCaps: "MY_APP",
    UmbrellaDir,
    AppDir,
    LibDir: join(AppDir, "my_app"),
    WebDir: join(AppDir, "my_app_web"),
    UiDirs: [join(AppDir, "my_app_ui")],
    MobileDirs: [],
    WebApiDirs: ["web", "api", "auth"].map((name) => join(AppDir, `my_app_${name}`)),
    DockerDir,
    SharedDir: join(DockerDir, "shared"),
    ComponentsDir: join(DockerDir, "components"),
    BuildDir: join(DockerDir, "build"),
  };

/** Kept in step with releases in golden_test.go */
const CLOUD = ["web", "api", "ui", "auth_db", "orders_queue", "order_worker"];
const PUBLIC = ["web", "auth", "ui", "db"];
const RELEASES: [string, string[], string | undefined, boolean?][] = [
  ["prod", [], undefined],
  ["prod", CLOUD, "aws"],
  ["prod", CLOUD, "gcp"],
  ["prod", CLOUD, "azure"],
  ["staging", CLOUD, "aws"],
  ["staging", CLOUD, "gcp"],
  ["staging", CLOUD, "azure"],
  ["dev", ["web", "db"], undefined],
  ["prod", ["order_worker"], "aws"],
  ["prod", ["mobile"], undefined],
  ["prod", PUBLIC, "aws", true],
  ["prod", PUBLIC, "gcp", true],
  ["prod", PUBLIC, "azure", true],
  ["qa", CLOUD, "azure"],
  ["qa", ["order_worker"], "azure"],
];

const { release } = await import(join(src, "composite/release/release.ts"));
const { sync_docker } = await import(join(src, "composite/init_docker/index.ts"));
const { gen_docker_shared, gen_docker_shared_mobile } = await import(
  join(src, "generators/init_docker/gen_docker_shared.ts")
);

// Releases first: with no docker/shared or docker/components yet, they inline the templates
await RELEASES.reduce(
  (done, [env, names, cloud, isPublic]) =>
    done.then(() => release(appData, env, { names, cloud, isPublic })),
  Promise.resolve(),
);
await sync_docker(appData);
await gen_docker_shared(appData);
await gen_docker_shared_mobile(appData);

// Only what the generators wrote stays in golden; the fixture is its own folder
["config", "apps"].forEach((dir) => rmSync(join(out, dir), { recursive: true, force: true }));
console.log(readdirSync(out, { recursive: true }).join("\n"));
