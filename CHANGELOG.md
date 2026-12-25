# Changelog

## [2.0.1](https://github.com/henrique-pettenuci/prober/compare/v2.0.0...v2.0.1) (2026-12-25)


### Bug Fixes

* repair Kubernetes manifest, probe delays, and CI image workflow ([#49](https://github.com/henrique-pettenuci/prober/issues/49)) ([f0c4e67](https://github.com/henrique-pettenuci/prober/commit/f0c4e67668f70768d1127d5525359dbc5adf261b))

## [2.0.0](https://github.com/henrique-pettenuci/prober/compare/v1.5.4...v2.0.0) (2026-12-24)


### ⚠ BREAKING CHANGES

* Prometheus /metrics is removed. Metrics are exported via OTLP using standard OTEL_* environment variables such as OTEL_EXPORTER_OTLP_ENDPOINT and OTEL_SERVICE_NAME.

### Features

* migrate metrics to OpenTelemetry OTLP and remove /metrics ([#46](https://github.com/henrique-pettenuci/prober/issues/46)) ([a559ff9](https://github.com/henrique-pettenuci/prober/commit/a559ff901b147384fc4dd3999f990f7a889b6d6a))

## [1.5.4](https://github.com/henrique-pettenuci/prober/compare/v1.5.3...v1.5.4) (2026-12-24)


### Bug Fixes

* **deps:** bump github.com/klauspost/compress from 1.17.9 to 1.20.2 ([#42](https://github.com/henrique-pettenuci/prober/issues/42)) ([60f5f78](https://github.com/henrique-pettenuci/prober/commit/60f5f787f596505ae51aa4b8a4cda6d6ddd405a5))

## [1.5.3](https://github.com/henrique-pettenuci/prober/compare/v1.5.2...v1.5.3) (2026-07-24)


### Bug Fixes

* **deps:** bump golang.org/x/crypto from 0.51.0 to 0.52.0 ([#39](https://github.com/henrique-pettenuci/prober/issues/39)) ([147da39](https://github.com/henrique-pettenuci/prober/commit/147da398c9ae574334f1e219f4b79bd30fe8738b))
* **deps:** bump golang.org/x/net from 0.47.0 to 0.55.0 ([#38](https://github.com/henrique-pettenuci/prober/issues/38)) ([a78578e](https://github.com/henrique-pettenuci/prober/commit/a78578eb6a5bdade739d155a83b2d5786e7e1d1e))

## [1.5.2](https://github.com/henrique-pettenuci/prober/compare/v1.5.1...v1.5.2) (2026-01-27)


### Bug Fixes

* **deps:** bump golang.org/x/crypto from 0.36.0 to 0.45.0 ([#36](https://github.com/henrique-pettenuci/prober/issues/36)) ([add1e46](https://github.com/henrique-pettenuci/prober/commit/add1e46fa4d39d8ea7656287703c9905a135584e))

## [1.5.1](https://github.com/henrique-pettenuci/prober/compare/v1.5.0...v1.5.1) (2025-10-02)


### Bug Fixes

* avoid negative values on probe config ([f5094cd](https://github.com/henrique-pettenuci/prober/commit/f5094cdd41458a2014bdc9d84e59c81a1768c380))
* read environment variables config on application startup ([f5094cd](https://github.com/henrique-pettenuci/prober/commit/f5094cdd41458a2014bdc9d84e59c81a1768c380))

## [1.5.0](https://github.com/henrique-pettenuci/prober/compare/v1.4.4...v1.5.0) (2025-09-30)


### Features

* General improvements ([#31](https://github.com/henrique-pettenuci/prober/issues/31)) ([a066069](https://github.com/henrique-pettenuci/prober/commit/a0660690f4deb2aac3448b8b6f83f14a2b6d99d1))
* improve metrics handling ([a066069](https://github.com/henrique-pettenuci/prober/commit/a0660690f4deb2aac3448b8b6f83f14a2b6d99d1))


### Bug Fixes

* reduce interaction with env variables ([a066069](https://github.com/henrique-pettenuci/prober/commit/a0660690f4deb2aac3448b8b6f83f14a2b6d99d1))

## [1.4.4](https://github.com/henrique-pettenuci/prober/compare/v1.4.3...v1.4.4) (2025-04-17)


### Bug Fixes

* docker image and deployment sintax fixes ([#28](https://github.com/henrique-pettenuci/prober/issues/28)) ([2b28016](https://github.com/henrique-pettenuci/prober/commit/2b28016e042d9e464e607b7ae2be7bf804f6a5a1))

## [1.4.3](https://github.com/henrique-pettenuci/prober/compare/v1.4.2...v1.4.3) (2025-03-03)


### Bug Fixes

* Update release user ([#24](https://github.com/henrique-pettenuci/prober/issues/24)) ([8acc57f](https://github.com/henrique-pettenuci/prober/commit/8acc57f96b3d691f467a572f786f0a7783446016))

### [1.4.2](https://github.com/henrique-pettenuci/prober/compare/v1.4.1...v1.4.2) (2025-03-03)


### Bug Fixes

* improve deploy object ([#22](https://github.com/henrique-pettenuci/prober/issues/22)) ([e95dd06](https://github.com/henrique-pettenuci/prober/commit/e95dd060c1688d0e218d68fb5448d30af955008b))

### [1.4.1](https://github.com/henrique-pettenuci/prober/compare/v1.4.0...v1.4.1) (2025-03-03)


### Bug Fixes

* ci pipeline ([#19](https://github.com/henrique-pettenuci/prober/issues/19)) ([bb977a4](https://github.com/henrique-pettenuci/prober/commit/bb977a4ee9f7a3065faab30d5e58afbdc0ec0e15))

## [1.4.0](https://github.com/henrique-pettenuci/prober/compare/v1.3.1...v1.4.0) (2025-02-16)


### Features

* add metrics ([#17](https://github.com/henrique-pettenuci/prober/issues/17)) ([037d769](https://github.com/henrique-pettenuci/prober/commit/037d769f6be17c9852f61222001a5530a66f51f4))

### [1.3.1](https://github.com/henrique-pettenuci/prober/compare/v1.3.0...v1.3.1) (2024-12-19)


### Bug Fixes

* Code improvements and Security Fixes ([#15](https://github.com/henrique-pettenuci/prober/issues/15)) ([2490788](https://github.com/henrique-pettenuci/prober/commit/2490788394559cdaa214a11a600737fa1dd1a892))

## [1.3.0](https://github.com/henrique-pettenuci/prober/compare/v1.2.0...v1.3.0) (2024-12-17)


### Features

* Add new endpoint to handle Graceful Shutdown ([#13](https://github.com/henrique-pettenuci/prober/issues/13)) ([2755224](https://github.com/henrique-pettenuci/prober/commit/2755224a0a23b013f93cd9ea6185bc467f143de8))

## [1.2.0](https://github.com/henrique-pettenuci/prober/compare/v1.1.0...v1.2.0) (2024-11-12)


### Features

* Add graceful shutdown ([#11](https://github.com/henrique-pettenuci/prober/issues/11)) ([18205be](https://github.com/henrique-pettenuci/prober/commit/18205be032656dfa36e7e330cccba146ddf2ab34))
* Improve Kubernetes and Docker image configurations ([18205be](https://github.com/henrique-pettenuci/prober/commit/18205be032656dfa36e7e330cccba146ddf2ab34))

## [1.1.0](https://github.com/henrique-pettenuci/prober/compare/v1.0.0...v1.1.0) (2024-03-01)


### Features

* add first version ([#1](https://github.com/henrique-pettenuci/prober/issues/1)) ([7f73456](https://github.com/henrique-pettenuci/prober/commit/7f73456806062ddd73ef4687aa34a710c855dafc))

## 1.0.0 (2024-02-29)


### Features

* add first version ([#1](https://github.com/henrique-pettenuci/prober/issues/1)) ([7f73456](https://github.com/henrique-pettenuci/prober/commit/7f73456806062ddd73ef4687aa34a710c855dafc))
