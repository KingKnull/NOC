import { randomBytes } from "node:crypto";
import { existsSync, mkdirSync, writeFileSync, chmodSync } from "node:fs";
import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { parseArgs } from "node:util";

const { values } = parseArgs({
  options: {
    host: { type: "string", default: "noc.local" },
    "identity-host": { type: "string", default: "identity.noc.local" },
    port: { type: "string", default: "443" },
    output: { type: "string", default: ".local/deployment" },
  },
});
for (const host of [values.host, values["identity-host"]]) {
  if (
    !/^(?=.{1,253}$)[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?$/.test(host) ||
    host.includes("..")
  )
    throw new Error("Use lowercase local DNS hostnames.");
}
if (values.host === values["identity-host"])
  throw new Error("Application and identity hosts must differ.");
if (
  !/^\d+$/.test(values.port) ||
  Number(values.port) < 1 ||
  Number(values.port) > 65535
)
  throw new Error("Invalid HTTPS port.");
const output = resolve(values.output);
if (existsSync(output))
  throw new Error(
    "Deployment configuration exists. Refusing to replace credentials/certificates.",
  );
mkdirSync(output, { recursive: true, mode: 0o700 });
const secrets = resolve(output, "secrets");
mkdirSync(secrets, { mode: 0o700 });
const secret = (name) => {
  const value = randomBytes(32).toString("base64url");
  writeFileSync(resolve(secrets, name), value + "\n", { mode: 0o600 });
  return value;
};
const pg = secret("postgres_password");
const runtime = secret("runtime_password");
const keycloak = secret("keycloak_db_password");
secret("keycloak_admin_password");
const oidc = secret("oidc_client_secret");
secret("metrics_token");
secret("telemetry_password");
// Enroll outgoing tokens on the approved gateways; callbacks use separate tokens.
for (const name of [
  "paging_token",
  "fallback_paging_token",
  "paging_callback_token",
  "fallback_paging_callback_token",
])
  secret(name);
writeFileSync(
  resolve(secrets, "runtime_database_url"),
  `postgres://noc_runtime:${runtime}@postgres:5432/noc?sslmode=disable\n`,
  { mode: 0o600 },
);
writeFileSync(
  resolve(secrets, "migration_database_url"),
  `postgres://noc_owner:${pg}@postgres:5432/noc?sslmode=disable\n`,
  { mode: 0o600 },
);
writeFileSync(
  resolve(output, "init-keycloak.sql"),
  `CREATE ROLE keycloak LOGIN NOSUPERUSER NOBYPASSRLS PASSWORD '${keycloak}';\nCREATE DATABASE keycloak OWNER keycloak;\n`,
  { mode: 0o600 },
);
const port = Number(values.port) === 443 ? "" : `:${values.port}`;
const publicURL = `https://${values.host}${port}`;
const identityURL = `https://${values["identity-host"]}${port}`;
writeFileSync(
  resolve(output, "compose.env"),
  `NOC_HOST=${values.host}\nNOC_IDENTITY_HOST=${values["identity-host"]}\nNOC_HTTPS_PORT=${values.port}\nNOC_PUBLIC_URL=${publicURL}\nNOC_IDENTITY_URL=${identityURL}\nNOC_BIND_ADDRESS=127.0.0.1\nNOC_APP_IMAGE=noc-os:0.1.0\n`,
  { mode: 0o600 },
);
writeFileSync(
  resolve(output, "realm.json"),
  JSON.stringify(
    {
      realm: "noc",
      enabled: true,
      registrationAllowed: false,
      resetPasswordAllowed: false,
      loginWithEmailAllowed: false,
      sslRequired: "all",
      bruteForceProtected: true,
      accessTokenLifespan: 300,
      clients: [
        {
          clientId: "noc-console",
          name: "Local NOC operator console",
          enabled: true,
          protocol: "openid-connect",
          publicClient: false,
          secret: oidc,
          standardFlowEnabled: true,
          directAccessGrantsEnabled: false,
          serviceAccountsEnabled: false,
          redirectUris: [`${publicURL}/auth/callback`],
          webOrigins: [publicURL],
          attributes: { "pkce.code.challenge.method": "S256" },
        },
      ],
    },
    null,
    2,
  ),
  { mode: 0o600 },
);
function openssl(args) {
  const result = spawnSync("openssl", args, { cwd: secrets, stdio: "pipe" });
  if (result.status !== 0)
    throw new Error("Local certificate generation failed. Check OpenSSL.");
}
writeFileSync(
  resolve(secrets, "site.ext"),
  `basicConstraints=critical,CA:FALSE\nkeyUsage=critical,digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\nsubjectAltName=DNS:${values.host},DNS:${values["identity-host"]}\n`,
  { mode: 0o600 },
);
openssl([
  "req",
  "-x509",
  "-newkey",
  "rsa:3072",
  "-sha256",
  "-days",
  "365",
  "-nodes",
  "-keyout",
  "root.key",
  "-out",
  "root.crt",
  "-subj",
  "/CN=NOC commissioning root",
  "-addext",
  "basicConstraints=critical,CA:TRUE",
  "-addext",
  "keyUsage=critical,keyCertSign,cRLSign",
]);
openssl([
  "req",
  "-new",
  "-newkey",
  "rsa:3072",
  "-nodes",
  "-keyout",
  "site.key",
  "-out",
  "site.csr",
  "-subj",
  `/CN=${values.host}`,
]);
openssl([
  "x509",
  "-req",
  "-in",
  "site.csr",
  "-CA",
  "root.crt",
  "-CAkey",
  "root.key",
  "-CAcreateserial",
  "-out",
  "site.crt",
  "-days",
  "90",
  "-sha256",
  "-extfile",
  "site.ext",
]);
for (const name of ["root.key", "site.key"])
  chmodSync(resolve(secrets, name), 0o600);
// Compose file bind-backed secrets and configuration require container read access.
// The enclosing host directories stay 0700; no private material is logged.
for (const name of [
  "runtime_database_url",
  "migration_database_url",
  "runtime_password",
  "postgres_password",
  "keycloak_db_password",
  "keycloak_admin_password",
  "oidc_client_secret",
  "metrics_token",
  "telemetry_password",
  "paging_token",
  "fallback_paging_token",
  "paging_callback_token",
  "fallback_paging_callback_token",
  "root.crt",
  "site.crt",
  "site.key",
])
  chmodSync(resolve(secrets, name), 0o644);
for (const name of ["realm.json", "init-keycloak.sql"])
  chmodSync(resolve(output, name), 0o644);
console.log(`Local deployment files created in ${output}.`);
console.log(`Operator URL: ${publicURL}. Identity URL: ${identityURL}.`);
console.log(
  "Credentials remain in the private deployment directory. Read docs/DEVELOPMENT.md for commissioning.",
);
