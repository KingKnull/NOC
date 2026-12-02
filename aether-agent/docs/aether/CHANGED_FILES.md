# Files changed by AGENT-FORK-001

2 December2026. This list distinguishes this increment from the pre-existing
untracked Telegraf snapshot and unrelated concurrent NOC work. All6,557 original
agent files remain byte-identical; their complete identities are in
[SOURCE_BASELINE.json](SOURCE_BASELINE.json). No original Telegraf file was edited.

## Parent repository records

| File | Contribution | SHA-256 of current whole file |
| --- | --- | --- |
| [docs/plans/AETHER-AGENT-FORK.md](../../../docs/plans/AETHER-AGENT-FORK.md) | New full-scope seven-stage plan and fourteen gates | `ce2846e0f2c4862cafe561937f9980149dacc2f01c4fbbd583e3388d9e80a348` |
| [docs/ARCHITECTURE_DECISIONS.md](../../../docs/ARCHITECTURE_DECISIONS.md) | Append ADR-054 only; existing/concurrent decisions preserved | `9b968e6a1fc01cfdc8ec4b4127c969cbfe1b088163acfea4b278b6a1560c6b39` |
| [task.md](../../../task.md) | Add AGENT-FORK-001 entry only; existing/concurrent tasks preserved | `515f36017ecb0e86cecc120a414313d664a8ea6164a86da0f293021ae64e1714` |
| [docs/PROJECT-STATUS.md](../../../docs/PROJECT-STATUS.md) | Add agent navigation/status paragraph only | `66ab0d1b8a80edb11f0f544154dba4be61bc6c44e797a6401b7cc4bb9154a6ec` |
| [docs/BUILD_STATUS.md](../../../docs/BUILD_STATUS.md) | Add agent increment only; existing/concurrent history preserved | `446f9096877675f0582b8f9a700cff16b99724ec58e0f4c2cdd2291faddb78c9` |

Parent-file hashes include preserved pre-existing/concurrent work; the contribution
column identifies this increment. They are not a claim that this agent authored
every difference in those files.

## New Aether source, design, tools and evidence

| File (relative to agent root) | Bytes | SHA-256 |
| --- | ---: | --- |
| [Makefile.aether](../../Makefile.aether) | 828 | `807ed9182e7671e8c5da35e4029c0207db76d212acabe3286945e82f88878862` |
| [cmd/aether-agent/main.go](../../cmd/aether-agent/main.go) | 5492 | `8dd1886c0afdfbbbe56cd24aedeffe534733cb7e0280d65defd2753e3c40ff53` |
| [cmd/aether-agent/main_test.go](../../cmd/aether-agent/main_test.go) | 3558 | `39b0b513176dc18cd0c4131bd31613ffb5031e3365e6d050c7a4caa298b6a942` |
| [docs/aether/AGENT_MANAGEMENT.md](AGENT_MANAGEMENT.md) | 3718 | `12cd2471367345e71e70e01b51f31748807ce0743fd5615059801c195941536f` |
| [docs/aether/ARCHITECTURE.md](ARCHITECTURE.md) | 4739 | `6ebf0e15abc451a5b46b27f3a7a2dcc446ae4014dc1434a355d82ffad9c6b168` |
| [docs/aether/DEPENDENCY_INVENTORY.json](DEPENDENCY_INVENTORY.json) | 73860 | `ebae043dfe3ce2a7f7a381fc2c154d2b2b323fa5f3b95d84305a60ed51e973c1` |
| [docs/aether/FORK_AUDIT.md](FORK_AUDIT.md) | 15207 | `75c424474f523d6071b52724a5c011a385de12f899792da66f13e8918e0e8213` |
| [docs/aether/MASTER_SPECIFICATION.md](MASTER_SPECIFICATION.md) | 22384 | `916311111e55821a6a31b2370d12f8b2ab0c949672a07219c90489ddc4667206` |
| [docs/aether/NETWORK_DISCOVERY.md](NETWORK_DISCOVERY.md) | 2723 | `c7ca4964c9fedec75e5fac237dbb768f966d850fd8ddc2501bd67fb9c4d028ad` |
| [docs/aether/PACKAGE_MAP.md](PACKAGE_MAP.md) | 31808 | `1fe8266c6bbe83f1fdcce351cde1ee330e0181b86197a9c2be07cea57fa815dd` |
| [docs/aether/README.md](README.md) | 5167 | `003b0b3b5154c9e45ebfb405cdd650b495519ac1059dfa5806b60a4edf150da6` |
| [docs/aether/RECOMMENDATIONS.md](RECOMMENDATIONS.md) | 1240 | `042841f3952a2bd7dee347acf2b42bf5165a46d8b70fe909bae91d8908b06a50` |
| [docs/aether/SOURCE_BASELINE.json](SOURCE_BASELINE.json) | 1214050 | `32439aedcca1e0107f6bdddffe10729248df16dee03a6876e549365a740b51c4` |
| [docs/aether/TELEMETRY_CONTRACT.md](TELEMETRY_CONTRACT.md) | 6456 | `91754ef7d5b4da792198725532a073930ad95c10015306a7d519642b5ed70536` |
| [docs/aether/TOPOLOGY_ENGINE.md](TOPOLOGY_ENGINE.md) | 2650 | `c51cd3262882ed62302d053c6068186e65180e1cf1083632459c894045b21fe6` |
| [docs/aether/UPSTREAM_STRATEGY.md](UPSTREAM_STRATEGY.md) | 5139 | `f00a1cf293cebec30cca6fb2c6977ed5e51dba3b082ba1e61535a2300f6bb3ba` |
| [docs/aether/VERIFICATION.md](VERIFICATION.md) | 17303 | `3df7510a464d0fc2ff21f9f4544f6eb672af889dd39c49978e0a8b3af4645bf1` |
| [docs/aether/evidence/baseline-all-registries-600s.log](evidence/baseline-all-registries-600s.log) | 19698 | `8c9adcd472b5448a75c28849405bdde38423127873c95e0833ed6e48a2d80643` |
| [docs/aether/evidence/baseline-auto-120s.log](evidence/baseline-auto-120s.log) | 7836 | `29ce3f296aa0902e1ee98248c05b18894dc34ca09a6b1280711947676e0002d5` |
| [docs/aether/evidence/baseline-custom.log](evidence/baseline-custom.log) | 38780 | `6de537c4686f7ac47aaa3cf18355b56e04465caf1435f29875de55287a1b5fbe` |
| [docs/aether/evidence/baseline-local-toolchain.log](evidence/baseline-local-toolchain.log) | 72 | `72bac88f7f596690206ab83568b6b9612d39e7aacd30fd9b67cfecb7f2d7e7ca` |
| [docs/aether/evidence/binary-buildinfo-final-20261202.txt](evidence/binary-buildinfo-final-20261202.txt) | 52195 | `a29180547896c1bd40aabb482643d202a1443603472af55d2abdc89f041b9b7c` |
| [docs/aether/evidence/binary-buildinfo-timing-final-20261202.txt](evidence/binary-buildinfo-timing-final-20261202.txt) | 52195 | `a29180547896c1bd40aabb482643d202a1443603472af55d2abdc89f041b9b7c` |
| [docs/aether/evidence/cli-build-identity-race-tests.json](evidence/cli-build-identity-race-tests.json) | 631 | `3141413bac7dc684c2cdf2afafc3d0b046944d3678d64b616fece5b5dd4fc024` |
| [docs/aether/evidence/cli-build-identity-race.jsonl](evidence/cli-build-identity-race.jsonl) | 4289 | `de3c271f4863594bedcf7bb9fb8b596726d93aae8087050abcf391caaa9f4454` |
| [docs/aether/evidence/cli-final-race-tests.json](evidence/cli-final-race-tests.json) | 631 | `3141413bac7dc684c2cdf2afafc3d0b046944d3678d64b616fece5b5dd4fc024` |
| [docs/aether/evidence/cli-final-race.jsonl](evidence/cli-final-race.jsonl) | 4287 | `2b1997c8136a0737041f6ff7219e284462513f3451b8b7da90b2e9cc6c1d8673` |
| [docs/aether/evidence/cli-initial-tests.json](evidence/cli-initial-tests.json) | 631 | `80b05c51ab166950a579da6d5cfe7bc2ce1430aa68a4624e86947c5be20e9d2d` |
| [docs/aether/evidence/cli-initial.jsonl](evidence/cli-initial.jsonl) | 4616 | `971a33c84d992db5391ada98697ebcb03da240cedf4bd1089a0714748de6225a` |
| [docs/aether/evidence/core-build-identity-tests.json](evidence/core-build-identity-tests.json) | 94825 | `710582793979378518e80ba146011a0d259fb84b959fc0ddebd8ef3af7c4e52f` |
| [docs/aether/evidence/core-build-identity.jsonl](evidence/core-build-identity.jsonl) | 652861 | `d4f1248dd21f1a9077b1fe505b6f650ea0959c68157d232b37404881cdcc3edb` |
| [docs/aether/evidence/core-skips-20261202.json](evidence/core-skips-20261202.json) | 7010 | `b250453631c7a25351b892250f01054df4be51bc240cfbc635ba5d59fd06481b` |
| [docs/aether/evidence/core-timing-final-tests.json](evidence/core-timing-final-tests.json) | 94991 | `b2ad7f1d3f422bbb8a88773da111763eaf13f29c321413ccf502d75edf27e364` |
| [docs/aether/evidence/core-timing-final.jsonl](evidence/core-timing-final.jsonl) | 653819 | `444a12b39a3b93c9870a8488f142de20d1e3b3cf5c7f64dbd5ff52203eefc98b` |
| [docs/aether/evidence/final-qa-20261202.json](evidence/final-qa-20261202.json) | 467 | `8ffd00164b4f6414e852173aac1e0b286e441ae69a1dcbbc110e0d9bbd6c2bc0` |
| [docs/aether/evidence/fixture-build.log](evidence/fixture-build.log) | 295 | `f6e64d12bd13fe735251323279bd3f265ff2bd5548a1a064d320187de9abbb9c` |
| [docs/aether/evidence/foundation-compile.log](evidence/foundation-compile.log) | 230 | `3820c065b3b2aacf154516355b54ba0a87a11547084bd68360fede8211a6be65` |
| [docs/aether/evidence/foundation-custom-final-tests.json](evidence/foundation-custom-final-tests.json) | 5433 | `8fb6e596844a40886b13f66e46679f26d0f06ba5674df0c452141c5276fe104b` |
| [docs/aether/evidence/foundation-custom-final.jsonl](evidence/foundation-custom-final.jsonl) | 34724 | `985deb44d4e2a0182b6b4e872a4fdd2cb98dc6513d4c7ba815328c8b8823491d` |
| [docs/aether/evidence/foundation-custom-race-tests.json](evidence/foundation-custom-race-tests.json) | 5433 | `3fe194e76f848b9f718d3c596cc5e36b03f950fc0922e2f90ae0baadd2111d2c` |
| [docs/aether/evidence/foundation-custom-race.jsonl](evidence/foundation-custom-race.jsonl) | 34727 | `8a79b961af91cc662dbd72664021f594be1a3de467e46c24af7181ef2823d9e5` |
| [docs/aether/evidence/foundation-custom-vet.log](evidence/foundation-custom-vet.log) | 0 | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |
| [docs/aether/evidence/foundation-initial-tests.json](evidence/foundation-initial-tests.json) | 4805 | `d6e4e93a843d444348c4689506241795bf03a5f0736b0c407d8754269dcba6fe` |
| [docs/aether/evidence/foundation-initial.jsonl](evidence/foundation-initial.jsonl) | 43024 | `4ebec558a69d96e5559956707d501b8269df6f5713a7016bcb48d50f331e6850` |
| [docs/aether/evidence/full-build-cached-retry.log](evidence/full-build-cached-retry.log) | 230 | `59f04fafc8a622d3885c5e9bdd60b1f25aa65159a0e2acce0faae6cea7e93790` |
| [docs/aether/evidence/full-build-initial.log](evidence/full-build-initial.log) | 279 | `139bef5e00dfbe4d9afd9e521ddb7b76a3477932e6779205ea179b9f8d89cd98` |
| [docs/aether/evidence/full-build-retry-20261202.json](evidence/full-build-retry-20261202.json) | 234 | `0611167577d5fc834577b3d76262d1838291f6716f80ea7389f92ddc47b7304d` |
| [docs/aether/evidence/full-core-final-tests.json](evidence/full-core-final-tests.json) | 94825 | `d42a8d6dca2110a292a906c088b0bd5ca372ebb52255dd7053eb2a125415a370` |
| [docs/aether/evidence/full-core-final.jsonl](evidence/full-core-final.jsonl) | 652859 | `cc99d3a483fdbfa0449577baabacfca68dcf514395e32e957e9bfc9f22e6f274` |
| [docs/aether/evidence/gofmt-final-20261202.txt](evidence/gofmt-final-20261202.txt) | 0 | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |
| [docs/aether/evidence/identity-build.log](evidence/identity-build.log) | 379 | `311fd9e46313d08410cb80f1c4aa5d09a6b060ef04ccceae57c78e90d9f94349` |
| [docs/aether/evidence/module-check-attempts-20261202.json](evidence/module-check-attempts-20261202.json) | 408 | `79e3fa0aefd0b3b9f352a3a2998efd4c734989607ac610454cacfdd98342073c` |
| [docs/aether/evidence/module-default-vet.log](evidence/module-default-vet.log) | 1452 | `cdd88b7950ea1074bcfc2de9c626862d9eef2bb7cb5605f732e643f73bc79c30` |
| [docs/aether/evidence/module-short-attempt.log](evidence/module-short-attempt.log) | 11643 | `4e9453133216562792766f378d1f21d3a8ffa50beee110bd7057f0fac60994e2` |
| [docs/aether/evidence/native-cli-process-20261202.json](evidence/native-cli-process-20261202.json) | 7720 | `1339939e070e9c6a24f046c64c2a3ae15b23831bb2c7a101c4e4df495de2adba` |
| [docs/aether/evidence/native-cli-process-final-20261202.json](evidence/native-cli-process-final-20261202.json) | 8032 | `a6017259ad3e06e9a5a8dda756c478ec8f4d20166520cc4a2a3f7342e450c557` |
| [docs/aether/evidence/native-cli-process-full-20261202.json](evidence/native-cli-process-full-20261202.json) | 7988 | `c43302c571a6e2527d7866afee1f928e0b38f929ac8d01bbf9a99d63f03cf54b` |
| [docs/aether/evidence/native-cli-process-provenance-final-20261202.json](evidence/native-cli-process-provenance-final-20261202.json) | 8030 | `7529e051d4f89061300e4d2be6d68b7dcf8b379b0bc5cc5746e2eebb1c8c6044` |
| [docs/aether/evidence/native-cli-process-timing-final-20261202.json](evidence/native-cli-process-timing-final-20261202.json) | 8042 | `10fda186a548739171efbe23032be4efa343ea1c1b1ae85515344c12e986abf9` |
| [docs/aether/evidence/provenance-build.log](evidence/provenance-build.log) | 395 | `205501a4702ae7c37061e9f4d35b3d1fd68cfd3774cc42786b3bd3f055fe07a0` |
| [docs/aether/evidence/source-check-final-20261202.json](evidence/source-check-final-20261202.json) | 81 | `d6274125fca104cecd767e19f2cf740d30c8ef58a26ab907411172325de8c254` |
| [docs/aether/evidence/source-identities-20261202.json](evidence/source-identities-20261202.json) | 3802 | `56d2cf6ecad809bccc5c06a2eca92622ab4a521dd123ad1d784bb9920534d2c8` |
| [docs/aether/evidence/test-log-index.json](evidence/test-log-index.json) | 6873 | `36aa8ab5907b43dda91104066c4775632a7fff5218dbcb79bbf4a554f65d10a3` |
| [docs/aether/evidence/timing-final-build.log](evidence/timing-final-build.log) | 395 | `205501a4702ae7c37061e9f4d35b3d1fd68cfd3774cc42786b3bd3f055fe07a0` |
| [docs/aether/evidence/timing-final-race-tests.json](evidence/timing-final-race-tests.json) | 5599 | `d6ba8aabf44c1c479c8db5cb32c1cbffed16d4616acaae832f4135bed66080b8` |
| [docs/aether/evidence/timing-final-race.jsonl](evidence/timing-final-race.jsonl) | 35700 | `0a0ef1b5806fb9806e06e275a509298bf48b46ec4850ddc65ecc18cd12cec2e1` |
| [docs/aether/evidence/timing-final-supported-vet.log](evidence/timing-final-supported-vet.log) | 59 | `606d963fec8fd66db76d1cef6cf847c64e8bd14a3590594c603429e6ffd431f5` |
| [docs/aether/evidence/timing-regression-before.log](evidence/timing-regression-before.log) | 330 | `bce43edd51a704e2b3385112298261da40f896eb3e10cf568312911f92dd309b` |
| [docs/aether/evidence/upstream-comparison-20261202.json](evidence/upstream-comparison-20261202.json) | 684 | `7605f1c38097d12fd885384c718df4594e9f918aadfa4f53012eab6a2e976c2c` |
| [docs/aether/evidence/upstream-supported-vet.log](evidence/upstream-supported-vet.log) | 59 | `606d963fec8fd66db76d1cef6cf847c64e8bd14a3590594c603429e6ffd431f5` |
| [internal/aether/state/platform_linux.go](../../internal/aether/state/platform_linux.go) | 1220 | `f607b09831687b618ae9072bed12f029e760f396f3da93c8922ce13a848cb04a` |
| [internal/aether/state/platform_other.go](../../internal/aether/state/platform_other.go) | 489 | `7c4ccb38cf8639c00c772b879fa1c6f65db9f32cfc8ea7f957a88ae94a776ac9` |
| [internal/aether/state/state.go](../../internal/aether/state/state.go) | 7448 | `01683cc73d9550a6a9b888373711aa79a9458d0c9541b962384c9cd9232b9a02` |
| [internal/aether/state/state_test.go](../../internal/aether/state/state_test.go) | 6139 | `d9c196ba35d00bba1a8880c9972e9c7965a518223a9226a3d93ad0d8273cc6a8` |
| [internal/aether/supervisor/supervisor.go](../../internal/aether/supervisor/supervisor.go) | 4454 | `0d0aa06a20821cfa2c66956e5caf9f000b4c8da39f80cc2fa7ea4d799f5583cd` |
| [internal/aether/supervisor/supervisor_test.go](../../internal/aether/supervisor/supervisor_test.go) | 5196 | `2aa3df957ae7244f13f142888d03c9fa4fa0a40497ba3368855c1d19e7c9d389` |
| [internal/aether/telegraf/runtime.go](../../internal/aether/telegraf/runtime.go) | 5843 | `a16d0e256a9d209e1afcd8ee1fa2d8a54d4d3546088df1c69add1f14c11243d4` |
| [internal/aether/telegraf/runtime_test.go](../../internal/aether/telegraf/runtime_test.go) | 5250 | `8b41ac3f8f4be0da60ab28a0a3a989b87d573b8a7bb4488f371fd5b27c46594c` |
| [scripts/aether/check_native_process.py](../../scripts/aether/check_native_process.py) | 5721 | `af56563f2153e1709595ea5a255a987a09111d0a85325de3888d76b7a41c660b` |
| [scripts/aether/source_inventory.py](../../scripts/aether/source_inventory.py) | 4399 | `142b02be0c5e8e0afbfd6309cc2c1f936e40af391666b35353e189489643d49d` |
| [docs/aether/CHANGED_FILES.md](CHANGED_FILES.md) | Self | Self hash omitted to avoid recursive identity |

## Local build artifacts

These files are ignored by the existing upstream `/build` rule. They are developer
artifacts, not signed/offline packages or installed services. Historical fixture
builds are not substitutes for the final default Linux binary.

| File | Role | SHA-256 |
| --- | --- | --- |
| `build/aether/aether-agent` | Final default Linux binary; full compiled registries | `df4c4febbd0d55edee582c560654c4f5442e6a0b070238c99b928c4c49a16fdc` |
| `build/aether/aether-agent-fixture` | Retained historical restricted-plugin fixture binary | `74264f6c4d4bdbaa40bc84a9d7ab9649eee5d858fb2411dfca7e26f24ade97a4` |
| `build/aether/aether-agent-stage4` | Current restricted-plugin CLI registry check; not a release artifact | `cbdc4c2622bdefd62815f51ec1110a77ef0aa178dd19ac223ea36babe0294ff3` |

## Stage4 follow-through in the current session

The following files were changed after the original AGENT-FORK-001 file
inventory above. Existing `internal/aether/transport` source was inspected and
tested; it was not modified in this follow-through.

| File | Change |
| --- | --- |
| `internal/aether/supervisor/supervisor.go` | Preserve and validate the prior producer-bound last confirmed export time across process restart |
| `internal/aether/supervisor/supervisor_test.go` | Add two-lifecycle restart regression for retained acknowledgement time |
| `internal/aether/telegraf/runtime_test.go` | Add TLS-fixture WAL replay coverage across an actual child-process kill and restart; child confirms queue drain after HTTP 204 |
| `internal/aether/transport/output_test.go` | Bound timeout-test server handler duration so fixture cleanup is deterministic |
| `docs/aether/TELEMETRY_CONTRACT.md` | Replace stale planned-transport finding with current component implementation and qualification limits |
| `docs/aether/VERIFICATION.md` | Record Stage4 source review, change, exact tests and remaining integration gate |
| `docs/aether/CHANGED_FILES.md` | Record this follow-through |

The process-restart test currently has size 15,607 bytes and SHA-256
`PROCESS_TEST_HASH_PENDING`; regenerate this identity after any further edits.
It exercises a local TLS fixture and the native Telegraf disk WAL, not the actual
NOC service or its managed host/disk guard.
