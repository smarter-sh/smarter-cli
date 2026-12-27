# Change Log

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](http://keepachangelog.com/) and this project adheres to [Semantic Versioning](http://semver.org/).



# [0.8.0](https://github.com/smarter-sh/smarter-cli/compare/v0.7.0...v0.8.0) (2026-12-27)


### Bug Fixes

* **apply:** print the platform's message ([faf8db8](https://github.com/smarter-sh/smarter-cli/commit/faf8db8e53965f79fd77e136edc43eab81bcac4d))


### Features

* **app:** add app connect, which connects a folder to App Builder ([f3e5627](https://github.com/smarter-sh/smarter-cli/commit/f3e5627b38e735d5f91443e73c6af358c0ef4fd0))
* **app:** let a program run app connect, with --json_lines ([a4057eb](https://github.com/smarter-sh/smarter-cli/commit/a4057eb141645fcc1715b18766a6d141585b630b))
* **kinds:** add staticplugin, database and filestore commands ([03abfc8](https://github.com/smarter-sh/smarter-cli/commit/03abfc8e61f9e87409eb156de23fe072594f7306))

# [0.7.0](https://github.com/smarter-sh/smarter-cli/compare/v0.6.0...v0.7.0) (2026-12-27)


### Bug Fixes

* **apply:** print the platform's message ([#80](https://github.com/smarter-sh/smarter-cli/issues/80)) ([f7f1f61](https://github.com/smarter-sh/smarter-cli/commit/f7f1f6141c395dbff5e829294388fa62838f83b8)), closes [#64](https://github.com/smarter-sh/smarter-cli/issues/64)


### Features

* **app:** let a program run app connect, with --json_lines ([#79](https://github.com/smarter-sh/smarter-cli/issues/79)) ([f5c3210](https://github.com/smarter-sh/smarter-cli/commit/f5c3210b4dd66c7467ec31421e89ccdf06f948a3)), closes [#64](https://github.com/smarter-sh/smarter-cli/issues/64)
* **app:** release app connect ([#78](https://github.com/smarter-sh/smarter-cli/issues/78)) ([82b6279](https://github.com/smarter-sh/smarter-cli/commit/82b62795ef0161e1292d1b9048de3baa0ea60727)), closes [#64](https://github.com/smarter-sh/smarter-cli/issues/64)

# [0.6.0](https://github.com/smarter-sh/smarter-cli/compare/v0.5.1...v0.6.0) (2026-11-23)


### Features

* **documents:** list, add and remove a Vectorstore's documents ([c272f83](https://github.com/smarter-sh/smarter-cli/commit/c272f835c07cdf353734cf23f4d9c0937e2beeac))

## [0.5.1](https://github.com/smarter-sh/smarter-cli/compare/v0.5.0...v0.5.1) (2026-11-03)


### Bug Fixes

* call it the Smarter Project, or a Smarter installation ([e2307f7](https://github.com/smarter-sh/smarter-cli/commit/e2307f71506237ebd9748f2d810550f460fd97db))

# [0.5.0](https://github.com/smarter-sh/smarter-cli/compare/v0.4.3...v0.5.0) (2026-10-30)


### Features

* **get:** add a repeatable --annotation selector flag ([dfeaccb](https://github.com/smarter-sh/smarter-cli/commit/dfeaccbc0fdc7f116261327044e274b59adf4500))

## [0.4.3](https://github.com/smarter-sh/smarter-cli/compare/v0.4.2...v0.4.3) (2026-10-15)


### Bug Fixes

* **contracts:** sync with smarter v0.25.1 and regenerate sam models ([bc74007](https://github.com/smarter-sh/smarter-cli/commit/bc740070605d14d5962c1e5fb3ceaca52e15641c))

## [0.4.2](https://github.com/smarter-sh/smarter-cli/compare/v0.4.1...v0.4.2) (2026-10-14)


### Bug Fixes

* **make:** create .env before including it so make works on a fresh checkout ([d6985a4](https://github.com/smarter-sh/smarter-cli/commit/d6985a41576c1905c627c3e5063035a67076f51a))

## [0.4.1](https://github.com/smarter-sh/smarter-cli/compare/v0.4.0...v0.4.1) (2026-10-14)


### Bug Fixes

* repair broken commands and check every command against the api ([e775d8c](https://github.com/smarter-sh/smarter-cli/commit/e775d8ca215dff4985bf4822c532e99c90e5af85))

# [0.4.0](https://github.com/smarter-sh/smarter-cli/compare/v0.3.1...v0.4.0) (2026-10-02)


### Features

* add new v0.16 resources - budget, llmhostcompute, websearchplugin ([b65fcb5](https://github.com/smarter-sh/smarter-cli/commit/b65fcb53853d137591dcb047b158055606cbd945))

## [0.3.1](https://github.com/smarter-sh/smarter-cli/compare/v0.3.0...v0.3.1) (2026-09-09)


### Bug Fixes

* package error ([cc03fda](https://github.com/smarter-sh/smarter-cli/commit/cc03fda188e8f68454748cda641ecea67dd9c0cf))

# [0.3.0](https://github.com/smarter-sh/smarter-cli/compare/v0.2.1...v0.3.0) (2026-09-09)


### Features

* add full set of unit tests ([83feff3](https://github.com/smarter-sh/smarter-cli/commit/83feff3ac2e851ed79818db986d3229a0de086fc))
* add missing resource kinds ([602c12d](https://github.com/smarter-sh/smarter-cli/commit/602c12d1ae9acf9ae0b583989cad0ec82656e284))
* refactor to generalize resource treatment ([141c2fd](https://github.com/smarter-sh/smarter-cli/commit/141c2fd4e6996c617ad606cd3e26a6d670157dcf))

## [0.2.1](https://github.com/smarter-sh/smarter-cli/compare/v0.2.0...v0.2.1) (2026-02-04)


### Bug Fixes

* set localhost port to 9357 ([a480b5d](https://github.com/smarter-sh/smarter-cli/commit/a480b5d4384a3591f7bd9a3c12cd254a6b11cbda))

## v0.1.2 (9-Feb-2025)

- fix: change session_id to session_key [c2145f](https://github.com/smarter-sh/smarter-cli/commit/7942589cf86c20f1997f4405a7066e97dec2145f)
- fix: send entire json response to console output formatters [7091f3](https://github.com/smarter-sh/smarter-cli/commit/8890bff142fc202389f45c0684c1da53d27091f3)
- chore: add default values to config on new installs [65b310](https://github.com/smarter-sh/smarter-cli/commit/a2c12caba3802b8a440c443c6c1667dc5165b310)
- fix: incorrect viper references to environment config setting [5af76a](https://github.com/smarter-sh/smarter-cli/commit/f91a595ddb699372ac8884eb66cc1fba495af76a)


## v0.0.2 MVP (24-May-2024)

- connectivity to any of local, alpha, beta, next, prod (default)
- local configuration file with apikey and preferences
- outout in json, yaml and tabular formats
- complete yaml manifest support for Account, ApiConnection, ApiKey, ChatBot, ChatHistory, ChatPluginUsage, Chat, ChatToolCalls, Plugins, SqlConnection, Users.
- manifest verbs supported: apply, delete, deploy, describe, get, logs, example manifest, undeploy
- additional commands: configure, status, version, whoami
- automated ci/cd test, build, release
- automated build for Windows, macOS, Linux
- automated package releases to Homebrew, Chocolatey, apt

## v0.0.1 Initial Release (5-May-2024)

Partial feature set used for scaffolding ci/cd workflows and to setup package manager releases in Homebrew, Chocolatey and apt.
