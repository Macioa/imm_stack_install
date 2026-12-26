/**
 * Builds this checkout's imm_stack_install and runs its commands, so the run tests this code.
 *
 * @module test/lib/tool
 * @example
 * ```js
 * import { buildTool, runTool } from "./tool.mjs";
 * await buildTool();
 * await runTool("add_queue", ["jobs"], { cwd: PROJECT_DIR, log: "add_queue" });
 * ```
 */
import { rmSync } from "node:fs";
import { join } from "node:path";
import { isWindows, ownHome, run } from "./exec.mjs";
import { REPO_DIR, TOOL_DIR } from "./paths.mjs";

const BINARY = join(TOOL_DIR, isWindows ? "imm_stack_install.exe" : "imm_stack_install");

/** Go keeps its downloads in the home folder, so it gets the person's own */
const buildTool = async () => {
  rmSync(TOOL_DIR, { recursive: true, force: true });
  await run("go", ["build", "-o", BINARY, "."], {
    cwd: REPO_DIR,
    env: ownHome(),
    log: "build_tool",
    shell: false,
  });
  return "imm_stack_install, built from this checkout";
};

const runTool = (command, args = [], options = {}) =>
  run(BINARY, [`-${command}`, ...args], { shell: false, ...options });

export { buildTool, runTool };
