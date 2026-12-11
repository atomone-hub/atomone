# CHANGELOG

## Unreleased

### API BREAKING

### BUG FIXES

- Prevent bundling the wildcard symbol in `TxFeeExceptions` with other exceptions in `x/photon` [#352](https://github.com/atomone-hub/atomone/pull/352)
- Consume failed-tx gas in dynamic fee pricing [#364](https://github.com/atomone-hub/atomone/pull/364)
- Defer `x/coredaos` `MsgVetoProposal` deposit/vote cleanup to the module `EndBlocker` [#365](https://github.com/atomone-hub/atomone/pull/365)
- Always validate quorum check params [#371](https://github.com/atomone-hub/atomone/pull/371)
- Align the `x/gov` and `x/coredaos` LegacyAmino registrations with the proto `amino.name` [#387](https://github.com/atomone-hub/atomone/pull/387)

### DEPENDENCIES

- Bump Go to 1.26.11 and the dependencies flagged by `govulncheck` [#390](https://github.com/atomone-hub/atomone/pull/390)
- Bump the AtomOne SDK to a version with time-based minting [#389](https://github.com/atomone-hub/atomone/pull/389)
- Bump CometBFT to v0.38.25 [#394](https://github.com/atomone-hub/atomone/pull/394)
- Bump the OpenTelemetry and `gorilla/websocket` dependencies flagged by `govulncheck` [#396](https://github.com/atomone-hub/atomone/pull/396)

### FEATURES

- Build `atomoned` without CGO or the `ledger` build tag, relying on the SDK's CGO-free Ledger support ([atomone-sdk#127](https://github.com/atomone-hub/atomone-sdk/pull/127)) [#372](https://github.com/atomone-hub/atomone/pull/372)

### STATE BREAKING

- Mint ATONE in proportion to elapsed block time, capped at the new `max_block_elapsed` param (ADR-007) [#389](https://github.com/atomone-hub/atomone/pull/389)
- fix(10-gno): bind validator addresses to pubkeys and bound PartSetHeader.Total during conversion [#367](https://github.com/atomone-hub/atomone/pull/367)
- fix(10-gno): compare light-client trust level without int64 narrowing [#388](https://github.com/atomone-hub/atomone/pull/388)
- Shorten the `amino.name` of `x/coredaos` `MsgExtendVotingPeriod` to fit the Ledger name length limit [#387](https://github.com/atomone-hub/atomone/pull/387)
- Re-space the ADR-001 quorum checks when a Core DAO extends the voting period [#398](https://github.com/atomone-hub/atomone/pull/398)
- Disable `SIGN_MODE_DIRECT_AUX` [#399](https://github.com/atomone-hub/atomone/pull/399)

### IMPROVEMENTS

- Migrate `x/coredaos` away from atomone `x/gov` wrapper [#353](https://github.com/atomone-hub/atomone/pull/353)
- Move oversightDAO update bundling prevention from the ante to a coredaos gov hook [#354](https://github.com/atomone-hub/atomone/pull/354)
- Reject proposals that delegate `x/coredaos` `MsgUpdateParams` via authz [358](https://github.com/atomone-hub/atomone/pull/358)

## v4.1.0

*Jul 27th, 2026*

### BUG FIXES

- Update AtomOne SDK to v0.500.2 [#360](https://github.com/atomone-hub/atomone/pull/360)

## v4.0.1

*Jul 22nd, 2026*

### BUG FIXES

- Register legacy IBC gov proposal content types in atomone gov fork [#356](https://github.com/atomone-hub/atomone/pull/356)

## v4.0.0

*Jun 23nd, 2026*

### API BREAKING

### BUG FIXES

- Use `TruncateInt` to compute `uphotonToMint` [#250](https://github.com/atomone-hub/atomone/pull/250)
- Fix missing ICA controller configuration [#257](https://github.com/atomone-hub/atomone/pull/257)
- Fix wrapper converters for `x/gov` [#276](https://github.com/atomone-hub/atomone/pull/276)
- Add min-stake filtering for cosmos-sdk votes in the gov ante handler [#279](https://github.com/atomone-hub/atomone/pull/279)
- Prevent the designated authority to be set as the Oversight or Steering DAO address [#314](https://github.com/atomone-hub/atomone/pull/314)
- Oversight DAO and Steering DAO addresses cannot be the same [#309](https://github.com/atomone-hub/atomone/pull/309)
- Fix broken testnet subcommands [#337](https://github.com/atomone-hub/atomone/pull/337)
- Use checked addition when computing `10-gno` light client delay periods to avoid `uint64` overflow bypassing the delay gate [#341](https://github.com/atomone-hub/atomone/pull/341)
- Validate `10-gno` validator sets during conversion (reject negative/zero voting power, duplicate addresses, and out-of-bounds totals) to prevent forged light client updates [#341](https://github.com/atomone-hub/atomone/pull/341)
- Limit `authz.MsgExec` nesting depth for ante decorators and coredaos veto message [#344](https://github.com/atomone-hub/atomone/pull/344)

### DEPENDENCIES

- Upgrade Cosmos SDK to the Atom One `v0.50` fork (`v0.500.1`) [#348](https://github.com/atomone-hub/atomone/pull/348)
- Upgrade CometBFT to v0.38.19 to fix security issue (ASA-2025-003) [#234](https://github.com/atomone-hub/atomone/pull/234)
- Upgrade CometBFT to v0.38.21 to fix security issue (CSA-2026-001) [#270](https://github.com/atomone-hub/atomone/pull/270)
- Upgrade CometBFT to v0.38.23 to fix security issue [#332](https://github.com/atomone-hub/atomone/pull/332)
- Upgrade ibc-go to v10.7.0 [#343](https://github.com/atomone-hub/atomone/pull/343)
- Upgrade Go to 1.26.4 to fix standard library security issues reported by `govulncheck` [#343](https://github.com/atomone-hub/atomone/pull/343)
- Upgrade `golang.org/x/net`, `google.golang.org/grpc`, `github.com/go-jose/go-jose/v4`, `github.com/go-viper/mapstructure/v2`, and `github.com/ethereum/go-ethereum` to fix security issues reported by `govulncheck` [#343](https://github.com/atomone-hub/atomone/pull/343)

### FEATURES

- Migrate `x/gov` fork from Atom One to Atom One SDK [#248](https://github.com/atomone-hub/atomone/pull/248)
- Add governors to `x/gov` module [#258](https://github.com/atomone-hub/atomone/pull/258)
- Prevent Oversight DAO from vetoing proposals that include a change to the Oversight DAO address [#275](https://github.com/atomone-hub/atomone/pull/275) [#299](https://github.com/atomone-hub/atomone/pull/299)
- Set chain-wide `MaxCommissionRate` and `MinCommissionRate` to 5% and update validator commission rates accordingly [#300](https://github.com/atomone-hub/atomone/pull/300)
- Prevent Oversight DAO change to be bundled in proposals [#316](https://github.com/atomone-hub/atomone/pull/316)
- Migrate `x/dynamicfee` from Atom One to Atom One SDK [#322](https://github.com/atomone-hub/atomone/pull/322)
- Add 10-gno to IBC allowed clients [#333](https://github.com/atomone-hub/atomone/pull/333)

### STATE BREAKING

### IMPROVEMENTS

- Reorder ante handlers to verify signatures and deduct fees before doing any tx related stateful checks [#274](https://github.com/atomone-hub/atomone/pull/274)

## v3.0.3

*Oct 20th, 2025*

### DEPENDENCIES

- Upgrade CometBFT to v0.37.16 to fix security issue (ASA-2025-003) [#233](https://github.com/atomone-hub/atomone/pull/233)

## v3.0.2

*Oct 1st, 2025*

### API BREAKING

- CLI: the `photon mint` command now takes the `to_address` as first argument [#222](https://github.com/atomone-hub/atomone/pull/222)

## v3.0.1

*Aug 22th, 2025*

### BUG FIXES

- Fix wrong denom for minDeposit and minInitialDeposit [#205](https://github.com/atomone-hub/atomone/pull/205)

## v3.0.0

*Aug 4th, 2025*

### BUG FIXES

- Handle `maxBlockGas` in ConsensusParam set to 0 or -1 [#180](https://github.com/atomone-hub/atomone/pull/180)
- Remove dependency on `ConsensusParamKeeper` from `x/dynamicfee` [#179](https://github.com/atomone-hub/atomone/pull/179)
- Remove condition returning uninitialized `math.LegacyDec` in `x/gov` [#176](https://github.com/atomone-hub/atomone/pull/176)
- Return zero if max-min <= 0 for certain generated params in `x/gov` simulation [#168](https://github.com/atomone-hub/atomone/pull/168)
- Gracefully handle failure to unpack a `sdk.Msg` in `ProposalKinds` for `x/gov` [#167](https://github.com/atomone-hub/atomone/pull/167)
- Prevent setting `TargetBlockUtilization` to 0 in `x/dynamicfee` [#166](https://github.com/atomone-hub/atomone/pull/166)
- Ensure that quorum caps are consistent (max >= min) [#163](https://github.com/atomone-hub/atomone/pull/163)
- Change `getQuorumAndThreshold` in `x/gov` to return highest quorum and threshold [#161](https://github.com/atomone-hub/atomone/pull/161)
- Add add boundary checks for unified diffs for constitution amendments [#147](https://github.com/atomone-hub/atomone/pull/147)

### DEPENDENCIES

- Remove `statik` dependency in favor of `go:embed` for swagger UI assets [#193](https://github.com/atomone-hub/atomone/pull/193)

### FEATURES

- Add upgrade code to mint photon from 50% of bond denom funds of Community Pool and 90% of Treasury DAO address [#157](https://github.com/atomone-hub/atomone/pull/157) [#189](https://github.com/atomone-hub/atomone/pull/189)
- Make `x/gov` quorum dynamic [#135](https://github.com/atomone-hub/atomone/pull/135)
- Add the `x/dynamicfee` module and use the EIP-15559 AIMD algorithm [#114](https://github.com/atomone-hub/atomone/pull/114) [#170](https://github.com/atomone-hub/atomone/pull/170)
- Make `x/gov` proposals deposits dynamic [#69](https://github.com/atomone-hub/atomone/pull/69)
- Burn proposals deposit if percentage of no votes > `params.BurnDepositNoThreshold` when tallying [#90](https://github.com/atomone-hub/atomone/pull/90)

## v2.0.0

*May 1st, 2025*

### BUG FIXES

- Fix swagger generation [#38](https://github.com/atomone-hub/atomone/pull/38)
- Fix vuln GO-2024-3279 [#60](https://github.com/atomone-hub/atomone/pull/60)
- Fix vuln GO-2024-3112 and GO-2024-2951 [#62](https://github.com/atomone-hub/atomone/pull/62)
- Fix vuln GHSA-8wcc-m6j2-qxvm [#67](https://github.com/atomone-hub/atomone/pull/67)
- (x/gov): Fix proposal converter from v1 to v1beta1 when proposal has no
  messages [#102](https://github.com/atomone-hub/atomone/pull/102)

### FEATURES

- Add the photon module and use photon as the only fee denom [#57](https://github.com/atomone-hub/atomone/pull/57)

### DEPENDENCIES

- Upgrade CometBFT to v0.37.15 to fix securities issues (ASA-2025-001, ASA-2025-002) [#78](https://github.com/atomone-hub/atomone/pull/78)
- Remove `x/crisis` [#93](https://github.com/atomone-hub/atomone/pull/93)
- Upgrade ibc-go to v7.10.0 to fix ASA-2025-004 and ISA-2025-001 [#84](https://github.com/atomone-hub/atomone/pull/84) [#85](https://github.com/atomone-hub/atomone/pull/85) [#98](https://github.com/atomone-hub/atomone/pull/98)
- Upgrade Cosmos SDK to v0.47.17 [#98](https://github.com/atomone-hub/atomone/pull/98)

### IMPROVEMENTS

- (x/gov): override MinVotingPeriod with ldflags [#63](https://github.com/atomone-hub/atomone/pull/63)
- (CLI): backport `tx simulate` from cosmos-sdk v0.50.x and remove unused/misleading flags from `tx broadcast` [#109](https://github.com/atomone-hub/atomone/pull/109)

## v1.0.0

*Sep 26th, 2024*

### FEATURES

- Fork the gaia codebase and renamed it to AtomOne [d49b8634](https://github.com/atomone-hub/atomone/commit/d49b86344c3ee42f5182278601c6ce2bd1eff48e)
- Remove ICS [9e75d78b](https://github.com/atomone-hub/atomone/commit/9e75d78bd6adc490acee869ac98217a1623a9c6d) [#29](https://github.com/atomone-hub/atomone/pull/29)
- Remove x/metaprotocols module [8cc9a025](https://github.com/atomone-hub/atomone/commit/8cc9a02587c96f819d346673e40b4b683f3c0f5b)
- Add reproducible builds [707f1426](https://github.com/atomone-hub/atomone/commit/707f142613794e1fc8dc6371390d003f9245a457) [#24](https://github.com/atomone-hub/atomone/pull/24)
- Fork x/gov [ca0724f0](https://github.com/atomone-hub/atomone/commit/ca0724f036f077ffd3b2efc2a43db2ed98ad885e)
- Disable validator vote inheritance [#5](https://github.com/atomone-hub/atomone/pull/5)
- Remove usage of v1.ValidatorGovInfo [#7](https://github.com/atomone-hub/atomone/pull/7)
- Add x/gov/types [#8](https://github.com/atomone-hub/atomone/pull/8)
- Remove No With Veto, and set default pass threshold to 2/3 and quorum to 25% [#9](https://github.com/atomone-hub/atomone/pull/9)
- Change min voting period to 3 weeks [#10](https://github.com/atomone-hub/atomone/pull/10)
- Add constitution amendment and law proposals with specific quorum and pass thresholds [#11](https://github.com/atomone-hub/atomone/pull/11) [#20](https://github.com/atomone-hub/atomone/pull/20) [#25](https://github.com/atomone-hub/atomone/pull/25)
- Add late quorum voting period extension [#13](https://github.com/atomone-hub/atomone/pull/12)
- Add a minimum amount per deposit [#13](https://github.com/atomone-hub/atomone/pull/13)
- Add constitution to x/gov [#15](https://github.com/atomone-hub/atomone/pull/15)
