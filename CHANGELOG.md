# [3.0.0](https://github.com/lmarqs/terraform-ui/compare/v2.13.4...v3.0.0) (2026-12-30)


* feat(plan)!: exit 0 when there are changes, as terraform plan does ([5206e99](https://github.com/lmarqs/terraform-ui/commit/5206e99c8a2d3be78c796c38db01528f922858ea)), closes [#278](https://github.com/lmarqs/terraform-ui/issues/278)


### BREAKING CHANGES

* `tfui plan` exits 0 when the plan has changes, where it exited 2. Add `-detailed-exitcode` to get the old exit codes: 0 without changes, 1 on an error and 2 with changes.

## [2.13.4](https://github.com/lmarqs/terraform-ui/compare/v2.13.3...v2.13.4) (2026-12-30)


### Bug Fixes

* **apply:** list every address that an apply destroys or replaces ([4b038ed](https://github.com/lmarqs/terraform-ui/commit/4b038ed814e60fddfee5645aaa2d87304b738490))
* **plan,risk:** show a loaded plan that failed as any plan, under the line that says so ([4eb2a4d](https://github.com/lmarqs/terraform-ui/commit/4eb2a4d5174582f116d44e8c0ee0267065241ca5))
* **plan:** claim nothing about the changes that a failed plan does not have ([7e94556](https://github.com/lmarqs/terraform-ui/commit/7e94556a63583f115caf4d17d15cc7ba90c8cee4))
* **risk:** assess a plan with the policy as it was read ([7cf178a](https://github.com/lmarqs/terraform-ui/commit/7cf178a56c7f0e9fd7ecd22feb8908387e87bd3d))

## [2.13.3](https://github.com/lmarqs/terraform-ui/compare/v2.13.2...v2.13.3) (2026-12-30)


### Bug Fixes

* **phantom,risk:** show characters that do not print in one way in every view ([02c3180](https://github.com/lmarqs/terraform-ui/commit/02c3180f92627c3890ca4c7648831af69942ba56))
* **plan:** review, assess and apply a plan with -json as without it ([2e38473](https://github.com/lmarqs/terraform-ui/commit/2e38473fd563a214f7d40aceaa336b0e3248a753))

## [2.13.2](https://github.com/lmarqs/terraform-ui/compare/v2.13.1...v2.13.2) (2026-12-30)


### Bug Fixes

* **state:** answer and exit after tfui state taint and untaint ([8c3a1cd](https://github.com/lmarqs/terraform-ui/commit/8c3a1cd0717ca3eaeefd336eb30a553c01fa9d89)), closes [#358](https://github.com/lmarqs/terraform-ui/issues/358)

## [2.13.1](https://github.com/lmarqs/terraform-ui/compare/v2.13.0...v2.13.1) (2026-12-30)


### Bug Fixes

* **macro:** keep a pasted no-break space in the tape of a session ([c213e85](https://github.com/lmarqs/terraform-ui/commit/c213e85c8ca58a0e340c167476b0763ce5822ab9))
* **plan:** close the actions of pinned resources when an apply removes the pins ([c18565b](https://github.com/lmarqs/terraform-ui/commit/c18565bb1c59e49b4c32a83d4d22c5aa63d37624))
* **plan:** recognize -destroy and -refresh-only behind -- ([7679a0f](https://github.com/lmarqs/terraform-ui/commit/7679a0fee500c1c105529c96b4cc733be1c611ad))
* **state:** show what terraform answers to a removal ([8eafc96](https://github.com/lmarqs/terraform-ui/commit/8eafc96f8a62cd5416a2c9e75886ecd25b53a0e8))

# [2.13.0](https://github.com/lmarqs/terraform-ui/compare/v2.12.3...v2.13.0) (2026-12-30)


### Bug Fixes

* **cli:** make tfui -target a target of every plan of the session, also a module ([#339](https://github.com/lmarqs/terraform-ui/issues/339)) ([4b78d1f](https://github.com/lmarqs/terraform-ui/commit/4b78d1f7f66efa6604fbbe1d4bb9364593022a6e))
* **console:** record no command for Console in a macro or dry run ([#356](https://github.com/lmarqs/terraform-ui/issues/356)) ([fcaff45](https://github.com/lmarqs/terraform-ui/commit/fcaff4565cdfcae71eb0bb2a46172a3ec1f42f10))
* **macro:** record every key you press in the tape of a session ([#355](https://github.com/lmarqs/terraform-ui/issues/355)) ([7e50610](https://github.com/lmarqs/terraform-ui/commit/7e506107fb10dbc8f8e390045b4ee1825664f7c6))
* **plan,apply:** give the plan loaded with -plan to terraform, which says why it cannot apply it ([#347](https://github.com/lmarqs/terraform-ui/issues/347)) ([b4ed63a](https://github.com/lmarqs/terraform-ui/commit/b4ed63a500792cd71d34a33821c292ca02ae99ba))
* **plan,state:** keep a revealed value until you close the details ([#343](https://github.com/lmarqs/terraform-ui/issues/343)) ([df2eb67](https://github.com/lmarqs/terraform-ui/commit/df2eb67592b0227564a4029db71fffa699024cb7))
* **plan,state:** show what works on your pins when the list is empty ([#345](https://github.com/lmarqs/terraform-ui/issues/345)) ([42310a0](https://github.com/lmarqs/terraform-ui/commit/42310a0a61caab9cb3ca260e1dc673242bae7770))
* **plan:** keep your pins when a plan finishes ([#340](https://github.com/lmarqs/terraform-ui/issues/340)) ([c189143](https://github.com/lmarqs/terraform-ui/commit/c189143d2cbea5be1fe2eb9ea9eb503dced4d7f2))
* **plan:** show the actions and the replan notice when a plan has no changes ([#352](https://github.com/lmarqs/terraform-ui/issues/352)) ([5ef7f3f](https://github.com/lmarqs/terraform-ui/commit/5ef7f3f6fab623adeb46e1aeb913376d323f2dfc))
* **plan:** tell a refresh-only plan by the flag it ran with ([#353](https://github.com/lmarqs/terraform-ui/issues/353)) ([fbb39e6](https://github.com/lmarqs/terraform-ui/commit/fbb39e6047ef202dfb94680dec6305c1d680bf55))
* **state:** keep the pins of State apart from the targets of Plan ([#342](https://github.com/lmarqs/terraform-ui/issues/342)) ([a8f47bc](https://github.com/lmarqs/terraform-ui/commit/a8f47bcfba9aea565fc2913a6d652e4fa10e3f6b))
* **state:** remove all pinned resources with one terraform state rm ([#341](https://github.com/lmarqs/terraform-ui/issues/341)) ([3acb2e8](https://github.com/lmarqs/terraform-ui/commit/3acb2e8d53a23c65c3d6f1c8de7bd263b420a2f6))


### Features

* **apply:** apply a saved plan with tfui apply FILE ([#348](https://github.com/lmarqs/terraform-ui/issues/348)) ([c452f0f](https://github.com/lmarqs/terraform-ui/commit/c452f0f6844c9df9e371555d16a07b806ab91238))
* **plan,apply:** plan and apply a destroy with -destroy ([#350](https://github.com/lmarqs/terraform-ui/issues/350)) ([fd52913](https://github.com/lmarqs/terraform-ui/commit/fd52913b09b68c7bb05e1086b8df5dbbfe9355a4))
* **plan,apply:** show what changed outside terraform with -refresh-only ([#351](https://github.com/lmarqs/terraform-ui/issues/351)) ([c4bd271](https://github.com/lmarqs/terraform-ui/commit/c4bd27179fbf635e4c44fb797917e12bda940299))

## [2.12.3](https://github.com/lmarqs/terraform-ui/compare/v2.12.2...v2.12.3) (2026-12-29)


### Bug Fixes

* **init:** pass a switch that you change in the form on with its value ([#337](https://github.com/lmarqs/terraform-ui/issues/337)) ([f152504](https://github.com/lmarqs/terraform-ui/commit/f152504af121ea82e05c95223fdb5868c216ef12))

## [2.12.2](https://github.com/lmarqs/terraform-ui/compare/v2.12.1...v2.12.2) (2026-12-29)


### Bug Fixes

* **cli:** print terraform's own answer in workspace show and list, and record both commands ([#336](https://github.com/lmarqs/terraform-ui/issues/336)) ([013cfe6](https://github.com/lmarqs/terraform-ui/commit/013cfe6c7adde2f1ac7592bb4a00bbe958ffb2a6))

## [2.12.1](https://github.com/lmarqs/terraform-ui/compare/v2.12.0...v2.12.1) (2026-12-29)


### Bug Fixes

* **cli:** change the state file that you name with -state in taint, untaint, import and workspace new ([#335](https://github.com/lmarqs/terraform-ui/issues/335)) ([5319de0](https://github.com/lmarqs/terraform-ui/commit/5319de0ddb04fa4fb193cd6a0eed6e2245cbbfdc))

# [2.12.0](https://github.com/lmarqs/terraform-ui/compare/v2.11.0...v2.12.0) (2026-12-29)


### Features

* **init:** take every flag of terraform init and pass it on as you type it ([#334](https://github.com/lmarqs/terraform-ui/issues/334)) ([7f578ce](https://github.com/lmarqs/terraform-ui/commit/7f578ce27bd73c4adc1b47704a3e604069568d4c))

# [2.11.0](https://github.com/lmarqs/terraform-ui/compare/v2.10.0...v2.11.0) (2026-12-29)


### Features

* **cli:** pass the flags of import, taint, validate, output, workspace and force-unlock on to terraform ([#333](https://github.com/lmarqs/terraform-ui/issues/333)) ([143db53](https://github.com/lmarqs/terraform-ui/commit/143db53bf2572153cd6e02d3f15d6b588374abe7))

# [2.10.0](https://github.com/lmarqs/terraform-ui/compare/v2.9.0...v2.10.0) (2026-12-29)


### Features

* **views:** work in other views while terraform runs ([#330](https://github.com/lmarqs/terraform-ui/issues/330)) ([ce450e3](https://github.com/lmarqs/terraform-ui/commit/ce450e35bdd214b38e8c376e09e395b1e7b4c191))

# [2.9.0](https://github.com/lmarqs/terraform-ui/compare/v2.8.0...v2.9.0) (2026-12-29)


### Features

* **pins:** change the pins while terraform runs ([#328](https://github.com/lmarqs/terraform-ui/issues/328)) ([fed7ff6](https://github.com/lmarqs/terraform-ui/commit/fed7ff6a1e0fede37710e19c0c0787364fcedbaf))

# [2.8.0](https://github.com/lmarqs/terraform-ui/compare/v2.7.3...v2.8.0) (2026-12-29)


### Features

* **cli:** pass the flags of plan and apply on to terraform as you type them ([#314](https://github.com/lmarqs/terraform-ui/issues/314)) ([3a7f1f3](https://github.com/lmarqs/terraform-ui/commit/3a7f1f3c168354fe9a129d4b20e6ecee1b43106a))

## [2.7.3](https://github.com/lmarqs/terraform-ui/compare/v2.7.2...v2.7.3) (2026-12-29)


### Bug Fixes

* **exec:** pass terraform only the flags you chose, and let TF_WORKSPACE work ([#310](https://github.com/lmarqs/terraform-ui/issues/310)) ([38557c1](https://github.com/lmarqs/terraform-ui/commit/38557c1deaacf4480b3775768e664d873621948d)), closes [#269](https://github.com/lmarqs/terraform-ui/issues/269)

## [2.7.2](https://github.com/lmarqs/terraform-ui/compare/v2.7.1...v2.7.2) (2026-12-29)


### Bug Fixes

* **plan:** keep the temporary plan file private and short-lived ([7ffb8b4](https://github.com/lmarqs/terraform-ui/commit/7ffb8b4dfd8546d083e337fa39d13dae0d05e60f))
* **plan:** let recorded plan commands run after tfui has ended ([b2635aa](https://github.com/lmarqs/terraform-ui/commit/b2635aabad3c00eebb13689085e2cc6cb7c20c78))
* **risk:** clean up after its plan when tfui is told twice to stop ([a57fb54](https://github.com/lmarqs/terraform-ui/commit/a57fb54772adb74f69df77b230992acdef7fb8f7))

## [2.7.1](https://github.com/lmarqs/terraform-ui/compare/v2.7.0...v2.7.1) (2026-12-29)


### Bug Fixes

* **state:** show a sensitive value at once with x ([#302](https://github.com/lmarqs/terraform-ui/issues/302)) ([5f67a38](https://github.com/lmarqs/terraform-ui/commit/5f67a38269a42efe776b881978aed04c5c4be503)), closes [#274](https://github.com/lmarqs/terraform-ui/issues/274)

# [2.7.0](https://github.com/lmarqs/terraform-ui/compare/v2.6.1...v2.7.0) (2026-12-29)


### Features

* **state:** run every verb of terraform state in terraform ([#301](https://github.com/lmarqs/terraform-ui/issues/301)) ([c2d9eec](https://github.com/lmarqs/terraform-ui/commit/c2d9eecec872f3a0e3eb87e05c68c89f31965153)), closes [#274](https://github.com/lmarqs/terraform-ui/issues/274)

## [2.6.1](https://github.com/lmarqs/terraform-ui/compare/v2.6.0...v2.6.1) (2026-12-29)


### Bug Fixes

* **state:** show a state file as terraform does, and never the live state in its place ([#300](https://github.com/lmarqs/terraform-ui/issues/300)) ([19d7de4](https://github.com/lmarqs/terraform-ui/commit/19d7de476708eb3958549abc3e0823d225df2160)), closes [#274](https://github.com/lmarqs/terraform-ui/issues/274)

# [2.6.0](https://github.com/lmarqs/terraform-ui/compare/v2.5.6...v2.6.0) (2026-12-29)


### Features

* **output:** print one output with a name and -raw, as terraform does ([#299](https://github.com/lmarqs/terraform-ui/issues/299)) ([c0fb5a3](https://github.com/lmarqs/terraform-ui/commit/c0fb5a305dedb1c3f24c51901bcb3be1bd75de94)), closes [#274](https://github.com/lmarqs/terraform-ui/issues/274)

## [2.5.6](https://github.com/lmarqs/terraform-ui/compare/v2.5.5...v2.5.6) (2026-12-29)


### Bug Fixes

* **cli:** take a tape without ./, and send a new workspace name to terraform as typed ([#295](https://github.com/lmarqs/terraform-ui/issues/295)) ([bec043e](https://github.com/lmarqs/terraform-ui/commit/bec043ea75f317c67574f6bf07d3b414c1725acf)), closes [#275](https://github.com/lmarqs/terraform-ui/issues/275)

## [2.5.5](https://github.com/lmarqs/terraform-ui/compare/v2.5.4...v2.5.5) (2026-12-29)


### Bug Fixes

* **config:** one form for the errors of tfui.hcl, and leave values to terraform ([#296](https://github.com/lmarqs/terraform-ui/issues/296)) ([e573450](https://github.com/lmarqs/terraform-ui/commit/e573450608be640244e9f9b49d3eba6af382aab4)), closes [#275](https://github.com/lmarqs/terraform-ui/issues/275)

## [2.5.4](https://github.com/lmarqs/terraform-ui/compare/v2.5.3...v2.5.4) (2026-12-29)


### Bug Fixes

* **workspace,force-unlock:** wait for terraform after Ctrl+C ([#294](https://github.com/lmarqs/terraform-ui/issues/294)) ([2365209](https://github.com/lmarqs/terraform-ui/commit/2365209ce8fb6ec0902d8b15cec0f1e7e1afe1e2)), closes [#269](https://github.com/lmarqs/terraform-ui/issues/269)

## [2.5.3](https://github.com/lmarqs/terraform-ui/compare/v2.5.2...v2.5.3) (2026-12-29)


### Bug Fixes

* **exec:** let TF_CLI_ARGS reach the commands that change the state ([#293](https://github.com/lmarqs/terraform-ui/issues/293)) ([681b990](https://github.com/lmarqs/terraform-ui/commit/681b99066ab093e630731c820e91859eaf3c4641)), closes [#269](https://github.com/lmarqs/terraform-ui/issues/269)

## [2.5.2](https://github.com/lmarqs/terraform-ui/compare/v2.5.1...v2.5.2) (2026-12-29)


### Bug Fixes

* **plan:** count and list changes as terraform does ([#286](https://github.com/lmarqs/terraform-ui/issues/286)) ([0911aad](https://github.com/lmarqs/terraform-ui/commit/0911aad5f5fe9a0445ed88ee829867eaf25d6277)), closes [#263](https://github.com/lmarqs/terraform-ui/issues/263)

## [2.5.1](https://github.com/lmarqs/terraform-ui/compare/v2.5.0...v2.5.1) (2026-12-29)


### Bug Fixes

* **force-unlock:** let terraform ask before it removes a lock ([#284](https://github.com/lmarqs/terraform-ui/issues/284)) ([92dd9f6](https://github.com/lmarqs/terraform-ui/commit/92dd9f64b76b94c6d752c26f3eb3f9d130127d9c)), closes [#261](https://github.com/lmarqs/terraform-ui/issues/261)
* **phantom:** show a list in a new order as an ordinary update ([#285](https://github.com/lmarqs/terraform-ui/issues/285)) ([9b91b92](https://github.com/lmarqs/terraform-ui/commit/9b91b92d486a6b8dcc06105c3e7f785730cc014f)), closes [#264](https://github.com/lmarqs/terraform-ui/issues/264)
* **plan,state:** show a sensitive value with x while tfui records ([#283](https://github.com/lmarqs/terraform-ui/issues/283)) ([36b1596](https://github.com/lmarqs/terraform-ui/commit/36b159658781fe3becae98697bb3bdef378b97f1)), closes [#265](https://github.com/lmarqs/terraform-ui/issues/265)
* **validate:** print terraform's JSON for an invalid configuration ([#282](https://github.com/lmarqs/terraform-ui/issues/282)) ([423ac53](https://github.com/lmarqs/terraform-ui/commit/423ac53b807c172a898642f742dde0ba095e6e29)), closes [#262](https://github.com/lmarqs/terraform-ui/issues/262)

# [2.5.0](https://github.com/lmarqs/terraform-ui/compare/v2.4.0...v2.5.0) (2026-12-29)


### Features

* **plan:** add -refresh and -replace ([#259](https://github.com/lmarqs/terraform-ui/issues/259)) ([1099e97](https://github.com/lmarqs/terraform-ui/commit/1099e978e9bbe34556258bbaf544179a2b9a31f1)), closes [#27](https://github.com/lmarqs/terraform-ui/issues/27)

# [2.4.0](https://github.com/lmarqs/terraform-ui/compare/v2.3.0...v2.4.0) (2026-12-29)


### Features

* **cli:** read variables from a file with -var-file on plan and apply ([#258](https://github.com/lmarqs/terraform-ui/issues/258)) ([aa5d128](https://github.com/lmarqs/terraform-ui/commit/aa5d1288fd212649a931022f9c94a7fd0da3342b)), closes [#27](https://github.com/lmarqs/terraform-ui/issues/27)

# [2.3.0](https://github.com/lmarqs/terraform-ui/compare/v2.2.0...v2.3.0) (2026-12-29)


### Features

* **cli:** set -var and -parallelism on plan and apply ([#257](https://github.com/lmarqs/terraform-ui/issues/257)) ([34652f2](https://github.com/lmarqs/terraform-ui/commit/34652f2e98fbcbedf5be05d5dc9481c37573966e)), closes [#27](https://github.com/lmarqs/terraform-ui/issues/27)

# [2.2.0](https://github.com/lmarqs/terraform-ui/compare/v2.1.0...v2.2.0) (2026-12-29)


### Features

* show line diffs, reveal one sensitive value, and find a resource by value ([#255](https://github.com/lmarqs/terraform-ui/issues/255)) ([80a50a9](https://github.com/lmarqs/terraform-ui/commit/80a50a93c9c3aa6d6de10ec5e9b891834f23f6ca))

# [2.1.0](https://github.com/lmarqs/terraform-ui/compare/v2.0.17...v2.1.0) (2026-12-28)


### Features

* **state:** hide sensitive values, and mark phantom changes in plan text ([#254](https://github.com/lmarqs/terraform-ui/issues/254)) ([568a0d3](https://github.com/lmarqs/terraform-ui/commit/568a0d389d78fae965b7611389d8df92fc75d815))

## [2.0.17](https://github.com/lmarqs/terraform-ui/compare/v2.0.16...v2.0.17) (2026-12-28)


### Bug Fixes

* **tui:** give Esc one meaning while a view runs terraform ([#251](https://github.com/lmarqs/terraform-ui/issues/251)) ([51860f8](https://github.com/lmarqs/terraform-ui/commit/51860f8312ce7c5b28fef1e142b851ae2392e8a8)), closes [#244](https://github.com/lmarqs/terraform-ui/issues/244)
* **tui:** open a running view again, and let no run cancel another ([#250](https://github.com/lmarqs/terraform-ui/issues/250)) ([379676c](https://github.com/lmarqs/terraform-ui/commit/379676c57440d4e72e4550bb438d29411da5bdeb)), closes [#244](https://github.com/lmarqs/terraform-ui/issues/244)

## [2.0.16](https://github.com/lmarqs/terraform-ui/compare/v2.0.15...v2.0.16) (2026-12-28)


### Bug Fixes

* **plan:** say when a plan failed, and keep terraform's errors and action counts ([#248](https://github.com/lmarqs/terraform-ui/issues/248)) ([75ee810](https://github.com/lmarqs/terraform-ui/commit/75ee81019d18aa37a1cb5373899319e9ec8653a0)), closes [#244](https://github.com/lmarqs/terraform-ui/issues/244)

## [2.0.15](https://github.com/lmarqs/terraform-ui/compare/v2.0.14...v2.0.15) (2026-12-28)


### Bug Fixes

* **tui:** keep Init's question and form on screen, and drop an old plan in time ([#247](https://github.com/lmarqs/terraform-ui/issues/247)) ([48ee617](https://github.com/lmarqs/terraform-ui/commit/48ee6175091a45ea42037501524bcf1f4ca3ddf1)), closes [#244](https://github.com/lmarqs/terraform-ui/issues/244)

## [2.0.14](https://github.com/lmarqs/terraform-ui/compare/v2.0.13...v2.0.14) (2026-12-28)


### Bug Fixes

* **tui:** show every address a confirmation acts on ([#241](https://github.com/lmarqs/terraform-ui/issues/241)) ([0417194](https://github.com/lmarqs/terraform-ui/commit/04171946daa5563f2b3de52ce3cbc1dae00f620d))

## [2.0.13](https://github.com/lmarqs/terraform-ui/compare/v2.0.12...v2.0.13) (2026-12-28)


### Bug Fixes

* **browser:** keep the pinned-only view when unpin all is refused ([919a9aa](https://github.com/lmarqs/terraform-ui/commit/919a9aa6e12b4e4d4963eb6740255e273e8a0998))
* **sdk:** keep the log going while the cancel question is open ([4ff9215](https://github.com/lmarqs/terraform-ui/commit/4ff9215af53349fc8b8439be96af24c1775fea36))
* **state:** keep Plan closed until a change's plan invalidation arrives ([de78759](https://github.com/lmarqs/terraform-ui/commit/de78759db36cbea2a02f6c33dbc7362149843de5))
* **taint:** exit 0 when the user quits right after a change that succeeded ([08ad7ae](https://github.com/lmarqs/terraform-ui/commit/08ad7ae8e8a5743d1719ff354155bc26000a1a10))
* **tui:** cancel terraform on the first ctrl+c over its log, then ask before quitting ([8c4bde1](https://github.com/lmarqs/terraform-ui/commit/8c4bde1a1a85f733564138e5bd45ee8a55ebe1ff))
* **tui:** do not panic on a frame whose type cannot be compared ([f261e02](https://github.com/lmarqs/terraform-ui/commit/f261e02c80afbfac785a64bf1f76aef644cfd5bf))
* **tui:** drop a late request after a sub-view opened and closed ([ebaf3ad](https://github.com/lmarqs/terraform-ui/commit/ebaf3add40f21348d38a82108fa6d52b6b249daa))
* **tui:** hint no p plan after a taint, untaint or import in a verb session ([52d0caf](https://github.com/lmarqs/terraform-ui/commit/52d0cafe6276f822a32a35b2b37a458cdd217193))
* **tui:** name ctrl+c, not :q!, when a standalone run is busy ([4b56303](https://github.com/lmarqs/terraform-ui/commit/4b56303a79ae96cbe1019081adaad0cc78318ce9))
* **tui:** quit at once on y at the quit question, and on ctrl+c over an ended log ([b52e419](https://github.com/lmarqs/terraform-ui/commit/b52e4194c3fd1d6eb26ae632249fd3c4e3df7959))
* **tui:** quit on ctrl+c at a prompt, the command bar or an overlay ([7f72ab9](https://github.com/lmarqs/terraform-ui/commit/7f72ab93b10be8492630ff2bd5a8e8514a49ae81))
* **tui:** replan an analysis view that a late plan invalidation reset ([09064e2](https://github.com/lmarqs/terraform-ui/commit/09064e2d934c9d90050bcc05b505047a46bb8044))

## [2.0.12](https://github.com/lmarqs/terraform-ui/compare/v2.0.11...v2.0.12) (2026-12-28)


### Bug Fixes

* **apply:** apply a reviewed plan where terraform refuses variables with it ([d8d14a4](https://github.com/lmarqs/terraform-ui/commit/d8d14a4a2e64d075e89496357fb2c050136470af))
* **exec:** keep terraform's version out of the plan output ([74e6019](https://github.com/lmarqs/terraform-ui/commit/74e6019b9015800fcdfd677dded06b015bdce0c0))
* **exec:** pass TF_LOG on to every terraform command when TF_LOG_PATH is set ([5f92214](https://github.com/lmarqs/terraform-ui/commit/5f922147db3b5cce537e45e3db594d46dbcbdb7d))
* **log:** keep terraform's output of a failed command out of the debug log ([e7f6217](https://github.com/lmarqs/terraform-ui/commit/e7f621706538dbd5f732fbe782f96ea4b60fe72f))
* **workspace:** pass an explicit -lock=true and -lock-timeout=0s to terraform ([18b12e4](https://github.com/lmarqs/terraform-ui/commit/18b12e4517d7b0a6a081cae37f885e6640214fd7))

## [2.0.11](https://github.com/lmarqs/terraform-ui/compare/v2.0.10...v2.0.11) (2026-12-28)


### Bug Fixes

* **logging:** keep session.log's content when it cannot be made private ([e6b2771](https://github.com/lmarqs/terraform-ui/commit/e6b27719693cd75e152120b2f4d9661e1f4b6f55))
* **logging:** make an existing session.log private ([f539c11](https://github.com/lmarqs/terraform-ui/commit/f539c113620ccee97651c9877560cdb0fed6568e))
* **macro:** keep an existing file's content when it cannot be made private ([dc34364](https://github.com/lmarqs/terraform-ui/commit/dc34364cccfc66f3524ea7e2ba3e0f8d2803454b))

## [2.0.10](https://github.com/lmarqs/terraform-ui/compare/v2.0.9...v2.0.10) (2026-12-28)


### Bug Fixes

* **import:** close a palette import when the pins change ([a90b74d](https://github.com/lmarqs/terraform-ui/commit/a90b74da962efae063bd17b253be497c4b7c58bb))
* **state:** keep the inspect error in the list, on one line ([c57dc66](https://github.com/lmarqs/terraform-ui/commit/c57dc664adc00c5ad60b30d5074fb32f44a9857f))
* **state:** keep the list when a batch delete has nothing to remove ([34a0405](https://github.com/lmarqs/terraform-ui/commit/34a04050ca18f3b5691988565e9066b6bb2a0383))
* **state:** print an empty loaded list after a failed removal ([41035f2](https://github.com/lmarqs/terraform-ui/commit/41035f2aa0feb84f1487fdd17cbc7e82cd96ca57))
* **state:** print the loaded list after a failed removal ([a8aa413](https://github.com/lmarqs/terraform-ui/commit/a8aa413a75dde73ba724bdea1e069a386ad60322))
* **state:** refuse to move a pin that matches no listed resource ([58d0067](https://github.com/lmarqs/terraform-ui/commit/58d0067520e23c14a58306d858061c03f94df5e5))
* **state:** show the inspect error without the address, also in an empty view ([06a6628](https://github.com/lmarqs/terraform-ui/commit/06a662853741bccc4aa662b6f0d4733ee3de2fe6))
* **state:** show why inspecting a resource failed ([bc69769](https://github.com/lmarqs/terraform-ui/commit/bc697690920ec71cca666ca3e7b372dd68cebcfa))
* **state:** write nothing to stdout when state -json fails ([f6160ae](https://github.com/lmarqs/terraform-ui/commit/f6160ae293f7a7107b681b7ec8ca7f3a6ffb5412))
* **taint:** continue a retry with the address that failed ([0ff779d](https://github.com/lmarqs/terraform-ui/commit/0ff779d4f0c401f483c3d54bf725523ab500b727))

## [2.0.9](https://github.com/lmarqs/terraform-ui/compare/v2.0.8...v2.0.9) (2026-12-28)


### Bug Fixes

* **plan:** escape control characters in a structured import identity ([1933321](https://github.com/lmarqs/terraform-ui/commit/19333212a3efeaacf7ff14e72ab03a1b8b22ed01))
* **plan:** expand collapsed groups before an apply ([2e444e5](https://github.com/lmarqs/terraform-ui/commit/2e444e5503d2f35818e2b06df3514fcb39acbc20))
* **plan:** offer edit, taint and untaint only on a resource ([732abae](https://github.com/lmarqs/terraform-ui/commit/732abae55d50bccd3e9bc59e3b12f45f82f4d552))
* **plan:** say when a loaded plan covers only its targets ([b0e4002](https://github.com/lmarqs/terraform-ui/commit/b0e40021b0c68c15a5de67b353bf8cb2bb672262))
* **plan:** show the provider actions that applying invokes ([35f7b12](https://github.com/lmarqs/terraform-ui/commit/35f7b12950a761162faa43ea572030fcd0b7b857))
* **plan:** stop showing the risk of an invalidated plan ([262d314](https://github.com/lmarqs/terraform-ui/commit/262d3147d72944fb9ae7c2ddc392e81995f3e96f))

## [2.0.8](https://github.com/lmarqs/terraform-ui/compare/v2.0.7...v2.0.8) (2026-12-28)


### Bug Fixes

* **risk:** show the first group's heading when the selection returns to the top ([239e5ba](https://github.com/lmarqs/terraform-ui/commit/239e5ba7a19822a5d29c4089c05f023a4dcd9a00))
* **ui:** mark only the selected chdir and wrap unchanged text once ([b01be5d](https://github.com/lmarqs/terraform-ui/commit/b01be5d499fe6585d7c859ed3faa9e017197e849))

## [2.0.7](https://github.com/lmarqs/terraform-ui/compare/v2.0.6...v2.0.7) (2026-12-27)


### Bug Fixes

* **console:** keep the history when only the pins change ([5f9aedc](https://github.com/lmarqs/terraform-ui/commit/5f9aedcb733f1a058b1a0fa59365043434c1e876))
* keep the -target pins when the startup picker is reopened ([15e0d1b](https://github.com/lmarqs/terraform-ui/commit/15e0d1be03f9e79c0da59bb53e050645722f887d))
* keep the pins on the way Home ([cf0513d](https://github.com/lmarqs/terraform-ui/commit/cf0513d7aecb03ca4082ac99a367832844f0cdd2))
* **navigation:** drop a finished chdir picker from the return path ([3674345](https://github.com/lmarqs/terraform-ui/commit/36743458d0a9652662ae3af7f23aaf166cc0bd42))

## [2.0.6](https://github.com/lmarqs/terraform-ui/compare/v2.0.5...v2.0.6) (2026-12-27)


### Bug Fixes

* give every terraform command the settings it has a flag for ([27e722b](https://github.com/lmarqs/terraform-ui/commit/27e722b2754d64ef6fd10cb90facbae98efcbd4d))
* **macro:** record workspace and force-unlock instead of running them ([b8ecfcb](https://github.com/lmarqs/terraform-ui/commit/b8ecfcbab74c0b0c55ebc3cdbbfb89fb16a8a54a)), closes [#239](https://github.com/lmarqs/terraform-ui/issues/239)
* **workspace:** lock as tfui.hcl says in workspace new and delete ([53dbb3f](https://github.com/lmarqs/terraform-ui/commit/53dbb3f635a0810e460ad5d3581d9bee1cfab5ba))

## [2.0.5](https://github.com/lmarqs/terraform-ui/compare/v2.0.4...v2.0.5) (2026-12-27)


### Bug Fixes

* apply the settings of the workspace that terraform has selected ([618f966](https://github.com/lmarqs/terraform-ui/commit/618f966314655ce20f798bcdd88bff753da1c693))
* **cli:** exit with the signal's code while the workspace is read ([9487831](https://github.com/lmarqs/terraform-ui/commit/9487831f3f301992b2eef7881d2273d6810ec072))
* **cli:** honor a disabled version command beside a rejected tfui.hcl ([c991fd1](https://github.com/lmarqs/terraform-ui/commit/c991fd10f10dd52a89fac91af9b7fb4e4d7f046d))
* **cli:** run the commands that need no settings beside a rejected tfui.hcl ([4548aec](https://github.com/lmarqs/terraform-ui/commit/4548aecc476d2fd692a437b73646a387ff0e1c09))
* **cli:** stop on a disabled verb and on a member file without a root file ([2757065](https://github.com/lmarqs/terraform-ui/commit/2757065b1c34f08e8847a6f3a9b4e4f4cfed3cc8))
* **config:** hand the directory that the user names on as given ([16bac23](https://github.com/lmarqs/terraform-ui/commit/16bac233846eb9ec945cbab7eb6f51d6f54653d8))
* **config:** load the settings of startup and every switch the same way ([01e2bb2](https://github.com/lmarqs/terraform-ui/commit/01e2bb2d568b227980887401df9170535c1281da))
* **config:** name the setting and its place in tfui.hcl errors ([d6940bc](https://github.com/lmarqs/terraform-ui/commit/d6940bcd7ea931864d751b7b46ad306e27f2caef))
* **config:** reject a malformed workspace pattern ([b467334](https://github.com/lmarqs/terraform-ui/commit/b46733439720e166b8cebde9e7ea3f6da8342f6e))
* **config:** reject settings tfui.hcl would otherwise lose ([207f301](https://github.com/lmarqs/terraform-ui/commit/207f301bcfe18249d36b0200f9fcd20ffc3ea07c))
* **config:** reject values that tfui.hcl accepted and then dropped ([7dfe0d6](https://github.com/lmarqs/terraform-ui/commit/7dfe0d60f292406b4377a7b0a5db7f5d517e1809))
* **config:** run nothing when a lone member no longer loads ([6ca7a15](https://github.com/lmarqs/terraform-ui/commit/6ca7a1579418c8ca040f2077a1729c554a70bcfe))
* **config:** run terraform in the directory that the user names ([c801cc8](https://github.com/lmarqs/terraform-ui/commit/c801cc8b3f6b878e3fc9019102cebff74d2f33c6))
* **config:** stop on a blank workspace name and a broken project root ([d65df2e](https://github.com/lmarqs/terraform-ui/commit/d65df2e47e3a16522b4e1897d7c05a93c474c329))
* **config:** stop on a member tfui.hcl that does not load ([77683ca](https://github.com/lmarqs/terraform-ui/commit/77683cad5c008d52ff38ac3134007175e63e840d))
* **macro:** record only the keys that the App accepts ([ac5af83](https://github.com/lmarqs/terraform-ui/commit/ac5af836219b986c5b2c0045e0782a373d9afbb8))
* **plan:** say when the risk of the shown plan was not assessed ([d112a05](https://github.com/lmarqs/terraform-ui/commit/d112a051a571aa1efff977fd4d617e936ab6ab53))
* **plugins:** reject plugin options and ids nobody reads ([c49136c](https://github.com/lmarqs/terraform-ui/commit/c49136c879f0fcb2e6dc91fbdeb5c59701b01d7f))
* **ui:** let a later request end a pick that waits for its workspace ([2fba985](https://github.com/lmarqs/terraform-ui/commit/2fba985fa7e6cf41759dd86cdd3de32d3fdf9720))
* **ui:** start no terraform work before the workspace is known ([b909879](https://github.com/lmarqs/terraform-ui/commit/b90987909786654e724e804e0c7e5c1b1943d8ea))
* **ui:** start nothing after the user quits ([227676c](https://github.com/lmarqs/terraform-ui/commit/227676c178c7a9e1ca591740b7c7ec2f080c2998))
* **workspace:** load the settings before terraform changes the workspace ([99ee780](https://github.com/lmarqs/terraform-ui/commit/99ee780f126453655264ed7ca7cc467843071540))

## [2.0.4](https://github.com/lmarqs/terraform-ui/compare/v2.0.3...v2.0.4) (2026-12-27)


### Bug Fixes

* refuse TF_WORKSPACE before reading a piped plan or state ([e96c14c](https://github.com/lmarqs/terraform-ui/commit/e96c14ccc702a51c05731c6a1c776119bf5916c4))
* stop before terraform runs when TF_WORKSPACE is set ([8360ff2](https://github.com/lmarqs/terraform-ui/commit/8360ff24476c31e21915cc492ab104748fab8205)), closes [#238](https://github.com/lmarqs/terraform-ui/issues/238)

## [2.0.3](https://github.com/lmarqs/terraform-ui/compare/v2.0.2...v2.0.3) (2026-12-27)


### Bug Fixes

* **plan:** keep the command line's targets and lock flags on a replan ([1d6e400](https://github.com/lmarqs/terraform-ui/commit/1d6e400105e5f18395a2d52f5723e17f8a481d12))

## [2.0.2](https://github.com/lmarqs/terraform-ui/compare/v2.0.1...v2.0.2) (2026-12-27)


### Bug Fixes

* **output:** escape DEL and C1 characters in structured values ([bc4c769](https://github.com/lmarqs/terraform-ui/commit/bc4c769f2a9caa6ac91a0203faf4c15b727e23bb))
* **output:** keep every digit of a number ([f8a65b8](https://github.com/lmarqs/terraform-ui/commit/f8a65b8f5c7b295e1fcb4952f37c06b2d0bc9ff5))
* **output:** show values as JSON instead of Go syntax ([215c7b3](https://github.com/lmarqs/terraform-ui/commit/215c7b3719ce641dcbac9840b9beeddf5d8a513b))
* **output:** stop the type from disclosing a sensitive output's keys ([fef82f7](https://github.com/lmarqs/terraform-ui/commit/fef82f7ff3894f729358d1b06d348ca8b4fbaa96))

## [2.0.1](https://github.com/lmarqs/terraform-ui/compare/v2.0.0...v2.0.1) (2026-12-27)


### Bug Fixes

* **plan:** keep plan -json in JSON mode after another view ([576dccd](https://github.com/lmarqs/terraform-ui/commit/576dccd593d3507ee66fae6495bd523953d24238))
* **plan:** print no earlier JSON plan after a refresh ([57aafb4](https://github.com/lmarqs/terraform-ui/commit/57aafb44a889b82bfa7a38f00ff5177ce5b884c2))
* **plan:** say why a clean plan cannot be applied ([0ff0753](https://github.com/lmarqs/terraform-ui/commit/0ff0753e0ad0d434269ac9e65b7693a4f11f6773))
* **plan:** show the plan of tfui plan -json ([4e21704](https://github.com/lmarqs/terraform-ui/commit/4e217049f8b8271df828b020929b960228263a15))

# [2.0.0](https://github.com/lmarqs/terraform-ui/compare/v1.42.2...v2.0.0) (2026-12-27)


* feat(config)!: reject the targets option of plugin "plan" ([9f74bd2](https://github.com/lmarqs/terraform-ui/commit/9f74bd25e4d1878c409006c1c870b5e7d989c20b))


### Bug Fixes

* **app:** quit a standalone verb when Esc closes its last frame ([38fb429](https://github.com/lmarqs/terraform-ui/commit/38fb429696df58987ac4b22f46221b3eb6bb4c87))
* **app:** start a standalone verb once a change begun from Home has ended ([85eb310](https://github.com/lmarqs/terraform-ui/commit/85eb310742f74bd978ba615f51d98900769a13cb))
* **app:** start a standalone verb without the views opened before it ([ad4fdf0](https://github.com/lmarqs/terraform-ui/commit/ad4fdf078c923703b2a9e52d676f7dbd67c9a631))
* **config:** reject plan targets set outside defaults ([e81e69f](https://github.com/lmarqs/terraform-ui/commit/e81e69f62a9b6b2cc8a69cea201ec710b9d2cdb6))
* **plan:** print the plan given with -plan for plan -json ([6a13853](https://github.com/lmarqs/terraform-ui/commit/6a13853c11741329cf87a47eda8398e067b75103))


### BREAKING CHANGES

* tfui stops with an error when tfui.hcl sets `targets` on plugin "plan". Remove the option, and use -target or pins to plan or apply only some resources.

Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>

## [1.42.2](https://github.com/lmarqs/terraform-ui/compare/v1.42.1...v1.42.2) (2026-12-27)


### Bug Fixes

* **cli:** refuse tfui apply -auto-approve with a plan loaded from JSON ([f7e270d](https://github.com/lmarqs/terraform-ui/commit/f7e270d32919aa2f04be4915c68bdc4196809657))
* **cli:** refuse tfui apply with a plan loaded from JSON ([b645b15](https://github.com/lmarqs/terraform-ui/commit/b645b159216148bad894925f70b1a5556438faa6))
* **plan:** refuse to apply a plan that has no plan file ([7222ab1](https://github.com/lmarqs/terraform-ui/commit/7222ab196435f32318372ee952ef2bae4918debe))

## [1.42.1](https://github.com/lmarqs/terraform-ui/compare/v1.42.0...v1.42.1) (2026-12-27)


### Bug Fixes

* **app:** deliver a plan that finished before an earlier one unpinned ([fc5c933](https://github.com/lmarqs/terraform-ui/commit/fc5c933f37b2ff92e4dd3172ad6a2802dfde890c))
* **app:** end what an early key planned when a standalone verb learns its workspace ([27b7db6](https://github.com/lmarqs/terraform-ui/commit/27b7db6ee352d6bb0361e97f63b280abd4249318))
* **app:** keep results planned after an invalidation when the user goes home ([957ec41](https://github.com/lmarqs/terraform-ui/commit/957ec41bf5dba8a21748cc5d9a4d429f2577240c))

# [1.42.0](https://github.com/lmarqs/terraform-ui/compare/v1.41.2...v1.42.0) (2026-12-27)


### Bug Fixes

* **apply:** clear the used pins with the result ([6e95956](https://github.com/lmarqs/terraform-ui/commit/6e9595601458d3c93cdb0627e0abd13bfb46e140))
* **apply:** do not offer the used plan again after a failed apply ([98f94c5](https://github.com/lmarqs/terraform-ui/commit/98f94c5b2ac57cb7b4d9b8826ff8b84f27f27028))
* **apply:** end the applied plan with its result ([954858a](https://github.com/lmarqs/terraform-ui/commit/954858a514f90f0285443126f5764afbd714fe70))
* **apply:** return from the log to the result ([01386c0](https://github.com/lmarqs/terraform-ui/commit/01386c00284a9b009d2b3c819666d52ac77e84c8))


### Features

* **apply:** show the resource counts on the success screen ([9a101ba](https://github.com/lmarqs/terraform-ui/commit/9a101ba555f25a632a87dc775aeb1292fb8753fa))

## [1.41.2](https://github.com/lmarqs/terraform-ui/compare/v1.41.1...v1.41.2) (2026-12-27)


### Bug Fixes

* **apply:** wrap the count of destroyed resources before measuring it ([05589f6](https://github.com/lmarqs/terraform-ui/commit/05589f6b47735e3113922f1a8269e9a50fe2fc2d))
* **plan:** keep the review notice in a short pane ([ff1c871](https://github.com/lmarqs/terraform-ui/commit/ff1c871134337f3f0b8eb1a751280f13b4929bd8))
* **ui:** close only the picker that asked for a Context switch ([98ae65b](https://github.com/lmarqs/terraform-ui/commit/98ae65bc6cca60568e8b6bd40a462deae8fd0044))
* **workspace:** stay in the list after s ([ca17834](https://github.com/lmarqs/terraform-ui/commit/ca17834db9454bd1406c09fd4e88cd50daf9c602))

## [1.41.1](https://github.com/lmarqs/terraform-ui/compare/v1.41.0...v1.41.1) (2026-12-26)


### Bug Fixes

* **plan:** show the new plan before a asks to apply it ([fb55852](https://github.com/lmarqs/terraform-ui/commit/fb5585238106361715a7c09536ac648930e69836))
* **plan:** word the review notice so that it holds for any replan ([5126f5d](https://github.com/lmarqs/terraform-ui/commit/5126f5d6a39cc4f46b8a1de98ea46cab8465ff77))
* **state:** count instances only while the list shows them ([2e3dc86](https://github.com/lmarqs/terraform-ui/commit/2e3dc8636640413a97a304559a2a8db9ca78f121))
* **state:** name every instance a delete without an instance key removes ([704f224](https://github.com/lmarqs/terraform-ui/commit/704f224564b85a126f9c276b22d42b5a2a43cfeb))

# [1.41.0](https://github.com/lmarqs/terraform-ui/compare/v1.40.1...v1.41.0) (2026-12-26)


### Bug Fixes

* **ui:** keep the selection in view inside a tall item ([6613986](https://github.com/lmarqs/terraform-ui/commit/6613986822d01594509475c3d32ca195c7f47e56)), closes [#214](https://github.com/lmarqs/terraform-ui/issues/214)
* **ui:** page without a gap between two screens ([26e5f01](https://github.com/lmarqs/terraform-ui/commit/26e5f01efd1a9928fee607c56d036d0407edc210))


### Features

* **ui:** map movement keys in one place ([8cc78dd](https://github.com/lmarqs/terraform-ui/commit/8cc78dd29f853eac622f374e683b9a16d9e66f38))
* **ui:** page through every list, details view and log ([e561a77](https://github.com/lmarqs/terraform-ui/commit/e561a771f49b13e6730278f870d197f315587b8d)), closes [#214](https://github.com/lmarqs/terraform-ui/issues/214)

## [1.40.1](https://github.com/lmarqs/terraform-ui/compare/v1.40.0...v1.40.1) (2026-12-26)


### Bug Fixes

* **init:** report the last finished run, not the screen ([59814c1](https://github.com/lmarqs/terraform-ui/commit/59814c197acd903c876827cb6da5549929dfa4ea))
* **init:** run init in a headless run without flags ([cb24235](https://github.com/lmarqs/terraform-ui/commit/cb242352f3020f063128df2c25352befccda3e04))
* **output:** report a failed terraform output on stderr and exit 1 ([a5df4d3](https://github.com/lmarqs/terraform-ui/commit/a5df4d3e25364f4026fdcb3be6fc628bb2d1b4bb))
* **ui:** hint Esc on analysis views that cover a view ([2c0d6e4](https://github.com/lmarqs/terraform-ui/commit/2c0d6e446884ed2b49018d8ca5db0c42b09c8c03))

# [1.40.0](https://github.com/lmarqs/terraform-ui/compare/v1.39.0...v1.40.0) (2026-12-26)


### Bug Fixes

* **cli:** exit 130 when esc leaves a standalone view that still loads ([70acb9c](https://github.com/lmarqs/terraform-ui/commit/70acb9c913723377c450318b87c9b1dd569d8a86))
* **init:** start terraform in the key that accepts it ([a8cf7eb](https://github.com/lmarqs/terraform-ui/commit/a8cf7eb0c86f4d953564c0ea67128657b12f4ac5)), closes [#215](https://github.com/lmarqs/terraform-ui/issues/215)
* **init:** stay busy when q closes the log of a running init ([55f32cd](https://github.com/lmarqs/terraform-ui/commit/55f32cd8d4c0c13547f32f33292a933acf4716cc))
* keep filter text and move destinations out of the debug log ([306f47a](https://github.com/lmarqs/terraform-ui/commit/306f47af5c64755ce9830b15295beb3e2e3213dc))
* **sdk:** accept only the runner's own action result ([c31d32d](https://github.com/lmarqs/terraform-ui/commit/c31d32d5cc3f8e48a1df4aac01a98484c3de52ad))
* **ui:** drop a late batch refusal after the user moved on ([12a462f](https://github.com/lmarqs/terraform-ui/commit/12a462f30e5a23036bff619d705c3138ef49cd31))
* **ui:** drop a request whose view the user has left ([b86daf8](https://github.com/lmarqs/terraform-ui/commit/b86daf8aef35df4023bc8cb025d50ae492d4f980)), closes [#215](https://github.com/lmarqs/terraform-ui/issues/215)
* **ui:** drop what a covered view leaves behind ([017a01f](https://github.com/lmarqs/terraform-ui/commit/017a01f1d5c8e44b41485a8fb00b7de199bfb4a9)), closes [#215](https://github.com/lmarqs/terraform-ui/issues/215)
* **ui:** keep a covered view when a command opens it again ([26587bf](https://github.com/lmarqs/terraform-ui/commit/26587bfd9b452fb34fbc2013f368afa2fb8a816b))
* **ui:** keep a key on the details it was pressed in ([476e66d](https://github.com/lmarqs/terraform-ui/commit/476e66d6cf74e97f0145387809ad71620ef30c72))
* **ui:** keep late requests out of a new Context, prompt or view ([180dcbe](https://github.com/lmarqs/terraform-ui/commit/180dcbefe43354393a8b23da12ad7cec201816de))
* **ui:** let an analysis view cover the workspace picker while it lists ([cce8188](https://github.com/lmarqs/terraform-ui/commit/cce818823e4e39b580384c0ec60ef47bb0d7662a))
* **ui:** return to an analysis view that is already open below ([93bc7f4](https://github.com/lmarqs/terraform-ui/commit/93bc7f4abb5ecaa2329daa94c45669a3ccafb5de))
* **workspace:** draw the delete question and drop cancelled lists ([f58daf1](https://github.com/lmarqs/terraform-ui/commit/f58daf1a408592b0a611b7590b426d0337f684b5))
* **workspace:** hold other work until the Context follows terraform ([515547f](https://github.com/lmarqs/terraform-ui/commit/515547f63eab2fef1f296beb9edd6c31f2054abf)), closes [#215](https://github.com/lmarqs/terraform-ui/issues/215)
* **workspace:** let only the latest operation report its end ([e3ed532](https://github.com/lmarqs/terraform-ui/commit/e3ed532e8d6675cae37b27043fe41e2b9a9a2665))


### Features

* **ui:** open Risk, Phantom and Blast Radius from any view ([11ec12d](https://github.com/lmarqs/terraform-ui/commit/11ec12d747e585832dcbb4afba98b730d4375f99)), closes [#215](https://github.com/lmarqs/terraform-ui/issues/215)

# [1.39.0](https://github.com/lmarqs/terraform-ui/compare/v1.38.1...v1.39.0) (2026-12-26)


### Bug Fixes

* **apply:** drop the blank row before any detail ([b2248e0](https://github.com/lmarqs/terraform-ui/commit/b2248e0bca83cd6db50cbc0aa8decc479542a0d9))
* **apply:** forget the reviewed plan when the user leaves ([56a0863](https://github.com/lmarqs/terraform-ui/commit/56a08631b32c03da4b51d2e3afd67779a5c3f5a4))
* **apply:** name or count every resource it destroys ([0c99809](https://github.com/lmarqs/terraform-ui/commit/0c99809079a51b4e6d3493e9901e19913775a0a6))
* **apply:** show a destroyed address whenever one fits ([bac5c19](https://github.com/lmarqs/terraform-ui/commit/bac5c192efe1c4778d70ec0a06a5aa82527f624b))
* **apply:** show the confirmation over an old log ([ad74fdc](https://github.com/lmarqs/terraform-ui/commit/ad74fdcb939ff90b219f5867a53349dc48c3435d))
* **console:** hint record when nothing is evaluated ([412430e](https://github.com/lmarqs/terraform-ui/commit/412430ebbe35a014057fb9fa9e2675678fafc1cc))
* **scaffold:** require y to write the file ([c8d7809](https://github.com/lmarqs/terraform-ui/commit/c8d7809447ce1787367318ef2f37a3991d89aec2))
* **taint:** run only the action the prompt asks about ([808c7b1](https://github.com/lmarqs/terraform-ui/commit/808c7b192535b656edddc2781b95a907f770bcfc))
* **ui:** keep the list on screen under a question ([8307165](https://github.com/lmarqs/terraform-ui/commit/83071650f697198f447576414ac8618018d5ffac))


### Features

* **apply:** show what the plan changes before confirming ([72d71b8](https://github.com/lmarqs/terraform-ui/commit/72d71b88204a3cfb7d5fc5d426dc94f31f7927b0)), closes [#213](https://github.com/lmarqs/terraform-ui/issues/213)
* **ui:** list what a batch confirmation will change ([1e29180](https://github.com/lmarqs/terraform-ui/commit/1e29180012471cee40d0c41bde9ddbe3c1dbe272))

## [1.38.1](https://github.com/lmarqs/terraform-ui/compare/v1.38.0...v1.38.1) (2026-12-26)


### Bug Fixes

* **cli:** exit 130 when a quit drops a standalone command's result ([3b235e7](https://github.com/lmarqs/terraform-ui/commit/3b235e7dbe437b88d5f8a3aaf52ffba08e6007ab))

# [1.38.0](https://github.com/lmarqs/terraform-ui/compare/v1.37.2...v1.38.0) (2026-12-26)


### Bug Fixes

* **cli:** exit 2 from tfui plan for forget, move, import and output changes ([cc7a9c1](https://github.com/lmarqs/terraform-ui/commit/cc7a9c19f9576b3e9ffbdf6adaadb9d1e1cebab1))
* **plan:** keep an import ID on one row ([eab484b](https://github.com/lmarqs/terraform-ui/commit/eab484bffe0b20c48da49a21ccd7da49f2e7eaad))
* **plan:** keep the risk badge on rows with a note, and resource actions off outputs ([cdc2d2f](https://github.com/lmarqs/terraform-ui/commit/cdc2d2f1e5cb4e9c17d75256b4d4a2a46c95754d))
* **plan:** keep the summary, the action bar and the outputs on screen ([6ef995e](https://github.com/lmarqs/terraform-ui/commit/6ef995edcda787e15e353184759be950750599d7))
* **plan:** show forget, move, import and output changes before apply ([1c72e4b](https://github.com/lmarqs/terraform-ui/commit/1c72e4b9e3cc10ac9ebed63fd380557df5f06b32))
* **plan:** use markers the filter accepts for move and import ([4e2bdfd](https://github.com/lmarqs/terraform-ui/commit/4e2bdfd79c67b0882954dae2bf0c3fa4b53fc390))


### Features

* **plan:** read forget, move, import and output changes from the plan ([143bdb9](https://github.com/lmarqs/terraform-ui/commit/143bdb9d5c546f6c716a56d616a3df0e2365d671))

## [1.37.2](https://github.com/lmarqs/terraform-ui/compare/v1.37.1...v1.37.2) (2026-12-26)


### Bug Fixes

* **state:** copy the pins of a palette move while the App handles the key ([325ba80](https://github.com/lmarqs/terraform-ui/commit/325ba8033f29c3dd714e5837c76fd493ca8ca84c))
* **state:** mark the plan stale after a successful move ([10d2b99](https://github.com/lmarqs/terraform-ui/commit/10d2b99512d237b2cf8d133d08cd8beeb22d64f5))
* **ui:** close a question about the pins when the pins change ([f276255](https://github.com/lmarqs/terraform-ui/commit/f27625588fd20c75862c11004387938c17f92cfe))

## [1.37.1](https://github.com/lmarqs/terraform-ui/compare/v1.37.0...v1.37.1) (2026-12-26)


### Bug Fixes

* **plan:** close the batch palette when the pins change ([3f48135](https://github.com/lmarqs/terraform-ui/commit/3f48135dad9f4cd6752b69b79234027e80c025e2))
* **plan:** keep reading the terraform log after the plan result ([d74c20f](https://github.com/lmarqs/terraform-ui/commit/d74c20fad8169ad0aba907dd182b9c120f44bcf8))
* **sdk:** measure each batch question with its own wording ([6cade45](https://github.com/lmarqs/terraform-ui/commit/6cade45b300df82a863316e23b395d4884761384))
* **ui:** scroll lists by the rows a short pane shows ([a90b01b](https://github.com/lmarqs/terraform-ui/commit/a90b01b60b623321eac7896fdc4f7f0b34493a60))

# [1.37.0](https://github.com/lmarqs/terraform-ui/compare/v1.36.4...v1.37.0) (2026-12-26)


### Bug Fixes

* **cli:** quote the plan command that a rejected -target suggests ([4468b8e](https://github.com/lmarqs/terraform-ui/commit/4468b8e86718adf860cb64613fc98477c42a553b))
* fit a batch confirmation to the real terminal size ([5fbb303](https://github.com/lmarqs/terraform-ui/commit/5fbb3037ab30395ac2245643354da549cab3e96e))
* name every resource of a batch that fits the screen ([238dfd1](https://github.com/lmarqs/terraform-ui/commit/238dfd1e80836081101fe22e0ebc63b1eca57438))
* offer no batch while the list is off the screen ([a3870aa](https://github.com/lmarqs/terraform-ui/commit/a3870aafc518b15bb0313ca261ea34e707aa0b4a))
* **plan:** label a plan as targeted only when its targets made it ([19bcd2e](https://github.com/lmarqs/terraform-ui/commit/19bcd2ed3604a1c69b951fca8b297dba45e3e3b9))
* **sdk:** report a batch that failed midway and mark its plan stale ([043ab23](https://github.com/lmarqs/terraform-ui/commit/043ab23c8f4f92d11a9cc32b3a83e9bd0fd8bd28))
* **state:** act on exactly the instances a pin without its key selects ([8909048](https://github.com/lmarqs/terraform-ui/commit/89090484d2aae01b9288ebe11392d01027983d58))
* **state:** keep batch confirmations on an 80x24 screen ([66b55a2](https://github.com/lmarqs/terraform-ui/commit/66b55a20cb53f5b5974d6791f587c525e18cfb4b))
* **state:** mark the plan stale after a delete ([0ed6fdc](https://github.com/lmarqs/terraform-ui/commit/0ed6fdccd3946bbbac02557b1e0a89f86d29f170))
* **state:** refuse a batch when the prompt would cut an unlisted pin ([a30ce08](https://github.com/lmarqs/terraform-ui/commit/a30ce0856c378bdb870d8b0a36a94e29d1f580ce))
* **state:** show every operand of a batch before asking to confirm it ([2736cd6](https://github.com/lmarqs/terraform-ui/commit/2736cd6cfb13fb3a5f30b6021a531defaaa65097))
* **taint:** name every address of a standalone taint or untaint ([99bde4a](https://github.com/lmarqs/terraform-ui/commit/99bde4a3aceb2d9c5f4cfb88efe69bf82daf6ad2))
* **ui:** keep a resource pin while a plan changes its instances ([d3848f2](https://github.com/lmarqs/terraform-ui/commit/d3848f223d22d069c59dba86a1fa2252eb76c21c))


### Features

* **cli:** start the TUI with root -target addresses pinned ([71e3d28](https://github.com/lmarqs/terraform-ui/commit/71e3d2898750beec3aece0b99c0e21dfdfd0fbce))


### Performance Improvements

* **ui:** look pins up in one set when a plan prunes them ([7183b16](https://github.com/lmarqs/terraform-ui/commit/7183b16603bed61a7a49da951b971d14643e1c43))

## [1.36.4](https://github.com/lmarqs/terraform-ui/compare/v1.36.3...v1.36.4) (2026-12-26)


### Bug Fixes

* **macro:** keep recordings and screenshots readable by the user alone ([5a884a1](https://github.com/lmarqs/terraform-ui/commit/5a884a10dd9710b982aefb0b86042430e504b61b))

## [1.36.3](https://github.com/lmarqs/terraform-ui/compare/v1.36.2...v1.36.3) (2026-12-26)


### Bug Fixes

* **cli:** interrupt terraform on a hangup sent to tfui alone ([d158cad](https://github.com/lmarqs/terraform-ui/commit/d158cad58c36a917f20ab73240a164861b24d6cb))
* **cli:** keep the first signal's exit code when a hangup follows ([b9c4a57](https://github.com/lmarqs/terraform-ui/commit/b9c4a571a5210940da2c2b82e1213f9b08dd255c))
* **cli:** let terraform stop when the terminal closes ([e879b76](https://github.com/lmarqs/terraform-ui/commit/e879b769e8ce68ec4debf29bd1736da62040a5c7))
* **console:** keep the evaluating prompt within the screen ([93936c0](https://github.com/lmarqs/terraform-ui/commit/93936c0549392562e95e6f8dbfea00b8b46457b2))
* **console:** offer Console in a dry run and say that nothing ran ([3e17c17](https://github.com/lmarqs/terraform-ui/commit/3e17c17acbe91d456bb466792f845ef41fa04eef))
* **console:** say in the prompt that nothing is evaluated ([9780343](https://github.com/lmarqs/terraform-ui/commit/97803439187fcae3f1396648dd18c36d1d872ec1))
* **console:** show that nothing ran on a small screen ([f7496cb](https://github.com/lmarqs/terraform-ui/commit/f7496cb12259df22e1da7e6494754108791a503a))
* **exec:** survive a cancel while terraform starts ([53bb801](https://github.com/lmarqs/terraform-ui/commit/53bb8010a354a2fecc5614ed0c150a79058b9b56))
* **plan:** keep a cancelled run from closing the next run's log ([b958f43](https://github.com/lmarqs/terraform-ui/commit/b958f430b47dc27595aeab39c888a49ddabeb705))
* **ui:** drop colon colors with an empty value ([4bb021b](https://github.com/lmarqs/terraform-ui/commit/4bb021b959d01b7fefe6e9b69e61fc037ef4ddd2))
* **ui:** drop colon colors with values too many ([87d3bd1](https://github.com/lmarqs/terraform-ui/commit/87d3bd1ce35eafde26d7c7150e18123cf2b5f4f0))
* **ui:** forward only the styles that a wrapped line can track ([f34d1c9](https://github.com/lmarqs/terraform-ui/commit/f34d1c9af46aa01cd2122d31bda3388b330f5c47))
* **ui:** keep a new workspace's name out of the debug log ([11cacca](https://github.com/lmarqs/terraform-ui/commit/11cacca6246403d5e0e61a2fbc365b253b263bf7))
* **ui:** keep typed text out of the debug log ([381206b](https://github.com/lmarqs/terraform-ui/commit/381206ba04af03e41da0feb29ff6d98d0333d512))

## [1.36.2](https://github.com/lmarqs/terraform-ui/compare/v1.36.1...v1.36.2) (2026-12-26)


### Bug Fixes

* drop a load when the user leaves the view ([9fe92b0](https://github.com/lmarqs/terraform-ui/commit/9fe92b04b28719d7690b6ac0de33581f21da1e9a))
* end the pinned-only view with the last pin ([8e3601b](https://github.com/lmarqs/terraform-ui/commit/8e3601b3a444de14deee6646c4e5a81b54dc691a))
* hint only the keys that work ([b5d4d20](https://github.com/lmarqs/terraform-ui/commit/b5d4d20ae926676802860d922c34a1e4a30899c3))
* keep every row when ctrl+p has no pin to show ([357560c](https://github.com/lmarqs/terraform-ui/commit/357560c82edccde0fda5ad46d18489b01ebebb21))
* **output:** drop the result of a superseded load ([283176a](https://github.com/lmarqs/terraform-ui/commit/283176add69e1d2ab3a882ed3c13114d4f4a2445)), closes [#210](https://github.com/lmarqs/terraform-ui/issues/210)
* **output:** keep the filter open over a new context ([d7b64e2](https://github.com/lmarqs/terraform-ui/commit/d7b64e24ec47daa0199000b1e4b1f8c50fe09196))
* **plan:** keep the filter open when the list changes under it ([db05ed2](https://github.com/lmarqs/terraform-ui/commit/db05ed215560d567f365289d24749f28a0c0aa91))
* **plan:** keep titles, counters and rows on what the keys act on ([ca1a660](https://github.com/lmarqs/terraform-ui/commit/ca1a66042d2cac9746e466a187189e82fea272f0))
* **state:** drop results that a newer operation superseded ([53c08f9](https://github.com/lmarqs/terraform-ui/commit/53c08f903cbd4075a2198069f6f5dacd051c72dc)), closes [#210](https://github.com/lmarqs/terraform-ui/issues/210) [#211](https://github.com/lmarqs/terraform-ui/issues/211)
* **state:** hint only the keys that work before a reload ([111fccf](https://github.com/lmarqs/terraform-ui/commit/111fccf29ba9083cb2bf31441a1b15509e82ee72)), closes [#210](https://github.com/lmarqs/terraform-ui/issues/210)
* **state:** keep a running rm or mv, and the open filter, from closing ([a65098c](https://github.com/lmarqs/terraform-ui/commit/a65098c62bb68929a31cefeda05233deb00264d1))
* **state:** let nothing cancel or outlive a running rm or mv ([a2acc84](https://github.com/lmarqs/terraform-ui/commit/a2acc84a028bbe66d3af663e6f0e681056c09bd6))
* **state:** return to the list when q closes the details ([9c1af64](https://github.com/lmarqs/terraform-ui/commit/9c1af64e01b1f8e0e9fcbff1c7bc91e418a8cabd)), closes [#211](https://github.com/lmarqs/terraform-ui/issues/211)
* **ui:** ignore row actions while the list is not drawn ([a7c5274](https://github.com/lmarqs/terraform-ui/commit/a7c52748ff9d986f29474fff94be579d9ee19804)), closes [#211](https://github.com/lmarqs/terraform-ui/issues/211)
* **ui:** keep typed keys in the filter ([27334e7](https://github.com/lmarqs/terraform-ui/commit/27334e75982379355bb4b8322e45642c3d1792b0)), closes [#210](https://github.com/lmarqs/terraform-ui/issues/210)

## [1.36.1](https://github.com/lmarqs/terraform-ui/compare/v1.36.0...v1.36.1) (2026-12-26)


### Bug Fixes

* **console:** bound the wait after a signal in a shared process group ([646e879](https://github.com/lmarqs/terraform-ui/commit/646e879cbcc7fab0cdf5778e6be9c2ea5c04d8c6))
* **console:** keep redraws fast after a long single-line result ([20a2b9f](https://github.com/lmarqs/terraform-ui/commit/20a2b9f38ef84725944a2e3a5ce07bb58450396d))
* **console:** keep tabs and control characters from breaking the frame ([52233a7](https://github.com/lmarqs/terraform-ui/commit/52233a77165cee910d38d200d2fc6ebd1e6f329b))
* **console:** kill a running evaluation on a forced exit ([6e71b86](https://github.com/lmarqs/terraform-ui/commit/6e71b8696f54f74c1b5e601f5136ea757a147c30))
* **console:** kill an evaluation that ignores the interrupt ([4ef2eae](https://github.com/lmarqs/terraform-ui/commit/4ef2eae3aeec769b724c29bc2650e53dc2de7810)), closes [#217](https://github.com/lmarqs/terraform-ui/issues/217)
* **console:** let Esc cancel a running evaluation and leave ([ea0f654](https://github.com/lmarqs/terraform-ui/commit/ea0f6549fdd37e136802f7e0e876879272188a41)), closes [#217](https://github.com/lmarqs/terraform-ui/issues/217)
* **console:** run expressions through the terraform service ([7aa0cb8](https://github.com/lmarqs/terraform-ui/commit/7aa0cb8606d8dc086d57185a478b001b4d50f944)), closes [#217](https://github.com/lmarqs/terraform-ui/issues/217)
* **console:** show an error from its heading and page the history ([f926a38](https://github.com/lmarqs/terraform-ui/commit/f926a38df73c302a63ff333fef950367fd5c5aa2))
* **macro:** keep a recorded console from reading the commands after it ([fc6b810](https://github.com/lmarqs/terraform-ui/commit/fc6b810541a0c5c414ccd39f744860cee79f1771)), closes [#217](https://github.com/lmarqs/terraform-ui/issues/217)

# [1.36.0](https://github.com/lmarqs/terraform-ui/compare/v1.35.14...v1.36.0) (2026-12-26)


### Features

* **ui:** require y to confirm ([cb9c24a](https://github.com/lmarqs/terraform-ui/commit/cb9c24aeac523cacfd31838ab82a3fca90906606)), closes [#212](https://github.com/lmarqs/terraform-ui/issues/212)

## [1.35.14](https://github.com/lmarqs/terraform-ui/compare/v1.35.13...v1.35.14) (2026-12-26)


### Bug Fixes

* **plan:** keep a plan current after its own pin prune ([ab7ec30](https://github.com/lmarqs/terraform-ui/commit/ab7ec30340dc51ad74cc6f25c326281146f8f5ef)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **plan:** offer apply in the palette only when the list does ([fd44cc8](https://github.com/lmarqs/terraform-ui/commit/fd44cc8bf352547fc3f8f2c0885a253b7e18dbb7)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **plan:** show every change a filter hides before applying ([01e8c9e](https://github.com/lmarqs/terraform-ui/commit/01e8c9ec64c25eddbf2fb13948b3b5e729dcffb6)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **plan:** show everything a pruned targeted plan applies ([c2717ea](https://github.com/lmarqs/terraform-ui/commit/c2717eab4ddb7c2a33c4364fafdce13ce64cd313)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **plan:** show hidden changes before an apply request runs ([3181579](https://github.com/lmarqs/terraform-ui/commit/31815795753aef279a8ec987f78859ca40ab86dd)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **plan:** show the scope of a clean targeted plan ([7b79948](https://github.com/lmarqs/terraform-ui/commit/7b799489da09d7be6ea5f3c0451e2bce77c05b09)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **ui:** clear the pins before home can reopen Plan ([1dd1476](https://github.com/lmarqs/terraform-ui/commit/1dd1476c54142d67a9dacb2d2f52ba6ae8b76f75)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **ui:** end a pruned plan's scope when the user leaves for home ([27edfec](https://github.com/lmarqs/terraform-ui/commit/27edfec3d90d07fc6a8370f564b3475d0c5b1adf)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **ui:** end the targeted plan when it completes after leaving for home ([954261d](https://github.com/lmarqs/terraform-ui/commit/954261d2eac88913876f8b032a1cbcd8e8c12e84)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)
* **ui:** stay silent when a busy plugin meets a clear with nothing pinned ([5f3ee79](https://github.com/lmarqs/terraform-ui/commit/5f3ee791cf42b4ecb413304ab534be31df207562)), closes [#186](https://github.com/lmarqs/terraform-ui/issues/186)

## [1.35.13](https://github.com/lmarqs/terraform-ui/compare/v1.35.12...v1.35.13) (2026-12-26)


### Bug Fixes

* **risk,phantom:** abandon the request as soon as Esc is pressed ([80e4140](https://github.com/lmarqs/terraform-ui/commit/80e4140963709bfc6cca385dd34afc208e7c1064)), closes [#209](https://github.com/lmarqs/terraform-ui/issues/209)

## [1.35.12](https://github.com/lmarqs/terraform-ui/compare/v1.35.11...v1.35.12) (2026-12-25)


### Bug Fixes

* **blastradius:** abandon the request as soon as Esc is pressed ([0ab8924](https://github.com/lmarqs/terraform-ui/commit/0ab8924a13148bbb3ec172b7c1de5f42292b1398)), closes [#76](https://github.com/lmarqs/terraform-ui/issues/76)
* **blastradius:** assess the completed plan when its event lands during a request ([18bb83c](https://github.com/lmarqs/terraform-ui/commit/18bb83cd23b3ff82cbf9b62b044e65abacf4a2a0))
* **blastradius:** match Phantom's wording for a policy failure and cover an empty context event ([0afefb2](https://github.com/lmarqs/terraform-ui/commit/0afefb258ec879a15812218610414c1ea42ea36a))
* **blastradius:** request the assessment when opened with no plan run ([af55c1d](https://github.com/lmarqs/terraform-ui/commit/af55c1d040f5b961a272c96d8087daef154bfc81))
* **ui:** assess the completed plan after its own pin prune ([06607e1](https://github.com/lmarqs/terraform-ui/commit/06607e12109a934494c0aed7d53db849f70f29ae)), closes [#76](https://github.com/lmarqs/terraform-ui/issues/76)
* **ui:** skip the busy guard for a pin clear with nothing pinned ([4a47e89](https://github.com/lmarqs/terraform-ui/commit/4a47e894dd04ae7fdaf57aba6825556eeb3206ad)), closes [#76](https://github.com/lmarqs/terraform-ui/issues/76)

## [1.35.11](https://github.com/lmarqs/terraform-ui/compare/v1.35.10...v1.35.11) (2026-12-25)


### Bug Fixes

* **phantom:** stop the host plan a completed plan makes needless ([b5ef7e2](https://github.com/lmarqs/terraform-ui/commit/b5ef7e279e8470eea1b26462cdc0d9dcb9ac4904)), closes [#187](https://github.com/lmarqs/terraform-ui/issues/187)
* **plan:** keep the -plan file as source when invalidation cannot read it ([fa62880](https://github.com/lmarqs/terraform-ui/commit/fa628807d37ec7f85752f2a186684598074cae8b)), closes [#200](https://github.com/lmarqs/terraform-ui/issues/200)

## [1.35.10](https://github.com/lmarqs/terraform-ui/compare/v1.35.9...v1.35.10) (2026-11-24)


### Bug Fixes

* **context:** leave Context with one q after the chdir or workspace picker ([2290c80](https://github.com/lmarqs/terraform-ui/commit/2290c8083a5f12d49244ca202e17f5f68589dd60)), closes [#188](https://github.com/lmarqs/terraform-ui/issues/188)
* ignore a disabled Plan's targets in risk assessment and auto-approve apply ([63c5d84](https://github.com/lmarqs/terraform-ui/commit/63c5d84ef8c644a2c074be85bd3fe25b28983f6d)), closes [#190](https://github.com/lmarqs/terraform-ui/issues/190)
* **plan:** drop a -plan file's cached plan when ^r fails to re-read it ([973ae0c](https://github.com/lmarqs/terraform-ui/commit/973ae0c1caa7b848d2054eefb02d27acaf2bac88)), closes [#189](https://github.com/lmarqs/terraform-ui/issues/189)

## [1.35.9](https://github.com/lmarqs/terraform-ui/compare/v1.35.8...v1.35.9) (2026-11-22)


### Bug Fixes

* **cli:** record the effective -chdir for standalone macro and dry-run commands ([def46da](https://github.com/lmarqs/terraform-ui/commit/def46da5df3c3eabbdd78fb4b9d6a5ef7e851b5c)), closes [#166](https://github.com/lmarqs/terraform-ui/issues/166)
* **ui:** cut wrapped and panned rows on grapheme boundaries ([62bd338](https://github.com/lmarqs/terraform-ui/commit/62bd338c302cba0c58c00c5acb0dadf29e55d8a0)), closes [#165](https://github.com/lmarqs/terraform-ui/issues/165)
* **ui:** drop a plan completion made stale by an invalidation or a newer plan ([7fd6843](https://github.com/lmarqs/terraform-ui/commit/7fd68437c0e8fb2540ecf2fa33334503a7713091)), closes [#185](https://github.com/lmarqs/terraform-ui/issues/185)
* **ui:** start no Apply for a plan made stale after a or A ([e4cbbc7](https://github.com/lmarqs/terraform-ui/commit/e4cbbc76b200cb8c535dae1fec5929d069a9aac0)), closes [#193](https://github.com/lmarqs/terraform-ui/issues/193)

## [1.35.8](https://github.com/lmarqs/terraform-ui/compare/v1.35.7...v1.35.8) (2026-11-22)


### Bug Fixes

* **ui:** window the Plan, State and Workspace lists through RenderWindow ([64030de](https://github.com/lmarqs/terraform-ui/commit/64030de890f7fac835301d19d39d0252dc006e05)), closes [#159](https://github.com/lmarqs/terraform-ui/issues/159)


### Performance Improvements

* **tree:** store each row's connector columns when flattening ([2d47935](https://github.com/lmarqs/terraform-ui/commit/2d4793525975f874e8094f3cde3bab56d38a10a8)), closes [#159](https://github.com/lmarqs/terraform-ui/issues/159)

## [1.35.7](https://github.com/lmarqs/terraform-ui/compare/v1.35.6...v1.35.7) (2026-11-22)


### Bug Fixes

* **ui:** drop a plan completion whose Context was replaced ([fd1656a](https://github.com/lmarqs/terraform-ui/commit/fd1656a2f5b6dc8afd4a96e24c867b6e0c6df1e8)), closes [#160](https://github.com/lmarqs/terraform-ui/issues/160)

## [1.35.6](https://github.com/lmarqs/terraform-ui/compare/v1.35.5...v1.35.6) (2026-11-22)


### Bug Fixes

* **phantom:** plan on cold open without loading the risk policy ([7ebe6b1](https://github.com/lmarqs/terraform-ui/commit/7ebe6b11a3ea40f409da179da0bbd39d9009ab6d)), closes [#156](https://github.com/lmarqs/terraform-ui/issues/156)

## [1.35.5](https://github.com/lmarqs/terraform-ui/compare/v1.35.4...v1.35.5) (2026-11-22)


### Bug Fixes

* **blastradius:** show the error code and hint on the unavailable banner ([359a4c2](https://github.com/lmarqs/terraform-ui/commit/359a4c28740de241346c833606950adbfa39f9d0)), closes [#173](https://github.com/lmarqs/terraform-ui/issues/173)
* **risk:** plan cold-open Risk and Phantom with the configured default targets ([c89c92b](https://github.com/lmarqs/terraform-ui/commit/c89c92b09a26073af44e868d8fbbce179d591e49)), closes [#161](https://github.com/lmarqs/terraform-ui/issues/161)
* **risk:** request the completed plan when PlanCompletedEvent lands during a cold request ([9cca789](https://github.com/lmarqs/terraform-ui/commit/9cca789ca5e530ea2f29b610784ac762ec2d00ad)), closes [#172](https://github.com/lmarqs/terraform-ui/issues/172)
* **ui:** make g and G jump to the list's first and last line on a scrolled block ([e1e7f85](https://github.com/lmarqs/terraform-ui/commit/e1e7f85fa0d50c0657a2aadc17483ea9c93241cd)), closes [#170](https://github.com/lmarqs/terraform-ui/issues/170)
* **ui:** scroll inside a selected block taller than the list ([a432254](https://github.com/lmarqs/terraform-ui/commit/a432254a9bc306fd990d9c43f4ee33f9cc366380)), closes [#170](https://github.com/lmarqs/terraform-ui/issues/170)

## [1.35.4](https://github.com/lmarqs/terraform-ui/compare/v1.35.3...v1.35.4) (2026-11-22)


### Bug Fixes

* **plan:** re-read a file-backed -plan on ^r and hide ^r for a stdin plan ([01d764a](https://github.com/lmarqs/terraform-ui/commit/01d764a7f3d93963d3cca4dbf3b69e9c4c90225b)), closes [#183](https://github.com/lmarqs/terraform-ui/issues/183)
* **ui:** hide p plan on the Done screen of standalone import, taint and untaint ([1eb8b7f](https://github.com/lmarqs/terraform-ui/commit/1eb8b7f0ccda7434b9a1a3b9b476a1413cba5059)), closes [#90](https://github.com/lmarqs/terraform-ui/issues/90) [#181](https://github.com/lmarqs/terraform-ui/issues/181)

## [1.35.3](https://github.com/lmarqs/terraform-ui/compare/v1.35.2...v1.35.3) (2026-11-22)


### Bug Fixes

* **cli:** keep owning SIGINT and SIGTERM until the process exits ([237929f](https://github.com/lmarqs/terraform-ui/commit/237929fb9876e1d5c010461b09d0a4df037a6311)), closes [#154](https://github.com/lmarqs/terraform-ui/issues/154)
* **demo:** fail a recording that loses a frame instead of publishing a partial GIF ([3a4b7e1](https://github.com/lmarqs/terraform-ui/commit/3a4b7e107da3c86ad07cb297638ef258c65cda5d)), closes [#178](https://github.com/lmarqs/terraform-ui/issues/178)
* **terraform:** print recorded commands a POSIX shell runs as written ([c279615](https://github.com/lmarqs/terraform-ui/commit/c279615b01f6ffdec0c20292433f1b378c75f0c9)), closes [#166](https://github.com/lmarqs/terraform-ui/issues/166)
* **ui:** apply pasted and grouped text to the filter query ([6a64380](https://github.com/lmarqs/terraform-ui/commit/6a643807f129472fa4472d4dcf0d588d4c5d424b)), closes [#164](https://github.com/lmarqs/terraform-ui/issues/164)

## [1.35.2](https://github.com/lmarqs/terraform-ui/compare/v1.35.1...v1.35.2) (2026-11-22)


### Bug Fixes

* **plan:** A on a stale plan replans and shows it instead of applying ([f745764](https://github.com/lmarqs/terraform-ui/commit/f745764f19bd19d4b2fc3aef23273d82e477d922)), closes [#176](https://github.com/lmarqs/terraform-ui/issues/176)
* **plan:** leave Plan with one q after a run settles ([e1bd3a5](https://github.com/lmarqs/terraform-ui/commit/e1bd3a581bc99b535bcfd27069090a3c40f643d2)), closes [#148](https://github.com/lmarqs/terraform-ui/issues/148)
* **plan:** replan again when a stale replan fails or is cancelled ([a5a054d](https://github.com/lmarqs/terraform-ui/commit/a5a054da1483cf517468564f3108b22b334517c2))
* **ui:** clamp the pan offset per row so a short row shows its tail ([9373544](https://github.com/lmarqs/terraform-ui/commit/9373544ab99272c3a37c53775fca37e562012f12)), closes [#180](https://github.com/lmarqs/terraform-ui/issues/180)
* **ui:** cut wrapped and scrolled rows at one width-aware boundary ([cb013dc](https://github.com/lmarqs/terraform-ui/commit/cb013dc77a3fc1d3b8936349f2d35a55bc43802e)), closes [#165](https://github.com/lmarqs/terraform-ui/issues/165)
* **ui:** keep the scroll gutter thumb inside the track between the caps ([cff1855](https://github.com/lmarqs/terraform-ui/commit/cff1855b17abcb2975d8ce711299f5e2788e7d96)), closes [#155](https://github.com/lmarqs/terraform-ui/issues/155)

## [1.35.1](https://github.com/lmarqs/terraform-ui/compare/v1.35.0...v1.35.1) (2026-11-20)


### Bug Fixes

* **blastradius,phantom:** render the lists through ContentPanel ([333e49e](https://github.com/lmarqs/terraform-ui/commit/333e49ee17fd5bc308acecdbfab25415033f031d)), closes [#97](https://github.com/lmarqs/terraform-ui/issues/97)
* **demo:** exit non-zero when a recording or stitch fails ([559b5b5](https://github.com/lmarqs/terraform-ui/commit/559b5b56e0ef65d53cfa32f27098c053fe9ca9d0)), closes [#77](https://github.com/lmarqs/terraform-ui/issues/77)
* **demo:** name a failed GIF copy in the summary instead of exiting early ([4145ec6](https://github.com/lmarqs/terraform-ui/commit/4145ec63a4dce9d6a6ff82e271cd6d6e0dc7438d))
* **output:** render the outputs list through ContentPanel ([1434555](https://github.com/lmarqs/terraform-ui/commit/1434555bf92c383dad98701886f9c4c00c9afffb))
* **phantom:** give each attribute value its own row ([d465e48](https://github.com/lmarqs/terraform-ui/commit/d465e48ae02f5d830963a30b5e984b4455632058)), closes [#97](https://github.com/lmarqs/terraform-ui/issues/97)
* **phantom:** let the panel clip, pan and wrap attribute values ([b49e513](https://github.com/lmarqs/terraform-ui/commit/b49e513786b31b769997f7e7d4d3e310bdf8e20e)), closes [#97](https://github.com/lmarqs/terraform-ui/issues/97)
* **risk:** cache only usable assessments so a retry evaluates again ([fcf6dd8](https://github.com/lmarqs/terraform-ui/commit/fcf6dd841552fe2109457ecbf71b16145f416c0b))
* **risk:** name a fallback reason when an unusable assessment has none ([7e39f41](https://github.com/lmarqs/terraform-ui/commit/7e39f41e572ef610d7c146d1b241d18a70723c0c))
* **ui:** draw the gutter when wrapped Render scrolls, and document RenderWindow ([97b7006](https://github.com/lmarqs/terraform-ui/commit/97b70065d20a9d528033a3ee76439b8a67c137d8))
* **ui:** keep cursorless wrapped views reachable and the window offset in rows ([6f195f7](https://github.com/lmarqs/terraform-ui/commit/6f195f758e8911e5c67cde0e19ae587c94447682))
* **ui:** keep the wrapped cursor row on screen ([c139efe](https://github.com/lmarqs/terraform-ui/commit/c139efe22d42ab555bffd9ec2f8156a48ba5f791)), closes [#142](https://github.com/lmarqs/terraform-ui/issues/142)
* **validate,output:** keep a tall block's last line and reset the pan on a new filter ([28eb340](https://github.com/lmarqs/terraform-ui/commit/28eb3404701076745b10c51c86aa70a60b0f9470))
* **validate,output:** pan back to the start on a reload or reset ([87ea773](https://github.com/lmarqs/terraform-ui/commit/87ea773b93575dadbb1728dc95b2204f7e1828d4))
* **validate:** render the diagnostics list through ContentPanel ([a3c1e21](https://github.com/lmarqs/terraform-ui/commit/a3c1e219473f3e847683682ac6b1dee2fada8953))

# [1.35.0](https://github.com/lmarqs/terraform-ui/compare/v1.34.0...v1.35.0) (2026-11-20)


### Bug Fixes

* **apply:** drop ctrl+r from the result screen, since ctrl+r never navigates ([a69dd3f](https://github.com/lmarqs/terraform-ui/commit/a69dd3fbee20a50f10e62639f6e2e8f9474c86e5)), closes [#90](https://github.com/lmarqs/terraform-ui/issues/90)
* **blastradius:** leave Blast Radius with Esc from the result view ([811ff6e](https://github.com/lmarqs/terraform-ui/commit/811ff6eae4edd5e6f137cc62c332b3b7a8a9fd30))
* **cli:** keep Console out of -dry-run and drop the | sh advice ([5b468e5](https://github.com/lmarqs/terraform-ui/commit/5b468e5fa30674b112d9978526e6adcb7e6d2541)), closes [#166](https://github.com/lmarqs/terraform-ui/issues/166)
* **cli:** require a terminal on stderr for -dry-run ([71ae28e](https://github.com/lmarqs/terraform-ui/commit/71ae28e7ebd2e0d1ceac1228de6b232f95532096))
* **cli:** skip the watcher wait in stop when Watch never ran ([a386dd0](https://github.com/lmarqs/terraform-ui/commit/a386dd01a857430bba891b0b284786d2ad5b9e8b))
* **cli:** stop macro playback on the first signal ([f491ca5](https://github.com/lmarqs/terraform-ui/commit/f491ca50428da084b45c6200f0ee3adafc619db5)), closes [#105](https://github.com/lmarqs/terraform-ui/issues/105)
* **cli:** wait for the interrupt watcher on stop and run endRun without blocking it ([4a66a71](https://github.com/lmarqs/terraform-ui/commit/4a66a71c591df2489d111441d8e697420e40501b)), closes [#102](https://github.com/lmarqs/terraform-ui/issues/102) [#104](https://github.com/lmarqs/terraform-ui/issues/104)
* **demo:** stitch and copy only the tapes recorded in this run ([0a1ef1c](https://github.com/lmarqs/terraform-ui/commit/0a1ef1c24fb6c5859bdea7cd1bc015f319f8e229)), closes [#87](https://github.com/lmarqs/terraform-ui/issues/87)
* **exec:** forward lock and parallelism options to terraform apply ([86efda1](https://github.com/lmarqs/terraform-ui/commit/86efda1dc8e4418843c6142e5475988dcde41baa))
* **frames:** let the filter frame take +, ~ and / so action symbols can be typed ([df360fd](https://github.com/lmarqs/terraform-ui/commit/df360fdd548f96a40c1f78c03a73465c2eee37ab))
* **macro:** stop playback when the runner's context is cancelled ([c9aaf37](https://github.com/lmarqs/terraform-ui/commit/c9aaf37b280059cceaf5fb6db7a22c685362c4b5)), closes [#105](https://github.com/lmarqs/terraform-ui/issues/105)
* **phantom:** analyze the plan a session reviewed or the host plans on open ([34d0522](https://github.com/lmarqs/terraform-ui/commit/34d0522200d271dff0918cb5b164a08d94f4aa45)), closes [#76](https://github.com/lmarqs/terraform-ui/issues/76)
* **phantom:** offer retry and back on the plan-unavailable screen ([38df263](https://github.com/lmarqs/terraform-ui/commit/38df263389b58ebc280138247885ba7f41ae0c39)), closes [#156](https://github.com/lmarqs/terraform-ui/issues/156) [#76](https://github.com/lmarqs/terraform-ui/issues/76)
* **risk:** label deposed objects with their deposed key in the list and inspector ([5ad2c65](https://github.com/lmarqs/terraform-ui/commit/5ad2c6521e5da9bcc818588a7f2721391a515d3f)), closes [#142](https://github.com/lmarqs/terraform-ui/issues/142)
* **state:** apply only the latest load's result ([6732ba8](https://github.com/lmarqs/terraform-ui/commit/6732ba8f89ad063aabbfec8a70d1570c3fa5b555))
* **state:** load on ctrl+r when an invalidation left State idle on screen ([36345c1](https://github.com/lmarqs/terraform-ui/commit/36345c140935028b7a99e16e2790c8fa7c53f3a9))


### Features

* **cli:** add -dry-run to run the full TUI against the recording service ([fecfe35](https://github.com/lmarqs/terraform-ui/commit/fecfe35d34f4cbbea29243336f79606595683b7f))
* **plan:** filter changes by action when the filter is +, ~, - or -/+ ([6e43d46](https://github.com/lmarqs/terraform-ui/commit/6e43d4667c5aecbc2c87e838a9587192de2a390d))


### Reverts

* **cli:** run endRun inline in the interrupt watcher again ([0968ff4](https://github.com/lmarqs/terraform-ui/commit/0968ff467a358b2349a7bb5fb37c3f398a85de73)), closes [#104](https://github.com/lmarqs/terraform-ui/issues/104) [#104](https://github.com/lmarqs/terraform-ui/issues/104)

# [1.34.0](https://github.com/lmarqs/terraform-ui/compare/v1.33.0...v1.34.0) (2026-11-19)


### Bug Fixes

* **blastradius:** retry a failed assessment with ctrl+r and let Esc leave ([a666ee4](https://github.com/lmarqs/terraform-ui/commit/a666ee4a13fd71d6dd1332f694d6c3587efdd43d))
* **blastradius:** show elapsed time, only Esc back, and let Esc leave while loading ([0898697](https://github.com/lmarqs/terraform-ui/commit/0898697d4f3018a63bee6c1fa6b8b5870737efab))
* **risk:** retry a failed assessment with ctrl+r and hint it with Esc back ([70372de](https://github.com/lmarqs/terraform-ui/commit/70372de8cdc4e04cb5e7785b23f0f04c9b608a3e))
* **risk:** show elapsed time and only Esc back while loading ([b9a2a47](https://github.com/lmarqs/terraform-ui/commit/b9a2a47d16457cc297a6593c3262531174452fb1))
* **ui:** end a stopped timer's tick at once ([08652fa](https://github.com/lmarqs/terraform-ui/commit/08652fa45a74e6cb7f51231cb93ec172ac222480))
* **ui:** keep one tick per timer so stale ticks cannot start a second chain ([c2d6d0a](https://github.com/lmarqs/terraform-ui/commit/c2d6d0afca7a2540c13830077fca1e1ee7f2c92a))


### Features

* **risk:** navigate the Risk list like Plan's list ([1835b91](https://github.com/lmarqs/terraform-ui/commit/1835b91735101cb45e8d53cf873697c0a009687f)), closes [#123](https://github.com/lmarqs/terraform-ui/issues/123)

# [1.33.0](https://github.com/lmarqs/terraform-ui/compare/v1.32.1...v1.33.0) (2026-11-19)


### Bug Fixes

* **risk:** rebuild the groups on every analyze instead of appending ([bbb551b](https://github.com/lmarqs/terraform-ui/commit/bbb551be6d4cdac5e1be720b65b38c285123c394))


### Features

* **sdk:** order instance keys by address then deposed key ([99b9d0a](https://github.com/lmarqs/terraform-ui/commit/99b9d0a30859e237ea866b64a15baa52aa721a33))

## [1.32.1](https://github.com/lmarqs/terraform-ui/compare/v1.32.0...v1.32.1) (2026-11-19)


### Bug Fixes

* **cli:** name the failing step in tfui risk path errors ([6469859](https://github.com/lmarqs/terraform-ui/commit/646985920100f5af5d7d4bd0046b37acdef83269)), closes [#124](https://github.com/lmarqs/terraform-ui/issues/124)
* **cli:** use gerund step names and stop pinning Rel text in risk path tests ([488e906](https://github.com/lmarqs/terraform-ui/commit/488e90685e5b944d115ec6e222cdb6bbb26ecfff)), closes [#124](https://github.com/lmarqs/terraform-ui/issues/124)
* **plan:** ignore a stale plan --json result ([bfa5862](https://github.com/lmarqs/terraform-ui/commit/bfa5862ccc3b68be3fb2607af1f6169ebd5745c4))
* **plan:** show the known keys of a partly unknown attribute ([00a442c](https://github.com/lmarqs/terraform-ui/commit/00a442cbb3c3dacbe8160dd3ea80b6d988c52972))
* **risk:** cancel only a plugin's own assessment, including its evaluation ([84b5f8b](https://github.com/lmarqs/terraform-ui/commit/84b5f8b1c64028982177118c7c02df1ba70af561)), closes [#124](https://github.com/lmarqs/terraform-ui/issues/124)
* **risk:** follow symlinks when loading a custom policy ([8b83d72](https://github.com/lmarqs/terraform-ui/commit/8b83d72cf41bb55f9402bd97ae40f52df405303f)), closes [#126](https://github.com/lmarqs/terraform-ui/issues/126)
* **risk:** stop a policy-only assessment from blocking navigation ([7050910](https://github.com/lmarqs/terraform-ui/commit/70509101add62627b335702366ee41f5802c27c5)), closes [#128](https://github.com/lmarqs/terraform-ui/issues/128)
* **ui:** drop the last member's tfui.hcl settings on return to the root chdir ([7a3200a](https://github.com/lmarqs/terraform-ui/commit/7a3200a50096be58b3c0acb8afff93442a8af4da)), closes [#125](https://github.com/lmarqs/terraform-ui/issues/125)


### Performance Improvements

* **risk:** return a cached assessment without compiling the policy ([df03525](https://github.com/lmarqs/terraform-ui/commit/df035255dee72cfd46acfec362c9554c8843552f))
* **sdk:** ApplyAssessment takes the built assessment rows instead of indexing again ([30bf419](https://github.com/lmarqs/terraform-ui/commit/30bf419244e3cdc70f969bb1dff6f1460193de89))

# [1.32.0](https://github.com/lmarqs/terraform-ui/compare/v1.31.0...v1.32.0) (2026-11-19)


### Bug Fixes

* **app:** cancel the host plan when a plugin is cancelled ([2527cc1](https://github.com/lmarqs/terraform-ui/commit/2527cc13fcba8f3c50bf34322d40da28b05b660f))
* **plan:** ignore nil-summary risk events while holding no summary ([2005783](https://github.com/lmarqs/terraform-ui/commit/2005783bcf21240e063df43791b3f14417941060))
* **plan:** keep the level hint in risk diagnostics ([45d52fe](https://github.com/lmarqs/terraform-ui/commit/45d52fe97a448c6d0a21550e36b5e98116f90bd2))
* **plan:** leave Loading when the stream frame cancels the run ([1ba3b1e](https://github.com/lmarqs/terraform-ui/commit/1ba3b1ed7795342a65047970d16092cc666819a7))
* **plan:** show risk assessment progress on empty and filtered-out plans ([3a1c4af](https://github.com/lmarqs/terraform-ui/commit/3a1c4af05608253318dcb8d6e06351b339a6a6a8))
* **plan:** show risk assessment progress while Plan waits for it ([eddadb1](https://github.com/lmarqs/terraform-ui/commit/eddadb10a0484fb88dee94721ccccdf87af43924))
* **risk:** compile the policy before running terraform plan ([227c343](https://github.com/lmarqs/terraform-ui/commit/227c343b2637ef8cc5a042afee7335205d8831f2))
* **risk:** escape deposed keys and order failures by instance ([24134b7](https://github.com/lmarqs/terraform-ui/commit/24134b70a49a626f7f26c71a5d7e8d45c0c19e45))
* **risk:** match assessment rows by address and deposed key ([9737212](https://github.com/lmarqs/terraform-ui/commit/97372129e5c833655e8ab5c2dcdbe49f3c7e2ac8))
* **risk:** name a failed deposed instance by its key on stderr ([faa0ad7](https://github.com/lmarqs/terraform-ui/commit/faa0ad7a064e4f0a5a49070680b8e7d3ea5ceb8a))
* **terraform:** accept empty masks on null and scalar policy values ([27a2952](https://github.com/lmarqs/terraform-ui/commit/27a2952387d61d3af58d969985adce92bb2372e9))
* **terraform:** exclude forget changes from policy input ([f63c760](https://github.com/lmarqs/terraform-ui/commit/f63c7605721357851eac0cebc077ced68eb0382e))
* **terraform:** keep replace_paths for display by decoding the plan directly ([5f95472](https://github.com/lmarqs/terraform-ui/commit/5f95472a777ed334f98349cec5978f495ec1bb50))
* **terraform:** pass a known import ID to policies redacted ([0e94ea9](https://github.com/lmarqs/terraform-ui/commit/0e94ea9f2d0a612af0c0d399637089ab3c3ab049))
* **ui:** drop risk results of requests superseded by a cancel ([a5ed978](https://github.com/lmarqs/terraform-ui/commit/a5ed9781e1bba9b85d031c6836daaec1bec6b5e1))
* **ui:** end host plans when q leaves an idle plugin ([4388126](https://github.com/lmarqs/terraform-ui/commit/438812677fe3fc601a974c60618f3f32f72839a0))


### Features

* **cli:** scope the risk threshold flag to tfui risk as -risk-threshold ([3198f04](https://github.com/lmarqs/terraform-ui/commit/3198f040b2d3262bd287c9c7d587cf3d38181688))
* US-001a: Preserve approved evidence and eligibility ([1e78224](https://github.com/lmarqs/terraform-ui/commit/1e7822493d093e221101d61530b040ac86fbca1a))
* US-001b: Verify cache, seeded sessions and single-plan preservation ([bb14a1d](https://github.com/lmarqs/terraform-ui/commit/bb14a1db02dd1f1c455b09e433f8481c2723219d))
* US-002a: Implement selected source parsing and snapshot identity ([eadabc2](https://github.com/lmarqs/terraform-ui/commit/eadabc23271cb3b0f6b63892c0bcd2dd2dff2431))
* US-002b: Integrate source failures and reload edge cases ([6c5bd2a](https://github.com/lmarqs/terraform-ui/commit/6c5bd2af40e6f3d0bc7af129091378dc21c2bc0e))
* US-003a: Embed evaluator behind accepted SDK results ([ca8276e](https://github.com/lmarqs/terraform-ui/commit/ca8276e7a9724872f5f37a9712ca80643b757615))
* US-003b: Validate independent complete mutation classifications ([d7f3705](https://github.com/lmarqs/terraform-ui/commit/d7f37056f62424e5d3301f2167f9795a2576142a))
* US-003c: Preserve compilation/evaluation/validation failure states ([5948ba3](https://github.com/lmarqs/terraform-ui/commit/5948ba38797f1c2bc8d4c33ddfb29212fa4e9155))
* US-004a: Integrate invalidation, Context races and terminal lifecycle ([68ab1af](https://github.com/lmarqs/terraform-ui/commit/68ab1af6a69e7e7c8f612018c163e572d9c471c8))
* US-004b: Integrate Plan/Blast Radius assessment failure boundaries ([4d67257](https://github.com/lmarqs/terraform-ui/commit/4d67257f23497b2873153c020623c82298024241))
* US-005a: Share mutation/diff rendering and navigate long plans ([5c9b602](https://github.com/lmarqs/terraform-ui/commit/5c9b602ea7a151732e43f94f26d5ae0587a353db))
* US-005b: Present assessment states and prove TUI behavior ([0a8435d](https://github.com/lmarqs/terraform-ui/commit/0a8435d50786aac8817ac9a4253c83959474782e))
* US-006a: Register risk command and accepted reporting ([47e121c](https://github.com/lmarqs/terraform-ui/commit/47e121c048fade72fdc2f2cf55354682ff0ee6ad))
* US-006b: Verify thresholds, failure I/O and Terraform pass-through ([299ef70](https://github.com/lmarqs/terraform-ui/commit/299ef70dcc688a13ad3d59688196e931215d8836))
* US-007: Provide complete policy templates and isolated author tests ([f34db8e](https://github.com/lmarqs/terraform-ui/commit/f34db8e9bf36c05fb30066e1b35e306b9fc21093))
* US-008a: Exercise real seeded/live session and source-change paths ([5a0f09e](https://github.com/lmarqs/terraform-ui/commit/5a0f09ee48f9af4a772d073fd031dc07f5151e43))
* US-008b: Verify preservation and all integration gates ([42f65c0](https://github.com/lmarqs/terraform-ui/commit/42f65c01c4acee31066162452c70099d8db3a6b9))
* US-009a: Publish verified guides, references and accepted records ([803ca35](https://github.com/lmarqs/terraform-ui/commit/803ca357498f6e5781642b23bf10fdc0951aa4bc))
* US-009b: Synchronize authoritative summaries and verify completion ([3761caf](https://github.com/lmarqs/terraform-ui/commit/3761caff1adef1236729114a030a0ea49fb2f2b3))
* D-03b: Reproduce result and capability boundary controls ([170c6c1](https://github.com/lmarqs/terraform-ui/commit/170c6c11763b408eac9ae526ad181b5e9d6df78f))
* D-03c: Measure release-target costs and record first-version cost judgment ([ab1113f](https://github.com/lmarqs/terraform-ui/commit/ab1113f5090d6a3ee030699744ec0659b93fa828))
* D-01c: Publish the first-version public contract ([7736dfa](https://github.com/lmarqs/terraform-ui/commit/7736dfa7293f74613044e0e2cd362a093e0da6e2))
* **terraform:** expose the deposed key in the plan model and policy input ([938b6b4](https://github.com/lmarqs/terraform-ui/commit/938b6b4f7f873c17ed65907521f06d5a9bbadec0))
* **ui:** host-owned risk assessment request and event ([63d827b](https://github.com/lmarqs/terraform-ui/commit/63d827b796e4fa5ef6c910d4de2cc07a4a3297ca))


### Performance Improvements

* **risk:** index assessment rows by instance once per assessment ([47139cd](https://github.com/lmarqs/terraform-ui/commit/47139cd6de30de805d17e46ac32ae49e84b8e575))

# [1.31.0](https://github.com/lmarqs/terraform-ui/compare/v1.30.2...v1.31.0) (2026-11-15)


### Bug Fixes

* **config:** reject plugin blocks in member configuration ([9a2afea](https://github.com/lmarqs/terraform-ui/commit/9a2afeae1169bd63ddfa3c89969378c0fc9d82b0)), closes [#98](https://github.com/lmarqs/terraform-ui/issues/98)
* **lint:** keep one golangci-lint cache per checkout ([717694b](https://github.com/lmarqs/terraform-ui/commit/717694b06c74c7e2b5fb171e51f9a224336861da))
* **ralph:** separate Codex's arguments from ai-jail's ([d81aaa3](https://github.com/lmarqs/terraform-ui/commit/d81aaa3e3b1c58865454b2918eb2df70d44eb06e))
* **ralph:** take the ai-jail mise selects over an older one on PATH ([a34acce](https://github.com/lmarqs/terraform-ui/commit/a34accef9da429426f683fc2a9a0e786c37a4673))
* **ralph:** verify final responses and isolate worker launches ([28ac970](https://github.com/lmarqs/terraform-ui/commit/28ac970126a9bb92e98e79f6d9a9d7cd0113eef4))
* **worktrees:** stop setup trusting each worktree's mise config ([a0fe253](https://github.com/lmarqs/terraform-ui/commit/a0fe253212c0ea0b7769bd705b21c1256dcf07df))


### Features

* **ralph:** have each worker coordinate the test-writer and code-checker subagents ([f130165](https://github.com/lmarqs/terraform-ui/commit/f130165d453af320ba276df1909e76c37a287a14))
* **ralph:** run Codex workers inside ai-jail 3 ([470f3a8](https://github.com/lmarqs/terraform-ui/commit/470f3a8a9915c4f6e975f4cb61e7dd2a09ff1bb6))
* **worktrees:** copy the main checkout's .env into each new worktree ([859c912](https://github.com/lmarqs/terraform-ui/commit/859c912e4a0ef8a6a33f7d8438aa60742c86f81c))


### Reverts

* let setup trust each worktree's mise config again ([928b26a](https://github.com/lmarqs/terraform-ui/commit/928b26ad3395962d1205204f4e66a0b92d643e35))

## [1.30.2](https://github.com/lmarqs/terraform-ui/compare/v1.30.1...v1.30.2) (2026-11-14)


### Bug Fixes

* **cli:** exit 130 when a quit cuts terraform off ([394a60a](https://github.com/lmarqs/terraform-ui/commit/394a60ae46ee9d6fbb6efeffe5947fce3ac0980a)), closes [#103](https://github.com/lmarqs/terraform-ui/issues/103) [#100](https://github.com/lmarqs/terraform-ui/issues/100)

## [1.30.1](https://github.com/lmarqs/terraform-ui/compare/v1.30.0...v1.30.1) (2026-11-14)


### Bug Fixes

* **cli:** ignore signals while the terminal is handed to the editor ([3025f94](https://github.com/lmarqs/terraform-ui/commit/3025f9426f615b42f8d3462a8e9220b707ed133d)), closes [#100](https://github.com/lmarqs/terraform-ui/issues/100)
* **cli:** keep owning signals until plugin cleanup has run ([6380043](https://github.com/lmarqs/terraform-ui/commit/6380043ee9a8dc326d852d6a6370244e4c2b4530)), closes [#100](https://github.com/lmarqs/terraform-ui/issues/100)

# [1.30.0](https://github.com/lmarqs/terraform-ui/compare/v1.29.0...v1.30.0) (2026-11-14)


### Features

* **cli:** interrupt terraform once on SIGINT/SIGTERM and wait for it to stop ([f5a4c68](https://github.com/lmarqs/terraform-ui/commit/f5a4c68bb3d7cb9b1c0fbb51b6e6c0c0f834cdcb)), closes [#100](https://github.com/lmarqs/terraform-ui/issues/100)

# [1.29.0](https://github.com/lmarqs/terraform-ui/compare/v1.28.1...v1.29.0) (2026-11-14)


### Features

* **exec:** track running terraform calls so they can be interrupted and awaited ([732b635](https://github.com/lmarqs/terraform-ui/commit/732b63583e21324fa99c032e1c377c964f431dba)), closes [#100](https://github.com/lmarqs/terraform-ui/issues/100)

## [1.28.1](https://github.com/lmarqs/terraform-ui/compare/v1.28.0...v1.28.1) (2026-11-14)


### Bug Fixes

* **apply:** take a one-shot apply's default scope from plan's targets ([fedbea3](https://github.com/lmarqs/terraform-ui/commit/fedbea3e75f0dd374d9707dac9cf28706a36c11d))
* **chdir:** open the current directory when tfui.hcl is absent ([a9f27cc](https://github.com/lmarqs/terraform-ui/commit/a9f27cc1220c09bf02ae60669a617e6f00a21d02))
* **cli:** print one v in the version of a go install build ([40688e5](https://github.com/lmarqs/terraform-ui/commit/40688e5720f478cb8a734281e27443f757c809e8))
* **cli:** warn when a live run drops the arguments after -- ([f613d8b](https://github.com/lmarqs/terraform-ui/commit/f613d8b3c53d00c29e2bc7e006bab4a4c82b47fb))
* **plan:** show the plan seeded with -plan instead of running terraform ([2569ed2](https://github.com/lmarqs/terraform-ui/commit/2569ed20e618db04f872a9dae170a0b102aebac7))
* **ui:** label q as home in the full TUI's hint bar ([4c6ae73](https://github.com/lmarqs/terraform-ui/commit/4c6ae73e359a1bb7627d2d849fd2b479940c94aa))
* **version:** end a headless run when the terraform call fails ([5b58237](https://github.com/lmarqs/terraform-ui/commit/5b582374673a30bd58164f7528ac2fdcc91301a1))

# [1.28.0](https://github.com/lmarqs/terraform-ui/compare/v1.27.3...v1.28.0) (2026-11-14)


### Bug Fixes

* **plan:** remove the plan file a new plan run supersedes ([383b782](https://github.com/lmarqs/terraform-ui/commit/383b78279b564f972f346ceffa948961a7726b85)), closes [#95](https://github.com/lmarqs/terraform-ui/issues/95)
* **state:** move the resource list cursor with j/k ([ff5fa9a](https://github.com/lmarqs/terraform-ui/commit/ff5fa9abb1b34b975d4178adb1cad3cf0361ef9d)), closes [#92](https://github.com/lmarqs/terraform-ui/issues/92)


### Features

* **release:** publish a Homebrew cask from this repository ([6620865](https://github.com/lmarqs/terraform-ui/commit/66208650c471002daedd840f3f5c6c20921ee0d9)), closes [#94](https://github.com/lmarqs/terraform-ui/issues/94)

## [1.27.3](https://github.com/lmarqs/terraform-ui/compare/v1.27.2...v1.27.3) (2026-11-13)


### Bug Fixes

* **apply:** confirm only a staged plan file ([ee2b92f](https://github.com/lmarqs/terraform-ui/commit/ee2b92f7537b3efb5ac1b34ee5cd7d76e9b3d5da)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **apply:** drop a previous apply's log from the confirmation ([718c31b](https://github.com/lmarqs/terraform-ui/commit/718c31b7a782e3d45e6b8d68745c6d36a64fb738)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **apply:** offer no retry after a failed plan-file apply ([60e6e65](https://github.com/lmarqs/terraform-ui/commit/60e6e659c7ac0a577249adffe90e6db39ac203e4)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **cli:** drop the headless wait on the entry plugin's error ([9140faa](https://github.com/lmarqs/terraform-ui/commit/9140faaf85d4d16afe851e30f071404adf791cf3)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **cli:** scope interactive apply's plan by apply's configured targets ([b02d524](https://github.com/lmarqs/terraform-ui/commit/b02d524c578348c874081d0195056d1740f84ffa)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **cli:** shut plugins down before a non-zero exit ([6e5643a](https://github.com/lmarqs/terraform-ui/commit/6e5643a3d7d119910f7cfe84a10e9433549319ad)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **plan:** remove the temp plan file when the program ends ([3f3d6a5](https://github.com/lmarqs/terraform-ui/commit/3f3d6a5496d4379da8d6478386f9a61bf2161386)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **ui:** resolve a standalone verb's settings for the selected workspace ([42a6876](https://github.com/lmarqs/terraform-ui/commit/42a6876ca5039544c05f676639c9bd19a314cb06)), closes [#65](https://github.com/lmarqs/terraform-ui/issues/65)

## [1.27.2](https://github.com/lmarqs/terraform-ui/compare/v1.27.1...v1.27.2) (2026-11-13)


### Bug Fixes

* **apply:** review the plan's diff before a standalone apply ([b2fd484](https://github.com/lmarqs/terraform-ui/commit/b2fd48499350e84e1292afd3efeb24fbfad8350f)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **apply:** validate the entry plugin and correct stale comments ([634f954](https://github.com/lmarqs/terraform-ui/commit/634f954d2860c0e6a70eaff6e0ac1446cf78b3db)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)
* **ui:** show a plugin's own hints when its frame stack is empty ([44f0d79](https://github.com/lmarqs/terraform-ui/commit/44f0d79217807fe6ca90792a69161be0d9d782d5)), closes [#89](https://github.com/lmarqs/terraform-ui/issues/89)

## [1.27.1](https://github.com/lmarqs/terraform-ui/compare/v1.27.0...v1.27.1) (2026-11-13)


### Bug Fixes

* **cli:** apply tfui.hcl settings to every standalone verb ([a1e89b4](https://github.com/lmarqs/terraform-ui/commit/a1e89b49d1e85bd977da88e0ea3e3fda16bd16cc)), closes [#65](https://github.com/lmarqs/terraform-ui/issues/65)

# [1.27.0](https://github.com/lmarqs/terraform-ui/compare/v1.26.0...v1.27.0) (2026-11-05)


### Features

* **docs:** measure the headless benchmark in Claude tokens ([2496881](https://github.com/lmarqs/terraform-ui/commit/24968810b7458c02ed937986c27da65a6416afc7))

# [1.26.0](https://github.com/lmarqs/terraform-ui/compare/v1.25.0...v1.26.0) (2026-11-05)


### Features

* **demo:** count Claude tokens for the before/after outputs ([258df82](https://github.com/lmarqs/terraform-ui/commit/258df82920965c7e9994eedb152160545ab1da6f))
* **docs:** float a dot navigation beside the landing page sections ([4eb2431](https://github.com/lmarqs/terraform-ui/commit/4eb243128c389db0e14380adfd7518dfe58eb9be))
* **docs:** show the raw CLI and tfui as paired cards ([c01a6e7](https://github.com/lmarqs/terraform-ui/commit/c01a6e7ca316352079af7e9882df451bd7a1cf52))

# [1.25.0](https://github.com/lmarqs/terraform-ui/compare/v1.24.0...v1.25.0) (2026-11-05)


### Features

* **docs:** page only out of the hero and invite the reader to drive ([6fd0422](https://github.com/lmarqs/terraform-ui/commit/6fd0422928f0cd3b65614823c61617ca13510630))

# [1.24.0](https://github.com/lmarqs/terraform-ui/compare/v1.23.0...v1.24.0) (2026-11-05)


### Features

* **docs:** hand the tour the whole slide when the reader takes the keys ([97fd815](https://github.com/lmarqs/terraform-ui/commit/97fd8153b9edb7a6b24867fd7d4b7a2b31b50141))
* **docs:** make the demo the hero and drop the base illustration ([bd4b2e0](https://github.com/lmarqs/terraform-ui/commit/bd4b2e0306e57d66a6e2dfe34045bcde5e4ca4da))

# [1.23.0](https://github.com/lmarqs/terraform-ui/compare/v1.22.0...v1.23.0) (2026-11-05)


### Features

* **demo:** export the before/after plan rows for the landing tour ([b21bb40](https://github.com/lmarqs/terraform-ui/commit/b21bb4050a6951054aba251fc6cc9d513ee32344)), closes [#83](https://github.com/lmarqs/terraform-ui/issues/83)
* **docs:** replace the before/after flow with an interactive tfui tour ([6407d18](https://github.com/lmarqs/terraform-ui/commit/6407d181d9d1a52aa3dc92767efcb1b94054a2b2)), closes [#83](https://github.com/lmarqs/terraform-ui/issues/83)

# [1.22.0](https://github.com/lmarqs/terraform-ui/compare/v1.21.1...v1.22.0) (2026-11-05)


### Features

* **demo:** real before/after plan fixture for the landing page ([0e4b217](https://github.com/lmarqs/terraform-ui/commit/0e4b217a1a26e6b4a67231ee464339788f8e0b8c)), closes [#81](https://github.com/lmarqs/terraform-ui/issues/81)
* **docs:** show a real plan flowing through tfui on the first screen ([1ff5ce3](https://github.com/lmarqs/terraform-ui/commit/1ff5ce397015baf900dd888e73bdcef281221ec2)), closes [#81](https://github.com/lmarqs/terraform-ui/issues/81)

## [1.21.1](https://github.com/lmarqs/terraform-ui/compare/v1.21.0...v1.21.1) (2026-11-05)


### Bug Fixes

* **docs:** shrink the landing hero image to fit the viewport ([41073c2](https://github.com/lmarqs/terraform-ui/commit/41073c2e81b572ae8b4180c21e29abfb0656a0ec))

# [1.21.0](https://github.com/lmarqs/terraform-ui/compare/v1.20.1...v1.21.0) (2026-11-05)


### Bug Fixes

* **docs:** address review findings on the new theme ([b6ec8b1](https://github.com/lmarqs/terraform-ui/commit/b6ec8b16a45fb044b51f6eef3065a6188d964590))


### Features

* **docs:** illustrated landing page ([0c77445](https://github.com/lmarqs/terraform-ui/commit/0c77445376163ebfc45d68847d415a2bb9bc68f7)), closes [#76](https://github.com/lmarqs/terraform-ui/issues/76) [#77](https://github.com/lmarqs/terraform-ui/issues/77) [#71](https://github.com/lmarqs/terraform-ui/issues/71)
* **docs:** replace just-the-docs with a hand-written theme ([0fea2c4](https://github.com/lmarqs/terraform-ui/commit/0fea2c452b0582bdbe1a91ca121a5e9d88f42ca9)), closes [#71](https://github.com/lmarqs/terraform-ui/issues/71)

## [1.20.1](https://github.com/lmarqs/terraform-ui/compare/v1.20.0...v1.20.1) (2026-09-12)


### Bug Fixes

* **plan,state:** pin every resource under a module row ([b6892b2](https://github.com/lmarqs/terraform-ui/commit/b6892b2c2aa9d991c2463cdb23ff1fa95fe06df9)), closes [#62](https://github.com/lmarqs/terraform-ui/issues/62)


### Performance Improvements

* **sdk:** resolve pin membership through a set, not a scan ([c20e91f](https://github.com/lmarqs/terraform-ui/commit/c20e91fc854faa8a9b291ace8e557704c1f029fd)), closes [#62](https://github.com/lmarqs/terraform-ui/issues/62)

# [1.20.0](https://github.com/lmarqs/terraform-ui/compare/v1.19.1...v1.20.0) (2026-07-29)


### Bug Fixes

* **cli:** honor --chdir in force-unlock and workspace commands ([3c900d0](https://github.com/lmarqs/terraform-ui/commit/3c900d0d35eec0d8e919199349e35803321e338d)), closes [#51](https://github.com/lmarqs/terraform-ui/issues/51)
* **cli:** take --target values verbatim instead of parsing them as CSV ([a34d715](https://github.com/lmarqs/terraform-ui/commit/a34d71551d8ce24f2fb49416f25834d5d4235c50)), closes [#59](https://github.com/lmarqs/terraform-ui/issues/59)
* **ui:** render at a default size when the terminal reports 0x0 ([31b4dd6](https://github.com/lmarqs/terraform-ui/commit/31b4dd62dc54d5c8bc5e04ed1b8e553cd94125bd)), closes [#55](https://github.com/lmarqs/terraform-ui/issues/55)


### Features

* **apply:** report terraform's resource tally in the headless outcome ([f4c5041](https://github.com/lmarqs/terraform-ui/commit/f4c50416c81eca8b365c398662231325b0f868ef)), closes [#54](https://github.com/lmarqs/terraform-ui/issues/54)
* **cli:** add --lock and --lock-timeout to plan and apply ([ce89e8d](https://github.com/lmarqs/terraform-ui/commit/ce89e8d0438b2488fd08663825b9af7b8d8d0c03)), closes [#58](https://github.com/lmarqs/terraform-ui/issues/58)
* **config:** make the plugin block reach the plugin it names ([4e417e4](https://github.com/lmarqs/terraform-ui/commit/4e417e463e3f94e1b93308b280651167db5a7d43)), closes [#57](https://github.com/lmarqs/terraform-ui/issues/57)

## [1.19.1](https://github.com/lmarqs/terraform-ui/compare/v1.19.0...v1.19.1) (2026-07-29)


### Bug Fixes

* **plan:** honor --target and count changes in JSON mode ([b1adf5d](https://github.com/lmarqs/terraform-ui/commit/b1adf5d1298403c9ed89c585423cb91c37c2bc08)), closes [#52](https://github.com/lmarqs/terraform-ui/issues/52) [#53](https://github.com/lmarqs/terraform-ui/issues/53)

# [1.19.0](https://github.com/lmarqs/terraform-ui/compare/v1.18.6...v1.19.0) (2026-07-24)


### Bug Fixes

* **apply:** emit outcome on stderr ([9e2becf](https://github.com/lmarqs/terraform-ui/commit/9e2becf97031260796656950fbcd800eded2baec)), closes [#48](https://github.com/lmarqs/terraform-ui/issues/48)
* **plan:** surface terraform errors on stderr and exit 1 ([98303b9](https://github.com/lmarqs/terraform-ui/commit/98303b905502fdc9972dbb089bb4a887f36b3e74)), closes [#48](https://github.com/lmarqs/terraform-ui/issues/48)
* **taint,untaint,import:** run headlessly without the confirm prompt ([ab18b30](https://github.com/lmarqs/terraform-ui/commit/ab18b306b5a66782737056c15335b5794389a98f)), closes [#48](https://github.com/lmarqs/terraform-ui/issues/48)
* **validate:** stop claiming valid and exit non-zero when the run fails ([9e12079](https://github.com/lmarqs/terraform-ui/commit/9e12079f8a273903d9936acb1c8d7e5836a9e6cd)), closes [#48](https://github.com/lmarqs/terraform-ui/issues/48)


### Features

* **cli:** treat agent environments as headless ([7275f6b](https://github.com/lmarqs/terraform-ui/commit/7275f6bf67449717d7ff19e903dc3b9174ab4a49)), closes [#48](https://github.com/lmarqs/terraform-ui/issues/48)
* **sdk:** action runner exposes terminal status and outcome emitters ([7b09f8b](https://github.com/lmarqs/terraform-ui/commit/7b09f8bb6dd0adf950c025890adb146a82320a5c)), closes [#48](https://github.com/lmarqs/terraform-ui/issues/48)

## [1.18.6](https://github.com/lmarqs/terraform-ui/compare/v1.18.5...v1.18.6) (2026-07-12)


### Bug Fixes

* **init:** exit non-zero and stop claiming success when init fails ([8527b1c](https://github.com/lmarqs/terraform-ui/commit/8527b1c6707fe7b387c7743711704d88497a9688)), closes [#47](https://github.com/lmarqs/terraform-ui/issues/47)

## [1.18.5](https://github.com/lmarqs/terraform-ui/compare/v1.18.4...v1.18.5) (2026-07-08)


### Bug Fixes

* **state:** share Show resource-JSON so macro path keeps Tainted ([59fad61](https://github.com/lmarqs/terraform-ui/commit/59fad61c8a459e059bfdd75bdace8e8bf8ac9da4)), closes [#46](https://github.com/lmarqs/terraform-ui/issues/46) [#46](https://github.com/lmarqs/terraform-ui/issues/46)

## [1.18.4](https://github.com/lmarqs/terraform-ui/compare/v1.18.3...v1.18.4) (2026-07-08)


### Bug Fixes

* **pins:** clear the targeting selection once the plan scope is spent ([c2daba4](https://github.com/lmarqs/terraform-ui/commit/c2daba4a4657572356acc97a87ccb7207f140ee6)), closes [#39](https://github.com/lmarqs/terraform-ui/issues/39) [#38](https://github.com/lmarqs/terraform-ui/issues/38)
* **sdk:** drive OnlyPinsChanged by provenance, not a Prev/Next diff ([c5d67a0](https://github.com/lmarqs/terraform-ui/commit/c5d67a0d959d729dbb346e7f1ccb7cff1bd4d4a3)), closes [#37](https://github.com/lmarqs/terraform-ui/issues/37)

## [1.18.3](https://github.com/lmarqs/terraform-ui/compare/v1.18.2...v1.18.3) (2026-07-08)


### Bug Fixes

* **plan:** refresh the pinned-only view when a pin is toggled ([55c9e45](https://github.com/lmarqs/terraform-ui/commit/55c9e45f8f01c685f2ccbc57d27272a3495f92c2)), closes [#36](https://github.com/lmarqs/terraform-ui/issues/36)
* **ui:** clamp the status/hint bar to a single line ([befeb37](https://github.com/lmarqs/terraform-ui/commit/befeb378e0ce4b5fb947639e1fcca83b0bb40a68)), closes [#42](https://github.com/lmarqs/terraform-ui/issues/42)
* **ui:** don't fire a ContextChangedEvent when clearing already-empty pins ([317db27](https://github.com/lmarqs/terraform-ui/commit/317db27970a02da13de00d1297c9e63e31e5d60b)), closes [#38](https://github.com/lmarqs/terraform-ui/issues/38) [#39](https://github.com/lmarqs/terraform-ui/issues/39)

## [1.18.2](https://github.com/lmarqs/terraform-ui/compare/v1.18.1...v1.18.2) (2026-07-08)


### Bug Fixes

* **state:** make ctrl+u (unpin all) actually clear pins ([963c133](https://github.com/lmarqs/terraform-ui/commit/963c133a84289c52f87444eac941dd639ccad3ee)), closes [#35](https://github.com/lmarqs/terraform-ui/issues/35)
* **ui:** remove dead '? help' hint from the status bar ([14ef8a9](https://github.com/lmarqs/terraform-ui/commit/14ef8a9be6add0ab46a55e23fea011595bf2d739)), closes [#41](https://github.com/lmarqs/terraform-ui/issues/41)

## [1.18.1](https://github.com/lmarqs/terraform-ui/compare/v1.18.0...v1.18.1) (2026-07-08)


### Bug Fixes

* **state:** don't wipe the resource list when a pin is toggled ([3932249](https://github.com/lmarqs/terraform-ui/commit/3932249e9dfa8c02e454972bfe26ecf047680d32)), closes [#34](https://github.com/lmarqs/terraform-ui/issues/34)

# [1.18.0](https://github.com/lmarqs/terraform-ui/compare/v1.17.2...v1.18.0) (2026-07-08)


### Bug Fixes

* make q/esc leave the init success screen to home ([8563c60](https://github.com/lmarqs/terraform-ui/commit/8563c60094b51cbf345bf5b0baac3e1ec4fcdfec))


### Features

* show success message after init instead of auto-returning home ([19a4cd2](https://github.com/lmarqs/terraform-ui/commit/19a4cd21b23749118ef01aed17f0c33147b39820))

## [1.17.2](https://github.com/lmarqs/terraform-ui/compare/v1.17.1...v1.17.2) (2026-07-08)


### Bug Fixes

* **plan:** sync tree pin markers on pin toggle ([4d9a5db](https://github.com/lmarqs/terraform-ui/commit/4d9a5db28e7aefa8162e18919c580449a6c021aa))

## [1.17.1](https://github.com/lmarqs/terraform-ui/compare/v1.17.0...v1.17.1) (2026-07-02)


### Bug Fixes

* **init:** drop incompatible -lock/-lock-timeout options ([060bc43](https://github.com/lmarqs/terraform-ui/commit/060bc43d3357dc91d4851a8eb20638b892af551b))

# [1.17.0](https://github.com/lmarqs/terraform-ui/compare/v1.16.0...v1.17.0) (2026-07-01)


### Features

* show elapsed-time header immediately in stream frame ([1e8cecc](https://github.com/lmarqs/terraform-ui/commit/1e8ceccd802153ff01d0887efe48db1525722955))

# [1.16.0](https://github.com/lmarqs/terraform-ui/compare/v1.15.1...v1.16.0) (2026-06-30)


### Features

* auto-select chdir when only one member configured ([6abb2a9](https://github.com/lmarqs/terraform-ui/commit/6abb2a9ac2e590f7c7b1d41c6cc8b936e0081043))
* surface terraform init options as typed form fields with space toggle ([02186c6](https://github.com/lmarqs/terraform-ui/commit/02186c6fbb76053b33d0a555a619f7be7e25d9a3))

## [1.15.1](https://github.com/lmarqs/terraform-ui/compare/v1.15.0...v1.15.1) (2026-06-29)


### Bug Fixes

* **apply:** show plan changes before confirming standalone apply ([ccecac1](https://github.com/lmarqs/terraform-ui/commit/ccecac1e310dd644389d95bf6cb694e8681b33a7))

# [1.15.0](https://github.com/lmarqs/terraform-ui/compare/v1.14.0...v1.15.0) (2026-06-20)


### Bug Fixes

* **apply:** Enter confirms apply (Enter/Esc parity = yes/no) ([5cddbfe](https://github.com/lmarqs/terraform-ui/commit/5cddbfe0782108690c667fb319ff10e11e5f00d3))
* **apply:** give Enter parity with Esc in apply confirmation ([b316d46](https://github.com/lmarqs/terraform-ui/commit/b316d46c0be142193521fa0e0a6bea5678eb6c58))
* **apply:** never apply without explicit confirmation ([f38a939](https://github.com/lmarqs/terraform-ui/commit/f38a9394f13efa69559708677f06e8db4e12cdd8))
* **apply:** satisfy staticcheck ST1005 on non-interactive error ([a0b60bb](https://github.com/lmarqs/terraform-ui/commit/a0b60bb8e9b1d219a6ee3ee8d1a99e2688635ed8))


### Features

* **sdk:** unify confirmation keys to y/Y/Enter + n/N/Esc ([ddfe716](https://github.com/lmarqs/terraform-ui/commit/ddfe7160b449ec69297e697bbeccc51d2855d248))

# [1.14.0](https://github.com/lmarqs/terraform-ui/compare/v1.13.0...v1.14.0) (2026-06-12)


### Features

* **config:** default to single "." member when none configured ([6e62d6e](https://github.com/lmarqs/terraform-ui/commit/6e62d6eae96855967efa96b0886b4f3458713c14))

# [1.13.0](https://github.com/lmarqs/terraform-ui/compare/v1.12.0...v1.13.0) (2026-06-08)


### Features

* **sdk:** add ActionRunner — deep lifecycle for verb-first actions ([af08dad](https://github.com/lmarqs/terraform-ui/commit/af08dad72d1a91cc4d9f8b2e0b00f04197358964))

# [1.12.0](https://github.com/lmarqs/terraform-ui/compare/v1.11.0...v1.12.0) (2026-05-27)


### Bug Fixes

* **ci:** resolve integration test failures masked by 3m timeout ([026e70e](https://github.com/lmarqs/terraform-ui/commit/026e70ef60c8345aae8452d8ea841ad9bcacf8eb))
* **cmd:** ExtraArgs overwrite bug + remove dead ActivateWithArgs + DRY registry ([522a0a8](https://github.com/lmarqs/terraform-ui/commit/522a0a819f4b9a661f487e0f57a8d2009bc9bae5))


### Features

* **sdk:** add raw-bytes JSON Service variants ([6ec62b6](https://github.com/lmarqs/terraform-ui/commit/6ec62b699a9f1bab7ff08a1f03ce199e02313565))

# [1.11.0](https://github.com/lmarqs/terraform-ui/compare/v1.10.0...v1.11.0) (2026-05-24)


### Features

* **sdk:** add PluginBase to absorb plugin DI boilerplate ([30fdfb1](https://github.com/lmarqs/terraform-ui/commit/30fdfb179fff2dd557a109be2db4e21571fbeedf))
* **sdk:** promote PinnedCount to PluginBase ([1309e74](https://github.com/lmarqs/terraform-ui/commit/1309e74d3f109f4cd8d04f3b932e81ff68cde421))

# [1.10.0](https://github.com/lmarqs/terraform-ui/compare/v1.9.1...v1.10.0) (2026-05-24)


### Bug Fixes

* **apply:** wire AutoApprove through to macro output for CLI compat ([a0658cf](https://github.com/lmarqs/terraform-ui/commit/a0658cf4979b1dcfba11b6b81db4bc27e0d94a16))
* remove plan file deletion from exec service Apply() ([4ece192](https://github.com/lmarqs/terraform-ui/commit/4ece192711c10ac6bc6fbaa2214eed5fbd832fa3))


### Features

* **sdk:** add BackendMode type replacing *bool on InitOptions ([72b0b14](https://github.com/lmarqs/terraform-ui/commit/72b0b1474fb02c26f6623852d1ec7ab6d84ae30c))
* **sdk:** add Chdir type for relative member path ([ea8020d](https://github.com/lmarqs/terraform-ui/commit/ea8020da00e7062d9e2e1fa96a8f485e10da8c12))
* **sdk:** add PlanFile type with lifecycle-aware cleanup ([be8fd9e](https://github.com/lmarqs/terraform-ui/commit/be8fd9e604989797d84a2fdefaed065a6b2a5882))
* **sdk:** add rich domain types for Workspace, Address, LockMode, RefreshMode, DiagnosticSeverity ([6f3d4a7](https://github.com/lmarqs/terraform-ui/commit/6f3d4a7833d1ab0318fd0f55656948ce941d5b0c))

## [1.9.1](https://github.com/lmarqs/terraform-ui/compare/v1.9.0...v1.9.1) (2026-05-22)


### Bug Fixes

* **test:** update compat tapes for single-step apply confirmation ([be3947b](https://github.com/lmarqs/terraform-ui/commit/be3947b95cc7a5c7e0ee20f05b60f935f1e62379))

# [1.9.0](https://github.com/lmarqs/terraform-ui/compare/v1.8.0...v1.9.0) (2026-05-22)


### Features

* **cli:** wire --auto-approve and --target to apply plugin ([cee48e1](https://github.com/lmarqs/terraform-ui/commit/cee48e15e29c4278a6371c92574177d99966758a))

# [1.8.0](https://github.com/lmarqs/terraform-ui/compare/v1.7.3...v1.8.0) (2026-05-22)


### Bug Fixes

* add write permission to pull-requests ([f281061](https://github.com/lmarqs/terraform-ui/commit/f281061c2bdf19d0e1d7793a6e032706524f786f))
* **ci:** add top-level report job with proper permissions and checkout ([edd4e62](https://github.com/lmarqs/terraform-ui/commit/edd4e6294173fd468e126637c8fc290d2312a8f5))
* **ci:** export test reports as artifact instead of inline reporter ([9652ac3](https://github.com/lmarqs/terraform-ui/commit/9652ac3844df90a0b12d7db5165cb325d0360a33))
* **ci:** move test reporter to top-level workflow to fix check run permissions ([d81a6b3](https://github.com/lmarqs/terraform-ui/commit/d81a6b356a379b2707c189000d90c15df722218c))
* **ci:** pass pull-requests:write to build workflow caller ([eee9cfe](https://github.com/lmarqs/terraform-ui/commit/eee9cfe1fd5962ffb439f21eaae0bb9de14c688a))
* route stream messages only to active plugin ([ba080f0](https://github.com/lmarqs/terraform-ui/commit/ba080f0a34e806e618a51055e76d8467035a8eae))
* skip stack-based key routing when stack is empty ([2e8fafd](https://github.com/lmarqs/terraform-ui/commit/2e8fafdb97691af93db9cd7a79ce564610eb0c06))


### Features

* add StreamFrame for real-time terraform output ([739994f](https://github.com/lmarqs/terraform-ui/commit/739994f20c5540abd1a684a639031d4be3ffe015))
* add StreamFrame for real-time terraform output ([#12](https://github.com/lmarqs/terraform-ui/issues/12)) ([0a8592c](https://github.com/lmarqs/terraform-ui/commit/0a8592ce51742d4fea80320a949d5c8558af6701)), closes [#ci](https://github.com/lmarqs/terraform-ui/issues/ci)

## [1.7.3](https://github.com/lmarqs/terraform-ui/compare/v1.7.2...v1.7.3) (2026-05-21)


### Bug Fixes

* **ci:** pass secrets to release workflow ([063e123](https://github.com/lmarqs/terraform-ui/commit/063e12318429c26348a8d7b4b1043b30c5ff84ca))

## [1.7.2](https://github.com/lmarqs/terraform-ui/compare/v1.7.1...v1.7.2) (2026-05-21)


### Bug Fixes

* log reason for headless/interactive mode detection ([6c79196](https://github.com/lmarqs/terraform-ui/commit/6c791967399c07c1de5e8a44cdafbf633f42e0ab))

## [1.7.1](https://github.com/lmarqs/terraform-ui/compare/v1.7.0...v1.7.1) (2026-05-21)


### Bug Fixes

* serialize terraform CLI calls per directory via DirLock ([e19ccb4](https://github.com/lmarqs/terraform-ui/commit/e19ccb4921e9a25bca46859533a813de2618532d))

# [1.7.0](https://github.com/lmarqs/terraform-ui/compare/v1.6.0...v1.7.0) (2026-05-20)


### Bug Fixes

* move backend to bool flags in normalizer ([2ea39bb](https://github.com/lmarqs/terraform-ui/commit/2ea39bbdc8af63af5292f74f97ca97d0ff9a6feb))


### Features

* init plugin accepts CLI flags and implements ActivateWithArgs ([0b6015d](https://github.com/lmarqs/terraform-ui/commit/0b6015dbccd5bb9b0dda380f9583cb69fbcc580b))

# [1.6.0](https://github.com/lmarqs/terraform-ui/compare/v1.5.1...v1.6.0) (2026-05-20)


### Bug Fixes

* output filter test asserts wrong string literal ([b94bca9](https://github.com/lmarqs/terraform-ui/commit/b94bca975e698ebd268987c0a4bb7760eeda5345))
* plan filter should show list content during filtering ([b840e3a](https://github.com/lmarqs/terraform-ui/commit/b840e3ac057416552a839f8a56461b32a5ca417c))


### Features

* add batch action palette to plan plugin ([c8f5e47](https://github.com/lmarqs/terraform-ui/commit/c8f5e4742b6298b2a4d137189ee5bd1be25ac577))
* use filter symbol ([27a6f1c](https://github.com/lmarqs/terraform-ui/commit/27a6f1c63dd51c22ff0e6cae68db2a3c25a3c071))

## [1.5.1](https://github.com/lmarqs/terraform-ui/compare/v1.5.0...v1.5.1) (2026-05-19)


### Bug Fixes

* **ci:** update release workflow to use release:run task name ([825baec](https://github.com/lmarqs/terraform-ui/commit/825baec95738db71aee992522a2da04b278c3ee7))

# [1.5.0](https://github.com/lmarqs/terraform-ui/compare/v1.4.0...v1.5.0) (2026-05-19)


### Bug Fixes

* activate chdir picker on startup when no --chdir passed ([435034c](https://github.com/lmarqs/terraform-ui/commit/435034c0060660de17d470646e55230da413c31b))
* add -json flag to validate command for CLI consistency ([a440466](https://github.com/lmarqs/terraform-ui/commit/a440466759c3bdf2193c10e88fd73693806e4c8a))
* add viewport windowing to home screen menu ([0d383d6](https://github.com/lmarqs/terraform-ui/commit/0d383d6d448edd7fc4a45a7e59becef973d0be59))
* align coverage threshold to 100% across all docs and config ([89803d6](https://github.com/lmarqs/terraform-ui/commit/89803d63b34c25c5d4309fb17a8b717c2bcf156d))
* apply Busy guard to bare q key, not just :q command ([b01137b](https://github.com/lmarqs/terraform-ui/commit/b01137b4b383b2468fd0cf22299cd1ca605049f1))
* apply plugin esc handler and ctrl+r elapsed time reset ([318231a](https://github.com/lmarqs/terraform-ui/commit/318231aa7effddaae2f1f5e28709ce9651c520f0))
* broadcast result messages to all plugins, not just active ([d99cfb8](https://github.com/lmarqs/terraform-ui/commit/d99cfb8610603d9b5179adfa2cea194c81bde185))
* cancel in-flight terraform operations on plugin deactivation ([d03e7e2](https://github.com/lmarqs/terraform-ui/commit/d03e7e2b92994310f6f96f95c53a99ba3e77e693))
* **ci:** add actions:write permission for pages deploy trigger ([0270a5f](https://github.com/lmarqs/terraform-ui/commit/0270a5faeaccbff19e5bd3918c18ec4ca1cb4a5e))
* **ci:** correct binaries job dependency on renamed check job ([e5f4330](https://github.com/lmarqs/terraform-ui/commit/e5f4330990570dd98843a9a3e8aff52b806ca1a7))
* **ci:** fix release — Docker Hub publish and demo:generate arg leak ([a437e6e](https://github.com/lmarqs/terraform-ui/commit/a437e6e6c23bdf152a222975afdc1fec6f96458e))
* **ci:** grant actions:write to release caller ([bae6cb3](https://github.com/lmarqs/terraform-ui/commit/bae6cb33b1b27fba1e1920540d0ba72ef00397ba))
* **ci:** simplify release:prepare — drop redundant build and demo step ([67f9979](https://github.com/lmarqs/terraform-ui/commit/67f99798aefd6fb064dea492e4ed3850b7b64287))
* **ci:** use --quiet instead of -q for bundle install ([cd8fb48](https://github.com/lmarqs/terraform-ui/commit/cd8fb488ccf3cdcf6dd80a4340c97604893cae3b))
* clear pins when chdir changes ([1383018](https://github.com/lmarqs/terraform-ui/commit/13830186bbfdb6f3f213a7b16b8399c895514c3f))
* **cli:** init command respects --chdir, gates stderr on --ci ([afb5d76](https://github.com/lmarqs/terraform-ui/commit/afb5d7603777911151880370177a6c6cffee73c2))
* context plugin navigates to "chdir" instead of stale "scope" ID ([efaf883](https://github.com/lmarqs/terraform-ui/commit/efaf883a0081c356e6b6c98ae84ae085a222399a))
* ctrl+r in state view now bypasses cache for fresh data ([dc116dd](https://github.com/lmarqs/terraform-ui/commit/dc116dda0a69b7bc7eeb37d6843bf62b458ff7a0))
* deactivate stackable plugin when esc empties its stack ([bc53855](https://github.com/lmarqs/terraform-ui/commit/bc53855c49acefeb9f2c5389e6f1eef7409444fb))
* **demo:** auto-copy GIFs to docs/assets/demo/ in generate script ([bd02831](https://github.com/lmarqs/terraform-ui/commit/bd02831eaea386554045aea26ea2bad9f6aeda42))
* **demo:** auto-measure font cell dimensions to prevent GIF clipping ([f4354c5](https://github.com/lmarqs/terraform-ui/commit/f4354c59fa74ebe71254c471bbc4c3e786b78859))
* ensure loading feedback renders during force-unlock operation ([1fbb656](https://github.com/lmarqs/terraform-ui/commit/1fbb6562e1261272008196565362df82f226dade))
* esc during apply confirmation returns to plan ([5fdda1d](https://github.com/lmarqs/terraform-ui/commit/5fdda1d39d099b15d1842329f088ec002a8b0fac))
* esc from NavPush plugin returns to origin, not home ([b254db9](https://github.com/lmarqs/terraform-ui/commit/b254db90bfd78e0e21f0781582907e1363ea2c6f))
* esc in apply returns to plan instead of going home ([91ad80a](https://github.com/lmarqs/terraform-ui/commit/91ad80a6adf69557e484114f01e0a83901ca78c3))
* event handlers must not start async operations ([685bb04](https://github.com/lmarqs/terraform-ui/commit/685bb04c61dbf81d5eb3c2cbc156f60d71b38fcf))
* exclude timer ticks from message broadcast ([4ba022a](https://github.com/lmarqs/terraform-ui/commit/4ba022a856e2540f53e10ea19929bfd246427bf2))
* **form:** remove space-as-select from FormFrame ([64f3958](https://github.com/lmarqs/terraform-ui/commit/64f395861b89a58c0d9809b482e532bbe74ed838))
* **form:** use sdk.HintCancel constant and remove dead q handler ([e71d58b](https://github.com/lmarqs/terraform-ui/commit/e71d58b609fac61416d5b199e3896998209fc663))
* goimports formatting in cli.go ([42cd8ab](https://github.com/lmarqs/terraform-ui/commit/42cd8ab0ee956a80ad1762e71dcd9bab638d61cd))
* **init:** form submit now correctly transitions to loading state ([3fce681](https://github.com/lmarqs/terraform-ui/commit/3fce6810f980d73b6ecb4f91be30ae7e5d8e923f))
* invalidate state cache after Taint and Untaint operations ([6186017](https://github.com/lmarqs/terraform-ui/commit/61860173e2023c2f5b7fabec1182064b1a34f769))
* keep selectable arrow visible when form field is focused ([ada1f57](https://github.com/lmarqs/terraform-ui/commit/ada1f57973857c8c5ac3081926ee7c08519c106c))
* load workspaces eagerly so picker opens instantly ([4a6e543](https://github.com/lmarqs/terraform-ui/commit/4a6e543d0ba160ad2c36969e9c2b338527f8ddcd))
* **macro:** address review findings in recorder ([0b017f8](https://github.com/lmarqs/terraform-ui/commit/0b017f8919572b394776ef5b9342f6d60596a603))
* normalize all multi-char single-dash flags to double-dash ([cf5d7ac](https://github.com/lmarqs/terraform-ui/commit/cf5d7ac145b1ceae7b80c47cfe154fa2cfe1c12b))
* **pages:** add Gemfile.lock and trigger on workflow changes ([d8dcb3a](https://github.com/lmarqs/terraform-ui/commit/d8dcb3a316aed7842dee8c24c5728a93a5d84958))
* **pages:** use ruby/setup-ruby for just-the-docs theme support ([0c0858c](https://github.com/lmarqs/terraform-ui/commit/0c0858c4c9b7acc99e2d1908bf4f252b677bb91f))
* pass -target flags in apply and emit PlanInvalidatedEvent on success ([8ffe8c3](https://github.com/lmarqs/terraform-ui/commit/8ffe8c32bcfb5d85cd4d6fe19fe6b0600894d4e7))
* plan inspect frame view delegation and update macro tape ([a1c3cc4](https://github.com/lmarqs/terraform-ui/commit/a1c3cc4702f4d4b145a4fca48f9356ddfb543104))
* **plan:** preserve results on PlanInvalidatedEvent, mark stale ([6f5c275](https://github.com/lmarqs/terraform-ui/commit/6f5c27599ff48a108ce5ca73be9129bb5084191e))
* **plan:** restart timer tick chain on re-activate while loading ([3d4431f](https://github.com/lmarqs/terraform-ui/commit/3d4431f9838773a23d81fe04eddee7a27a14daa2))
* preserve chdir in header on workspace change ([5b1d98a](https://github.com/lmarqs/terraform-ui/commit/5b1d98adbd227cacd1d00941777f72745fa6219e))
* prune stale pins when plan results change ([38dd880](https://github.com/lmarqs/terraform-ui/commit/38dd880019b4a9570d623a6ff4b3544aa28e3b2c))
* remove agg from Python deps (it's a Rust binary, not a pip package) ([62a339d](https://github.com/lmarqs/terraform-ui/commit/62a339db227c81e6665230b578437df82e600810))
* remove background pre-loading, document no-magic-behavior principle ([aad3e3f](https://github.com/lmarqs/terraform-ui/commit/aad3e3fb087362aaa8df901d0f3d0e55c9f23667))
* remove double confirmation, show esc hint, reset on re-activate ([9d85d16](https://github.com/lmarqs/terraform-ui/commit/9d85d165e5a61a02fdb3bccc7ea365cf0d5b1830))
* remove redundant tfuiblast alias superseded by wildcard rule ([60195bc](https://github.com/lmarqs/terraform-ui/commit/60195bcd7784c57ea26e1a78d7535de8e4682225))
* remove unused encoding/json import from service_cache.go ([3db19a6](https://github.com/lmarqs/terraform-ui/commit/3db19a64c6eeba98cbd194140611a7447cd49fa1))
* remove unused import and dead code in ai tests ([56ae25f](https://github.com/lmarqs/terraform-ui/commit/56ae25fa68bdbe13672b62f9a88fd12e55e8299b))
* rename CLI command `workspace` to `workspaces` for consistency ([ec61285](https://github.com/lmarqs/terraform-ui/commit/ec61285905819c0b403423338e8763db69045974))
* rename header label "Scope:" to "Chdir:" to match terminology ([bdeaabd](https://github.com/lmarqs/terraform-ui/commit/bdeaabd390833e11ba628eabfe58712936568c65))
* replace single-level returnTo with multi-level navStack ([b28fd92](https://github.com/lmarqs/terraform-ui/commit/b28fd927ef4732ac2a5266619c472ff5b882bcbe))
* return to home screen after chdir selection ([2a193db](https://github.com/lmarqs/terraform-ui/commit/2a193db626e892b825b48e1208291b55f719139c))
* **sdk:** width-aware padding in scroll gutter ([38e105b](https://github.com/lmarqs/terraform-ui/commit/38e105beeb554ab31e236e428e487e4f7e78782f))
* show chdir value in header when --chdir flag is passed ([fe048e6](https://github.com/lmarqs/terraform-ui/commit/fe048e66c15ac653288a8a5cc322a57d006202ba))
* show context-appropriate hints on home screen ([c7461fa](https://github.com/lmarqs/terraform-ui/commit/c7461fae641dc7c95c4a9f6e805088fe4f4eec6b))
* show ctrl+r refresh hint in state plugin ([36ecd3e](https://github.com/lmarqs/terraform-ui/commit/36ecd3ebec7f17cf11ab903d6b0909f6c6bc7a5b))
* show loading state during force-unlock in plan and state plugins ([63496f9](https://github.com/lmarqs/terraform-ui/commit/63496f98aa80b1eadbe22edea7fb7d36df0aa55e))
* skip plan file for targeted apply (terraform incompatibility) ([60837a6](https://github.com/lmarqs/terraform-ui/commit/60837a68aa50ea8ad80e9b3272b63937e3633097))
* state/plan clear lock panel on LockClearedEvent ([3a6f50c](https://github.com/lmarqs/terraform-ui/commit/3a6f50c91d5d70aea86ba29bcae10c7e82cdbfce))
* **state:** restart timer tick chain on re-activate while loading ([b144425](https://github.com/lmarqs/terraform-ui/commit/b14442563cd6704d8f0232b90aaf21567957e3db))
* **test:** add timeout to runTfui and fix phantom field assertions ([ab09583](https://github.com/lmarqs/terraform-ui/commit/ab095838c22d85722dee22b40b703b59f6baac9c))
* **test:** simplify integration tests to terraform-only ([e845784](https://github.com/lmarqs/terraform-ui/commit/e845784127f1172bba61f0e652bfe1e067190ebe))
* **test:** tolerate exit code 2 from plan (changes present) ([3f0cfd4](https://github.com/lmarqs/terraform-ui/commit/3f0cfd4bdb4c9a91006c1365baed0d2098e8efee))
* **test:** update integration test and macro tapes for current API ([ec7bb75](https://github.com/lmarqs/terraform-ui/commit/ec7bb752b528d4ece72755a8839a9c761395e1a5))
* **ui:** add missing mock types for app coverage tests ([134e190](https://github.com/lmarqs/terraform-ui/commit/134e190a79485886ee05f9dd49f30e83e1767495))
* **ui:** clear lock and stale state on context switch ([80cb9f8](https://github.com/lmarqs/terraform-ui/commit/80cb9f8950aed4e4d0344327435a1ce61c11117f))
* **ui:** remove horizontal padding from actions bar ([0d87520](https://github.com/lmarqs/terraform-ui/commit/0d87520dcaa47efca085d4a5a90ee7fe29e97f8c))
* **ui:** respect navStack when stackable plugin's stack empties ([bf32d91](https://github.com/lmarqs/terraform-ui/commit/bf32d9119e00c43923ac619182d12612172d7cfb))
* **ui:** show project/chdir/workspace in standalone header ([0300597](https://github.com/lmarqs/terraform-ui/commit/0300597ff25356ed94213eb04e108c80e60e31f3))
* **ui:** swap standalone header positions — context left, tfui right ([81a6b88](https://github.com/lmarqs/terraform-ui/commit/81a6b8804505c7c2c8fd1aaccd7f471d008367e7))
* use display width for border title padding ([adc2d36](https://github.com/lmarqs/terraform-ui/commit/adc2d36927fbef6e4bb2bff698f34169334385b9))
* **ux:** make form submit button visually distinct ([0fcadbc](https://github.com/lmarqs/terraform-ui/commit/0fcadbc20a564dd6b877b1fe91e32bafce76e6d4))


### Features

* add :q and :q! built-in commands to command mode ([5e269b7](https://github.com/lmarqs/terraform-ui/commit/5e269b7112933e362bb7bb1ec73aa57602999fe7))
* add :version TUI plugin ([c2ea779](https://github.com/lmarqs/terraform-ui/commit/c2ea779f4b5a447bbbb9acfba3b7f8f16d064b79))
* add arch-checker agent for architectural boundary auditing ([ca42377](https://github.com/lmarqs/terraform-ui/commit/ca4237735f2b31354012b223eaaec15eaf899aa8))
* add Busy interface to SDK for quit-guard support ([e06dbb7](https://github.com/lmarqs/terraform-ui/commit/e06dbb7ea4f2c7845f97d8757f7ec05e547fc5a0))
* add elapsed time to forceunlock loading state ([99da623](https://github.com/lmarqs/terraform-ui/commit/99da623e33579f7ab348c2793204811e19c2cc6a))
* add elapsed time to output loading state ([758e4ae](https://github.com/lmarqs/terraform-ui/commit/758e4aecd2888b66f74bc90f9d6f5d50db2bc60c))
* add elapsed time to plan loading state ([2222402](https://github.com/lmarqs/terraform-ui/commit/2222402791c1e699cd3632941694948ac846812a))
* add elapsed time to state loading state ([028c880](https://github.com/lmarqs/terraform-ui/commit/028c880dd2a8adf5ce56a2239f1c19160cbfc12a))
* add elapsed time to validate loading state ([b607c95](https://github.com/lmarqs/terraform-ui/commit/b607c9528b9dad881afcebb1b771ee6feeac0625))
* add elapsed time to workspace loading state ([6d17f7a](https://github.com/lmarqs/terraform-ui/commit/6d17f7a8c10177fd3380bc409e36f2e4164bbf6d))
* add error injection to MacroService for testing ([d934355](https://github.com/lmarqs/terraform-ui/commit/d9343557ee5022ef4a92e3de4f57d73f31418070))
* add force-unlock plugin and CLI command ([bb3774a](https://github.com/lmarqs/terraform-ui/commit/bb3774a493c43b4c7a52b8afd0d0395095a748a4))
* add Header.WithWorkspace() to preserve state across updates ([8541db1](https://github.com/lmarqs/terraform-ui/commit/8541db18828d4cc294462d3e358508dbb9cf236f))
* add lock/stale badges to header with event-driven awareness ([ce78fe1](https://github.com/lmarqs/terraform-ui/commit/ce78fe1d57798598d3edfb9a4a1a67cca89dcef5))
* add LockDetected, LockCleared, StateRefreshed events to SDK ([5c323c4](https://github.com/lmarqs/terraform-ui/commit/5c323c46b7b591517a43bd01427a5c9627cf5294))
* add NavBehavior type for plugin navigation routing ([7c3aead](https://github.com/lmarqs/terraform-ui/commit/7c3aeadbf31f4d25cd4068256415222799237646))
* add NavigateMsg for inter-plugin navigation requests ([911ee19](https://github.com/lmarqs/terraform-ui/commit/911ee1929a1ff30fe434a8d47fe1a7c12988762e))
* add shared Timer component for elapsed time tracking ([78b7a31](https://github.com/lmarqs/terraform-ui/commit/78b7a311783203fa052b12badd08fd563355a736))
* add standalone import plugin ([b9067b3](https://github.com/lmarqs/terraform-ui/commit/b9067b341e6f0a0f35f518e85c272c54ad12cdd9))
* add standalone taint and untaint plugins ([13d6c85](https://github.com/lmarqs/terraform-ui/commit/13d6c852bb9eb88c5b5d52bbee202f0ae9f88880))
* add StateListOption to Service interface for cache bypass ([a3527bf](https://github.com/lmarqs/terraform-ui/commit/a3527bffa29bed9db7dd35c83cd1058bae446221))
* add t/T/A contextual keys to plan plugin ([45727e6](https://github.com/lmarqs/terraform-ui/commit/45727e63ae89b57af67c63a50b7fe21f4871f8e7))
* add tfui workspace CLI subcommands ([3d64452](https://github.com/lmarqs/terraform-ui/commit/3d64452691b1052326507748de193672a131a8c6))
* add Version() to SDK service interface ([ad9cda1](https://github.com/lmarqs/terraform-ui/commit/ad9cda14235fee69f9d0c48553395d484b8b56ce))
* add WorkspaceCreatedEvent for non-popping workspace changes ([575bd90](https://github.com/lmarqs/terraform-ui/commit/575bd9068057531e02a01ce81ea48bb9f6dc8d51))
* add WorkspaceNewOptions and WorkspaceDeleteOptions to service interface ([a061080](https://github.com/lmarqs/terraform-ui/commit/a061080cf077b4cebdd9919683343c9968b0f19a))
* apply replan for targeted resources + auto-approve ([e041b31](https://github.com/lmarqs/terraform-ui/commit/e041b311e459caa53dc09a9e87407d0f4a058642))
* **cache:** add Seed/Get/Set for outputs, diagnostics, workspaces ([dd55559](https://github.com/lmarqs/terraform-ui/commit/dd555590f6ca4711cd636e11b19d738c720eac22))
* **cli:** add --outputs, --validate-result, --workspaces flags ([4a60a07](https://github.com/lmarqs/terraform-ui/commit/4a60a07a737bd644c60a95217eeba8502d0b1b3d))
* **cli:** add tfui init subcommand ([a133f52](https://github.com/lmarqs/terraform-ui/commit/a133f529649fcad74e4c52b4e4c35a11b7fbaf53))
* **commands:** unify ux-review to cover both TUI and CLI surfaces ([84c16b3](https://github.com/lmarqs/terraform-ui/commit/84c16b36b3f66b87cb51c7bc808ffd39c3b8e2a0))
* **demo:** add 14 tape files for remaining plugins ([d540b4d](https://github.com/lmarqs/terraform-ui/commit/d540b4d09a21cbba6ab28ccb954ac8bcb8d5bbe8))
* **demo:** add demo pipeline with fixtures, tapes, and scripts ([6bd44aa](https://github.com/lmarqs/terraform-ui/commit/6bd44aa1d2bcdf765c00122233a16f983713779d))
* **demo:** add fixture files for outputs, validate, workspaces ([2483bbf](https://github.com/lmarqs/terraform-ui/commit/2483bbf436a6e2d4214c57d680f25a208d05297b))
* **demo:** batteries-included GIF generation with Python + Pillow ([cd9a1bf](https://github.com/lmarqs/terraform-ui/commit/cd9a1bf4b3142a4967504f1fb83e2d3cb85adb7e))
* **demo:** generate 14 new plugin demo GIFs ([0f37432](https://github.com/lmarqs/terraform-ui/commit/0f374324439cce999021acb95d305c9e6037485e))
* **demo:** pass new fixture flags in generate.sh ([fa5c1d0](https://github.com/lmarqs/terraform-ui/commit/fa5c1d038ae562e64801cdc5cb259347ae28d639))
* **docs:** add Ruby to mise tools and docs:* task namespace ([31e8df1](https://github.com/lmarqs/terraform-ui/commit/31e8df1f172036236fe03f321944b811b1e97870))
* enhance tfui version CLI with terraform info and -json flag ([88ec011](https://github.com/lmarqs/terraform-ui/commit/88ec011754681acb816990c11ffc67e6d9bb4634))
* **form:** allow space key to activate form fields ([b5dc2b7](https://github.com/lmarqs/terraform-ui/commit/b5dc2b72531cf520149ef8f620308b68151725f1))
* guard :q against active terraform operations ([473d9fc](https://github.com/lmarqs/terraform-ui/commit/473d9fcdb4bfca8fbc10146a72c4dfb89db1258f))
* handle NavigateMsg in app router ([b8062a2](https://github.com/lmarqs/terraform-ui/commit/b8062a2daaa3b518e467fafd9f0b83b98d9972a4))
* implement Busy interface on apply, plan, and state plugins ([f3f5992](https://github.com/lmarqs/terraform-ui/commit/f3f59929b724ae176f31e8a0cbbd1690121af9c4))
* init plugin uses member blocks, adds --force flag ([3a1c8d5](https://github.com/lmarqs/terraform-ui/commit/3a1c8d58821d4a74801accc55775934cfeca17c6))
* **macro:** add --record flag for session frame capture ([3329901](https://github.com/lmarqs/terraform-ui/commit/332990189d38a51a1a87173b4fcf2de897886414))
* **macro:** read outputs/diagnostics/workspaces from cache ([350524c](https://github.com/lmarqs/terraform-ui/commit/350524ca9c308415abeb2f9f7e4988f45c7a5add))
* navigate back to previous plugin after chdir/workspace selection ([0792446](https://github.com/lmarqs/terraform-ui/commit/0792446b0940c4b9b63254545c4dd904f39570e6))
* plan plugin UX overhaul — tree view, filter, inspect, wrap/pan ([3173c44](https://github.com/lmarqs/terraform-ui/commit/3173c44723fe4648817542cabacede50cce73a53))
* **plan:** add `e` (edit) keybinding to open source file ([f60ef4b](https://github.com/lmarqs/terraform-ui/commit/f60ef4b771b3c9c0f792d42b20a9b479ce88c90b))
* **plugins:** add actions bar to detail views, integrate workspace ([a21c79b](https://github.com/lmarqs/terraform-ui/commit/a21c79bdb6287ec0ab0cc1564e3fd1d8569d0aa9))
* **plugins:** add back hint to force-unlock plugin ([dbb7f45](https://github.com/lmarqs/terraform-ui/commit/dbb7f455fa09c3d8d788bc1f7bad3b4640edfcb6))
* **plugins:** add Positionable to blastradius, phantom, risk, output ([9362c12](https://github.com/lmarqs/terraform-ui/commit/9362c123cc8d548fc1c0c9a6d8903ebe8bcd0e77))
* **plugins:** implement Outputter on apply, validate, output, version, init ([2a183ab](https://github.com/lmarqs/terraform-ui/commit/2a183abe2077021df352fc477e5679d70c75cf0a))
* **plugins:** implement Outputter on plan and state plugins ([d4f94c8](https://github.com/lmarqs/terraform-ui/commit/d4f94c8f825fb24e2f370cd0cb0304b7ab60e9ca))
* **plugins:** integrate actions bar and scroll gutter in state/plan ([7be5ccb](https://github.com/lmarqs/terraform-ui/commit/7be5ccbf999d53285450771afede356373c3526a))
* **plugins:** show force-unlock action chip in lock error state ([101e124](https://github.com/lmarqs/terraform-ui/commit/101e124b472aa5b4adaeafb404a61fa3eb87c69d))
* re-resolve config on workspace and chdir changes ([b2c8e2f](https://github.com/lmarqs/terraform-ui/commit/b2c8e2fd5bbb0852d2b5426909ba674e839f818b))
* rename repl plugin to console, fix key capture ([5cba792](https://github.com/lmarqs/terraform-ui/commit/5cba792496c62bc2dbbe5c5dcbcf83ce4560d7fb))
* **sdk:** add ActionsBar, ScrollGutter primitives and Positionable interface ([114c022](https://github.com/lmarqs/terraform-ui/commit/114c022f25a9b84f73bd70091e454242fbf96b9f))
* **sdk:** add InitOptions to Service.Init interface ([0026422](https://github.com/lmarqs/terraform-ui/commit/0026422cf7823a0572062f1c10fcda33fb76dcf2))
* **sdk:** add KeyCapturer interface, rename InputModeREPL to InputModeConsole ([1dd8a46](https://github.com/lmarqs/terraform-ui/commit/1dd8a465585cb6b45041aa0e01b5fd0307a397d7))
* **sdk:** add Outputter, ExitCoder, and ActivateWithArgs interfaces ([4365915](https://github.com/lmarqs/terraform-ui/commit/4365915e5c8000ecc18bc0aef91816c5a9b147b9))
* **sdktest:** add shared MockService for plugin tests ([3a72a32](https://github.com/lmarqs/terraform-ui/commit/3a72a32cffb1002a8dd0bb2e2ae8cea0efc75f3c))
* show tainted indicator on resources in state view ([b1df262](https://github.com/lmarqs/terraform-ui/commit/b1df26218b342c743255b259f440c986b3b3f438))
* **skills:** add cli-design skill for parity with tui-design ([7258bfd](https://github.com/lmarqs/terraform-ui/commit/7258bfda28b8fbd7b123d95073e19c46a251d61b))
* **tui:** add init plugin with form-driven UI ([00924b2](https://github.com/lmarqs/terraform-ui/commit/00924b2f759a8c5053e2a349589380a7956df2e5))
* **ui:** add standalone mode to App model ([1f078b9](https://github.com/lmarqs/terraform-ui/commit/1f078b951ca75bf40beb941041a8838c339fb456))
* **ui:** wire position counter in title bar and strip ↑↓ from home hints ([10e019d](https://github.com/lmarqs/terraform-ui/commit/10e019dcf009e5f1f49241bbc4e73185c72d0e31))
* wire taint/untaint/import/auto-approve navigation in app ([241deca](https://github.com/lmarqs/terraform-ui/commit/241deca479e3cd217b462dd19dfdacba400437c7))


### Reverts

* undo incorrect workspace→workspaces CLI rename ([4f5bc3d](https://github.com/lmarqs/terraform-ui/commit/4f5bc3d171b62cc1b6f904998e862af7a99ac6dd))

# [1.4.0](https://github.com/lmarqs/terraform-ui/compare/v1.3.1...v1.4.0) (2026-05-14)


### Bug Fixes

* enforce macro safety contract and remove --plan/--state requirement ([e543666](https://github.com/lmarqs/terraform-ui/commit/e543666c492aac99f871a73a498de6b504a37bd2))
* update add-plugin command and ux-checker agent for pkg/sdk ([539df9f](https://github.com/lmarqs/terraform-ui/commit/539df9f8dfd10c4df59dacfa5cee55fe0c412c0e))


### Features

* add ServiceCache for typed, source-aware terraform data caching ([6e1e59f](https://github.com/lmarqs/terraform-ui/commit/6e1e59f82e779adc1938c02ef47e53dafe2a56e8))
* **cli:** wire CompositeService into TUI and macro modes ([759ce89](https://github.com/lmarqs/terraform-ui/commit/759ce89a304fa97324f46192cc0afd2b16898e28))
* **terraform:** add statePath support to TerraformService ([517db0f](https://github.com/lmarqs/terraform-ui/commit/517db0f197905f7ed74a6789d35e672275cb1072))
* **terraform:** implement CompositeService for hybrid read/write mode ([5b68f7d](https://github.com/lmarqs/terraform-ui/commit/5b68f7d2a6abba925c0ef54c5c5a25881c838dfe))

## [1.3.1](https://github.com/lmarqs/terraform-ui/compare/v1.3.0...v1.3.1) (2026-05-13)


### Bug Fixes

* **ci:** intentionally break publishCmd to verify CI failure reporting ([c78caf3](https://github.com/lmarqs/terraform-ui/commit/c78caf32f15fdb8ef2462305cda440a5055bac67))
* **ci:** restore goreleaser publishCmd after CI failure verification ([3023c1a](https://github.com/lmarqs/terraform-ui/commit/3023c1af621d4b6b73f2eec483930c7a02f06802))

## [1.3.1](https://github.com/lmarqs/terraform-ui/compare/v1.3.0...v1.3.1) (2026-05-13)


### Bug Fixes

* **ci:** intentionally break publishCmd to verify CI failure reporting ([c78caf3](https://github.com/lmarqs/terraform-ui/commit/c78caf32f15fdb8ef2462305cda440a5055bac67))

# [1.3.0](https://github.com/lmarqs/terraform-ui/compare/v1.2.0...v1.3.0) (2026-05-13)


### Bug Fixes

* **ci:** disable corrupted Go cache and pre-download modules in release ([d9f7196](https://github.com/lmarqs/terraform-ui/commit/d9f7196a08bf1d1b8f7866ede66e2f9c8bf93a09))
* **ci:** remove orphan release tags to unblock publishing ([75390f4](https://github.com/lmarqs/terraform-ui/commit/75390f4651e1c72080948bd807f85ec13ce0e333))
* **ci:** update workflow to use renamed integration task ([f1ce78f](https://github.com/lmarqs/terraform-ui/commit/f1ce78f42901a40b3f0e0a8442346931fbe99731))
* **ci:** use mise-managed Go in release instead of actions/setup-go ([e7f98f0](https://github.com/lmarqs/terraform-ui/commit/e7f98f03996413a7e078e1c23ed1f55e4b507c1e))
* init plugin generates HCL to tfui.hcl instead of YAML ([d055e77](https://github.com/lmarqs/terraform-ui/commit/d055e771c39ad9b2b6862ba52df3d5ba4d4d41aa))
* process pending commands in macro WaitUntil loop ([d4f3f03](https://github.com/lmarqs/terraform-ui/commit/d4f3f03e40bbae422c8e96d3b8304d6c58818e5b))
* re-enable GPG signing in release task ([ac2d8ed](https://github.com/lmarqs/terraform-ui/commit/ac2d8edb9627b65ebbf05188e9db31d0ddd27b59))
* remove @semantic-release/github plugin (goreleaser owns the release) ([e9c1bf6](https://github.com/lmarqs/terraform-ui/commit/e9c1bf63d9680cd6ec33b9e49e05d03d8d9975f1))
* remove command filtering from RecordingService ([045003a](https://github.com/lmarqs/terraform-ui/commit/045003a94e032a5b03f60f9332809fca3506611f))
* replace StdinProvider consumed bool with sync.Once ([cd784f1](https://github.com/lmarqs/terraform-ui/commit/cd784f178d1246ccaa6a39beb4a93e02e09a53ab))
* show targeted resource count in apply confirmation when pins exist ([cde8fef](https://github.com/lmarqs/terraform-ui/commit/cde8feffdbc53b5d3822b20f4863b776c08534aa))
* **test:** correct apply_targeted.tape wait text for pinned resources ([e7a4396](https://github.com/lmarqs/terraform-ui/commit/e7a4396cf20b5144d2098038ca4662530cf58e73))
* **test:** correct targeted apply wait text in integration test ([83cc809](https://github.com/lmarqs/terraform-ui/commit/83cc80968693c4d601a39b3f485bf009dedcda45))
* use go-isatty for portable TTY detection ([5396a9b](https://github.com/lmarqs/terraform-ui/commit/5396a9b4ef13bb2821d87ea4075d25ec581bac7b))


### Features

* add argument normalizer and wire HCL config in CLI ([ef7795e](https://github.com/lmarqs/terraform-ui/commit/ef7795efc2b4e8579b380d29509fb24f5840cdc4))
* add exploratory-tester agent for macro-driven smoke testing ([5d29746](https://github.com/lmarqs/terraform-ui/commit/5d29746eb48a263d966c111ec92010d528479e81))
* add tofu and terragrunt to mise, per-binary integration tasks ([cb47504](https://github.com/lmarqs/terraform-ui/commit/cb47504300e3214ae0ec5b6ea042140a62a01c7d))
* add typed event bus, replace session-key polling with reactive handlers ([306091a](https://github.com/lmarqs/terraform-ui/commit/306091abda0888ce3e5bf926c9b5b79974e7a9a2))
* change Service interface to PlanOptions/ApplyOptions ([161f061](https://github.com/lmarqs/terraform-ui/commit/161f061c1acc3c898aac511cdd64c043afe2dd16))
* implement HCL config parsing (LoadRoot, LoadChild, Resolve) ([9c42fa5](https://github.com/lmarqs/terraform-ui/commit/9c42fa5803d60da3818644c6cadb05922f29eb71))
* live workspace re-resolve and remove all YAML vestiges ([bcb207c](https://github.com/lmarqs/terraform-ui/commit/bcb207c2e094a02f8f3e8318cfa6161ca8ad50c9))
* macro mode outputs terraform commands to stdout ([a1e6375](https://github.com/lmarqs/terraform-ui/commit/a1e6375602ff8da3c124c69837a6596491e8bfb8))
* record all operations consistently (no read/write distinction) ([f4073b4](https://github.com/lmarqs/terraform-ui/commit/f4073b42eb484d51d5c942766edfc3623095fa44))
* remove @semantic-release/github dependency ([b6696ea](https://github.com/lmarqs/terraform-ui/commit/b6696ea9599651f3eb98049ad21154ac0d99b9c9))
* replace scope plugin with chdir plugin ([fb53be2](https://github.com/lmarqs/terraform-ui/commit/fb53be2be998a2baf456c29de2d37e3be7722eaa))
* wire -- passthrough to ExtraArgs in PlanOptions/ApplyOptions ([2450b28](https://github.com/lmarqs/terraform-ui/commit/2450b2833dcf8e20b13ca99be11589faef65484e))

# [1.3.0](https://github.com/lmarqs/terraform-ui/compare/v1.2.0...v1.3.0) (2026-05-13)


### Bug Fixes

* **ci:** disable corrupted Go cache and pre-download modules in release ([d9f7196](https://github.com/lmarqs/terraform-ui/commit/d9f7196a08bf1d1b8f7866ede66e2f9c8bf93a09))
* **ci:** remove orphan release tags to unblock publishing ([75390f4](https://github.com/lmarqs/terraform-ui/commit/75390f4651e1c72080948bd807f85ec13ce0e333))
* **ci:** update workflow to use renamed integration task ([f1ce78f](https://github.com/lmarqs/terraform-ui/commit/f1ce78f42901a40b3f0e0a8442346931fbe99731))
* init plugin generates HCL to tfui.hcl instead of YAML ([d055e77](https://github.com/lmarqs/terraform-ui/commit/d055e771c39ad9b2b6862ba52df3d5ba4d4d41aa))
* process pending commands in macro WaitUntil loop ([d4f3f03](https://github.com/lmarqs/terraform-ui/commit/d4f3f03e40bbae422c8e96d3b8304d6c58818e5b))
* re-enable GPG signing in release task ([ac2d8ed](https://github.com/lmarqs/terraform-ui/commit/ac2d8edb9627b65ebbf05188e9db31d0ddd27b59))
* remove @semantic-release/github plugin (goreleaser owns the release) ([e9c1bf6](https://github.com/lmarqs/terraform-ui/commit/e9c1bf63d9680cd6ec33b9e49e05d03d8d9975f1))
* remove command filtering from RecordingService ([045003a](https://github.com/lmarqs/terraform-ui/commit/045003a94e032a5b03f60f9332809fca3506611f))
* replace StdinProvider consumed bool with sync.Once ([cd784f1](https://github.com/lmarqs/terraform-ui/commit/cd784f178d1246ccaa6a39beb4a93e02e09a53ab))
* show targeted resource count in apply confirmation when pins exist ([cde8fef](https://github.com/lmarqs/terraform-ui/commit/cde8feffdbc53b5d3822b20f4863b776c08534aa))
* **test:** correct apply_targeted.tape wait text for pinned resources ([e7a4396](https://github.com/lmarqs/terraform-ui/commit/e7a4396cf20b5144d2098038ca4662530cf58e73))
* **test:** correct targeted apply wait text in integration test ([83cc809](https://github.com/lmarqs/terraform-ui/commit/83cc80968693c4d601a39b3f485bf009dedcda45))
* use go-isatty for portable TTY detection ([5396a9b](https://github.com/lmarqs/terraform-ui/commit/5396a9b4ef13bb2821d87ea4075d25ec581bac7b))


### Features

* add argument normalizer and wire HCL config in CLI ([ef7795e](https://github.com/lmarqs/terraform-ui/commit/ef7795efc2b4e8579b380d29509fb24f5840cdc4))
* add exploratory-tester agent for macro-driven smoke testing ([5d29746](https://github.com/lmarqs/terraform-ui/commit/5d29746eb48a263d966c111ec92010d528479e81))
* add tofu and terragrunt to mise, per-binary integration tasks ([cb47504](https://github.com/lmarqs/terraform-ui/commit/cb47504300e3214ae0ec5b6ea042140a62a01c7d))
* add typed event bus, replace session-key polling with reactive handlers ([306091a](https://github.com/lmarqs/terraform-ui/commit/306091abda0888ce3e5bf926c9b5b79974e7a9a2))
* change Service interface to PlanOptions/ApplyOptions ([161f061](https://github.com/lmarqs/terraform-ui/commit/161f061c1acc3c898aac511cdd64c043afe2dd16))
* implement HCL config parsing (LoadRoot, LoadChild, Resolve) ([9c42fa5](https://github.com/lmarqs/terraform-ui/commit/9c42fa5803d60da3818644c6cadb05922f29eb71))
* live workspace re-resolve and remove all YAML vestiges ([bcb207c](https://github.com/lmarqs/terraform-ui/commit/bcb207c2e094a02f8f3e8318cfa6161ca8ad50c9))
* macro mode outputs terraform commands to stdout ([a1e6375](https://github.com/lmarqs/terraform-ui/commit/a1e6375602ff8da3c124c69837a6596491e8bfb8))
* record all operations consistently (no read/write distinction) ([f4073b4](https://github.com/lmarqs/terraform-ui/commit/f4073b42eb484d51d5c942766edfc3623095fa44))
* remove @semantic-release/github dependency ([b6696ea](https://github.com/lmarqs/terraform-ui/commit/b6696ea9599651f3eb98049ad21154ac0d99b9c9))
* replace scope plugin with chdir plugin ([fb53be2](https://github.com/lmarqs/terraform-ui/commit/fb53be2be998a2baf456c29de2d37e3be7722eaa))
* wire -- passthrough to ExtraArgs in PlanOptions/ApplyOptions ([2450b28](https://github.com/lmarqs/terraform-ui/commit/2450b2833dcf8e20b13ca99be11589faef65484e))

# [1.3.0](https://github.com/lmarqs/terraform-ui/compare/v1.2.0...v1.3.0) (2026-05-13)


### Bug Fixes

* **ci:** remove orphan release tags to unblock publishing ([75390f4](https://github.com/lmarqs/terraform-ui/commit/75390f4651e1c72080948bd807f85ec13ce0e333))
* **ci:** update workflow to use renamed integration task ([f1ce78f](https://github.com/lmarqs/terraform-ui/commit/f1ce78f42901a40b3f0e0a8442346931fbe99731))
* init plugin generates HCL to tfui.hcl instead of YAML ([d055e77](https://github.com/lmarqs/terraform-ui/commit/d055e771c39ad9b2b6862ba52df3d5ba4d4d41aa))
* process pending commands in macro WaitUntil loop ([d4f3f03](https://github.com/lmarqs/terraform-ui/commit/d4f3f03e40bbae422c8e96d3b8304d6c58818e5b))
* re-enable GPG signing in release task ([ac2d8ed](https://github.com/lmarqs/terraform-ui/commit/ac2d8edb9627b65ebbf05188e9db31d0ddd27b59))
* remove @semantic-release/github plugin (goreleaser owns the release) ([e9c1bf6](https://github.com/lmarqs/terraform-ui/commit/e9c1bf63d9680cd6ec33b9e49e05d03d8d9975f1))
* remove command filtering from RecordingService ([045003a](https://github.com/lmarqs/terraform-ui/commit/045003a94e032a5b03f60f9332809fca3506611f))
* replace StdinProvider consumed bool with sync.Once ([cd784f1](https://github.com/lmarqs/terraform-ui/commit/cd784f178d1246ccaa6a39beb4a93e02e09a53ab))
* show targeted resource count in apply confirmation when pins exist ([cde8fef](https://github.com/lmarqs/terraform-ui/commit/cde8feffdbc53b5d3822b20f4863b776c08534aa))
* **test:** correct apply_targeted.tape wait text for pinned resources ([e7a4396](https://github.com/lmarqs/terraform-ui/commit/e7a4396cf20b5144d2098038ca4662530cf58e73))
* **test:** correct targeted apply wait text in integration test ([83cc809](https://github.com/lmarqs/terraform-ui/commit/83cc80968693c4d601a39b3f485bf009dedcda45))
* use go-isatty for portable TTY detection ([5396a9b](https://github.com/lmarqs/terraform-ui/commit/5396a9b4ef13bb2821d87ea4075d25ec581bac7b))


### Features

* add argument normalizer and wire HCL config in CLI ([ef7795e](https://github.com/lmarqs/terraform-ui/commit/ef7795efc2b4e8579b380d29509fb24f5840cdc4))
* add exploratory-tester agent for macro-driven smoke testing ([5d29746](https://github.com/lmarqs/terraform-ui/commit/5d29746eb48a263d966c111ec92010d528479e81))
* add tofu and terragrunt to mise, per-binary integration tasks ([cb47504](https://github.com/lmarqs/terraform-ui/commit/cb47504300e3214ae0ec5b6ea042140a62a01c7d))
* add typed event bus, replace session-key polling with reactive handlers ([306091a](https://github.com/lmarqs/terraform-ui/commit/306091abda0888ce3e5bf926c9b5b79974e7a9a2))
* change Service interface to PlanOptions/ApplyOptions ([161f061](https://github.com/lmarqs/terraform-ui/commit/161f061c1acc3c898aac511cdd64c043afe2dd16))
* implement HCL config parsing (LoadRoot, LoadChild, Resolve) ([9c42fa5](https://github.com/lmarqs/terraform-ui/commit/9c42fa5803d60da3818644c6cadb05922f29eb71))
* live workspace re-resolve and remove all YAML vestiges ([bcb207c](https://github.com/lmarqs/terraform-ui/commit/bcb207c2e094a02f8f3e8318cfa6161ca8ad50c9))
* macro mode outputs terraform commands to stdout ([a1e6375](https://github.com/lmarqs/terraform-ui/commit/a1e6375602ff8da3c124c69837a6596491e8bfb8))
* record all operations consistently (no read/write distinction) ([f4073b4](https://github.com/lmarqs/terraform-ui/commit/f4073b42eb484d51d5c942766edfc3623095fa44))
* remove @semantic-release/github dependency ([b6696ea](https://github.com/lmarqs/terraform-ui/commit/b6696ea9599651f3eb98049ad21154ac0d99b9c9))
* replace scope plugin with chdir plugin ([fb53be2](https://github.com/lmarqs/terraform-ui/commit/fb53be2be998a2baf456c29de2d37e3be7722eaa))
* wire -- passthrough to ExtraArgs in PlanOptions/ApplyOptions ([2450b28](https://github.com/lmarqs/terraform-ui/commit/2450b2833dcf8e20b13ca99be11589faef65484e))

# [1.6.0](https://github.com/lmarqs/terraform-ui/compare/v1.5.0...v1.6.0) (2026-05-13)


### Bug Fixes

* **ci:** update workflow to use renamed integration task ([f1ce78f](https://github.com/lmarqs/terraform-ui/commit/f1ce78f42901a40b3f0e0a8442346931fbe99731))
* init plugin generates HCL to tfui.hcl instead of YAML ([d055e77](https://github.com/lmarqs/terraform-ui/commit/d055e771c39ad9b2b6862ba52df3d5ba4d4d41aa))
* process pending commands in macro WaitUntil loop ([d4f3f03](https://github.com/lmarqs/terraform-ui/commit/d4f3f03e40bbae422c8e96d3b8304d6c58818e5b))
* remove command filtering from RecordingService ([045003a](https://github.com/lmarqs/terraform-ui/commit/045003a94e032a5b03f60f9332809fca3506611f))
* replace StdinProvider consumed bool with sync.Once ([cd784f1](https://github.com/lmarqs/terraform-ui/commit/cd784f178d1246ccaa6a39beb4a93e02e09a53ab))
* show targeted resource count in apply confirmation when pins exist ([cde8fef](https://github.com/lmarqs/terraform-ui/commit/cde8feffdbc53b5d3822b20f4863b776c08534aa))
* **test:** correct apply_targeted.tape wait text for pinned resources ([e7a4396](https://github.com/lmarqs/terraform-ui/commit/e7a4396cf20b5144d2098038ca4662530cf58e73))
* **test:** correct targeted apply wait text in integration test ([83cc809](https://github.com/lmarqs/terraform-ui/commit/83cc80968693c4d601a39b3f485bf009dedcda45))
* use go-isatty for portable TTY detection ([5396a9b](https://github.com/lmarqs/terraform-ui/commit/5396a9b4ef13bb2821d87ea4075d25ec581bac7b))


### Features

* add argument normalizer and wire HCL config in CLI ([ef7795e](https://github.com/lmarqs/terraform-ui/commit/ef7795efc2b4e8579b380d29509fb24f5840cdc4))
* add exploratory-tester agent for macro-driven smoke testing ([5d29746](https://github.com/lmarqs/terraform-ui/commit/5d29746eb48a263d966c111ec92010d528479e81))
* add tofu and terragrunt to mise, per-binary integration tasks ([cb47504](https://github.com/lmarqs/terraform-ui/commit/cb47504300e3214ae0ec5b6ea042140a62a01c7d))
* add typed event bus, replace session-key polling with reactive handlers ([306091a](https://github.com/lmarqs/terraform-ui/commit/306091abda0888ce3e5bf926c9b5b79974e7a9a2))
* change Service interface to PlanOptions/ApplyOptions ([161f061](https://github.com/lmarqs/terraform-ui/commit/161f061c1acc3c898aac511cdd64c043afe2dd16))
* implement HCL config parsing (LoadRoot, LoadChild, Resolve) ([9c42fa5](https://github.com/lmarqs/terraform-ui/commit/9c42fa5803d60da3818644c6cadb05922f29eb71))
* live workspace re-resolve and remove all YAML vestiges ([bcb207c](https://github.com/lmarqs/terraform-ui/commit/bcb207c2e094a02f8f3e8318cfa6161ca8ad50c9))
* replace scope plugin with chdir plugin ([fb53be2](https://github.com/lmarqs/terraform-ui/commit/fb53be2be998a2baf456c29de2d37e3be7722eaa))
* wire -- passthrough to ExtraArgs in PlanOptions/ApplyOptions ([2450b28](https://github.com/lmarqs/terraform-ui/commit/2450b2833dcf8e20b13ca99be11589faef65484e))

# [1.5.0](https://github.com/lmarqs/terraform-ui/compare/v1.4.0...v1.5.0) (2026-05-12)


### Features

* record all operations consistently (no read/write distinction) ([f4073b4](https://github.com/lmarqs/terraform-ui/commit/f4073b42eb484d51d5c942766edfc3623095fa44))

# [1.4.0](https://github.com/lmarqs/terraform-ui/compare/v1.3.0...v1.4.0) (2026-05-12)


### Features

* macro mode outputs terraform commands to stdout ([a1e6375](https://github.com/lmarqs/terraform-ui/commit/a1e6375602ff8da3c124c69837a6596491e8bfb8))

# [1.3.0](https://github.com/lmarqs/terraform-ui/compare/v1.2.0...v1.3.0) (2026-05-12)


### Bug Fixes

* re-enable GPG signing in release task ([ac2d8ed](https://github.com/lmarqs/terraform-ui/commit/ac2d8edb9627b65ebbf05188e9db31d0ddd27b59))
* remove @semantic-release/github plugin (goreleaser owns the release) ([e9c1bf6](https://github.com/lmarqs/terraform-ui/commit/e9c1bf63d9680cd6ec33b9e49e05d03d8d9975f1))


### Features

* remove @semantic-release/github dependency ([b6696ea](https://github.com/lmarqs/terraform-ui/commit/b6696ea9599651f3eb98049ad21154ac0d99b9c9))

# [1.2.0](https://github.com/lmarqs/terraform-ui/compare/v1.1.0...v1.2.0) (2026-05-12)


### Bug Fixes

* disable gpg signing in release task for CI compatibility ([9fad880](https://github.com/lmarqs/terraform-ui/commit/9fad88032a38652d4885641800c0a67a949c1c16))
* skip goreleaser validation in publishCmd ([aee5758](https://github.com/lmarqs/terraform-ui/commit/aee57583b8afac0496dffbf90735717497a7dfe8))


### Features

* ci/cd pipeline with cross-platform releases ([09822d7](https://github.com/lmarqs/terraform-ui/commit/09822d7dae49c1e75b875f8495bee827c2248acb))

## [1.1.1](https://github.com/lmarqs/terraform-ui/compare/v1.1.0...v1.1.1) (2026-05-12)


### Bug Fixes

* disable gpg signing in release task for CI compatibility ([9fad880](https://github.com/lmarqs/terraform-ui/commit/9fad88032a38652d4885641800c0a67a949c1c16))

# [1.1.0](https://github.com/lmarqs/terraform-ui/compare/v1.0.0...v1.1.0) (2026-05-12)


### Bug Fixes

* correct coverage parsing and set realistic threshold (70%) ([caab9c7](https://github.com/lmarqs/terraform-ui/commit/caab9c77e3bc2efd0f2a3890e8c04bdc184c9c9e))


### Features

* ci/cd pipeline with cross-platform releases ([aa75998](https://github.com/lmarqs/terraform-ui/commit/aa759984a0ce751cbcd90df00fb8486b2267dbc4))

# [1.1.0](https://github.com/lmarqs/terraform-ui/compare/v1.0.0...v1.1.0) (2026-05-12)


### Bug Fixes

* correct coverage parsing and set realistic threshold (70%) ([caab9c7](https://github.com/lmarqs/terraform-ui/commit/caab9c77e3bc2efd0f2a3890e8c04bdc184c9c9e))


### Features

* ci/cd pipeline with cross-platform releases ([aa75998](https://github.com/lmarqs/terraform-ui/commit/aa759984a0ce751cbcd90df00fb8486b2267dbc4))

# [1.0.0](https://github.com/lmarqs/terraform-ui/compare/v0.39.0...v1.0.0) (2026-05-12)


* feat!: remove legacy bash codebase and adopt plugin architecture ([13db5bd](https://github.com/lmarqs/terraform-ui/commit/13db5bd692695940c1e5fb1e87528740cd4ebe42))


### Bug Fixes

* --project flag resolves tfui.yaml path to parent directory ([a68e878](https://github.com/lmarqs/terraform-ui/commit/a68e8786f40b221832f690ab131c9e006f516000))
* add debug logging for editor lookup failures ([17bd6c2](https://github.com/lmarqs/terraform-ui/commit/17bd6c2ba2a88eca41a8bce4ab148964ba502be5))
* add debug logging to InspectSelected for diagnosing enter-key issue ([1be5164](https://github.com/lmarqs/terraform-ui/commit/1be5164322dce919e70b0386968a6dfd2c1e62f2))
* align blastradius plugin with Plugin interface ([7c8a9b8](https://github.com/lmarqs/terraform-ui/commit/7c8a9b8702bf5f73cbde16a8fa5c135124dfb707))
* align risk and phantom plugins with Plugin interface ([a8be022](https://github.com/lmarqs/terraform-ui/commit/a8be022f72cb7e24f93681da7ba78e4a980d4378))
* allow edit on branch nodes (opens module declaration) ([b991995](https://github.com/lmarqs/terraform-ui/commit/b991995e0d2e1e4bf46f3a7343a0892cae75426f))
* allow navigation and enter to work inside filter mode ([a05d933](https://github.com/lmarqs/terraform-ui/commit/a05d933132241c9bf002187e81a5d63666b9cb38))
* apply linter fixes and update tests for session context ([24f8925](https://github.com/lmarqs/terraform-ui/commit/24f892553610b95fdf6af5f6446184278921f7f1))
* auto-discover terraform dirs recursively, not just one level deep ([5479898](https://github.com/lmarqs/terraform-ui/commit/54798983caf9422dda6256030cfe7a4161c96d37))
* bounded subsequence fuzzy search (VS Code-style) ([8b5e907](https://github.com/lmarqs/terraform-ui/commit/8b5e907df94312807fda92cb1f34bfb58e648ff8))
* cache terraform state between StateList and Show calls ([f8e6ad4](https://github.com/lmarqs/terraform-ui/commit/f8e6ad41cac56a2e1c909bf8ce89fc87da01b0ea))
* calibrate tree filter threshold with tests ([bbdb44f](https://github.com/lmarqs/terraform-ui/commit/bbdb44f0fcb790e784024706e2ee85f618cd7e97))
* cap detail pan at longest line, restore subsequence fuzzy on stripped text ([81658eb](https://github.com/lmarqs/terraform-ui/commit/81658eb14bfcbd55d07af63516aa53e428e08e0e))
* consistent keybinding ergonomics across all plugins ([acf36c2](https://github.com/lmarqs/terraform-ui/commit/acf36c2ac8e5b6793388c9f4b416f58a946616a2))
* context plugin receives config for project discovery ([f6fb577](https://github.com/lmarqs/terraform-ui/commit/f6fb5770f9c2a9202460491d3379242adb4d4559))
* correct import in app_test.go after sdk extraction ([71d8dc2](https://github.com/lmarqs/terraform-ui/commit/71d8dc2db2e1676c5712acebeeefec5d6174000b))
* correct integration tests (--dir → --project, risk expectations) ([eeb40a1](https://github.com/lmarqs/terraform-ui/commit/eeb40a14fd1ea4e895abdffd6c7708b2a6ab9161))
* ctrl+w for wrap toggle (works in all modes), true fuzzy matching ([7077503](https://github.com/lmarqs/terraform-ui/commit/7077503b38f711dc9cecb262160f5a2f8bb53af5))
* ctrl+w toggles wrap in list view, w key no longer triggers it ([983036c](https://github.com/lmarqs/terraform-ui/commit/983036c46ab99bb1cd494c7947e192bba1f22262))
* detail view now uses full viewport height ([b9e20da](https://github.com/lmarqs/terraform-ui/commit/b9e20daf013c40e182bb7683062114d6a97379ad))
* detect missing TTY before starting TUI ([068a470](https://github.com/lmarqs/terraform-ui/commit/068a4700bca2dd503a8670e08038ec8f22610e9a))
* differentiate risk levels for medium-risk types and unknowns ([46ee200](https://github.com/lmarqs/terraform-ui/commit/46ee20096001126151027fcb516405d35c42e016))
* direct 'e' key opens all pinned resources when multiple pinned ([6a7114b](https://github.com/lmarqs/terraform-ui/commit/6a7114b041f5beca8064c282106f4fb97d24baba))
* don't auto-run plan on startup, use Activatable interface ([ad6c529](https://github.com/lmarqs/terraform-ui/commit/ad6c529ee7ca69eb0a1be91e3601574d398776e1))
* enable horizontal pan in filter mode ([c8fee04](https://github.com/lmarqs/terraform-ui/commit/c8fee041584101f7eeef236636c07feeec4eb305))
* exclude internal/terraform from coverage (I/O-bound, 90% threshold) ([8dab3b7](https://github.com/lmarqs/terraform-ui/commit/8dab3b73c5a556964f247424a7a9e1c655945731))
* filter matches leaf names (not full paths), enter toggles in filter ([beb3c86](https://github.com/lmarqs/terraform-ui/commit/beb3c8614d3fabf0c445ca1b65e44cfa319bfc1d))
* flat list trailing newline consuming viewport row ([3448816](https://github.com/lmarqs/terraform-ui/commit/34488164698fee0d83db3c83001b60444c46d73d))
* flat mode selection mismatch in state plugin ([e29af89](https://github.com/lmarqs/terraform-ui/commit/e29af89920e1da8301d583452e941f70f3b9aee1))
* handle backspace across terminals (ctrl+h, delete) ([754da39](https://github.com/lmarqs/terraform-ui/commit/754da390bfe6a3f162012d747267f98a8d7c8ff2))
* handle bracket-quoted modules and indexed resources in source lookup ([a1c98b7](https://github.com/lmarqs/terraform-ui/commit/a1c98b74ab648a476d681904dce99fc0bb039bb4))
* handle EDITOR with args (e.g., "code --wait") ([8739a31](https://github.com/lmarqs/terraform-ui/commit/8739a31b2a527bcab40b17ad5faa5091312c3319))
* ignore / key inside filter mode to prevent literal slash in filter ([73b8a52](https://github.com/lmarqs/terraform-ui/commit/73b8a5214c8e393ddab49ffe7cbc4ca89b76c6ac))
* implement actual terraform workspace switching, creation, and deletion ([14cbfc7](https://github.com/lmarqs/terraform-ui/commit/14cbfc7b9371208c6f13ac49644cdd265f91fb8e))
* improve tree filter and keybindings ([2a7d569](https://github.com/lmarqs/terraform-ui/commit/2a7d569aa0a24a4c7f8a7d15ed366053a11739aa))
* increase tree filter score threshold ([efc4d5b](https://github.com/lmarqs/terraform-ui/commit/efc4d5bb42b0c507ecdce9e108f4b37329a22a8e))
* invert ^t hint label and add taint/untaint to hint bar ([c166114](https://github.com/lmarqs/terraform-ui/commit/c16611432ad3883170e728de27ce6e8d6514a3e0))
* lint fixes in plugins (formatting, unused vars) ([8617d61](https://github.com/lmarqs/terraform-ui/commit/8617d6154aa8f0ac2d8b1c6620c1693f2ec45ac1))
* list pan, wrap truncation, and fuzzy search precision in state plugin ([7204b91](https://github.com/lmarqs/terraform-ui/commit/7204b9169503f893020e60b19e8444814f176189))
* lock ID regex matched RequestID instead of actual lock ID ([35838e5](https://github.com/lmarqs/terraform-ui/commit/35838e5a92e3f58d59b8f7f5d67aa6d8dbd7744a))
* lowercase input text for fzf (case-insensitive matching) ([75fef7f](https://github.com/lmarqs/terraform-ui/commit/75fef7fee808bb07e93cd234c39477af81539e93))
* make filter case insensitive ([6fb9a7e](https://github.com/lmarqs/terraform-ui/commit/6fb9a7eacf1ea6fac82f4ef4c1dd34a155eea009))
* make FuzzyFilter case-insensitive for both text and pattern ([1bbdd9b](https://github.com/lmarqs/terraform-ui/commit/1bbdd9bfed341389b6214e0fa50003ffee0f5667))
* make input handler mode-aware for text vs confirm prompts ([68402b0](https://github.com/lmarqs/terraform-ui/commit/68402b02a94b66ca850a33a53dd821ae08905f2a))
* move help to end of status bar ([7504b16](https://github.com/lmarqs/terraform-ui/commit/7504b167f1828081e1cd2fc56c48f1d5b4239016))
* move pan next to navigate in status bar ([39ac0a8](https://github.com/lmarqs/terraform-ui/commit/39ac0a851af465e8226394959262b9200f7ed488))
* move scope filter bar to top for consistency with state plugin ([23bc239](https://github.com/lmarqs/terraform-ui/commit/23bc239dce7d41c4929e42a9c379aba6682cc320))
* only arrow keys navigate in filter mode, j/k go to filter input ([9dc30cc](https://github.com/lmarqs/terraform-ui/commit/9dc30cc3398ce53fefc70ec31d11532e250ba4b7))
* open context picker on first render, not Init ([8125250](https://github.com/lmarqs/terraform-ui/commit/81252500e24763216a130de44e8ab0d34359ac0d))
* plugins use Activatable pattern — no auto-load on startup ([19568f1](https://github.com/lmarqs/terraform-ui/commit/19568f139a4d92cb0a34f6c4595408e56dfb45b3))
* prevent multiple concurrent inspect calls, show loading state ([da3b36a](https://github.com/lmarqs/terraform-ui/commit/da3b36a32879222ee905a96feaefe4068fd3e0a3))
* propagate errors from config.Load instead of silently swallowing ([b01c204](https://github.com/lmarqs/terraform-ui/commit/b01c2045b157fa718266e336335c19ff74ab1d9d))
* reduce tree indentation, show leaf labels only ([a21ef5e](https://github.com/lmarqs/terraform-ui/commit/a21ef5e9261a6ce97011ce735d3cd07610faac13))
* relax score threshold to only drop negative scores ([9b9ded3](https://github.com/lmarqs/terraform-ui/commit/9b9ded38b99cd5f62677973275acfcb436eb03f6))
* remove = alias for + depth key ([a337908](https://github.com/lmarqs/terraform-ui/commit/a33790861a738a0ae0d1871c9f4a52c94708e58f))
* remove bare 'w' wrap toggle from detail frame ([0061c72](https://github.com/lmarqs/terraform-ui/commit/0061c72e98c98bf94dd68dce983885035a1ba0db))
* remove orphaned git submodule entries ([d5318b7](https://github.com/lmarqs/terraform-ui/commit/d5318b7e834df1916a4b2fab53269d5ebb79dd33))
* replace -t flag with graceful non-TTY degradation ([aec723f](https://github.com/lmarqs/terraform-ui/commit/aec723f642edb89715da030f4165a98cf062c5e9))
* replace subsequence with space-separated AND terms for filtering ([849061d](https://github.com/lmarqs/terraform-ui/commit/849061d75d1349bbf266143f5c18277bb8d18034))
* require explicit y/n for confirmations, not enter ([78dbe5e](https://github.com/lmarqs/terraform-ui/commit/78dbe5e2e49db8c7d4bdf3afc97b1fb3c13d81f3))
* resolve all golangci-lint violations and add version resolution ([2847e4a](https://github.com/lmarqs/terraform-ui/commit/2847e4a94cb88aa4b2bae613eeb5c87e35be70bc))
* resolve module-prefixed addresses in source index lookup ([5e0d72c](https://github.com/lmarqs/terraform-ui/commit/5e0d72c3781238112cf786a2089f8351572ef01b))
* resolve project dir to absolute path and show only basename in header ([f42f4e9](https://github.com/lmarqs/terraform-ui/commit/f42f4e9f189cb0c88c7a3406f25452395c66948a))
* respect brackets in terraform address splitting ([a25ed81](https://github.com/lmarqs/terraform-ui/commit/a25ed8130edf6b989e91e1ab8b52faea67530613))
* restore context overlay on Init (was stale build) ([1c0b113](https://github.com/lmarqs/terraform-ui/commit/1c0b113e4e2b513e221d12a1728a514012bba31a))
* restore context overlay on startup, hide from home menu ([ca9601b](https://github.com/lmarqs/terraform-ui/commit/ca9601be8c15f179043bca2ce36f7a00e46da3fa))
* restore original fzf fuzzy filter on full address ([31b965d](https://github.com/lmarqs/terraform-ui/commit/31b965da8d820840ddac3b48610c24a7e607d125))
* restore semantic-release with proper package-lock.json and npm ci ([d16c8cd](https://github.com/lmarqs/terraform-ui/commit/d16c8cd0dbdf3acb2ca3828c196fb6485250a433))
* run fzf matching against short search text, not full address ([ca7eb15](https://github.com/lmarqs/terraform-ui/commit/ca7eb15fe1dfd5c1be7a00c133cb1a64d7753348))
* security hardening — redact sensitive state, restrict log perms, cleanup plan file ([4cd2ff2](https://github.com/lmarqs/terraform-ui/commit/4cd2ff2b3c9a9da09edf7d55be64c935886ac068))
* segment-skip with min 3 chars per chunk, recursive for 3+ segments ([5cf420c](https://github.com/lmarqs/terraform-ui/commit/5cf420cce89bebbcb58f7d902b38c7dff07de27e))
* selected row respects wrap toggle (MaxWidth when off) ([23720d0](https://github.com/lmarqs/terraform-ui/commit/23720d01ba8abdb79b710c7ec75f1fa142c75417))
* show "space=AND" hint in filter mode ([f76d5ce](https://github.com/lmarqs/terraform-ui/commit/f76d5cedb968d50e1d3e3e1ec99d41a49a39e825))
* show taint/untaint hints in detail frame ([0ec5715](https://github.com/lmarqs/terraform-ui/commit/0ec5715e4c70aa978a991de7d579685571d9e688))
* show taint/untaint keys in list view hint bar ([238bae3](https://github.com/lmarqs/terraform-ui/commit/238bae3d30d2998beda0ba94a34473a0844d9d89))
* skip scope picker in read-only mode and when --scope is set ([6c781c2](https://github.com/lmarqs/terraform-ui/commit/6c781c269cd788689f00583555282f8bbb7ba6a1))
* split filter at digit/letter boundaries for index matching ([bcbe71d](https://github.com/lmarqs/terraform-ui/commit/bcbe71da3a3025b0f9ca2dbaf0d4182433475261))
* state plugin height calculation shows all available rows ([1b27da4](https://github.com/lmarqs/terraform-ui/commit/1b27da4903dcbbabe8c510f9af601a41c95ead27))
* strip common address prefix before fuzzy matching ([6c9f85c](https://github.com/lmarqs/terraform-ui/commit/6c9f85c26d6cc57ce1ada4acd652d4448f612642))
* strip separators from both input and address consistently ([5b62ac1](https://github.com/lmarqs/terraform-ui/commit/5b62ac119663389c3366b1277fc8f1815fca4d8f))
* strip shared root module from search text, add score threshold ([8b0b3fb](https://github.com/lmarqs/terraform-ui/commit/8b0b3fb7be9e85881be3cac210681d07a6b3345d))
* swap +/- depth keys and cap at max nesting ([5da5904](https://github.com/lmarqs/terraform-ui/commit/5da5904e12f4ef3c8ef4c207aae2dd8616d55b41))
* swap wrap semantics (on=fit terminal, off=unlimited width+pan) ([d4a1497](https://github.com/lmarqs/terraform-ui/commit/d4a1497a7fec284cfef80ce31a7f3ba507f1a3b0))
* tree filter monotonicity — longer queries no longer increase results ([a3cb6e4](https://github.com/lmarqs/terraform-ui/commit/a3cb6e4027b126829653b0f7322e84f1a5d89266))
* tree filter skips short queries (< 3 chars) ([cbf20b1](https://github.com/lmarqs/terraform-ui/commit/cbf20b1494962b33ceca3452e87872b6d9573f04))
* tree mode uses fzf matching without reordering ([04581e6](https://github.com/lmarqs/terraform-ui/commit/04581e6e33e18a0d25fc08d59851b182e99bff92))
* tree viewport scrolls only when cursor hits edge ([877eb4f](https://github.com/lmarqs/terraform-ui/commit/877eb4fb6867c829953772ddd2ffba68510f2b50))
* truncate long resource lines to prevent viewport overflow ([1822266](https://github.com/lmarqs/terraform-ui/commit/18222664f9ad835dcef4ec35d32b13acf6029ace))
* tune tree filter threshold to len*17 ([741b706](https://github.com/lmarqs/terraform-ui/commit/741b70616554ab98a1932ee5edd434a96ae4d001))
* update app_test.go for sdk import changes ([10ca312](https://github.com/lmarqs/terraform-ui/commit/10ca3128b4dc8050105c9717935b287b5cffbbe7))
* use [ ] for depth control instead of +/- ([b1a419d](https://github.com/lmarqs/terraform-ui/commit/b1a419d7ce0bdc323d097d5e17ad153947a54ba7))
* use awk instead of bc for coverage threshold comparison in CI ([f1659d5](https://github.com/lmarqs/terraform-ui/commit/f1659d5a98675755d86bdd2d699d5e44c260324d))
* use ctrl+t for tree toggle, tighter tree filter scoring ([8db16be](https://github.com/lmarqs/terraform-ui/commit/8db16be16173a252bce8e74927b9a2bf6fa22e39))
* use short search text (module+type+name) for fuzzy, no score cutoff ([b473e05](https://github.com/lmarqs/terraform-ui/commit/b473e0510436961e418ef6207e323d599b5fcf16))
* wrap mode respects viewport height, shows resource count ([d5a8238](https://github.com/lmarqs/terraform-ui/commit/d5a8238bfb0b2b2d3c997d31935804bfe7915260))
* wrap/pan semantics and fuzzy search algorithm ([37cb9ba](https://github.com/lmarqs/terraform-ui/commit/37cb9ba7a7b9364444c094e1e38c22ec6c18e869))


### Features

* add --config flag and configurable log directory ([e3a4928](https://github.com/lmarqs/terraform-ui/commit/e3a4928b2919054abbfc5b94da23ae694c2ee8c9))
* add --macro CLI flag for tape execution ([b2136cc](https://github.com/lmarqs/terraform-ui/commit/b2136cc9c23d71a366802235762d97b24467c05b))
* add --plan and --state CLI flags for read-only mode ([1facaaa](https://github.com/lmarqs/terraform-ui/commit/1facaaa439fcc36feef11d994a1799b0449d98c8))
* add --scope flag and support raw tfstate format ([3f45cb9](https://github.com/lmarqs/terraform-ui/commit/3f45cb9bc31f5fe53ce7b5eddcbbf60f3f348396))
* add -t/--tty flag to force TTY mode ([c090d87](https://github.com/lmarqs/terraform-ui/commit/c090d87277fbc11d22c1cfcbbaa9583cbfcb60de))
* add ^w wrap and ←→ pan to global status bar ([ab30d2a](https://github.com/lmarqs/terraform-ui/commit/ab30d2ab3e5445413f5b03f19eb93152c38e0f90))
* add AI overlay panel component with streaming support ([e9dddf8](https://github.com/lmarqs/terraform-ui/commit/e9dddf8419ef0131b01162abc912822d6b2498a3))
* add Anthropic Claude AI provider with streaming ([bf03d4e](https://github.com/lmarqs/terraform-ui/commit/bf03d4e5c1a94ab9b40f5ff9e3bab3dfc1912173))
* add app-level command mode (:) for switching views like k9s ([04e2f67](https://github.com/lmarqs/terraform-ui/commit/04e2f67f075e88dba1c2d48735b45167f8da91d1))
* add arrow key scrolling in resource detail view ([cf302d3](https://github.com/lmarqs/terraform-ui/commit/cf302d3f32230c52101bf97b211b6f7ad3c82f5d))
* add basedir config property (like TypeScript's rootDir) ([091530d](https://github.com/lmarqs/terraform-ui/commit/091530da6e163d8397fd81ec998211a48654477e))
* add blue separator lines and dynamic shortcuts in status bar ([a766ec5](https://github.com/lmarqs/terraform-ui/commit/a766ec5a74866bf488046044961beae84ecce0c4))
* add bubbletea TUI with action-oriented home screen ([6afb9a9](https://github.com/lmarqs/terraform-ui/commit/6afb9a995ce33b78ededa1f4e01e6ca338065c96))
* add checkbox-style pin indicators with partial state ([798a35e](https://github.com/lmarqs/terraform-ui/commit/798a35efca47c3fbeccdc4fc960df8f6ed53f024))
* add Claude Code agents for test writing, conventions, architecture, and security ([518ec00](https://github.com/lmarqs/terraform-ui/commit/518ec0051dff840f94778a540757c89a0b88dfb4))
* add CLI subcommands for plugin actions ([c44b4fc](https://github.com/lmarqs/terraform-ui/commit/c44b4fcf62e0086bf00ac624281669a921e51a2b))
* add collapsible depth grouping to state browser ([b700ccb](https://github.com/lmarqs/terraform-ui/commit/b700ccb034548839bbb305d14eccdc9d22f4d261))
* add command mode (:) and state caching for instant inspect ([0d3ad2d](https://github.com/lmarqs/terraform-ui/commit/0d3ad2d2cd5933b43a624d81323deefd1381aa20))
* add Command type for terraform CLI serialization ([a49c443](https://github.com/lmarqs/terraform-ui/commit/a49c443e44701e810618d193fa1e37619a8d251a))
* add CommandBar component for bordered command input ([7007baf](https://github.com/lmarqs/terraform-ui/commit/7007bafce80f428e2a10a082efddb3e4352a21f4))
* add ContentBorder component with embedded title ([83cf56b](https://github.com/lmarqs/terraform-ui/commit/83cf56be3b304a3c76d22c505ba4f1231a2b1e8e))
* add Countable interface for plugin item counts ([a080440](https://github.com/lmarqs/terraform-ui/commit/a080440a9935a5b765e4e95859090b2efbbe2c61))
* add Cursor and ExpandSet primitives to SDK ([69ced7c](https://github.com/lmarqs/terraform-ui/commit/69ced7c222f64900f1f0bebf51d1afc9542c195e))
* add editor integration and source location index ([463fcd8](https://github.com/lmarqs/terraform-ui/commit/463fcd805fb20f52cf28a2ffb6096e50cbdeff02))
* add explicit filter mode to state browser (/ to activate) ([282f2d6](https://github.com/lmarqs/terraform-ui/commit/282f2d6a220ee68783054f24de3881c1f30b332c))
* add extension interface and registry ([29c6778](https://github.com/lmarqs/terraform-ui/commit/29c6778134af32c6c57e9ed826870385c8f6ff57))
* add filter to scope picker and fix dim list text ([3ee6e03](https://github.com/lmarqs/terraform-ui/commit/3ee6e03d77a8d5470ba2a4491c7bd43879ed729a))
* add generic FuzzyFilter[T] to SDK ([f8deb0e](https://github.com/lmarqs/terraform-ui/commit/f8deb0ee8137eede07f00927fe814e4b98cae4d2))
* add go:fmt task and wire lint into build pipeline ([e5f6cde](https://github.com/lmarqs/terraform-ui/commit/e5f6cde84d88670da1d5d60a4bebc73edeae3ba1))
* add Hintable interface for state-aware status bar hints ([9b69c76](https://github.com/lmarqs/terraform-ui/commit/9b69c763fb902f694481573b5269ff707117c6c2))
* add HintSet bitmask system for consistent footer ordering ([c020a57](https://github.com/lmarqs/terraform-ui/commit/c020a57a443989d196edd9138794f3f356b3cc4b))
* add horizontal pan and wrap toggle to state list view ([a1fbfe7](https://github.com/lmarqs/terraform-ui/commit/a1fbfe74d245afa2ab1bca21f719e526f47840a2))
* add horizontal scroll (←→) in detail view, fix content height ([bdadd7c](https://github.com/lmarqs/terraform-ui/commit/bdadd7c4981b641335d3714bc06399e36d3367dd))
* add init wizard plugin for tfui.yaml generation ([8bd4876](https://github.com/lmarqs/terraform-ui/commit/8bd4876d0c34d2cdc458842a93aba90b0bfc6fba))
* add macro engine with programmatic driver and tape DSL ([ecc2bfe](https://github.com/lmarqs/terraform-ui/commit/ecc2bfec65a565f68ad21f550b7668bf4c22de36))
* add macro Runner for tape execution ([fee111f](https://github.com/lmarqs/terraform-ui/commit/fee111f491493e755bbc36d3e10f1724cdb3f993))
* add macro-runner agent for automated UI verification ([a2abd93](https://github.com/lmarqs/terraform-ui/commit/a2abd93ccf114bc9896e6147d7d28a445246056b))
* add modal overlay system with context picker ([a92e1e4](https://github.com/lmarqs/terraform-ui/commit/a92e1e419d2046e7c70a4804bc5a8b86c41a37ca))
* add move, taint, untaint, import actions to state plugin ([c23e934](https://github.com/lmarqs/terraform-ui/commit/c23e934a9cd005f324729c7e9461760f04e6b49b))
* add navigation stack SDK types (Frame, Stack, reusable frames) ([9d5139e](https://github.com/lmarqs/terraform-ui/commit/9d5139e758efed0f40b70fe5e5e5dcc3c818537b))
* add OpenTofu support with auto-detection ([ced4e9f](https://github.com/lmarqs/terraform-ui/commit/ced4e9f90c85e84d278b30dd6f61abbf5baa8a2e))
* add output plugin for viewing terraform outputs ([d799716](https://github.com/lmarqs/terraform-ui/commit/d7997167d41ac7a4aa1b2537c594142bd2515e6c))
* add pin and apply actions to plan plugin ([a3fc7b9](https://github.com/lmarqs/terraform-ui/commit/a3fc7b9d083262d4d2653b9bc567fd793a955148))
* add PinService to SDK for shared pin operations ([f2c55a8](https://github.com/lmarqs/terraform-ui/commit/f2c55a8d6ab924762bedb3fb85459c2f537893bc))
* add REPL plugin for terraform console ([ff30fd0](https://github.com/lmarqs/terraform-ui/commit/ff30fd0fe291e42402b82a5a33fa56a2c5c3519b))
* add reusable ActionFrame to SDK frames ([ebb2314](https://github.com/lmarqs/terraform-ui/commit/ebb2314f41efc60840d6d5201b455231db66a7fa))
* add reusable KeyHint constants to SDK ([fae3496](https://github.com/lmarqs/terraform-ui/commit/fae3496a6f1df040aae76b45ad5895fdf827e2d1))
* add reusable tree navigation component (pkg/sdk/ui/tree) ([61e5abb](https://github.com/lmarqs/terraform-ui/commit/61e5abb69b09e946e56a11c561a891151325cba8))
* add roadmap as Jekyll collection, remove PLAN.md ([9436c18](https://github.com/lmarqs/terraform-ui/commit/9436c1830893bf35a2662ddd0fde20bd8fbc1511))
* add ScopeGuard to SDK for scope-change detection ([2acf4ca](https://github.com/lmarqs/terraform-ui/commit/2acf4cad31db695514d6e7ec1fd085daf2f30901))
* add SDK UI primitives (viewport, input, actions, staleness, AI interface) ([90b1b8d](https://github.com/lmarqs/terraform-ui/commit/90b1b8d66c0577384fd17f093cba07e023f95ceb))
* add session cache for inter-plugin data sharing ([19d8b0b](https://github.com/lmarqs/terraform-ui/commit/19d8b0b213dde8153bbd930c4892f21d44cf06ae))
* add shared Status enum to SDK ([a9147ac](https://github.com/lmarqs/terraform-ui/commit/a9147ac0fed6428be71aa2c547335933518172a9))
* add StaticService for read-only plan/state viewing ([2f4508f](https://github.com/lmarqs/terraform-ui/commit/2f4508f5194f97e0dcb11f5183965684c0710622))
* add structured AppContext with config, cache, and terraform state ([97fe9fe](https://github.com/lmarqs/terraform-ui/commit/97fe9feb686d41fc44885b2464edf0a1a35913f8))
* add structured debug logging with slog ([c9c062b](https://github.com/lmarqs/terraform-ui/commit/c9c062b6296b5aac940313f804ef5a0945d9a68d))
* add t key to toggle between flat and tree view ([0522bca](https://github.com/lmarqs/terraform-ui/commit/0522bcaf4463f09f9ea82d979d760c24894b35e9))
* add tab autocomplete and match hints in command mode ([4349389](https://github.com/lmarqs/terraform-ui/commit/434938992827892915717c4b20b97efc33ba61db))
* add terraform service layer with risk, phantom, and grouping ([09c747c](https://github.com/lmarqs/terraform-ui/commit/09c747cebb56b1cd01f829f30c0769a6f5b8358e))
* add universal source abstraction for URI-based data loading ([8789edd](https://github.com/lmarqs/terraform-ui/commit/8789edd1580e174cb8aef94fdde7214115be36d3))
* add UX review slash command and automated UX hooks ([feac3c9](https://github.com/lmarqs/terraform-ui/commit/feac3c972e26be9d8d399671be056949cd40d855))
* add validate plugin for terraform configuration checks ([df7f033](https://github.com/lmarqs/terraform-ui/commit/df7f033ded8b8f59e94c874c21594b7e51f6c63f))
* add WithPreserveOrder option to tree package ([67a7858](https://github.com/lmarqs/terraform-ui/commit/67a785891daf5351f9e6f42867d9ea7b14bd1d9a))
* add workspace management operations to Service interface ([5f3a10e](https://github.com/lmarqs/terraform-ui/commit/5f3a10e72cd55398f40e6fb88d1895b3bb806eef))
* add wrap toggle (w key) in resource detail view ([75d66f9](https://github.com/lmarqs/terraform-ui/commit/75d66f9382b62188525313832005ee135a9aba3d))
* auto-detect AI provider from environment credentials ([5d971e5](https://github.com/lmarqs/terraform-ui/commit/5d971e5b754c4dfb0f6c9256980c3dc66b749c16))
* auto-focus filter on state entry, enter goes directly to inspect ([51e877c](https://github.com/lmarqs/terraform-ui/commit/51e877caa7985e96339ad2c3bafdd28a710ef1f8))
* blast radius analysis for destructive plan changes ([#10](https://github.com/lmarqs/terraform-ui/issues/10)) ([af3585f](https://github.com/lmarqs/terraform-ui/commit/af3585f929e83fec4df10eefec059f27bf8d6257))
* connect plan→apply transition with pinned resource targeting ([4e22065](https://github.com/lmarqs/terraform-ui/commit/4e22065eee9a7bbb00f7807b9feb36f7f5f84c6f))
* ctrl+p filter pinned only, ctrl+u clear all pins ([3bf80b3](https://github.com/lmarqs/terraform-ui/commit/3bf80b3b715de6c695f1635a733681dc38a09cf7))
* detect state locks and offer force-unlock from error view ([9412076](https://github.com/lmarqs/terraform-ui/commit/9412076f7a48244497c9122c7876d12f594c9a86))
* expand Service interface with state mutations and terraform ops ([9cb9943](https://github.com/lmarqs/terraform-ui/commit/9cb9943f4664a6a2cae8f7bf84c425b759d551bd))
* extract pkg/sdk as public plugin contract ([8caad72](https://github.com/lmarqs/terraform-ui/commit/8caad72ca9ea95ffb7e72982e0e86124156d22db))
* fuzzy multi-term filter in state browser ([23bfdec](https://github.com/lmarqs/terraform-ui/commit/23bfdece5cee039f5fc82ea17b3f204bdbfe2e25))
* implement Countable in blast radius plugin ([d487369](https://github.com/lmarqs/terraform-ui/commit/d4873697251bb01ca1b97c3491fca388f32ca1e2))
* implement Countable in output plugin ([a62a71c](https://github.com/lmarqs/terraform-ui/commit/a62a71c93b41535defe7008aecbc31d9654c6b51))
* implement Countable in plan plugin ([7f67180](https://github.com/lmarqs/terraform-ui/commit/7f671804f775b2bffc8b18b5f09842517b243140))
* implement Countable in state plugin ([1a447ae](https://github.com/lmarqs/terraform-ui/commit/1a447ae7f5a0b3cffd809b41ec0fea352bf3ea38))
* implement non-interactive CLI modes and functional TUI views ([7a98169](https://github.com/lmarqs/terraform-ui/commit/7a9816906e03fb2dcad6cbaacfe8f97bb63a34a0))
* init plugin shows menu with edit and re-init options ([343cf92](https://github.com/lmarqs/terraform-ui/commit/343cf929769ecfdac44a99f8a59c19e0fa7f52b1))
* initialize Go project with cobra CLI and config ([8cf8c2c](https://github.com/lmarqs/terraform-ui/commit/8cf8c2cc0532ec4640b9fa6ce2ade88f5e4163c3))
* integrate sahilm/fuzzy for VS Code-style search with ranking ([2976b2f](https://github.com/lmarqs/terraform-ui/commit/2976b2feeda30cc5699e1e8427365777b24d53cc))
* make wrap toggle (w) global across list and detail views ([7fed0d9](https://github.com/lmarqs/terraform-ui/commit/7fed0d9b7b8367a04e6d0419cc543879afdef037))
* match ignoring separators (no spaces needed) ([fa8f705](https://github.com/lmarqs/terraform-ui/commit/fa8f7054b3e8a5cffb74bd04ac944af5921a3229))
* modular extension system with per-extension config ([c98ec85](https://github.com/lmarqs/terraform-ui/commit/c98ec8511992cf6327d28eb00861f381618e1d39))
* open context picker on startup, restore C shortcut ([f81653a](https://github.com/lmarqs/terraform-ui/commit/f81653ae85dd97331f9fbf06a8f5c1485f1b66b9))
* open multiple pinned resources in editor simultaneously ([94cad22](https://github.com/lmarqs/terraform-ui/commit/94cad2233326bf4cc39cae7ff2db11794bd237fa))
* pinned items float to top, space pins from filter mode ([143dc86](https://github.com/lmarqs/terraform-ui/commit/143dc863b23383f793b177cf25227590d74bcbb1))
* redesign header to 3-line layout with ASCII logo ([746bfde](https://github.com/lmarqs/terraform-ui/commit/746bfdecc24075d75fb18b655386f6185cee3e79))
* redesign header with compact/expanded modes and rich state ([e920d3f](https://github.com/lmarqs/terraform-ui/commit/e920d3fe30693d52778b9b344c820b2bb5265f78))
* register init plugin and add tfui init subcommand ([1d95cc7](https://github.com/lmarqs/terraform-ui/commit/1d95cc7b7a964f9a49052af5aace70a5270b53c3))
* register new plugins and add state context actions ([d69e8c9](https://github.com/lmarqs/terraform-ui/commit/d69e8c9317e3c505e96ddd63d835733db112677c))
* replace custom fuzzy with fzf algorithm (Smith-Waterman scoring) ([237345c](https://github.com/lmarqs/terraform-ui/commit/237345caa9c54db69b81a36156e64a28c11b4cf8))
* segment-skip fuzzy matching with comprehensive test cases ([6f10aa2](https://github.com/lmarqs/terraform-ui/commit/6f10aa2d185b8cee2ad4ce6ac2be51674f800f5d))
* separate scope plugin from context dashboard ([702db7e](https://github.com/lmarqs/terraform-ui/commit/702db7ed0637b81e687dcc8b739697291170f628))
* show active plugin name in header, keep filter active until esc ([606ac77](https://github.com/lmarqs/terraform-ui/commit/606ac77e40cce6175d493606d85237b328032f80))
* show fzf score in tree view when filtering (debug aid) ([23a3728](https://github.com/lmarqs/terraform-ui/commit/23a372821b976a4a085c7a26c655acafb5312529))
* show pinned count with pin icon in border title ([43df11f](https://github.com/lmarqs/terraform-ui/commit/43df11ffcbe141734681624b37ec2bc8e415f7cb))
* show terraform command instead of ErrReadOnly in static mode ([d25fe18](https://github.com/lmarqs/terraform-ui/commit/d25fe18293727cf7d83e1deffe344cb53e950047))
* walk module hierarchy to find nearest source location ([36ef0d5](https://github.com/lmarqs/terraform-ui/commit/36ef0d5113809d4d73f96051f53ce292fb2a403e))
* wire debug logging into app, plugins, and terraform service ([f66df93](https://github.com/lmarqs/terraform-ui/commit/f66df93451c5dbb10675c3d6add2ba78db707e88))
* wire editor integration and InputRequest system in app ([eb36f91](https://github.com/lmarqs/terraform-ui/commit/eb36f914099534f2fb84d20b66206471efc9e519))
* wire navigation stack into app layer routing and status bar ([885aade](https://github.com/lmarqs/terraform-ui/commit/885aadef8af7c2f4d90d9173424e1a91f39148aa))
* wire new bordered layout in app View() ([a20418c](https://github.com/lmarqs/terraform-ui/commit/a20418c40b215d00590ec7f054226e7c3419675c))
* wire plugin registry into app — plugins drive the TUI ([9ae851b](https://github.com/lmarqs/terraform-ui/commit/9ae851b6203d961544a07373f3945b98af59c6fe))
* wire terraform-exec service and connect TUI to real operations ([d318004](https://github.com/lmarqs/terraform-ui/commit/d3180047c54d9b2f71ce961ee18cfeb5af3de914))


### BREAKING CHANGES

* The bash version (bin/, lib/, tests/) is removed.
terraform-ui is now a Go binary with a modular plugin system.

Removed:
- bin/tfui (bash CLI)
- lib/tfui.sh (bash library)
- tests/ (BATS test suite)
- scripts/ (install.sh, package.sh)
- Dockerfile.coverage (kcov)
- Formula/ (old homebrew — now via goreleaser)
- package.json, .releaserc (semantic-release — now goreleaser)
- CONTRIBUTING.md (replaced by docs/)

Added/Changed:
- Plugin system: all features are plugins under plugins/
- Naming: "extensions" → "plugins" everywhere
- Config: tfui.yaml `plugins:` map with per-plugin config
- CI: terraform + opentofu test matrix
- Mise tasks: simplified (no go: prefix, no bash tasks)
- Slash commands: /build, /test, /lint, /fmt, /coverage, /run
- .gitignore: cleaned for Go project
- Plugin docs: docs/extensions/ (to be renamed to plugins/)

Co-Authored-By: Claude Opus 4.6 (1M context) <noreply@anthropic.com>

# [0.39.0](https://github.com/lmarqs/terraform-ui/compare/v0.38.0...v0.39.0) (2026-05-09)


### Features

* phantom change detection and module-level grouping ([#7](https://github.com/lmarqs/terraform-ui/issues/7)) ([69af1b1](https://github.com/lmarqs/terraform-ui/commit/69af1b1f33da8a3a8d1e5089a5e9aa0642fbd918))

# [0.38.0](https://github.com/lmarqs/terraform-ui/compare/v0.37.0...v0.38.0) (2026-05-09)


### Features

* add --mode agent for structured JSON plan output ([#2](https://github.com/lmarqs/terraform-ui/issues/2)) ([be3e9d2](https://github.com/lmarqs/terraform-ui/commit/be3e9d2ba779e20f5e1bcf4cbeaa1099d6e9b858))

# [0.37.0](https://github.com/lmarqs/terraform-ui/compare/v0.36.6...v0.37.0) (2026-05-09)


### Features

* replace git-cliff with semantic-release ([42cfc81](https://github.com/lmarqs/terraform-ui/commit/42cfc81b1f36189a87006041ac308a639466ba3a))

# Changelog

## 0.36.6 — 2026-05-09

### CI

- commit VERSION back to main after release

### Miscellaneous

- v0.36.5 [skip ci]

## 0.36.5 — 2026-05-09

### Documentation

- use version = "latest" in mise install example

### Miscellaneous

- v0.36.4 [skip ci]

## 0.36.4 — 2026-05-09

### Documentation

- add mise installation method to README

### Miscellaneous

- v0.36.3 [skip ci]

## 0.36.3 — 2026-05-09

### CI

- build tarball in build task, not release

### Miscellaneous

- v0.36.2 [skip ci]

## 0.36.2 — 2026-05-09

### Bug Fixes

- preserve executable permission in release tarball

### Miscellaneous

- v0.36.1 [skip ci]

## 0.36.1 — 2026-05-09

### CI

- add git-cliff changelog generation and semantic versioning

## 0.36.0 — 2026-05-09

### Documentation

- rewrite README for clarity and add visual examples
- rewrite README with CLI reference and architecture

## 0.35.0 — 2026-05-09

### CI

- read version from artifact, not workflow outputs
- fix version to v0.35.0 (continues from v0.34.0)
- include bin/tfui and VERSION in build artifact, package as tarball
- resolve version at build step, release only consumes artifacts
- replace release-please with direct versioning from VERSION file
- only run release on push to main, skip on PRs
- grant pull-requests write permission to release job
- replace commit-count versioning with release-please

### Features

- add CLI entry point (bin/tfui)

### Refactor

- build as mise task, move syntax check to test

## 0.34.0 — 2026-05-09

### CI

- add comment explaining Node 24 env var

## 0.33.0 — 2026-05-09

### CI

- add FORCE_JAVASCRIPT_ACTIONS_TO_NODE24 to all workflows

## 0.32.0 — 2026-05-09

### CI

- opt into Node.js 24 for GitHub Actions

## 0.31.0 — 2026-05-09

### CI

- clean up release assets

## 0.30.0 — 2026-05-09

### CI

- publish lib/tfui.sh as build artifact

## 0.29.0 — 2026-05-09

### CI

- publish test and coverage reports as artifacts in releases
- replace Codecov with GitHub step summary for coverage
- fix coverage job failures
- remove release and coverage from pipeline
- fix test reporter permissions and coverage job
- add Docker-based kcov coverage runner
- add JUnit test reporting and coverage job
- restructure pipeline into main, build, test, release
- add test and release-please workflows

### Documentation

- update CLAUDE.md for BATS test workflow
- fix install.sh URL path after move to scripts/
- add project documentation and config

### Features

- add project slash commands for common workflows
- add install methods (curl, basher, homebrew)
- add tfui library

### Miscellaneous

- pin jq to major version 1
- add claude code configuration

### Refactor

- align mise tasks and slash commands to noun-verb convention
- rename commands to noun-verb convention
- rename test_helper to helpers and update references
- move install.sh and package.sh into scripts/

### Testing

- replace mock terraform with real fixtures in flow tests
- add terraform fixtures for integration testing
- remove legacy custom test framework
- migrate all scenarios to BATS test files
- add BATS framework infrastructure
- add BDD-style test suite
