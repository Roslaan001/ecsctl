# Changelog

## [0.6.1](https://github.com/Roslaan001/ecsctl/compare/v0.6.0...v0.6.1) (2026-12-11)


### Bug Fixes

* **security:** remediate threat model findings across CLI and AWS ([#64](https://github.com/Roslaan001/ecsctl/issues/64)) ([4c6e0b6](https://github.com/Roslaan001/ecsctl/commit/4c6e0b69f9c05b1b51ceb449b462e062e70dc798))
* **test:** retry DeleteCluster on busy AWS Emulator cluster ([#66](https://github.com/Roslaan001/ecsctl/issues/66)) ([724fc5b](https://github.com/Roslaan001/ecsctl/commit/724fc5bc5f32eaa07cfcd77c5ab86af15f47ae9f))


### Maintenance

* **deps:** bump actions/setup-go from 7.0.0 to 7.1.0 ([#61](https://github.com/Roslaan001/ecsctl/issues/61)) ([210ce69](https://github.com/Roslaan001/ecsctl/commit/210ce69ea4c7382b85a10943c9f61182b27728b7))
* **deps:** bump aws-actions/configure-aws-credentials ([#63](https://github.com/Roslaan001/ecsctl/issues/63)) ([082bf78](https://github.com/Roslaan001/ecsctl/commit/082bf78ff21a16fa105fb0641a8cd38dd8ffced8))
* **deps:** bump the go-dependencies group with 12 updates ([#62](https://github.com/Roslaan001/ecsctl/issues/62)) ([f82810d](https://github.com/Roslaan001/ecsctl/commit/f82810d9b00bde1437f4fa58764aed398e4bac05))

## [0.6.0](https://github.com/Roslaan001/ecsctl/compare/v0.5.1...v0.6.0) (2026-11-15)


### Features

* add port-forward command for container port tunneling ([#58](https://github.com/Roslaan001/ecsctl/issues/58)) ([389bbe5](https://github.com/Roslaan001/ecsctl/commit/389bbe541ce6c766c6cfd13dd54bc4bf62d3479e))
* **cli:** add global --debug flag for verbose AWS SDK wire logging ([#52](https://github.com/Roslaan001/ecsctl/issues/52)) ([81f0304](https://github.com/Roslaan001/ecsctl/commit/81f03040a20066cdfc672bd4d5884f2f6026e30e))
* **gateway:** add Amazon ECS Gateway support ([#51](https://github.com/Roslaan001/ecsctl/issues/51)) ([0c313c9](https://github.com/Roslaan001/ecsctl/commit/0c313c98759d044d09df0e05f2d1dac659e8e7f7))


### Bug Fixes

* **ci:** exempt Dependabot and Release Please in PR validation ([#53](https://github.com/Roslaan001/ecsctl/issues/53)) ([25d85e7](https://github.com/Roslaan001/ecsctl/commit/25d85e7879279ef7a73a2eeb9a0f494bf82ec855))
* **security:** harden input validation, installers, and response limits ([#55](https://github.com/Roslaan001/ecsctl/issues/55)) ([5be607c](https://github.com/Roslaan001/ecsctl/commit/5be607c835e36feeadbaab081cb20afba6736bfd))


### Documentation

* add issue templates and prerequisites section in readme ([#56](https://github.com/Roslaan001/ecsctl/issues/56)) ([9e1f684](https://github.com/Roslaan001/ecsctl/commit/9e1f684ac296a9181b71d0a7e1a2e13bdfd05b16))


### Maintenance

* **deps:** bump actions/setup-python from 7.0.0 to 7.1.0 ([#49](https://github.com/Roslaan001/ecsctl/issues/49)) ([8bcfbed](https://github.com/Roslaan001/ecsctl/commit/8bcfbed9a5aa3c6471fdf129f4d28a9bbeab7739))
* **deps:** bump the go-dependencies group with 12 updates ([#50](https://github.com/Roslaan001/ecsctl/issues/50)) ([68b8eb9](https://github.com/Roslaan001/ecsctl/commit/68b8eb90d7f082149cf4f4ed4bc5e8324d8626d5))
* **deps:** bump the go-dependencies group with 12 updates ([#59](https://github.com/Roslaan001/ecsctl/issues/59)) ([30ef1bc](https://github.com/Roslaan001/ecsctl/commit/30ef1bc28bd32eba0f5cd09c0bd7c9a926e78818))
* **deps:** bump the go-dependencies group with 4 updates ([#47](https://github.com/Roslaan001/ecsctl/issues/47)) ([6ed9d03](https://github.com/Roslaan001/ecsctl/commit/6ed9d03d0da55138b00dbe13e76578b7ef0399c4))

## [0.5.1](https://github.com/Roslaan001/ecsctl/compare/v0.5.0...v0.5.1) (2026-10-16)


### Maintenance

* **deps:** bump goreleaser/goreleaser-action from 7.2.3 to 7.3.0 ([#45](https://github.com/Roslaan001/ecsctl/issues/45)) ([dfcf770](https://github.com/Roslaan001/ecsctl/commit/dfcf77056859880fcd92a15d465f9df7e12ec557))
* **deps:** bump the go-dependencies group with 12 updates ([#46](https://github.com/Roslaan001/ecsctl/issues/46)) ([db38d85](https://github.com/Roslaan001/ecsctl/commit/db38d85d2c360cbe2299ec267e4acc4fc009cc94))
* **deps:** bump the go-dependencies group with 3 updates ([#43](https://github.com/Roslaan001/ecsctl/issues/43)) ([fc976fd](https://github.com/Roslaan001/ecsctl/commit/fc976fddf3ffdec3678a1e9ac8ee753bc0a5bc40))

## [0.5.0](https://github.com/Roslaan001/ecsctl/compare/v0.4.0...v0.5.0) (2026-10-04)


### Features

* add delete preview and confirmation ([#37](https://github.com/Roslaan001/ecsctl/issues/37)) ([40d3943](https://github.com/Roslaan001/ecsctl/commit/40d39432485c54efe82d5d233f226b68186da54c))
* add ECS task diagnostics ([#36](https://github.com/Roslaan001/ecsctl/issues/36)) ([3bc35b6](https://github.com/Roslaan001/ecsctl/commit/3bc35b6c74fbcae8d61ff8e9c598289de22411b9))
* add release update check ([#39](https://github.com/Roslaan001/ecsctl/issues/39)) ([29ab7f2](https://github.com/Roslaan001/ecsctl/commit/29ab7f2ed5f87a41974857c2638e2265891b3e13))
* add service deployment rollback ([#38](https://github.com/Roslaan001/ecsctl/issues/38)) ([7c16889](https://github.com/Roslaan001/ecsctl/commit/7c168899fc42f8e57495b5fd401c8b753a0a944d))
* unify live and state inventory views ([#35](https://github.com/Roslaan001/ecsctl/issues/35)) ([f7915cb](https://github.com/Roslaan001/ecsctl/commit/f7915cba4f7816504c88db42360d677b12946e13))


### Maintenance

* **release:** improve release notes and PR checks ([#41](https://github.com/Roslaan001/ecsctl/issues/41)) ([17dd390](https://github.com/Roslaan001/ecsctl/commit/17dd390c55c47c6f35c88f13ffb76e9631b0eac7))
* **release:** sync open release PRs and show maintenance notes ([#42](https://github.com/Roslaan001/ecsctl/issues/42)) ([42015df](https://github.com/Roslaan001/ecsctl/commit/42015df90bb6c24132dd79f9b669545537927320))

## [0.4.0](https://github.com/Roslaan001/ecsctl/compare/v0.3.0...v0.4.0) (2026-10-04)


### Features

* enrich ECS list output ([#29](https://github.com/Roslaan001/ecsctl/issues/29)) ([5d3d4c6](https://github.com/Roslaan001/ecsctl/commit/5d3d4c66aabe676e0d76bc35335081a88bd8e51b))
* improve ECS list queries and output ([#31](https://github.com/Roslaan001/ecsctl/issues/31)) ([80bcff7](https://github.com/Roslaan001/ecsctl/commit/80bcff7ca423429ed6404bbe66fdaf37e38ae803))

## [0.3.0](https://github.com/Roslaan001/ecsctl/compare/v0.2.3...v0.3.0) (2026-10-04)


### Features

* install shell completions ([#27](https://github.com/Roslaan001/ecsctl/issues/27)) ([0d22f1f](https://github.com/Roslaan001/ecsctl/commit/0d22f1f706788f081566372b557226f069794862))

## [0.2.3](https://github.com/Roslaan001/ecsctl/compare/v0.2.2...v0.2.3) (2026-10-02)


### Bug Fixes

* **security:** harden release and smoke checks ([#24](https://github.com/Roslaan001/ecsctl/issues/24)) ([c7a0f1f](https://github.com/Roslaan001/ecsctl/commit/c7a0f1f8b71e5546fee1a957a60f1772a70c138d))

## [0.2.2](https://github.com/Roslaan001/ecsctl/compare/v0.2.1...v0.2.2) (2026-10-02)


### Bug Fixes

* **install:** verify checksums across installer platforms ([#20](https://github.com/Roslaan001/ecsctl/issues/20)) ([b5bd7f9](https://github.com/Roslaan001/ecsctl/commit/b5bd7f94ac2bea2e4be825b9b37a2493195ad593))

## [0.2.1](https://github.com/Roslaan001/ecsctl/compare/v0.2.0...v0.2.1) (2026-10-02)


### Bug Fixes

* **ec2:** make cluster creation reliable ([#18](https://github.com/Roslaan001/ecsctl/issues/18)) ([7a1a317](https://github.com/Roslaan001/ecsctl/commit/7a1a31790a24edb873cd7d717e1900b0e43cc62c))

## [0.2.0](https://github.com/Roslaan001/ecsctl/compare/v0.1.2...v0.2.0) (2026-10-01)


### Features

* **cluster:** add Fargate and EC2 defaults ([#16](https://github.com/Roslaan001/ecsctl/issues/16)) ([e81b609](https://github.com/Roslaan001/ecsctl/commit/e81b6090b6e9929c109a006cea6b32e3068b9d24))

## [0.1.2](https://github.com/Roslaan001/ecsctl/compare/v0.1.1...v0.1.2) (2026-10-01)


### Bug Fixes

* omit empty task definition tags on deploy ([9597bc1](https://github.com/Roslaan001/ecsctl/commit/9597bc1e75ec32995443639147a97e8597c4835d))
* omit empty task definition tags on deploy ([a529d23](https://github.com/Roslaan001/ecsctl/commit/a529d2372516b4373b5ada52da2e1b72bb6e1743))

## [0.1.1](https://github.com/Roslaan001/ecsctl/compare/v0.1.0...v0.1.1) (2026-10-01)


### Bug Fixes

* restore CI for state drift changes ([73ded05](https://github.com/Roslaan001/ecsctl/commit/73ded053501c113a7067bd9d6a2b7a080f378343))
* satisfy lint for Express deletion error ([65ae18f](https://github.com/Roslaan001/ecsctl/commit/65ae18fb5dfaf6314868327a4f2d68f346630793))
* satisfy lint for Express state errors ([ab5861f](https://github.com/Roslaan001/ecsctl/commit/ab5861f273b175dab94abd7b69402b70722c7430))

## [0.1.0](https://github.com/Roslaan001/ecsctl/compare/v0.0.5...v0.1.0) (2026-09-30)


### Features

* close ECS and Express Mode gaps ([1f05e6c](https://github.com/Roslaan001/ecsctl/commit/1f05e6cf324f639366cfc018949afd2b8d8e0070))
* close ECS and Express Mode gaps ([f9a053c](https://github.com/Roslaan001/ecsctl/commit/f9a053c9c4d58c992fbf0bc06c2684ff2be301c1))
* complete ECS service and Express management ([2d98dc1](https://github.com/Roslaan001/ecsctl/commit/2d98dc19be66196896ebabdea046c3d27f3cd6b5))


### Bug Fixes

* clear golangci lint findings ([d946ac3](https://github.com/Roslaan001/ecsctl/commit/d946ac332a8cef75484653c13590ed73b6e56a95))
* **deps:** update vulnerable CloudWatch Logs SDK ([ba8e5ee](https://github.com/Roslaan001/ecsctl/commit/ba8e5eed27624a74865491ec377ed95e5b2aa073))
* lowercase Express error messages ([547295e](https://github.com/Roslaan001/ecsctl/commit/547295eb9bdcdc21d8b5467c39897f0a559490ac))
* lowercase Express import error ([5d99e21](https://github.com/Roslaan001/ecsctl/commit/5d99e212261dcabb3fedd3b4fe87ca69686c47a0))
* lowercase remaining Express errors ([9c78093](https://github.com/Roslaan001/ecsctl/commit/9c78093a6d50f579a65c1f58428e0892a79ef99e))
* reconcile ECS cluster and service drift ([525c2d2](https://github.com/Roslaan001/ecsctl/commit/525c2d2b24fe6947d0c818bb1c9f4719bfa85655))
* reconcile ECS declarative and Express drift ([a4c493e](https://github.com/Roslaan001/ecsctl/commit/a4c493eaa7658da53b9bd308aadcfab7aa647c52))
