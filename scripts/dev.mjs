import { spawnSync } from "node:child_process";
import { launchProcess, stopProcesses } from "./dev-processes.mjs";
import {
  mkdirSync,
  chmodSync,
  existsSync,
  readFileSync,
  writeFileSync,
  readdirSync,
} from "node:fs";
import { randomBytes } from "node:crypto";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
process.chdir(root);
const local = resolve(root, ".local");
mkdirSync(local, { recursive: true, mode: 0o700 });
chmodSync(local, 0o700);
const children = [];
const env = {
  ...process.env,
  GOCACHE: resolve(root, ".cache/go-build"),
  GOTELEMETRY: "off",
};
// The local collector setup persists these fixed loopback settings so later
// npm run dev invocations continue to send samples to the same local store.
const telemetryPath = resolve(local, "telemetry-dev/runtime.json");
if (existsSync(telemetryPath) && !env.NOC_TELEMETRY_URL) {
  const telemetry = JSON.parse(readFileSync(telemetryPath, "utf8"));
  const expected = {
    NOC_TELEMETRY_URL: "http://127.0.0.1:8428",
    NOC_TELEMETRY_ALLOWED_HOSTS: "127.0.0.1",
    NOC_TELEMETRY_ALLOW_INTERNAL_HTTP: "1",
    NOC_TELEMETRY_PASSWORD_FILE: resolve(local, "telemetry-dev/password"),
  };
  if (
    Object.keys(telemetry).length !== Object.keys(expected).length ||
    Object.entries(expected).some(([key, value]) => telemetry[key] !== value)
  )
    throw new Error("Invalid local telemetry runtime configuration.");
  for (const [key, value] of Object.entries(expected)) env[key] ||= value;
}
function run(cmd, args, options = {}) {
  const result = spawnSync(cmd, args, { stdio: "inherit", env, ...options });
  if (result.status !== 0) throw new Error(`${cmd} failed (${result.status})`);
}
function launch(cmd, args, options = {}) {
  const child = launchProcess(cmd, args, { stdio: "inherit", env, ...options });
  children.push(child);
  child.on("exit", (code) => {
    if (!stopping) shutdown(code || 1);
  });
  child.on("error", (error) => {
    console.error(`${cmd} could not start: ${error.message}`);
    shutdown(1);
  });
  return child;
}
let stopping = false;
async function shutdown(code = 0) {
  if (stopping) return;
  stopping = true;
  try {
    await stopProcesses(children);
  } finally {
    if (env.NOC_MANAGED_PG)
      spawnSync(env.NOC_PG_CTL, ["-D", env.NOC_PG_DATA, "-m", "fast", "stop"], {
        stdio: "ignore",
      });
    process.exit(code);
  }
}
process.on("SIGINT", () => shutdown());
process.on("SIGTERM", () => shutdown());

try {
  if (!existsSync(resolve(root, "frontend/node_modules/react"))) {
    console.log(
      "Installing development dependencies; installed runtime assets remain local.",
    );
    run("npm", [
      "install",
      "--prefix",
      "frontend",
      "--cache",
      resolve(root, ".cache/npm"),
      "--no-audit",
      "--no-fund",
    ]);
  }
  let go = env.NOC_GO || "go";
  if (
    spawnSync(go, ["version"], { env, stdio: "ignore" }).status !== 0 &&
    existsSync("/usr/local/go/bin/go")
  )
    go = "/usr/local/go/bin/go";
  // A preinstalled supported toolchain can be selected explicitly through NOC_GO.
  if (env.NOC_GO) go = env.NOC_GO;
  if (!env.NOC_DATABASE_URL) {
    const pgBase = "/usr/lib/postgresql";
    const versions = existsSync(pgBase)
      ? readdirSync(pgBase).sort((a, b) => Number(b) - Number(a))
      : [];
    const pgBin =
      env.NOC_PG_BIN || (versions[0] && `${pgBase}/${versions[0]}/bin`);
    if (!pgBin || !existsSync(`${pgBin}/initdb`))
      throw new Error(
        "Set NOC_DATABASE_URL or install PostgreSQL 17 binaries. See docs/DEVELOPMENT.md.",
      );
    const data = resolve(local, "postgres");
    const socket = resolve(local, "pg-socket");
    mkdirSync(socket, { recursive: true, mode: 0o700 });
    chmodSync(socket, 0o700);
    if (!existsSync(resolve(data, "PG_VERSION")))
      run(`${pgBin}/initdb`, [
        "-D",
        data,
        "--auth-local=trust",
        "--auth-host=reject",
        "--no-locale",
        "--encoding=UTF8",
      ]);
    if (
      spawnSync(`${pgBin}/pg_ctl`, ["-D", data, "status"], { stdio: "ignore" })
        .status !== 0
    ) {
      run(`${pgBin}/pg_ctl`, [
        "-D",
        data,
        "-l",
        resolve(local, "postgres.log"),
        "-o",
        `-k ${socket} -p 5548 -h ''`,
        "start",
      ]);
      env.NOC_MANAGED_PG = "1";
      env.NOC_PG_CTL = `${pgBin}/pg_ctl`;
      env.NOC_PG_DATA = data;
    }
    env.NOC_DATABASE_URL = `host=${socket} port=5548 dbname=postgres user=${process.env.USER || "postgres"} sslmode=disable`;
  }
  const credentialsPath = resolve(local, "dev-credentials.json");
  if (!existsSync(credentialsPath))
    writeFileSync(
      credentialsPath,
      JSON.stringify(
        {
          username: "operator@local",
          password: randomBytes(18).toString("base64url"),
        },
        null,
        2,
      ),
      { mode: 0o600 },
    );
  const credentials = JSON.parse(readFileSync(credentialsPath, "utf8"));
  env.NOC_BOOTSTRAP_USERNAME ||= credentials.username;
  env.NOC_BOOTSTRAP_PASSWORD ||= credentials.password;
  env.NOC_AUTH_MODE ||= "local";
  if (env.NOC_AUTH_MODE === "local") {
    const reviewerPath = resolve(local, "dev-reviewer-credentials.json");
    if (!existsSync(reviewerPath))
      writeFileSync(
        reviewerPath,
        JSON.stringify(
          {
            username: "reviewer@local",
            password: randomBytes(18).toString("base64url"),
            purpose: "Development approval testing; not independent human review.",
          },
          null,
          2,
        ),
        { mode: 0o600, flag: "wx" },
      );
    chmodSync(reviewerPath, 0o600);
    const reviewer = JSON.parse(readFileSync(reviewerPath, "utf8"));
    env.NOC_DEV_REVIEWER_USERNAME ||= reviewer.username;
    if (!env.NOC_DEV_REVIEWER_PASSWORD_FILE)
      env.NOC_DEV_REVIEWER_PASSWORD ||= reviewer.password;
  }
  env.NOC_DEV_MODE = "1";
  env.NOC_ADDR ||= "127.0.0.1:8728";
  env.NOC_PUBLIC_URL ||= "http://127.0.0.1:9258";
  env.NOC_SEED_DEMO ||= "1";
  env.NOC_RUN_WORKER ||= "1";
  mkdirSync(resolve(root, "bin"), { recursive: true });
  run(
    go,
    [
      "build",
      "-buildvcs=false",
      "-o",
      resolve(root, "bin/noc-api"),
      "./cmd/noc-api",
    ],
    {
      cwd: resolve(root, "backend"),
    },
  );
  launch(resolve(root, "bin/noc-api"), []);
  launch("npm", ["run", "dev"], { cwd: resolve(root, "frontend") });
  console.log(`AETHER ATLAS console: ${env.NOC_PUBLIC_URL}`);
  console.log(
    "Development sign-in credentials: .local/dev-credentials.json (local file, not logged).",
  );
  if (env.NOC_AUTH_MODE === "local")
    console.log(
      "Development reviewer login: .local/dev-reviewer-credentials.json (local file, not logged).",
    );
} catch (error) {
  console.error(error.message);
  shutdown(1);
}
