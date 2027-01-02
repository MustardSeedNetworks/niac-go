# Changelog

All notable changes to NIAC will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.165.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.164.0...v0.165.0) (2027-01-02)


### ⚠ BREAKING CHANGES

* **support:** backups from earlier versions have no backup.json and cannot be restored. Make a new backup after the upgrade.
* **storage:** files from earlier versions have no number. A new run history begins, and the old one is kept beside it. No API token from an earlier token file works; move the file away and make new tokens. Alert settings and captured device profiles have to be made again. GET /api/v1/scenario/profiles returns an object with `profiles` and `unread`.
* **services:** a port that a scenario does not name is closed.
* **dhcpv6:** `sntp_servers_v6`, `ntp_servers_v6`, `sip_servers_v6` and `sip_domains_v6` under `dhcp` are gone. Nothing read them; `dhcpv6` has the settings that work.

### Features

* **cli:** say why the service stopped ([#3930](https://github.com/MustardSeedNetworks/niac-go/issues/3930)) ([0edf16e](https://github.com/MustardSeedNetworks/niac-go/commit/0edf16e2dc3a1e467af5a23a1542739e3998d330))
* **daemon:** report that saved simulations are starting ([#3917](https://github.com/MustardSeedNetworks/niac-go/issues/3917)) ([cf246bd](https://github.com/MustardSeedNetworks/niac-go/commit/cf246bde8b53b5e0d3a341971dc69a8ca7fdb1fc))
* **http:** serve web pages on TCP connections over IPv4 and IPv6 ([#3946](https://github.com/MustardSeedNetworks/niac-go/issues/3946)) ([ab72413](https://github.com/MustardSeedNetworks/niac-go/commit/ab724135e3568cc146d5ac43030aa9dd7bb37549))
* **i18n:** word config validator findings in the page's language ([#3940](https://github.com/MustardSeedNetworks/niac-go/issues/3940)) ([cc272ed](https://github.com/MustardSeedNetworks/niac-go/commit/cc272ed5a36fc7f0d0542481ce58354e270977ca))
* **i18n:** word draft and profile findings in the page's language ([#3939](https://github.com/MustardSeedNetworks/niac-go/issues/3939)) ([bdcb5c9](https://github.com/MustardSeedNetworks/niac-go/commit/bdcb5c926fc60f4e522cb7dc52c8c717383f8cb4))
* **i18n:** word the findings under a refusal in the page's language ([#3938](https://github.com/MustardSeedNetworks/niac-go/issues/3938)) ([7b85fde](https://github.com/MustardSeedNetworks/niac-go/commit/7b85fde005845fd8f4692d889392702b8e734a18))
* **i18n:** word the network compiler's findings in the page's language ([#3949](https://github.com/MustardSeedNetworks/niac-go/issues/3949)) ([32b3235](https://github.com/MustardSeedNetworks/niac-go/commit/32b3235da34c4cee6488bc8d52f8a93b3685304c))
* **i18n:** word the refusals about walks, captures and faults ([#3918](https://github.com/MustardSeedNetworks/niac-go/issues/3918)) ([37c78c3](https://github.com/MustardSeedNetworks/niac-go/commit/37c78c34f6f01b15651487de715975044e804ab6))
* **i18n:** word what a configuration file gets wrong in the page's language ([#3952](https://github.com/MustardSeedNetworks/niac-go/issues/3952)) ([28126b5](https://github.com/MustardSeedNetworks/niac-go/commit/28126b526d1191f49fe51492de65047fa117d5a8))
* **services:** answer HTTPS and IPP as the real device does ([#3951](https://github.com/MustardSeedNetworks/niac-go/issues/3951)) ([6d2c19f](https://github.com/MustardSeedNetworks/niac-go/commit/6d2c19f6fcf18971d802052f15b4cc4b784effbc))
* **services:** refuse database logins as the real servers do ([#3957](https://github.com/MustardSeedNetworks/niac-go/issues/3957)) ([d7dc9f8](https://github.com/MustardSeedNetworks/niac-go/commit/d7dc9f82114da292ffbc9884e0a00d5ce1d9973b))
* **storage:** refuse files of a later version and leave them as they are ([#3955](https://github.com/MustardSeedNetworks/niac-go/issues/3955)) ([8758207](https://github.com/MustardSeedNetworks/niac-go/commit/8758207fbf5dda4f601f7f0d1abc7b6b25dfd3f6))
* **support:** number backups and check the number before a restore ([#3958](https://github.com/MustardSeedNetworks/niac-go/issues/3958)) ([b78bb7c](https://github.com/MustardSeedNetworks/niac-go/commit/b78bb7c1e510d5f9ceb0c9cf9d69c2c4f2f16424))


### Bug Fixes

* **config:** recognize the service's data directory however it is written ([#3936](https://github.com/MustardSeedNetworks/niac-go/issues/3936)) ([2f1d220](https://github.com/MustardSeedNetworks/niac-go/commit/2f1d220f04287964f200bb70497e2a0d41327a34))
* **daemon:** settle the files of simulations that no longer exist ([#3960](https://github.com/MustardSeedNetworks/niac-go/issues/3960)) ([eea0e2c](https://github.com/MustardSeedNetworks/niac-go/commit/eea0e2c056d36ffb7f1914ff38610594f6cf78e0))
* **deps:** update frontend dependencies ([#3631](https://github.com/MustardSeedNetworks/niac-go/issues/3631)) ([b1941af](https://github.com/MustardSeedNetworks/niac-go/commit/b1941af29b1570f3c17825766c1eb10419e7e159))
* **deps:** update module golang.org/x/crypto to v0.62.0 ([#3969](https://github.com/MustardSeedNetworks/niac-go/issues/3969)) ([0ab3c96](https://github.com/MustardSeedNetworks/niac-go/commit/0ab3c96aa38e737b3205930bda403932cc6aaebb))
* **dhcpv6:** fit the forms, the API and the guide to the server ([#3921](https://github.com/MustardSeedNetworks/niac-go/issues/3921)) ([6b95dff](https://github.com/MustardSeedNetworks/niac-go/commit/6b95dffa0dcdcfe574ad6c4931e559fb0c224a89))
* **macos:** install the app at the package's version ([#3928](https://github.com/MustardSeedNetworks/niac-go/issues/3928)) ([85e39d9](https://github.com/MustardSeedNetworks/niac-go/commit/85e39d9fdc81e4c73539c8dcdda54c6e5080f12c))
* **release:** install the content package where rpm asks for signatures ([#3933](https://github.com/MustardSeedNetworks/niac-go/issues/3933)) ([a55e1ca](https://github.com/MustardSeedNetworks/niac-go/commit/a55e1ca44d29e4a6f2acf65b694b56234e73162d))
* **services:** open only the ports a device names ([#3942](https://github.com/MustardSeedNetworks/niac-go/issues/3942)) ([a841ad9](https://github.com/MustardSeedNetworks/niac-go/commit/a841ad99739cba5e356bb41b1c48c60fe429e4e5))


### Code Refactoring

* **daemon:** keep the end of the log with roots ([#3948](https://github.com/MustardSeedNetworks/niac-go/issues/3948)) ([cbadeb0](https://github.com/MustardSeedNetworks/niac-go/commit/cbadeb01b9ad708aeb256065e9240153f5d04a86))


### Tests

* notice a Go test that skips itself in every job ([#3954](https://github.com/MustardSeedNetworks/niac-go/issues/3954)) ([2b11f09](https://github.com/MustardSeedNetworks/niac-go/commit/2b11f09961a36096e05e5c2b0a1e0d09347e93d4))
* run the tests that no CI job ran, or drop them ([#3937](https://github.com/MustardSeedNetworks/niac-go/issues/3937)) ([a16ad51](https://github.com/MustardSeedNetworks/niac-go/commit/a16ad516bebfe9da18457c17560d56857b85fe5c))


### Miscellaneous

* **deps:** lock file maintenance ([#3972](https://github.com/MustardSeedNetworks/niac-go/issues/3972)) ([16e3a59](https://github.com/MustardSeedNetworks/niac-go/commit/16e3a5984d986b012fb25a3c9dc8644f7ba5f753))
* **deps:** update dependency minimatch to v11.0.25 [security] ([#3978](https://github.com/MustardSeedNetworks/niac-go/issues/3978)) ([d300275](https://github.com/MustardSeedNetworks/niac-go/commit/d3002752b6013689eb2fa71f5b173087174c8f27))
* **deps:** update markdownlint to v0.25.0 ([#3968](https://github.com/MustardSeedNetworks/niac-go/issues/3968)) ([2aa84db](https://github.com/MustardSeedNetworks/niac-go/commit/2aa84db577f36b25cf940cd4cc3b719ae8a45dca))
* **deps:** update mustardseednetworks/.github action to v3.1.0 ([#3785](https://github.com/MustardSeedNetworks/niac-go/issues/3785)) ([9dd314b](https://github.com/MustardSeedNetworks/niac-go/commit/9dd314b65c45256035035dd594ddc96fb563e387))
* **deps:** update node.js to v26.15.1 ([#3966](https://github.com/MustardSeedNetworks/niac-go/issues/3966)) ([6bd374f](https://github.com/MustardSeedNetworks/niac-go/commit/6bd374f31ff63b1d9ffa91238951d440c71b749e))
* name the test helpers as the reachability check expects ([#3944](https://github.com/MustardSeedNetworks/niac-go/issues/3944)) ([4873562](https://github.com/MustardSeedNetworks/niac-go/commit/4873562e73efa875e5da8f43a484a2f8cab8ee17))

## [0.164.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.163.0...v0.164.0) (2026-12-27)


### ⚠ BREAKING CHANGES

* **api:** device requests take `rawYaml`; every other field is refused.
* **config:** such a scenario no longer loads; the error names the device and the interface that is there twice.
* **update:** start an update only if it can be undone, and take roots 0.80.0 ([#3892](https://github.com/MustardSeedNetworks/niac-go/issues/3892))
* drop code that only serves files and settings of earlier versions ([#3867](https://github.com/MustardSeedNetworks/niac-go/issues/3867))
* **update:** keep the service on its own data directory and take roots 0.79.0 ([#3856](https://github.com/MustardSeedNetworks/niac-go/issues/3856))

### Features

* **dot1x:** accept 802.1X and RADIUS settings, without effect yet ([#3876](https://github.com/MustardSeedNetworks/niac-go/issues/3876)) ([abb774e](https://github.com/MustardSeedNetworks/niac-go/commit/abb774ef39d806e28c11e17741287b8e1338e9cf))
* export device traffic as sFlow version 5 ([#3872](https://github.com/MustardSeedNetworks/niac-go/issues/3872)) ([9faf88b](https://github.com/MustardSeedNetworks/niac-go/commit/9faf88bd2d22240c880d078334861854c4cd95f3))
* **i18n:** say refusals in the language of the page ([#3909](https://github.com/MustardSeedNetworks/niac-go/issues/3909)) ([61d1cb0](https://github.com/MustardSeedNetworks/niac-go/commit/61d1cb0fec7c0f0dd8e04f0a993f9c5f60a2c571))
* **i18n:** word the library's refusals in the language of the page ([#3913](https://github.com/MustardSeedNetworks/niac-go/issues/3913)) ([dd941f5](https://github.com/MustardSeedNetworks/niac-go/commit/dd941f5b3171bdaa9c04053de9180c887c281ce6))
* **ui:** say after setup which API tokens still work ([#3874](https://github.com/MustardSeedNetworks/niac-go/issues/3874)) ([201b638](https://github.com/MustardSeedNetworks/niac-go/commit/201b6389b6c3d067dde3fb87ae2e9bd6797df8ab))
* **ui:** use the shared rail and phone menu ([#3898](https://github.com/MustardSeedNetworks/niac-go/issues/3898)) ([ed3eb98](https://github.com/MustardSeedNetworks/niac-go/commit/ed3eb98d1f83fd53891021babe9d96fccf2ee051))
* **update:** keep the service on its own data directory and take roots 0.79.0 ([#3856](https://github.com/MustardSeedNetworks/niac-go/issues/3856)) ([6822bcb](https://github.com/MustardSeedNetworks/niac-go/commit/6822bcbf7de8ec139c991b12aa3bf44c694c50e4))
* **update:** show which update was undone, why, and what comes next ([#3864](https://github.com/MustardSeedNetworks/niac-go/issues/3864)) ([3adbbe3](https://github.com/MustardSeedNetworks/niac-go/commit/3adbbe39a00f94c5ebbdcce8ae577b4b54dee907))
* **update:** start an update only if it can be undone, and take roots 0.80.0 ([#3892](https://github.com/MustardSeedNetworks/niac-go/issues/3892)) ([8ac9551](https://github.com/MustardSeedNetworks/niac-go/commit/8ac95512279dd46cafee6f00291af2860541a45d))
* **wifi:** put a 6 GHz radio on the air for scanners ([#3878](https://github.com/MustardSeedNetworks/niac-go/issues/3878)) ([4a150c0](https://github.com/MustardSeedNetworks/niac-go/commit/4a150c0793208de1cc7d0eab0a7c85b91f8fb2b6))


### Bug Fixes

* **api:** save a device in one form ([#3905](https://github.com/MustardSeedNetworks/niac-go/issues/3905)) ([b205172](https://github.com/MustardSeedNetworks/niac-go/commit/b205172eb68aa5c749400e8ff7216b9d9c0bda9a))
* **ci:** try the commit check's downloads again ([#3868](https://github.com/MustardSeedNetworks/niac-go/issues/3868)) ([3d41379](https://github.com/MustardSeedNetworks/niac-go/commit/3d41379b5ab6b643ea0157357d324fc727dde67b))
* **config:** refuse two interfaces of one name ([#3905](https://github.com/MustardSeedNetworks/niac-go/issues/3905)) ([b205172](https://github.com/MustardSeedNetworks/niac-go/commit/b205172eb68aa5c749400e8ff7216b9d9c0bda9a))
* **daemon:** answer and stop in time while the disk is slow ([#3869](https://github.com/MustardSeedNetworks/niac-go/issues/3869)) ([0e54451](https://github.com/MustardSeedNetworks/niac-go/commit/0e54451898f1689389db576cd6d220a786dda4f1))
* **daemon:** read router discovery from Windows, not from netsh text ([#3853](https://github.com/MustardSeedNetworks/niac-go/issues/3853)) ([67f5bf4](https://github.com/MustardSeedNetworks/niac-go/commit/67f5bf40730f1bb7b7d005b5f09c0d075e8bd0b7))
* **daemon:** start nothing between the saved sessions ([#3894](https://github.com/MustardSeedNetworks/niac-go/issues/3894)) ([0ba32d7](https://github.com/MustardSeedNetworks/niac-go/commit/0ba32d7d6c002a69e852fd70b09ff4b186ce4621))
* **dhcpv6:** answer clients ([#3897](https://github.com/MustardSeedNetworks/niac-go/issues/3897)) ([f674094](https://github.com/MustardSeedNetworks/niac-go/commit/f674094968fb2be608628a39697b6a13755e3ad2))
* **discovery:** answer queries sent to everyone ([#3901](https://github.com/MustardSeedNetworks/niac-go/issues/3901)) ([527e344](https://github.com/MustardSeedNetworks/niac-go/commit/527e34436ae909e14910e70cea8c3b1881ce0c82))
* **discovery:** send and read EDP and FDP fields as switches do ([#3903](https://github.com/MustardSeedNetworks/niac-go/issues/3903)) ([93568c8](https://github.com/MustardSeedNetworks/niac-go/commit/93568c8aed04e041c89f159f4bea7ccddc1236bf))
* **help:** name only commands and options that exist ([#3882](https://github.com/MustardSeedNetworks/niac-go/issues/3882)) ([cd4a65c](https://github.com/MustardSeedNetworks/niac-go/commit/cd4a65c1c6431b085a0613b876ade5f93e109984))
* **help:** name only settings that exist ([#3888](https://github.com/MustardSeedNetworks/niac-go/issues/3888)) ([8711a7d](https://github.com/MustardSeedNetworks/niac-go/commit/8711a7d806e5353725bb66c4758ad6740fa1c623))
* **protocols:** count unfinished Wi-Fi datagrams per hardware address ([#3858](https://github.com/MustardSeedNetworks/niac-go/issues/3858)) ([f955028](https://github.com/MustardSeedNetworks/niac-go/commit/f9550286d7a3ed97578fbd30eb19705e3a26e554))
* **release:** leave the service as the operator had it after an upgrade ([#3862](https://github.com/MustardSeedNetworks/niac-go/issues/3862)) ([b2445ec](https://github.com/MustardSeedNetworks/niac-go/commit/b2445ececebd1e466317cdb30e6988b62f597c12))
* **simulation:** use a scenario's only attachment without being told ([#3886](https://github.com/MustardSeedNetworks/niac-go/issues/3886)) ([b571f04](https://github.com/MustardSeedNetworks/niac-go/commit/b571f048ff952b994068c3a457bdd85438f1e3e4))
* **snmp:** make every agent of a device when it is loaded ([#3907](https://github.com/MustardSeedNetworks/niac-go/issues/3907)) ([ddb2173](https://github.com/MustardSeedNetworks/niac-go/commit/ddb217334e27cf12799c49f6a152f159d1391bba))
* **snmp:** read the names in SNMP walks and say which rows are left out ([#3884](https://github.com/MustardSeedNetworks/niac-go/issues/3884)) ([5fadd53](https://github.com/MustardSeedNetworks/niac-go/commit/5fadd53ae7ee50876553f4f33f6e9c08d9de0f7e))
* **stp:** send the version that is set and keep priority 0 ([#3890](https://github.com/MustardSeedNetworks/niac-go/issues/3890)) ([750573a](https://github.com/MustardSeedNetworks/niac-go/commit/750573a0f56b104671279fc899ce1935c5d8fb4d))
* **ui:** keep what is typed until it is saved or discarded ([#3912](https://github.com/MustardSeedNetworks/niac-go/issues/3912)) ([6996506](https://github.com/MustardSeedNetworks/niac-go/commit/699650668cb7f3a7cb1db14c74d5675b5e431ce4))
* **ui:** show the app switcher on the first visit ([#3926](https://github.com/MustardSeedNetworks/niac-go/issues/3926)) ([5236d59](https://github.com/MustardSeedNetworks/niac-go/commit/5236d5935871aa10dfa4324b94b16d847d39a902))
* **update:** show an update that waits as waiting ([#3923](https://github.com/MustardSeedNetworks/niac-go/issues/3923)) ([16606e4](https://github.com/MustardSeedNetworks/niac-go/commit/16606e4bc7aab621e785712d5b93b5d7b374ec53))


### Code Refactoring

* drop code that only serves files and settings of earlier versions ([#3867](https://github.com/MustardSeedNetworks/niac-go/issues/3867)) ([7699e4d](https://github.com/MustardSeedNetworks/niac-go/commit/7699e4dfc8b9d9bb5b0e29afa388e45fcbdbef2b))


### Tests

* run the tests that need a real interface in CI ([#3915](https://github.com/MustardSeedNetworks/niac-go/issues/3915)) ([dd10618](https://github.com/MustardSeedNetworks/niac-go/commit/dd10618c141d022b4c4effee30253dc31ef33801))


### Continuous Integration

* cancel merge queue runs that a newer attempt has overtaken ([#3860](https://github.com/MustardSeedNetworks/niac-go/issues/3860)) ([7bf0e4f](https://github.com/MustardSeedNetworks/niac-go/commit/7bf0e4ff9143d2a1eff12f9f2d7428004e8bb858))
* compare every recorded walk with what NIAC serves, every night ([#3880](https://github.com/MustardSeedNetworks/niac-go/issues/3880)) ([541e660](https://github.com/MustardSeedNetworks/niac-go/commit/541e660a38efa99307ddfc2f3023960b1260f5e7))
* run the full suite every night and hold releases on a red one ([#3875](https://github.com/MustardSeedNetworks/niac-go/issues/3875)) ([666b177](https://github.com/MustardSeedNetworks/niac-go/commit/666b1775c0211ead36b4c2c3fd6ddca68dcc44d9))

## [0.163.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.162.0...v0.163.0) (2026-12-26)


### ⚠ BREAKING CHANGES

* **storage:** if NIAC_LIBRARY_ROOT ends in a slash, the data directory is now the library's parent, as documented. Move everything except the five folders there before the start.
* **snmp:** Scenarios with their own traffic phases show different load numbers than before, because a phase now replaces the baseline instead of adding to it.
* **api:** GET /api/v1/support-bundle and /api/v1/stream/logs need an admin-scoped token.

### Features

* **auth:** check the caller next to each change ([#3809](https://github.com/MustardSeedNetworks/niac-go/issues/3809)) ([3564294](https://github.com/MustardSeedNetworks/niac-go/commit/35642949d45a4eb225a8ff976f6fb34e5bec42b6))
* **auth:** say which API tokens still work after a password recovery ([#3821](https://github.com/MustardSeedNetworks/niac-go/issues/3821)) ([8dc570c](https://github.com/MustardSeedNetworks/niac-go/commit/8dc570c77e8859ee1f1ed5147d57876f2662b8e0))
* export device traffic as NetFlow v9 and IPFIX ([#3835](https://github.com/MustardSeedNetworks/niac-go/issues/3835)) ([74e0662](https://github.com/MustardSeedNetworks/niac-go/commit/74e0662d10215cc9b5ee78779309f0f26956bdf4))
* **update:** roll the last update back from settings ([#3833](https://github.com/MustardSeedNetworks/niac-go/issues/3833)) ([fcc4ac3](https://github.com/MustardSeedNetworks/niac-go/commit/fcc4ac3aef16b283ef20da6049c3aac779c31678))
* **wifi:** carry the traffic of real clients into the simulation ([#3845](https://github.com/MustardSeedNetworks/niac-go/issues/3845)) ([5bd47c7](https://github.com/MustardSeedNetworks/niac-go/commit/5bd47c76bb1d0e9ad17091797f9d589d03c51d4a))
* **wifi:** let real clients join an open simulated access point ([#3843](https://github.com/MustardSeedNetworks/niac-go/issues/3843)) ([c72b7cf](https://github.com/MustardSeedNetworks/niac-go/commit/c72b7cfb9f29fd2bf586f2f75208650f57ba3f56))
* **wifi:** put authored access points on the air through a host adapter ([#3841](https://github.com/MustardSeedNetworks/niac-go/issues/3841)) ([57bc56b](https://github.com/MustardSeedNetworks/niac-go/commit/57bc56b47943ad60b8433c1138f1ebb748d92614))


### Bug Fixes

* **api:** keep the service log for administrators ([#3813](https://github.com/MustardSeedNetworks/niac-go/issues/3813)) ([2a8f3ca](https://github.com/MustardSeedNetworks/niac-go/commit/2a8f3cac895147ea426418fee1b35befe07b45bd))
* **clients:** bound the list of attached clients ([#3837](https://github.com/MustardSeedNetworks/niac-go/issues/3837)) ([a1d0428](https://github.com/MustardSeedNetworks/niac-go/commit/a1d042861d8cb0b7ebd2d98d8c8c12f295c10607))
* **cli:** refuse a one-shot run as root on the service's data ([#3825](https://github.com/MustardSeedNetworks/niac-go/issues/3825)) ([30b6d54](https://github.com/MustardSeedNetworks/niac-go/commit/30b6d54809791ac80595602c8dff4afe792a0adf))
* **cli:** run commands on NIAC's data as the account that owns it ([#3819](https://github.com/MustardSeedNetworks/niac-go/issues/3819)) ([df2002e](https://github.com/MustardSeedNetworks/niac-go/commit/df2002ef7544cb6ce11c00c45aa0058e0497eaf6))
* **discovery:** remove a neighbor that leaves and bound the list ([#3839](https://github.com/MustardSeedNetworks/niac-go/issues/3839)) ([05d3a05](https://github.com/MustardSeedNetworks/niac-go/commit/05d3a05a9ba67f6165de2be6b6ec508e331e410d))
* **library:** keep every original when saved scenarios are upgraded ([#3847](https://github.com/MustardSeedNetworks/niac-go/issues/3847)) ([777fc2e](https://github.com/MustardSeedNetworks/niac-go/commit/777fc2e86fd4342b527e6f49fe4495a097fe6c76))
* **logging:** write color codes only to a terminal and name the line that failed ([#3807](https://github.com/MustardSeedNetworks/niac-go/issues/3807)) ([df35d36](https://github.com/MustardSeedNetworks/niac-go/commit/df35d36ebbb1684caa480832ea43702730f81c0c))
* **protocols:** limit the unfinished datagrams of wired clients ([#3849](https://github.com/MustardSeedNetworks/niac-go/issues/3849)) ([a550611](https://github.com/MustardSeedNetworks/niac-go/commit/a5506119d6394914770bb9c09997bcf8befdfd42))
* **setup:** clear the setup code before the account is made ([#3816](https://github.com/MustardSeedNetworks/niac-go/issues/3816)) ([55835a2](https://github.com/MustardSeedNetworks/niac-go/commit/55835a2b7ba7c8f5545764f4e64a91bbf3224963))
* **snmp:** count a phase's load like real traffic ([#3832](https://github.com/MustardSeedNetworks/niac-go/issues/3832)) ([37b90ad](https://github.com/MustardSeedNetworks/niac-go/commit/37b90ad3f42d3ac373fb4a59ce4eebc922f9ad4e)), closes [#3829](https://github.com/MustardSeedNetworks/niac-go/issues/3829)
* **storage:** back up and restore only the library's own folders ([#3836](https://github.com/MustardSeedNetworks/niac-go/issues/3836)) ([58e7130](https://github.com/MustardSeedNetworks/niac-go/commit/58e71307168aae2ff4fa6dbbd19edfd178b0f0c0))
* **storage:** name a run history that cannot be read instead of ending ([#3823](https://github.com/MustardSeedNetworks/niac-go/issues/3823)) ([6b8bc39](https://github.com/MustardSeedNetworks/niac-go/commit/6b8bc39ba9f45e93b568095e0298c51ec31e780c))
* **support:** say which file a support bundle could not read ([#3815](https://github.com/MustardSeedNetworks/niac-go/issues/3815)) ([f1ace03](https://github.com/MustardSeedNetworks/niac-go/commit/f1ace03392712b7450bfa010cda05e8d998a2e17))
* **ui:** sign out also when another tab renewed the session ([#3831](https://github.com/MustardSeedNetworks/niac-go/issues/3831)) ([59d3486](https://github.com/MustardSeedNetworks/niac-go/commit/59d348624fecb800415c7a541b4ac43e77f3bea1))
* **update:** go back a version when the token file is a link ([#3826](https://github.com/MustardSeedNetworks/niac-go/issues/3826)) ([3871d53](https://github.com/MustardSeedNetworks/niac-go/commit/3871d53a045ba796615c8eb4102ded56973d5168))


### Tests

* **e2e:** let the page itself reload during a renewal ([#3818](https://github.com/MustardSeedNetworks/niac-go/issues/3818)) ([faf3015](https://github.com/MustardSeedNetworks/niac-go/commit/faf3015cb38b6e414897332f23eab45a3118c431))
* **ui:** load one jsdom per worker ([#3811](https://github.com/MustardSeedNetworks/niac-go/issues/3811)) ([d280bc2](https://github.com/MustardSeedNetworks/niac-go/commit/d280bc272ae3546c7bfeb5c8207c7ab6a02ca6f8))


### Continuous Integration

* move to .github 1.41.0 and split the Windows installer check ([#3851](https://github.com/MustardSeedNetworks/niac-go/issues/3851)) ([bea6c71](https://github.com/MustardSeedNetworks/niac-go/commit/bea6c71f0fb385abe5106eeaba083274ecb1581f))

## [0.162.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.161.0...v0.162.0) (2026-12-25)


### ⚠ BREAKING CHANGES

* **auth:** drop the token file format from before 0.160.0 ([#3794](https://github.com/MustardSeedNetworks/niac-go/issues/3794))

### Bug Fixes

* **deps:** update roots to v0.77.0 ([#3801](https://github.com/MustardSeedNetworks/niac-go/issues/3801)) ([4d87d19](https://github.com/MustardSeedNetworks/niac-go/commit/4d87d1943df17bf20768553577c1aad1cdd8a095))
* **packaging:** refuse removal while an update is unfinished ([#3805](https://github.com/MustardSeedNetworks/niac-go/issues/3805)) ([47c717e](https://github.com/MustardSeedNetworks/niac-go/commit/47c717e7450124c39ce095df470544a3b6add03a))
* **ui:** put the last headings on the shared scale and drop the accepted lists ([#3804](https://github.com/MustardSeedNetworks/niac-go/issues/3804)) ([a218a40](https://github.com/MustardSeedNetworks/niac-go/commit/a218a40f210650d93ae42d9bb276d0bd54c9932c))
* **update:** keep the windows service's data in its data directory ([#3803](https://github.com/MustardSeedNetworks/niac-go/issues/3803)) ([99e8f93](https://github.com/MustardSeedNetworks/niac-go/commit/99e8f931c5d6d99270d12bbc2ddf82a28571ad2b))


### Code Refactoring

* **auth:** drop the token file format from before 0.160.0 ([#3794](https://github.com/MustardSeedNetworks/niac-go/issues/3794)) ([d904969](https://github.com/MustardSeedNetworks/niac-go/commit/d9049691234ad054cbf3b1612936ad4a1bf34ecf))


### Tests

* **e2e:** follow a session another tab renewed, and renew before an account action ([#3799](https://github.com/MustardSeedNetworks/niac-go/issues/3799)) ([edb248b](https://github.com/MustardSeedNetworks/niac-go/commit/edb248b80b5c24ea0d549031f1193f45d1db4344))


### Continuous Integration

* **release:** publish only what passed the acceptance run ([#3802](https://github.com/MustardSeedNetworks/niac-go/issues/3802)) ([7d3087d](https://github.com/MustardSeedNetworks/niac-go/commit/7d3087d11a4c2f75d1470e13c7580e41d98528ac))

## [0.161.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.160.0...v0.161.0) (2026-12-23)


### Features

* **ui:** say whether every copy worked, and tighten the screenshot check ([#3787](https://github.com/MustardSeedNetworks/niac-go/issues/3787)) ([855f48d](https://github.com/MustardSeedNetworks/niac-go/commit/855f48dac020a1bea94a9f88360b6cb3e38f93e5))


### Bug Fixes

* **cli:** use the installed service's library, not the one in root's home ([#3792](https://github.com/MustardSeedNetworks/niac-go/issues/3792)) ([699c102](https://github.com/MustardSeedNetworks/niac-go/commit/699c10267239e7d2b1e40bc31231c3c8830fac01))
* **tls:** make the certificate firefox accepts, and finish cut-off updates ([#3786](https://github.com/MustardSeedNetworks/niac-go/issues/3786)) ([21eb471](https://github.com/MustardSeedNetworks/niac-go/commit/21eb47149afaf02a5b96a79f70f1b60cbd52e50d))
* **update:** keep access changes when an update is taken back ([#3791](https://github.com/MustardSeedNetworks/niac-go/issues/3791)) ([69a3e04](https://github.com/MustardSeedNetworks/niac-go/commit/69a3e04d927e9bee5863107c50eb3768a288b555))

## [0.160.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.159.0...v0.160.0) (2026-12-23)


### ⚠ BREAKING CHANGES

* **auth:** tokens in an existing token file are not accepted until they are converted with niac token hash --save. docs/BREAKING_CHANGES.md has the command.

### Features

* **auth:** keep API tokens as digests and manage them with niac token ([#3780](https://github.com/MustardSeedNetworks/niac-go/issues/3780)) ([077c01b](https://github.com/MustardSeedNetworks/niac-go/commit/077c01b48dd5046fb7cee2d36b9d6c66bd9c3d9f))
* **auth:** log factor and password changes with roots authlog ([#3668](https://github.com/MustardSeedNetworks/niac-go/issues/3668)) ([3f33dee](https://github.com/MustardSeedNetworks/niac-go/commit/3f33dee74746a326a3be629ee1139bb06754f232))
* **auth:** reset a forgotten password with a passkey ([#3735](https://github.com/MustardSeedNetworks/niac-go/issues/3735)) ([7acae38](https://github.com/MustardSeedNetworks/niac-go/commit/7acae38bf180cdfb15a83eab6ae0cb84e52b6e84))
* **ui:** move niac onto the shared controls and scale (UI-C-NIAC-2) ([#3722](https://github.com/MustardSeedNetworks/niac-go/issues/3722)) ([dc2f8b7](https://github.com/MustardSeedNetworks/niac-go/commit/dc2f8b7c34db1c6b4e6f9b33274bcb4132c62235))


### Bug Fixes

* **api:** leave credentials out of what read-only tokens read ([#3765](https://github.com/MustardSeedNetworks/niac-go/issues/3765)) ([780cf76](https://github.com/MustardSeedNetworks/niac-go/commit/780cf76d2d4147470ce71124484c78b6396e33b0))
* **api:** refuse a device save made from an old copy ([#3782](https://github.com/MustardSeedNetworks/niac-go/issues/3782)) ([3175c13](https://github.com/MustardSeedNetworks/niac-go/commit/3175c13f0f99da4a162d5cd3ea6a8fd1b7462108))
* **api:** refuse a save made from an old configuration or alert policy ([#3748](https://github.com/MustardSeedNetworks/niac-go/issues/3748)) ([38a4db8](https://github.com/MustardSeedNetworks/niac-go/commit/38a4db8541f9c23d6e257b5edc38c74ad2d4076d))
* **auth:** keep the session across reloads, tabs and a busy daemon ([#3754](https://github.com/MustardSeedNetworks/niac-go/issues/3754)) ([7539d7f](https://github.com/MustardSeedNetworks/niac-go/commit/7539d7f69ffd59de6127c7424c29e6916b03252a)), closes [#3755](https://github.com/MustardSeedNetworks/niac-go/issues/3755) [#3759](https://github.com/MustardSeedNetworks/niac-go/issues/3759)
* **cli:** write the mapping and capture files as private files ([#3743](https://github.com/MustardSeedNetworks/niac-go/issues/3743)) ([0226df3](https://github.com/MustardSeedNetworks/niac-go/commit/0226df3ddb5653ef96668c4ab9b52452033b4c1c))
* **config:** make scenario settings that did nothing take effect ([#3781](https://github.com/MustardSeedNetworks/niac-go/issues/3781)) ([8158649](https://github.com/MustardSeedNetworks/niac-go/commit/815864989e0eb2688c4a3c4d3ab9d2ba4fa58363))
* **daemon:** keep an approval change the file watcher races with ([#3736](https://github.com/MustardSeedNetworks/niac-go/issues/3736)) ([cab07e6](https://github.com/MustardSeedNetworks/niac-go/commit/cab07e6a9fac03f810f7940e82fff7595039bc9c))
* **install:** keep data on removal, uninstall on macOS, trust the service's own certificate ([#3776](https://github.com/MustardSeedNetworks/niac-go/issues/3776)) ([c856644](https://github.com/MustardSeedNetworks/niac-go/commit/c85664493c51c18761e1298a2a5eba619b632af3))
* **library:** end generated starter walks with one newline ([#3729](https://github.com/MustardSeedNetworks/niac-go/issues/3729)) ([2be34c9](https://github.com/MustardSeedNetworks/niac-go/commit/2be34c93d7f2acac1dfe141e0d157b845dcdebea))
* **macos:** put the niac command on the PATH ([#3756](https://github.com/MustardSeedNetworks/niac-go/issues/3756)) ([dc9cb2c](https://github.com/MustardSeedNetworks/niac-go/commit/dc9cb2c068cf4fe9aad732931f8a289905165dfb))
* **service:** start after an administrator's commands in any shell ([#3740](https://github.com/MustardSeedNetworks/niac-go/issues/3740)) ([e0dd257](https://github.com/MustardSeedNetworks/niac-go/commit/e0dd257eb0fdecd4e68657c742df0348d4473365))
* **ui:** keep quick-start Start on a phone screen; adopt shared pieces ([#3751](https://github.com/MustardSeedNetworks/niac-go/issues/3751)) ([79d3592](https://github.com/MustardSeedNetworks/niac-go/commit/79d35927fb1f6c1e2cb31a908827412925b19048)), closes [#3749](https://github.com/MustardSeedNetworks/niac-go/issues/3749)
* **update:** bring the niac-content package along with an update ([#3761](https://github.com/MustardSeedNetworks/niac-go/issues/3761)) ([ea3f056](https://github.com/MustardSeedNetworks/niac-go/commit/ea3f056b810704b812c3a39cde2841cdf4b7c329))
* **update:** install the release's MSI on Windows (D-NIAC-107) ([#3737](https://github.com/MustardSeedNetworks/niac-go/issues/3737)) ([bdf7ec7](https://github.com/MustardSeedNetworks/niac-go/commit/bdf7ec7e898cdcc9da2e78b3b1072a86b9f1a331)), closes [#3551](https://github.com/MustardSeedNetworks/niac-go/issues/3551)
* **windows:** keep a log file when NIAC runs as a service ([#3732](https://github.com/MustardSeedNetworks/niac-go/issues/3732)) ([5500984](https://github.com/MustardSeedNetworks/niac-go/commit/5500984981ba7203b452716f3906b3975cf046eb))


### Code Refactoring

* run install-ca on the shared truststore command ([#3750](https://github.com/MustardSeedNetworks/niac-go/issues/3750)) ([1dc2990](https://github.com/MustardSeedNetworks/niac-go/commit/1dc2990dd26ddcbafcc51c690f13b961a37d280c))
* **update:** run the update verb on the roots CLI runner ([#3733](https://github.com/MustardSeedNetworks/niac-go/issues/3733)) ([b28b09e](https://github.com/MustardSeedNetworks/niac-go/commit/b28b09ec18c0478deb62513c6c376e219bfbd954))


### Tests

* **api:** run the slow-response tests on a fake clock ([#3779](https://github.com/MustardSeedNetworks/niac-go/issues/3779)) ([b05de16](https://github.com/MustardSeedNetworks/niac-go/commit/b05de1626d2a71ed92d2195c15837d5990313ea1))
* **e2e:** cover lockout, session end, password change and host reset ([#3764](https://github.com/MustardSeedNetworks/niac-go/issues/3764)) ([4848c1d](https://github.com/MustardSeedNetworks/niac-go/commit/4848c1d3f5960c4768372ae944dba3f552fd0d8c))
* **ui:** check contrast, 200% zoom and keyboard use on every page ([#3753](https://github.com/MustardSeedNetworks/niac-go/issues/3753)) ([a8fe998](https://github.com/MustardSeedNetworks/niac-go/commit/a8fe9984568d27de5fa2504b334e527a2fed9194))


### Continuous Integration

* call the fleet's shared workflows, security gate and repo checks ([#3696](https://github.com/MustardSeedNetworks/niac-go/issues/3696)) ([4179d92](https://github.com/MustardSeedNetworks/niac-go/commit/4179d92d138165371c20f560f7d1f55f26053536))
* run the short Linux checks in one job ([#3775](https://github.com/MustardSeedNetworks/niac-go/issues/3775)) ([77b4b6b](https://github.com/MustardSeedNetworks/niac-go/commit/77b4b6b30aac0125b38c4a501f2d3f3883f58bea))
* test upgrading the Windows MSI ([#3738](https://github.com/MustardSeedNetworks/niac-go/issues/3738)) ([0489e78](https://github.com/MustardSeedNetworks/niac-go/commit/0489e7848546aa5b544ef87e44057e6b54174bf1))
* **ui:** gate niac's UI on the shared controls and scale (UI-C-GATE-FLEET) ([#3762](https://github.com/MustardSeedNetworks/niac-go/issues/3762)) ([3d27c64](https://github.com/MustardSeedNetworks/niac-go/commit/3d27c64e302f1ccf6bb5fd374f567b971adb096f))

## [0.159.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.158.0...v0.159.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* **fabric:** link_down, poe_loss and an admin shutdown now take the far end of the cable down too, and devices reachable only through it go silent. The scenario manifest is version 7: downInterfaces lists the ports a pack serves down from the start, and silentDevices names the devices its findings cut off, which the expected observations no longer count.
* **snmp:** devices answer these objects differently from older releases. All devices: ifOutQLen is Gauge32, and ipRouteMetric5 and ipRouteInfo are no longer swapped. Switches: the not-accessible dot1qTpFdbAddress is gone. Synthesised walks and the nine generated starter walks: ports of 10G and faster report ifSpeed 4294967295 with the rate in ifHighSpeed. Synthesised walks: MAC addresses are octets, ipAdEntNetMask is an IpAddress, and lldpLocSysName and lldpLocSysDesc carry the name and description.

### Features

* **setup:** recover the setup code without a restart ([#3687](https://github.com/MustardSeedNetworks/niac-go/issues/3687)) ([31f2264](https://github.com/MustardSeedNetworks/niac-go/commit/31f2264d476b84d7d7d1070c4fa9c3a504171825))
* **snmp:** check walks against the standard MIB modules ([#3679](https://github.com/MustardSeedNetworks/niac-go/issues/3679)) ([8c1bab1](https://github.com/MustardSeedNetworks/niac-go/commit/8c1bab1ef71027f73e551fb907d22ae3b099c75e))
* **ui:** adopt the shared type and spacing scale (UI-C-NIAC-1) ([#3660](https://github.com/MustardSeedNetworks/niac-go/issues/3660)) ([097c441](https://github.com/MustardSeedNetworks/niac-go/commit/097c44121cf285878cda416597bddb7aa706c1a3))


### Bug Fixes

* **cli:** make config diff compare the whole scenario ([#3723](https://github.com/MustardSeedNetworks/niac-go/issues/3723)) ([45049f9](https://github.com/MustardSeedNetworks/niac-go/commit/45049f905d345fc548d363dff29a6d01e6303981))
* **config:** apply one path rule to every scenario the API loads ([#3716](https://github.com/MustardSeedNetworks/niac-go/issues/3716)) ([af078f7](https://github.com/MustardSeedNetworks/niac-go/commit/af078f70a9bcc7f427aa2034d371e7002b4d4fcc))
* **config:** keep what a segment's config file declares ([#3727](https://github.com/MustardSeedNetworks/niac-go/issues/3727)) ([abbe031](https://github.com/MustardSeedNetworks/niac-go/commit/abbe031beae26dbf2f9581949e5be2a853d9576a))
* **fabric:** silence what a dead port cuts off ([#3709](https://github.com/MustardSeedNetworks/niac-go/issues/3709)) ([78c55f6](https://github.com/MustardSeedNetworks/niac-go/commit/78c55f62257aed002820a103caa92dd819f0f552))
* **ui:** tell a screen reader the replay total is unknown, and end two test races ([#3717](https://github.com/MustardSeedNetworks/niac-go/issues/3717)) ([8e26198](https://github.com/MustardSeedNetworks/niac-go/commit/8e26198cd60773e24c050e9e5fb376cfbaeefc13))


### Documentation

* **platform:** record the macOS package cell and why x86_64 Windows is open ([#3719](https://github.com/MustardSeedNetworks/niac-go/issues/3719)) ([a64b68f](https://github.com/MustardSeedNetworks/niac-go/commit/a64b68f412bc9b3b0b4cf0a7f9bb2eb238f4a240))
* **schema:** correct loop_time and file_name, and check the man pages ([#3724](https://github.com/MustardSeedNetworks/niac-go/issues/3724)) ([ab7854e](https://github.com/MustardSeedNetworks/niac-go/commit/ab7854e7c14bbac8418be485afd6e11d36ef3ae7))


### Tests

* **e2e:** cover scenario merge, replay end and alert policy restart ([#3707](https://github.com/MustardSeedNetworks/niac-go/issues/3707)) ([bf12acc](https://github.com/MustardSeedNetworks/niac-go/commit/bf12accc3380dda72fedd4845bae130a4adbceb3))
* **e2e:** pick the device list view by its label in pack-scale ([#3704](https://github.com/MustardSeedNetworks/niac-go/issues/3704)) ([a31d24f](https://github.com/MustardSeedNetworks/niac-go/commit/a31d24f6e644266d05d658d5274fca53a2204adc))


### Miscellaneous

* **hooks:** fail loudly when git would run no hooks ([#3725](https://github.com/MustardSeedNetworks/niac-go/issues/3725)) ([a39fd0c](https://github.com/MustardSeedNetworks/niac-go/commit/a39fd0c9d388761ddad1ab1f394fe8d083ec25a4))

## [0.158.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.157.0...v0.158.0) (2026-12-22)


### ⚠ BREAKING CHANGES

* **snmp:** ifAlias is empty on every device port with no description, including the spare ports of pack access and server switches.
* **daemon:** --insecure is removed from every CLI command.

### Features

* **auth:** passkeys over roots, bound to the public origin ([#3649](https://github.com/MustardSeedNetworks/niac-go/issues/3649)) ([aac00aa](https://github.com/MustardSeedNetworks/niac-go/commit/aac00aa8ca92207f48e942239a699cd6791e5030))
* **daemon:** reload a renewed TLS certificate without a restart ([#3653](https://github.com/MustardSeedNetworks/niac-go/issues/3653)) ([0dc79f2](https://github.com/MustardSeedNetworks/niac-go/commit/0dc79f2c3c2040e92a0a9cb08ef6a3d09160332a))
* **daemon:** serve an operator TLS certificate; the CLI pins it and drops --insecure ([#3639](https://github.com/MustardSeedNetworks/niac-go/issues/3639)) ([4731bc6](https://github.com/MustardSeedNetworks/niac-go/commit/4731bc6ccb4b822a5805b442684270fe475bfde0))
* **install:** open NIAC from the app menu with niac open (LS-NIAC) ([#3671](https://github.com/MustardSeedNetworks/niac-go/issues/3671)) ([3539c65](https://github.com/MustardSeedNetworks/niac-go/commit/3539c6537b790b90ed7ee8578f2a7ca461c790ad))
* **service:** host the Windows service on roots winservice (F-51) ([#3656](https://github.com/MustardSeedNetworks/niac-go/issues/3656)) ([722a67e](https://github.com/MustardSeedNetworks/niac-go/commit/722a67e1dd3e75dab086d2c8a0550862cead4929))
* **settings:** approve an interface at setup, back up the library from the browser ([#3691](https://github.com/MustardSeedNetworks/niac-go/issues/3691)) ([62c2b8b](https://github.com/MustardSeedNetworks/niac-go/commit/62c2b8bbda63343498d6d17b343462018cd724c2))


### Bug Fixes

* **alerts:** keep the alert policy across a restart ([#3684](https://github.com/MustardSeedNetworks/niac-go/issues/3684)) ([8f5cbad](https://github.com/MustardSeedNetworks/niac-go/commit/8f5cbad6226bdaabceb85f2740577f0216e29171)), closes [#3676](https://github.com/MustardSeedNetworks/niac-go/issues/3676)
* **cli:** status reports only what it knows, start has defaults ([#3699](https://github.com/MustardSeedNetworks/niac-go/issues/3699)) ([28bc4b0](https://github.com/MustardSeedNetworks/niac-go/commit/28bc4b0338ae27c643323be527b1ef036bf235d3)), closes [#3371](https://github.com/MustardSeedNetworks/niac-go/issues/3371)
* **config:** keep every section when merging two scenarios ([#3683](https://github.com/MustardSeedNetworks/niac-go/issues/3683)) ([3cd56fe](https://github.com/MustardSeedNetworks/niac-go/commit/3cd56fe5c91c210a66c37ec692f370da2e64338d))
* **daemon:** apply a policy edit made before the watcher's first stamp ([#3673](https://github.com/MustardSeedNetworks/niac-go/issues/3673)) ([240c435](https://github.com/MustardSeedNetworks/niac-go/commit/240c43525ac7f2c4cce980bc98ca6b990a7d6917)), closes [#3498](https://github.com/MustardSeedNetworks/niac-go/issues/3498)
* **generate:** write the keys the loader reads ([#3701](https://github.com/MustardSeedNetworks/niac-go/issues/3701)) ([e8daf28](https://github.com/MustardSeedNetworks/niac-go/commit/e8daf28c452e8564b4092aed744d3bbd58b9094c)), closes [#3424](https://github.com/MustardSeedNetworks/niac-go/issues/3424)
* **install:** keep the Windows installer from restarting the machine ([#3702](https://github.com/MustardSeedNetworks/niac-go/issues/3702)) ([d500412](https://github.com/MustardSeedNetworks/niac-go/commit/d5004127d7880d7e9f2fd1067547613815a40635))
* **library:** keep the old file when a save fails ([#3698](https://github.com/MustardSeedNetworks/niac-go/issues/3698)) ([1df40ee](https://github.com/MustardSeedNetworks/niac-go/commit/1df40ee4ce25b007cbae1bf329dee3ce65d8dee1)), closes [#3670](https://github.com/MustardSeedNetworks/niac-go/issues/3670)
* **replay:** end a replay when its last pass is sent ([#3697](https://github.com/MustardSeedNetworks/niac-go/issues/3697)) ([76a15f4](https://github.com/MustardSeedNetworks/niac-go/commit/76a15f4c1340e5e0173b2aec0010edcc5bc10821)), closes [#3678](https://github.com/MustardSeedNetworks/niac-go/issues/3678)
* **snmp:** serve an empty ifAlias on ports nobody described ([#3682](https://github.com/MustardSeedNetworks/niac-go/issues/3682)) ([42f94e8](https://github.com/MustardSeedNetworks/niac-go/commit/42f94e8c8ba89c2645cfbee1a9e13f520026223e))
* **ui:** cancel the copied tick when its log row goes ([#3689](https://github.com/MustardSeedNetworks/niac-go/issues/3689)) ([f56245c](https://github.com/MustardSeedNetworks/niac-go/commit/f56245c0a72ec5b9478df2ffb5840022a839d793))


### Code Refactoring

* **daemon:** run the API listener on the roots serve lifecycle ([#3693](https://github.com/MustardSeedNetworks/niac-go/issues/3693)) ([5a2d242](https://github.com/MustardSeedNetworks/niac-go/commit/5a2d242faa9c322c669f3c8276b881ee72d5a342))


### Tests

* **e2e:** apply one filter in the capture replay spec ([#3706](https://github.com/MustardSeedNetworks/niac-go/issues/3706)) ([071f8c7](https://github.com/MustardSeedNetworks/niac-go/commit/071f8c7cd20a8317c4d96bd845b2cf026ebd659a))
* **e2e:** cover capture replay, config merge and alert policy ([#3680](https://github.com/MustardSeedNetworks/niac-go/issues/3680)) ([ba313d6](https://github.com/MustardSeedNetworks/niac-go/commit/ba313d67f4b6559e5926af9ea48ea090b377c533))
* **e2e:** wait for the topology reveal before sampling pack-scale blocks ([#3672](https://github.com/MustardSeedNetworks/niac-go/issues/3672)) ([e89f9ce](https://github.com/MustardSeedNetworks/niac-go/commit/e89f9ce9b2c88d37ac8d2bde8f51dc85096313e4))


### Continuous Integration

* **backend:** drop the ripgrep install fallback (G-30) ([#3664](https://github.com/MustardSeedNetworks/niac-go/issues/3664)) ([13f913a](https://github.com/MustardSeedNetworks/niac-go/commit/13f913a9d9a8d72f343476cb435aeb3949c3b59d))
* bump MustardSeedNetworks/.github actions to v1.27.0 ([#3666](https://github.com/MustardSeedNetworks/niac-go/issues/3666)) ([3af7a05](https://github.com/MustardSeedNetworks/niac-go/commit/3af7a05fca74892f7f09d208466d046448a9552d)), closes [#3665](https://github.com/MustardSeedNetworks/niac-go/issues/3665)
* **main:** delete Main Retry ([#3662](https://github.com/MustardSeedNetworks/niac-go/issues/3662)) ([1985093](https://github.com/MustardSeedNetworks/niac-go/commit/1985093cfe0678ccf7d836062fa227330a945dc5))


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.25.0 ([#3654](https://github.com/MustardSeedNetworks/niac-go/issues/3654)) ([fe80674](https://github.com/MustardSeedNetworks/niac-go/commit/fe80674fdc9b63412029a9e99061f0d591228331))
* **deps:** update mustardseednetworks/.github action to v1.31.0 ([#3667](https://github.com/MustardSeedNetworks/niac-go/issues/3667)) ([788b66c](https://github.com/MustardSeedNetworks/niac-go/commit/788b66cd03ef251bdfa3d724b4c4621e6841eb45))

## [0.157.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.156.1...v0.157.0) (2026-12-21)


### Features

* **auth:** authenticator second factor and password change over roots ([#3646](https://github.com/MustardSeedNetworks/niac-go/issues/3646)) ([7e55adc](https://github.com/MustardSeedNetworks/niac-go/commit/7e55adc833242d18f6b83d25dad4b1979263de2a))


### Bug Fixes

* **release:** download the Windows build outside the checkout ([#3651](https://github.com/MustardSeedNetworks/niac-go/issues/3651)) ([cd5741d](https://github.com/MustardSeedNetworks/niac-go/commit/cd5741de877736fc6d0b8ef8b90c46c06d103c4d))

## [0.156.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.156.0...v0.156.1) (2026-12-21)


### Continuous Integration

* lint the darwin and Windows trees and stop stale release PRs (G-68, G-69) ([#3643](https://github.com/MustardSeedNetworks/niac-go/issues/3643)) ([fdfc072](https://github.com/MustardSeedNetworks/niac-go/commit/fdfc072e8b116fa83cc0c1923ccbae13b706176f))
* start e2e and build beside backend, four E2E shards per browser (G-70) ([#3647](https://github.com/MustardSeedNetworks/niac-go/issues/3647)) ([bdf92cb](https://github.com/MustardSeedNetworks/niac-go/commit/bdf92cb0aff427a67fd80b50db8fa5e0aa8db920))

## [0.156.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.155.0...v0.156.0) (2026-12-21)


### ⚠ BREAKING CHANGES

* **support:** archives written by earlier versions carry directory entries and are refused by restore; take a fresh backup. Hidden runtime files (draft locks) are no longer backed up.

### Bug Fixes

* **support:** restore and back up the library through roots supportbundle ([#3640](https://github.com/MustardSeedNetworks/niac-go/issues/3640)) ([313912a](https://github.com/MustardSeedNetworks/niac-go/commit/313912a3bc3cb4e415e31a1454569caf19bc4c88))

## [0.155.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.154.0...v0.155.0) (2026-12-21)


### ⚠ BREAKING CHANGES

* **installer:** windows MSI, first-run link, setup reset, and roots v0.63.0 update modes ([#3604](https://github.com/MustardSeedNetworks/niac-go/issues/3604))

### Features

* **installer:** windows MSI, first-run link, setup reset, and roots v0.63.0 update modes ([#3604](https://github.com/MustardSeedNetworks/niac-go/issues/3604)) ([9a606a0](https://github.com/MustardSeedNetworks/niac-go/commit/9a606a090c4eabd9db74e879286bb07c8ce11533))
* **topology:** open every pack on a grouped overview with readable names ([#3628](https://github.com/MustardSeedNetworks/niac-go/issues/3628)) ([ddd5e8c](https://github.com/MustardSeedNetworks/niac-go/commit/ddd5e8c4dada7047809ff1393767d72e2a3c704e))


### Bug Fixes

* **ci:** scan only the tested commit range for secrets ([#3620](https://github.com/MustardSeedNetworks/niac-go/issues/3620)) ([39da12f](https://github.com/MustardSeedNetworks/niac-go/commit/39da12f124b59735305f60a361d74f7ad96961a9))
* **daemon:** remove old-format inline spills and hide spills from the library ([#3621](https://github.com/MustardSeedNetworks/niac-go/issues/3621)) ([4546241](https://github.com/MustardSeedNetworks/niac-go/commit/4546241380b8faf9db15a8bc0da4c79271e84085)), closes [#3615](https://github.com/MustardSeedNetworks/niac-go/issues/3615)
* **lab:** deploy-validate starts the first library network the daemon marks valid ([#3616](https://github.com/MustardSeedNetworks/niac-go/issues/3616)) ([cf93848](https://github.com/MustardSeedNetworks/niac-go/commit/cf93848e4e920f819a37ad79cc23ff7c20f8d450))
* **ui:** show error details in dev builds again; drop the table key allowlist ([#3603](https://github.com/MustardSeedNetworks/niac-go/issues/3603)) ([c8d6e99](https://github.com/MustardSeedNetworks/niac-go/commit/c8d6e99b461b512d42761f359afc5443cf31ef3c))


### Continuous Integration

* scan for secrets with the fleet's reusable gitleaks workflow ([#3626](https://github.com/MustardSeedNetworks/niac-go/issues/3626)) ([02e8489](https://github.com/MustardSeedNetworks/niac-go/commit/02e84893352edfacb10fef71497dcf362040b52f))


### Miscellaneous

* **deps:** lock file maintenance ([#3638](https://github.com/MustardSeedNetworks/niac-go/issues/3638)) ([fceb143](https://github.com/MustardSeedNetworks/niac-go/commit/fceb1432df6a3ec43cadb656ac6b79719e7b3e69))
* **deps:** update golangci-lint to v2.16.0 ([#3633](https://github.com/MustardSeedNetworks/niac-go/issues/3633)) ([6b0f059](https://github.com/MustardSeedNetworks/niac-go/commit/6b0f059ef4db7ffe87467590a51860218153e4e3))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.16.0 ([#3634](https://github.com/MustardSeedNetworks/niac-go/issues/3634)) ([49a0fce](https://github.com/MustardSeedNetworks/niac-go/commit/49a0fceb0d1e875c67e41bc8a74c922523d445b3))
* **deps:** update module golang.org/x/vuln to v1.11.0 ([#3635](https://github.com/MustardSeedNetworks/niac-go/issues/3635)) ([8d82087](https://github.com/MustardSeedNetworks/niac-go/commit/8d820878622017a3ed690565524d817f60bf286f))
* **deps:** update mustardseednetworks/.github action to v1.21.0 ([#3618](https://github.com/MustardSeedNetworks/niac-go/issues/3618)) ([950d996](https://github.com/MustardSeedNetworks/niac-go/commit/950d9963ea21766d447c92d977f28be5d36f8001))
* **deps:** update mustardseednetworks/.github action to v1.22.0 ([#3627](https://github.com/MustardSeedNetworks/niac-go/issues/3627)) ([0073e51](https://github.com/MustardSeedNetworks/niac-go/commit/0073e511bf8ecc92add9e3513b1055ce59b08e21))
* **deps:** update roots to v0.65.0 and auth-ui to 0.15.0 ([#3624](https://github.com/MustardSeedNetworks/niac-go/issues/3624)) ([b08e6a5](https://github.com/MustardSeedNetworks/niac-go/commit/b08e6a5002194be5d15f46b1b63c616e618a5141))

## [0.154.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.153.1...v0.154.0) (2026-12-20)


### Features

* adopt the shared roots mechanisms and the setup gate ([#3592](https://github.com/MustardSeedNetworks/niac-go/issues/3592)) ([253e0be](https://github.com/MustardSeedNetworks/niac-go/commit/253e0be16a55412aca04662793e0d0425b17d9df))
* list sibling Mustard Seed apps in the rail (SW-NIAC) ([#3609](https://github.com/MustardSeedNetworks/niac-go/issues/3609)) ([cfd308a](https://github.com/MustardSeedNetworks/niac-go/commit/cfd308a3df693cbf9dbd90de12f56e3db0b9bf42))
* **packs:** author a half-duplex PLC port as a manufacturing finding ([#3595](https://github.com/MustardSeedNetworks/niac-go/issues/3595)) ([5053080](https://github.com/MustardSeedNetworks/niac-go/commit/5053080768b3431fce3984d9b496062f72c78817)), closes [#3497](https://github.com/MustardSeedNetworks/niac-go/issues/3497)
* **ui:** adopt the ui-shared shell kit (F-63, F-65, F-69, F-70) ([#3591](https://github.com/MustardSeedNetworks/niac-go/issues/3591)) ([1b556f2](https://github.com/MustardSeedNetworks/niac-go/commit/1b556f2c55827537a893fcf4ad0e39defa9fd375))


### Bug Fixes

* **protocols:** hold the reload lock while the send worker transmits ([#3605](https://github.com/MustardSeedNetworks/niac-go/issues/3605)) ([7f9eb76](https://github.com/MustardSeedNetworks/niac-go/commit/7f9eb768c5b4cd1d243a543fe0c3948be1f08690)), closes [#3541](https://github.com/MustardSeedNetworks/niac-go/issues/3541)
* **protocols:** read the fabric for rejected sends without reloadMu ([#3611](https://github.com/MustardSeedNetworks/niac-go/issues/3611)) ([3718c9f](https://github.com/MustardSeedNetworks/niac-go/commit/3718c9f41e9b2e5cb25e56e8aebef05ecdf15fa6)), closes [#3610](https://github.com/MustardSeedNetworks/niac-go/issues/3610)
* **ui:** pass the full axe gate on every page and mount the command palette ([#3599](https://github.com/MustardSeedNetworks/niac-go/issues/3599)) ([abc3c65](https://github.com/MustardSeedNetworks/niac-go/commit/abc3c65eb4697c7ba2c1bb7a845af5fc9b48cce3))


### Code Refactoring

* **api:** serve hardening headers and the CORS gate from roots route (F-30) ([#3601](https://github.com/MustardSeedNetworks/niac-go/issues/3601)) ([fe22dea](https://github.com/MustardSeedNetworks/niac-go/commit/fe22dea3dc56567b8c65daa48cc7bef8511b2f1a))


### Tests

* **wiretest:** add a third healthy server to resource-pressure ([#3612](https://github.com/MustardSeedNetworks/niac-go/issues/3612)) ([4a27bc5](https://github.com/MustardSeedNetworks/niac-go/commit/4a27bc5e779276aedd99bda044fbadcad8fb80c9))


### Continuous Integration

* adopt shared setup composites and repo-check tools ([#3587](https://github.com/MustardSeedNetworks/niac-go/issues/3587)) ([7972f84](https://github.com/MustardSeedNetworks/niac-go/commit/7972f8417b691e3cca76dfb7cf76e7262d02ba33))
* cancel PR runs only on push and lint install.ps1 with the image's analyzer ([#3597](https://github.com/MustardSeedNetworks/niac-go/issues/3597)) ([a3b6fa5](https://github.com/MustardSeedNetworks/niac-go/commit/a3b6fa58d89506fbe0c3b65819e22c3640e8e066))
* pin .github v1.19.11 and warm main's caches on lockfile changes ([#3606](https://github.com/MustardSeedNetworks/niac-go/issues/3606)) ([d0016a9](https://github.com/MustardSeedNetworks/niac-go/commit/d0016a9984bf28af9c0edd8b66f23632f7e0c8d3))
* pin .github v1.19.8 ([#3594](https://github.com/MustardSeedNetworks/niac-go/issues/3594)) ([f0e34d4](https://github.com/MustardSeedNetworks/niac-go/commit/f0e34d46ea688b0b5c1ca9cd9ffb16e5705c1874))


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.19.11 ([#3588](https://github.com/MustardSeedNetworks/niac-go/issues/3588)) ([3320886](https://github.com/MustardSeedNetworks/niac-go/commit/3320886dcd55e5be434be36a1148794114f04b5e))
* **deps:** update mustardseednetworks/.github action to v1.20.0 ([#3607](https://github.com/MustardSeedNetworks/niac-go/issues/3607)) ([4a13afe](https://github.com/MustardSeedNetworks/niac-go/commit/4a13afe67a155cde7dabc26e3798283f67af20a7))

## [0.153.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.153.0...v0.153.1) (2026-12-19)


### Code Refactoring

* import roots instead of foundation ([#3584](https://github.com/MustardSeedNetworks/niac-go/issues/3584)) ([2becee7](https://github.com/MustardSeedNetworks/niac-go/commit/2becee7323bd26df5982ab6f7cfa00462cdf9af1)), closes [#3583](https://github.com/MustardSeedNetworks/niac-go/issues/3583)

## [0.153.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.152.1...v0.153.0) (2026-12-18)


### Features

* **setup:** serve the shared first-run and recovery contract ([#3575](https://github.com/MustardSeedNetworks/niac-go/issues/3575)) ([5049cbf](https://github.com/MustardSeedNetworks/niac-go/commit/5049cbf7653b78908d190f198aa9b7b83e962c61))


### Bug Fixes

* **setup:** shared 503 when the setup code cannot be written ([#3582](https://github.com/MustardSeedNetworks/niac-go/issues/3582)) ([6a863d4](https://github.com/MustardSeedNetworks/niac-go/commit/6a863d4098ec7842d1c29c6d0d279df47c454dc8))
* **windows:** name Npcap when the capture library is missing ([#3572](https://github.com/MustardSeedNetworks/niac-go/issues/3572)) ([e8aa6db](https://github.com/MustardSeedNetworks/niac-go/commit/e8aa6dbebce669f4030481f385f8223bcab18904))
* **windows:** open the embedded built-in scenarios with slash paths ([#3571](https://github.com/MustardSeedNetworks/niac-go/issues/3571)) ([3ba87a5](https://github.com/MustardSeedNetworks/niac-go/commit/3ba87a53ebd4c2d9cc269f3d384b62ac16d62abe)), closes [#3567](https://github.com/MustardSeedNetworks/niac-go/issues/3567)


### Code Refactoring

* **api:** request-ID header, SSE log tee and client IP from foundation ([#3562](https://github.com/MustardSeedNetworks/niac-go/issues/3562)) ([320ba36](https://github.com/MustardSeedNetworks/niac-go/commit/320ba36fbd1c0e36c532beca5330f73f6ae0ea2c))
* **ui:** import shared components from the foundation package ([#3580](https://github.com/MustardSeedNetworks/niac-go/issues/3580)) ([7642ad1](https://github.com/MustardSeedNetworks/niac-go/commit/7642ad1c840363fd0996f1c371fb2d5cdcfa1b41)), closes [#3579](https://github.com/MustardSeedNetworks/niac-go/issues/3579)


### Documentation

* record the Windows 11 ARM64 install cell and fix the Windows setup guidance ([#3566](https://github.com/MustardSeedNetworks/niac-go/issues/3566)) ([7dc1374](https://github.com/MustardSeedNetworks/niac-go/commit/7dc1374bbefca2a175f0fd49ebca0030c90b3dac))
* record the Windows 11 ARM64 Npcap capture cell ([#3568](https://github.com/MustardSeedNetworks/niac-go/issues/3568)) ([5d25a3c](https://github.com/MustardSeedNetworks/niac-go/commit/5d25a3cc07824918e46966e0f8c05307a2ba9076))


### Continuous Integration

* drop Semgrep and document the same-day release override ([#3574](https://github.com/MustardSeedNetworks/niac-go/issues/3574)) ([aba1a27](https://github.com/MustardSeedNetworks/niac-go/commit/aba1a270c81292f0b908d31f935e73b49313448e)), closes [#3573](https://github.com/MustardSeedNetworks/niac-go/issues/3573)
* pin every .github ref to the v1.16.3 release ([#3530](https://github.com/MustardSeedNetworks/niac-go/issues/3530)) ([c52ec6d](https://github.com/MustardSeedNetworks/niac-go/commit/c52ec6d972822e3c7603615d6843cc117bceec22))
* pull goreleaser-cross from the ghcr.io mirror ([#3570](https://github.com/MustardSeedNetworks/niac-go/issues/3570)) ([90b1e59](https://github.com/MustardSeedNetworks/niac-go/commit/90b1e59a00c3f71b6ca415ffac9566486a10187a))
* run the output-escaping gate from the shared repo checks ([#3578](https://github.com/MustardSeedNetworks/niac-go/issues/3578)) ([7808440](https://github.com/MustardSeedNetworks/niac-go/commit/7808440c6a1d7be3ac507618048071110331e70d))


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.19.4 ([#3581](https://github.com/MustardSeedNetworks/niac-go/issues/3581)) ([123f9b0](https://github.com/MustardSeedNetworks/niac-go/commit/123f9b0787ec8c97de0a3ef5ed64e23050fbe8b5))

## [0.152.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.152.0...v0.152.1) (2026-12-17)


### Code Refactoring

* **ui:** adopt auth-ui restart, stepup and errors ([#3561](https://github.com/MustardSeedNetworks/niac-go/issues/3561)) ([5a9f384](https://github.com/MustardSeedNetworks/niac-go/commit/5a9f384579ed440b41f64fcd9e2662f44d0f328c))

## [0.152.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.151.0...v0.152.0) (2026-12-17)


### Features

* **deps:** foundation v0.53.0, per-account session epoch, update request under the run lock ([#3557](https://github.com/MustardSeedNetworks/niac-go/issues/3557)) ([5e3ee14](https://github.com/MustardSeedNetworks/niac-go/commit/5e3ee1475420b65a37c1e59c98735cd188051876))


### Code Refactoring

* **ui:** draw the topology map from @mustardseednetworks/topology-map ([#3555](https://github.com/MustardSeedNetworks/niac-go/issues/3555)) ([58b99e8](https://github.com/MustardSeedNetworks/niac-go/commit/58b99e88f648f0bdb7caad0dd30ff1c10f6499e7)), closes [#2218](https://github.com/MustardSeedNetworks/niac-go/issues/2218)

## [0.151.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.150.5...v0.151.0) (2026-12-16)


### Features

* **update:** opt-in update check, notice and install ([#3553](https://github.com/MustardSeedNetworks/niac-go/issues/3553)) ([ea9027b](https://github.com/MustardSeedNetworks/niac-go/commit/ea9027b2efba12b8517c264e16da376b52f077cb))
* **update:** start the Windows update task on Install; foundation v0.52.0 ([#3554](https://github.com/MustardSeedNetworks/niac-go/issues/3554)) ([a5f4939](https://github.com/MustardSeedNetworks/niac-go/commit/a5f49399608da79290ca95e18199ae44be52f3e1)), closes [#3550](https://github.com/MustardSeedNetworks/niac-go/issues/3550)


### Bug Fixes

* **api:** accept Windows capture device names on simulation start ([#3505](https://github.com/MustardSeedNetworks/niac-go/issues/3505)) ([8507bf0](https://github.com/MustardSeedNetworks/niac-go/commit/8507bf068cb002723c3d9b22fd5b36939d5eaf0f)), closes [#3491](https://github.com/MustardSeedNetworks/niac-go/issues/3491)
* **behavior:** apply offset-zero timeline phases before the stack answers ([#3542](https://github.com/MustardSeedNetworks/niac-go/issues/3542)) ([6076124](https://github.com/MustardSeedNetworks/niac-go/commit/6076124165aa5349f57b1fb3a10f2a96b61b10e5)), closes [#3540](https://github.com/MustardSeedNetworks/niac-go/issues/3540)
* **deps:** update @xyflow/react to v13 ([#3532](https://github.com/MustardSeedNetworks/niac-go/issues/3532)) ([a11c1ad](https://github.com/MustardSeedNetworks/niac-go/commit/a11c1ade85ca613c326c43417fc367b59e0123e6))
* **deps:** update dependency @hookform/resolvers to v7 ([#3027](https://github.com/MustardSeedNetworks/niac-go/issues/3027)) ([e501ed7](https://github.com/MustardSeedNetworks/niac-go/commit/e501ed7fd9c2f36de5396c64aeb999d9b28e6502))
* **deps:** update i18next to v27 and react-i18next to v18 ([#3531](https://github.com/MustardSeedNetworks/niac-go/issues/3531)) ([990d4fd](https://github.com/MustardSeedNetworks/niac-go/commit/990d4fdd3822cb1eeb1b543cfac59bc628678ace))


### Tests

* **e2e:** apply the E2E triage: cut, merge, move and de-flake ([#3545](https://github.com/MustardSeedNetworks/niac-go/issues/3545)) ([bba4235](https://github.com/MustardSeedNetworks/niac-go/commit/bba4235b7e7483e6eca5c88c521f25411f7f57d0))


### Continuous Integration

* **e2e:** record the history fixture through the daemon, drop the Go download ([#3536](https://github.com/MustardSeedNetworks/niac-go/issues/3536)) ([248cc09](https://github.com/MustardSeedNetworks/niac-go/commit/248cc099aa3721dd1fd6743067e44a02f4299245))
* **release:** release at most once a day and skip CodeQL/License on release PRs ([#3534](https://github.com/MustardSeedNetworks/niac-go/issues/3534)) ([62451a4](https://github.com/MustardSeedNetworks/niac-go/commit/62451a444942bd8b21e7c35c446de5f89349ec78))
* **wire:** run the macOS wire leg in the merge queue only ([#3526](https://github.com/MustardSeedNetworks/niac-go/issues/3526)) ([1955f12](https://github.com/MustardSeedNetworks/niac-go/commit/1955f1278608cc280aaeccf7f4f45196eeb2b206)), closes [#3525](https://github.com/MustardSeedNetworks/niac-go/issues/3525)


### Miscellaneous

* **deps:** update dependency @testing-library/jest-dom to v8 ([#3130](https://github.com/MustardSeedNetworks/niac-go/issues/3130)) ([50f37cf](https://github.com/MustardSeedNetworks/niac-go/commit/50f37cff436f0d0e48c8d3b8d018d45c095bb5b1))
* **deps:** update dependency jsdom to v31 ([#3086](https://github.com/MustardSeedNetworks/niac-go/issues/3086)) ([da80cbd](https://github.com/MustardSeedNetworks/niac-go/commit/da80cbdd1ebf7fcd66ebcf4c1a23ef992d747a3b))
* **deps:** update Go modules and UI minor dependencies ([#3543](https://github.com/MustardSeedNetworks/niac-go/issues/3543)) ([9020ac9](https://github.com/MustardSeedNetworks/niac-go/commit/9020ac95b5be62e2a3b865711f0e45f6a1853586))
* **hooks:** make the pre-commit framework the only hook system ([#3538](https://github.com/MustardSeedNetworks/niac-go/issues/3538)) ([efd9dd8](https://github.com/MustardSeedNetworks/niac-go/commit/efd9dd87d56bcbceb37450817fef2a4484ab69b7)), closes [#3537](https://github.com/MustardSeedNetworks/niac-go/issues/3537)

## [0.150.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.150.4...v0.150.5) (2026-12-15)


### Tests

* **wiretest:** judge pcap timing on the median gap, not a per-frame window ([#3524](https://github.com/MustardSeedNetworks/niac-go/issues/3524)) ([4ba3a42](https://github.com/MustardSeedNetworks/niac-go/commit/4ba3a42f9cff77fca98b1a6ad0b5c368a1e44075)), closes [#3523](https://github.com/MustardSeedNetworks/niac-go/issues/3523)


### Continuous Integration

* **todo:** remove the TODO Tracker workflow ([#3528](https://github.com/MustardSeedNetworks/niac-go/issues/3528)) ([d44c99e](https://github.com/MustardSeedNetworks/niac-go/commit/d44c99e2a1b0baea3ab25333559b067c7958ce8e)), closes [#3527](https://github.com/MustardSeedNetworks/niac-go/issues/3527)


### Miscellaneous

* **deps:** update crazy-max/ghaction-github-labeler action to v7 ([#3484](https://github.com/MustardSeedNetworks/niac-go/issues/3484)) ([b1d43fe](https://github.com/MustardSeedNetworks/niac-go/commit/b1d43fe9c87315d9de8530a5c92b8334969439bc))
* **deps:** update davidanson/markdownlint-cli2-action action to v25 ([#2981](https://github.com/MustardSeedNetworks/niac-go/issues/2981)) ([f11dd6a](https://github.com/MustardSeedNetworks/niac-go/commit/f11dd6a514f00b257aceae84ec34031035be8144))
* **deps:** update storybook monorepo to v11 ([#3329](https://github.com/MustardSeedNetworks/niac-go/issues/3329)) ([a7cbac1](https://github.com/MustardSeedNetworks/niac-go/commit/a7cbac14a5b7fbed63531e76f005dae8cfb65f0d))

## [0.150.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.150.3...v0.150.4) (2026-12-15)


### Code Refactoring

* **attachpolicy:** adopt foundation pkg/ifpolicy (D-NIAC-88) ([#3518](https://github.com/MustardSeedNetworks/niac-go/issues/3518)) ([c9f9f7e](https://github.com/MustardSeedNetworks/niac-go/commit/c9f9f7e404ffc433deeacbe68c980aa642cd7810))

## [0.150.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.150.2...v0.150.3) (2026-12-15)


### Continuous Integration

* **gates:** run race and E2E on PRs that touch CI, E2E or shared UI ([#3516](https://github.com/MustardSeedNetworks/niac-go/issues/3516)) ([c083b7f](https://github.com/MustardSeedNetworks/niac-go/commit/c083b7f2b62b9eaecfbfab577219196dbec110d1)), closes [#3515](https://github.com/MustardSeedNetworks/niac-go/issues/3515)

## [0.150.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.150.1...v0.150.2) (2026-12-15)


### Bug Fixes

* **ci:** pass the App secrets to the merge-queue ejection guard ([#3511](https://github.com/MustardSeedNetworks/niac-go/issues/3511)) ([076de82](https://github.com/MustardSeedNetworks/niac-go/commit/076de8236fb867ea1947348753d0ba8d04c5b081))


### Continuous Integration

* **checks:** run the Playwright pin check on every PR ([#3514](https://github.com/MustardSeedNetworks/niac-go/issues/3514)) ([0d344a0](https://github.com/MustardSeedNetworks/niac-go/commit/0d344a0ae82ec620d260fbbc0871a9a071e49a3e)), closes [#3513](https://github.com/MustardSeedNetworks/niac-go/issues/3513)

## [0.150.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.150.0...v0.150.1) (2026-12-15)


### Bug Fixes

* **deps:** update module go.etcd.io/bbolt to v1.5.1 ([#3508](https://github.com/MustardSeedNetworks/niac-go/issues/3508)) ([9c0bb27](https://github.com/MustardSeedNetworks/niac-go/commit/9c0bb270114f73a9e59ccc06b4d6f8f59e7ae381))


### Documentation

* **packs:** list which pack devices are walk-backed and why the rest are generated ([#3506](https://github.com/MustardSeedNetworks/niac-go/issues/3506)) ([18aaf87](https://github.com/MustardSeedNetworks/niac-go/commit/18aaf87136bb04fc5e57b274ad3cecd4de63409f))


### Miscellaneous

* **deps:** lock file maintenance ([#3509](https://github.com/MustardSeedNetworks/niac-go/issues/3509)) ([bf723e9](https://github.com/MustardSeedNetworks/niac-go/commit/bf723e9476ba4e808e551e3876fd555af7a77cab))

## [0.150.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.10...v0.150.0) (2026-12-14)


### Features

* **scenario:** declare the baseline conditions a pack's recorded walks carry ([#3496](https://github.com/MustardSeedNetworks/niac-go/issues/3496)) ([35cb437](https://github.com/MustardSeedNetworks/niac-go/commit/35cb43734818a09b08e169e937a12209cb82a5f4)), closes [#3488](https://github.com/MustardSeedNetworks/niac-go/issues/3488)
* **ui:** manage attachment policies in Settings with live reload ([#3499](https://github.com/MustardSeedNetworks/niac-go/issues/3499)) ([8649dc6](https://github.com/MustardSeedNetworks/niac-go/commit/8649dc654ece08eec574b64606ecb0f45d3798e6)), closes [#3378](https://github.com/MustardSeedNetworks/niac-go/issues/3378)


### Bug Fixes

* **windows:** write the service's credential store with the service's trust ([#3494](https://github.com/MustardSeedNetworks/niac-go/issues/3494)) ([b26ceb0](https://github.com/MustardSeedNetworks/niac-go/commit/b26ceb07f67c856fe976021ce7f706203da82b1d)), closes [#3489](https://github.com/MustardSeedNetworks/niac-go/issues/3489)


### Code Refactoring

* **auth:** adopt foundation pkg/stepup for the password step-up ([#3504](https://github.com/MustardSeedNetworks/niac-go/issues/3504)) ([f0752ed](https://github.com/MustardSeedNetworks/niac-go/commit/f0752edd714a877172cd5d418ad29cdc36b29ba7)), closes [#3501](https://github.com/MustardSeedNetworks/niac-go/issues/3501)


### Documentation

* give every root command a web UI action or a reason it stays ([#3503](https://github.com/MustardSeedNetworks/niac-go/issues/3503)) ([b1229f2](https://github.com/MustardSeedNetworks/niac-go/commit/b1229f2b07c8511c819d1aeb3005ba0a89d7c28e)), closes [#3380](https://github.com/MustardSeedNetworks/niac-go/issues/3380)

## [0.149.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.9...v0.149.10) (2026-12-14)


### Bug Fixes

* **upgrade:** migrate saved sessions where the Windows service stages them ([#3495](https://github.com/MustardSeedNetworks/niac-go/issues/3495)) ([1eb4d88](https://github.com/MustardSeedNetworks/niac-go/commit/1eb4d88a7ebd32aea8cf6c288309b10007b395d0)), closes [#3492](https://github.com/MustardSeedNetworks/niac-go/issues/3492)


### Miscellaneous

* **deps:** lock file maintenance ([#3487](https://github.com/MustardSeedNetworks/niac-go/issues/3487)) ([cac7a6c](https://github.com/MustardSeedNetworks/niac-go/commit/cac7a6c4ba4a7b6b18b8de6fdd36e52c72be2cbb))
* **deps:** update node.js to v26.15.0 ([#3485](https://github.com/MustardSeedNetworks/niac-go/issues/3485)) ([11dc30a](https://github.com/MustardSeedNetworks/niac-go/commit/11dc30acc5c68ff8d9490b6ee5e7c485d5f5ae1f))

## [0.149.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.8...v0.149.9) (2026-12-13)


### Bug Fixes

* **deps:** update fontsource monorepo ([#3481](https://github.com/MustardSeedNetworks/niac-go/issues/3481)) ([77ac200](https://github.com/MustardSeedNetworks/niac-go/commit/77ac2004d90863bf4635ec0a0e175b33b7b35f7f))


### Miscellaneous

* **deps:** update dependency lint-staged to v17.7.0 ([#3482](https://github.com/MustardSeedNetworks/niac-go/issues/3482)) ([710ea9e](https://github.com/MustardSeedNetworks/niac-go/commit/710ea9ee0b4383ed7f93d87545551918f19d7a51))

## [0.149.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.7...v0.149.8) (2026-12-13)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.6 ([#3478](https://github.com/MustardSeedNetworks/niac-go/issues/3478)) ([239c718](https://github.com/MustardSeedNetworks/niac-go/commit/239c718699763410c71e0f2b3e2e4032cdad7f5d))

## [0.149.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.6...v0.149.7) (2026-12-13)


### Bug Fixes

* **deps:** update dependency @fontsource-variable/manrope to v5.3.1 ([#3476](https://github.com/MustardSeedNetworks/niac-go/issues/3476)) ([4070e58](https://github.com/MustardSeedNetworks/niac-go/commit/4070e583738c59b68e0e5ae5fbc513cf0588a6dd))

## [0.149.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.5...v0.149.6) (2026-12-13)


### Miscellaneous

* **deps:** lock file maintenance ([#3475](https://github.com/MustardSeedNetworks/niac-go/issues/3475)) ([3faf01a](https://github.com/MustardSeedNetworks/niac-go/commit/3faf01a1ecd4d265bf4d708a9cf6c2edf82e8f58))

## [0.149.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.4...v0.149.5) (2026-12-13)


### Bug Fixes

* **deps:** update dependency valibot to v1.6.0 ([#3472](https://github.com/MustardSeedNetworks/niac-go/issues/3472)) ([46753b5](https://github.com/MustardSeedNetworks/niac-go/commit/46753b588e9d357a9eddab5d74f23c16b2998ee8))


### Miscellaneous

* **deps:** lock file maintenance ([#3473](https://github.com/MustardSeedNetworks/niac-go/issues/3473)) ([574cfae](https://github.com/MustardSeedNetworks/niac-go/commit/574cfae5f0b09040e11872c4f484eece4eb53c1a))

## [0.149.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.3...v0.149.4) (2026-12-13)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.93.0 ([#3470](https://github.com/MustardSeedNetworks/niac-go/issues/3470)) ([19df846](https://github.com/MustardSeedNetworks/niac-go/commit/19df8463c8f72fc8e4e6520ed46b50fb2e317bda))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.6.10 ([#3443](https://github.com/MustardSeedNetworks/niac-go/issues/3443)) ([f0a42df](https://github.com/MustardSeedNetworks/niac-go/commit/f0a42dfb646f04cf94cab3518ee2c9199f1ede6a))

## [0.149.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.2...v0.149.3) (2026-12-13)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.88.0 ([#3468](https://github.com/MustardSeedNetworks/niac-go/issues/3468)) ([369a473](https://github.com/MustardSeedNetworks/niac-go/commit/369a473da6e2be2888de9a56a81276ae6ce63c2e))

## [0.149.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.1...v0.149.2) (2026-12-13)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.97.0 ([#3466](https://github.com/MustardSeedNetworks/niac-go/issues/3466)) ([0bb6f97](https://github.com/MustardSeedNetworks/niac-go/commit/0bb6f971dda8ea15d6512f8f66d24a39378d84ef))

## [0.149.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.149.0...v0.149.1) (2026-12-13)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.5 ([#3464](https://github.com/MustardSeedNetworks/niac-go/issues/3464)) ([75ab65f](https://github.com/MustardSeedNetworks/niac-go/commit/75ab65f4f90cbcf0f50ba8c3812efe5e1d16ea50))

## [0.149.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.148.0...v0.149.0) (2026-12-13)


### Features

* **packs:** replay real walks for UPS, NAS, server, controller, office printer and OLT ([#3461](https://github.com/MustardSeedNetworks/niac-go/issues/3461)) ([f42e28a](https://github.com/MustardSeedNetworks/niac-go/commit/f42e28aa28f4ae090bce120862d5ff383be604b1))


### Miscellaneous

* **deps:** update goreleaser/goreleaser-cross docker tag to v1.27.3-6-v2.20.5 ([#3452](https://github.com/MustardSeedNetworks/niac-go/issues/3452)) ([9f0517f](https://github.com/MustardSeedNetworks/niac-go/commit/9f0517f8a67f742ce8470c0c1654de676499e4c5))

## [0.148.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.147.1...v0.148.0) (2026-12-11)


### Features

* **scenario:** replay real SNMP walks under the packs' firewalls, hypervisors and PDUs ([#3458](https://github.com/MustardSeedNetworks/niac-go/issues/3458)) ([3039a5d](https://github.com/MustardSeedNetworks/niac-go/commit/3039a5d159e72c9d7b0a36bd1e89f12370920ee6)), closes [#3457](https://github.com/MustardSeedNetworks/niac-go/issues/3457)


### Bug Fixes

* **ui:** abort in-flight requests as the page navigates away so WebKit does not log them ([#3456](https://github.com/MustardSeedNetworks/niac-go/issues/3456)) ([04decad](https://github.com/MustardSeedNetworks/niac-go/commit/04decadcc38d91deb6f5fefdd144d552dc5edc6d))

## [0.147.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.147.0...v0.147.1) (2026-12-11)


### Bug Fixes

* **lab:** deploy-validate explains an unclaimed daemon, stops on a failed copy, restores the release ([#3441](https://github.com/MustardSeedNetworks/niac-go/issues/3441)) ([95f1230](https://github.com/MustardSeedNetworks/niac-go/commit/95f1230baea9a4406f1fc81b086e793ee03f70ef)), closes [#3440](https://github.com/MustardSeedNetworks/niac-go/issues/3440)
* **release:** unpack the Npcap SDK with PowerShell on Windows builders ([#3454](https://github.com/MustardSeedNetworks/niac-go/issues/3454)) ([64b6b61](https://github.com/MustardSeedNetworks/niac-go/commit/64b6b6183184e10bec226bf355ea57b0df7a370a)), closes [#3453](https://github.com/MustardSeedNetworks/niac-go/issues/3453)

## [0.147.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.146.1...v0.147.0) (2026-12-11)


### Features

* **daemon:** restart NIAC from Settings, re-executed in place ([#3402](https://github.com/MustardSeedNetworks/niac-go/issues/3402)) ([23d1127](https://github.com/MustardSeedNetworks/niac-go/commit/23d11270d6f0d27400a136912de0dba8813580a3))


### Bug Fixes

* **deps:** update module golang.org/x/net to v0.64.0 [security] ([#3446](https://github.com/MustardSeedNetworks/niac-go/issues/3446)) ([3671741](https://github.com/MustardSeedNetworks/niac-go/commit/3671741f42e84d49f588e0232ce5a2282a253363))

## [0.146.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.146.0...v0.146.1) (2026-12-11)


### Miscellaneous

* **deps:** lock file maintenance ([#3447](https://github.com/MustardSeedNetworks/niac-go/issues/3447)) ([c1271aa](https://github.com/MustardSeedNetworks/niac-go/commit/c1271aaa2a8a0576090668b0c7f715f50ffd37b9))

## [0.146.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.145.0...v0.146.0) (2026-12-11)


### ⚠ BREAKING CHANGES

* **scenarios:** niac scenario show/use/apply no longer know captured-pair, captured-switch or resource-pressure.

### Features

* **scenarios:** ship only the eight scenario built-ins and retire old library copies ([#3442](https://github.com/MustardSeedNetworks/niac-go/issues/3442)) ([7795c6c](https://github.com/MustardSeedNetworks/niac-go/commit/7795c6c45f685165333543baf560b2da9f0b9968)), closes [#3435](https://github.com/MustardSeedNetworks/niac-go/issues/3435)


### Bug Fixes

* **daemon:** warn when the host NIC takes a simulated IPv6 address ([#3436](https://github.com/MustardSeedNetworks/niac-go/issues/3436)) ([dfbabe6](https://github.com/MustardSeedNetworks/niac-go/commit/dfbabe6625642617fb0797b81a0f49775e9705ce))
* **ui:** the connection picker offers every mode; an unapproved one is approved in the same dialog ([#3431](https://github.com/MustardSeedNetworks/niac-go/issues/3431)) ([d74a3a2](https://github.com/MustardSeedNetworks/niac-go/commit/d74a3a2476fe0b84bfad9e61e0eba05846089d04))


### Tests

* **ui:** sweep every page and control, idle and running, and fix what breaks ([#3428](https://github.com/MustardSeedNetworks/niac-go/issues/3428)) ([65207d7](https://github.com/MustardSeedNetworks/niac-go/commit/65207d7e93e65080837a6661c5447801e0bd45bb))


### Miscellaneous

* **deps:** lock file maintenance ([#3444](https://github.com/MustardSeedNetworks/niac-go/issues/3444)) ([98a2bf2](https://github.com/MustardSeedNetworks/niac-go/commit/98a2bf2868cd32aacbabbfec160aba41de07faa8))

## [0.145.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.144.2...v0.145.0) (2026-12-10)


### Features

* **ui:** one Start panel, a tidy port list, and a sidebar that fits a laptop ([#3388](https://github.com/MustardSeedNetworks/niac-go/issues/3388)) ([7cff8af](https://github.com/MustardSeedNetworks/niac-go/commit/7cff8af6b1e5d771b881a38e8aa4c9fa806ac26e))


### Bug Fixes

* **ftp:** enforce accounts and serve passive and active data connections ([#3432](https://github.com/MustardSeedNetworks/niac-go/issues/3432)) ([057e9be](https://github.com/MustardSeedNetworks/niac-go/commit/057e9be5878f5240b99789e8057715d3d50d5e82))
* **ui:** reload a tab whose page chunks an upgrade removed ([#3400](https://github.com/MustardSeedNetworks/niac-go/issues/3400)) ([e32f869](https://github.com/MustardSeedNetworks/niac-go/commit/e32f869fd0518caef448522cef794a7247a283eb)), closes [#3398](https://github.com/MustardSeedNetworks/niac-go/issues/3398)
* **upgrade:** migrate saved scenarios to the current schema at daemon start ([#3426](https://github.com/MustardSeedNetworks/niac-go/issues/3426)) ([0aa01fb](https://github.com/MustardSeedNetworks/niac-go/commit/0aa01fbad3f68084553b0329b374737c15667ccf)), closes [#3422](https://github.com/MustardSeedNetworks/niac-go/issues/3422)

## [0.144.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.144.1...v0.144.2) (2026-12-10)


### Bug Fixes

* **api,ui:** give a slow start time to answer, never retry it, and say what Start is doing ([#3395](https://github.com/MustardSeedNetworks/niac-go/issues/3395)) ([34ae729](https://github.com/MustardSeedNetworks/niac-go/commit/34ae7295e92757391038782cabe28743080543d0)), closes [#3393](https://github.com/MustardSeedNetworks/niac-go/issues/3393)
* **cli:** installed data dir under sudo, attachment-policy remove/replace with live reload, install-ca old roots ([#3361](https://github.com/MustardSeedNetworks/niac-go/issues/3361)) ([ffc9b8a](https://github.com/MustardSeedNetworks/niac-go/commit/ffc9b8a8e404280f46ee774bb61e961a7cc3c1d7))
* **protocols:** never lease to the NIAC host's own NIC ([#3375](https://github.com/MustardSeedNetworks/niac-go/issues/3375)) ([ccdc15f](https://github.com/MustardSeedNetworks/niac-go/commit/ccdc15f036c33a713ad28f3899eef50e1ce27401)), closes [#3355](https://github.com/MustardSeedNetworks/niac-go/issues/3355)
* **scenario:** fit every pack resolver name in a tester's DNS lookup field ([#3421](https://github.com/MustardSeedNetworks/niac-go/issues/3421)) ([1cfaf26](https://github.com/MustardSeedNetworks/niac-go/commit/1cfaf2610223700ee369c83cbffd1da0c28f8d97)), closes [#3366](https://github.com/MustardSeedNetworks/niac-go/issues/3366)

## [0.144.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.144.0...v0.144.1) (2026-12-10)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.87.0 ([#3417](https://github.com/MustardSeedNetworks/niac-go/issues/3417)) ([a00342e](https://github.com/MustardSeedNetworks/niac-go/commit/a00342e27d7fa912d2ff5b36fff6d9508a1d1735))


### Miscellaneous

* **deps:** update pre-commit hook koalaman/shellcheck-precommit to v0.12.0 ([#3416](https://github.com/MustardSeedNetworks/niac-go/issues/3416)) ([4939548](https://github.com/MustardSeedNetworks/niac-go/commit/4939548fd24e5770250dfb0ef55724ed899bee46))

## [0.144.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.143.3...v0.144.0) (2026-12-10)


### ⚠ BREAKING CHANGES

* **scenario:** the dhcp key domain_name_server is replaced by the list domain_name_servers, and the API fields domainNameServer (request) and dns (response) by domainNameServers.

### Features

* **scenario:** secondary DNS server per pack site; DHCP offers primary and secondary ([#3362](https://github.com/MustardSeedNetworks/niac-go/issues/3362)) ([4313457](https://github.com/MustardSeedNetworks/niac-go/commit/431345705bdff2f1c9ca854e9f15cc046bf03115))

## [0.143.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.143.2...v0.143.3) (2026-12-10)


### Bug Fixes

* **deps:** update module golang.org/x/sys to v0.51.0 ([#3410](https://github.com/MustardSeedNetworks/niac-go/issues/3410)) ([2b54ef6](https://github.com/MustardSeedNetworks/niac-go/commit/2b54ef64a5b59eddfabd3251401f4c54f8dbd222))
* **reflector:** release delayed replies at their deadline ([#3411](https://github.com/MustardSeedNetworks/niac-go/issues/3411)) ([0fc0d7d](https://github.com/MustardSeedNetworks/niac-go/commit/0fc0d7d4423384105477e497f32bc8d6b76b1660)), closes [#2655](https://github.com/MustardSeedNetworks/niac-go/issues/2655)

## [0.143.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.143.1...v0.143.2) (2026-12-10)


### Miscellaneous

* **deps:** lock file maintenance ([#3412](https://github.com/MustardSeedNetworks/niac-go/issues/3412)) ([f304d39](https://github.com/MustardSeedNetworks/niac-go/commit/f304d395507e8229ae383f04866c4227786394a3))

## [0.143.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.143.0...v0.143.1) (2026-12-09)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.86.0 ([#3407](https://github.com/MustardSeedNetworks/niac-go/issues/3407)) ([569dcc8](https://github.com/MustardSeedNetworks/niac-go/commit/569dcc8af90fc4e58f1f73bd8125bec0857baeaa))
* **ui:** say scenario and port on the Simulation page, and name the running scenario in the sidebar ([#3401](https://github.com/MustardSeedNetworks/niac-go/issues/3401)) ([a4ea199](https://github.com/MustardSeedNetworks/niac-go/commit/a4ea199fdfa87706a2ad69d34eadab2d59006f3e))


### Miscellaneous

* **deps:** update dependency @vitejs/plugin-react to v6.3.1 ([#3406](https://github.com/MustardSeedNetworks/niac-go/issues/3406)) ([df7313c](https://github.com/MustardSeedNetworks/niac-go/commit/df7313cf31a3a2dad0c861bcbed6397c019f6d33))

## [0.143.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.142.0...v0.143.0) (2026-12-09)


### Features

* **attachment:** record Linux interface approvals through a root helper socket ([#3373](https://github.com/MustardSeedNetworks/niac-go/issues/3373)) ([5bae6cb](https://github.com/MustardSeedNetworks/niac-go/commit/5bae6cb77d9ad1a6c2fa69105357d541c099567c))


### Bug Fixes

* **ui:** name nav items for what a newcomer wants, not how NIAC builds them ([#3405](https://github.com/MustardSeedNetworks/niac-go/issues/3405)) ([d5f655d](https://github.com/MustardSeedNetworks/niac-go/commit/d5f655d66d2e89d22f98d960491691e7a9924f46)), closes [#3404](https://github.com/MustardSeedNetworks/niac-go/issues/3404)


### Performance Improvements

* **api:** name a shipped pack's attachment from its definition, not by generating it ([#3391](https://github.com/MustardSeedNetworks/niac-go/issues/3391)) ([2163160](https://github.com/MustardSeedNetworks/niac-go/commit/2163160bb7a1755964583d70da3e3cf2bb41c8ad)), closes [#3385](https://github.com/MustardSeedNetworks/niac-go/issues/3385)


### Tests

* **wiretest:** run the SLAAC/RA client tests on macOS over the feth pair ([#3392](https://github.com/MustardSeedNetworks/niac-go/issues/3392)) ([a12e04c](https://github.com/MustardSeedNetworks/niac-go/commit/a12e04c2a846d03d209c1752f5b58f8eb2331d9e))

## [0.142.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.141.1...v0.142.0) (2026-12-09)


### Features

* **reflector:** reflect Stem test-master signatures ([#3394](https://github.com/MustardSeedNetworks/niac-go/issues/3394)) ([cc22660](https://github.com/MustardSeedNetworks/niac-go/commit/cc226606921f272374dc2270986f4d4b7f33fa35))
* **ui:** trust NIAC's certificate from the browser with a download ([#3399](https://github.com/MustardSeedNetworks/niac-go/issues/3399)) ([9358ba6](https://github.com/MustardSeedNetworks/niac-go/commit/9358ba6477f66549870684a1acadfdc0adcfa950)), closes [#3376](https://github.com/MustardSeedNetworks/niac-go/issues/3376)


### Bug Fixes

* **ui:** setup and recovery pages show the exact host command to run ([#3396](https://github.com/MustardSeedNetworks/niac-go/issues/3396)) ([7565509](https://github.com/MustardSeedNetworks/niac-go/commit/75655095d88d171070294c33035ba3b2b8b1cddd)), closes [#3379](https://github.com/MustardSeedNetworks/niac-go/issues/3379)

## [0.141.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.141.0...v0.141.1) (2026-12-09)


### Tests

* **capture:** freeze the playback clock in timing-delay tests ([#3367](https://github.com/MustardSeedNetworks/niac-go/issues/3367)) ([7f2e158](https://github.com/MustardSeedNetworks/niac-go/commit/7f2e1588cb74c1cdc29c43b59a3cc33e9966337e)), closes [#2714](https://github.com/MustardSeedNetworks/niac-go/issues/2714)
* **ui:** warm the ErrorInjectionPanel render before the first timed assertion ([#3397](https://github.com/MustardSeedNetworks/niac-go/issues/3397)) ([a9ec46a](https://github.com/MustardSeedNetworks/niac-go/commit/a9ec46ad7a01b4500b75a20ad94bb4940f263bc2))

## [0.141.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.140.1...v0.141.0) (2026-12-09)


### ⚠ BREAKING CHANGES

* **auth:** password step-up for host actions; interface approval asks for it ([#3374](https://github.com/MustardSeedNetworks/niac-go/issues/3374))

### Features

* **auth:** password step-up for host actions; interface approval asks for it ([#3374](https://github.com/MustardSeedNetworks/niac-go/issues/3374)) ([04a2df8](https://github.com/MustardSeedNetworks/niac-go/commit/04a2df81c7c5d8d56e2fa315c3c1a1ae1ebaca19))


### Bug Fixes

* **ui:** name the running scenario, say what a tester sees, keep Stop in reach ([#3381](https://github.com/MustardSeedNetworks/niac-go/issues/3381)) ([5e867a0](https://github.com/MustardSeedNetworks/niac-go/commit/5e867a01c992c2f84ffd2debbedd9e0af643b9e4)), closes [#3370](https://github.com/MustardSeedNetworks/niac-go/issues/3370)


### Tests

* **wiretest:** read each DHCP exchange from its own capture handle ([#3384](https://github.com/MustardSeedNetworks/niac-go/issues/3384)) ([4ebc291](https://github.com/MustardSeedNetworks/niac-go/commit/4ebc2918672818fb56b33876553e3774971a21ee)), closes [#3382](https://github.com/MustardSeedNetworks/niac-go/issues/3382)

## [0.140.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.140.0...v0.140.1) (2026-12-09)


### Bug Fixes

* **capture:** reopen a capture that stops after a link drop, report it ([#3354](https://github.com/MustardSeedNetworks/niac-go/issues/3354)) ([d85c45c](https://github.com/MustardSeedNetworks/niac-go/commit/d85c45cb2d37b518e121fcd948db36ea09da330b))
* **protocols:** answer duplicate_ip for untagged ARP on an access attachment ([#3364](https://github.com/MustardSeedNetworks/niac-go/issues/3364)) ([2a2d732](https://github.com/MustardSeedNetworks/niac-go/commit/2a2d73209acb4692971c98b20ce0c6043213c75d))
* **ui:** keep Start beside the Simulation pickers and collapse the preview ([#3356](https://github.com/MustardSeedNetworks/niac-go/issues/3356)) ([760ec21](https://github.com/MustardSeedNetworks/niac-go/commit/760ec212ca8d5f6c5e520d15f57cb4af7edfc19c))


### Tests

* **wiretest:** serve every pack on a macOS feth wire, diff it vs Linux ([#3345](https://github.com/MustardSeedNetworks/niac-go/issues/3345)) ([f80cf23](https://github.com/MustardSeedNetworks/niac-go/commit/f80cf231ee54cbf06cb39f21e644ffaff1cf94c9))


### Miscellaneous

* **deps:** update frontend toolchain ([#3306](https://github.com/MustardSeedNetworks/niac-go/issues/3306)) ([1094e6f](https://github.com/MustardSeedNetworks/niac-go/commit/1094e6faf464bee6e21ddddc9f21a7efd30ce057))

## [0.140.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.139.0...v0.140.0) (2026-12-09)


### Features

* **attachment:** approve a host interface from the Simulation page and CLI ([#3352](https://github.com/MustardSeedNetworks/niac-go/issues/3352)) ([13dca14](https://github.com/MustardSeedNetworks/niac-go/commit/13dca14ead500994014210e3e93563bd96475f5b))

## [0.139.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.138.1...v0.139.0) (2026-12-09)


### Features

* **scenario:** promise seed's poe collector rows in the manifest ([#3342](https://github.com/MustardSeedNetworks/niac-go/issues/3342)) ([af435b2](https://github.com/MustardSeedNetworks/niac-go/commit/af435b296d580c5e09b2942c4505f2b4f10af1c2)), closes [#3341](https://github.com/MustardSeedNetworks/niac-go/issues/3341)


### Bug Fixes

* **ci:** set up the administrator before the docker validation's first run ([#3350](https://github.com/MustardSeedNetworks/niac-go/issues/3350)) ([e6838d8](https://github.com/MustardSeedNetworks/niac-go/commit/e6838d81da97aa36a0f43d641a7d3c6146205d5a)), closes [#3349](https://github.com/MustardSeedNetworks/niac-go/issues/3349)


### Miscellaneous

* **deps:** lock file maintenance ([#3246](https://github.com/MustardSeedNetworks/niac-go/issues/3246)) ([9da8575](https://github.com/MustardSeedNetworks/niac-go/commit/9da857568b2a44bd4769ad0acc3d6507099c3520))

## [0.138.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.138.0...v0.138.1) (2026-12-09)


### Bug Fixes

* **ci:** fail the release unless it builds with the go.mod Go version ([#3337](https://github.com/MustardSeedNetworks/niac-go/issues/3337)) ([#3338](https://github.com/MustardSeedNetworks/niac-go/issues/3338)) ([7a0d5b8](https://github.com/MustardSeedNetworks/niac-go/commit/7a0d5b8163de5b0d30736007ebf43933e27b66e0))

## [0.138.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.137.3...v0.138.0) (2026-12-09)


### ⚠ BREAKING CHANGES

* **api:** the CLI no longer works against a daemon that has no administrator; set one up first (`niac setup --generate-password`).

### Features

* **api:** the local CLI credential is a session bound to the account ([#3322](https://github.com/MustardSeedNetworks/niac-go/issues/3322)) ([2f3cc62](https://github.com/MustardSeedNetworks/niac-go/commit/2f3cc620c065c9d3087c39ae2f06b2c1492872fc)), closes [#3295](https://github.com/MustardSeedNetworks/niac-go/issues/3295)

## [0.137.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.137.2...v0.137.3) (2026-12-09)


### Bug Fixes

* **deps:** move to Go 1.27.5 for stdlib CVE-2026-97047 / CVE-2026-97044 ([#3333](https://github.com/MustardSeedNetworks/niac-go/issues/3333)) ([ca42cca](https://github.com/MustardSeedNetworks/niac-go/commit/ca42ccaa027b0bfb17db114d90fbc7a1613320c7))
* **logging:** errors and warnings on stderr ([#3336](https://github.com/MustardSeedNetworks/niac-go/issues/3336)) ([7627bd7](https://github.com/MustardSeedNetworks/niac-go/commit/7627bd73add4cb2513bd1fc429c60a77c21a96a0)), closes [#3335](https://github.com/MustardSeedNetworks/niac-go/issues/3335)
* **logging:** redact console diagnostics and recovered panics ([#3331](https://github.com/MustardSeedNetworks/niac-go/issues/3331)) ([a878551](https://github.com/MustardSeedNetworks/niac-go/commit/a8785511483cc0b139e0d50f6a893c1842fb631e)), closes [#3330](https://github.com/MustardSeedNetworks/niac-go/issues/3330)

## [0.137.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.137.1...v0.137.2) (2026-12-09)


### Bug Fixes

* **wizard:** keep focus while typing behaviour timeline and phase names ([#3325](https://github.com/MustardSeedNetworks/niac-go/issues/3325)) ([de26992](https://github.com/MustardSeedNetworks/niac-go/commit/de26992dfdbb8273436e47af6369880d9bff7ad4))


### Miscellaneous

* **deps:** update actions/setup-node action to v7.2.0 ([#3327](https://github.com/MustardSeedNetworks/niac-go/issues/3327)) ([38f57e2](https://github.com/MustardSeedNetworks/niac-go/commit/38f57e260a68fc13240997c5f17f3259c4586f01))

## [0.137.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.137.0...v0.137.1) (2026-12-09)


### Bug Fixes

* **deps:** update dependency tailwind-merge to v3.7.3 ([#3324](https://github.com/MustardSeedNetworks/niac-go/issues/3324)) ([a0793d8](https://github.com/MustardSeedNetworks/niac-go/commit/a0793d88abb366f3f8d96ce4933f7b0e18761a39))

## [0.137.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.136.2...v0.137.0) (2026-12-09)


### Features

* **wizard:** author station roams in the behaviour composer (W1) ([#3319](https://github.com/MustardSeedNetworks/niac-go/issues/3319)) ([8aee6b1](https://github.com/MustardSeedNetworks/niac-go/commit/8aee6b1d9dfee5930d8a23991928ed478d69a676))


### Bug Fixes

* **snmp:** bad_mask replaces the connected route; faults round up ([#3318](https://github.com/MustardSeedNetworks/niac-go/issues/3318)) ([44aa97a](https://github.com/MustardSeedNetworks/niac-go/commit/44aa97a923db1686c8f53a6520303316a8b5aa23))


### Code Refactoring

* **api:** rate limiting and client address from foundation ([#3312](https://github.com/MustardSeedNetworks/niac-go/issues/3312)) ([7781bb5](https://github.com/MustardSeedNetworks/niac-go/commit/7781bb51a7ca1d252755c155ef6c202395785cac))


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.14 ([#3321](https://github.com/MustardSeedNetworks/niac-go/issues/3321)) ([2aa5672](https://github.com/MustardSeedNetworks/niac-go/commit/2aa5672634955b1b342af216f591271ddef9f671))

## [0.136.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.136.1...v0.136.2) (2026-12-09)


### Bug Fixes

* **deps:** foundation v0.41.0 for the redactor ordering fix ([#3315](https://github.com/MustardSeedNetworks/niac-go/issues/3315)) ([1e1c68d](https://github.com/MustardSeedNetworks/niac-go/commit/1e1c68d9146accea645979112047117560b7deee)), closes [#3314](https://github.com/MustardSeedNetworks/niac-go/issues/3314)


### Performance Improvements

* **ui:** lay out the topology in a worker, fetch only what it draws ([#3313](https://github.com/MustardSeedNetworks/niac-go/issues/3313)) ([8deefc1](https://github.com/MustardSeedNetworks/niac-go/commit/8deefc14a591cae286ea5de8cd0b720aa9153a63))


### Miscellaneous

* **deps:** update storybook monorepo to v10.6.10 ([#3307](https://github.com/MustardSeedNetworks/niac-go/issues/3307)) ([8baf76c](https://github.com/MustardSeedNetworks/niac-go/commit/8baf76c1e6fcd8a7b17881064826ecde70933e76))

## [0.136.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.136.0...v0.136.1) (2026-12-09)


### Code Refactoring

* **support:** scrub and redact logs through foundation pkg/redact ([#3311](https://github.com/MustardSeedNetworks/niac-go/issues/3311)) ([8d882ed](https://github.com/MustardSeedNetworks/niac-go/commit/8d882edd48a8691991d57b618db2720b9682b313)), closes [#3300](https://github.com/MustardSeedNetworks/niac-go/issues/3300)


### Tests

* **auth:** cover middleware credential, scope and rate-limit flow ([#3298](https://github.com/MustardSeedNetworks/niac-go/issues/3298)) ([050c70a](https://github.com/MustardSeedNetworks/niac-go/commit/050c70a433b21bd3bada9a447dd183408ff28492)), closes [#3297](https://github.com/MustardSeedNetworks/niac-go/issues/3297)


### Continuous Integration

* **checks:** run the shared repo checks from .github (G-21) ([#3301](https://github.com/MustardSeedNetworks/niac-go/issues/3301)) ([6cd1514](https://github.com/MustardSeedNetworks/niac-go/commit/6cd1514af2523192aea05095a2eb43a4ae80bcba)), closes [#3296](https://github.com/MustardSeedNetworks/niac-go/issues/3296)


### Miscellaneous

* **deps:** adopt foundation v0.38.0 and apierr.WriteJSON ([#3304](https://github.com/MustardSeedNetworks/niac-go/issues/3304)) ([b0af613](https://github.com/MustardSeedNetworks/niac-go/commit/b0af61304b3b2bf262d05c8fe4195f278be1fcb6)), closes [#3299](https://github.com/MustardSeedNetworks/niac-go/issues/3299)
* **deps:** update dependency @chromatic-com/storybook to v5.6.1 ([#3302](https://github.com/MustardSeedNetworks/niac-go/issues/3302)) ([eb3ec24](https://github.com/MustardSeedNetworks/niac-go/commit/eb3ec2453c204257455a52f973f86e50f18bb057))
* **deps:** update dependency i18next-cli to v1.96.1 ([#3303](https://github.com/MustardSeedNetworks/niac-go/issues/3303)) ([bf48e10](https://github.com/MustardSeedNetworks/niac-go/commit/bf48e10449bb72425d22a13422d8ac11c52d3726))

## [0.136.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.135.1...v0.136.0) (2026-12-08)


### Features

* **api:** answer every API failure with foundation apierr ([#3290](https://github.com/MustardSeedNetworks/niac-go/issues/3290)) ([c1237f9](https://github.com/MustardSeedNetworks/niac-go/commit/c1237f94c7632dfc8f17dfecf0aee7bfda3fb246))


### Bug Fixes

* **daemon:** policy binds every scenario; a start never replaces one ([#3279](https://github.com/MustardSeedNetworks/niac-go/issues/3279)) ([b29a277](https://github.com/MustardSeedNetworks/niac-go/commit/b29a277553900cd7aece61e7977097997a1830e4)), closes [#3278](https://github.com/MustardSeedNetworks/niac-go/issues/3278)

## [0.135.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.135.0...v0.135.1) (2026-12-08)


### Code Refactoring

* **api:** serve /__version through foundation buildinfo and fingerprint via httpserver ([#3289](https://github.com/MustardSeedNetworks/niac-go/issues/3289)) ([e110eb9](https://github.com/MustardSeedNetworks/niac-go/commit/e110eb9f201213c01fdf8555bb2a8bce3d0b1cfd)), closes [#3288](https://github.com/MustardSeedNetworks/niac-go/issues/3288)


### Miscellaneous

* **deps:** go mod tidy after the foundation bump ([#3293](https://github.com/MustardSeedNetworks/niac-go/issues/3293)) ([1f0b374](https://github.com/MustardSeedNetworks/niac-go/commit/1f0b374c350e230075b9181097dca593c4342a16)), closes [#3292](https://github.com/MustardSeedNetworks/niac-go/issues/3292)

## [0.135.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.21...v0.135.0) (2026-12-08)


### Features

* **ui:** show every failed action inline with ActionError ([#3282](https://github.com/MustardSeedNetworks/niac-go/issues/3282)) ([7a2fc31](https://github.com/MustardSeedNetworks/niac-go/commit/7a2fc3194532a0b6d8368eb564f74d38f036554c))


### Code Refactoring

* **auth:** emit scope denials through foundation authlog ([#3283](https://github.com/MustardSeedNetworks/niac-go/issues/3283)) ([89ce160](https://github.com/MustardSeedNetworks/niac-go/commit/89ce16028b0ba033ec9196001d115acac5b41d52)), closes [#3250](https://github.com/MustardSeedNetworks/niac-go/issues/3250)


### Tests

* **scenario:** pin per-device protocol config in the pack parity table ([#3285](https://github.com/MustardSeedNetworks/niac-go/issues/3285)) ([103a242](https://github.com/MustardSeedNetworks/niac-go/commit/103a242d2a30cfc7aee70fbb12e62909314b3cc7)), closes [#3284](https://github.com/MustardSeedNetworks/niac-go/issues/3284)

## [0.134.21](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.20...v0.134.21) (2026-12-08)


### Documentation

* add make pr-check for the pr-body pre-check ([#3099](https://github.com/MustardSeedNetworks/niac-go/issues/3099)) ([f72bf07](https://github.com/MustardSeedNetworks/niac-go/commit/f72bf074d6f1421b14ad11641ae6609cf142b1d0))

## [0.134.20](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.19...v0.134.20) (2026-12-08)


### Bug Fixes

* **deps:** update go dependencies ([#2933](https://github.com/MustardSeedNetworks/niac-go/issues/2933)) ([c4f9e59](https://github.com/MustardSeedNetworks/niac-go/commit/c4f9e59aef448ed0715284eeb01ab3f6e1f4af2b))
* **install-ca:** uninstall sweeps every niac root; record before trusting ([#3260](https://github.com/MustardSeedNetworks/niac-go/issues/3260)) ([3f7f220](https://github.com/MustardSeedNetworks/niac-go/commit/3f7f220401d7dadf353e3b554fb5c8f237a876d5))

## [0.134.19](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.18...v0.134.19) (2026-12-08)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.85.0 ([#3275](https://github.com/MustardSeedNetworks/niac-go/issues/3275)) ([52790c3](https://github.com/MustardSeedNetworks/niac-go/commit/52790c31918a7cde6814245783aa677f19824367))

## [0.134.18](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.17...v0.134.18) (2026-12-08)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.84.0 ([#3274](https://github.com/MustardSeedNetworks/niac-go/issues/3274)) ([b02cd55](https://github.com/MustardSeedNetworks/niac-go/commit/b02cd5574f6fe239862acf5716880ad20a35e558))


### Miscellaneous

* **deps:** update node.js to v26.14.0 ([#3272](https://github.com/MustardSeedNetworks/niac-go/issues/3272)) ([dee605b](https://github.com/MustardSeedNetworks/niac-go/commit/dee605b3ba1d778d2bc6879a4a7f1f36453c9c06))

## [0.134.17](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.16...v0.134.17) (2026-12-08)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.96.0 ([#3270](https://github.com/MustardSeedNetworks/niac-go/issues/3270)) ([6f60916](https://github.com/MustardSeedNetworks/niac-go/commit/6f60916695c20ed5172eabf898507f852038a612))

## [0.134.16](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.15...v0.134.16) (2026-12-08)


### Miscellaneous

* **deps:** update commitlint monorepo to v21.3.0 ([#3268](https://github.com/MustardSeedNetworks/niac-go/issues/3268)) ([6914f97](https://github.com/MustardSeedNetworks/niac-go/commit/6914f97ad1c4f05484ee7087caeee15258050cae))

## [0.134.15](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.14...v0.134.15) (2026-12-08)


### Bug Fixes

* **deps:** update dependency tailwind-merge to v3.7.2 ([#3266](https://github.com/MustardSeedNetworks/niac-go/issues/3266)) ([dc35685](https://github.com/MustardSeedNetworks/niac-go/commit/dc3568563aa897e4797e0cf4468457aabafc3d3f))

## [0.134.14](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.13...v0.134.14) (2026-12-08)


### Bug Fixes

* **deps:** update dependency immer to v11.2.14 ([#3264](https://github.com/MustardSeedNetworks/niac-go/issues/3264)) ([7a50a6e](https://github.com/MustardSeedNetworks/niac-go/commit/7a50a6e9e1b0f37262ee8180d891a6233e72f035))

## [0.134.13](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.12...v0.134.13) (2026-12-08)


### Miscellaneous

* **deps:** update dependency lint-staged to v17.6.3 ([#3261](https://github.com/MustardSeedNetworks/niac-go/issues/3261)) ([8db384a](https://github.com/MustardSeedNetworks/niac-go/commit/8db384a5ad5eb6169899e32ca9cb4d0a1475d8cc))
* **deps:** update dependency postcss to v8.5.34 ([#3263](https://github.com/MustardSeedNetworks/niac-go/issues/3263)) ([484d770](https://github.com/MustardSeedNetworks/niac-go/commit/484d7708b09254ea0d1f22149fabfde67c3a09e3))

## [0.134.12](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.11...v0.134.12) (2026-12-07)


### Bug Fixes

* **install-ca:** one cert Locator for daemon and CLI; foundation truststore; installers offer trust ([#3223](https://github.com/MustardSeedNetworks/niac-go/issues/3223)) ([e709b7f](https://github.com/MustardSeedNetworks/niac-go/commit/e709b7f62c73ad38660ddce610f09345a263f8ae))

## [0.134.11](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.10...v0.134.11) (2026-12-07)


### Bug Fixes

* **auth:** the refused sign-in states the lockout rule; a lockout reads exactly like a wrong password ([#3255](https://github.com/MustardSeedNetworks/niac-go/issues/3255)) ([e27cf0f](https://github.com/MustardSeedNetworks/niac-go/commit/e27cf0f8413e4dc2ae4230d6e5023106fa16321a))
* **ci:** run the merge-queue ejection guard on merge_group ([#3253](https://github.com/MustardSeedNetworks/niac-go/issues/3253)) ([f9df968](https://github.com/MustardSeedNetworks/niac-go/commit/f9df968dbd3ab92ae097f1d4eb87b261ea3b60ab)), closes [#3251](https://github.com/MustardSeedNetworks/niac-go/issues/3251)
* **deps:** update frontend toolchain ([#3080](https://github.com/MustardSeedNetworks/niac-go/issues/3080)) ([b1ad0b4](https://github.com/MustardSeedNetworks/niac-go/commit/b1ad0b42616217b8b0e964abad820dd57434d436))

## [0.134.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.9...v0.134.10) (2026-12-07)


### Bug Fixes

* **daemon:** log scrubbed stop and forget causes; restore no-link sessions at startup ([#3225](https://github.com/MustardSeedNetworks/niac-go/issues/3225)) ([e511130](https://github.com/MustardSeedNetworks/niac-go/commit/e511130195063019e64673aa2a4c0435b6533f11))


### Documentation

* **roadmap:** reconcile ROADMAP and PLATFORM_MATRIX with the v1 plan ([#3249](https://github.com/MustardSeedNetworks/niac-go/issues/3249)) ([40fd10d](https://github.com/MustardSeedNetworks/niac-go/commit/40fd10df9543cd74aa99737806f60c8d9b490bf1)), closes [#3248](https://github.com/MustardSeedNetworks/niac-go/issues/3248)

## [0.134.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.8...v0.134.9) (2026-12-05)


### Bug Fixes

* **deps:** update dependency @codemirror/view to v6.44.2 ([#3243](https://github.com/MustardSeedNetworks/niac-go/issues/3243)) ([7940d38](https://github.com/MustardSeedNetworks/niac-go/commit/7940d38487fe1973c203354d5c30f4a88c81d2f7))
* **deps:** update dependency immer to v11.2.13 ([#3245](https://github.com/MustardSeedNetworks/niac-go/issues/3245)) ([8e21078](https://github.com/MustardSeedNetworks/niac-go/commit/8e2107847541c4b4123a34036e1fe88569477d0b))

## [0.134.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.7...v0.134.8) (2026-12-03)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.81.0 ([#3241](https://github.com/MustardSeedNetworks/niac-go/issues/3241)) ([4bf9d6b](https://github.com/MustardSeedNetworks/niac-go/commit/4bf9d6b585fc5b5491ceb169bda72d54b38cbb67))


### Miscellaneous

* **deps:** lock file maintenance ([#3242](https://github.com/MustardSeedNetworks/niac-go/issues/3242)) ([4b23566](https://github.com/MustardSeedNetworks/niac-go/commit/4b23566d9dba9a0cca2015edd7810ed3e8fa5c94))
* **deps:** update dependency rollup-plugin-visualizer to v7.3.0 ([#3239](https://github.com/MustardSeedNetworks/niac-go/issues/3239)) ([8767af8](https://github.com/MustardSeedNetworks/niac-go/commit/8767af834c786ec9b6191404e2ab05dbe39ee345))

## [0.134.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.6...v0.134.7) (2026-12-03)


### Bug Fixes

* **deps:** update dependency react-router to v8.5.3 ([#3236](https://github.com/MustardSeedNetworks/niac-go/issues/3236)) ([8b87c52](https://github.com/MustardSeedNetworks/niac-go/commit/8b87c52555df814e40e87fef1e6c0a17f1c5b953))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.95.3 ([#3238](https://github.com/MustardSeedNetworks/niac-go/issues/3238)) ([9d2c6e0](https://github.com/MustardSeedNetworks/niac-go/commit/9d2c6e0d9e241156c2baa1bcaa3daabbd70610e2))

## [0.134.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.5...v0.134.6) (2026-12-03)


### Bug Fixes

* **deps:** update codemirror ([#3234](https://github.com/MustardSeedNetworks/niac-go/issues/3234)) ([885d521](https://github.com/MustardSeedNetworks/niac-go/commit/885d521d28d8570643c6dd338ba73d43a433fe88))

## [0.134.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.4...v0.134.5) (2026-12-03)


### Miscellaneous

* **deps:** update storybook monorepo to v10.6.9 ([#3232](https://github.com/MustardSeedNetworks/niac-go/issues/3232)) ([a00c517](https://github.com/MustardSeedNetworks/niac-go/commit/a00c517cb456b123830e52bcda31830400757d16))

## [0.134.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.3...v0.134.4) (2026-12-03)


### Miscellaneous

* **deps:** lock file maintenance ([#3229](https://github.com/MustardSeedNetworks/niac-go/issues/3229)) ([255a832](https://github.com/MustardSeedNetworks/niac-go/commit/255a832bd8122ee9a8e9645add8082822040de5f))
* **deps:** update github actions ([#3231](https://github.com/MustardSeedNetworks/niac-go/issues/3231)) ([1555e55](https://github.com/MustardSeedNetworks/niac-go/commit/1555e5597ec4b2796dfd4533ca7d99f5fcfd11da))

## [0.134.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.2...v0.134.3) (2026-12-01)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.4 ([#3228](https://github.com/MustardSeedNetworks/niac-go/issues/3228)) ([6d8a79a](https://github.com/MustardSeedNetworks/niac-go/commit/6d8a79a761e9625cc09395827fd67b326e9dbe99))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.94.2 ([#3226](https://github.com/MustardSeedNetworks/niac-go/issues/3226)) ([00c9e5d](https://github.com/MustardSeedNetworks/niac-go/commit/00c9e5d6c7fd523effddc67cfd7554fc5893ad27))

## [0.134.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.1...v0.134.2) (2026-11-30)


### Bug Fixes

* **simulation:** say why a start failed and what to do, in the API, UI and CLI ([#3216](https://github.com/MustardSeedNetworks/niac-go/issues/3216)) ([aea87a4](https://github.com/MustardSeedNetworks/niac-go/commit/aea87a41d605db6b50fa8a788108eee10747b025))

## [0.134.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.134.0...v0.134.1) (2026-11-30)


### Bug Fixes

* **capture:** decode by link type; shortcuts that reach the page on macOS ([#3218](https://github.com/MustardSeedNetworks/niac-go/issues/3218)) ([510d253](https://github.com/MustardSeedNetworks/niac-go/commit/510d2530c9a57b37478020f251ed77f1bcef21e5)), closes [#3217](https://github.com/MustardSeedNetworks/niac-go/issues/3217)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.94.0 ([#3220](https://github.com/MustardSeedNetworks/niac-go/issues/3220)) ([392154f](https://github.com/MustardSeedNetworks/niac-go/commit/392154f4f3e9bedd3a03aa1456dbb4e8ad6e08aa))

## [0.134.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.133.4...v0.134.0) (2026-11-30)


### Features

* **ui:** packet capture looks and works like Wireshark's main window ([#3211](https://github.com/MustardSeedNetworks/niac-go/issues/3211)) ([b0d0741](https://github.com/MustardSeedNetworks/niac-go/commit/b0d0741061353d98f5b1c3df184ba7ca804d61e2)), closes [#3195](https://github.com/MustardSeedNetworks/niac-go/issues/3195)


### Bug Fixes

* **cli:** trust the daemon certificate bytes that were checked ([#3213](https://github.com/MustardSeedNetworks/niac-go/issues/3213)) ([31f6d57](https://github.com/MustardSeedNetworks/niac-go/commit/31f6d57cb3288ff77d28afb7e7a86462b1a1fbc9)), closes [#3212](https://github.com/MustardSeedNetworks/niac-go/issues/3212)

## [0.133.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.133.3...v0.133.4) (2026-11-30)


### Bug Fixes

* **cli:** fail closed when choosing the daemon certificate to trust ([#3205](https://github.com/MustardSeedNetworks/niac-go/issues/3205)) ([0179f27](https://github.com/MustardSeedNetworks/niac-go/commit/0179f27b3ec5bf999ebfbc41e72368d13018b3da)), closes [#3204](https://github.com/MustardSeedNetworks/niac-go/issues/3204)
* **deps:** update dependency lucide-react to v1.78.0 ([#3202](https://github.com/MustardSeedNetworks/niac-go/issues/3202)) ([c25df5f](https://github.com/MustardSeedNetworks/niac-go/commit/c25df5fde362d179734ecd550ec78cf45f38331e))
* **library:** list networks without reloading every file, and report a failed list ([#3210](https://github.com/MustardSeedNetworks/niac-go/issues/3210)) ([248646c](https://github.com/MustardSeedNetworks/niac-go/commit/248646c072e5640c19f9048977972f558f098e58)), closes [#3207](https://github.com/MustardSeedNetworks/niac-go/issues/3207)
* **ui:** run history duration in min/sec; dashboard offers View, not Start, while running ([#3208](https://github.com/MustardSeedNetworks/niac-go/issues/3208)) ([39d0281](https://github.com/MustardSeedNetworks/niac-go/commit/39d0281375530b4517c6d0d399824791786313d8))


### Code Refactoring

* **ui:** Settings is Appearance, Daemon and About only ([#3206](https://github.com/MustardSeedNetworks/niac-go/issues/3206)) ([29b140f](https://github.com/MustardSeedNetworks/niac-go/commit/29b140fe7c17ee092be77c0925a7d98694396669))

## [0.133.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.133.2...v0.133.3) (2026-11-30)


### Bug Fixes

* **cli:** trust the local daemon's certificate on the macOS package layout ([#3199](https://github.com/MustardSeedNetworks/niac-go/issues/3199)) ([c5cd8ee](https://github.com/MustardSeedNetworks/niac-go/commit/c5cd8ee84e85747033dfefa4e95bcd9bdcacab1b)), closes [#3198](https://github.com/MustardSeedNetworks/niac-go/issues/3198)
* **ui:** explain idle debug level and what Settings simulation choice does ([#3197](https://github.com/MustardSeedNetworks/niac-go/issues/3197)) ([9409fe8](https://github.com/MustardSeedNetworks/niac-go/commit/9409fe80647aa60864e55da9bf0dbad2ecbaefa3)), closes [#3196](https://github.com/MustardSeedNetworks/niac-go/issues/3196)

## [0.133.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.133.1...v0.133.2) (2026-11-29)


### Miscellaneous

* **deps:** lock file maintenance ([#3193](https://github.com/MustardSeedNetworks/niac-go/issues/3193)) ([fe8ca3c](https://github.com/MustardSeedNetworks/niac-go/commit/fe8ca3c8ac6c52eaa88e3cde8c63e6b99e80ff46))

## [0.133.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.133.0...v0.133.1) (2026-11-29)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.3 ([#3192](https://github.com/MustardSeedNetworks/niac-go/issues/3192)) ([954d26c](https://github.com/MustardSeedNetworks/niac-go/commit/954d26c881c1d8349738873beb226b3cc1915ca8))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.93.3 ([#3190](https://github.com/MustardSeedNetworks/niac-go/issues/3190)) ([c18a06e](https://github.com/MustardSeedNetworks/niac-go/commit/c18a06e8689b99c8e00099fba54b4936a7fbf422))

## [0.133.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.132.0...v0.133.0) (2026-11-29)


### ⚠ BREAKING CHANGES

* **auth:** every request now needs a browser session, an API token or the local CLI credential. The loopback no-token admin mode and NIAC_AUTH_DISABLED are removed; after upgrading, complete first-run setup in the web UI (or run niac setup). Scripts that called the loopback API without a token must send NIAC_API_TOKEN or the local credential in <data dir>/cli/token. An API token file that does not load stops the daemon.

### Features

* **auth:** require sign-in everywhere and replace the browser token prompt ([#3186](https://github.com/MustardSeedNetworks/niac-go/issues/3186)) ([178046a](https://github.com/MustardSeedNetworks/niac-go/commit/178046ad1e1ab46450c092392566940b23b4ac24))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.93.2 ([#3189](https://github.com/MustardSeedNetworks/niac-go/issues/3189)) ([8104d1a](https://github.com/MustardSeedNetworks/niac-go/commit/8104d1a89c5cb1bbcb05d46088c226c8517c8505))
* **deps:** update dependency lint-staged to v17.6.2 ([#3188](https://github.com/MustardSeedNetworks/niac-go/issues/3188)) ([a3c2751](https://github.com/MustardSeedNetworks/niac-go/commit/a3c27515c19867a9bea5f27b5bd80fad225b5846))

## [0.132.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.131.5...v0.132.0) (2026-11-29)


### Features

* **auth:** add the human login API and niac setup ([#3185](https://github.com/MustardSeedNetworks/niac-go/issues/3185)) ([09e7099](https://github.com/MustardSeedNetworks/niac-go/commit/09e7099246a40c4d40b29d7ad909a8848b0641eb))


### Bug Fixes

* **api:** guard tokenless loopback with a Host check and refuse NIAC_AUTH_DISABLED off-loopback ([#3167](https://github.com/MustardSeedNetworks/niac-go/issues/3167)) ([6d62f5e](https://github.com/MustardSeedNetworks/niac-go/commit/6d62f5e4fd467e954fcd453f0d0ce16a527ef186)), closes [#3166](https://github.com/MustardSeedNetworks/niac-go/issues/3166)


### Miscellaneous

* **auth:** bump foundation to v0.24.0 and delete the unwired authstate package ([#3184](https://github.com/MustardSeedNetworks/niac-go/issues/3184)) ([766717c](https://github.com/MustardSeedNetworks/niac-go/commit/766717c0e8ba443e3743dc73554ff5e8f23c9e7f))
* **deps:** lock file maintenance ([#3182](https://github.com/MustardSeedNetworks/niac-go/issues/3182)) ([2e72b2d](https://github.com/MustardSeedNetworks/niac-go/commit/2e72b2d394c956b21b18994fd30ced03bdda33b1))

## [0.131.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.131.4...v0.131.5) (2026-11-28)


### Miscellaneous

* **deps:** lock file maintenance ([#3181](https://github.com/MustardSeedNetworks/niac-go/issues/3181)) ([ec69c49](https://github.com/MustardSeedNetworks/niac-go/commit/ec69c49dbdb0070e5f20abb46742b64eed546d50))
* **deps:** update msys2/setup-msys2 action to v2.34.0 ([#3179](https://github.com/MustardSeedNetworks/niac-go/issues/3179)) ([5131b3e](https://github.com/MustardSeedNetworks/niac-go/commit/5131b3e19613f2df3b13f072f38710cf72511675))

## [0.131.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.131.3...v0.131.4) (2026-11-28)


### Code Refactoring

* **ui:** import theme tokens directly, drop theme.ts barrel ([#3176](https://github.com/MustardSeedNetworks/niac-go/issues/3176)) ([a0c732b](https://github.com/MustardSeedNetworks/niac-go/commit/a0c732bbd486bd1cf7e049208666202a53798d83))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.93.1 ([#3177](https://github.com/MustardSeedNetworks/niac-go/issues/3177)) ([e6b0da5](https://github.com/MustardSeedNetworks/niac-go/commit/e6b0da5cfe0464c10223c5d5f27dedd7f7235132))

## [0.131.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.131.2...v0.131.3) (2026-11-28)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.77.0 ([#3172](https://github.com/MustardSeedNetworks/niac-go/issues/3172)) ([3f9e75f](https://github.com/MustardSeedNetworks/niac-go/commit/3f9e75f6fad51b5bbb6d9692fefc2a33ec4bdfb0))


### Miscellaneous

* **deps:** lock file maintenance ([#3174](https://github.com/MustardSeedNetworks/niac-go/issues/3174)) ([8258b99](https://github.com/MustardSeedNetworks/niac-go/commit/8258b9956aac8de1ab5af0bbc2cbb56dacc5fef1))

## [0.131.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.131.1...v0.131.2) (2026-11-28)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.2 ([#3169](https://github.com/MustardSeedNetworks/niac-go/issues/3169)) ([2238b7e](https://github.com/MustardSeedNetworks/niac-go/commit/2238b7e50f14cd2f656749f453ddef2dcd3309be))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.93.0 ([#3171](https://github.com/MustardSeedNetworks/niac-go/issues/3171)) ([bec61ea](https://github.com/MustardSeedNetworks/niac-go/commit/bec61ea486d5c5ab2f967d7fe06fe8ec814b4412))

## [0.131.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.131.0...v0.131.1) (2026-11-28)


### Bug Fixes

* **ui:** re-copy the shared set for the tooltip escape fix ([#3163](https://github.com/MustardSeedNetworks/niac-go/issues/3163)) ([676991c](https://github.com/MustardSeedNetworks/niac-go/commit/676991cade9ebf6668e4ab2eccbc92eb66d318b2))


### Miscellaneous

* **deps:** update amannn/action-semantic-pull-request action to v6.1.3 ([#3168](https://github.com/MustardSeedNetworks/niac-go/issues/3168)) ([4af417a](https://github.com/MustardSeedNetworks/niac-go/commit/4af417ac7d304c55cc24ebfd88d08bae77542933))

## [0.131.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.130.5...v0.131.0) (2026-11-27)


### Features

* **ui:** typed rail status vocabulary; bump shared set and foundation ([#3157](https://github.com/MustardSeedNetworks/niac-go/issues/3157)) ([e4d7fea](https://github.com/MustardSeedNetworks/niac-go/commit/e4d7fea608f848dc9878e3fe7cdf5aa79b8d83d1))

## [0.130.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.130.4...v0.130.5) (2026-11-27)


### Bug Fixes

* **ui:** start library networks by name, forget failed saved sessions ([#3159](https://github.com/MustardSeedNetworks/niac-go/issues/3159)) ([11a2cae](https://github.com/MustardSeedNetworks/niac-go/commit/11a2caeea6952c4ed51e9d897490d3ebd826abb4))


### Documentation

* sentence-case page names, signed pkg, attachment-policy file; test(e2e): per-page table samples ([#3158](https://github.com/MustardSeedNetworks/niac-go/issues/3158)) ([7ebf843](https://github.com/MustardSeedNetworks/niac-go/commit/7ebf8431950dc184f0828ccbd17fc907e9243610)), closes [#3151](https://github.com/MustardSeedNetworks/niac-go/issues/3151) [#3152](https://github.com/MustardSeedNetworks/niac-go/issues/3152)


### Tests

* **cli:** real-daemon test for generate --save then simulation start on loopback ([#3153](https://github.com/MustardSeedNetworks/niac-go/issues/3153)) ([2360177](https://github.com/MustardSeedNetworks/niac-go/commit/2360177fce78556976c5d04dc88dbe9bbb86f9b5))


### Miscellaneous

* **deps:** update storybook monorepo to v10.6.8 ([#3148](https://github.com/MustardSeedNetworks/niac-go/issues/3148)) ([8cc4140](https://github.com/MustardSeedNetworks/niac-go/commit/8cc4140c5474edcc96d54873f1b11e18e37535fb))

## [0.130.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.130.3...v0.130.4) (2026-11-27)


### Miscellaneous

* **deps:** update markdownlint to v0.24.2 ([#3146](https://github.com/MustardSeedNetworks/niac-go/issues/3146)) ([ca99286](https://github.com/MustardSeedNetworks/niac-go/commit/ca992863954f43de02607ad1393902484691da92))
* drop legacy configs migration shim and empty coverage_func.txt; ratchet coverage floor to 75 ([#3155](https://github.com/MustardSeedNetworks/niac-go/issues/3155)) ([bc2de30](https://github.com/MustardSeedNetworks/niac-go/commit/bc2de306ef84bd917251f72da4f54cd9e2765698)), closes [#3150](https://github.com/MustardSeedNetworks/niac-go/issues/3150)

## [0.130.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.130.2...v0.130.3) (2026-11-27)


### Miscellaneous

* **deps:** update docker/dockerfile:1 docker digest to 572cebb ([#3143](https://github.com/MustardSeedNetworks/niac-go/issues/3143)) ([710cbf2](https://github.com/MustardSeedNetworks/niac-go/commit/710cbf229cb4dc667d2f24d240c7b206423728ff))
* **deps:** update github actions ([#3145](https://github.com/MustardSeedNetworks/niac-go/issues/3145)) ([f750320](https://github.com/MustardSeedNetworks/niac-go/commit/f7503202208652deef74c5c8cd2ccb3bece9e436))

## [0.130.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.130.1...v0.130.2) (2026-11-27)


### Bug Fixes

* **deps:** update dependency tailwind-merge to v3.7.1 ([#3140](https://github.com/MustardSeedNetworks/niac-go/issues/3140)) ([b7c8330](https://github.com/MustardSeedNetworks/niac-go/commit/b7c8330fb72ad861c47ca75f8f83065b308fcb37))


### Miscellaneous

* **deps:** lock file maintenance ([#3142](https://github.com/MustardSeedNetworks/niac-go/issues/3142)) ([6778a60](https://github.com/MustardSeedNetworks/niac-go/commit/6778a60cf1d12afeee80828dc1865beeb4d2e12b))

## [0.130.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.130.0...v0.130.1) (2026-11-27)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.1 ([#3139](https://github.com/MustardSeedNetworks/niac-go/issues/3139)) ([595c91e](https://github.com/MustardSeedNetworks/niac-go/commit/595c91e39c9c49b459056484fcca17f8da135591))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.91.3 ([#3137](https://github.com/MustardSeedNetworks/niac-go/issues/3137)) ([83b092c](https://github.com/MustardSeedNetworks/niac-go/commit/83b092cd9a6b6493274c38bd94b9c12a97185604))

## [0.130.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.10...v0.130.0) (2026-11-26)


### Features

* **ui:** adopt the shared page components (UI-NIAC-28) ([#3117](https://github.com/MustardSeedNetworks/niac-go/issues/3117)) ([ad73fc2](https://github.com/MustardSeedNetworks/niac-go/commit/ad73fc2ef31abbc1bd86f27508ca86240673b26e))


### Bug Fixes

* **ui:** re-copy shared set and type the resize observer stub ([#3136](https://github.com/MustardSeedNetworks/niac-go/issues/3136)) ([495de7f](https://github.com/MustardSeedNetworks/niac-go/commit/495de7f6e8a81c5ff0ceb3954a5b3267be471c81))

## [0.129.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.9...v0.129.10) (2026-11-26)


### Miscellaneous

* **deps:** lock file maintenance ([#3131](https://github.com/MustardSeedNetworks/niac-go/issues/3131)) ([f7d94a4](https://github.com/MustardSeedNetworks/niac-go/commit/f7d94a44b2622c0ac9afb4e72403cee5c4a2001a))
* **deps:** lock file maintenance ([#3133](https://github.com/MustardSeedNetworks/niac-go/issues/3133)) ([373219d](https://github.com/MustardSeedNetworks/niac-go/commit/373219d5977f1724be02b4ad36cba4a28e0c2213))

## [0.129.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.8...v0.129.9) (2026-11-26)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.108.0 ([#3127](https://github.com/MustardSeedNetworks/niac-go/issues/3127)) ([6110e5b](https://github.com/MustardSeedNetworks/niac-go/commit/6110e5bd99c2f91a8e5c12689a6753bf106f345d))
* **deps:** update dependency lucide-react to v1.76.0 ([#3128](https://github.com/MustardSeedNetworks/niac-go/issues/3128)) ([195f9dd](https://github.com/MustardSeedNetworks/niac-go/commit/195f9dd9a5d745184999610e8720f73a8775df74))

## [0.129.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.7...v0.129.8) (2026-11-26)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.91.0 ([#3124](https://github.com/MustardSeedNetworks/niac-go/issues/3124)) ([fbba623](https://github.com/MustardSeedNetworks/niac-go/commit/fbba623cbbf26add82a3cda143113b91be3b3cfd))
* **deps:** update github actions ([#3125](https://github.com/MustardSeedNetworks/niac-go/issues/3125)) ([c430f4a](https://github.com/MustardSeedNetworks/niac-go/commit/c430f4ad44daccb091ee7c78ec859c8953701290))

## [0.129.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.6...v0.129.7) (2026-11-26)


### Bug Fixes

* **deps:** update dependency i18next-browser-languagedetector to v8.3.1 ([#3121](https://github.com/MustardSeedNetworks/niac-go/issues/3121)) ([4437896](https://github.com/MustardSeedNetworks/niac-go/commit/4437896bab339cd9498dc1b859dc2d87cac4c8bf))
* **deps:** update dependency react-router to v8.5.2 ([#3122](https://github.com/MustardSeedNetworks/niac-go/issues/3122)) ([41bc417](https://github.com/MustardSeedNetworks/niac-go/commit/41bc4175ece6cfc8faac0a7d41292301d47f52f4))

## [0.129.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.5...v0.129.6) (2026-11-26)


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.13 ([#3118](https://github.com/MustardSeedNetworks/niac-go/issues/3118)) ([15b0f35](https://github.com/MustardSeedNetworks/niac-go/commit/15b0f353fa271da2b6faf60f7438fef3c195d3f7))
* **deps:** update npm to v12.2.3 ([#3119](https://github.com/MustardSeedNetworks/niac-go/issues/3119)) ([8f0972f](https://github.com/MustardSeedNetworks/niac-go/commit/8f0972fff1a406d01debe293c7c7bcc051f5d9f3))

## [0.129.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.4...v0.129.5) (2026-11-25)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.75.0 ([#3115](https://github.com/MustardSeedNetworks/niac-go/issues/3115)) ([c105b79](https://github.com/MustardSeedNetworks/niac-go/commit/c105b79e176a0e7b56cdd69717edf377aab7feab))


### Continuous Integration

* shard the race detector and run e2e in the merge queue only ([#3103](https://github.com/MustardSeedNetworks/niac-go/issues/3103)) ([dfbfe78](https://github.com/MustardSeedNetworks/niac-go/commit/dfbfe78a1f3936341770cd7c65082b23541de052)), closes [#3098](https://github.com/MustardSeedNetworks/niac-go/issues/3098)


### Miscellaneous

* **deps:** lock file maintenance ([#3025](https://github.com/MustardSeedNetworks/niac-go/issues/3025)) ([8a721cc](https://github.com/MustardSeedNetworks/niac-go/commit/8a721cc1b854490e945a9a977c90dfc817c72c22))

## [0.129.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.3...v0.129.4) (2026-11-24)


### Miscellaneous

* **deps:** update actions/setup-go action to v7.1.0 ([#3113](https://github.com/MustardSeedNetworks/niac-go/issues/3113)) ([3f5315b](https://github.com/MustardSeedNetworks/niac-go/commit/3f5315b5029e9b6213c426976174ae2424cf6ec5))

## [0.129.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.2...v0.129.3) (2026-11-24)


### Miscellaneous

* **deps:** update dependency axe-core to v4.14.1 ([#3111](https://github.com/MustardSeedNetworks/niac-go/issues/3111)) ([99984c7](https://github.com/MustardSeedNetworks/niac-go/commit/99984c76665db1a41e5bff41e12ec713aae0e618))
* **deps:** update dependency i18next-cli to v1.89.0 ([#3024](https://github.com/MustardSeedNetworks/niac-go/issues/3024)) ([daba682](https://github.com/MustardSeedNetworks/niac-go/commit/daba682a4a3d96eb82dd5cedebf3553ea87b55e4))

## [0.129.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.1...v0.129.2) (2026-11-23)


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.12 ([#3108](https://github.com/MustardSeedNetworks/niac-go/issues/3108)) ([8ff8539](https://github.com/MustardSeedNetworks/niac-go/commit/8ff85397c638e3e3cb1466878b660b775b7bb9f9))

## [0.129.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.129.0...v0.129.1) (2026-11-23)


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.11 ([#3107](https://github.com/MustardSeedNetworks/niac-go/issues/3107)) ([37ea444](https://github.com/MustardSeedNetworks/niac-go/commit/37ea4442ef55f0b1ecacd15e01dfe739a386b27a))
* **deps:** update dependency lint-staged to v17.6.1 ([#3105](https://github.com/MustardSeedNetworks/niac-go/issues/3105)) ([099e80a](https://github.com/MustardSeedNetworks/niac-go/commit/099e80a908cdc1534744dd6197856f0bff9d6a24))

## [0.129.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.11...v0.129.0) (2026-11-22)


### Features

* **release:** sign and notarize the macos pkg ([#3097](https://github.com/MustardSeedNetworks/niac-go/issues/3097)) ([d4c8329](https://github.com/MustardSeedNetworks/niac-go/commit/d4c8329240d5e5bbff654ed510fe4fd3f3437e54))


### Bug Fixes

* publish the trunk failure message before the failed flag ([#3102](https://github.com/MustardSeedNetworks/niac-go/issues/3102)) ([04e6850](https://github.com/MustardSeedNetworks/niac-go/commit/04e6850ca088a13a88f4e8598d85cced739cca90)), closes [#3101](https://github.com/MustardSeedNetworks/niac-go/issues/3101)

## [0.128.11](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.10...v0.128.11) (2026-11-22)


### Bug Fixes

* **windows:** adopt foundation securedir for data, token and policy files ([#3095](https://github.com/MustardSeedNetworks/niac-go/issues/3095)) ([3c54a09](https://github.com/MustardSeedNetworks/niac-go/commit/3c54a090b44f425c87381e30452db6df56fbccc1))
* **windows:** harden the installer and service registration ([#3093](https://github.com/MustardSeedNetworks/niac-go/issues/3093)) ([6c365c5](https://github.com/MustardSeedNetworks/niac-go/commit/6c365c5706e9b73d49089054f70430cad87790f4))


### Performance Improvements

* **ui:** device list and topology at scenario-pack scale (AUD-10) ([#3055](https://github.com/MustardSeedNetworks/niac-go/issues/3055)) ([9b59a2a](https://github.com/MustardSeedNetworks/niac-go/commit/9b59a2aa047678cdc749b3ae75bcb220c4544635)), closes [#3054](https://github.com/MustardSeedNetworks/niac-go/issues/3054)

## [0.128.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.9...v0.128.10) (2026-11-21)


### Bug Fixes

* add health endpoints and drop pre-1.0 compat shims ([#3061](https://github.com/MustardSeedNetworks/niac-go/issues/3061)) ([c471a1f](https://github.com/MustardSeedNetworks/niac-go/commit/c471a1f798a0eb494e7187c3de5a2fd25c29b274)), closes [#3060](https://github.com/MustardSeedNetworks/niac-go/issues/3060)
* **ui:** bring niac web UI to fleet parity ([#3063](https://github.com/MustardSeedNetworks/niac-go/issues/3063)) ([9a78226](https://github.com/MustardSeedNetworks/niac-go/commit/9a782265cc34245413250dc374d9d1ac8fdd8dd1)), closes [#3062](https://github.com/MustardSeedNetworks/niac-go/issues/3062)

## [0.128.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.8...v0.128.9) (2026-11-21)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.1.13 ([#3030](https://github.com/MustardSeedNetworks/niac-go/issues/3030)) ([93add03](https://github.com/MustardSeedNetworks/niac-go/commit/93add039c0e3ac78c3f167d8765cf557842bf634))
* **deps:** update dependency zustand to v5.1.0 ([#3084](https://github.com/MustardSeedNetworks/niac-go/issues/3084)) ([213b759](https://github.com/MustardSeedNetworks/niac-go/commit/213b75950e78b2cb6b86fe89c4d8fd625cf919e8))

## [0.128.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.7...v0.128.8) (2026-11-21)


### Bug Fixes

* **deps:** update dependency i18next to v26.7.2 ([#3028](https://github.com/MustardSeedNetworks/niac-go/issues/3028)) ([111f951](https://github.com/MustardSeedNetworks/niac-go/commit/111f951afa6fe987ea4bade269f5a7b65fd18454))
* **deps:** update dependency react-hook-form to v7.92.0 ([#3083](https://github.com/MustardSeedNetworks/niac-go/issues/3083)) ([11ba858](https://github.com/MustardSeedNetworks/niac-go/commit/11ba85832d93cbd1cb2c661dee5ba19425222574))

## [0.128.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.6...v0.128.7) (2026-11-21)


### Bug Fixes

* **deps:** update dependency i18next-browser-languagedetector to v8.3.0 ([#3031](https://github.com/MustardSeedNetworks/niac-go/issues/3031)) ([ba4bedb](https://github.com/MustardSeedNetworks/niac-go/commit/ba4bedb766fc6aee8a23aba1e6ddb308b3008e11))


### Miscellaneous

* **deps:** update dependency @vitejs/plugin-react to v6.3.0 ([#3081](https://github.com/MustardSeedNetworks/niac-go/issues/3081)) ([6ee1a52](https://github.com/MustardSeedNetworks/niac-go/commit/6ee1a52f166dbfe8a6a0d48efadbfe041be32f0c))

## [0.128.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.5...v0.128.6) (2026-11-21)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.107.1 ([#3029](https://github.com/MustardSeedNetworks/niac-go/issues/3029)) ([627aff1](https://github.com/MustardSeedNetworks/niac-go/commit/627aff1d0f5cc3325ecf1b7940b394dbd8f74e00))
* **deps:** update dependency immer to v11.2.10 ([#3078](https://github.com/MustardSeedNetworks/niac-go/issues/3078)) ([e003126](https://github.com/MustardSeedNetworks/niac-go/commit/e003126cd8fa0f1136bdc4dd490b069cfc76e995))

## [0.128.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.4...v0.128.5) (2026-11-21)


### Bug Fixes

* **deps:** update dependency @tailwindcss/postcss to v4.3.5 ([#3075](https://github.com/MustardSeedNetworks/niac-go/issues/3075)) ([559f9c8](https://github.com/MustardSeedNetworks/niac-go/commit/559f9c8ad8b3713a36edd83bb5c2399f2497e1a4))
* **deps:** update dependency @xyflow/react to v12.12.1 ([#3077](https://github.com/MustardSeedNetworks/niac-go/issues/3077)) ([3706ac8](https://github.com/MustardSeedNetworks/niac-go/commit/3706ac8e59067eefb51ac2dfd046f11977255337))

## [0.128.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.3...v0.128.4) (2026-11-21)


### Miscellaneous

* **deps:** update node toolchain ([#3072](https://github.com/MustardSeedNetworks/niac-go/issues/3072)) ([348750a](https://github.com/MustardSeedNetworks/niac-go/commit/348750a87aa4f6bc15864ee0bb9afe458ea87ef0))
* **deps:** update storybook monorepo to v10.6.7 ([#3074](https://github.com/MustardSeedNetworks/niac-go/issues/3074)) ([398730c](https://github.com/MustardSeedNetworks/niac-go/commit/398730c4f2ff3372195ef4ed568794103fb08f80))

## [0.128.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.2...v0.128.3) (2026-11-21)


### Miscellaneous

* **deps:** update github actions ([#3069](https://github.com/MustardSeedNetworks/niac-go/issues/3069)) ([66a767e](https://github.com/MustardSeedNetworks/niac-go/commit/66a767e436bb8832dda9fb67b1eeca908e4f32c4))
* **deps:** update markdownlint to v0.24.1 ([#3071](https://github.com/MustardSeedNetworks/niac-go/issues/3071)) ([e051626](https://github.com/MustardSeedNetworks/niac-go/commit/e05162626082e0b8b36f982c8800df82777b8367))

## [0.128.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.1...v0.128.2) (2026-11-21)


### Miscellaneous

* **deps:** update dependency postcss to v8.5.33 ([#3066](https://github.com/MustardSeedNetworks/niac-go/issues/3066)) ([72c521c](https://github.com/MustardSeedNetworks/niac-go/commit/72c521ca2f7ac12fd6298254b4d671e529645afb))
* **deps:** update dependency rollup-plugin-visualizer to v7.1.3 ([#3068](https://github.com/MustardSeedNetworks/niac-go/issues/3068)) ([ba8def7](https://github.com/MustardSeedNetworks/niac-go/commit/ba8def76b27241f6b703ded3f421e107f7c69ea5))

## [0.128.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.128.0...v0.128.1) (2026-11-21)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.73.0 ([#3026](https://github.com/MustardSeedNetworks/niac-go/issues/3026)) ([51d67e3](https://github.com/MustardSeedNetworks/niac-go/commit/51d67e3ed63cb67bc1d380ac92de72234c75b529))


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.10 ([#3065](https://github.com/MustardSeedNetworks/niac-go/issues/3065)) ([f4e3264](https://github.com/MustardSeedNetworks/niac-go/commit/f4e3264456b2ccf612c2b08d8146764bfc6462eb))

## [0.128.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.127.0...v0.128.0) (2026-11-21)


### Features

* **daemon:** persistent attachment policy file (AUD-7) ([#3049](https://github.com/MustardSeedNetworks/niac-go/issues/3049)) ([dc4fc7d](https://github.com/MustardSeedNetworks/niac-go/commit/dc4fc7d98bc434eadfd4cf5c445894693110c344))


### Bug Fixes

* **ui:** show product name on the login screen ([#3059](https://github.com/MustardSeedNetworks/niac-go/issues/3059)) ([3851f42](https://github.com/MustardSeedNetworks/niac-go/commit/3851f426f6fae7acd3ca4eec09d7826c5c4a2420))

## [0.127.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.126.1...v0.127.0) (2026-11-21)


### Features

* **library:** shipped scenarios as read-only Examples; drop 7 toy built-ins ([#3053](https://github.com/MustardSeedNetworks/niac-go/issues/3053)) ([b3c1e7f](https://github.com/MustardSeedNetworks/niac-go/commit/b3c1e7fcb57a7eb76ca331d33b028cc4f4d157d7)), closes [#3050](https://github.com/MustardSeedNetworks/niac-go/issues/3050)


### Code Refactoring

* **daemon:** supervise the behavior runner, runtime-state writer and capture loops ([#3051](https://github.com/MustardSeedNetworks/niac-go/issues/3051)) ([e877769](https://github.com/MustardSeedNetworks/niac-go/commit/e87776993a867da81791ccb1d151acc9dd31e3f6))

## [0.126.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.126.0...v0.126.1) (2026-11-21)


### Bug Fixes

* **protocols:** bind looped resends to Stop, log dropped observers ([#3052](https://github.com/MustardSeedNetworks/niac-go/issues/3052)) ([35d2a67](https://github.com/MustardSeedNetworks/niac-go/commit/35d2a67b12c473a8c65e1752a2f43aa5875830e4)), closes [#3046](https://github.com/MustardSeedNetworks/niac-go/issues/3046)
* **scenario:** derive pack baseline utilization from device and peer role ([#3044](https://github.com/MustardSeedNetworks/niac-go/issues/3044)) ([7f0853e](https://github.com/MustardSeedNetworks/niac-go/commit/7f0853ecd7f669c705525bd5d0249b3964a3a232)), closes [#3043](https://github.com/MustardSeedNetworks/niac-go/issues/3043)

## [0.126.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.125.0...v0.126.0) (2026-11-20)


### Features

* **cli:** play scenario packs from the CLI; name the interface in attachment-policy denials ([#3038](https://github.com/MustardSeedNetworks/niac-go/issues/3038)) ([a3602cc](https://github.com/MustardSeedNetworks/niac-go/commit/a3602ccd0fb7056d712dc8b8f0969c5b4f374a95)), closes [#3037](https://github.com/MustardSeedNetworks/niac-go/issues/3037)
* **scenario:** author chassis ENTITY-MIB for pack network devices ([#3041](https://github.com/MustardSeedNetworks/niac-go/issues/3041)) ([7089ffe](https://github.com/MustardSeedNetworks/niac-go/commit/7089ffe5bee5eac3d0de29c714a0c45c3ccc87c4)), closes [#3039](https://github.com/MustardSeedNetworks/niac-go/issues/3039)

## [0.125.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.51...v0.125.0) (2026-11-20)


### Features

* **ui:** start a scenario pack as-is from the wizard ([#3040](https://github.com/MustardSeedNetworks/niac-go/issues/3040)) ([641527c](https://github.com/MustardSeedNetworks/niac-go/commit/641527caace88e1e68caafba710fa0bf5f19a7f1)), closes [#3035](https://github.com/MustardSeedNetworks/niac-go/issues/3035)


### Bug Fixes

* **deps:** update module golang.org/x/crypto to v0.59.0 [security] ([#3034](https://github.com/MustardSeedNetworks/niac-go/issues/3034)) ([16fe66c](https://github.com/MustardSeedNetworks/niac-go/commit/16fe66cca8957df0529bbd0897bebc1a848c17f1))

## [0.124.51](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.50...v0.124.51) (2026-11-20)


### Bug Fixes

* **deps:** move to Go 1.27.4 and x/net v0.62.0 for GO-2026-6859 / CVE-2026-78661 ([#3033](https://github.com/MustardSeedNetworks/niac-go/issues/3033)) ([6a8cee9](https://github.com/MustardSeedNetworks/niac-go/commit/6a8cee907fbbd789b9d61bb7f9429e97eced199a)), closes [#3032](https://github.com/MustardSeedNetworks/niac-go/issues/3032)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.80.6 ([#3017](https://github.com/MustardSeedNetworks/niac-go/issues/3017)) ([cc88f42](https://github.com/MustardSeedNetworks/niac-go/commit/cc88f42e23416a8a576cc7301f2972b75f046241))

## [0.124.50](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.49...v0.124.50) (2026-11-06)


### Bug Fixes

* **deps:** update dependency i18next-browser-languagedetector to v8.2.4 ([#3019](https://github.com/MustardSeedNetworks/niac-go/issues/3019)) ([b14f006](https://github.com/MustardSeedNetworks/niac-go/commit/b14f0064cf193f4b6a671a06862d81bf200947c9))
* **deps:** update dependency lucide-react to v1.65.0 ([#3020](https://github.com/MustardSeedNetworks/niac-go/issues/3020)) ([ed56aa5](https://github.com/MustardSeedNetworks/niac-go/commit/ed56aa5ec54893442df83184459464260329c57b))


### Miscellaneous

* **deps:** lock file maintenance ([#3021](https://github.com/MustardSeedNetworks/niac-go/issues/3021)) ([e52f98e](https://github.com/MustardSeedNetworks/niac-go/commit/e52f98e2308669ecb7dc67ec79db3a163af8c9cb))

## [0.124.49](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.48...v0.124.49) (2026-11-06)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.12 ([#3018](https://github.com/MustardSeedNetworks/niac-go/issues/3018)) ([257859b](https://github.com/MustardSeedNetworks/niac-go/commit/257859bfd590a06fd47d4e90b3d848f1121066cc))


### Miscellaneous

* **deps:** lock file maintenance ([#3015](https://github.com/MustardSeedNetworks/niac-go/issues/3015)) ([f4628b3](https://github.com/MustardSeedNetworks/niac-go/commit/f4628b3f1a33f6b0ebd6f8204c0af36e5d1164e9))

## [0.124.48](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.47...v0.124.48) (2026-11-06)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.64.0 ([#3011](https://github.com/MustardSeedNetworks/niac-go/issues/3011)) ([dd47fd1](https://github.com/MustardSeedNetworks/niac-go/commit/dd47fd1b08bd51bd3e8793a831bd6a286c0c2a80))


### Miscellaneous

* **deps:** lock file maintenance ([#3014](https://github.com/MustardSeedNetworks/niac-go/issues/3014)) ([89021df](https://github.com/MustardSeedNetworks/niac-go/commit/89021df14d63045b421b0907d699ac72291f9ac5))

## [0.124.47](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.46...v0.124.47) (2026-11-05)


### Miscellaneous

* **deps:** lock file maintenance ([#3009](https://github.com/MustardSeedNetworks/niac-go/issues/3009)) ([4a052e4](https://github.com/MustardSeedNetworks/niac-go/commit/4a052e431966d1b5b70533e14afffd0193daa718))
* **deps:** lock file maintenance ([#3012](https://github.com/MustardSeedNetworks/niac-go/issues/3012)) ([9fab9b0](https://github.com/MustardSeedNetworks/niac-go/commit/9fab9b0046d6f71d28772eeab008b243d80b0562))

## [0.124.46](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.45...v0.124.46) (2026-11-05)


### Miscellaneous

* **deps:** lock file maintenance ([#3007](https://github.com/MustardSeedNetworks/niac-go/issues/3007)) ([52c1bdd](https://github.com/MustardSeedNetworks/niac-go/commit/52c1bdd8f25368fe28afab58419d8b8347e20259))
* **deps:** update frontend toolchain ([#3006](https://github.com/MustardSeedNetworks/niac-go/issues/3006)) ([7849290](https://github.com/MustardSeedNetworks/niac-go/commit/78492909b53bbf17f4d3eed2befeb650bd7de245))

## [0.124.45](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.44...v0.124.45) (2026-11-04)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v6.0.2 ([#3005](https://github.com/MustardSeedNetworks/niac-go/issues/3005)) ([136c3f5](https://github.com/MustardSeedNetworks/niac-go/commit/136c3f54359325989216783db75011e5af551426))
* **deps:** update dependency lucide-react to v1.63.0 ([#3003](https://github.com/MustardSeedNetworks/niac-go/issues/3003)) ([a9e3beb](https://github.com/MustardSeedNetworks/niac-go/commit/a9e3bebf2f8e4ab9e4323c626e6413da70c291b7))

## [0.124.44](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.43...v0.124.44) (2026-11-04)


### Miscellaneous

* **deps:** update node.js to v26.13.0 ([#3001](https://github.com/MustardSeedNetworks/niac-go/issues/3001)) ([70a7b6a](https://github.com/MustardSeedNetworks/niac-go/commit/70a7b6a7171abe76dc18bf979027edc002b15a52))
* **deps:** update storybook monorepo to v10.6.5 ([#2997](https://github.com/MustardSeedNetworks/niac-go/issues/2997)) ([076e192](https://github.com/MustardSeedNetworks/niac-go/commit/076e1925d766857873c779f9a33435ef732b34f9))

## [0.124.43](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.42...v0.124.43) (2026-11-04)


### Bug Fixes

* **deps:** update dependency react-router to v8.5.1 ([#2998](https://github.com/MustardSeedNetworks/niac-go/issues/2998)) ([1165fad](https://github.com/MustardSeedNetworks/niac-go/commit/1165fad547ce099a9b747f838e1a4b51c44424e7))


### Miscellaneous

* **deps:** lock file maintenance ([#2999](https://github.com/MustardSeedNetworks/niac-go/issues/2999)) ([1178d86](https://github.com/MustardSeedNetworks/niac-go/commit/1178d864bbb8a37b3f23e771be6f4b1d676e5b86))

## [0.124.42](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.41...v0.124.42) (2026-11-03)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.62.0 ([#2993](https://github.com/MustardSeedNetworks/niac-go/issues/2993)) ([657d7bd](https://github.com/MustardSeedNetworks/niac-go/commit/657d7bd016ef1e7e005444b46a998e8158c89e50))


### Miscellaneous

* **deps:** lock file maintenance ([#2994](https://github.com/MustardSeedNetworks/niac-go/issues/2994)) ([9e36ef5](https://github.com/MustardSeedNetworks/niac-go/commit/9e36ef5be6c7ce721af0ea5ed74d8da1a2ec7c3d))

## [0.124.41](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.40...v0.124.41) (2026-11-03)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v6.0.1 ([#2992](https://github.com/MustardSeedNetworks/niac-go/issues/2992)) ([63e6e4c](https://github.com/MustardSeedNetworks/niac-go/commit/63e6e4c4fb5ff9ca7cf30035a8a787d3066649c8))

## [0.124.40](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.39...v0.124.40) (2026-11-03)


### Miscellaneous

* **deps:** lock file maintenance ([#2988](https://github.com/MustardSeedNetworks/niac-go/issues/2988)) ([3ab0f6f](https://github.com/MustardSeedNetworks/niac-go/commit/3ab0f6f809e68de7a1f17351060532058b3e6490))

## [0.124.39](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.38...v0.124.39) (2026-11-03)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.105.0 ([#2987](https://github.com/MustardSeedNetworks/niac-go/issues/2987)) ([c966ac5](https://github.com/MustardSeedNetworks/niac-go/commit/c966ac5465bd8c266e0fbed1d2adc2fd0eadfc05))


### Miscellaneous

* **deps:** update storybook monorepo to v10.6.4 ([#2986](https://github.com/MustardSeedNetworks/niac-go/issues/2986)) ([68dd4fe](https://github.com/MustardSeedNetworks/niac-go/commit/68dd4fe83aefd1ca9d3918a4c5b5ff68f9f00032))

## [0.124.38](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.37...v0.124.38) (2026-11-03)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.80.5 ([#2984](https://github.com/MustardSeedNetworks/niac-go/issues/2984)) ([8724546](https://github.com/MustardSeedNetworks/niac-go/commit/87245468eb1909716905db84bfe9847bb0b672b3))
* **deps:** update dependency postcss to v8.5.32 ([#2985](https://github.com/MustardSeedNetworks/niac-go/issues/2985)) ([aaa3fbd](https://github.com/MustardSeedNetworks/niac-go/commit/aaa3fbd854fdf0b3a815fe58149f68fd59735d5f))

## [0.124.37](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.36...v0.124.37) (2026-11-02)


### Miscellaneous

* **deps:** lock file maintenance ([#2982](https://github.com/MustardSeedNetworks/niac-go/issues/2982)) ([20b073c](https://github.com/MustardSeedNetworks/niac-go/commit/20b073c54bffe79346a221ce21d31fa2abc0dec2))

## [0.124.36](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.35...v0.124.36) (2026-11-01)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.11 ([#2975](https://github.com/MustardSeedNetworks/niac-go/issues/2975)) ([0fd6b56](https://github.com/MustardSeedNetworks/niac-go/commit/0fd6b560f21ac90a9a164aac6d3e5e1741e5a4ba))


### Miscellaneous

* **deps:** lock file maintenance ([#2978](https://github.com/MustardSeedNetworks/niac-go/issues/2978)) ([5e13cd8](https://github.com/MustardSeedNetworks/niac-go/commit/5e13cd84c08d3ebf1ac68e6137f1bdfb26df4c84))

## [0.124.35](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.34...v0.124.35) (2026-11-01)


### Bug Fixes

* **deps:** update dependency i18next-browser-languagedetector to v8.2.3 ([#2976](https://github.com/MustardSeedNetworks/niac-go/issues/2976)) ([0381d4b](https://github.com/MustardSeedNetworks/niac-go/commit/0381d4be480f4774838d62fc8aa2683cafe6c19b))
* **deps:** update dependency react-i18next to v17.1.9 ([#2977](https://github.com/MustardSeedNetworks/niac-go/issues/2977)) ([743d7b5](https://github.com/MustardSeedNetworks/niac-go/commit/743d7b52a1d747e0db99eae97b3b2315ac9822b9))

## [0.124.34](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.33...v0.124.34) (2026-10-31)


### Miscellaneous

* **deps:** lock file maintenance ([#2972](https://github.com/MustardSeedNetworks/niac-go/issues/2972)) ([f8c37f2](https://github.com/MustardSeedNetworks/niac-go/commit/f8c37f2b6c955282c295c232cc901cb97533f84f))
* **deps:** update dependency i18next-cli to v1.80.4 ([#2974](https://github.com/MustardSeedNetworks/niac-go/issues/2974)) ([edb88dc](https://github.com/MustardSeedNetworks/niac-go/commit/edb88dcbf856fd5a110b2218a36a4d44395a2a21))

## [0.124.33](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.32...v0.124.33) (2026-10-31)


### Miscellaneous

* **deps:** lock file maintenance ([#2968](https://github.com/MustardSeedNetworks/niac-go/issues/2968)) ([8dc58ab](https://github.com/MustardSeedNetworks/niac-go/commit/8dc58ab2407129dd2058122cd0c7500143d75627))
* **deps:** lock file maintenance ([#2971](https://github.com/MustardSeedNetworks/niac-go/issues/2971)) ([74e0594](https://github.com/MustardSeedNetworks/niac-go/commit/74e059469d7fb399984c1c1c716249691515e36e))

## [0.124.32](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.31...v0.124.32) (2026-10-31)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.10 ([#2964](https://github.com/MustardSeedNetworks/niac-go/issues/2964)) ([6585639](https://github.com/MustardSeedNetworks/niac-go/commit/6585639f3e323285f5b40b8d555d74210695fc54))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.6.3 ([#2962](https://github.com/MustardSeedNetworks/niac-go/issues/2962)) ([7c4bf93](https://github.com/MustardSeedNetworks/niac-go/commit/7c4bf9325d1d4de8f88273002e2f49f5e7a375c3))

## [0.124.31](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.30...v0.124.31) (2026-10-31)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.1.8 ([#2965](https://github.com/MustardSeedNetworks/niac-go/issues/2965)) ([cf2eac2](https://github.com/MustardSeedNetworks/niac-go/commit/cf2eac22841380b8a28f7a3320a081f648c70a8f))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.80.1 ([#2963](https://github.com/MustardSeedNetworks/niac-go/issues/2963)) ([ed2bc05](https://github.com/MustardSeedNetworks/niac-go/commit/ed2bc055bd3031450786758e218ed04544a89665))

## [0.124.30](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.29...v0.124.30) (2026-10-31)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.8 ([#2959](https://github.com/MustardSeedNetworks/niac-go/issues/2959)) ([d330957](https://github.com/MustardSeedNetworks/niac-go/commit/d33095766ab9ad6748d5fdca1539f10062bdcd82))
* **deps:** update dependency react-i18next to v17.1.6 ([#2960](https://github.com/MustardSeedNetworks/niac-go/issues/2960)) ([aeef86d](https://github.com/MustardSeedNetworks/niac-go/commit/aeef86dd700daa6c2f55e29f99c7c3e4c7438b3a))


### Miscellaneous

* **deps:** lock file maintenance ([#2966](https://github.com/MustardSeedNetworks/niac-go/issues/2966)) ([15dd1c8](https://github.com/MustardSeedNetworks/niac-go/commit/15dd1c8e3cf427764bbba2e5b428db4b870cd68a))

## [0.124.29](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.28...v0.124.29) (2026-10-31)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.91.0 ([#2954](https://github.com/MustardSeedNetworks/niac-go/issues/2954)) ([cac8e22](https://github.com/MustardSeedNetworks/niac-go/commit/cac8e22a75a0de439892992054b0cb4ed69798cf))


### Miscellaneous

* **deps:** lock file maintenance ([#2957](https://github.com/MustardSeedNetworks/niac-go/issues/2957)) ([da964b7](https://github.com/MustardSeedNetworks/niac-go/commit/da964b77c3fde27fe68652af52374af7a1ac70ea))

## [0.124.28](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.27...v0.124.28) (2026-10-30)


### Bug Fixes

* **deps:** update dependency i18next-browser-languagedetector to v8.2.2 ([#2951](https://github.com/MustardSeedNetworks/niac-go/issues/2951)) ([9c90186](https://github.com/MustardSeedNetworks/niac-go/commit/9c901866bb114304b258c35c0688a928ed9b1677))


### Miscellaneous

* **deps:** lock file maintenance ([#2953](https://github.com/MustardSeedNetworks/niac-go/issues/2953)) ([d1c3124](https://github.com/MustardSeedNetworks/niac-go/commit/d1c3124bdac2ed989d573faf0fc8d3b83eb5845c))

## [0.124.27](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.26...v0.124.27) (2026-10-30)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.7 ([#2950](https://github.com/MustardSeedNetworks/niac-go/issues/2950)) ([a1e306b](https://github.com/MustardSeedNetworks/niac-go/commit/a1e306bc2875d30ab3dec964d16e1935d0a755f2))
* **deps:** update dependency react-i18next to v17.1.5 ([#2952](https://github.com/MustardSeedNetworks/niac-go/issues/2952)) ([5234535](https://github.com/MustardSeedNetworks/niac-go/commit/5234535bd27b12e7adfaa07ada9c836cdc64273c))

## [0.124.26](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.25...v0.124.26) (2026-10-30)


### Miscellaneous

* **deps:** update module github.com/securego/gosec/v2/cmd/gosec to v2.30.0 ([#2946](https://github.com/MustardSeedNetworks/niac-go/issues/2946)) ([daa8eb9](https://github.com/MustardSeedNetworks/niac-go/commit/daa8eb954c4c1af3dd02506bac1930ca0dbf4e51))
* **deps:** update securego/gosec action to v2.30.0 ([#2947](https://github.com/MustardSeedNetworks/niac-go/issues/2947)) ([4b4be1f](https://github.com/MustardSeedNetworks/niac-go/commit/4b4be1f57fdee8d99b565fd12b86bd2b2f7af7e6))

## [0.124.25](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.24...v0.124.25) (2026-10-30)


### Miscellaneous

* **deps:** lock file maintenance ([#2942](https://github.com/MustardSeedNetworks/niac-go/issues/2942)) ([e18022b](https://github.com/MustardSeedNetworks/niac-go/commit/e18022b7d5fd1e2278ca29ed040ede7dfdc9917f))
* **deps:** lock file maintenance ([#2948](https://github.com/MustardSeedNetworks/niac-go/issues/2948)) ([fe16aa8](https://github.com/MustardSeedNetworks/niac-go/commit/fe16aa824fea9218981fca97e1439e72fe79465f))

## [0.124.24](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.23...v0.124.24) (2026-10-29)


### Bug Fixes

* **deps:** update dependency immer to v11.2.9 ([#2940](https://github.com/MustardSeedNetworks/niac-go/issues/2940)) ([26361a1](https://github.com/MustardSeedNetworks/niac-go/commit/26361a1cadc7fb986c9f2c102e7cbad687e903f0))
* **deps:** update dependency react-i18next to v17.1.3 ([#2941](https://github.com/MustardSeedNetworks/niac-go/issues/2941)) ([982030a](https://github.com/MustardSeedNetworks/niac-go/commit/982030a00a50d16ed0e578e35ef415380baed9d7))

## [0.124.23](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.22...v0.124.23) (2026-10-29)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.6 ([#2939](https://github.com/MustardSeedNetworks/niac-go/issues/2939)) ([3136806](https://github.com/MustardSeedNetworks/niac-go/commit/31368067ea3a76658a207114813caf3e94ab32d2))

## [0.124.22](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.21...v0.124.22) (2026-10-29)


### Bug Fixes

* **deps:** update dependency immer to v11.2.8 ([#2935](https://github.com/MustardSeedNetworks/niac-go/issues/2935)) ([d6a27aa](https://github.com/MustardSeedNetworks/niac-go/commit/d6a27aaa253d099bf596b2e604b2c2afcbbff4d0))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.80.0 ([#2932](https://github.com/MustardSeedNetworks/niac-go/issues/2932)) ([824ab85](https://github.com/MustardSeedNetworks/niac-go/commit/824ab85230377b2fdc4cf8253e952821effef6d5))

## [0.124.21](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.20...v0.124.21) (2026-10-29)


### Bug Fixes

* **deps:** update dependency zustand to v5.0.16 ([#2931](https://github.com/MustardSeedNetworks/niac-go/issues/2931)) ([044d94a](https://github.com/MustardSeedNetworks/niac-go/commit/044d94a26c5dbb13aefd3d432a0247c5317d45f5))


### Miscellaneous

* **deps:** lock file maintenance ([#2934](https://github.com/MustardSeedNetworks/niac-go/issues/2934)) ([eb6ee09](https://github.com/MustardSeedNetworks/niac-go/commit/eb6ee09610121b7670bdb97fd4ec60e82cb2c419))

## [0.124.20](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.19...v0.124.20) (2026-10-29)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.1.1 ([#2930](https://github.com/MustardSeedNetworks/niac-go/issues/2930)) ([cf5d157](https://github.com/MustardSeedNetworks/niac-go/commit/cf5d157378071f99aba22f740d04ddf0424d90a2))

## [0.124.19](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.18...v0.124.19) (2026-10-29)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.5 ([#2929](https://github.com/MustardSeedNetworks/niac-go/issues/2929)) ([daa4f86](https://github.com/MustardSeedNetworks/niac-go/commit/daa4f863452c2fccb8380d334bed3ac65959fde4))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.11 ([#2925](https://github.com/MustardSeedNetworks/niac-go/issues/2925)) ([e6f0008](https://github.com/MustardSeedNetworks/niac-go/commit/e6f000869ff3a49905fde92d79b657e747bebba3))

## [0.124.18](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.17...v0.124.18) (2026-10-29)


### Miscellaneous

* **deps:** lock file maintenance ([#2926](https://github.com/MustardSeedNetworks/niac-go/issues/2926)) ([af2c7cb](https://github.com/MustardSeedNetworks/niac-go/commit/af2c7cb3b2c019d34b5580ac374a7ca7c1ae2db3))
* **deps:** update github/codeql-action action to v4.39.1 ([#2923](https://github.com/MustardSeedNetworks/niac-go/issues/2923)) ([10e8d54](https://github.com/MustardSeedNetworks/niac-go/commit/10e8d54c43b54e91a98bf1b017cb19e6898cb486))

## [0.124.17](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.16...v0.124.17) (2026-10-29)


### Bug Fixes

* **deps:** update dependency immer to v11.2.7 ([#2924](https://github.com/MustardSeedNetworks/niac-go/issues/2924)) ([f5f3048](https://github.com/MustardSeedNetworks/niac-go/commit/f5f3048bbbc02ceff6adad30c588822d5c1de113))
* **ui:** order draft-topology endpoint keys by code unit, not locale ([#2921](https://github.com/MustardSeedNetworks/niac-go/issues/2921)) ([0570683](https://github.com/MustardSeedNetworks/niac-go/commit/057068347be56333e8057ea77c950d99e3524d76))

## [0.124.16](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.15...v0.124.16) (2026-10-28)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v6 ([#2873](https://github.com/MustardSeedNetworks/niac-go/issues/2873)) ([d8ce670](https://github.com/MustardSeedNetworks/niac-go/commit/d8ce670e08c7579c3a73bb7a502262b9e6837256))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.6.2 ([#2916](https://github.com/MustardSeedNetworks/niac-go/issues/2916)) ([04939b9](https://github.com/MustardSeedNetworks/niac-go/commit/04939b9a73eea7d1b8b80c508cc841a2f66bf17d))

## [0.124.15](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.14...v0.124.15) (2026-10-28)


### Miscellaneous

* **deps:** lock file maintenance ([#2914](https://github.com/MustardSeedNetworks/niac-go/issues/2914)) ([98f2560](https://github.com/MustardSeedNetworks/niac-go/commit/98f256026030782e4ca30693f54de42c16fae525))
* **deps:** lock file maintenance ([#2918](https://github.com/MustardSeedNetworks/niac-go/issues/2918)) ([9a7bc92](https://github.com/MustardSeedNetworks/niac-go/commit/9a7bc92909e87c1cc3b4531db4fc40f0b719683c))

## [0.124.14](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.13...v0.124.14) (2026-10-28)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.4 ([#2911](https://github.com/MustardSeedNetworks/niac-go/issues/2911)) ([2c5ec80](https://github.com/MustardSeedNetworks/niac-go/commit/2c5ec800a2139693f28a62758f51d2f99585830f))
* **deps:** update dependency lucide-react to v1.61.0 ([#2907](https://github.com/MustardSeedNetworks/niac-go/issues/2907)) ([51f84f8](https://github.com/MustardSeedNetworks/niac-go/commit/51f84f8ce909ecdaf58cf774d5eb9e4ba18170cb))

## [0.124.13](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.12...v0.124.13) (2026-10-28)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.79.1 ([#2910](https://github.com/MustardSeedNetworks/niac-go/issues/2910)) ([e0679d1](https://github.com/MustardSeedNetworks/niac-go/commit/e0679d1c6d7b8b69edbd2b531191a9b7c36518c5))
* **deps:** update markdownlint to v0.24.0 ([#2906](https://github.com/MustardSeedNetworks/niac-go/issues/2906)) ([f504b2b](https://github.com/MustardSeedNetworks/niac-go/commit/f504b2b188fa7a0ed30c6dc43e1d26aac8cc6676))

## [0.124.12](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.11...v0.124.12) (2026-10-28)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.9 ([#2905](https://github.com/MustardSeedNetworks/niac-go/issues/2905)) ([ee412db](https://github.com/MustardSeedNetworks/niac-go/commit/ee412dbfa818fde99f99b702c6c8b3d652ab2305))


### Miscellaneous

* **deps:** lock file maintenance ([#2908](https://github.com/MustardSeedNetworks/niac-go/issues/2908)) ([5d540e4](https://github.com/MustardSeedNetworks/niac-go/commit/5d540e4e2568d256045c41729f1886f143a3fa1b))

## [0.124.11](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.10...v0.124.11) (2026-10-28)


### Bug Fixes

* **deps:** update dependency immer to v11.2.6 ([#2904](https://github.com/MustardSeedNetworks/niac-go/issues/2904)) ([b0715c7](https://github.com/MustardSeedNetworks/niac-go/commit/b0715c73ca9060b4aaa1afa135cef5aa0e95be09))


### Miscellaneous

* **deps:** update dependency vite to v8.3.5 ([#2903](https://github.com/MustardSeedNetworks/niac-go/issues/2903)) ([2fecf08](https://github.com/MustardSeedNetworks/niac-go/commit/2fecf08f91857a68885452d3db4277a4b82a6a39))

## [0.124.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.9...v0.124.10) (2026-10-28)


### Miscellaneous

* **deps:** update dependency @storybook/addon-docs to v10.6.3 ([#2888](https://github.com/MustardSeedNetworks/niac-go/issues/2888)) ([f7418a3](https://github.com/MustardSeedNetworks/niac-go/commit/f7418a3a695ea762dab114b2d1ab2ceed31dbe84))
* **deps:** update node.js to v26.12.1 ([#2902](https://github.com/MustardSeedNetworks/niac-go/issues/2902)) ([a2e73de](https://github.com/MustardSeedNetworks/niac-go/commit/a2e73def09bbd2b01bd31becbcf5558d05fb4922))

## [0.124.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.8...v0.124.9) (2026-10-27)


### Miscellaneous

* **deps:** lock file maintenance ([#2898](https://github.com/MustardSeedNetworks/niac-go/issues/2898)) ([36b60cc](https://github.com/MustardSeedNetworks/niac-go/commit/36b60cc803aec18b4b4b2835cfa5ea4b12f259e7))
* **deps:** update dependency i18next-cli to v1.78.0 ([#2896](https://github.com/MustardSeedNetworks/niac-go/issues/2896)) ([114df0d](https://github.com/MustardSeedNetworks/niac-go/commit/114df0d1335c7098e6b3c3a9765c5744bb291ea9))

## [0.124.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.7...v0.124.8) (2026-10-27)


### Bug Fixes

* **deps:** update dependency immer to v11.2.3 ([#2897](https://github.com/MustardSeedNetworks/niac-go/issues/2897)) ([d3d28a5](https://github.com/MustardSeedNetworks/niac-go/commit/d3d28a545f1951ac6d8ebb16e772c99a0d6581f4))


### Miscellaneous

* **deps:** bump golangci-lint to v2.15.0 ([#2895](https://github.com/MustardSeedNetworks/niac-go/issues/2895)) ([e8585f0](https://github.com/MustardSeedNetworks/niac-go/commit/e8585f0b09be8479e6c57c816f309c0f65c05cd2)), closes [#2894](https://github.com/MustardSeedNetworks/niac-go/issues/2894)

## [0.124.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.6...v0.124.7) (2026-10-27)


### Bug Fixes

* **deps:** update frontend toolchain ([#2809](https://github.com/MustardSeedNetworks/niac-go/issues/2809)) ([01d3457](https://github.com/MustardSeedNetworks/niac-go/commit/01d3457262e22710cd18b017c9e8015658122fb1))


### Continuous Integration

* drop push-time scans and reconcile releases daily ([#2766](https://github.com/MustardSeedNetworks/niac-go/issues/2766)) ([38c60f3](https://github.com/MustardSeedNetworks/niac-go/commit/38c60f3b6cdf9b900028c89ed3f16166af2faf1d))

## [0.124.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.5...v0.124.6) (2026-10-27)


### Miscellaneous

* **deps:** update dependency @chromatic-com/storybook to v5.6.0 ([#2890](https://github.com/MustardSeedNetworks/niac-go/issues/2890)) ([c8cc24e](https://github.com/MustardSeedNetworks/niac-go/commit/c8cc24e8a947fd1e9ef2e9fa407558d01803c7da))

## [0.124.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.4...v0.124.5) (2026-10-27)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.60.0 ([#2886](https://github.com/MustardSeedNetworks/niac-go/issues/2886)) ([a887c39](https://github.com/MustardSeedNetworks/niac-go/commit/a887c39db623812a80251bc0ba4b70b88ab5f1ee))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.8 ([#2885](https://github.com/MustardSeedNetworks/niac-go/issues/2885)) ([d694028](https://github.com/MustardSeedNetworks/niac-go/commit/d69402841d5ec48b05e5b13af3d5be2f3d744dfc))


### Miscellaneous

* **deps:** lock file maintenance ([#2887](https://github.com/MustardSeedNetworks/niac-go/issues/2887)) ([da24408](https://github.com/MustardSeedNetworks/niac-go/commit/da2440843d4fb9978b90e25079685e038bc4d4da))

## [0.124.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.3...v0.124.4) (2026-10-27)


### Bug Fixes

* **deps:** update dependency react-router to v8.5.0 ([#2879](https://github.com/MustardSeedNetworks/niac-go/issues/2879)) ([6e420de](https://github.com/MustardSeedNetworks/niac-go/commit/6e420de3f76275b83f24126df36c46e17b2cb98a))


### Miscellaneous

* **deps:** update storybook monorepo to v10.6.3 ([#2884](https://github.com/MustardSeedNetworks/niac-go/issues/2884)) ([abbc75d](https://github.com/MustardSeedNetworks/niac-go/commit/abbc75d636df795cdb5040611a454443833368ac))

## [0.124.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.2...v0.124.3) (2026-10-27)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.3 ([#2878](https://github.com/MustardSeedNetworks/niac-go/issues/2878)) ([5f6df03](https://github.com/MustardSeedNetworks/niac-go/commit/5f6df03d4086036785667bf5c8d736407734b98e))


### Miscellaneous

* **deps:** lock file maintenance ([#2880](https://github.com/MustardSeedNetworks/niac-go/issues/2880)) ([9a740ff](https://github.com/MustardSeedNetworks/niac-go/commit/9a740ff92f62bd7aba6f12aeb1d99c530aaa86ec))

## [0.124.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.1...v0.124.2) (2026-10-27)


### Bug Fixes

* **deps:** update dependency @codemirror/view to v6.43.15 ([#2876](https://github.com/MustardSeedNetworks/niac-go/issues/2876)) ([ba84f04](https://github.com/MustardSeedNetworks/niac-go/commit/ba84f040563b5a55cca7175b9a6ca1f25db21dd3))
* **deps:** update dependency @tanstack/react-query to v5.104.5 ([#2877](https://github.com/MustardSeedNetworks/niac-go/issues/2877)) ([6b9aa1d](https://github.com/MustardSeedNetworks/niac-go/commit/6b9aa1d82e2b0a86f0748971975138698de079cf))

## [0.124.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.124.0...v0.124.1) (2026-10-26)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.6 ([#2872](https://github.com/MustardSeedNetworks/niac-go/issues/2872)) ([654f4b2](https://github.com/MustardSeedNetworks/niac-go/commit/654f4b28e1b04e7934e1078358787f5715bd1755))

## [0.124.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.37...v0.124.0) (2026-10-26)


### Features

* **snmp:** add niac-corpus-replay for the qualified recording corpus ([#2870](https://github.com/MustardSeedNetworks/niac-go/issues/2870)) ([c6c10fb](https://github.com/MustardSeedNetworks/niac-go/commit/c6c10fb2f59bd0aae9f9d78acb8f8c26e245b2a6))


### Miscellaneous

* **deps:** lock file maintenance ([#2874](https://github.com/MustardSeedNetworks/niac-go/issues/2874)) ([3c71f36](https://github.com/MustardSeedNetworks/niac-go/commit/3c71f36c67aeda148bd78abe3a9d488ff8bc34e1))

## [0.123.37](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.36...v0.123.37) (2026-10-25)


### Code Refactoring

* **protocols:** run the discovery advertisers under foundation supervise ([#2807](https://github.com/MustardSeedNetworks/niac-go/issues/2807)) ([6a3b0df](https://github.com/MustardSeedNetworks/niac-go/commit/6a3b0df32ab7822ad3ead7d7197185fc5901f9a9))


### Miscellaneous

* **deps:** update dependency postcss to v8.5.31 ([#2868](https://github.com/MustardSeedNetworks/niac-go/issues/2868)) ([9f8a06f](https://github.com/MustardSeedNetworks/niac-go/commit/9f8a06ff2be4703d8c0e0381dcd5d750b9d67949))

## [0.123.36](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.35...v0.123.36) (2026-10-25)


### Miscellaneous

* **deps:** lock file maintenance ([#2866](https://github.com/MustardSeedNetworks/niac-go/issues/2866)) ([3eea2de](https://github.com/MustardSeedNetworks/niac-go/commit/3eea2de5913444c0f55404e36619b4ca87f5324f))
* **deps:** update commitlint monorepo to v21.2.4 ([#2865](https://github.com/MustardSeedNetworks/niac-go/issues/2865)) ([b5c045d](https://github.com/MustardSeedNetworks/niac-go/commit/b5c045dad1182af3529eb11e263c356983540d93))

## [0.123.35](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.34...v0.123.35) (2026-10-25)


### Bug Fixes

* **capture:** stop Darwin BPF compile crash and decode raw snmprec IpAddress ([#2864](https://github.com/MustardSeedNetworks/niac-go/issues/2864)) ([52d7bef](https://github.com/MustardSeedNetworks/niac-go/commit/52d7bef7bb068447ebbc53e71fc885c14a8cbebd)), closes [#2749](https://github.com/MustardSeedNetworks/niac-go/issues/2749)


### Miscellaneous

* **deps:** lock file maintenance ([#2862](https://github.com/MustardSeedNetworks/niac-go/issues/2862)) ([176065e](https://github.com/MustardSeedNetworks/niac-go/commit/176065e030ac05f1a652686bfd3cd4b56af3dacc))

## [0.123.34](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.33...v0.123.34) (2026-10-24)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.2 ([#2859](https://github.com/MustardSeedNetworks/niac-go/issues/2859)) ([f0d2f2e](https://github.com/MustardSeedNetworks/niac-go/commit/f0d2f2e41ce15458426a74153a94680ac0cacc59))


### Miscellaneous

* **deps:** lock file maintenance ([#2860](https://github.com/MustardSeedNetworks/niac-go/issues/2860)) ([4a2bd8d](https://github.com/MustardSeedNetworks/niac-go/commit/4a2bd8d593a6e2f7fbee8caaf91baaa7b0907ef9))

## [0.123.33](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.32...v0.123.33) (2026-10-24)


### Bug Fixes

* **deps:** update dependency i18next to v26.5.0 ([#2855](https://github.com/MustardSeedNetworks/niac-go/issues/2855)) ([d37ee9c](https://github.com/MustardSeedNetworks/niac-go/commit/d37ee9cf4f5692615bcc3b0f49e07e26b893e2d8))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.77.0 ([#2854](https://github.com/MustardSeedNetworks/niac-go/issues/2854)) ([63d19ae](https://github.com/MustardSeedNetworks/niac-go/commit/63d19aeeeb87dec40883ed88b2b92fbac88f0691))

## [0.123.32](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.31...v0.123.32) (2026-10-24)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.104.4 ([#2853](https://github.com/MustardSeedNetworks/niac-go/issues/2853)) ([b7c41d0](https://github.com/MustardSeedNetworks/niac-go/commit/b7c41d005c045ea72b87336ebd2f36cf87cf18ab))
* **deps:** update dependency react-i18next to v17.1.0 ([#2856](https://github.com/MustardSeedNetworks/niac-go/issues/2856)) ([e7e95a2](https://github.com/MustardSeedNetworks/niac-go/commit/e7e95a22d4fb4663d4c8637827f89805cd6b844f))

## [0.123.31](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.30...v0.123.31) (2026-10-24)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.21 ([#2830](https://github.com/MustardSeedNetworks/niac-go/issues/2830)) ([795017e](https://github.com/MustardSeedNetworks/niac-go/commit/795017ef640af104aace3fb17ea94a5e58cd02e6))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.13.5 ([#2851](https://github.com/MustardSeedNetworks/niac-go/issues/2851)) ([5ab8c34](https://github.com/MustardSeedNetworks/niac-go/commit/5ab8c346a2741041884aa89eb5cbdf79bf4573ea))

## [0.123.30](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.29...v0.123.30) (2026-10-24)


### Miscellaneous

* **deps:** lock file maintenance ([#2848](https://github.com/MustardSeedNetworks/niac-go/issues/2848)) ([0125ff2](https://github.com/MustardSeedNetworks/niac-go/commit/0125ff244420c55708b83d33193a2c128b5e29d7))

## [0.123.29](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.28...v0.123.29) (2026-10-24)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v5.9.2 ([#2846](https://github.com/MustardSeedNetworks/niac-go/issues/2846)) ([ffd578c](https://github.com/MustardSeedNetworks/niac-go/commit/ffd578ced582272645700c10a2debd2e1cc1ae90))
* **deps:** update dependency lucide-react to v1.59.0 ([#2847](https://github.com/MustardSeedNetworks/niac-go/issues/2847)) ([d7e9058](https://github.com/MustardSeedNetworks/niac-go/commit/d7e90586ac314d2c3db84da7bc627db8037aa717))

## [0.123.28](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.27...v0.123.28) (2026-10-24)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.10.0 ([#2844](https://github.com/MustardSeedNetworks/niac-go/issues/2844)) ([2f22cad](https://github.com/MustardSeedNetworks/niac-go/commit/2f22cad0d240ce865f5227b2342fcf9a3749643d))

## [0.123.27](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.26...v0.123.27) (2026-10-24)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.9.4 ([#2841](https://github.com/MustardSeedNetworks/niac-go/issues/2841)) ([9a65b91](https://github.com/MustardSeedNetworks/niac-go/commit/9a65b91a1f890c9b72d241079e8bcc402e6e86a9))


### Miscellaneous

* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.15.0 ([#2837](https://github.com/MustardSeedNetworks/niac-go/issues/2837)) ([f657de2](https://github.com/MustardSeedNetworks/niac-go/commit/f657de2edfb4dae0c380febc326e9cd15ea7b429))

## [0.123.26](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.25...v0.123.26) (2026-10-24)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.58.0 ([#2838](https://github.com/MustardSeedNetworks/niac-go/issues/2838)) ([196f60b](https://github.com/MustardSeedNetworks/niac-go/commit/196f60b80ed3de82656d082c49a05ef55d64158d))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.9.3 ([#2835](https://github.com/MustardSeedNetworks/niac-go/issues/2835)) ([fca830b](https://github.com/MustardSeedNetworks/niac-go/commit/fca830b5c6a00a8b3068149bfd1c91a9a0ee5c6e))


### Miscellaneous

* **deps:** lock file maintenance ([#2839](https://github.com/MustardSeedNetworks/niac-go/issues/2839)) ([6d71b89](https://github.com/MustardSeedNetworks/niac-go/commit/6d71b89dd339aa9f4d858332254dab4bc0991713))

## [0.123.25](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.24...v0.123.25) (2026-10-23)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.7 ([#2829](https://github.com/MustardSeedNetworks/niac-go/issues/2829)) ([f353139](https://github.com/MustardSeedNetworks/niac-go/commit/f3531395eeb5d7cca35c04d71de24cf273376251))
* **snmp:** preserve imported recording fidelity ([#2834](https://github.com/MustardSeedNetworks/niac-go/issues/2834)) ([87dc111](https://github.com/MustardSeedNetworks/niac-go/commit/87dc11157a162063f737afa2bbf3cb43e5fd7964))

## [0.123.24](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.23...v0.123.24) (2026-10-23)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.9.1 ([#2831](https://github.com/MustardSeedNetworks/niac-go/issues/2831)) ([0a0fbe5](https://github.com/MustardSeedNetworks/niac-go/commit/0a0fbe5afed7a962cebb7abf6edd06aa2499a5b6))


### Miscellaneous

* **deps:** lock file maintenance ([#2827](https://github.com/MustardSeedNetworks/niac-go/issues/2827)) ([dd6216f](https://github.com/MustardSeedNetworks/niac-go/commit/dd6216f1170f5ff2cca90c10189bdc0d0ced8054))

## [0.123.23](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.22...v0.123.23) (2026-10-23)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.18 ([#2817](https://github.com/MustardSeedNetworks/niac-go/issues/2817)) ([3fe78c4](https://github.com/MustardSeedNetworks/niac-go/commit/3fe78c4b1b061e8960d517c46e89b83e3d5493d4))


### Miscellaneous

* **deps:** lock file maintenance ([#2826](https://github.com/MustardSeedNetworks/niac-go/issues/2826)) ([ab74c29](https://github.com/MustardSeedNetworks/niac-go/commit/ab74c2983a09514bcf0b571b75e5579c79cd8b33))

## [0.123.22](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.21...v0.123.22) (2026-10-23)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.6 ([#2816](https://github.com/MustardSeedNetworks/niac-go/issues/2816)) ([e866350](https://github.com/MustardSeedNetworks/niac-go/commit/e866350ef2c36280d8271dbd7b5d4421b32a5331))


### Miscellaneous

* **deps:** update npm to v12.2.1 ([#2815](https://github.com/MustardSeedNetworks/niac-go/issues/2815)) ([a38a997](https://github.com/MustardSeedNetworks/niac-go/commit/a38a99763531a61292487164cb54da1cefe5e5a0))

## [0.123.21](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.20...v0.123.21) (2026-10-23)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.9.0 ([#2820](https://github.com/MustardSeedNetworks/niac-go/issues/2820)) ([3596fff](https://github.com/MustardSeedNetworks/niac-go/commit/3596fff5a2b0d6e05dee66a3f8ec641acb9c6089))


### Miscellaneous

* **deps:** update github/codeql-action action to v4.39.0 ([#2818](https://github.com/MustardSeedNetworks/niac-go/issues/2818)) ([99e0015](https://github.com/MustardSeedNetworks/niac-go/commit/99e0015df02dce9a5b02cf3b95a085b23a8e52dc))
* **deps:** update mustardseednetworks/.github action to v1.14.0 ([#2819](https://github.com/MustardSeedNetworks/niac-go/issues/2819)) ([3a2dcc2](https://github.com/MustardSeedNetworks/niac-go/commit/3a2dcc245717e32ccbb39b82c1d26d83ba498bfe))

## [0.123.20](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.19...v0.123.20) (2026-10-22)


### Miscellaneous

* **deps:** lock file maintenance ([#2821](https://github.com/MustardSeedNetworks/niac-go/issues/2821)) ([eecae40](https://github.com/MustardSeedNetworks/niac-go/commit/eecae4092c98f16af26cd37995c488fd34f38cf1))

## [0.123.19](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.18...v0.123.19) (2026-10-22)


### Miscellaneous

* **deps:** lock file maintenance ([#2798](https://github.com/MustardSeedNetworks/niac-go/issues/2798)) ([991669a](https://github.com/MustardSeedNetworks/niac-go/commit/991669af73ad1cbf775da4cf8e5f55a17abbac3b))
* **deps:** update dependency jsdom to v30.1.3 ([#2813](https://github.com/MustardSeedNetworks/niac-go/issues/2813)) ([c3182cb](https://github.com/MustardSeedNetworks/niac-go/commit/c3182cb9fdf27ab94c9c03a62b6c0b3038486eb5))

## [0.123.18](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.17...v0.123.18) (2026-10-22)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.104.3 ([#2811](https://github.com/MustardSeedNetworks/niac-go/issues/2811)) ([4cd4865](https://github.com/MustardSeedNetworks/niac-go/commit/4cd4865a9613d8a4fd04391ebbb873e05003d314))
* **deps:** update dependency lucide-react to v1.57.0 ([#2799](https://github.com/MustardSeedNetworks/niac-go/issues/2799)) ([f2bcf39](https://github.com/MustardSeedNetworks/niac-go/commit/f2bcf3976af80765d8d4e13de5afde87d2329128))

## [0.123.17](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.16...v0.123.17) (2026-10-21)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.5 ([#2808](https://github.com/MustardSeedNetworks/niac-go/issues/2808)) ([1bcce19](https://github.com/MustardSeedNetworks/niac-go/commit/1bcce1966c7f780543ab5ad1c36a58f0306aa432))

## [0.123.16](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.15...v0.123.16) (2026-10-21)


### Code Refactoring

* **api:** run the API's background loops under foundation supervise ([#2805](https://github.com/MustardSeedNetworks/niac-go/issues/2805)) ([d979d6d](https://github.com/MustardSeedNetworks/niac-go/commit/d979d6d5977b088e85e035cb7d37bbb9de5260b5)), closes [#2800](https://github.com/MustardSeedNetworks/niac-go/issues/2800)

## [0.123.15](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.14...v0.123.15) (2026-10-21)


### Code Refactoring

* **protocols:** run the stack's workers under foundation supervise ([#2801](https://github.com/MustardSeedNetworks/niac-go/issues/2801)) ([d603011](https://github.com/MustardSeedNetworks/niac-go/commit/d6030118eb0c331d3f963c665f43c2a59dceb3a0))


### Miscellaneous

* **deps:** update actions/create-github-app-token action to v3.3.0 ([#2790](https://github.com/MustardSeedNetworks/niac-go/issues/2790)) ([f31f8e2](https://github.com/MustardSeedNetworks/niac-go/commit/f31f8e24e197a8f25f875986fa423d16ed17dcac))
* **deps:** update node.js to v26.12.0 ([#2796](https://github.com/MustardSeedNetworks/niac-go/issues/2796)) ([cac02ca](https://github.com/MustardSeedNetworks/niac-go/commit/cac02ca9f374be04698194a36755a964a56473b9))

## [0.123.14](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.13...v0.123.14) (2026-10-21)


### Bug Fixes

* **deps:** move to Go 1.27.3 for GO-2026-6809 ([#2803](https://github.com/MustardSeedNetworks/niac-go/issues/2803)) ([9e4ce44](https://github.com/MustardSeedNetworks/niac-go/commit/9e4ce449eb5d85d431a912d5526e42d0838cc34e))


### Miscellaneous

* **deps:** lock file maintenance ([#2792](https://github.com/MustardSeedNetworks/niac-go/issues/2792)) ([0521e96](https://github.com/MustardSeedNetworks/niac-go/commit/0521e9663b07f71e16fc4cb1379d294b1975bd7c))
* **deps:** update module honnef.co/go/tools to v0.8.2 ([#2788](https://github.com/MustardSeedNetworks/niac-go/issues/2788)) ([93ff876](https://github.com/MustardSeedNetworks/niac-go/commit/93ff876be2003931dd920f376b2a1d4e9eac6364))
* **deps:** update storybook monorepo to v10.6.2 ([#2789](https://github.com/MustardSeedNetworks/niac-go/issues/2789)) ([cd18b06](https://github.com/MustardSeedNetworks/niac-go/commit/cd18b0666dd93bcb11402f12363c328b6dbf23ae))

## [0.123.13](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.12...v0.123.13) (2026-10-21)


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.8 ([#2785](https://github.com/MustardSeedNetworks/niac-go/issues/2785)) ([9dc065b](https://github.com/MustardSeedNetworks/niac-go/commit/9dc065b5748ef56c97895081896cb40ca49b8d03))

## [0.123.12](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.11...v0.123.12) (2026-10-21)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.56.0 ([#2791](https://github.com/MustardSeedNetworks/niac-go/issues/2791)) ([cc603d4](https://github.com/MustardSeedNetworks/niac-go/commit/cc603d4833a00ae0b0ded8414271a5d9964c1242))


### Miscellaneous

* **deps:** update dependency postcss to v8.5.30 ([#2787](https://github.com/MustardSeedNetworks/niac-go/issues/2787)) ([17d6004](https://github.com/MustardSeedNetworks/niac-go/commit/17d6004e940a037ecd14ef6945883220dbdc05b4))

## [0.123.11](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.10...v0.123.11) (2026-10-20)


### Miscellaneous

* **deps:** update dependency @chromatic-com/storybook to v5.5.1 ([#2784](https://github.com/MustardSeedNetworks/niac-go/issues/2784)) ([e60d07a](https://github.com/MustardSeedNetworks/niac-go/commit/e60d07a91bb6196fbbf3a3f47af85cef97998142))
* **deps:** update dependency i18next-cli to v1.75.3 ([#2786](https://github.com/MustardSeedNetworks/niac-go/issues/2786)) ([8993a6d](https://github.com/MustardSeedNetworks/niac-go/commit/8993a6d0063ef887ee26df6005ded64dc2c09075))

## [0.123.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.9...v0.123.10) (2026-10-19)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.4 ([#2781](https://github.com/MustardSeedNetworks/niac-go/issues/2781)) ([d3a4aa1](https://github.com/MustardSeedNetworks/niac-go/commit/d3a4aa1b03af555e1962ff7e9a71d842e9959929))


### Miscellaneous

* **deps:** update dependency @chromatic-com/storybook to v5.5.0 ([#2782](https://github.com/MustardSeedNetworks/niac-go/issues/2782)) ([d066afd](https://github.com/MustardSeedNetworks/niac-go/commit/d066afd12c4a2a5fe2e7f9f011f1f5749f47c253))

## [0.123.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.8...v0.123.9) (2026-10-19)


### Miscellaneous

* **deps:** update frontend toolchain to v5.0.4 ([#2780](https://github.com/MustardSeedNetworks/niac-go/issues/2780)) ([f94d923](https://github.com/MustardSeedNetworks/niac-go/commit/f94d923618d6cdb3445d0faa8fd6196a25f63d98))
* **deps:** update ossf/scorecard-action action to v2.5.0 ([#2777](https://github.com/MustardSeedNetworks/niac-go/issues/2777)) ([9647ced](https://github.com/MustardSeedNetworks/niac-go/commit/9647ced5999922a44cf583153a9097e4d65b5d64))

## [0.123.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.7...v0.123.8) (2026-10-19)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.104.2 ([#2775](https://github.com/MustardSeedNetworks/niac-go/issues/2775)) ([9d05b0c](https://github.com/MustardSeedNetworks/niac-go/commit/9d05b0c9aae12798dff7ab1eec95a259a7703ccf))


### Miscellaneous

* **deps:** lock file maintenance ([#2778](https://github.com/MustardSeedNetworks/niac-go/issues/2778)) ([fca44a2](https://github.com/MustardSeedNetworks/niac-go/commit/fca44a210c6dc6f3a37187e7d87dfe10ba367820))

## [0.123.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.6...v0.123.7) (2026-10-18)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.90.0 ([#2773](https://github.com/MustardSeedNetworks/niac-go/issues/2773)) ([8f5e7ac](https://github.com/MustardSeedNetworks/niac-go/commit/8f5e7ac81fce2dee3d7ea605c422e6a83fb4b95a))

## [0.123.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.5...v0.123.6) (2026-10-18)


### Miscellaneous

* **deps:** lock file maintenance ([#2772](https://github.com/MustardSeedNetworks/niac-go/issues/2772)) ([bdeeb59](https://github.com/MustardSeedNetworks/niac-go/commit/bdeeb59efb7ead8c3b50938f8ebdde40044c4d27))
* **deps:** update module golang.org/x/vuln to v1.9.0 ([#2769](https://github.com/MustardSeedNetworks/niac-go/issues/2769)) ([7655ffb](https://github.com/MustardSeedNetworks/niac-go/commit/7655ffbc82228cdaa579f6d691517e6f197485af))

## [0.123.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.4...v0.123.5) (2026-10-18)


### Miscellaneous

* **deps:** lock file maintenance ([#2767](https://github.com/MustardSeedNetworks/niac-go/issues/2767)) ([a975e27](https://github.com/MustardSeedNetworks/niac-go/commit/a975e271a14e7e97a287d02e5c8a7b293bad0130))
* **deps:** lock file maintenance ([#2770](https://github.com/MustardSeedNetworks/niac-go/issues/2770)) ([5cd5e74](https://github.com/MustardSeedNetworks/niac-go/commit/5cd5e74546c29a15d4435f7f77764ef3dc8cec8e))

## [0.123.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.3...v0.123.4) (2026-10-17)


### Continuous Integration

* keep merge-queue scans from failing on a deleted ref ([#2764](https://github.com/MustardSeedNetworks/niac-go/issues/2764)) ([ca7915b](https://github.com/MustardSeedNetworks/niac-go/commit/ca7915b7e9bb869c1f2b0e4e9939c16ed6488f2d))

## [0.123.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.2...v0.123.3) (2026-10-17)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.3 ([#2761](https://github.com/MustardSeedNetworks/niac-go/issues/2761)) ([55cec92](https://github.com/MustardSeedNetworks/niac-go/commit/55cec929e832e1fd8756763341efa3ac845d44d3))
* **deps:** update dependency lucide-react to v1.55.0 ([#2762](https://github.com/MustardSeedNetworks/niac-go/issues/2762)) ([7f77ede](https://github.com/MustardSeedNetworks/niac-go/commit/7f77ede52e906bb0f72707b88f6af90af2a2a4cf))

## [0.123.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.1...v0.123.2) (2026-10-16)


### Continuous Integration

* **release:** declare the macOS .pkg in release-artifacts.txt ([#2758](https://github.com/MustardSeedNetworks/niac-go/issues/2758)) ([b585597](https://github.com/MustardSeedNetworks/niac-go/commit/b5855977fedc99d3f10c8a675b800f3dc1b2f2ae))

## [0.123.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.123.0...v0.123.1) (2026-10-16)


### Miscellaneous

* **deps:** lock file maintenance ([#2756](https://github.com/MustardSeedNetworks/niac-go/issues/2756)) ([539abf3](https://github.com/MustardSeedNetworks/niac-go/commit/539abf3f0d403e5777a449f6f26ac5265762c70d))
* **deps:** update dependency @types/node to v26.6.5 ([#2755](https://github.com/MustardSeedNetworks/niac-go/issues/2755)) ([b1522a5](https://github.com/MustardSeedNetworks/niac-go/commit/b1522a5bdd7659fbebf9016b15bf34732e17f792))

## [0.123.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.10...v0.123.0) (2026-10-16)


### Features

* **iperf3:** serve the downstream leg of a tester's iPerf test ([#2751](https://github.com/MustardSeedNetworks/niac-go/issues/2751)) ([9630d16](https://github.com/MustardSeedNetworks/niac-go/commit/9630d162942cba79552821b04cde560bc0a25d49)), closes [#2748](https://github.com/MustardSeedNetworks/niac-go/issues/2748)


### Bug Fixes

* **dns:** forward names a simulated resolver does not hold ([#2754](https://github.com/MustardSeedNetworks/niac-go/issues/2754)) ([b5350cb](https://github.com/MustardSeedNetworks/niac-go/commit/b5350cbd98634b0bb3b9cb169f1cc49c045def31)), closes [#2753](https://github.com/MustardSeedNetworks/niac-go/issues/2753)

## [0.122.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.9...v0.122.10) (2026-10-16)


### Bug Fixes

* **iperf3:** serve the real iperf3 protocol to testers behind the sim router ([#2750](https://github.com/MustardSeedNetworks/niac-go/issues/2750)) ([ca9b02a](https://github.com/MustardSeedNetworks/niac-go/commit/ca9b02a67a29a9c6a931689922d823c824325b5e))
* **snmp:** keep a walk's IP tables unless the scenario authors its own ([#2738](https://github.com/MustardSeedNetworks/niac-go/issues/2738)) ([b29d19c](https://github.com/MustardSeedNetworks/niac-go/commit/b29d19c13b2025c276524cc0e1117a5b38781412)), closes [#2684](https://github.com/MustardSeedNetworks/niac-go/issues/2684)


### Continuous Integration

* call shared product workflows for the common jobs ([#2745](https://github.com/MustardSeedNetworks/niac-go/issues/2745)) ([38e4757](https://github.com/MustardSeedNetworks/niac-go/commit/38e475745fab2bc11d5f7b00e0cf1ff407904ca3))

## [0.122.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.8...v0.122.9) (2026-10-16)


### Continuous Integration

* stop re-running the full suite on main ([#2741](https://github.com/MustardSeedNetworks/niac-go/issues/2741)) ([2cd274b](https://github.com/MustardSeedNetworks/niac-go/commit/2cd274bca08988b33b09f0cfa1d344981a4b424e))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.75.2 ([#2742](https://github.com/MustardSeedNetworks/niac-go/issues/2742)) ([09b698e](https://github.com/MustardSeedNetworks/niac-go/commit/09b698e5af9b464d2828e2a6567268feb2bca3d0))

## [0.122.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.7...v0.122.8) (2026-10-16)


### Bug Fixes

* **linklive:** accept an address for a NetBIOS host with a named sibling ([#2740](https://github.com/MustardSeedNetworks/niac-go/issues/2740)) ([39764ad](https://github.com/MustardSeedNetworks/niac-go/commit/39764adfeaa619dfa2b623a981e33dd74b6fe688))

## [0.122.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.6...v0.122.7) (2026-10-16)


### Miscellaneous

* **deps:** update dependency axe-core to v4.14.0 ([#2605](https://github.com/MustardSeedNetworks/niac-go/issues/2605)) ([6e2aebb](https://github.com/MustardSeedNetworks/niac-go/commit/6e2aebb3ca17be140a772347b1f25c8201903ef6))
* **deps:** update frontend toolchain ([#2564](https://github.com/MustardSeedNetworks/niac-go/issues/2564)) ([30b7e87](https://github.com/MustardSeedNetworks/niac-go/commit/30b7e8708add1f3b294bdc8cd4eccd986d97a96f))

## [0.122.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.5...v0.122.6) (2026-10-16)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.54.0 ([#2735](https://github.com/MustardSeedNetworks/niac-go/issues/2735)) ([bdf4bac](https://github.com/MustardSeedNetworks/niac-go/commit/bdf4bac55fdf92cf1a80d5c8b941358834af26f4))
* **fabric:** decrement a routed reply's TTL once per simulated router ([#2737](https://github.com/MustardSeedNetworks/niac-go/issues/2737)) ([1a08f4d](https://github.com/MustardSeedNetworks/niac-go/commit/1a08f4dbdc0d101768277d2869c8c46b50c3eb40)), closes [#2733](https://github.com/MustardSeedNetworks/niac-go/issues/2733)

## [0.122.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.4...v0.122.5) (2026-10-16)


### Bug Fixes

* **linklive:** read a bundle member edge's VLAN from its Port-channel ([#2729](https://github.com/MustardSeedNetworks/niac-go/issues/2729)) ([6a91430](https://github.com/MustardSeedNetworks/niac-go/commit/6a91430257ccc034505cea6d4a3f4e58be345d20))
* **protocols:** stamp the device's authored TTL on every IPv4 reply ([#2734](https://github.com/MustardSeedNetworks/niac-go/issues/2734)) ([03fd947](https://github.com/MustardSeedNetworks/niac-go/commit/03fd9475343536e6733825f60259ea8749f7d39c)), closes [#2731](https://github.com/MustardSeedNetworks/niac-go/issues/2731)

## [0.122.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.3...v0.122.4) (2026-10-16)


### Continuous Integration

* **workflows:** fold title, body and label rules into one workflow (G-19) ([#2727](https://github.com/MustardSeedNetworks/niac-go/issues/2727)) ([cf6a1e2](https://github.com/MustardSeedNetworks/niac-go/commit/cf6a1e261753426fcbb201006f013e2e9ff91305)), closes [#2725](https://github.com/MustardSeedNetworks/niac-go/issues/2725)


### Miscellaneous

* **deps:** lock file maintenance ([#2728](https://github.com/MustardSeedNetworks/niac-go/issues/2728)) ([4be95f4](https://github.com/MustardSeedNetworks/niac-go/commit/4be95f4dde3877989ab9b0e2da2e329854a1048d))

## [0.122.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.2...v0.122.3) (2026-10-16)


### Continuous Integration

* **license:** scan PRs only when a dependency manifest changes ([#2721](https://github.com/MustardSeedNetworks/niac-go/issues/2721)) ([5e806a1](https://github.com/MustardSeedNetworks/niac-go/commit/5e806a1e552989a2cdd9555bcdab6f794e7ab87f)), closes [#2720](https://github.com/MustardSeedNetworks/niac-go/issues/2720)
* **workflows:** stop PRs the merge queue keeps ejecting ([#2723](https://github.com/MustardSeedNetworks/niac-go/issues/2723)) ([0da38ec](https://github.com/MustardSeedNetworks/niac-go/commit/0da38eca88f067c78d31e7f7e732443cf96ee675)), closes [#2722](https://github.com/MustardSeedNetworks/niac-go/issues/2722)

## [0.122.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.1...v0.122.2) (2026-10-16)


### Bug Fixes

* **ci:** enqueue the release PR at the front of the merge queue ([#2716](https://github.com/MustardSeedNetworks/niac-go/issues/2716)) ([b64d055](https://github.com/MustardSeedNetworks/niac-go/commit/b64d0550673c50a9cca9d19b7caa0ffaaaa3e614))


### Documentation

* **roadmap:** tick the routing MIB criterion after the seed path run ([#2718](https://github.com/MustardSeedNetworks/niac-go/issues/2718)) ([24998d6](https://github.com/MustardSeedNetworks/niac-go/commit/24998d6fdb65576a43e3421efb62da46fefe0029))


### Tests

* **scenario:** run the pack checks as subtests of one fixture ([#2717](https://github.com/MustardSeedNetworks/niac-go/issues/2717)) ([32274c9](https://github.com/MustardSeedNetworks/niac-go/commit/32274c9cde85223bb28ba2280e3322a4fa7e204a))

## [0.122.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.122.0...v0.122.1) (2026-10-15)


### Continuous Integration

* **conformance:** pin ci-conformance to .github v1.14.0 ([#2712](https://github.com/MustardSeedNetworks/niac-go/issues/2712)) ([4e9e11f](https://github.com/MustardSeedNetworks/niac-go/commit/4e9e11f3f99da217f2e06d56ca9381d7532f62c5)), closes [#2711](https://github.com/MustardSeedNetworks/niac-go/issues/2711)


### Miscellaneous

* **deps:** lock file maintenance ([#2710](https://github.com/MustardSeedNetworks/niac-go/issues/2710)) ([f0eb3a8](https://github.com/MustardSeedNetworks/niac-go/commit/f0eb3a8c96eb8de450cfb9723185f2cdbbac6ec5))

## [0.122.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.121.0...v0.122.0) (2026-10-15)


### Features

* **release:** attach the macOS .pkg installer to every release ([#2701](https://github.com/MustardSeedNetworks/niac-go/issues/2701)) ([6ff209e](https://github.com/MustardSeedNetworks/niac-go/commit/6ff209e71b3a0cdc3a8fb07934ef5b09b43b0a86)), closes [#2700](https://github.com/MustardSeedNetworks/niac-go/issues/2700) [#2652](https://github.com/MustardSeedNetworks/niac-go/issues/2652)


### Miscellaneous

* **deps:** lock file maintenance ([#2708](https://github.com/MustardSeedNetworks/niac-go/issues/2708)) ([37d9915](https://github.com/MustardSeedNetworks/niac-go/commit/37d9915ca25275186672a6cf7b99c4e860f7a969))

## [0.121.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.120.1...v0.121.0) (2026-10-15)


### Features

* **scenario:** author wireless client stations on pack access points ([#2707](https://github.com/MustardSeedNetworks/niac-go/issues/2707)) ([7a69f47](https://github.com/MustardSeedNetworks/niac-go/commit/7a69f478d964bf91bb065949269d437f601bc986)), closes [#2705](https://github.com/MustardSeedNetworks/niac-go/issues/2705)


### Bug Fixes

* **windows:** keep the service running when install.ps1 runs over an existing install ([#2702](https://github.com/MustardSeedNetworks/niac-go/issues/2702)) ([94300f1](https://github.com/MustardSeedNetworks/niac-go/commit/94300f1afed1cb778a01355a46a59e11c8119267)), closes [#2699](https://github.com/MustardSeedNetworks/niac-go/issues/2699)


### Documentation

* **attachments:** keep tester dhclient out of the host resolver ([#2704](https://github.com/MustardSeedNetworks/niac-go/issues/2704)) ([c88dc5a](https://github.com/MustardSeedNetworks/niac-go/commit/c88dc5a4bc7afd82646de2a37bf150d721b296ac)), closes [#2703](https://github.com/MustardSeedNetworks/niac-go/issues/2703)

## [0.120.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.120.0...v0.120.1) (2026-10-15)


### Bug Fixes

* **ftp:** greet FTP clients on the pack HP printers (D-NIAC-45) ([#2694](https://github.com/MustardSeedNetworks/niac-go/issues/2694)) ([033adfa](https://github.com/MustardSeedNetworks/niac-go/commit/033adfaafcb27d6b31dc57228e652da4d14eee29)), closes [#2692](https://github.com/MustardSeedNetworks/niac-go/issues/2692)
* **linklive:** accept an address for mDNS-only hosts off the tester network ([#2695](https://github.com/MustardSeedNetworks/niac-go/issues/2695)) ([fa08fda](https://github.com/MustardSeedNetworks/niac-go/commit/fa08fda8589a27d9e29c92b4882b4bd45f3a861a))


### Miscellaneous

* **deps:** lock file maintenance ([#2697](https://github.com/MustardSeedNetworks/niac-go/issues/2697)) ([5c32462](https://github.com/MustardSeedNetworks/niac-go/commit/5c32462ba5d0ef7504b054189d21fd54aaff2578))
* **deps:** update github/codeql-action action to v4.38.3 ([#2696](https://github.com/MustardSeedNetworks/niac-go/issues/2696)) ([22df239](https://github.com/MustardSeedNetworks/niac-go/commit/22df2390482159f17247a51d0c8f07f696239ac7))

## [0.120.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.119.0...v0.120.0) (2026-10-15)


### Features

* **enip:** answer List Identity on the plant PLCs (AI-7) ([#2686](https://github.com/MustardSeedNetworks/niac-go/issues/2686)) ([fafb1e0](https://github.com/MustardSeedNetworks/niac-go/commit/fafb1e0e7a51f65c08342eca8746f90659bcc1a0)), closes [#2685](https://github.com/MustardSeedNetworks/niac-go/issues/2685)


### Bug Fixes

* **linklive:** accept an attachment-pool port that a tester brought up ([#2688](https://github.com/MustardSeedNetworks/niac-go/issues/2688)) ([70e0931](https://github.com/MustardSeedNetworks/niac-go/commit/70e0931eb502bed9e587899edbe54b57125ed7d5))
* **linklive:** compare port-channel links the way Link-Live draws them ([#2687](https://github.com/MustardSeedNetworks/niac-go/issues/2687)) ([57fecf3](https://github.com/MustardSeedNetworks/niac-go/commit/57fecf3b4e433b385cdd6b485a36a45158f3c583))
* **linklive:** expect the faults a pack starts its interfaces with ([#2691](https://github.com/MustardSeedNetworks/niac-go/issues/2691)) ([3978c4c](https://github.com/MustardSeedNetworks/niac-go/commit/3978c4cb2da538f42c6ea4d27a4e6b142dd93833))


### Miscellaneous

* **deps:** lock file maintenance ([#2690](https://github.com/MustardSeedNetworks/niac-go/issues/2690)) ([d64c64a](https://github.com/MustardSeedNetworks/niac-go/commit/d64c64a1cd422a7b33665729f1d1b20a1377e0a8))

## [0.119.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.118.0...v0.119.0) (2026-10-15)


### Features

* **dicom:** answer C-ECHO on pack modalities and the PACS (AI-4) ([#2676](https://github.com/MustardSeedNetworks/niac-go/issues/2676)) ([23602a1](https://github.com/MustardSeedNetworks/niac-go/commit/23602a122d71694b8d3cced5fc185a0af33fa4aa)), closes [#2674](https://github.com/MustardSeedNetworks/niac-go/issues/2674)
* **hl7:** acknowledge MLLP messages on the hospital clinical systems (AI-5) ([#2678](https://github.com/MustardSeedNetworks/niac-go/issues/2678)) ([e6f0b94](https://github.com/MustardSeedNetworks/niac-go/commit/e6f0b9414bbaa726ddf483bac883631d00e4eeb2)), closes [#2677](https://github.com/MustardSeedNetworks/niac-go/issues/2677)
* **modbus:** answer register reads on the plant PLCs (AI-6) ([#2682](https://github.com/MustardSeedNetworks/niac-go/issues/2682)) ([eaac053](https://github.com/MustardSeedNetworks/niac-go/commit/eaac053e20d26d20754a378ca666b7e15eb17b53)), closes [#2681](https://github.com/MustardSeedNetworks/niac-go/issues/2681)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.53.0 ([#2680](https://github.com/MustardSeedNetworks/niac-go/issues/2680)) ([4f96362](https://github.com/MustardSeedNetworks/niac-go/commit/4f9636267f2d2b2e6b2f4b34e8550c265df8ea52))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.75.1 ([#2683](https://github.com/MustardSeedNetworks/niac-go/issues/2683)) ([e04d2f8](https://github.com/MustardSeedNetworks/niac-go/commit/e04d2f89b57372862a2a150489d1e21f1990c5d4))

## [0.118.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.117.0...v0.118.0) (2026-10-15)


### Features

* **jetdirect:** answer PJL on pack printers (AI-3) ([#2673](https://github.com/MustardSeedNetworks/niac-go/issues/2673)) ([23502d9](https://github.com/MustardSeedNetworks/niac-go/commit/23502d96e2eef75b8ab395e3188ab66ce4707369)), closes [#2672](https://github.com/MustardSeedNetworks/niac-go/issues/2672)


### Miscellaneous

* **deps:** update actions/setup-node action to v7.1.0 ([#2671](https://github.com/MustardSeedNetworks/niac-go/issues/2671)) ([e7e79dd](https://github.com/MustardSeedNetworks/niac-go/commit/e7e79dd691176892f8709265f48efb6d620f14d8))

## [0.117.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.116.0...v0.117.0) (2026-10-15)


### Features

* **onvif:** answer WS-Discovery probes on pack cameras (AI-2) ([#2669](https://github.com/MustardSeedNetworks/niac-go/issues/2669)) ([104fb84](https://github.com/MustardSeedNetworks/niac-go/commit/104fb843c63a726c615b5da7b909b5ff6018a6eb)), closes [#2668](https://github.com/MustardSeedNetworks/niac-go/issues/2668)
* **sip:** answer SIP OPTIONS on pack phones (AI-1) ([#2667](https://github.com/MustardSeedNetworks/niac-go/issues/2667)) ([457d500](https://github.com/MustardSeedNetworks/niac-go/commit/457d50018d3857ebf3086f003c6fc1cd738a3954)), closes [#2666](https://github.com/MustardSeedNetworks/niac-go/issues/2666)

## [0.116.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.115.0...v0.116.0) (2026-10-15)


### Features

* **scenario:** author dual-stack IPv6 on every pack ([#2663](https://github.com/MustardSeedNetworks/niac-go/issues/2663)) ([272096f](https://github.com/MustardSeedNetworks/niac-go/commit/272096f2461ee667ae267c1426ae7bcd326c4964))


### Bug Fixes

* **attachment:** keep link control and link-local claims off the client list ([#2664](https://github.com/MustardSeedNetworks/niac-go/issues/2664)) ([720dd32](https://github.com/MustardSeedNetworks/niac-go/commit/720dd322203fdc92edd28870f6e366da1564ad39)), closes [#2651](https://github.com/MustardSeedNetworks/niac-go/issues/2651)


### Miscellaneous

* **deps:** lock file maintenance ([#2662](https://github.com/MustardSeedNetworks/niac-go/issues/2662)) ([64b7dc0](https://github.com/MustardSeedNetworks/niac-go/commit/64b7dc0e588c71a6160b2eab773d642b212aea0f))

## [0.115.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.114.1...v0.115.0) (2026-10-14)


### Features

* **fabric:** route IPv6 through static routes on the attachment router ([#2659](https://github.com/MustardSeedNetworks/niac-go/issues/2659)) ([350440a](https://github.com/MustardSeedNetworks/niac-go/commit/350440a2b88eb7de1aca6c603072ee2d0298544b))


### Miscellaneous

* **deps:** lock file maintenance ([#2660](https://github.com/MustardSeedNetworks/niac-go/issues/2660)) ([72c352e](https://github.com/MustardSeedNetworks/niac-go/commit/72c352ed2eb518bbeee08a65d1c17cf27a2b6780))

## [0.114.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.114.0...v0.114.1) (2026-10-14)


### Bug Fixes

* **protocols:** answer DNS and TCP over IPv6 like the IPv4 paths do ([#2653](https://github.com/MustardSeedNetworks/niac-go/issues/2653)) ([d63ff0b](https://github.com/MustardSeedNetworks/niac-go/commit/d63ff0bba6cb18877500b1ce523f3f218ea90169))


### Documentation

* **attachments:** correct the three-tester runbook from the CT304 run ([#2656](https://github.com/MustardSeedNetworks/niac-go/issues/2656)) ([f6b1e60](https://github.com/MustardSeedNetworks/niac-go/commit/f6b1e60296ea9456cb8b10c404096fcefcb25be1))


### Miscellaneous

* **deps:** lock file maintenance ([#2658](https://github.com/MustardSeedNetworks/niac-go/issues/2658)) ([113b559](https://github.com/MustardSeedNetworks/niac-go/commit/113b559fb1a0ac3267bd9f4358e93e684c434932))

## [0.114.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.18...v0.114.0) (2026-10-14)


### Features

* **fabric:** answer IPv6 neighbour discovery and off-link traffic through the fabric ([#2647](https://github.com/MustardSeedNetworks/niac-go/issues/2647)) ([b0abbfa](https://github.com/MustardSeedNetworks/niac-go/commit/b0abbfafcb43716b7e3645d19088015c0fc79fb7))


### Bug Fixes

* **deps:** update codemirror ([#2644](https://github.com/MustardSeedNetworks/niac-go/issues/2644)) ([0ffb0bc](https://github.com/MustardSeedNetworks/niac-go/commit/0ffb0bccb4ed07131da82ce0c49a0100c44ebf8f))


### Tests

* **ui:** remove the cold-start cost from the DevicesPage link tests ([#2648](https://github.com/MustardSeedNetworks/niac-go/issues/2648)) ([8f2ea03](https://github.com/MustardSeedNetworks/niac-go/commit/8f2ea031e43167b98064171507b52de08ee3a221)), closes [#2524](https://github.com/MustardSeedNetworks/niac-go/issues/2524)


### Miscellaneous

* **deps:** lock file maintenance ([#2646](https://github.com/MustardSeedNetworks/niac-go/issues/2646)) ([5a5b95f](https://github.com/MustardSeedNetworks/niac-go/commit/5a5b95fd3fadef62485d73cc62ea43c7d116e8ca))
* **deps:** lock file maintenance ([#2650](https://github.com/MustardSeedNetworks/niac-go/issues/2650)) ([104159b](https://github.com/MustardSeedNetworks/niac-go/commit/104159b2acd16e3c15032591196c04274e0dd759))
* **deps:** update dependency i18next-cli to v1.75.0 ([#2645](https://github.com/MustardSeedNetworks/niac-go/issues/2645)) ([db20d89](https://github.com/MustardSeedNetworks/niac-go/commit/db20d89b02b70b1bc83f5b5f25c3ba726802975d))

## [0.113.18](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.17...v0.113.18) (2026-10-14)


### Miscellaneous

* **deps:** lock file maintenance ([#2642](https://github.com/MustardSeedNetworks/niac-go/issues/2642)) ([6a443a5](https://github.com/MustardSeedNetworks/niac-go/commit/6a443a56155473ecc0c101c046ffa03fca9eca07))
* **deps:** update github actions ([#2640](https://github.com/MustardSeedNetworks/niac-go/issues/2640)) ([38c5d00](https://github.com/MustardSeedNetworks/niac-go/commit/38c5d007f76f81d40dc934ed09595b0137d30db0))

## [0.113.17](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.16...v0.113.17) (2026-10-14)


### Miscellaneous

* **deps:** lock file maintenance ([#2639](https://github.com/MustardSeedNetworks/niac-go/issues/2639)) ([46db55d](https://github.com/MustardSeedNetworks/niac-go/commit/46db55d7cb8e85a2e4cf6375679d2fa5dabbfdb4))

## [0.113.16](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.15...v0.113.16) (2026-10-14)


### Continuous Integration

* **release:** judge pending release notes on merge_group only ([#2636](https://github.com/MustardSeedNetworks/niac-go/issues/2636)) ([5364f37](https://github.com/MustardSeedNetworks/niac-go/commit/5364f37c6c0491f02b1c044fa5ea696d91b1ec99)), closes [#2635](https://github.com/MustardSeedNetworks/niac-go/issues/2635)


### Miscellaneous

* **deps:** lock file maintenance ([#2637](https://github.com/MustardSeedNetworks/niac-go/issues/2637)) ([2bee945](https://github.com/MustardSeedNetworks/niac-go/commit/2bee945976121f453e0d8ab5308f449b9ad7aab9))

## [0.113.15](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.14...v0.113.15) (2026-10-14)


### Miscellaneous

* **deps:** lock file maintenance ([#2633](https://github.com/MustardSeedNetworks/niac-go/issues/2633)) ([3c4a0ec](https://github.com/MustardSeedNetworks/niac-go/commit/3c4a0ece6e53851af00239eef69860663dbb5382))

## [0.113.14](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.13...v0.113.14) (2026-10-14)


### Miscellaneous

* **deps:** lock file maintenance ([#2631](https://github.com/MustardSeedNetworks/niac-go/issues/2631)) ([50aed4b](https://github.com/MustardSeedNetworks/niac-go/commit/50aed4bcb32a1b072768ee0d09664a6edbb8ed3d))

## [0.113.13](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.12...v0.113.13) (2026-10-14)


### Bug Fixes

* **ci:** let the release-notes guard pass commits merged after an untagged release ([#2629](https://github.com/MustardSeedNetworks/niac-go/issues/2629)) ([df14f48](https://github.com/MustardSeedNetworks/niac-go/commit/df14f4837764e84c777c5f625388dc6a90c77b47)), closes [#2628](https://github.com/MustardSeedNetworks/niac-go/issues/2628)


### Miscellaneous

* **deps:** lock file maintenance ([#2627](https://github.com/MustardSeedNetworks/niac-go/issues/2627)) ([13b668b](https://github.com/MustardSeedNetworks/niac-go/commit/13b668b7a577a7ecba6128aff95894f262d197a1))

## [0.113.12](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.11...v0.113.12) (2026-10-14)


### Bug Fixes

* **content:** adopt the packaged bundle over an unreadable index ([#2623](https://github.com/MustardSeedNetworks/niac-go/issues/2623)) ([8f8de46](https://github.com/MustardSeedNetworks/niac-go/commit/8f8de46ec336616b20dd966f1ace55747f83f53b)), closes [#2470](https://github.com/MustardSeedNetworks/niac-go/issues/2470)
* **devicecli:** answer SSH exec requests like a network device ([#2625](https://github.com/MustardSeedNetworks/niac-go/issues/2625)) ([4574fd2](https://github.com/MustardSeedNetworks/niac-go/commit/4574fd29be8c4b60a33be38b4d5a5d604cee66d7)), closes [#2517](https://github.com/MustardSeedNetworks/niac-go/issues/2517)
* **snmp:** parse walk integers that carry a net-snmp UNITS suffix ([#2621](https://github.com/MustardSeedNetworks/niac-go/issues/2621)) ([bb0436a](https://github.com/MustardSeedNetworks/niac-go/commit/bb0436a3f8c8cd6b71995909cc5ad9bf688f7498)), closes [#2501](https://github.com/MustardSeedNetworks/niac-go/issues/2501)


### Miscellaneous

* **deps:** lock file maintenance ([#2622](https://github.com/MustardSeedNetworks/niac-go/issues/2622)) ([f50de9b](https://github.com/MustardSeedNetworks/niac-go/commit/f50de9bfc52e242996338a954b49874c13275c7f))
* **deps:** update node.js to v26.11.1 ([#2626](https://github.com/MustardSeedNetworks/niac-go/issues/2626)) ([2ff97ee](https://github.com/MustardSeedNetworks/niac-go/commit/2ff97eeceba5bea05d951ac4523bdd81c95f3485))

## [0.113.11](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.10...v0.113.11) (2026-10-13)


### Bug Fixes

* **lab:** probe the address the daemon bound in deploy-validate ([#2619](https://github.com/MustardSeedNetworks/niac-go/issues/2619)) ([9e4fb0a](https://github.com/MustardSeedNetworks/niac-go/commit/9e4fb0a845da4d1826a3e05bf0e808736ea1e2e1)), closes [#2613](https://github.com/MustardSeedNetworks/niac-go/issues/2613)


### Miscellaneous

* **deps:** lock file maintenance ([#2618](https://github.com/MustardSeedNetworks/niac-go/issues/2618)) ([bdbaeaa](https://github.com/MustardSeedNetworks/niac-go/commit/bdbaeaac44f790dfad354e53af3802dcbb5d8713))

## [0.113.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.9...v0.113.10) (2026-10-13)


### Bug Fixes

* **service:** stop telling Windows users to enable automatic startup ([#2615](https://github.com/MustardSeedNetworks/niac-go/issues/2615)) ([56cbab2](https://github.com/MustardSeedNetworks/niac-go/commit/56cbab287718b99bea553d3e9d9f52d605935e91)), closes [#2300](https://github.com/MustardSeedNetworks/niac-go/issues/2300)


### Miscellaneous

* **deps:** lock file maintenance ([#2614](https://github.com/MustardSeedNetworks/niac-go/issues/2614)) ([4c7d3f3](https://github.com/MustardSeedNetworks/niac-go/commit/4c7d3f320fc14ade4a17c812fd738d12c2661ece))
* **deps:** lock file maintenance ([#2617](https://github.com/MustardSeedNetworks/niac-go/issues/2617)) ([4501562](https://github.com/MustardSeedNetworks/niac-go/commit/4501562d6b36d10c03d08e90c999215810220ec9))

## [0.113.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.8...v0.113.9) (2026-10-13)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.16 ([#2611](https://github.com/MustardSeedNetworks/niac-go/issues/2611)) ([794b54a](https://github.com/MustardSeedNetworks/niac-go/commit/794b54a51b267d86d85242ff63fb15f7abd55c97))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.74.8 ([#2610](https://github.com/MustardSeedNetworks/niac-go/issues/2610)) ([6ed4250](https://github.com/MustardSeedNetworks/niac-go/commit/6ed42501264992677fbbaa3c47349d5606c0d177))

## [0.113.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.7...v0.113.8) (2026-10-13)


### Bug Fixes

* **deps:** update dependency nanoid to v6.0.2 ([#2607](https://github.com/MustardSeedNetworks/niac-go/issues/2607)) ([a73cc10](https://github.com/MustardSeedNetworks/niac-go/commit/a73cc106bd4ba8f670015dd9f88955a599b73231))


### Miscellaneous

* **deps:** lock file maintenance ([#2606](https://github.com/MustardSeedNetworks/niac-go/issues/2606)) ([6a7212b](https://github.com/MustardSeedNetworks/niac-go/commit/6a7212bdfd8b94072850b8dabb4f69ea5b72ee37))
* **deps:** lock file maintenance ([#2609](https://github.com/MustardSeedNetworks/niac-go/issues/2609)) ([bcda21e](https://github.com/MustardSeedNetworks/niac-go/commit/bcda21e9db8607feddb7eddc532547df547967e5))
* **deps:** update dependency @vitejs/plugin-react to v6.1.2 ([#2602](https://github.com/MustardSeedNetworks/niac-go/issues/2602)) ([2657241](https://github.com/MustardSeedNetworks/niac-go/commit/2657241a677ae440cb4e8309ca2212f3fb8bfeaf))
* **deps:** update dependency i18next-cli to v1.74.6 ([#2603](https://github.com/MustardSeedNetworks/niac-go/issues/2603)) ([54a0d8b](https://github.com/MustardSeedNetworks/niac-go/commit/54a0d8b316fb4a9917551204b2c22476a3556eb2))
* **deps:** update dependency postcss to v8.5.29 ([#2604](https://github.com/MustardSeedNetworks/niac-go/issues/2604)) ([44e7c69](https://github.com/MustardSeedNetworks/niac-go/commit/44e7c696cf1434f5db1b1de9fc66e5468a994942))

## [0.113.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.6...v0.113.7) (2026-10-12)


### Miscellaneous

* **deps:** lock file maintenance ([#2600](https://github.com/MustardSeedNetworks/niac-go/issues/2600)) ([74b44f9](https://github.com/MustardSeedNetworks/niac-go/commit/74b44f98623b5dbad011886700291dc043349697))

## [0.113.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.5...v0.113.6) (2026-10-12)


### Miscellaneous

* **deps:** lock file maintenance ([#2597](https://github.com/MustardSeedNetworks/niac-go/issues/2597)) ([05c1532](https://github.com/MustardSeedNetworks/niac-go/commit/05c1532fbe2a7fb8644d94f1069812c65910b4ea))
* **deps:** lock file maintenance ([#2599](https://github.com/MustardSeedNetworks/niac-go/issues/2599)) ([a3f1500](https://github.com/MustardSeedNetworks/niac-go/commit/a3f15005df10cb1f9ac7732b875b3d7ef96159ea))

## [0.113.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.4...v0.113.5) (2026-10-11)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.52.0 ([#2596](https://github.com/MustardSeedNetworks/niac-go/issues/2596)) ([eb900ea](https://github.com/MustardSeedNetworks/niac-go/commit/eb900ea51ecea003dbf46db423da86bc1ee6259a))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.7.4 ([#2595](https://github.com/MustardSeedNetworks/niac-go/issues/2595)) ([945e729](https://github.com/MustardSeedNetworks/niac-go/commit/945e729fcc5a15914a01c8964e52dcbfabd42efb))


### Miscellaneous

* **deps:** update dependency jsdom to v30.1.2 ([#2594](https://github.com/MustardSeedNetworks/niac-go/issues/2594)) ([673e83d](https://github.com/MustardSeedNetworks/niac-go/commit/673e83d29132a47974fa712a576787c2d36f635c))
* **deps:** update ubuntu:26.04 docker digest to f144425 ([#2592](https://github.com/MustardSeedNetworks/niac-go/issues/2592)) ([60556b7](https://github.com/MustardSeedNetworks/niac-go/commit/60556b7b754a924e64c356c455521efb6d6f0260))

## [0.113.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.3...v0.113.4) (2026-10-10)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.51.0 ([#2591](https://github.com/MustardSeedNetworks/niac-go/issues/2591)) ([b0bb286](https://github.com/MustardSeedNetworks/niac-go/commit/b0bb286aea7e4281568a8baf55d0d809ed532b42))


### Miscellaneous

* **deps:** lock file maintenance ([#2589](https://github.com/MustardSeedNetworks/niac-go/issues/2589)) ([78837d1](https://github.com/MustardSeedNetworks/niac-go/commit/78837d14099650ccd754a11bf2b86dca90894c0c))

## [0.113.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.2...v0.113.3) (2026-10-10)


### Bug Fixes

* **deps:** move to Go 1.27.2 and x/net v0.61.0 for GO-2026-6617 ([#2587](https://github.com/MustardSeedNetworks/niac-go/issues/2587)) ([cf2b638](https://github.com/MustardSeedNetworks/niac-go/commit/cf2b6385bbb4f5ad93dfb86a68bcea51ea9d48ae)), closes [#2586](https://github.com/MustardSeedNetworks/niac-go/issues/2586)
* **deps:** update dependency @tanstack/react-query to v5.104.1 ([#2579](https://github.com/MustardSeedNetworks/niac-go/issues/2579)) ([3ad1605](https://github.com/MustardSeedNetworks/niac-go/commit/3ad16059ad17c5882cc4d26c9d1ef27df5931fb0))
* **deps:** update dependency immer to v11.1.21 ([#2584](https://github.com/MustardSeedNetworks/niac-go/issues/2584)) ([4516487](https://github.com/MustardSeedNetworks/niac-go/commit/451648731197b56b6f13d8d22144861d471f41ee))
* **deps:** update dependency lucide-react to v1.50.0 ([#2581](https://github.com/MustardSeedNetworks/niac-go/issues/2581)) ([1943407](https://github.com/MustardSeedNetworks/niac-go/commit/1943407d1188203562ea6930927b96780b7afb1a))
* **deps:** update go dependencies ([#2580](https://github.com/MustardSeedNetworks/niac-go/issues/2580)) ([5c1d788](https://github.com/MustardSeedNetworks/niac-go/commit/5c1d788c6457f9e5d5e518da069430b6402b22da))
* **deps:** update gopacket to v1.7.4 to drop the duplicate darwin -lpcap ([#2585](https://github.com/MustardSeedNetworks/niac-go/issues/2585)) ([57e5a4d](https://github.com/MustardSeedNetworks/niac-go/commit/57e5a4d04158cc2262685e6734a95d64ad27c9a8)), closes [#1597](https://github.com/MustardSeedNetworks/niac-go/issues/1597)
* **ui:** set color-scheme so native controls follow the dark theme ([#2583](https://github.com/MustardSeedNetworks/niac-go/issues/2583)) ([ac1bb91](https://github.com/MustardSeedNetworks/niac-go/commit/ac1bb91d0f9515e63e0409916e18114c792599f2)), closes [#2582](https://github.com/MustardSeedNetworks/niac-go/issues/2582)


### Miscellaneous

* **deps:** lock file maintenance ([#2578](https://github.com/MustardSeedNetworks/niac-go/issues/2578)) ([3cc3367](https://github.com/MustardSeedNetworks/niac-go/commit/3cc33671fe5d3f7b29f277a921c6d180ea53a61d))

## [0.113.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.1...v0.113.2) (2026-10-08)


### Miscellaneous

* **deps:** lock file maintenance ([#2576](https://github.com/MustardSeedNetworks/niac-go/issues/2576)) ([bd33eed](https://github.com/MustardSeedNetworks/niac-go/commit/bd33eed6017a5116a11f5cab6e88973dcc36afd2))
* **deps:** update dependency i18next-cli to v1.74.4 ([#2575](https://github.com/MustardSeedNetworks/niac-go/issues/2575)) ([bf80b00](https://github.com/MustardSeedNetworks/niac-go/commit/bf80b009ab9e8c446fddfb9dae4d07cc56973633))

## [0.113.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.113.0...v0.113.1) (2026-10-08)


### Miscellaneous

* **deps:** lock file maintenance ([#2572](https://github.com/MustardSeedNetworks/niac-go/issues/2572)) ([f11b489](https://github.com/MustardSeedNetworks/niac-go/commit/f11b4890c92e09c9fddfd91795f5c7d67b7363e2))
* **deps:** update dependency @chromatic-com/storybook to v5.4.0 ([#2574](https://github.com/MustardSeedNetworks/niac-go/issues/2574)) ([946b1fb](https://github.com/MustardSeedNetworks/niac-go/commit/946b1fb54f28d6a1bd8feb880b38d3102031642d))

## [0.113.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.112.1...v0.113.0) (2026-10-07)


### Features

* **api:** carry roams in the draft behaviours request ([#2556](https://github.com/MustardSeedNetworks/niac-go/issues/2556)) ([4fbd32e](https://github.com/MustardSeedNetworks/niac-go/commit/4fbd32e4b3bb39cf712d6e32c0c40e5375053abd))


### Bug Fixes

* **deps:** bump source-map-js to 1.2.2 for GHSA-68fv-2mgg-jv7q ([#2558](https://github.com/MustardSeedNetworks/niac-go/issues/2558)) ([afe205e](https://github.com/MustardSeedNetworks/niac-go/commit/afe205eb3be6e37e95ab17f2e7d2c4b9e3ae6f4b)), closes [#2557](https://github.com/MustardSeedNetworks/niac-go/issues/2557)
* **deps:** update dependency lucide-react to v1.49.0 ([#2555](https://github.com/MustardSeedNetworks/niac-go/issues/2555)) ([628cc25](https://github.com/MustardSeedNetworks/niac-go/commit/628cc25be099f474e8da915953ec2268ffe1dd62))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.7.1 ([#2566](https://github.com/MustardSeedNetworks/niac-go/issues/2566)) ([faa172e](https://github.com/MustardSeedNetworks/niac-go/commit/faa172ed860720c020a71f4a8722968918530997))


### Documentation

* **platform:** retake the Fedora cell against the v0.112.1 RPM ([#2561](https://github.com/MustardSeedNetworks/niac-go/issues/2561)) ([ac1786a](https://github.com/MustardSeedNetworks/niac-go/commit/ac1786a062c10bf2882e2027bb5019dc0260c323))


### Tests

* **ui:** wait for the device action result before asserting it ([#2563](https://github.com/MustardSeedNetworks/niac-go/issues/2563)) ([57449b9](https://github.com/MustardSeedNetworks/niac-go/commit/57449b934b544c04662b3470f5b17fd1cb83e8b0)), closes [#2562](https://github.com/MustardSeedNetworks/niac-go/issues/2562)


### Miscellaneous

* **deps:** lock file maintenance ([#2553](https://github.com/MustardSeedNetworks/niac-go/issues/2553)) ([a7a88f3](https://github.com/MustardSeedNetworks/niac-go/commit/a7a88f31dedd244072b6ba938951407d6eb29727))
* **deps:** lock file maintenance ([#2571](https://github.com/MustardSeedNetworks/niac-go/issues/2571)) ([250964e](https://github.com/MustardSeedNetworks/niac-go/commit/250964ed3f3de166c3691648572300abca135142))
* **deps:** migrate the UI test stack to vitest 5 ([#2570](https://github.com/MustardSeedNetworks/niac-go/issues/2570)) ([274806e](https://github.com/MustardSeedNetworks/niac-go/commit/274806e074763fcfec89d38f17b4a15136e53b99)), closes [#2569](https://github.com/MustardSeedNetworks/niac-go/issues/2569)
* **deps:** pin docker/dockerfile docker tag to 4edf897 ([#2568](https://github.com/MustardSeedNetworks/niac-go/issues/2568)) ([55486d0](https://github.com/MustardSeedNetworks/niac-go/commit/55486d06c4e8263ebb60be7c91eeca5f47f50788))
* **deps:** update dependency i18next-cli to v1.74.3 ([#2565](https://github.com/MustardSeedNetworks/niac-go/issues/2565)) ([7881f2f](https://github.com/MustardSeedNetworks/niac-go/commit/7881f2f0c76dcf686bce18f5cda78642a22e03bb))
* **deps:** update npm to v12.2.0 ([#2567](https://github.com/MustardSeedNetworks/niac-go/issues/2567)) ([52ad6ea](https://github.com/MustardSeedNetworks/niac-go/commit/52ad6ea27f25c36394adc86b6d2c16db0b3cf699))
* **deps:** update storybook monorepo to v10.6.1 ([#2554](https://github.com/MustardSeedNetworks/niac-go/issues/2554)) ([1664aae](https://github.com/MustardSeedNetworks/niac-go/commit/1664aae33aa8e705c21d3412a6ab3fdcd8dc3cab))

## [0.112.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.112.0...v0.112.1) (2026-10-05)


### Miscellaneous

* **deps:** lock file maintenance ([#2549](https://github.com/MustardSeedNetworks/niac-go/issues/2549)) ([31d2ec2](https://github.com/MustardSeedNetworks/niac-go/commit/31d2ec2d81fa93f20e1b687ee3569666ff446ef6))
* **deps:** lock file maintenance ([#2551](https://github.com/MustardSeedNetworks/niac-go/issues/2551)) ([c9c34c6](https://github.com/MustardSeedNetworks/niac-go/commit/c9c34c6e5751fed755422eef355bdf19075a4e24))

## [0.112.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.111.0...v0.112.0) (2026-10-05)


### Features

* **deploy:** build a Docker image from a release archive ([#2548](https://github.com/MustardSeedNetworks/niac-go/issues/2548)) ([51766a2](https://github.com/MustardSeedNetworks/niac-go/commit/51766a2d36dd8324b9dd9a9fb392ef6e71d3ad6b)), closes [#2547](https://github.com/MustardSeedNetworks/niac-go/issues/2547)
* **wifi:** let a roam drop the old radio's transmit power (W1) ([#2542](https://github.com/MustardSeedNetworks/niac-go/issues/2542)) ([ed39590](https://github.com/MustardSeedNetworks/niac-go/commit/ed395905454bcdbbca99111274dd3d06e53d62ce)), closes [#2541](https://github.com/MustardSeedNetworks/niac-go/issues/2541)
* **wifi:** let a roam name its cause, radio down ([#2540](https://github.com/MustardSeedNetworks/niac-go/issues/2540)) ([4b0a239](https://github.com/MustardSeedNetworks/niac-go/commit/4b0a239f873a58f4043e0d305601da234e9fd4cb)), closes [#2539](https://github.com/MustardSeedNetworks/niac-go/issues/2539)


### Bug Fixes

* **daemon:** keep a session's config path across a restart under a linked root ([#2545](https://github.com/MustardSeedNetworks/niac-go/issues/2545)) ([53fa4c4](https://github.com/MustardSeedNetworks/niac-go/commit/53fa4c4498f800554b3cde876532791ffeb6f9a6)), closes [#2385](https://github.com/MustardSeedNetworks/niac-go/issues/2385)


### Miscellaneous

* **deps:** lock file maintenance ([#2543](https://github.com/MustardSeedNetworks/niac-go/issues/2543)) ([c1c68f1](https://github.com/MustardSeedNetworks/niac-go/commit/c1c68f1c3969bc060fb0531b0680145c4e1429ef))
* **deps:** lock file maintenance ([#2546](https://github.com/MustardSeedNetworks/niac-go/issues/2546)) ([3d0f664](https://github.com/MustardSeedNetworks/niac-go/commit/3d0f66477fbf3b3d61fd3b883553db9b24332193))

## [0.111.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.110.0...v0.111.0) (2026-10-05)


### Features

* **dhcp:** lease to other networks through a DHCP relay (W1) ([#2538](https://github.com/MustardSeedNetworks/niac-go/issues/2538)) ([f509d96](https://github.com/MustardSeedNetworks/niac-go/commit/f509d96adc1107894f23bc4fb566fac40bd25451)), closes [#2536](https://github.com/MustardSeedNetworks/niac-go/issues/2536)
* **wifi:** roam authored stations between access points ([#2535](https://github.com/MustardSeedNetworks/niac-go/issues/2535)) ([6cd972c](https://github.com/MustardSeedNetworks/niac-go/commit/6cd972c773d7219266fbaa60e501a4a9b9cf135c)), closes [#2533](https://github.com/MustardSeedNetworks/niac-go/issues/2533)

## [0.110.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.109.0...v0.110.0) (2026-10-05)


### Features

* **wifi:** report joined APs and their stations from the wireless controller ([#2531](https://github.com/MustardSeedNetworks/niac-go/issues/2531)) ([5ce3093](https://github.com/MustardSeedNetworks/niac-go/commit/5ce3093e90bd690d2f1f2b8cf515c94c5782dc98)), closes [#2530](https://github.com/MustardSeedNetworks/niac-go/issues/2530)


### Code Refactoring

* **ui:** drop FC&lt;&gt; component typing and guard against its return ([#2528](https://github.com/MustardSeedNetworks/niac-go/issues/2528)) ([732679c](https://github.com/MustardSeedNetworks/niac-go/commit/732679ce14fe68c6c73b171e0bc6a9a33ae92b0d)), closes [#2527](https://github.com/MustardSeedNetworks/niac-go/issues/2527)


### Miscellaneous

* **deps:** lock file maintenance ([#2529](https://github.com/MustardSeedNetworks/niac-go/issues/2529)) ([53a8ec0](https://github.com/MustardSeedNetworks/niac-go/commit/53a8ec013dfb042ee87b62226c97f2f978d3817a))

## [0.109.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.108.3...v0.109.0) (2026-10-05)


### Features

* **fabric:** accept an optional IPv6 prefix on networks and interfaces ([#2510](https://github.com/MustardSeedNetworks/niac-go/issues/2510)) ([f91080f](https://github.com/MustardSeedNetworks/niac-go/commit/f91080f821356fd1be0cf8d5c5f4e25b37bb95f0))
* **fabric:** let one attachment pool span several switches ([#2514](https://github.com/MustardSeedNetworks/niac-go/issues/2514)) ([85263c8](https://github.com/MustardSeedNetworks/niac-go/commit/85263c80673992cc0a1e131e015694b572bb2797))
* **ssh:** serve SSH on pack devices without a daemon secret ([#2525](https://github.com/MustardSeedNetworks/niac-go/issues/2525)) ([d704bfd](https://github.com/MustardSeedNetworks/niac-go/commit/d704bfd8b5cf8bcb978d805144ca461feda6111d)), closes [#2522](https://github.com/MustardSeedNetworks/niac-go/issues/2522)


### Bug Fixes

* **daemon:** recover a session when one saved device state record no longer validates ([#2513](https://github.com/MustardSeedNetworks/niac-go/issues/2513)) ([e8f710e](https://github.com/MustardSeedNetworks/niac-go/commit/e8f710e984e2946c56c017c31f07f823bdfc22c4)), closes [#2481](https://github.com/MustardSeedNetworks/niac-go/issues/2481)
* **deps:** update dependency @lezer/highlight to v1.2.5 ([#2523](https://github.com/MustardSeedNetworks/niac-go/issues/2523)) ([bc64c3e](https://github.com/MustardSeedNetworks/niac-go/commit/bc64c3e8da4f3f0b2f81b2ed2a827bc7acba94fc))
* **deps:** update dependency @tanstack/react-query to v5.104.0 ([#2452](https://github.com/MustardSeedNetworks/niac-go/issues/2452)) ([b0bbf17](https://github.com/MustardSeedNetworks/niac-go/commit/b0bbf178f4fd34d45dc2d231e0df92f9e5e0bdec))
* **deps:** update dependency react-hook-form to v7.89.0 ([#2456](https://github.com/MustardSeedNetworks/niac-go/issues/2456)) ([958d302](https://github.com/MustardSeedNetworks/niac-go/commit/958d30247d82a944a73dc67135b02b488fb940e4))
* **windows:** clear the Windows cross-lint findings in the service commands ([#2519](https://github.com/MustardSeedNetworks/niac-go/issues/2519)) ([03ccd97](https://github.com/MustardSeedNetworks/niac-go/commit/03ccd977357c56f72ec8866e4dc8030279ce7d58))


### Continuous Integration

* **release:** parse each queued commit with its PR's override block ([#2518](https://github.com/MustardSeedNetworks/niac-go/issues/2518)) ([3dd5f37](https://github.com/MustardSeedNetworks/niac-go/commit/3dd5f37da3cd0f197442ba66fd9c585a1fdf7526)), closes [#2509](https://github.com/MustardSeedNetworks/niac-go/issues/2509)
* **release:** skip release-please while the release PR is queued ([#2521](https://github.com/MustardSeedNetworks/niac-go/issues/2521)) ([f044c82](https://github.com/MustardSeedNetworks/niac-go/commit/f044c82cb1c40a66dfbded02537dd78a8ac6614b))
* run the macOS and Windows backend jobs only in the merge queue and on main ([#2516](https://github.com/MustardSeedNetworks/niac-go/issues/2516)) ([abbead9](https://github.com/MustardSeedNetworks/niac-go/commit/abbead98af39693a0ab23e2ea602275800a09158)), closes [#2515](https://github.com/MustardSeedNetworks/niac-go/issues/2515)


### Miscellaneous

* **deps:** lock file maintenance ([#2301](https://github.com/MustardSeedNetworks/niac-go/issues/2301)) ([f05e0f8](https://github.com/MustardSeedNetworks/niac-go/commit/f05e0f8cf49b1c63bf7ca85e71424dda9d453bff))
* **deps:** lock file maintenance ([#2512](https://github.com/MustardSeedNetworks/niac-go/issues/2512)) ([b35a8af](https://github.com/MustardSeedNetworks/niac-go/commit/b35a8af0e50cbc4972ea25aeae1876224dc2191c))
* **deps:** update dependency @types/node to v26.6.3 ([#2451](https://github.com/MustardSeedNetworks/niac-go/issues/2451)) ([d8edea1](https://github.com/MustardSeedNetworks/niac-go/commit/d8edea1c00bc4f8d163e0ff30465c5bf8767d6ec))
* **deps:** update dependency i18next-cli to v1.74.2 ([#2526](https://github.com/MustardSeedNetworks/niac-go/issues/2526)) ([2a06cb3](https://github.com/MustardSeedNetworks/niac-go/commit/2a06cb37a11f865fc890812fe1981921018ba30f))

## [0.108.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.108.2...v0.108.3) (2026-10-04)


### Bug Fixes

* **behavior:** log a timeline that stops on a refused fault ([#2503](https://github.com/MustardSeedNetworks/niac-go/issues/2503)) ([8acb2e3](https://github.com/MustardSeedNetworks/niac-go/commit/8acb2e31ef5c97e53225db438ee33486f86891ee)), closes [#2482](https://github.com/MustardSeedNetworks/niac-go/issues/2482)
* **fabric:** send router advertisements from routers on the attachment network ([#2508](https://github.com/MustardSeedNetworks/niac-go/issues/2508)) ([67720ad](https://github.com/MustardSeedNetworks/niac-go/commit/67720ad65925c571608c12775a61e8a5b2c160a1))
* **snmp:** refuse poe_loss on a captured PSE table and say why ([#2497](https://github.com/MustardSeedNetworks/niac-go/issues/2497)) ([f653e8e](https://github.com/MustardSeedNetworks/niac-go/commit/f653e8eaa015721b6584bfd692b3ede7dfff3fd5)), closes [#1972](https://github.com/MustardSeedNetworks/niac-go/issues/1972)


### Documentation

* **design:** name the true source of the Nexus 7000 non-numeric OIDs ([#2502](https://github.com/MustardSeedNetworks/niac-go/issues/2502)) ([b86a46c](https://github.com/MustardSeedNetworks/niac-go/commit/b86a46caabcbe6bc08c8264e87ca469e021173db))
* explain where testers attach and add a three-tester runbook ([#2506](https://github.com/MustardSeedNetworks/niac-go/issues/2506)) ([de64bf5](https://github.com/MustardSeedNetworks/niac-go/commit/de64bf5b62cfc35894eb495dbad42b1a8780da7d)), closes [#2504](https://github.com/MustardSeedNetworks/niac-go/issues/2504)


### Tests

* **daemon:** drive the stale capture completion directly instead of by call order ([#2507](https://github.com/MustardSeedNetworks/niac-go/issues/2507)) ([33ebaaf](https://github.com/MustardSeedNetworks/niac-go/commit/33ebaafbae78be8fc3550c2f9521679cf9fd0bf4)), closes [#2458](https://github.com/MustardSeedNetworks/niac-go/issues/2458)


### Continuous Integration

* **e2e:** run the browser suites on Ubuntu 26.04 to avoid bundled libsoup 3.6.5 ([#2500](https://github.com/MustardSeedNetworks/niac-go/issues/2500)) ([b3b3ffa](https://github.com/MustardSeedNetworks/niac-go/commit/b3b3ffa40890c0f25cbe21884e61b7818f51f2a3))
* **release:** fail the merge queue on a commit release-please cannot parse ([#2495](https://github.com/MustardSeedNetworks/niac-go/issues/2495)) ([19f9e5e](https://github.com/MustardSeedNetworks/niac-go/commit/19f9e5eb5992361833b8ab3cb1e1c06d7eba333e)), closes [#2389](https://github.com/MustardSeedNetworks/niac-go/issues/2389)


### Miscellaneous

* **deps:** update msys2/setup-msys2 action to v2.33.0 ([#2496](https://github.com/MustardSeedNetworks/niac-go/issues/2496)) ([a401284](https://github.com/MustardSeedNetworks/niac-go/commit/a401284b4a89367ba9d564169c983630f1bb85cd))
* **scenario:** record babble, map_to_ip and ttl as hand-authoring only ([#2498](https://github.com/MustardSeedNetworks/niac-go/issues/2498)) ([dc7ee93](https://github.com/MustardSeedNetworks/niac-go/commit/dc7ee933844dd86b6bcd62701f36c2a8c1c488d9)), closes [#2138](https://github.com/MustardSeedNetworks/niac-go/issues/2138)

## [0.108.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.108.1...v0.108.2) (2026-10-04)


### Bug Fixes

* **api:** list starter networks from the library alone and drop the empty built-in listing ([#2492](https://github.com/MustardSeedNetworks/niac-go/issues/2492)) ([1898715](https://github.com/MustardSeedNetworks/niac-go/commit/1898715b9a2b766b069b9917f84451248ea415ce)), closes [#2131](https://github.com/MustardSeedNetworks/niac-go/issues/2131)


### Code Refactoring

* **replay:** own the replay request and state types ([#2493](https://github.com/MustardSeedNetworks/niac-go/issues/2493)) ([ae74e93](https://github.com/MustardSeedNetworks/niac-go/commit/ae74e933d832d5a5bcbdf1e63f2689bc8466fb82))

## [0.108.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.108.0...v0.108.1) (2026-10-04)


### Bug Fixes

* **i18n:** move the copy the tightened gate finds into the locale files ([#2488](https://github.com/MustardSeedNetworks/niac-go/issues/2488)) ([282e664](https://github.com/MustardSeedNetworks/niac-go/commit/282e66488af611fddfaad0f580533233b7f59c39))
* **protocols:** bring a pool port up when a client is placed on it ([#2490](https://github.com/MustardSeedNetworks/niac-go/issues/2490)) ([2c5f1d8](https://github.com/MustardSeedNetworks/niac-go/commit/2c5f1d8227652751987021946db9ab3978f0f1a2)), closes [#2363](https://github.com/MustardSeedNetworks/niac-go/issues/2363)


### Documentation

* **adr:** link the fleet API styles decision from the ADR index ([#2486](https://github.com/MustardSeedNetworks/niac-go/issues/2486)) ([12dce2b](https://github.com/MustardSeedNetworks/niac-go/commit/12dce2b2d038dc690b2a13fa24b8841b1a65a1c9))

## [0.108.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.107.1...v0.108.0) (2026-10-04)


### Features

* **scenario:** give each vertical pack a storage, virtualisation and backup tier ([#2480](https://github.com/MustardSeedNetworks/niac-go/issues/2480)) ([c4611be](https://github.com/MustardSeedNetworks/niac-go/commit/c4611be857179c17fbbe0a6fc9049484761ae434))


### Documentation

* **ledger:** record the M5-4 seed consumer acceptance ([#2485](https://github.com/MustardSeedNetworks/niac-go/issues/2485)) ([fea44a6](https://github.com/MustardSeedNetworks/niac-go/commit/fea44a6bdbf3c96b2d75607435785e661f3d07fe)), closes [#2484](https://github.com/MustardSeedNetworks/niac-go/issues/2484)

## [0.107.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.107.0...v0.107.1) (2026-10-04)


### Bug Fixes

* **daemon:** size the device budget to the host's memory ([#2471](https://github.com/MustardSeedNetworks/niac-go/issues/2471)) ([1190ce8](https://github.com/MustardSeedNetworks/niac-go/commit/1190ce8f17e41b67007c68a8cdc91f0cc3738928))
* **scenario:** pack devices trap link changes to the site collector, which decodes them ([#2475](https://github.com/MustardSeedNetworks/niac-go/issues/2475)) ([c0baf23](https://github.com/MustardSeedNetworks/niac-go/commit/c0baf231170ad775b8f39d8eceea414b9aba549d)), closes [#2472](https://github.com/MustardSeedNetworks/niac-go/issues/2472)
* **ui:** lay a chain of switches out as one rank ([#2477](https://github.com/MustardSeedNetworks/niac-go/issues/2477)) ([2ac8c05](https://github.com/MustardSeedNetworks/niac-go/commit/2ac8c05f3d376f284f0863faf7bc291eeac4dd9e)), closes [#2106](https://github.com/MustardSeedNetworks/niac-go/issues/2106)


### Continuous Integration

* **release:** declare the artifacts each release publishes ([#2479](https://github.com/MustardSeedNetworks/niac-go/issues/2479)) ([d97bae5](https://github.com/MustardSeedNetworks/niac-go/commit/d97bae5eea05cbdc68c5f8c7f98f0d5848bbadc7)), closes [#2478](https://github.com/MustardSeedNetworks/niac-go/issues/2478)

## [0.107.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.106.2...v0.107.0) (2026-10-04)


### Features

* **scenario:** add the hospital pharmacy system and the plant OPC UA server ([#2464](https://github.com/MustardSeedNetworks/niac-go/issues/2464)) ([bfb6a3f](https://github.com/MustardSeedNetworks/niac-go/commit/bfb6a3ff59832da69d3a12d78065aaa32551090d))


### Bug Fixes

* **deps:** update module github.com/gopacket/gopacket to v1.7.3 ([#2466](https://github.com/MustardSeedNetworks/niac-go/issues/2466)) ([3f69a21](https://github.com/MustardSeedNetworks/niac-go/commit/3f69a211e6a75d40bc3d8851c0800821eb4733f1))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.7.0 ([#2468](https://github.com/MustardSeedNetworks/niac-go/issues/2468)) ([4086734](https://github.com/MustardSeedNetworks/niac-go/commit/40867347f3857495c4a62cffa6f97bbf812b137b))
* **scenario:** pack notifications reach the site collector and stay off the wire ([#2467](https://github.com/MustardSeedNetworks/niac-go/issues/2467)) ([c4a4593](https://github.com/MustardSeedNetworks/niac-go/commit/c4a4593f75f27dc7af53f8cc9352dc063bd84228)), closes [#2410](https://github.com/MustardSeedNetworks/niac-go/issues/2410)

## [0.106.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.106.1...v0.106.2) (2026-10-03)


### Bug Fixes

* **deps:** update module github.com/mustardseednetworks/foundation to v0.6.3 ([#2453](https://github.com/MustardSeedNetworks/niac-go/issues/2453)) ([5e61081](https://github.com/MustardSeedNetworks/niac-go/commit/5e61081f60568db411dc1e078ae2ce23c569bad8))
* **snmp:** report SNMPv3 refusals per RFC 3414 instead of dropping them ([#2462](https://github.com/MustardSeedNetworks/niac-go/issues/2462)) ([439ddcf](https://github.com/MustardSeedNetworks/niac-go/commit/439ddcf14409ca97299606436890d1b6e86118b8)), closes [#2370](https://github.com/MustardSeedNetworks/niac-go/issues/2370) [#2461](https://github.com/MustardSeedNetworks/niac-go/issues/2461)

## [0.106.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.106.0...v0.106.1) (2026-10-03)


### Bug Fixes

* **daemon:** remove a session's inline config when it is replaced or stopped ([#2450](https://github.com/MustardSeedNetworks/niac-go/issues/2450)) ([922267e](https://github.com/MustardSeedNetworks/niac-go/commit/922267e89ad467145120f89a9ca38212207a68ed)), closes [#2444](https://github.com/MustardSeedNetworks/niac-go/issues/2444)
* **scenario:** count manifest observations from what the agents serve ([#2460](https://github.com/MustardSeedNetworks/niac-go/issues/2460)) ([6cabcba](https://github.com/MustardSeedNetworks/niac-go/commit/6cabcbaaa7b24ddba84b30c50252a53344089e2a)), closes [#2353](https://github.com/MustardSeedNetworks/niac-go/issues/2353)


### Miscellaneous

* **deps:** update dependency lint-staged to v17.6.0 ([#2457](https://github.com/MustardSeedNetworks/niac-go/issues/2457)) ([94c8929](https://github.com/MustardSeedNetworks/niac-go/commit/94c8929b3a9dfb58be18ab7ce427a1bb2d752236))

## [0.106.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.105.0...v0.106.0) (2026-10-03)


### Features

* **scenario:** add each vertical's other workload systems to the server block ([#2448](https://github.com/MustardSeedNetworks/niac-go/issues/2448)) ([f2afc7d](https://github.com/MustardSeedNetworks/niac-go/commit/f2afc7d6409ec1389709eebdafc7b6dc755516e1))


### Bug Fixes

* **ci:** baseline internal/authstate and drop ts-prune's unpatched braces advisory ([#2455](https://github.com/MustardSeedNetworks/niac-go/issues/2455)) ([af10fe6](https://github.com/MustardSeedNetworks/niac-go/commit/af10fe6f90953318d93d9e5b2299799c6da8ab5e))

## [0.105.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.104.0...v0.105.0) (2026-10-02)


### Features

* **scenario:** widen the wired client tier past one model per vertical ([#2447](https://github.com/MustardSeedNetworks/niac-go/issues/2447)) ([8ea27ae](https://github.com/MustardSeedNetworks/niac-go/commit/8ea27ae9e7e9d125ddb63d1af2d5299a9a82e4de))


### Tests

* **ui:** wait on SimulationSection's ready state, not a cold role query ([#2445](https://github.com/MustardSeedNetworks/niac-go/issues/2445)) ([eea3233](https://github.com/MustardSeedNetworks/niac-go/commit/eea323334b05635b86979999afdd3e0891ef5a71)), closes [#2439](https://github.com/MustardSeedNetworks/niac-go/issues/2439)

## [0.104.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.103.0...v0.104.0) (2026-10-02)


### Features

* **scenario:** add the NAS and conference room to every vertical's common tier ([#2442](https://github.com/MustardSeedNetworks/niac-go/issues/2442)) ([35e3ea5](https://github.com/MustardSeedNetworks/niac-go/commit/35e3ea567bd7aacc0d534fcab110b1846ed4a6f3))


### Bug Fixes

* **deps:** update dependency @xyflow/react to v12.12.0 ([#2425](https://github.com/MustardSeedNetworks/niac-go/issues/2425)) ([95964b9](https://github.com/MustardSeedNetworks/niac-go/commit/95964b9d9613d607622868fba77c2e20817be610))

## [0.103.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.102.1...v0.103.0) (2026-10-02)


### Features

* **scenario:** resize the campus pack to the presentation design ([#2440](https://github.com/MustardSeedNetworks/niac-go/issues/2440)) ([6d78548](https://github.com/MustardSeedNetworks/niac-go/commit/6d78548fd5359c206a7a01c7ba2ed64a0950c7b3))

## [0.102.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.102.0...v0.102.1) (2026-10-02)


### Bug Fixes

* **ui:** keep the debug log viewer's footprint when the first line arrives ([#2437](https://github.com/MustardSeedNetworks/niac-go/issues/2437)) ([197ca4c](https://github.com/MustardSeedNetworks/niac-go/commit/197ca4c059686bfb30f64882af7387ce8a395a76)), closes [#2298](https://github.com/MustardSeedNetworks/niac-go/issues/2298)


### Continuous Integration

* **layering:** gate domain packages against outer-layer imports ([#2436](https://github.com/MustardSeedNetworks/niac-go/issues/2436)) ([273e1ba](https://github.com/MustardSeedNetworks/niac-go/commit/273e1bafd1d16beb52a5a106537d75bc4b52fea6)), closes [#2435](https://github.com/MustardSeedNetworks/niac-go/issues/2435)

## [0.102.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.101.0...v0.102.0) (2026-10-02)


### Features

* **make:** add validate-touched, the targeted inner loop ([#2433](https://github.com/MustardSeedNetworks/niac-go/issues/2433)) ([ae9bd3b](https://github.com/MustardSeedNetworks/niac-go/commit/ae9bd3b4f481d7d59b8c9064daa9bdd1ca571c51))
* **scenario:** resize the service-provider pack to the presentation design ([#2429](https://github.com/MustardSeedNetworks/niac-go/issues/2429)) ([6d0f852](https://github.com/MustardSeedNetworks/niac-go/commit/6d0f852ce04562294f83414fec29cf2e0cdefb92))

## [0.101.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.100.0...v0.101.0) (2026-10-01)


### Features

* **scenario:** resize the manufacturing pack to the presentation design ([#2426](https://github.com/MustardSeedNetworks/niac-go/issues/2426)) ([e3c3b7e](https://github.com/MustardSeedNetworks/niac-go/commit/e3c3b7ed4c4ff8211f9b1a768c736cb0b7c83b6e))
* **scenario:** resize the retail pack to the presentation design ([#2428](https://github.com/MustardSeedNetworks/niac-go/issues/2428)) ([03a65b2](https://github.com/MustardSeedNetworks/niac-go/commit/03a65b2a0cb49af6e85f0ba2e02da2f2153f6bea))
* **scenario:** resize the warehouse pack and raise the site endpoint cap ([#2422](https://github.com/MustardSeedNetworks/niac-go/issues/2422)) ([573732d](https://github.com/MustardSeedNetworks/niac-go/commit/573732d855d920c848ea19cfdb07c85d5b1042ce))


### Bug Fixes

* **ui:** mount the phone drawer's rail only while it is open ([#2427](https://github.com/MustardSeedNetworks/niac-go/issues/2427)) ([21782e7](https://github.com/MustardSeedNetworks/niac-go/commit/21782e77a8a729e5021d95b36bd7bed4f162d07e)), closes [#2284](https://github.com/MustardSeedNetworks/niac-go/issues/2284)
* **ui:** translate the 50 copy sites the shared gate baselined ([#2421](https://github.com/MustardSeedNetworks/niac-go/issues/2421)) ([7c5c6e5](https://github.com/MustardSeedNetworks/niac-go/commit/7c5c6e508e614a21972ae14d6af23cd451ed2d34)), closes [#2403](https://github.com/MustardSeedNetworks/niac-go/issues/2403)


### Miscellaneous

* **deps:** update dependency vite to v8.3.1 ([#2424](https://github.com/MustardSeedNetworks/niac-go/issues/2424)) ([1ab3309](https://github.com/MustardSeedNetworks/niac-go/commit/1ab3309681fa248655e228d894cada2be90a9506))
* **deps:** update github/codeql-action action to v4.38.2 ([#2420](https://github.com/MustardSeedNetworks/niac-go/issues/2420)) ([75a2bbf](https://github.com/MustardSeedNetworks/niac-go/commit/75a2bbf2312ad40964000e7004e3b9bceebf660a))

## [0.100.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.99.0...v0.100.0) (2026-10-01)


### Features

* **scenario:** resize the hospital pack to a two-building medical center ([#2416](https://github.com/MustardSeedNetworks/niac-go/issues/2416)) ([e303dee](https://github.com/MustardSeedNetworks/niac-go/commit/e303dee08557c94cbae88a9e9e8551e864a99bc3))


### Bug Fixes

* **deps:** update dependency @lezer/highlight to v1.2.4 ([#2417](https://github.com/MustardSeedNetworks/niac-go/issues/2417)) ([93cae3c](https://github.com/MustardSeedNetworks/niac-go/commit/93cae3c18de8fa73f1667bfa7164712628658419))
* **deps:** update dependency lucide-react to v1.48.0 ([#2418](https://github.com/MustardSeedNetworks/niac-go/issues/2418)) ([a282731](https://github.com/MustardSeedNetworks/niac-go/commit/a28273165ee52954968b3235a9b86cba60e14707))

## [0.99.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.98.0...v0.99.0) (2026-10-01)


### Features

* **scenario:** bundle core-distribution uplinks as port-channels (P5-9) ([#2413](https://github.com/MustardSeedNetworks/niac-go/issues/2413)) ([faeafd1](https://github.com/MustardSeedNetworks/niac-go/commit/faeafd1a0ecd472a3a7980eeb46102181f1dcaaa))
* **ui:** say "scenario" everywhere and remove /api/v1/templates (R-E) ([#2412](https://github.com/MustardSeedNetworks/niac-go/issues/2412)) ([e511a72](https://github.com/MustardSeedNetworks/niac-go/commit/e511a724ef75585dc4ac2975f089621d0ee7a1a5)), closes [#2219](https://github.com/MustardSeedNetworks/niac-go/issues/2219)

## [0.98.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.97.0...v0.98.0) (2026-10-01)


### Features

* **attachment:** move a re-pinned client on the running session (AP-6) ([#2407](https://github.com/MustardSeedNetworks/niac-go/issues/2407)) ([5ff0aea](https://github.com/MustardSeedNetworks/niac-go/commit/5ff0aea8c1f968644d6af8c5a633325163b9a7d3)), closes [#2406](https://github.com/MustardSeedNetworks/niac-go/issues/2406)
* **protocols:** send unsolicited router advertisements at the authored period (P5-9) ([#2409](https://github.com/MustardSeedNetworks/niac-go/issues/2409)) ([31808ba](https://github.com/MustardSeedNetworks/niac-go/commit/31808ba81c2ff6edd316a362f40d6739bd498979))


### Miscellaneous

* **deps:** update github/codeql-action action to v4.38.1 ([#2356](https://github.com/MustardSeedNetworks/niac-go/issues/2356)) ([6d6e604](https://github.com/MustardSeedNetworks/niac-go/commit/6d6e604527326b881e0813bc69aa237b08dee55b))

## [0.97.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.96.4...v0.97.0) (2026-09-30)


### Features

* **snmp:** publish a port-channel as an ieee8023adLag over its members ([#2405](https://github.com/MustardSeedNetworks/niac-go/issues/2405)) ([fb97941](https://github.com/MustardSeedNetworks/niac-go/commit/fb979419b055a7400fe4ac7fce1efeedd3e17e48))


### Bug Fixes

* **attachment:** report the session's port pool in the fabric status ([#2400](https://github.com/MustardSeedNetworks/niac-go/issues/2400)) ([c688181](https://github.com/MustardSeedNetworks/niac-go/commit/c6881812e3227b652fc712fee2e983406ddfe727))


### Continuous Integration

* **i18n:** gate hardcoded copy with the shared i18n check ([#2404](https://github.com/MustardSeedNetworks/niac-go/issues/2404)) ([029b442](https://github.com/MustardSeedNetworks/niac-go/commit/029b4429b0879ec82125925759d148bc3d8aeff8)), closes [#2402](https://github.com/MustardSeedNetworks/niac-go/issues/2402)

## [0.96.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.96.3...v0.96.4) (2026-09-30)


### Bug Fixes

* **deps:** update codemirror ([#2398](https://github.com/MustardSeedNetworks/niac-go/issues/2398)) ([48554e2](https://github.com/MustardSeedNetworks/niac-go/commit/48554e2a4faf11152cd5f8adea2632dec959023a))

## [0.96.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.96.2...v0.96.3) (2026-09-29)


### Miscellaneous

* **deps:** update dependency jsdom to v30.1.1 ([#2396](https://github.com/MustardSeedNetworks/niac-go/issues/2396)) ([2823b33](https://github.com/MustardSeedNetworks/niac-go/commit/2823b3304fdeecdd5494899c4726d406d6defac5))

## [0.96.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.96.1...v0.96.2) (2026-09-28)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.103.2 ([#2393](https://github.com/MustardSeedNetworks/niac-go/issues/2393)) ([e8d6893](https://github.com/MustardSeedNetworks/niac-go/commit/e8d6893cff7192a8d74ee9f0e598326d7b1773c6))
* **deps:** update dependency react-i18next to v17.0.15 ([#2394](https://github.com/MustardSeedNetworks/niac-go/issues/2394)) ([0a6934d](https://github.com/MustardSeedNetworks/niac-go/commit/0a6934d5dc871b10911cd1831d43627097f38a93))

## [0.96.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.96.0...v0.96.1) (2026-09-27)


### Miscellaneous

* **deps:** update pre-commit hook davidanson/markdownlint-cli2 to v0.23.3 ([#2391](https://github.com/MustardSeedNetworks/niac-go/issues/2391)) ([9ff4ad0](https://github.com/MustardSeedNetworks/niac-go/commit/9ff4ad0d35e5fa43227d2c83f32db47027d7c1a9))

## [0.96.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.98...v0.96.0) (2026-09-27)


### Features

* **api:** re-pin an attached client to a pool port (AP-4 slice 2) ([#2379](https://github.com/MustardSeedNetworks/niac-go/issues/2379)) ([030c52c](https://github.com/MustardSeedNetworks/niac-go/commit/030c52cf008ba51b9c89a9afa2e05b27829a5e4d))
* **scenario:** serve SNMPv3 authPriv on every managed pack device ([#2371](https://github.com/MustardSeedNetworks/niac-go/issues/2371)) ([2660bb4](https://github.com/MustardSeedNetworks/niac-go/commit/2660bb491d5f927c17eef48c80e0d132e3b9c53f))
* **ui:** move an attached client to a free pool port (AP-4 slice 3) ([#2388](https://github.com/MustardSeedNetworks/niac-go/issues/2388)) ([a8788c1](https://github.com/MustardSeedNetworks/niac-go/commit/a8788c150068b87e6e8fa420f390879275f37f88))
* **ui:** show and move a switch's attached clients on the topology page (AP-4 slice 4) ([#2390](https://github.com/MustardSeedNetworks/niac-go/issues/2390)) ([7a199f5](https://github.com/MustardSeedNetworks/niac-go/commit/7a199f506b7563c5c2626f8aa7b8ab5e5625af39))


### Bug Fixes

* **security:** replace G703 nosec suppressions with os.Root confinement ([#2384](https://github.com/MustardSeedNetworks/niac-go/issues/2384)) ([b13b73e](https://github.com/MustardSeedNetworks/niac-go/commit/b13b73e01caa9db60a1ee83caee9e41c57ea2b0b)), closes [#2383](https://github.com/MustardSeedNetworks/niac-go/issues/2383)
* **security:** route walk_validator write through pathconfine ([#2387](https://github.com/MustardSeedNetworks/niac-go/issues/2387)) ([f7e0cb7](https://github.com/MustardSeedNetworks/niac-go/commit/f7e0cb79284992949e27750987d79304aed87352))
* **ui:** drop variants on [@layer](https://github.com/layer) components classes and gate them ([#2378](https://github.com/MustardSeedNetworks/niac-go/issues/2378)) ([a5234ec](https://github.com/MustardSeedNetworks/niac-go/commit/a5234ece90662f4b0f5a3e6e4d6da6bf34807aad)), closes [#2377](https://github.com/MustardSeedNetworks/niac-go/issues/2377)


### Miscellaneous

* **release:** bump minor for feat: while below 1.0 ([#2382](https://github.com/MustardSeedNetworks/niac-go/issues/2382)) ([f168da8](https://github.com/MustardSeedNetworks/niac-go/commit/f168da8cb988236ff4304e6516dc9abfa952f511)), closes [#2381](https://github.com/MustardSeedNetworks/niac-go/issues/2381)

## [0.95.98](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.97...v0.95.98) (2026-09-26)


### Features

* **ui:** list attached clients and the port each landed on (AP-4 slice 1) ([#2373](https://github.com/MustardSeedNetworks/niac-go/issues/2373)) ([2d7c584](https://github.com/MustardSeedNetworks/niac-go/commit/2d7c584b2057f4910a350e2cde43170a3d175ef4))


### Continuous Integration

* **conformance:** pin the policy repo past the OIDC fix ([#2375](https://github.com/MustardSeedNetworks/niac-go/issues/2375)) ([5e30d0f](https://github.com/MustardSeedNetworks/niac-go/commit/5e30d0fc4b6060aeaf746a78dd305edd421aa7d9)), closes [#2374](https://github.com/MustardSeedNetworks/niac-go/issues/2374)

## [0.95.97](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.96...v0.95.97) (2026-09-26)


### Features

* **protocols:** advertise at pool clients from their own switch only ([#2364](https://github.com/MustardSeedNetworks/niac-go/issues/2364)) ([3a02227](https://github.com/MustardSeedNetworks/niac-go/commit/3a02227470e294013703e3e6cb57d8fe99a916e1))
* **protocols:** originate BPDUs from one elected spanning tree per site ([#2369](https://github.com/MustardSeedNetworks/niac-go/issues/2369)) ([3b35104](https://github.com/MustardSeedNetworks/niac-go/commit/3b351044de91d0a2a6f86ac7b0ee33d5ba72ac29))


### Bug Fixes

* **ui:** theme-owned colour values and a quiet idle UI ([#2358](https://github.com/MustardSeedNetworks/niac-go/issues/2358)) ([5d783b4](https://github.com/MustardSeedNetworks/niac-go/commit/5d783b4b35aa7a8d06957c94616090645306edf0))


### Miscellaneous

* **deps:** bump toolchain to Go 1.27.1, Node 26.10.0, golangci-lint 2.14.0 ([#2367](https://github.com/MustardSeedNetworks/niac-go/issues/2367)) ([65c0599](https://github.com/MustardSeedNetworks/niac-go/commit/65c0599df04010b9b5d7fb6ffaedb445cf9b69b1))

## [0.95.96](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.95...v0.95.96) (2026-09-25)


### Features

* **protocols:** learn each pool client on its own port ([#2362](https://github.com/MustardSeedNetworks/niac-go/issues/2362)) ([cb02cb3](https://github.com/MustardSeedNetworks/niac-go/commit/cb02cb33b1372c444e9d8186adfdde8d7e99891b))
* **scenario:** give each service-provider POP its access tier ([#2359](https://github.com/MustardSeedNetworks/niac-go/issues/2359)) ([47a5a9b](https://github.com/MustardSeedNetworks/niac-go/commit/47a5a9b2e9efcc069e9c64c4cf542509f016ef57))

## [0.95.95](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.94...v0.95.95) (2026-09-25)


### Features

* **scenario:** give each vertical's application slot its workload server ([#2352](https://github.com/MustardSeedNetworks/niac-go/issues/2352)) ([29b6b90](https://github.com/MustardSeedNetworks/niac-go/commit/29b6b90b73113cfcc01260e72d365b697c243069))


### Code Refactoring

* **api:** run foundation's shared route-policy gate ([#2355](https://github.com/MustardSeedNetworks/niac-go/issues/2355)) ([b2824cb](https://github.com/MustardSeedNetworks/niac-go/commit/b2824cb6593b8cd32f67967ebd203bd4b29a7096))

## [0.95.94](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.93...v0.95.94) (2026-09-25)


### Features

* **api:** serve through foundation's httpserver.Listen ([#2351](https://github.com/MustardSeedNetworks/niac-go/issues/2351)) ([7740665](https://github.com/MustardSeedNetworks/niac-go/commit/7740665a8383046bab795a160f84265bebab856d))
* **scenario:** add the closet tier (rack PDU, door controller) to every vertical's mix ([#2348](https://github.com/MustardSeedNetworks/niac-go/issues/2348)) ([f57dc2f](https://github.com/MustardSeedNetworks/niac-go/commit/f57dc2fd63351ded8d0f33264de2841c07b8c607))

## [0.95.93](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.92...v0.95.93) (2026-09-25)


### Features

* **scenario:** weight each vertical's endpoint mix and give every site a UPS ([#2346](https://github.com/MustardSeedNetworks/niac-go/issues/2346)) ([d7b8d96](https://github.com/MustardSeedNetworks/niac-go/commit/d7b8d962e3d5ca9cda08f6b2ad10b72ff5abbd03))


### Continuous Integration

* adopt the fleet phone-width gate against niac's daemon ([#2345](https://github.com/MustardSeedNetworks/niac-go/issues/2345)) ([102a0ff](https://github.com/MustardSeedNetworks/niac-go/commit/102a0ff8d3309c260f22efe8cc866aaaf722d10e)), closes [#2344](https://github.com/MustardSeedNetworks/niac-go/issues/2344)


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.74.1 ([#2339](https://github.com/MustardSeedNetworks/niac-go/issues/2339)) ([6911047](https://github.com/MustardSeedNetworks/niac-go/commit/6911047258c5dccc93c94012af8022ee8cad876d))

## [0.95.92](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.91...v0.95.92) (2026-09-24)


### Features

* **snmp:** an APC Network Management Card answers UPS-MIB ([#2342](https://github.com/MustardSeedNetworks/niac-go/issues/2342)) ([d6123a9](https://github.com/MustardSeedNetworks/niac-go/commit/d6123a97907438151a7f60ca86c9546a0761e77a))


### Bug Fixes

* **ui:** re-copy canonical msn-shared.css with the status pill text tokens ([#2341](https://github.com/MustardSeedNetworks/niac-go/issues/2341)) ([df7e430](https://github.com/MustardSeedNetworks/niac-go/commit/df7e430350e285c7aadfd3a18304a3ebbbf297cc)), closes [#2340](https://github.com/MustardSeedNetworks/niac-go/issues/2340)


### Tests

* **ui:** lock page-first shell acceptance ([#2317](https://github.com/MustardSeedNetworks/niac-go/issues/2317)) ([d8b9171](https://github.com/MustardSeedNetworks/niac-go/commit/d8b917198f16268c1650d14eeaefafd26e028a14))

## [0.95.91](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.90...v0.95.91) (2026-09-24)


### Features

* **snmp:** printers answer Printer-MIB and list themselves as an hrDevice printer ([#2336](https://github.com/MustardSeedNetworks/niac-go/issues/2336)) ([55f1232](https://github.com/MustardSeedNetworks/niac-go/commit/55f1232b93c42a14618c99cd87aea63af33e1071))


### Bug Fixes

* **ui:** give each topology node one named tab stop ([#2320](https://github.com/MustardSeedNetworks/niac-go/issues/2320)) ([8eb8a44](https://github.com/MustardSeedNetworks/niac-go/commit/8eb8a443be677eead4b4ddbc83002e1d5c8cd5dc))
* **wiretest:** follow the pack tester to its spare-port attachment; route through layer-3 gateways ([#2338](https://github.com/MustardSeedNetworks/niac-go/issues/2338)) ([c56928a](https://github.com/MustardSeedNetworks/niac-go/commit/c56928ae236fb2548db90d4551f0e4c5f57dd465))

## [0.95.90](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.89...v0.95.90) (2026-09-24)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.47.0 ([#2332](https://github.com/MustardSeedNetworks/niac-go/issues/2332)) ([7b3a3de](https://github.com/MustardSeedNetworks/niac-go/commit/7b3a3de0292d377746d8ca94b462de92c9e412a1))


### Code Refactoring

* **api:** adopt foundation's route registrar and OpenAPI emitter ([#2331](https://github.com/MustardSeedNetworks/niac-go/issues/2331)) ([686a41b](https://github.com/MustardSeedNetworks/niac-go/commit/686a41b37ade3e34873a5e9b7359050296d49b49)), closes [#2257](https://github.com/MustardSeedNetworks/niac-go/issues/2257)

## [0.95.89](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.88...v0.95.89) (2026-09-24)


### Bug Fixes

* **build:** make verify-binary assert the embedded UI, not a source literal ([#2325](https://github.com/MustardSeedNetworks/niac-go/issues/2325)) ([fa4c0a9](https://github.com/MustardSeedNetworks/niac-go/commit/fa4c0a9955b87c8be21f61a141f1c3bff6c78595)), closes [#2324](https://github.com/MustardSeedNetworks/niac-go/issues/2324)
* **ui:** give pill text a -strong token measured on its own wash ([#2329](https://github.com/MustardSeedNetworks/niac-go/issues/2329)) ([2c871bb](https://github.com/MustardSeedNetworks/niac-go/commit/2c871bb88aca9c87bdc72d7f5e2acc53d69df703))


### Tests

* **api:** ratchet internal/api's domain imports per file ([#2326](https://github.com/MustardSeedNetworks/niac-go/issues/2326)) ([f75c332](https://github.com/MustardSeedNetworks/niac-go/commit/f75c33260616a7af3dd27fa9c2a6a13f7b74fbe0)), closes [#2256](https://github.com/MustardSeedNetworks/niac-go/issues/2256)


### Miscellaneous

* **deps:** update dependency jsdom to v30.1.0 ([#2328](https://github.com/MustardSeedNetworks/niac-go/issues/2328)) ([01fc4d7](https://github.com/MustardSeedNetworks/niac-go/commit/01fc4d753a023d719a8e7b2c948bbdaada301aa7))

## [0.95.88](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.87...v0.95.88) (2026-09-23)


### Bug Fixes

* **cli:** bind a simulation start like daemon --once, defaulting from policy ([#2321](https://github.com/MustardSeedNetworks/niac-go/issues/2321)) ([1679067](https://github.com/MustardSeedNetworks/niac-go/commit/167906731656b3021acdba4c4a3edcabdb3768e0))
* **e2e:** navigate once per language-switch test so WebKit cannot abort it ([#2323](https://github.com/MustardSeedNetworks/niac-go/issues/2323)) ([afc5825](https://github.com/MustardSeedNetworks/niac-go/commit/afc5825633cc086821341da15c68bdcad11a2d78)), closes [#2225](https://github.com/MustardSeedNetworks/niac-go/issues/2225)

## [0.95.87](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.86...v0.95.87) (2026-09-23)


### Bug Fixes

* **deps:** update dependency @tanstack/react-query to v5.103.0 ([#2314](https://github.com/MustardSeedNetworks/niac-go/issues/2314)) ([06862fe](https://github.com/MustardSeedNetworks/niac-go/commit/06862fe65252724573d560ae84b7f97d320ef1fe))
* **deps:** update dependency @tanstack/react-query to v5.103.1 ([#2318](https://github.com/MustardSeedNetworks/niac-go/issues/2318)) ([3f9ffed](https://github.com/MustardSeedNetworks/niac-go/commit/3f9ffed27a6fdff4d3e7149f5d800816c0bed86d))
* **deps:** update dependency lucide-react to v1.46.0 ([#2315](https://github.com/MustardSeedNetworks/niac-go/issues/2315)) ([dba6e0f](https://github.com/MustardSeedNetworks/niac-go/commit/dba6e0f64c6ce74ab9eb06b0d4f565851656dff9))
* **library:** refresh starters an earlier schema wrote and list what validate refuses ([#2311](https://github.com/MustardSeedNetworks/niac-go/issues/2311)) ([d6de354](https://github.com/MustardSeedNetworks/niac-go/commit/d6de354f059fb9fb4992b2c4dea7f7d720337b58)), closes [#2202](https://github.com/MustardSeedNetworks/niac-go/issues/2202)
* **ui:** move shell controls into the rail ([#2307](https://github.com/MustardSeedNetworks/niac-go/issues/2307)) ([8335f0a](https://github.com/MustardSeedNetworks/niac-go/commit/8335f0ae7d2e5371b8cfe804b5011c5cc6a2cdfb))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.74.0 ([#2313](https://github.com/MustardSeedNetworks/niac-go/issues/2313)) ([b791c31](https://github.com/MustardSeedNetworks/niac-go/commit/b791c3188866bcf6560dcea1b985e0a287ddc927))

## [0.95.86](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.85...v0.95.86) (2026-09-23)


### Features

* **auth:** add protected state publication ([#2308](https://github.com/MustardSeedNetworks/niac-go/issues/2308)) ([4c9c684](https://github.com/MustardSeedNetworks/niac-go/commit/4c9c684332fa0fc25817bbef2a70a73f1daf21d7))


### Bug Fixes

* **ui:** complete simulation settings tab accessibility ([#2303](https://github.com/MustardSeedNetworks/niac-go/issues/2303)) ([5d1f435](https://github.com/MustardSeedNetworks/niac-go/commit/5d1f435d88be3808e10c4e292d65f2ecd4a71298))
* **ui:** share shell connection and theme state ([#2306](https://github.com/MustardSeedNetworks/niac-go/issues/2306)) ([f0ebec5](https://github.com/MustardSeedNetworks/niac-go/commit/f0ebec59f29c69a06efa5590396402de3bb45b5d))
* **ui:** use shared simulation interface picker ([#2305](https://github.com/MustardSeedNetworks/niac-go/issues/2305)) ([24bba81](https://github.com/MustardSeedNetworks/niac-go/commit/24bba812c855f4c643cd0a8e5d89c7b12f020af3))


### Miscellaneous

* **deps:** update dependency markdownlint-cli2 to v0.23.3 ([#2310](https://github.com/MustardSeedNetworks/niac-go/issues/2310)) ([5f64894](https://github.com/MustardSeedNetworks/niac-go/commit/5f648945d0d7b09b095917d3afd23c60d680b267))

## [0.95.85](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.84...v0.95.85) (2026-09-23)


### Bug Fixes

* confine trust-anchor writes for strict lint ([#2299](https://github.com/MustardSeedNetworks/niac-go/issues/2299)) ([721a18d](https://github.com/MustardSeedNetworks/niac-go/commit/721a18d73318820a3ed5b5b73cb838f0ca74264b))


### Miscellaneous

* **deps:** update node.js to v26.9.0 ([#2296](https://github.com/MustardSeedNetworks/niac-go/issues/2296)) ([7fadac1](https://github.com/MustardSeedNetworks/niac-go/commit/7fadac18a593f7a34e6f955046eb0e43c70a8f63))

## [0.95.84](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.83...v0.95.84) (2026-09-23)


### Bug Fixes

* **ci:** lock dead-code dependencies ([#2289](https://github.com/MustardSeedNetworks/niac-go/issues/2289)) ([25ffeb5](https://github.com/MustardSeedNetworks/niac-go/commit/25ffeb520baa13e52b481d5af5ebe54a171181b8))
* **deps:** update codemirror ([#2291](https://github.com/MustardSeedNetworks/niac-go/issues/2291)) ([81accd5](https://github.com/MustardSeedNetworks/niac-go/commit/81accd517bee79d1711dcf4ccd7e57246862cb06))
* **deps:** update dependency react-router to v8.4.0 ([#2292](https://github.com/MustardSeedNetworks/niac-go/issues/2292)) ([35905e7](https://github.com/MustardSeedNetworks/niac-go/commit/35905e71993d3bebd81144d6679ccd8722c5245f))
* **deps:** update dependency tailwind-merge to v3.7.0 ([#2277](https://github.com/MustardSeedNetworks/niac-go/issues/2277)) ([0036fa6](https://github.com/MustardSeedNetworks/niac-go/commit/0036fa63cf8ef16b0aa5053a7c1d121c0fae82b2))
* **ui:** isolate draft names and blur state ([#2293](https://github.com/MustardSeedNetworks/niac-go/issues/2293)) ([ad76359](https://github.com/MustardSeedNetworks/niac-go/commit/ad76359dd10b817118019edfa8e176c9511d391b))


### Miscellaneous

* **deps:** lock file maintenance ([#2271](https://github.com/MustardSeedNetworks/niac-go/issues/2271)) ([c1b48e9](https://github.com/MustardSeedNetworks/niac-go/commit/c1b48e988c6baa812b42ba53db1464f7f7f5e63f))
* **deps:** lock file maintenance ([#2295](https://github.com/MustardSeedNetworks/niac-go/issues/2295)) ([f6c4af7](https://github.com/MustardSeedNetworks/niac-go/commit/f6c4af7f4ffba83fe8ed3f5339314db946d2a089))
* **deps:** update commitlint monorepo to v21.2.3 ([#2290](https://github.com/MustardSeedNetworks/niac-go/issues/2290)) ([096209b](https://github.com/MustardSeedNetworks/niac-go/commit/096209b914fbf0fb551f62cc446ce82a3fc32e85))
* **deps:** update dependency @biomejs/biome to v2.5.14 ([#2275](https://github.com/MustardSeedNetworks/niac-go/issues/2275)) ([bb46e48](https://github.com/MustardSeedNetworks/niac-go/commit/bb46e4811f7536d5b6acea765cb4626c15d2eb1d))
* **deps:** update dependency @testing-library/dom to v10.4.2 ([#2263](https://github.com/MustardSeedNetworks/niac-go/issues/2263)) ([7dd60e4](https://github.com/MustardSeedNetworks/niac-go/commit/7dd60e49894b2182163a8ae1588337a8f8dada62))

## [0.95.83](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.82...v0.95.83) (2026-09-22)


### Bug Fixes

* **deps:** update module github.com/gopacket/gopacket to v1.7.2 ([#2287](https://github.com/MustardSeedNetworks/niac-go/issues/2287)) ([9880ad9](https://github.com/MustardSeedNetworks/niac-go/commit/9880ad930220a14caaccd5351deca1ae8d57e84a))

## [0.95.82](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.81...v0.95.82) (2026-09-21)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.14 ([#2285](https://github.com/MustardSeedNetworks/niac-go/issues/2285)) ([c2e4b83](https://github.com/MustardSeedNetworks/niac-go/commit/c2e4b8371ab13a246226d1d176e2a1f81e17cbbf))

## [0.95.81](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.80...v0.95.81) (2026-09-20)


### Features

* **ui:** every route names itself the same way in the trail and the tab ([#2282](https://github.com/MustardSeedNetworks/niac-go/issues/2282)) ([c3a8ac4](https://github.com/MustardSeedNetworks/niac-go/commit/c3a8ac48eaaba8a219bc53efc260fb69ee124295)), closes [#2189](https://github.com/MustardSeedNetworks/niac-go/issues/2189)
* **ui:** Fault Injection says why it is idle instead of disabling everything ([#2281](https://github.com/MustardSeedNetworks/niac-go/issues/2281)) ([c85ad72](https://github.com/MustardSeedNetworks/niac-go/commit/c85ad728030e429cfece07d3779fb0ee5e491330)), closes [#2188](https://github.com/MustardSeedNetworks/niac-go/issues/2188)

## [0.95.80](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.79...v0.95.80) (2026-09-20)


### Bug Fixes

* **ui:** localize sidebar and coloring-rule controls, correct the schema FAQ route ([#2276](https://github.com/MustardSeedNetworks/niac-go/issues/2276)) ([1821b07](https://github.com/MustardSeedNetworks/niac-go/commit/1821b07282260d6d588c350e3102726ea2a439c8))
* **ui:** stop painting real copy in the disabled colour, and text on its own fill ([#2280](https://github.com/MustardSeedNetworks/niac-go/issues/2280)) ([1320752](https://github.com/MustardSeedNetworks/niac-go/commit/1320752240873b09de14d369d5edc8cb4861b2d3)), closes [#2187](https://github.com/MustardSeedNetworks/niac-go/issues/2187)


### Miscellaneous

* **ci:** set persist-credentials false on the build-ui checkout ([#2279](https://github.com/MustardSeedNetworks/niac-go/issues/2279)) ([bb6046f](https://github.com/MustardSeedNetworks/niac-go/commit/bb6046f1b3dda13e702f36736f52e85ccb5bf67d)), closes [#2182](https://github.com/MustardSeedNetworks/niac-go/issues/2182)

## [0.95.79](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.78...v0.95.79) (2026-09-19)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.88.0 ([#2273](https://github.com/MustardSeedNetworks/niac-go/issues/2273)) ([b35c999](https://github.com/MustardSeedNetworks/niac-go/commit/b35c99919fadef55c91df61cb0019164c9d82959))
* **deps:** update dependency yaml to v2.9.1 ([#2272](https://github.com/MustardSeedNetworks/niac-go/issues/2272)) ([526ed94](https://github.com/MustardSeedNetworks/niac-go/commit/526ed9417f3ef8807218acca0b5622f4f97d3dc3))

## [0.95.78](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.77...v0.95.78) (2026-09-18)


### Bug Fixes

* **walks:** give every generated walk its own vendor sysObjectID ([#2269](https://github.com/MustardSeedNetworks/niac-go/issues/2269)) ([e7160a1](https://github.com/MustardSeedNetworks/niac-go/commit/e7160a1bd61bb539c500260962442b76cbd20218)), closes [#2154](https://github.com/MustardSeedNetworks/niac-go/issues/2154)


### Continuous Integration

* skip the golangci-lint action cache so lint reflects the tree ([#2267](https://github.com/MustardSeedNetworks/niac-go/issues/2267)) ([aa4dd0f](https://github.com/MustardSeedNetworks/niac-go/commit/aa4dd0f78b00636f3b9970a9d4b86bd3ebf14700)), closes [#1942](https://github.com/MustardSeedNetworks/niac-go/issues/1942)


### Miscellaneous

* **deps:** lock file maintenance ([#2270](https://github.com/MustardSeedNetworks/niac-go/issues/2270)) ([e96e92e](https://github.com/MustardSeedNetworks/niac-go/commit/e96e92e2a94f8d8883eebeec8d6ca46969053e32))

## [0.95.77](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.76...v0.95.77) (2026-09-18)


### Bug Fixes

* **library:** give library content one writer behind the daemon ([#2265](https://github.com/MustardSeedNetworks/niac-go/issues/2265)) ([e7f9134](https://github.com/MustardSeedNetworks/niac-go/commit/e7f9134e23853d9c13f1be2dc31750e96f2923a5)), closes [#2255](https://github.com/MustardSeedNetworks/niac-go/issues/2255)
* **ui:** finish the adopted wizard and help work and bring it up to the gates ([#2245](https://github.com/MustardSeedNetworks/niac-go/issues/2245)) ([9fceb74](https://github.com/MustardSeedNetworks/niac-go/commit/9fceb74d19e03c10e948854a218623812170114e))


### Miscellaneous

* **deps:** lock file maintenance ([#2266](https://github.com/MustardSeedNetworks/niac-go/issues/2266)) ([169ab50](https://github.com/MustardSeedNetworks/niac-go/commit/169ab50f96ea52d1336a53a3e25da23d52e67ffd))

## [0.95.76](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.75...v0.95.76) (2026-09-18)


### Bug Fixes

* **daemon:** guard the data directory with a single-instance lock ([#2260](https://github.com/MustardSeedNetworks/niac-go/issues/2260)) ([e2083d1](https://github.com/MustardSeedNetworks/niac-go/commit/e2083d1b0cbdbe38e9d8891e8109226d45bb3c0b))


### Miscellaneous

* **deps:** lock file maintenance ([#2261](https://github.com/MustardSeedNetworks/niac-go/issues/2261)) ([1275bfd](https://github.com/MustardSeedNetworks/niac-go/commit/1275bfd1011c16a23354704e705c50274439da13))

## [0.95.75](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.74...v0.95.75) (2026-09-17)


### Bug Fixes

* **docs:** make the operator docs describe things that exist, and gate it ([#2253](https://github.com/MustardSeedNetworks/niac-go/issues/2253)) ([bb951bf](https://github.com/MustardSeedNetworks/niac-go/commit/bb951bf81297ae00e0fcbb0f5dc55ddd2d2494ed)), closes [#2180](https://github.com/MustardSeedNetworks/niac-go/issues/2180)


### Miscellaneous

* **deps:** lock file maintenance ([#2240](https://github.com/MustardSeedNetworks/niac-go/issues/2240)) ([fc8f00b](https://github.com/MustardSeedNetworks/niac-go/commit/fc8f00b8806c80a33c7c7ea076ee63001f82c91b))
* **deps:** lock file maintenance ([#2259](https://github.com/MustardSeedNetworks/niac-go/issues/2259)) ([b1ca497](https://github.com/MustardSeedNetworks/niac-go/commit/b1ca497c74009b96ac4a00cce79870314aef1564))

## [0.95.74](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.73...v0.95.74) (2026-09-17)


### Bug Fixes

* **ci:** make the binary verification able to fail (D-NIAC-7) ([#2251](https://github.com/MustardSeedNetworks/niac-go/issues/2251)) ([c65ba83](https://github.com/MustardSeedNetworks/niac-go/commit/c65ba835e0e644d2eca1a5f62e020c607208cfd3)), closes [#2181](https://github.com/MustardSeedNetworks/niac-go/issues/2181)
* **ui:** desktop clarity and density pass ([#2227](https://github.com/MustardSeedNetworks/niac-go/issues/2227)) ([#2250](https://github.com/MustardSeedNetworks/niac-go/issues/2250)) ([02d1bc4](https://github.com/MustardSeedNetworks/niac-go/commit/02d1bc469c3983dd5658eb435747ebac539e63e4))

## [0.95.73](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.72...v0.95.73) (2026-09-17)


### Bug Fixes

* **configs:** ship an example configuration that validates (D-NIAC-6) ([#2243](https://github.com/MustardSeedNetworks/niac-go/issues/2243)) ([e931331](https://github.com/MustardSeedNetworks/niac-go/commit/e9313318dd4f5e170e9b93b2f2bdddd06e103c28))
* **e2e:** bring the Playwright matrix back to the fleet policy (D-NIAC-18) ([#2248](https://github.com/MustardSeedNetworks/niac-go/issues/2248)) ([94278e0](https://github.com/MustardSeedNetworks/niac-go/commit/94278e0d1e1ac7d88e38b8732b60e8b54d314689)), closes [#2247](https://github.com/MustardSeedNetworks/niac-go/issues/2247)
* **ui:** show a load failure in Settings &gt; Simulation instead of the empty state (D-NIAC-5) ([#2241](https://github.com/MustardSeedNetworks/niac-go/issues/2241)) ([c77d273](https://github.com/MustardSeedNetworks/niac-go/commit/c77d273d52ec85f22a7e990bda31ce05696f6596)), closes [#2177](https://github.com/MustardSeedNetworks/niac-go/issues/2177)

## [0.95.72](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.71...v0.95.72) (2026-09-17)


### Bug Fixes

* **deps:** update frontend toolchain ([#2237](https://github.com/MustardSeedNetworks/niac-go/issues/2237)) ([d04f84a](https://github.com/MustardSeedNetworks/niac-go/commit/d04f84a3ce788f98921c75d5dc2e355fb6c955ff))
* **ui:** send client crash reports with auth and CSRF headers (D-NIAC-4) ([#2236](https://github.com/MustardSeedNetworks/niac-go/issues/2236)) ([5d0c2cf](https://github.com/MustardSeedNetworks/niac-go/commit/5d0c2cfb4df1bdaa2eacb4ddf5f6f4068e50e6b3))


### Miscellaneous

* **deps:** lock file maintenance ([#2235](https://github.com/MustardSeedNetworks/niac-go/issues/2235)) ([42e36b0](https://github.com/MustardSeedNetworks/niac-go/commit/42e36b0926b7a2cd3658cf3614a00cb979b18fbb))
* **deps:** lock file maintenance ([#2238](https://github.com/MustardSeedNetworks/niac-go/issues/2238)) ([c3a0575](https://github.com/MustardSeedNetworks/niac-go/commit/c3a0575a89682ef482884e98adf98c69f74954ce))

## [0.95.71](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.70...v0.95.71) (2026-09-17)


### Features

* **protocols:** learn every client on the wire, not only DHCP and discovery emitters ([#2229](https://github.com/MustardSeedNetworks/niac-go/issues/2229)) ([5fb3d6d](https://github.com/MustardSeedNetworks/niac-go/commit/5fb3d6dadfe652d81161154adcf509e7327ba661))
* **scenario:** land the tester on a free access port, not the lab edge transit link ([#2234](https://github.com/MustardSeedNetworks/niac-go/issues/2234)) ([e4a5e75](https://github.com/MustardSeedNetworks/niac-go/commit/e4a5e75c584e958976c6d47cf965367a1f34bbfc))


### Miscellaneous

* **deps:** lock file maintenance ([#2204](https://github.com/MustardSeedNetworks/niac-go/issues/2204)) ([79c236d](https://github.com/MustardSeedNetworks/niac-go/commit/79c236d3f7e3d9aca63fe930caab1a23a1c47c7b))
* **deps:** update dependency i18next-cli to v1.73.2 ([#2230](https://github.com/MustardSeedNetworks/niac-go/issues/2230)) ([eeca532](https://github.com/MustardSeedNetworks/niac-go/commit/eeca5328be6bd56ab8890cb2247b015b18ce0699))

## [0.95.70](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.69...v0.95.70) (2026-09-17)


### Bug Fixes

* **api:** require admin scope to replace the whole config ([#2221](https://github.com/MustardSeedNetworks/niac-go/issues/2221)) ([0cf3f37](https://github.com/MustardSeedNetworks/niac-go/commit/0cf3f37405f8ed2ae35614bcae42be08f688c710))
* **capture:** surface libpcap ring drops so a lossy capture cannot read as complete ([#2226](https://github.com/MustardSeedNetworks/niac-go/issues/2226)) ([123395b](https://github.com/MustardSeedNetworks/niac-go/commit/123395b06bc25e0d21a33a30e1b207639ebdfff6))


### Miscellaneous

* **theme:** re-copy the canonical fleet theme ([#2223](https://github.com/MustardSeedNetworks/niac-go/issues/2223)) ([0d4ed2c](https://github.com/MustardSeedNetworks/niac-go/commit/0d4ed2c2066cbc7e6169b780031b41541fbaa570)), closes [#2222](https://github.com/MustardSeedNetworks/niac-go/issues/2222)

## [0.95.69](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.68...v0.95.69) (2026-09-16)


### Bug Fixes

* **api:** save every shipped scenario pack as a named network ([#2210](https://github.com/MustardSeedNetworks/niac-go/issues/2210)) ([f64ff9f](https://github.com/MustardSeedNetworks/niac-go/commit/f64ff9f671445837c3ac04b8a84b3179eb985b0d))
* **ui:** make tooltip explanations keyboard accessible ([#2206](https://github.com/MustardSeedNetworks/niac-go/issues/2206)) ([4bc9745](https://github.com/MustardSeedNetworks/niac-go/commit/4bc97453d3913fe8b92c2e944ef1a798ab18de30))

## [0.95.68](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.67...v0.95.68) (2026-09-16)


### Bug Fixes

* **deps:** update dependency valibot to v1.5.0 ([#2215](https://github.com/MustardSeedNetworks/niac-go/issues/2215)) ([c941ffd](https://github.com/MustardSeedNetworks/niac-go/commit/c941ffd5258e3486e8a794e1fa2d0b631cf3baf4))
* **theme:** adopt the canonical fleet theme and hue set C ([#2213](https://github.com/MustardSeedNetworks/niac-go/issues/2213)) ([eabc37b](https://github.com/MustardSeedNetworks/niac-go/commit/eabc37b69e5d2cf4e0bc29a77e7f69d0db9c454e))


### Miscellaneous

* **deps:** update github/codeql-action action to v4.38.0 ([#2214](https://github.com/MustardSeedNetworks/niac-go/issues/2214)) ([523f303](https://github.com/MustardSeedNetworks/niac-go/commit/523f303696623261ee0934a01d28c6eb78b3af2a))

## [0.95.67](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.66...v0.95.67) (2026-09-16)


### Bug Fixes

* **ui:** keep one wizard starting point selected ([#2205](https://github.com/MustardSeedNetworks/niac-go/issues/2205)) ([c45af1d](https://github.com/MustardSeedNetworks/niac-go/commit/c45af1dc1c23aabb3939cecd5bf48d8d40fb8c88))


### Miscellaneous

* **deps:** update node.js to v26.8.2 ([#2207](https://github.com/MustardSeedNetworks/niac-go/issues/2207)) ([48e6d0c](https://github.com/MustardSeedNetworks/niac-go/commit/48e6d0c1c956b5ff959e196551a4df3dfd36551d))

## [0.95.66](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.65...v0.95.66) (2026-09-15)


### Bug Fixes

* **api:** trust forwarding headers only from operator-named proxies ([#2196](https://github.com/MustardSeedNetworks/niac-go/issues/2196)) ([04dc76b](https://github.com/MustardSeedNetworks/niac-go/commit/04dc76bc0c11c654e2fdc7c41aa1133279c50092)), closes [#2174](https://github.com/MustardSeedNetworks/niac-go/issues/2174)
* **scenario:** carry the config Generate already built instead of decoding it twice ([#2183](https://github.com/MustardSeedNetworks/niac-go/issues/2183)) ([c4c205e](https://github.com/MustardSeedNetworks/niac-go/commit/c4c205ef64dc6b881fcb2c51d4876481c9c12d39))
* **ui:** name the Fault Injection page once, everywhere it is linked ([#2201](https://github.com/MustardSeedNetworks/niac-go/issues/2201)) ([620793d](https://github.com/MustardSeedNetworks/niac-go/commit/620793d8ff359a02881813217e25974836690e71))

## [0.95.65](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.64...v0.95.65) (2026-09-15)


### Features

* **scenario:** author every pack access point's radios and key its dot11 rows by ifIndex ([#2168](https://github.com/MustardSeedNetworks/niac-go/issues/2168)) ([9721a89](https://github.com/MustardSeedNetworks/niac-go/commit/9721a89c4df96b4b5e95810d6e5d0037ab8db992))
* **wifi:** author the stations associated to a radio and serve them as CISCO-DOT11-ASSOCIATION-MIB ([#2171](https://github.com/MustardSeedNetworks/niac-go/issues/2171)) ([06605a2](https://github.com/MustardSeedNetworks/niac-go/commit/06605a243627584f2aeaa160caf6e1d47481b60e))


### Miscellaneous

* **deps:** lock file maintenance ([#2172](https://github.com/MustardSeedNetworks/niac-go/issues/2172)) ([f5f3f5c](https://github.com/MustardSeedNetworks/niac-go/commit/f5f3f5c4fe9bf5623a890fc787b29822ce966b50))

## [0.95.64](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.63...v0.95.64) (2026-09-15)


### Features

* **wifi:** author an access point's radios and serve them as IEEE802dot11-MIB ([#2166](https://github.com/MustardSeedNetworks/niac-go/issues/2166)) ([fe465d3](https://github.com/MustardSeedNetworks/niac-go/commit/fe465d3d8263ca88ce4f33ef0bc84763a3a359ba))


### Bug Fixes

* **ui:** keep the shell on the page the URL names during a lazy navigation ([#2155](https://github.com/MustardSeedNetworks/niac-go/issues/2155)) ([639da77](https://github.com/MustardSeedNetworks/niac-go/commit/639da7747a4d492834ab0e5b6958f51e1b15456d))


### Documentation

* **adr:** record what shipped on 0001-0004, 0006, 0008, 0009 ([#2160](https://github.com/MustardSeedNetworks/niac-go/issues/2160)) ([667407f](https://github.com/MustardSeedNetworks/niac-go/commit/667407fb5e3b0322ffec397ba02f519bd22df778)), closes [#2159](https://github.com/MustardSeedNetworks/niac-go/issues/2159)


### Miscellaneous

* **deps:** lock file maintenance ([#2122](https://github.com/MustardSeedNetworks/niac-go/issues/2122)) ([ed10e26](https://github.com/MustardSeedNetworks/niac-go/commit/ed10e260da8ce282072b0600573a5d7179596347))
* **deps:** lock file maintenance ([#2157](https://github.com/MustardSeedNetworks/niac-go/issues/2157)) ([35b7108](https://github.com/MustardSeedNetworks/niac-go/commit/35b710890e204c4af0fd6ef36d2ac5c2ef3ccfc3))
* **deps:** lock file maintenance ([#2164](https://github.com/MustardSeedNetworks/niac-go/issues/2164)) ([29886ff](https://github.com/MustardSeedNetworks/niac-go/commit/29886ff247a1bbf21f0d6b11f66887025d36d11f))
* **deps:** update module mvdan.cc/gofumpt to v0.12.0 ([#2152](https://github.com/MustardSeedNetworks/niac-go/issues/2152)) ([625df50](https://github.com/MustardSeedNetworks/niac-go/commit/625df5072d3f504e80936510bc64d888108de615))
* **lint:** drop the depguard rule for internal/api/csrf, a directory that no longer exists ([#2161](https://github.com/MustardSeedNetworks/niac-go/issues/2161)) ([dd4e066](https://github.com/MustardSeedNetworks/niac-go/commit/dd4e0667b1e68efbe1ea7d95d0cba90d2f371944))

## [0.95.63](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.62...v0.95.63) (2026-09-14)


### Tests

* **ui:** prove the modal focus trap where a browser can see it ([#2150](https://github.com/MustardSeedNetworks/niac-go/issues/2150)) ([2c70556](https://github.com/MustardSeedNetworks/niac-go/commit/2c70556f56467edfd3e677ec52c9ccca04a77853))


### Continuous Integration

* **release:** arm the release PR only after two merged PRs ([#2147](https://github.com/MustardSeedNetworks/niac-go/issues/2147)) ([63f44d8](https://github.com/MustardSeedNetworks/niac-go/commit/63f44d85d588c3a6599591d8534ca40d53ea6747)), closes [#2145](https://github.com/MustardSeedNetworks/niac-go/issues/2145)

## [0.95.62](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.61...v0.95.62) (2026-09-14)


### Documentation

* tick the syslog and flake-budget exit criteria ([#2146](https://github.com/MustardSeedNetworks/niac-go/issues/2146)) ([a935313](https://github.com/MustardSeedNetworks/niac-go/commit/a9353133675622dc2ee4c5e7c2470e7a7cc647ca))

## [0.95.61](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.60...v0.95.61) (2026-09-14)


### Features

* **config:** place an attachment on spare ports instead of a whole network ([#2143](https://github.com/MustardSeedNetworks/niac-go/issues/2143)) ([d5bfa10](https://github.com/MustardSeedNetworks/niac-go/commit/d5bfa10b013bf48b044c3278ff148610f2cb51d4)), closes [#2142](https://github.com/MustardSeedNetworks/niac-go/issues/2142)

## [0.95.60](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.59...v0.95.60) (2026-09-13)


### Bug Fixes

* **scenario:** an access point's radios report what they actually are ([#2137](https://github.com/MustardSeedNetworks/niac-go/issues/2137)) ([dfc9550](https://github.com/MustardSeedNetworks/niac-go/commit/dfc95507cafc7da5423bf175e798366879902fd5)), closes [#2106](https://github.com/MustardSeedNetworks/niac-go/issues/2106)


### Tests

* **scenario:** gate every device protocol and fault type against the packs ([#2140](https://github.com/MustardSeedNetworks/niac-go/issues/2140)) ([5fcbfb6](https://github.com/MustardSeedNetworks/niac-go/commit/5fcbfb609d2f91976d8826ec49101e5e076beab5)), closes [#2139](https://github.com/MustardSeedNetworks/niac-go/issues/2139)


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.13 ([#2134](https://github.com/MustardSeedNetworks/niac-go/issues/2134)) ([9ccc42b](https://github.com/MustardSeedNetworks/niac-go/commit/9ccc42bdd00e83fd9470858b04a9a63812ad001c))
* **deps:** update dependency lint-staged to v17.5.1 ([#2135](https://github.com/MustardSeedNetworks/niac-go/issues/2135)) ([a93c0ed](https://github.com/MustardSeedNetworks/niac-go/commit/a93c0ed59acd13c0a0a478e4434cf91fe0255908))

## [0.95.59](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.58...v0.95.59) (2026-09-13)


### Tests

* **lab:** make deploy-validate prove a simulation survives and starts after an upgrade ([#2132](https://github.com/MustardSeedNetworks/niac-go/issues/2132)) ([68686ab](https://github.com/MustardSeedNetworks/niac-go/commit/68686ab028715478c57d07a5b7f54924be18dd91))

## [0.95.58](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.57...v0.95.58) (2026-09-13)


### Features

* **scenario:** every vertical prints ([#2123](https://github.com/MustardSeedNetworks/niac-go/issues/2123)) ([c6b0863](https://github.com/MustardSeedNetworks/niac-go/commit/c6b0863595b2de902df1b655f4d2d8cf62fcb8c4)), closes [#2106](https://github.com/MustardSeedNetworks/niac-go/issues/2106)


### Bug Fixes

* **config:** resolve a bare scenario name out of the managed roots ([#2126](https://github.com/MustardSeedNetworks/niac-go/issues/2126)) ([6abc5bf](https://github.com/MustardSeedNetworks/niac-go/commit/6abc5bfcddc307fa8a02faf4c539bf31a8b24471))
* **daemon:** resolve a template name out of the library when no template dir has it ([#2128](https://github.com/MustardSeedNetworks/niac-go/issues/2128)) ([cb7d1d5](https://github.com/MustardSeedNetworks/niac-go/commit/cb7d1d5231de131ef14c6f353d86629e88257ae6)), closes [#2125](https://github.com/MustardSeedNetworks/niac-go/issues/2125)


### Tests

* **daemon:** read the capture status before consulting the deadline ([#2130](https://github.com/MustardSeedNetworks/niac-go/issues/2130)) ([5f8f90c](https://github.com/MustardSeedNetworks/niac-go/commit/5f8f90cffb00cf664273aa18608063b6be4e5268)), closes [#2129](https://github.com/MustardSeedNetworks/niac-go/issues/2129)
* **scenario:** gate that every declared link can actually be discovered ([#2119](https://github.com/MustardSeedNetworks/niac-go/issues/2119)) ([e81fb8f](https://github.com/MustardSeedNetworks/niac-go/commit/e81fb8fdbef752e389e98a557241003b2e535315)), closes [#2106](https://github.com/MustardSeedNetworks/niac-go/issues/2106)


### Miscellaneous

* **deps:** regenerate ui lock file with platform binaries intact ([#2121](https://github.com/MustardSeedNetworks/niac-go/issues/2121)) ([87f0ed0](https://github.com/MustardSeedNetworks/niac-go/commit/87f0ed0176332e6b978856a7969f6aff27f1c009)), closes [#2120](https://github.com/MustardSeedNetworks/niac-go/issues/2120)

## [0.95.57](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.56...v0.95.57) (2026-09-12)


### Features

* **api:** inject a device action from the problems screen ([#2093](https://github.com/MustardSeedNetworks/niac-go/issues/2093)) ([cc37063](https://github.com/MustardSeedNetworks/niac-go/commit/cc370635110ebc89aaa522d776f4c6e7e27edd3d))
* **scenario:** author faults the scenario starts in ([#2090](https://github.com/MustardSeedNetworks/niac-go/issues/2090)) ([e499a45](https://github.com/MustardSeedNetworks/niac-go/commit/e499a45c5a1b7d3f21debb0e45cc65883911ed48))
* **scenario:** give every pack one finding, and assert each on the wire ([#2108](https://github.com/MustardSeedNetworks/niac-go/issues/2108)) ([40a8432](https://github.com/MustardSeedNetworks/niac-go/commit/40a8432f9569a5c908441c64378b09da167e9b95))
* **scenario:** point every pack's devices at a collector ([#2109](https://github.com/MustardSeedNetworks/niac-go/issues/2109)) ([5708d54](https://github.com/MustardSeedNetworks/niac-go/commit/5708d54c8819ec596db228b3cb28849579143141)), closes [#2105](https://github.com/MustardSeedNetworks/niac-go/issues/2105)
* **snmp:** read snmpsim recordings alongside net-snmp walks ([#2099](https://github.com/MustardSeedNetworks/niac-go/issues/2099)) ([5e28b67](https://github.com/MustardSeedNetworks/niac-go/commit/5e28b67dca35ed6f208dd711d7a9c3ee6f2d1e38))


### Bug Fixes

* **capture:** recognise Windows adapter names ([#2118](https://github.com/MustardSeedNetworks/niac-go/issues/2118)) ([ad2db16](https://github.com/MustardSeedNetworks/niac-go/commit/ad2db16da7078cd23986ed95b07e2472b9be5924)), closes [#2117](https://github.com/MustardSeedNetworks/niac-go/issues/2117)
* **daemon:** migrate recovery state forward instead of stranding a start ([#2102](https://github.com/MustardSeedNetworks/niac-go/issues/2102)) ([95bfbd4](https://github.com/MustardSeedNetworks/niac-go/commit/95bfbd48fdc5e6810c7ccc427f05116552b9b918)), closes [#2092](https://github.com/MustardSeedNetworks/niac-go/issues/2092)
* stop a silent device owning a neighbour it never discovered ([#2116](https://github.com/MustardSeedNetworks/niac-go/issues/2116)) ([6037ac9](https://github.com/MustardSeedNetworks/niac-go/commit/6037ac9e70fcb2e1cfed9caa8f954de53f7a12c0)), closes [#2106](https://github.com/MustardSeedNetworks/niac-go/issues/2106)
* stop simulated infrastructure announcing itself as end stations ([#2101](https://github.com/MustardSeedNetworks/niac-go/issues/2101)) ([ce0c1ce](https://github.com/MustardSeedNetworks/niac-go/commit/ce0c1ce1e1fbded373b48c4746109ac0fbfe0972)), closes [#2096](https://github.com/MustardSeedNetworks/niac-go/issues/2096)
* **ui:** draw every device type the daemon accepts ([#2100](https://github.com/MustardSeedNetworks/niac-go/issues/2100)) ([18e8eda](https://github.com/MustardSeedNetworks/niac-go/commit/18e8edafa9f340ca78569a228c04ed5af76f76d4)), closes [#2095](https://github.com/MustardSeedNetworks/niac-go/issues/2095)
* **ui:** pack a device's leaves beneath it so the graph fits a screen ([#2110](https://github.com/MustardSeedNetworks/niac-go/issues/2110)) ([7e7c133](https://github.com/MustardSeedNetworks/niac-go/commit/7e7c133e91a9dbd2ff51b29832f3e84831f95e40))
* **ui:** place every edge label with the whole graph in view ([#2112](https://github.com/MustardSeedNetworks/niac-go/issues/2112)) ([5c55164](https://github.com/MustardSeedNetworks/niac-go/commit/5c551644763b7e196d525f91a85450ba491ec656))
* **ui:** stop topology edge labels landing on each other and on devices ([#2103](https://github.com/MustardSeedNetworks/niac-go/issues/2103)) ([1b1a158](https://github.com/MustardSeedNetworks/niac-go/commit/1b1a1583523472f1c2ee1c0031e669b4669b8da7)), closes [#2097](https://github.com/MustardSeedNetworks/niac-go/issues/2097)
* **ui:** wrap a rank too wide for a screen ([#2111](https://github.com/MustardSeedNetworks/niac-go/issues/2111)) ([ebdef55](https://github.com/MustardSeedNetworks/niac-go/commit/ebdef55910eb449377c130afe701994f91bd274b)), closes [#2106](https://github.com/MustardSeedNetworks/niac-go/issues/2106)


### Code Refactoring

* give device types one vocabulary instead of twelve ([#2115](https://github.com/MustardSeedNetworks/niac-go/issues/2115)) ([a1262a0](https://github.com/MustardSeedNetworks/niac-go/commit/a1262a05bc3d0d24da7012f616e83d18ab132b6c)), closes [#2106](https://github.com/MustardSeedNetworks/niac-go/issues/2106)

## [0.95.56](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.55...v0.95.56) (2026-09-12)


### Features

* **scenario:** generate the pack parity table and stop descriptions restating counts ([#2087](https://github.com/MustardSeedNetworks/niac-go/issues/2087)) ([efe6d2e](https://github.com/MustardSeedNetworks/niac-go/commit/efe6d2e2ce23b047c61f64dc0cf273fcda33b482)), closes [#2086](https://github.com/MustardSeedNetworks/niac-go/issues/2086)
* serve the routing table the consumer actually reads ([#2081](https://github.com/MustardSeedNetworks/niac-go/issues/2081)) ([1a6cad9](https://github.com/MustardSeedNetworks/niac-go/commit/1a6cad93f62b796ced5e225e47c987ade2848d77))


### Bug Fixes

* keep niac running across an RPM upgrade ([#2085](https://github.com/MustardSeedNetworks/niac-go/issues/2085)) ([a63a3fe](https://github.com/MustardSeedNetworks/niac-go/commit/a63a3fe43379002ec263947ba752e7b0b10f2f7d))

## [0.95.55](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.54...v0.95.55) (2026-09-12)


### Bug Fixes

* run the static libpcap step under bash ([#2079](https://github.com/MustardSeedNetworks/niac-go/issues/2079)) ([ea19076](https://github.com/MustardSeedNetworks/niac-go/commit/ea1907601d97210e1b007519d8b7eb7a3f56a6f6))


### Tests

* verify recovery against the release binary ([#2075](https://github.com/MustardSeedNetworks/niac-go/issues/2075)) ([55154f6](https://github.com/MustardSeedNetworks/niac-go/commit/55154f6ea5dea89aa78abb841a8289588ad3ab10))

## [0.95.54](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.53...v0.95.54) (2026-09-11)


### Features

* publish the RFC 4292 routing table ([#2069](https://github.com/MustardSeedNetworks/niac-go/issues/2069)) ([e8d125a](https://github.com/MustardSeedNetworks/niac-go/commit/e8d125a6633bc52b1470163246b852f1b03c3f34))
* **ui:** offer the approved attachment binding instead of guessing it ([#2073](https://github.com/MustardSeedNetworks/niac-go/issues/2073)) ([45a6b2d](https://github.com/MustardSeedNetworks/niac-go/commit/45a6b2d40b82e266089a0878cfd1b38df8af8410)), closes [#2071](https://github.com/MustardSeedNetworks/niac-go/issues/2071)


### Bug Fixes

* link libpcap statically so the rpm runs on Fedora ([#2057](https://github.com/MustardSeedNetworks/niac-go/issues/2057)) ([cbaad8d](https://github.com/MustardSeedNetworks/niac-go/commit/cbaad8d3b0c8f4163ab564afd7b1dc1e5d086a35))


### Documentation

* record the harness criterion as met against a real release ([#2072](https://github.com/MustardSeedNetworks/niac-go/issues/2072)) ([a48f994](https://github.com/MustardSeedNetworks/niac-go/commit/a48f99449a336b2bee4888e3405364ecdc01bef7))
* record the platform matrix with per-cell output ([#2074](https://github.com/MustardSeedNetworks/niac-go/issues/2074)) ([55a94b7](https://github.com/MustardSeedNetworks/niac-go/commit/55a94b7e3fc6b20000757db9648a5af631655751))


### Tests

* **e2e:** give every wizard draft its own name ([#2064](https://github.com/MustardSeedNetworks/niac-go/issues/2064)) ([986bd1c](https://github.com/MustardSeedNetworks/niac-go/commit/986bd1ce0e5a177468acae777fee3cec6983c626))
* **e2e:** let the mobile drawer helper accept an already-open drawer ([#2078](https://github.com/MustardSeedNetworks/niac-go/issues/2078)) ([ed8fb87](https://github.com/MustardSeedNetworks/niac-go/commit/ed8fb879813ca76eb7c7d3eaaa411d49ffcebe20))


### Miscellaneous

* **deps:** update dependency i18next-cli to v1.73.1 ([#2076](https://github.com/MustardSeedNetworks/niac-go/issues/2076)) ([7603bdf](https://github.com/MustardSeedNetworks/niac-go/commit/7603bdf5cfa14ff3ba7be6b0cd314be750cf656e))

## [0.95.53](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.52...v0.95.53) (2026-09-11)


### Features

* drive the shipped binary through an acceptance harness ([#2051](https://github.com/MustardSeedNetworks/niac-go/issues/2051)) ([ce9b13e](https://github.com/MustardSeedNetworks/niac-go/commit/ce9b13e42fd912c86c61f7607b05d38558d2e08e))
* ship router walks carrying BGP4-MIB and OSPF-MIB ([#2055](https://github.com/MustardSeedNetworks/niac-go/issues/2055)) ([6888ec8](https://github.com/MustardSeedNetworks/niac-go/commit/6888ec898c7e8196e4b7aaf507918ef0458291c4))
* **ui:** draw topology nodes as device symbols instead of cards ([#2059](https://github.com/MustardSeedNetworks/niac-go/issues/2059)) ([13ca480](https://github.com/MustardSeedNetworks/niac-go/commit/13ca4802b7ed58d5f99a5646e2faf52bd0df3eed))


### Bug Fixes

* **deps:** update codemirror ([#2060](https://github.com/MustardSeedNetworks/niac-go/issues/2060)) ([c264337](https://github.com/MustardSeedNetworks/niac-go/commit/c2643376d520f2d889f0e321ce01cf2bdcc1a850))
* **ui:** key device icons on the canonical type, not on aliases ([#2053](https://github.com/MustardSeedNetworks/niac-go/issues/2053)) ([7919e57](https://github.com/MustardSeedNetworks/niac-go/commit/7919e5735369d5dcb3d120fb47851b8e537dde3a)), closes [#2052](https://github.com/MustardSeedNetworks/niac-go/issues/2052)
* **ui:** number the topology distribution bands so each is identifiable ([#2062](https://github.com/MustardSeedNetworks/niac-go/issues/2062)) ([29cef71](https://github.com/MustardSeedNetworks/niac-go/commit/29cef71a0d29863c8bf49b3efaf12f2872761a6f)), closes [#2061](https://github.com/MustardSeedNetworks/niac-go/issues/2061)


### Miscellaneous

* **deps:** lock file maintenance ([#2058](https://github.com/MustardSeedNetworks/niac-go/issues/2058)) ([008e668](https://github.com/MustardSeedNetworks/niac-go/commit/008e6682feaf907e99755d8030a846a04b807d6e))
* **deps:** lock file maintenance ([#2066](https://github.com/MustardSeedNetworks/niac-go/issues/2066)) ([218d994](https://github.com/MustardSeedNetworks/niac-go/commit/218d994f064f4278aad58a451a9714067993f63b))

## [0.95.52](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.51...v0.95.52) (2026-09-11)


### Features

* author and control host subnet mask faults ([#2041](https://github.com/MustardSeedNetworks/niac-go/issues/2041)) ([7f2271d](https://github.com/MustardSeedNetworks/niac-go/commit/7f2271df29e30382be3e1c46dd4a65eeaf5555bd))
* control simulations through the daemon from the CLI ([#2047](https://github.com/MustardSeedNetworks/niac-go/issues/2047)) ([8543765](https://github.com/MustardSeedNetworks/niac-go/commit/8543765d0271f1c82e33599324df2a042009a3ce))


### Bug Fixes

* stop release PRs from tagging commits their changelog omits ([#2046](https://github.com/MustardSeedNetworks/niac-go/issues/2046)) ([d718443](https://github.com/MustardSeedNetworks/niac-go/commit/d71844345103e34ff5b84eb3aa7ffd1d9587f98b))


### Miscellaneous

* **deps:** lock file maintenance ([#2049](https://github.com/MustardSeedNetworks/niac-go/issues/2049)) ([d1e4b79](https://github.com/MustardSeedNetworks/niac-go/commit/d1e4b79dfc860dbc521cd1f669a44ee5eba2de1b))

## [0.95.51](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.50...v0.95.51) (2026-09-10)


### Features

* implement host mask fault runtime ([#2040](https://github.com/MustardSeedNetworks/niac-go/issues/2040)) ([b965deb](https://github.com/MustardSeedNetworks/niac-go/commit/b965deb6bb03104e91c8d5840c152e1a65c0c83d))

## [0.95.50](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.49...v0.95.50) (2026-09-10)


### Features

* simulate conflicting DHCP offers end to end ([#2034](https://github.com/MustardSeedNetworks/niac-go/issues/2034)) ([51b2940](https://github.com/MustardSeedNetworks/niac-go/commit/51b294033d943127b2e7e8b6166d24330303ef9a))
* simulate duplicate IP faults end to end ([#2037](https://github.com/MustardSeedNetworks/niac-go/issues/2037)) ([c4584d3](https://github.com/MustardSeedNetworks/niac-go/commit/c4584d399093f30f475b3e70cb8cfc9f86f1a957))


### Bug Fixes

* **deps:** update dependency i18next to v26.4.2 ([#2039](https://github.com/MustardSeedNetworks/niac-go/issues/2039)) ([a3ab761](https://github.com/MustardSeedNetworks/niac-go/commit/a3ab761882f973619a4677a8dd41bee7414954ca))

## [0.95.49](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.48...v0.95.49) (2026-09-10)


### Features

* model typed address fault state ([#2033](https://github.com/MustardSeedNetworks/niac-go/issues/2033)) ([70c8c1e](https://github.com/MustardSeedNetworks/niac-go/commit/70c8c1ed73596c6eb6454fb7c38ab4962eccdbe2))


### Miscellaneous

* **deps:** lock file maintenance ([#2035](https://github.com/MustardSeedNetworks/niac-go/issues/2035)) ([5d03239](https://github.com/MustardSeedNetworks/niac-go/commit/5d03239dd253c6442895c6b596e3c70f008aa54a))

## [0.95.48](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.47...v0.95.48) (2026-09-10)


### Tests

* isolate direct device form navigation ([#2031](https://github.com/MustardSeedNetworks/niac-go/issues/2031)) ([eedd6ab](https://github.com/MustardSeedNetworks/niac-go/commit/eedd6abb6d5d21a707c10fb4a0e816d9b50b75a9))

## [0.95.47](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.46...v0.95.47) (2026-09-10)


### Features

* add observable one-shot device operations ([#2025](https://github.com/MustardSeedNetworks/niac-go/issues/2025)) ([d94569c](https://github.com/MustardSeedNetworks/niac-go/commit/d94569cbab8c506ce549366e2e45111a7261cefb))


### Bug Fixes

* isolate DHCP state across simulated servers ([#2027](https://github.com/MustardSeedNetworks/niac-go/issues/2027)) ([5641aba](https://github.com/MustardSeedNetworks/niac-go/commit/5641aba990ab3d3a4d3441cdc669f7acacb75b8b))
* reject invalid DHCPv4 configuration before startup ([#2028](https://github.com/MustardSeedNetworks/niac-go/issues/2028)) ([0d14cb4](https://github.com/MustardSeedNetworks/niac-go/commit/0d14cb4debc5d5ed9b62d49acba220818d46986a))


### Miscellaneous

* **deps:** update dependency postcss to v8.5.28 ([#1876](https://github.com/MustardSeedNetworks/niac-go/issues/1876)) ([ac9604f](https://github.com/MustardSeedNetworks/niac-go/commit/ac9604feedf839d89654bf9a4b97d3889005c75a))

## [0.95.46](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.45...v0.95.46) (2026-09-10)


### Features

* add captive portal and live device fault controls ([#2021](https://github.com/MustardSeedNetworks/niac-go/issues/2021)) ([c8f5508](https://github.com/MustardSeedNetworks/niac-go/commit/c8f55089fa1a97c9e7fc17fb86e8aca0cfb9570b))

## [0.95.45](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.44...v0.95.45) (2026-09-10)


### Features

* model observable resource pressure faults ([#2018](https://github.com/MustardSeedNetworks/niac-go/issues/2018)) ([2c4ac42](https://github.com/MustardSeedNetworks/niac-go/commit/2c4ac42bb1ba598a6cb4ca59ea28b639ef79ca6f))

## [0.95.44](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.43...v0.95.44) (2026-09-10)


### Bug Fixes

* preserve interface transition timestamps ([#2015](https://github.com/MustardSeedNetworks/niac-go/issues/2015)) ([0bd107e](https://github.com/MustardSeedNetworks/niac-go/commit/0bd107e9cfb60359ec1cbed08bcaf2e59ee65979))

## [0.95.43](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.42...v0.95.43) (2026-09-10)


### Features

* verify link and fault syslog end to end ([#2009](https://github.com/MustardSeedNetworks/niac-go/issues/2009)) ([c8be368](https://github.com/MustardSeedNetworks/niac-go/commit/c8be3682fe7570a269256afe2b3a3f4f419fe27c))


### Miscellaneous

* **deps:** lock file maintenance ([#2012](https://github.com/MustardSeedNetworks/niac-go/issues/2012)) ([00d35be](https://github.com/MustardSeedNetworks/niac-go/commit/00d35beb1fa8859b705880dc4f081774f06fc54a))

## [0.95.42](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.41...v0.95.42) (2026-09-10)


### Features

* recover committed simulation runtime state ([#2008](https://github.com/MustardSeedNetworks/niac-go/issues/2008)) ([28af0c5](https://github.com/MustardSeedNetworks/niac-go/commit/28af0c5f6965701a2c5523aa4b68a66408b44ad2))

## [0.95.41](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.40...v0.95.41) (2026-09-10)


### Features

* **ui:** author device-scoped behavior faults ([#2004](https://github.com/MustardSeedNetworks/niac-go/issues/2004)) ([aadc1d9](https://github.com/MustardSeedNetworks/niac-go/commit/aadc1d99791a3e7489d762bd56a042ac68c168b2))


### Tests

* **wiretest:** assert dns_timeout and latency on the real wire ([#2002](https://github.com/MustardSeedNetworks/niac-go/issues/2002)) ([0bc1db7](https://github.com/MustardSeedNetworks/niac-go/commit/0bc1db746d1e6f7f09faf5fb258bb36e08b5d7a2))

## [0.95.40](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.39...v0.95.40) (2026-09-09)


### Miscellaneous

* **deps:** lock file maintenance ([#1997](https://github.com/MustardSeedNetworks/niac-go/issues/1997)) ([dd2b9d9](https://github.com/MustardSeedNetworks/niac-go/commit/dd2b9d9212ad311f2435e6791514c11895e36aee))

## [0.95.39](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.38...v0.95.39) (2026-09-09)


### Features

* **behavior:** author device-scoped faults in behavior timelines ([#1993](https://github.com/MustardSeedNetworks/niac-go/issues/1993)) ([4360db0](https://github.com/MustardSeedNetworks/niac-go/commit/4360db081efe4d7d094ead134930639cf3d68d8f))
* **snmp:** serve POWER-ETHERNET-MIB and add the poe_loss fault ([#1973](https://github.com/MustardSeedNetworks/niac-go/issues/1973)) ([c920f16](https://github.com/MustardSeedNetworks/niac-go/commit/c920f16e5f1515704b3d68e57caa81f14cc94fc5))


### Bug Fixes

* expose complete paginated run history ([#1976](https://github.com/MustardSeedNetworks/niac-go/issues/1976)) ([5ce8b57](https://github.com/MustardSeedNetworks/niac-go/commit/5ce8b574905b4cbd48182809888f9884f5ce2d23))
* **ui:** avoid reloading walk library on selection ([#1979](https://github.com/MustardSeedNetworks/niac-go/issues/1979)) ([e564d6d](https://github.com/MustardSeedNetworks/niac-go/commit/e564d6d9b99f5bc971372437799d3bf721b596be))
* **ui:** distinguish wizard availability and failure states ([#1987](https://github.com/MustardSeedNetworks/niac-go/issues/1987)) ([132f0e7](https://github.com/MustardSeedNetworks/niac-go/commit/132f0e7a79a58ce545191bd674f071907782d6db))
* **ui:** enforce action permissions without blocking inspection ([#1983](https://github.com/MustardSeedNetworks/niac-go/issues/1983)) ([655b16d](https://github.com/MustardSeedNetworks/niac-go/commit/655b16dd283673cc0184b653e47996bc9fc64861))
* **ui:** guide first-run device authors into saved drafts ([#1996](https://github.com/MustardSeedNetworks/niac-go/issues/1996)) ([de34cf7](https://github.com/MustardSeedNetworks/niac-go/commit/de34cf77e293d02f836c34e1e16fb26f44f7d7a7))
* **ui:** preserve packet capture and byte-range contracts ([#1981](https://github.com/MustardSeedNetworks/niac-go/issues/1981)) ([8c1b3fa](https://github.com/MustardSeedNetworks/niac-go/commit/8c1b3fa4d19cc9a5e0607621048fc5a342a8668a))
* **ui:** preserve unsaved edits across device and wizard navigation ([#1991](https://github.com/MustardSeedNetworks/niac-go/issues/1991)) ([169cb41](https://github.com/MustardSeedNetworks/niac-go/commit/169cb4114ea730a2d3ab943f8a7c141e4301c817))
* **ui:** show idle runtime as neutral ([#1975](https://github.com/MustardSeedNetworks/niac-go/issues/1975)) ([3b5c843](https://github.com/MustardSeedNetworks/niac-go/commit/3b5c843eea4fa614102c3da9e8c5a84eb2125d0e))


### Code Refactoring

* **ui:** share session-scoped query resources ([#1980](https://github.com/MustardSeedNetworks/niac-go/issues/1980)) ([f55b636](https://github.com/MustardSeedNetworks/niac-go/commit/f55b63660ea04eb7f108b1bcf21448028bbee97f))


### Documentation

* restate the v1.0 exit criteria and the post-v1 boundary ([#1986](https://github.com/MustardSeedNetworks/niac-go/issues/1986)) ([a202b28](https://github.com/MustardSeedNetworks/niac-go/commit/a202b28894e954fcc3a8486c7d19ba7adaa8fad1))


### Tests

* **scenario:** reuse pack fixtures across contract assertions ([#1990](https://github.com/MustardSeedNetworks/niac-go/issues/1990)) ([c573c09](https://github.com/MustardSeedNetworks/niac-go/commit/c573c09e7765d1507472fba3bb3bafc9621a01c2))


### Miscellaneous

* **deps:** lock file maintenance ([#1977](https://github.com/MustardSeedNetworks/niac-go/issues/1977)) ([ace54e5](https://github.com/MustardSeedNetworks/niac-go/commit/ace54e573475ab6e3bbb75a67612b254dd5f9141))
* **deps:** lock file maintenance ([#1982](https://github.com/MustardSeedNetworks/niac-go/issues/1982)) ([8d27719](https://github.com/MustardSeedNetworks/niac-go/commit/8d277194458e3adcaf796488806e046d57cb7f5d))
* **deps:** lock file maintenance ([#1984](https://github.com/MustardSeedNetworks/niac-go/issues/1984)) ([8b0e0c0](https://github.com/MustardSeedNetworks/niac-go/commit/8b0e0c09f713fe51a1262c0eeaaf1eff17dd0204))
* **deps:** refresh policy-eligible release dependencies ([#1994](https://github.com/MustardSeedNetworks/niac-go/issues/1994)) ([208a04d](https://github.com/MustardSeedNetworks/niac-go/commit/208a04d1df5730e347058c6a6cc34680b842ab2c))

## [0.95.38](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.37...v0.95.38) (2026-09-09)


### Bug Fixes

* **ci:** reject stale nightly acceptance results ([#1966](https://github.com/MustardSeedNetworks/niac-go/issues/1966)) ([f4bd54b](https://github.com/MustardSeedNetworks/niac-go/commit/f4bd54bf08a0d68f55bd8eeb3c40c638962ec1c2))
* **e2e:** isolate empty-device state and cover installed browsers ([#1968](https://github.com/MustardSeedNetworks/niac-go/issues/1968)) ([81f82b8](https://github.com/MustardSeedNetworks/niac-go/commit/81f82b8a2db9dd5909cdc070669046d4bdd6303e))
* preserve absent DNS service configuration ([#1967](https://github.com/MustardSeedNetworks/niac-go/issues/1967)) ([9c4987e](https://github.com/MustardSeedNetworks/niac-go/commit/9c4987eef726c51b019070eae89f74881393f785))


### Miscellaneous

* **deps:** lock file maintenance ([#1969](https://github.com/MustardSeedNetworks/niac-go/issues/1969)) ([f96b285](https://github.com/MustardSeedNetworks/niac-go/commit/f96b285b2ecef1f74706212f647ee49082ff340f))
* **deps:** update dependency @chromatic-com/storybook to v5.3.1 ([#1874](https://github.com/MustardSeedNetworks/niac-go/issues/1874)) ([e714a43](https://github.com/MustardSeedNetworks/niac-go/commit/e714a433c4205c32cd746c4150372836415be7e3))
* **deps:** update storybook monorepo to v10.6.0 ([#1970](https://github.com/MustardSeedNetworks/niac-go/issues/1970)) ([612dcd9](https://github.com/MustardSeedNetworks/niac-go/commit/612dcd9bfbff43040eb69c562f9797dad3682c3a))

## [0.95.37](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.36...v0.95.37) (2026-09-09)


### Features

* **faults:** latency device fault delaying ICMP echo replies ([#1963](https://github.com/MustardSeedNetworks/niac-go/issues/1963)) ([37e15b2](https://github.com/MustardSeedNetworks/niac-go/commit/37e15b2c93959f0e2fda82b4d843675467c2f5da)), closes [#1962](https://github.com/MustardSeedNetworks/niac-go/issues/1962)

## [0.95.36](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.35...v0.95.36) (2026-09-09)


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.7 ([#1875](https://github.com/MustardSeedNetworks/niac-go/issues/1875)) ([b1bb104](https://github.com/MustardSeedNetworks/niac-go/commit/b1bb104acba2a8d5501e61f1dc9b3e9087f00caa))

## [0.95.35](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.34...v0.95.35) (2026-09-09)


### Features

* **faults:** device-scoped fault axis with DHCP and DNS service outcomes ([#1959](https://github.com/MustardSeedNetworks/niac-go/issues/1959)) ([fd92698](https://github.com/MustardSeedNetworks/niac-go/commit/fd92698b0408ca4936cddbb25e40e8a8169a9ac4))

## [0.95.34](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.33...v0.95.34) (2026-09-09)


### Features

* **fidelity:** consumer OID demand matrix and coverage report (F3b, F3c) ([#1955](https://github.com/MustardSeedNetworks/niac-go/issues/1955)) ([a883675](https://github.com/MustardSeedNetworks/niac-go/commit/a883675ab722898d14d9886440cbd869ccb94448))

## [0.95.33](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.32...v0.95.33) (2026-09-09)


### Tests

* **wiretest:** compare a replayed capture against its source over UDP (F2) ([#1948](https://github.com/MustardSeedNetworks/niac-go/issues/1948)) ([ed51752](https://github.com/MustardSeedNetworks/niac-go/commit/ed51752dfc6242404f60bf47c029161af3b5d2b1)), closes [#1947](https://github.com/MustardSeedNetworks/niac-go/issues/1947)


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.13.0 ([#1949](https://github.com/MustardSeedNetworks/niac-go/issues/1949)) ([5267d0f](https://github.com/MustardSeedNetworks/niac-go/commit/5267d0f20d2d7d7b848630f700d22afdcb5234ec))

## [0.95.32](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.31...v0.95.32) (2026-09-08)


### Bug Fixes

* **ui:** keep the routed page mounted when the token scope arrives (P5-8) ([#1945](https://github.com/MustardSeedNetworks/niac-go/issues/1945)) ([4fad70b](https://github.com/MustardSeedNetworks/niac-go/commit/4fad70b76c90ae89e9f74176a055a49e03f84b26)), closes [#1944](https://github.com/MustardSeedNetworks/niac-go/issues/1944)

## [0.95.31](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.30...v0.95.31) (2026-09-08)


### Bug Fixes

* **snmp:** narrow the bridge port refresh and sign the identity writers ([#1940](https://github.com/MustardSeedNetworks/niac-go/issues/1940)) ([8cf8597](https://github.com/MustardSeedNetworks/niac-go/commit/8cf859709cffa988d6de1e4946fe22a384210bd6))


### Miscellaneous

* **deps:** lock file maintenance ([#1938](https://github.com/MustardSeedNetworks/niac-go/issues/1938)) ([b77b93b](https://github.com/MustardSeedNetworks/niac-go/commit/b77b93bae11909896871280fbd132b740dae9842))

## [0.95.30](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.29...v0.95.30) (2026-09-08)


### Features

* **cli:** add library backup, restore and a redacted support bundle ([#1927](https://github.com/MustardSeedNetworks/niac-go/issues/1927)) ([4369c4b](https://github.com/MustardSeedNetworks/niac-go/commit/4369c4b27539512fa42bf520ce8744cf778f89d5))

## [0.95.29](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.28...v0.95.29) (2026-09-08)


### Bug Fixes

* **api:** resolve a device's walk file the way its config does ([#1923](https://github.com/MustardSeedNetworks/niac-go/issues/1923)) ([36c3ec7](https://github.com/MustardSeedNetworks/niac-go/commit/36c3ec710d7595f42d60e4bf02ad9261a694adb0)), closes [#1918](https://github.com/MustardSeedNetworks/niac-go/issues/1918)
* **deps:** update dependency @xyflow/react to v12.11.6 ([#1924](https://github.com/MustardSeedNetworks/niac-go/issues/1924)) ([4999070](https://github.com/MustardSeedNetworks/niac-go/commit/4999070111c5f97a94e42db5837ed26e8d3ac5e0))
* **deps:** update go dependencies ([#1925](https://github.com/MustardSeedNetworks/niac-go/issues/1925)) ([2f46ad3](https://github.com/MustardSeedNetworks/niac-go/commit/2f46ad38fa9fc24d9c4762c5961f9ea01df83f0b))
* **snmp:** refuse walk OIDs that cannot reach the wire ([#1919](https://github.com/MustardSeedNetworks/niac-go/issues/1919)) ([9dd6739](https://github.com/MustardSeedNetworks/niac-go/commit/9dd673961ea62eeda673f160edbc0821d96539d1))

## [0.95.28](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.27...v0.95.28) (2026-09-08)


### Tests

* **wiretest:** assert pcap playback fidelity on the wire ([#1917](https://github.com/MustardSeedNetworks/niac-go/issues/1917)) ([05d837c](https://github.com/MustardSeedNetworks/niac-go/commit/05d837c498f5750a3cd6bc424ae3f8e5ddcd5900))

## [0.95.27](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.26...v0.95.27) (2026-09-08)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.13 ([#1907](https://github.com/MustardSeedNetworks/niac-go/issues/1907)) ([5340b7e](https://github.com/MustardSeedNetworks/niac-go/commit/5340b7e020a775df4c374a370b3c02f111772865))


### Tests

* **snmp:** measure whether a walk replays byte-identical ([#1911](https://github.com/MustardSeedNetworks/niac-go/issues/1911)) ([9a13cc7](https://github.com/MustardSeedNetworks/niac-go/commit/9a13cc7e502f77f62075bb0f9e46765ec37bd1ed)), closes [#1910](https://github.com/MustardSeedNetworks/niac-go/issues/1910)


### Miscellaneous

* **deps:** bump foundation to v0.5.5 ([#1913](https://github.com/MustardSeedNetworks/niac-go/issues/1913)) ([d61c642](https://github.com/MustardSeedNetworks/niac-go/commit/d61c64223e27ddaa4e29e9119b70f3948d12c788))
* **deps:** lock file maintenance ([#1914](https://github.com/MustardSeedNetworks/niac-go/issues/1914)) ([f91ebb2](https://github.com/MustardSeedNetworks/niac-go/commit/f91ebb26c476dbfb01566d7ea0b365c4cd03f47b))

## [0.95.26](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.25...v0.95.26) (2026-09-08)


### Features

* **library:** say which walks are captures and which NIAC generated ([#1906](https://github.com/MustardSeedNetworks/niac-go/issues/1906)) ([0222b2a](https://github.com/MustardSeedNetworks/niac-go/commit/0222b2af274fa64f0da08911b5d21c3901d7b934))


### Miscellaneous

* **deps:** update dependency lint-staged to v17.5.0 ([#1909](https://github.com/MustardSeedNetworks/niac-go/issues/1909)) ([ad4a378](https://github.com/MustardSeedNetworks/niac-go/commit/ad4a378607a232e1780953c8f7987b7e9c19f67e))

## [0.95.25](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.24...v0.95.25) (2026-09-08)


### Code Refactoring

* **snmp:** one classifier for the walk substitution contract ([#1902](https://github.com/MustardSeedNetworks/niac-go/issues/1902)) ([a78b082](https://github.com/MustardSeedNetworks/niac-go/commit/a78b082f8c53fc1725ce08b0cf4a6ac08c1d00f5))

### Tests

* **ui:** pick the PCAP through the file chooser, not the hidden input ([#1903](https://github.com/MustardSeedNetworks/niac-go/issues/1903)) ([9a90d38](https://github.com/MustardSeedNetworks/niac-go/commit/9a90d38e69956d191a06e1a766007bf9941b1470)), closes [#1895](https://github.com/MustardSeedNetworks/niac-go/issues/1895)

## [0.95.24](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.23...v0.95.24) (2026-09-08)


### Bug Fixes

* **ui:** confirm before stopping a capture, and make an upload cancellable ([#1896](https://github.com/MustardSeedNetworks/niac-go/issues/1896)) ([f56b808](https://github.com/MustardSeedNetworks/niac-go/commit/f56b808f82283f7e32b289ee9c6aa9c9d27a1a57)), closes [#1895](https://github.com/MustardSeedNetworks/niac-go/issues/1895)


### Miscellaneous

* **deps:** lock file maintenance ([#1898](https://github.com/MustardSeedNetworks/niac-go/issues/1898)) ([81c4546](https://github.com/MustardSeedNetworks/niac-go/commit/81c4546d57284f244dcfee7518a2a6b671d1fea1))
* **deps:** lock file maintenance ([#1899](https://github.com/MustardSeedNetworks/niac-go/issues/1899)) ([b5fcb0f](https://github.com/MustardSeedNetworks/niac-go/commit/b5fcb0fa7e685df3c9c12fc55f4a0cfca4dddcd4))
* **deps:** update mustardseednetworks/.github action to v1.12.0 ([#1897](https://github.com/MustardSeedNetworks/niac-go/issues/1897)) ([6bace01](https://github.com/MustardSeedNetworks/niac-go/commit/6bace01f336bb084d7c519f49ffa9ea887f1936d))

## [0.95.23](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.22...v0.95.23) (2026-09-07)


### Bug Fixes

* **ui:** stop the unbounded fetch loop the page stories exposed ([#1893](https://github.com/MustardSeedNetworks/niac-go/issues/1893)) ([e3cc285](https://github.com/MustardSeedNetworks/niac-go/commit/e3cc2855e3f8d7a10965153d7ffaade4f900ef72))

### Tests

* **ui:** a story per route in three states, and the gate that keeps them ([#1891](https://github.com/MustardSeedNetworks/niac-go/issues/1891)) ([ea17f3a](https://github.com/MustardSeedNetworks/niac-go/commit/ea17f3a98c61b26a299396951a061a5490bea4b5)), closes [#1890](https://github.com/MustardSeedNetworks/niac-go/issues/1890)

## [0.95.22](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.21...v0.95.22) (2026-09-07)


### Bug Fixes

* **ui:** one primary action per page; rename automation to alerts ([#1885](https://github.com/MustardSeedNetworks/niac-go/issues/1885)) ([ebeed12](https://github.com/MustardSeedNetworks/niac-go/commit/ebeed12f1298e5c8df288a90a34f2c0e827c1c92)), closes [#1884](https://github.com/MustardSeedNetworks/niac-go/issues/1884)


### Tests

* **ui:** give the primary-action gate a bound sized for lazy pages ([#1888](https://github.com/MustardSeedNetworks/niac-go/issues/1888)) ([b43dff7](https://github.com/MustardSeedNetworks/niac-go/commit/b43dff77a9a6a7a4c9fd2472215b4205bf1821d5)), closes [#1887](https://github.com/MustardSeedNetworks/niac-go/issues/1887)


### Miscellaneous

* **deps:** lock file maintenance ([#1886](https://github.com/MustardSeedNetworks/niac-go/issues/1886)) ([682642c](https://github.com/MustardSeedNetworks/niac-go/commit/682642c5cbe1de9d81f4e7f8299ce6f8b24286a9))

## [0.95.21](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.20...v0.95.21) (2026-09-07)


### Miscellaneous

* **deps:** lock file maintenance ([#1882](https://github.com/MustardSeedNetworks/niac-go/issues/1882)) ([7998c9c](https://github.com/MustardSeedNetworks/niac-go/commit/7998c9c76ea9f6a254afdb19f56e44df0924f034))

## [0.95.20](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.19...v0.95.20) (2026-09-07)


### Bug Fixes

* **ui:** route-change focus, guaranteed field labels, tokenised YAML editor, translated errors ([#1879](https://github.com/MustardSeedNetworks/niac-go/issues/1879)) ([b9d50eb](https://github.com/MustardSeedNetworks/niac-go/commit/b9d50ebb0eefcf3d06c57eef8c66ca914cfb5b1d))


### Miscellaneous

* **deps:** lock file maintenance ([#1880](https://github.com/MustardSeedNetworks/niac-go/issues/1880)) ([b845185](https://github.com/MustardSeedNetworks/niac-go/commit/b8451859d77355fefa79679031eb81bba2d01fc1))

## [0.95.19](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.18...v0.95.19) (2026-09-07)


### Code Refactoring

* **ui:** put the seven hand-rolled tables on the shared DataTable ([#1871](https://github.com/MustardSeedNetworks/niac-go/issues/1871)) ([a2021a6](https://github.com/MustardSeedNetworks/niac-go/commit/a2021a656961df7e55310cb86539952944d708b1)), closes [#1870](https://github.com/MustardSeedNetworks/niac-go/issues/1870)


### Miscellaneous

* **deps:** lock file maintenance ([#1872](https://github.com/MustardSeedNetworks/niac-go/issues/1872)) ([a7c7466](https://github.com/MustardSeedNetworks/niac-go/commit/a7c74667f4e1f519c8a89bf37fb6dc8c6081eab7))

## [0.95.18](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.17...v0.95.18) (2026-09-07)


### Features

* **ui:** put the scenario this browser reads in the header ([#1867](https://github.com/MustardSeedNetworks/niac-go/issues/1867)) ([05e3d34](https://github.com/MustardSeedNetworks/niac-go/commit/05e3d345af70afbebcc3e61a8a6c36022019f771))


### Code Refactoring

* **ui:** put the five hand-rolled overlays on the shared Modal ([#1865](https://github.com/MustardSeedNetworks/niac-go/issues/1865)) ([f7e4c81](https://github.com/MustardSeedNetworks/niac-go/commit/f7e4c813929a7634986a5666f1643da5e8ec2512))

## [0.95.17](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.16...v0.95.17) (2026-09-07)


### Miscellaneous

* **ci:** hold the wizard to the same device manifest as the editor ([#1861](https://github.com/MustardSeedNetworks/niac-go/issues/1861)) ([af81070](https://github.com/MustardSeedNetworks/niac-go/commit/af81070506ba0b4d02fa700c9cd8cdceb217acba))
* **deps:** lock file maintenance ([#1864](https://github.com/MustardSeedNetworks/niac-go/issues/1864)) ([53ec747](https://github.com/MustardSeedNetworks/niac-go/commit/53ec7476a03e55e21396d944f825bfc0f701259b))

## [0.95.16](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.15...v0.95.16) (2026-09-07)


### Miscellaneous

* **deps:** update mustardseednetworks/.github action to v1.11.0 ([#1860](https://github.com/MustardSeedNetworks/niac-go/issues/1860)) ([2230de7](https://github.com/MustardSeedNetworks/niac-go/commit/2230de7730813d62ac69bf58139eec51bd9d3da0))

## [0.95.15](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.14...v0.95.15) (2026-09-06)


### Miscellaneous

* **deps:** lock file maintenance ([#1858](https://github.com/MustardSeedNetworks/niac-go/issues/1858)) ([35ca5ec](https://github.com/MustardSeedNetworks/niac-go/commit/35ca5ecf3fdf8613fcdf7114bfd79f778e36be00))

## [0.95.14](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.13...v0.95.14) (2026-09-06)


### Miscellaneous

* **deps:** lock file maintenance ([#1856](https://github.com/MustardSeedNetworks/niac-go/issues/1856)) ([f7bd600](https://github.com/MustardSeedNetworks/niac-go/commit/f7bd600dc548d075a65ee1625ad932ba313c8cab))

## [0.95.13](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.12...v0.95.13) (2026-09-06)


### Miscellaneous

* **deps:** lock file maintenance ([#1853](https://github.com/MustardSeedNetworks/niac-go/issues/1853)) ([ee89f90](https://github.com/MustardSeedNetworks/niac-go/commit/ee89f904bfebd0bbc744836605da2d149476395f))
* **deps:** lock file maintenance ([#1854](https://github.com/MustardSeedNetworks/niac-go/issues/1854)) ([d38e4f0](https://github.com/MustardSeedNetworks/niac-go/commit/d38e4f01957a599ed2762a3c00a36eeb2d0417ba))

## [0.95.12](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.11...v0.95.12) (2026-09-06)


### Miscellaneous

* **deps:** lock file maintenance ([#1816](https://github.com/MustardSeedNetworks/niac-go/issues/1816)) ([b088616](https://github.com/MustardSeedNetworks/niac-go/commit/b0886169cd9e073abe699d808dbb2fd6047aedd5))

## [0.95.11](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.10...v0.95.11) (2026-09-06)


### Documentation

* **lab:** record the v0.95.9 rerun — all six packs zero findings on the EtherScope ([#1850](https://github.com/MustardSeedNetworks/niac-go/issues/1850)) ([8150928](https://github.com/MustardSeedNetworks/niac-go/commit/81509286cb95759cbf7c4c44a783408a131705b3))

## [0.95.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.9...v0.95.10) (2026-09-06)


### Bug Fixes

* **acceptance:** treat voip-phone and ap as leaf nodes in the comparator ([#1848](https://github.com/MustardSeedNetworks/niac-go/issues/1848)) ([105ee1e](https://github.com/MustardSeedNetworks/niac-go/commit/105ee1ea2fb7da3571e0c1dcb1339a2e2dbf0b1f))

## [0.95.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.8...v0.95.9) (2026-09-06)


### Bug Fixes

* **netbios:** send routed NBSTAT replies from the gateway MAC ([#1843](https://github.com/MustardSeedNetworks/niac-go/issues/1843)) ([9fcfdd8](https://github.com/MustardSeedNetworks/niac-go/commit/9fcfdd8415d2378a89e5ff2d0625634783f43e2d))


### Documentation

* **lab:** record the EtherScope acceptance of all six packs on 0.95.6 ([#1844](https://github.com/MustardSeedNetworks/niac-go/issues/1844)) ([d18144b](https://github.com/MustardSeedNetworks/niac-go/commit/d18144bac7e7ef271c47d6f72046530e74787493))

### Continuous Integration

* install the pinned golangci-lint when the local version differs ([#1839](https://github.com/MustardSeedNetworks/niac-go/issues/1839)) ([c1d1d7a](https://github.com/MustardSeedNetworks/niac-go/commit/c1d1d7a4ec141c693d4af06b8f7187ec8328ead5))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.12 ([#1845](https://github.com/MustardSeedNetworks/niac-go/issues/1845)) ([4730000](https://github.com/MustardSeedNetworks/niac-go/commit/4730000c8420a119f9aed76bf0d5859f1c4e7152))

## [0.95.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.7...v0.95.8) (2026-09-06)


### Bug Fixes

* **deps:** update dependency react-hook-form to v7.87.0 ([#1838](https://github.com/MustardSeedNetworks/niac-go/issues/1838)) ([67e5929](https://github.com/MustardSeedNetworks/niac-go/commit/67e592993788b13d8101bc9b35cafadd8622aeca))

## [0.95.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.6...v0.95.7) (2026-09-06)


### Features

* **scenario:** phones and cameras in the packs so LLDP-MED is visible ([#1836](https://github.com/MustardSeedNetworks/niac-go/issues/1836)) ([ec59e04](https://github.com/MustardSeedNetworks/niac-go/commit/ec59e04a949a730eb60ca636e16910b921c4fde9))

### Bug Fixes

* **ci:** do not arm auto-merge on a release PR that no longer describes main ([#1831](https://github.com/MustardSeedNetworks/niac-go/issues/1831)) ([26702d8](https://github.com/MustardSeedNetworks/niac-go/commit/26702d8085c6f107cbb33cf0b2b67a24a996f77d))


### Continuous Integration

* retry a failed main run once so a flake cannot hold a release ([#1807](https://github.com/MustardSeedNetworks/niac-go/issues/1807)) ([516d394](https://github.com/MustardSeedNetworks/niac-go/commit/516d394fc9481941c45b04f361a53588578d0949))

### Miscellaneous

* **deps:** update pre-commit hook gitleaks/gitleaks to v8.30.1 ([#1832](https://github.com/MustardSeedNetworks/niac-go/issues/1832)) ([650042b](https://github.com/MustardSeedNetworks/niac-go/commit/650042ba29bdcef5af78f22e0d7db88a32655f20))
* **deps:** update pre-commit hook igorshubovych/markdownlint-cli to v0.49.1 ([#1833](https://github.com/MustardSeedNetworks/niac-go/issues/1833)) ([18a0b9c](https://github.com/MustardSeedNetworks/niac-go/commit/18a0b9cabdb28c28e26e52aaf10e34c4e558c13d))
* **deps:** update pre-commit hook koalaman/shellcheck-precommit to v0.11.0 ([#1834](https://github.com/MustardSeedNetworks/niac-go/issues/1834)) ([5e42771](https://github.com/MustardSeedNetworks/niac-go/commit/5e42771201ed3c2b19a4b2a77385d46197f68faf))

## [0.95.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.5...v0.95.6) (2026-09-05)


### Bug Fixes

* **ui:** show fetch failures instead of rendering an empty page ([#1829](https://github.com/MustardSeedNetworks/niac-go/issues/1829)) ([9bc7292](https://github.com/MustardSeedNetworks/niac-go/commit/9bc72921d0c9b8176a63a16bcf579d915d84622f))

## [0.95.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.4...v0.95.5) (2026-09-05)


### Features

* **lldp:** advertise LLDP-MED so endpoints identify themselves ([#1824](https://github.com/MustardSeedNetworks/niac-go/issues/1824)) ([22d321d](https://github.com/MustardSeedNetworks/niac-go/commit/22d321d2342a92340a09a25c9e2ef170e22eb4dd))
* **snmp:** send v3 notifications and acknowledged informs ([#1826](https://github.com/MustardSeedNetworks/niac-go/issues/1826)) ([2743ed3](https://github.com/MustardSeedNetworks/niac-go/commit/2743ed30aa6be012d4412f9cd64a46de22751684))

## [0.95.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.3...v0.95.4) (2026-09-05)


### Bug Fixes

* **capture:** decode packets once, so all three surfaces agree ([#1819](https://github.com/MustardSeedNetworks/niac-go/issues/1819)) ([c20eea2](https://github.com/MustardSeedNetworks/niac-go/commit/c20eea2163cb8d6e9dce421acba4431c06cee409))
* **sanitize:** map subnets, not addresses, and stop damaging vendor strings ([#1821](https://github.com/MustardSeedNetworks/niac-go/issues/1821)) ([49ee339](https://github.com/MustardSeedNetworks/niac-go/commit/49ee339e1cb8f0952e53c6fe78ffcaf067d95bfb))

## [0.95.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.2...v0.95.3) (2026-09-05)


### Miscellaneous

* **deps:** lock file maintenance ([#1814](https://github.com/MustardSeedNetworks/niac-go/issues/1814)) ([7ab46fb](https://github.com/MustardSeedNetworks/niac-go/commit/7ab46fbb8da6b8ec6d41ee4fdf935f94b144adfb))

## [0.95.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.1...v0.95.2) (2026-09-05)


### Miscellaneous

* **deps:** lock file maintenance ([#1812](https://github.com/MustardSeedNetworks/niac-go/issues/1812)) ([7b9260a](https://github.com/MustardSeedNetworks/niac-go/commit/7b9260adce02d061258dc3db76b00e9cdda50a50))

## [0.95.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.95.0...v0.95.1) (2026-09-05)


> Backfilled by hand. These commits were in the tag but missing from this
> entry: the release PR auto-merged before release-please regenerated it
> (niac#1817). The version bump is left as released.


### ⚠ BREAKING CHANGES

* **cli:** delete the legacy runtime and `niac run` (P1c-3) ([#1806](https://github.com/MustardSeedNetworks/niac-go/issues/1806)). `daemon --once` is the one foreground runtime. This should have bumped a minor under `bump-minor-pre-major`; it shipped as a patch and is left as released.

### Bug Fixes

* **protocols:** route diagnostics through internal/logging, not os.Stdout ([#1810](https://github.com/MustardSeedNetworks/niac-go/issues/1810)) ([b5b421a](https://github.com/MustardSeedNetworks/niac-go/commit/b5b421ad6b20ed6b5916c751612fcbdf2093e510))


### Code Refactoring

* **cli:** delete the legacy runtime and `niac run` (P1c-3) ([#1806](https://github.com/MustardSeedNetworks/niac-go/issues/1806)) ([a0703ee](https://github.com/MustardSeedNetworks/niac-go/commit/a0703eeb37cbff88206975cf08dde8688cac7f8f))


### Continuous Integration

* restore the release-PR auto-merge step, with a repository for gh ([#1804](https://github.com/MustardSeedNetworks/niac-go/issues/1804)) ([3c353c8](https://github.com/MustardSeedNetworks/niac-go/commit/3c353c89104688d281b2354570d806d7e32fdefe))

## [0.95.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.92...v0.95.0) (2026-09-05)


### ⚠ BREAKING CHANGES

* **cli:** remove the interactive TUI (P1c-6) ([#1802](https://github.com/MustardSeedNetworks/niac-go/issues/1802))

### Features

* **capture:** export a session's retained frames as pcapng (P1c-10) ([#1799](https://github.com/MustardSeedNetworks/niac-go/issues/1799)) ([4a094f4](https://github.com/MustardSeedNetworks/niac-go/commit/4a094f4d33a08004a5eff72b81ede2f14a341d36))


### Code Refactoring

* **cli:** remove the interactive TUI (P1c-6) ([#1802](https://github.com/MustardSeedNetworks/niac-go/issues/1802)) ([3e9aaa1](https://github.com/MustardSeedNetworks/niac-go/commit/3e9aaa11b3f885f93e9cbc5cd72a7ee9dde84f46))


### Documentation

* generate the CLI reference from the cobra command tree (P1c-9) ([#1794](https://github.com/MustardSeedNetworks/niac-go/issues/1794)) ([32a9e93](https://github.com/MustardSeedNetworks/niac-go/commit/32a9e9373500cbf3399413ae87c355d23ab06f10))

## [0.94.92](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.91...v0.94.92) (2026-09-04)


> Backfilled by hand. These commits were in the tag but missing from this
> entry: the release PR auto-merged before release-please regenerated it
> (niac#1817).


### Features

* **cli:** add daemon --once, a foreground single-shot runtime ([#1764](https://github.com/MustardSeedNetworks/niac-go/issues/1764)) ([849dc41](https://github.com/MustardSeedNetworks/niac-go/commit/849dc411)) — backfilled
* **content:** let the content bundle upgrade (P1c-5) ([#1775](https://github.com/MustardSeedNetworks/niac-go/issues/1775)) ([17f5b96](https://github.com/MustardSeedNetworks/niac-go/commit/17f5b96b8c023bdd77f4d68a51e79c4e8fdac56b))


### Bug Fixes

* **deps:** update dependency react-router to v8.3.1 ([#1779](https://github.com/MustardSeedNetworks/niac-go/issues/1779)) ([2efaaef](https://github.com/MustardSeedNetworks/niac-go/commit/2efaaeff4c3aa269f87c4c143dbf1cc84ca04717))
* **library:** scope draft read/write locks per draft name ([#1797](https://github.com/MustardSeedNetworks/niac-go/issues/1797)) ([30aa3a6](https://github.com/MustardSeedNetworks/niac-go/commit/30aa3a6e9db350af5694be13463d06c11f472225)), closes [#1795](https://github.com/MustardSeedNetworks/niac-go/issues/1795)
* **sanitize:** remove real addresses the sanitizer could not reach, and gate them ([#1770](https://github.com/MustardSeedNetworks/niac-go/issues/1770)) ([120aef8](https://github.com/MustardSeedNetworks/niac-go/commit/120aef845507a34e2cce989c860cb570064b94eb)), closes [#1769](https://github.com/MustardSeedNetworks/niac-go/issues/1769)


### Documentation

* clear the markdown debt that fails the docs gate on any touched file ([#1768](https://github.com/MustardSeedNetworks/niac-go/issues/1768)) ([75e3c51](https://github.com/MustardSeedNetworks/niac-go/commit/75e3c515c2df394f6e75b9a9a6513cdf8f72934f)), closes [#1767](https://github.com/MustardSeedNetworks/niac-go/issues/1767)


### Tests

* **auth:** pin the fleet SIEM contract for auth.forbidden ([#1761](https://github.com/MustardSeedNetworks/niac-go/issues/1761)) ([0ef2555](https://github.com/MustardSeedNetworks/niac-go/commit/0ef2555dcd788e28fb0b00e92566bf19b87d73ee))
* **capture:** count the refill goroutine by name, not the whole process ([#1782](https://github.com/MustardSeedNetworks/niac-go/issues/1782)) ([8d7c199](https://github.com/MustardSeedNetworks/niac-go/commit/8d7c199e6a3139359020eb3183f3cf4222005a52))
* **e2e:** author one network three ways and replay it on the wire (P1b-6) ([#1758](https://github.com/MustardSeedNetworks/niac-go/issues/1758)) ([2ef5717](https://github.com/MustardSeedNetworks/niac-go/commit/2ef5717e0ae286dee08f7d09e74fd50aaa57563e))
* **e2e:** wait for the device dialog's autofocus before filling it ([#1796](https://github.com/MustardSeedNetworks/niac-go/issues/1796)) ([1d2d578](https://github.com/MustardSeedNetworks/niac-go/commit/1d2d578347d7a93b1a078c7e73ee77bbf64621bb)), closes [#1773](https://github.com/MustardSeedNetworks/niac-go/issues/1773)


### Continuous Integration

* arm auto-merge on the release PR ([#1777](https://github.com/MustardSeedNetworks/niac-go/issues/1777)) ([6ee75a5](https://github.com/MustardSeedNetworks/niac-go/commit/6ee75a59c52bb0e39b52c0134a8021332d3995af)), closes [#1776](https://github.com/MustardSeedNetworks/niac-go/issues/1776)
* collapse the file-size gate to one enforced limit ([#1787](https://github.com/MustardSeedNetworks/niac-go/issues/1787)) ([5f9602f](https://github.com/MustardSeedNetworks/niac-go/commit/5f9602f1d406281f4f907b199897287210f5a71c)), closes [#1784](https://github.com/MustardSeedNetworks/niac-go/issues/1784)
* decide npm audit outcomes on the JSON verdict, not on prose ([#1791](https://github.com/MustardSeedNetworks/niac-go/issues/1791)) ([b9fd29d](https://github.com/MustardSeedNetworks/niac-go/commit/b9fd29dbb33a25a13798e103a8b08ea2a9ba5762)), closes [#1790](https://github.com/MustardSeedNetworks/niac-go/issues/1790)
* drop the five funlen exclusions that exclude nothing ([#1786](https://github.com/MustardSeedNetworks/niac-go/issues/1786)) ([83f67f9](https://github.com/MustardSeedNetworks/niac-go/commit/83f67f9b634677a9ee212ec662f8a1b7d9d0f13a)), closes [#1785](https://github.com/MustardSeedNetworks/niac-go/issues/1785)
* lint the Windows tree with GOOS=windows, gating new findings only ([#1789](https://github.com/MustardSeedNetworks/niac-go/issues/1789)) ([ce4b82b](https://github.com/MustardSeedNetworks/niac-go/commit/ce4b82bd30fbc2710f4fdc86edbe60113201dcbf)), closes [#1788](https://github.com/MustardSeedNetworks/niac-go/issues/1788)
* retry npm audit when the registry, not the tree, is the problem ([#1772](https://github.com/MustardSeedNetworks/niac-go/issues/1772)) ([291e793](https://github.com/MustardSeedNetworks/niac-go/commit/291e793d43a791fb2951e3626b9a4d8045e1be33)), closes [#1771](https://github.com/MustardSeedNetworks/niac-go/issues/1771)


### Miscellaneous

* **deps:** lock file maintenance ([#1762](https://github.com/MustardSeedNetworks/niac-go/issues/1762)) ([07052d6](https://github.com/MustardSeedNetworks/niac-go/commit/07052d6c20e85db628d5abccb71b9bc986adb86a))
* **deps:** lock file maintenance ([#1780](https://github.com/MustardSeedNetworks/niac-go/issues/1780)) ([6f89b74](https://github.com/MustardSeedNetworks/niac-go/commit/6f89b74df15be0b1a4ed1f1f7e9c16a3a7b83022))
* **deps:** lock file maintenance ([#1792](https://github.com/MustardSeedNetworks/niac-go/issues/1792)) ([18918f6](https://github.com/MustardSeedNetworks/niac-go/commit/18918f6f621fc1e141f1b532da54327e7db7f63b))

## [0.94.91](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.90...v0.94.91) (2026-09-04)


> Backfilled by hand. These commits were in the tag but missing from this
> entry: the release PR auto-merged before release-please regenerated it
> (niac#1817).


### Miscellaneous

* assert the port fallback stepped, not which port it landed on ([#1766](https://github.com/MustardSeedNetworks/niac-go/issues/1766)) ([0902539](https://github.com/MustardSeedNetworks/niac-go/commit/0902539d)) — backfilled
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#1720](https://github.com/MustardSeedNetworks/niac-go/issues/1720)) ([ef2e8e5](https://github.com/MustardSeedNetworks/niac-go/commit/ef2e8e5b)) — backfilled


### Features

* **storage:** bound the run history ([#1752](https://github.com/MustardSeedNetworks/niac-go/issues/1752)) ([13dd6bc](https://github.com/MustardSeedNetworks/niac-go/commit/13dd6bc0fa25ae7739390da38da5c014836f60b0)), closes [#1751](https://github.com/MustardSeedNetworks/niac-go/issues/1751)
* **ui:** generate the device editor's forms from the config schema (P1b-2, 1 of 2) ([#1721](https://github.com/MustardSeedNetworks/niac-go/issues/1721)) ([0ba6e16](https://github.com/MustardSeedNetworks/niac-go/commit/0ba6e16383d8cd7b763ad677ee545ba868dbed7c))
* **ui:** the device editor authors the whole schema (P1b-2, 2 of 2) ([#1725](https://github.com/MustardSeedNetworks/niac-go/issues/1725)) ([b0dd0a7](https://github.com/MustardSeedNetworks/niac-go/commit/b0dd0a7dac5b83a014fda07047d768f6ababe983))
* **ui:** the wizard authors a complete network from empty (P1b-3, 2 of 2) ([#1741](https://github.com/MustardSeedNetworks/niac-go/issues/1741)) ([500d75a](https://github.com/MustardSeedNetworks/niac-go/commit/500d75a7594696b7f45b05067e47b3039cc08e9d))


### Bug Fixes

* **api:** step over a reserved port instead of stopping at it ([#1686](https://github.com/MustardSeedNetworks/niac-go/issues/1686)) ([a4045bd](https://github.com/MustardSeedNetworks/niac-go/commit/a4045bd63c5aa1ce382331021681a0f2b086a292)), closes [#1682](https://github.com/MustardSeedNetworks/niac-go/issues/1682)
* **api:** stop one threshold crossing alerting every five seconds ([#1748](https://github.com/MustardSeedNetworks/niac-go/issues/1748)) ([790c394](https://github.com/MustardSeedNetworks/niac-go/commit/790c394865c31fa9efad41f28966913e32274d5e)), closes [#1747](https://github.com/MustardSeedNetworks/niac-go/issues/1747)
* **api:** stop the interfaces resource reporting the selected session (P1-8) ([#1730](https://github.com/MustardSeedNetworks/niac-go/issues/1730)) ([dd47b40](https://github.com/MustardSeedNetworks/niac-go/commit/dd47b40ef3277b9bad1bc6e38265a1ae22ac3117))
* **biome:** bring the config schema back to the installed version ([#1717](https://github.com/MustardSeedNetworks/niac-go/issues/1717)) ([f520b82](https://github.com/MustardSeedNetworks/niac-go/commit/f520b8290d227f69b606fb2fd3c6bb099d6f9f69)), closes [#1716](https://github.com/MustardSeedNetworks/niac-go/issues/1716)
* **cli:** make the command list, version and unknown commands work ([#1746](https://github.com/MustardSeedNetworks/niac-go/issues/1746)) ([b476ee0](https://github.com/MustardSeedNetworks/niac-go/commit/b476ee075ee3292c1fd71a6e42f308b2332f1048)), closes [#1745](https://github.com/MustardSeedNetworks/niac-go/issues/1745) [#1712](https://github.com/MustardSeedNetworks/niac-go/issues/1712)
* **daemon:** honour NIAC_CONFIGS_DIR and stop a session by its own path (P1-16) ([#1728](https://github.com/MustardSeedNetworks/niac-go/issues/1728)) ([55396df](https://github.com/MustardSeedNetworks/niac-go/commit/55396dfd96e735f8ed7fd328fbd06c3b21583461))
* **deps:** golang.org/x/crypto v0.56.0 for GO-2026-6354/6355 ([#1695](https://github.com/MustardSeedNetworks/niac-go/issues/1695)) ([c3f2a1e](https://github.com/MustardSeedNetworks/niac-go/commit/c3f2a1eebe1a69ae284a84e73e1fb2b45c355655))
* **mibzip:** drop the bitwise-OR case and its exhaustive suppression ([#1699](https://github.com/MustardSeedNetworks/niac-go/issues/1699)) ([5add5fe](https://github.com/MustardSeedNetworks/niac-go/commit/5add5fead3e626b16a62b4f64518636ec797206a))
* **ui:** accept every editable device field, and remove the traffic section that never persisted ([#1707](https://github.com/MustardSeedNetworks/niac-go/issues/1707)) ([a66c109](https://github.com/MustardSeedNetworks/niac-go/commit/a66c109f8263da09249abcb6cff5af0e97b7c24a))
* **ui:** the wizard stops leaking drafts and authoring warned-about links ([#1738](https://github.com/MustardSeedNetworks/niac-go/issues/1738)) ([6169a9a](https://github.com/MustardSeedNetworks/niac-go/commit/6169a9a9b97f917ff81ad76209445a7a09178f6d)), closes [#1737](https://github.com/MustardSeedNetworks/niac-go/issues/1737)
* **validate:** run one validator on every authoring surface ([#1711](https://github.com/MustardSeedNetworks/niac-go/issues/1711)) ([57791fc](https://github.com/MustardSeedNetworks/niac-go/commit/57791fc4b1656d19ba3176430ea3b96c78b74c33)), closes [#1710](https://github.com/MustardSeedNetworks/niac-go/issues/1710)
* **version:** stop double-stamping dirty, and correct stale docs ([#1700](https://github.com/MustardSeedNetworks/niac-go/issues/1700)) ([ca6ec84](https://github.com/MustardSeedNetworks/niac-go/commit/ca6ec84a7395a7b3c9b0fd9a29660f2135bfca63))


### Code Refactoring

* delete the dead IPC socket client ([#1756](https://github.com/MustardSeedNetworks/niac-go/issues/1756)) ([b0a5749](https://github.com/MustardSeedNetworks/niac-go/commit/b0a5749604903921e37ef9b4b6b50afc7b71cc4a)), closes [#1754](https://github.com/MustardSeedNetworks/niac-go/issues/1754)
* **niac:** return errors instead of exiting, and cover the IPC client ([#1702](https://github.com/MustardSeedNetworks/niac-go/issues/1702)) ([c6ab8f3](https://github.com/MustardSeedNetworks/niac-go/commit/c6ab8f3dbe06862832a5df5bc4e6e2131a33997f))


### Documentation

* **api:** generate openapi.yaml from the capability registry (P1-7) ([#1724](https://github.com/MustardSeedNetworks/niac-go/issues/1724)) ([8b3202d](https://github.com/MustardSeedNetworks/niac-go/commit/8b3202dfe4c26486ab4b9efa5a7610606d43c830))
* **config:** describe every schema field and ship an authoring guide ([#1736](https://github.com/MustardSeedNetworks/niac-go/issues/1736)) ([f74df56](https://github.com/MustardSeedNetworks/niac-go/commit/f74df56028bcadd9b6187c95586b39ef7a2105a5))


### Tests

* **capture:** assert behavior in the ten no-op tests ([#1697](https://github.com/MustardSeedNetworks/niac-go/issues/1697)) ([ea24bd6](https://github.com/MustardSeedNetworks/niac-go/commit/ea24bd6a5bee25ad471fe2812d4f6428335177a6))
* **scenario:** run the authoring epic's own kill criterion ([#1688](https://github.com/MustardSeedNetworks/niac-go/issues/1688)) ([687467f](https://github.com/MustardSeedNetworks/niac-go/commit/687467f6029b0523769a4cc6a80bc925cd6a124c))
* **wiretest:** assert the simulation on a real wire ([#1690](https://github.com/MustardSeedNetworks/niac-go/issues/1690)) ([93a47d4](https://github.com/MustardSeedNetworks/niac-go/commit/93a47d4460e58074e38bb246d3af1a0863a58954))


### Continuous Integration

* drop the quality job's no-op TODO check ([#1750](https://github.com/MustardSeedNetworks/niac-go/issues/1750)) ([c93f9f0](https://github.com/MustardSeedNetworks/niac-go/commit/c93f9f0a08fc2c8c86de8f52ae0facf74132f5c7)), closes [#1749](https://github.com/MustardSeedNetworks/niac-go/issues/1749)
* give each main commit its own concurrency group ([#1732](https://github.com/MustardSeedNetworks/niac-go/issues/1732)) ([b44ea74](https://github.com/MustardSeedNetworks/niac-go/commit/b44ea74de1af8b4b12041a173d17b383c0bf1419)), closes [#1731](https://github.com/MustardSeedNetworks/niac-go/issues/1731)
* route-consumer and authoring-parity gates ([#1709](https://github.com/MustardSeedNetworks/niac-go/issues/1709)) ([b4a77c9](https://github.com/MustardSeedNetworks/niac-go/commit/b4a77c9fdfebe3bff8374bcb8cc2d44f26b72096)), closes [#1708](https://github.com/MustardSeedNetworks/niac-go/issues/1708)
* wire the shared dependency-review gate into CI ([#1743](https://github.com/MustardSeedNetworks/niac-go/issues/1743)) ([79bac05](https://github.com/MustardSeedNetworks/niac-go/commit/79bac0557cb46bb3579aa240749227480cccd9d8)), closes [#1742](https://github.com/MustardSeedNetworks/niac-go/issues/1742)
* **wire:** run the wire suite from a lab timer, not a self-hosted runner ([#1692](https://github.com/MustardSeedNetworks/niac-go/issues/1692)) ([d755fdb](https://github.com/MustardSeedNetworks/niac-go/commit/d755fdbbda0cea6de351c3af3c745448f3bfe195))


### Miscellaneous

* **api:** close out the route and stream plumbing items ([#1705](https://github.com/MustardSeedNetworks/niac-go/issues/1705)) ([d0eb538](https://github.com/MustardSeedNetworks/niac-go/commit/d0eb53834b92c3de98e0366a6b7fd0bdd717536a))
* **ci:** ratchet the coverage floor to 68 ([#1718](https://github.com/MustardSeedNetworks/niac-go/issues/1718)) ([f060048](https://github.com/MustardSeedNetworks/niac-go/commit/f060048efbcc4e8159668925b2d9901d240734e9))
* **deps:** lock file maintenance ([#1713](https://github.com/MustardSeedNetworks/niac-go/issues/1713)) ([b86fc10](https://github.com/MustardSeedNetworks/niac-go/commit/b86fc10ced9c0772fae318b5fed62f7fee7a10c3))
* **deps:** lock file maintenance ([#1726](https://github.com/MustardSeedNetworks/niac-go/issues/1726)) ([dc2d542](https://github.com/MustardSeedNetworks/niac-go/commit/dc2d5425e01131c9f6461efb580cc7c41841b7e6))
* **deps:** lock file maintenance ([#1734](https://github.com/MustardSeedNetworks/niac-go/issues/1734)) ([b43bf21](https://github.com/MustardSeedNetworks/niac-go/commit/b43bf21d2912f5b0bbde7961acecc92c9612484f))
* **deps:** lock file maintenance ([#1744](https://github.com/MustardSeedNetworks/niac-go/issues/1744)) ([14c0a60](https://github.com/MustardSeedNetworks/niac-go/commit/14c0a6075b34672c9397f64f0216e41b202795d2))
* **deps:** lock file maintenance ([#1755](https://github.com/MustardSeedNetworks/niac-go/issues/1755)) ([1e48bdc](https://github.com/MustardSeedNetworks/niac-go/commit/1e48bdc237334f720969644b8ca02530b0adf5d4))
* **deps:** take the two stale indirect Go modules to latest ([#1715](https://github.com/MustardSeedNetworks/niac-go/issues/1715)) ([c01e584](https://github.com/MustardSeedNetworks/niac-go/commit/c01e584cd6edee83d522e76bfae1455c2b1f368f)), closes [#1714](https://github.com/MustardSeedNetworks/niac-go/issues/1714)
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#1733](https://github.com/MustardSeedNetworks/niac-go/issues/1733)) ([4a710de](https://github.com/MustardSeedNetworks/niac-go/commit/4a710deae8a74255ac6ea7b69e99a67f1a7d1e78))
* **deps:** update dependency @vitejs/plugin-react to v6.1.1 ([#1759](https://github.com/MustardSeedNetworks/niac-go/issues/1759)) ([1de6ec4](https://github.com/MustardSeedNetworks/niac-go/commit/1de6ec4b14ce73040785ea23cbdcadfcb0965fdf))

## [0.94.90](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.89...v0.94.90) (2026-09-02)


### Miscellaneous

* **deps:** lock file maintenance ([#1684](https://github.com/MustardSeedNetworks/niac-go/issues/1684)) ([9b7e366](https://github.com/MustardSeedNetworks/niac-go/commit/9b7e3663b7ed799c90b604a0178d12576e7a2dff))

## [0.94.89](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.88...v0.94.89) (2026-09-02)


### Bug Fixes

* **i18n:** narrow the preserve patterns so dead keys are visible ([#1677](https://github.com/MustardSeedNetworks/niac-go/issues/1677)) ([3e35487](https://github.com/MustardSeedNetworks/niac-go/commit/3e354877af7cdb6dfee8f5687a1c6bf040ba6f49)), closes [#1343](https://github.com/MustardSeedNetworks/niac-go/issues/1343)
* **test:** stop the port-fallback test depending on which port it gets ([#1683](https://github.com/MustardSeedNetworks/niac-go/issues/1683)) ([1839df8](https://github.com/MustardSeedNetworks/niac-go/commit/1839df8b6be658c3fc12a51eafd1364872c43d3e))


### Tests

* **e2e:** cover phone and tablet viewports ([#1680](https://github.com/MustardSeedNetworks/niac-go/issues/1680)) ([6e50348](https://github.com/MustardSeedNetworks/niac-go/commit/6e50348535cfec01c0d9f03e496f15ab21050feb)), closes [#1320](https://github.com/MustardSeedNetworks/niac-go/issues/1320)
* **i18n:** fail the test that renders an unresolved key ([#1678](https://github.com/MustardSeedNetworks/niac-go/issues/1678)) ([0e51344](https://github.com/MustardSeedNetworks/niac-go/commit/0e51344cfc0aca4ebd3c532d06365229a14124ce)), closes [#1669](https://github.com/MustardSeedNetworks/niac-go/issues/1669)
* **protocols:** decode EDP and FDP advertisements end to end ([#1675](https://github.com/MustardSeedNetworks/niac-go/issues/1675)) ([04c1e2a](https://github.com/MustardSeedNetworks/niac-go/commit/04c1e2a69723351b295bb3b34872511a1b71da19)), closes [#1329](https://github.com/MustardSeedNetworks/niac-go/issues/1329)
* **storybook:** run the stories, and let a11y violations fail the build ([#1679](https://github.com/MustardSeedNetworks/niac-go/issues/1679)) ([153a245](https://github.com/MustardSeedNetworks/niac-go/commit/153a2458b1f098b82df4545afacfd0c84377691a)), closes [#1321](https://github.com/MustardSeedNetworks/niac-go/issues/1321) [#1668](https://github.com/MustardSeedNetworks/niac-go/issues/1668)


### Continuous Integration

* compile the windows build target ([#1676](https://github.com/MustardSeedNetworks/niac-go/issues/1676)) ([b9f328a](https://github.com/MustardSeedNetworks/niac-go/commit/b9f328ad95496ad7f6a257d4c19612a141418439)), closes [#1523](https://github.com/MustardSeedNetworks/niac-go/issues/1523)
* pick up the i18n gate that runs extraction ([#1681](https://github.com/MustardSeedNetworks/niac-go/issues/1681)) ([1782b8a](https://github.com/MustardSeedNetworks/niac-go/commit/1782b8a01110f6b1af723f3cabf1e17ae0e4753c)), closes [#1342](https://github.com/MustardSeedNetworks/niac-go/issues/1342)


### Miscellaneous

* four small corrections ([#1673](https://github.com/MustardSeedNetworks/niac-go/issues/1673)) ([bf99eb2](https://github.com/MustardSeedNetworks/niac-go/commit/bf99eb2c2e74b09907aa1c4339a32295d635c472)), closes [#1337](https://github.com/MustardSeedNetworks/niac-go/issues/1337) [#1341](https://github.com/MustardSeedNetworks/niac-go/issues/1341) [#1344](https://github.com/MustardSeedNetworks/niac-go/issues/1344) [#1346](https://github.com/MustardSeedNetworks/niac-go/issues/1346)

## [0.94.88](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.87...v0.94.88) (2026-09-01)


### Miscellaneous

* **deps:** lock file maintenance ([#1671](https://github.com/MustardSeedNetworks/niac-go/issues/1671)) ([d44429d](https://github.com/MustardSeedNetworks/niac-go/commit/d44429df809f74817caeeaf7c0d05a61529cae19))

## [0.94.87](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.86...v0.94.87) (2026-09-01)


### Bug Fixes

* **ci:** make the issue-title gate clear itself and accept the house style ([#1667](https://github.com/MustardSeedNetworks/niac-go/issues/1667)) ([7d6edd9](https://github.com/MustardSeedNetworks/niac-go/commit/7d6edd91ed4eddf0a3e9da27ab01cc10e6cdd915))
* **config:** scope address uniqueness to a segment ([#1665](https://github.com/MustardSeedNetworks/niac-go/issues/1665)) ([4aa5d87](https://github.com/MustardSeedNetworks/niac-go/commit/4aa5d87e8eae31a494f7e5b049ef2dd0f56dd996))
* **device-editor:** serialise the YAML preview instead of concatenating it ([#1660](https://github.com/MustardSeedNetworks/niac-go/issues/1660)) ([9157c4e](https://github.com/MustardSeedNetworks/niac-go/commit/9157c4e6bcb7f1b243770d72c42c21bd24e470d6)), closes [#1607](https://github.com/MustardSeedNetworks/niac-go/issues/1607)
* **device-yaml:** emit the daemon's schema from one serialiser ([#1663](https://github.com/MustardSeedNetworks/niac-go/issues/1663)) ([8a31793](https://github.com/MustardSeedNetworks/niac-go/commit/8a31793931245e4d247180eaf858573e96f626fb)), closes [#1661](https://github.com/MustardSeedNetworks/niac-go/issues/1661)
* **events:** strip one leading space from SSE data fields, not all whitespace ([#1659](https://github.com/MustardSeedNetworks/niac-go/issues/1659)) ([7e8bd4a](https://github.com/MustardSeedNetworks/niac-go/commit/7e8bd4ac5d19cfa7d05a722d881b6596c0d2b8e6)), closes [#1606](https://github.com/MustardSeedNetworks/niac-go/issues/1606)
* **pcap:** show the raw timestamp when a packet time will not parse ([#1657](https://github.com/MustardSeedNetworks/niac-go/issues/1657)) ([1f1cdd1](https://github.com/MustardSeedNetworks/niac-go/commit/1f1cdd1135382e3e8a2e12dbe641cb7c9d986380)), closes [#1604](https://github.com/MustardSeedNetworks/niac-go/issues/1604)
* **topology:** drop the dangling separator when a link speed will not format ([#1658](https://github.com/MustardSeedNetworks/niac-go/issues/1658)) ([751f72b](https://github.com/MustardSeedNetworks/niac-go/commit/751f72b98191992818aadc2018f4cea6b26fe630)), closes [#1605](https://github.com/MustardSeedNetworks/niac-go/issues/1605)
* **topology:** stop parsing a VLAN id as the link speed ([#1656](https://github.com/MustardSeedNetworks/niac-go/issues/1656)) ([9778771](https://github.com/MustardSeedNetworks/niac-go/commit/9778771ed87af8c25b36bf2b424248e715be7e5b)), closes [#1603](https://github.com/MustardSeedNetworks/niac-go/issues/1603)


### Continuous Integration

* never cancel a CI run on main ([#1655](https://github.com/MustardSeedNetworks/niac-go/issues/1655)) ([d656a2d](https://github.com/MustardSeedNetworks/niac-go/commit/d656a2d5037916bd8f28c608c63c1fc2e139b7fb))
* ride out a mirror outage on the release path ([#1666](https://github.com/MustardSeedNetworks/niac-go/issues/1666)) ([2b9ba4e](https://github.com/MustardSeedNetworks/niac-go/commit/2b9ba4e0513d3e12e50d6f16502f407cffa04805)), closes [#1364](https://github.com/MustardSeedNetworks/niac-go/issues/1364)


### Miscellaneous

* **deps:** lock file maintenance ([#1670](https://github.com/MustardSeedNetworks/niac-go/issues/1670)) ([0477741](https://github.com/MustardSeedNetworks/niac-go/commit/04777417e8377df9f1a50a6c000613e046dd4e90))

## [0.94.86](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.85...v0.94.86) (2026-08-31)


### Bug Fixes

* **daemon,config:** validate at the path-building sinks, not only at the handler ([#1627](https://github.com/MustardSeedNetworks/niac-go/issues/1627)) ([6566fae](https://github.com/MustardSeedNetworks/niac-go/commit/6566fae6ae742706d87e48836646cb531bc88aa5)), closes [#1626](https://github.com/MustardSeedNetworks/niac-go/issues/1626)


### Documentation

* reconcile CI.md with the pipeline it describes ([#1651](https://github.com/MustardSeedNetworks/niac-go/issues/1651)) ([11dd32f](https://github.com/MustardSeedNetworks/niac-go/commit/11dd32fde7cc1d08a3c9917215d0cd156566fc30))


### Tests

* **capture:** assert the frames Engine emits via a named handle seam ([#1623](https://github.com/MustardSeedNetworks/niac-go/issues/1623)) ([0fb87f9](https://github.com/MustardSeedNetworks/niac-go/commit/0fb87f94d1cc39bafc3d2163f09df2844b3ba410)), closes [#1622](https://github.com/MustardSeedNetworks/niac-go/issues/1622)
* **capture:** assert the limiter's owned worker instead of a constant ([#1609](https://github.com/MustardSeedNetworks/niac-go/issues/1609)) ([4772bea](https://github.com/MustardSeedNetworks/niac-go/commit/4772bea3a492eb262eace72ca1f037b39ce6a836)), closes [#1608](https://github.com/MustardSeedNetworks/niac-go/issues/1608)
* **capture:** cover the raw-socket boundary in a job that fails closed ([#1625](https://github.com/MustardSeedNetworks/niac-go/issues/1625)) ([7cb5de2](https://github.com/MustardSeedNetworks/niac-go/commit/7cb5de2bf4627065dc2c30748ee8dbd9e6307705)), closes [#1624](https://github.com/MustardSeedNetworks/niac-go/issues/1624)
* **capture:** drive PCAP replay through an injected sender instead of a raw socket ([#1621](https://github.com/MustardSeedNetworks/niac-go/issues/1621)) ([2a79800](https://github.com/MustardSeedNetworks/niac-go/commit/2a798002cb1f5e3ee9d8e4fac8665a37cc417fe9)), closes [#1620](https://github.com/MustardSeedNetworks/niac-go/issues/1620)
* **config:** stop the fuzz helpers swallowing the panics they exist to catch ([#1613](https://github.com/MustardSeedNetworks/niac-go/issues/1613)) ([5e9b457](https://github.com/MustardSeedNetworks/niac-go/commit/5e9b4579a3f0cd34eb7630214466a02abe18564a)), closes [#1612](https://github.com/MustardSeedNetworks/niac-go/issues/1612)
* **e2e:** give the topology contract tests their own topology ([#1616](https://github.com/MustardSeedNetworks/niac-go/issues/1616)) ([6961dc4](https://github.com/MustardSeedNetworks/niac-go/commit/6961dc47f3ebfbc1b4cc14b500925f0be286d3a3)), closes [#1615](https://github.com/MustardSeedNetworks/niac-go/issues/1615)
* **e2e:** run the Firefox engine the docs already promise ([#1638](https://github.com/MustardSeedNetworks/niac-go/issues/1638)) ([cffde13](https://github.com/MustardSeedNetworks/niac-go/commit/cffde1324144899670a2d018cee52adc4c260306)), closes [#1637](https://github.com/MustardSeedNetworks/niac-go/issues/1637)
* **e2e:** synchronise the wizard tab switch on the draft response ([#1647](https://github.com/MustardSeedNetworks/niac-go/issues/1647)) ([a2951ce](https://github.com/MustardSeedNetworks/niac-go/commit/a2951cefc11a105c7b9812dc0b39c802a27440a6))
* turn off Node's unused webstorage global instead of warning per file ([#1611](https://github.com/MustardSeedNetworks/niac-go/issues/1611)) ([5db52d2](https://github.com/MustardSeedNetworks/niac-go/commit/5db52d237790774393dc5b8c3650e3eeb57a5412)), closes [#1610](https://github.com/MustardSeedNetworks/niac-go/issues/1610)


### Continuous Integration

* fail the build on open High CodeQL alerts ([#1630](https://github.com/MustardSeedNetworks/niac-go/issues/1630)) ([5855775](https://github.com/MustardSeedNetworks/niac-go/commit/585577511a457826d6c47dc31181f2d292ed8edb)), closes [#1629](https://github.com/MustardSeedNetworks/niac-go/issues/1629)
* make release builds reproducible ([#1653](https://github.com/MustardSeedNetworks/niac-go/issues/1653)) ([36d8683](https://github.com/MustardSeedNetworks/niac-go/commit/36d86836b2c4349e2b39e5cb05225c25c7dec266))
* pin depcheck in the dead-code job ([#1636](https://github.com/MustardSeedNetworks/niac-go/issues/1636)) ([d9d272d](https://github.com/MustardSeedNetworks/niac-go/commit/d9d272d206d4fe59391eed7aa47b2f031f6416fe)), closes [#1635](https://github.com/MustardSeedNetworks/niac-go/issues/1635)
* run Build and E2E on backend-only changes ([#1632](https://github.com/MustardSeedNetworks/niac-go/issues/1632)) ([3c99789](https://github.com/MustardSeedNetworks/niac-go/commit/3c9978971cb7744014dd85504257c1ff2253e375)), closes [#1631](https://github.com/MustardSeedNetworks/niac-go/issues/1631)
* stop checkout persisting credentials into the workspace ([#1634](https://github.com/MustardSeedNetworks/niac-go/issues/1634)) ([723e753](https://github.com/MustardSeedNetworks/niac-go/commit/723e7536b0adc52d60d2b247d63a63e33ea53cd7)), closes [#1633](https://github.com/MustardSeedNetworks/niac-go/issues/1633)


### Miscellaneous

* **deps:** lock file maintenance ([#1617](https://github.com/MustardSeedNetworks/niac-go/issues/1617)) ([e6f1c43](https://github.com/MustardSeedNetworks/niac-go/commit/e6f1c437b72fe3086d8d2c3b21275a0267ca4745))
* **deps:** lock file maintenance ([#1618](https://github.com/MustardSeedNetworks/niac-go/issues/1618)) ([0680673](https://github.com/MustardSeedNetworks/niac-go/commit/0680673de18556fac69cc330faa90f4f1299db13))
* **deps:** lock file maintenance ([#1639](https://github.com/MustardSeedNetworks/niac-go/issues/1639)) ([b3585f6](https://github.com/MustardSeedNetworks/niac-go/commit/b3585f63df05792dc0f50813bf0ee18fc697c727))
* **deps:** lock file maintenance ([#1643](https://github.com/MustardSeedNetworks/niac-go/issues/1643)) ([d279cd0](https://github.com/MustardSeedNetworks/niac-go/commit/d279cd0b4c366ae5899c3961599e72b9012cbfa8))
* **deps:** lock file maintenance ([#1645](https://github.com/MustardSeedNetworks/niac-go/issues/1645)) ([a77523f](https://github.com/MustardSeedNetworks/niac-go/commit/a77523f1547d4224e6bc903826e395fbefa981e9))
* **deps:** update dependency @biomejs/biome to v2.5.11 ([#1644](https://github.com/MustardSeedNetworks/niac-go/issues/1644)) ([120b539](https://github.com/MustardSeedNetworks/niac-go/commit/120b539c2a3260ef7b03202a00a2e766283337a8))
* **deps:** update dependency @testing-library/react to v16.3.3 ([#1640](https://github.com/MustardSeedNetworks/niac-go/issues/1640)) ([bc868f2](https://github.com/MustardSeedNetworks/niac-go/commit/bc868f295c3f8bb4758daf5e939052fec09325d2))
* **deps:** update dependency @types/node to v26.4.0 ([#1619](https://github.com/MustardSeedNetworks/niac-go/issues/1619)) ([35c0c5d](https://github.com/MustardSeedNetworks/niac-go/commit/35c0c5df53d9b8527bed3856ce47539b9fcfa2a7))
* **deps:** update dependency lint-staged to v17.4.1 ([#1628](https://github.com/MustardSeedNetworks/niac-go/issues/1628)) ([9fffe2d](https://github.com/MustardSeedNetworks/niac-go/commit/9fffe2dc9244f573c25294c6037d3f6abed497f5))
* **npm:** soak package releases for seven days before resolving them ([#1642](https://github.com/MustardSeedNetworks/niac-go/issues/1642)) ([e7901da](https://github.com/MustardSeedNetworks/niac-go/commit/e7901dacc4796180258ac9c0181a8814d439c739))
* stop tracking the linklive-acceptance binary ([#1649](https://github.com/MustardSeedNetworks/niac-go/issues/1649)) ([636a183](https://github.com/MustardSeedNetworks/niac-go/commit/636a183151f136be7cf7c4aa44b1bdb2729fd60b))

## [0.94.85](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.84...v0.94.85) (2026-08-29)


### Tests

* **ui:** restore branch coverage toward the anti-regression floors ([#1602](https://github.com/MustardSeedNetworks/niac-go/issues/1602)) ([378cb16](https://github.com/MustardSeedNetworks/niac-go/commit/378cb16a96fa6c389d1475820faced51c4326c83)), closes [#1595](https://github.com/MustardSeedNetworks/niac-go/issues/1595)


### Continuous Integration

* drop the Codecov upload, keep the local coverage gate ([#1600](https://github.com/MustardSeedNetworks/niac-go/issues/1600)) ([f1e2257](https://github.com/MustardSeedNetworks/niac-go/commit/f1e2257ad4ed4f63f6ed9bdd5f6cdb76d8fb25e6)), closes [#1599](https://github.com/MustardSeedNetworks/niac-go/issues/1599)

## [0.94.84](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.83...v0.94.84) (2026-08-28)


### Continuous Integration

* pass codecov the input name it actually accepts ([#1596](https://github.com/MustardSeedNetworks/niac-go/issues/1596)) ([3e5fca0](https://github.com/MustardSeedNetworks/niac-go/commit/3e5fca0c6a3b40d66c4ddffcf2ea0bb0afb19267)), closes [#1595](https://github.com/MustardSeedNetworks/niac-go/issues/1595)

## [0.94.83](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.82...v0.94.83) (2026-08-28)


### Bug Fixes

* **deps:** update dependency @xyflow/react to v12.11.5 ([#1591](https://github.com/MustardSeedNetworks/niac-go/issues/1591)) ([3384ea6](https://github.com/MustardSeedNetworks/niac-go/commit/3384ea6e178d5ff8594565cdaea07a709632b8f0))


### Miscellaneous

* **deps:** lock file maintenance ([#1592](https://github.com/MustardSeedNetworks/niac-go/issues/1592)) ([eeb82a8](https://github.com/MustardSeedNetworks/niac-go/commit/eeb82a84db780c5111ffe920ff2b462b59f57114))
* **deps:** update dependency i18next-cli to v1.71.3 ([#1590](https://github.com/MustardSeedNetworks/niac-go/issues/1590)) ([ba33573](https://github.com/MustardSeedNetworks/niac-go/commit/ba33573e111b98ead64d218e9255e1aff5195e87))

## [0.94.82](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.81...v0.94.82) (2026-08-28)


### Miscellaneous

* **deps:** lock file maintenance ([#1585](https://github.com/MustardSeedNetworks/niac-go/issues/1585)) ([f4e28f9](https://github.com/MustardSeedNetworks/niac-go/commit/f4e28f9f6012260f5d84ad5841e83bc6d6fa3dcb))
* **deps:** lock file maintenance ([#1588](https://github.com/MustardSeedNetworks/niac-go/issues/1588)) ([b39c81b](https://github.com/MustardSeedNetworks/niac-go/commit/b39c81b18ca6844f9ed78fd23f991b6136e426e8))
* **deps:** lock file maintenance ([#1589](https://github.com/MustardSeedNetworks/niac-go/issues/1589)) ([d608a34](https://github.com/MustardSeedNetworks/niac-go/commit/d608a34eeb027801b2e6421306282592f2d4bf67))
* **deps:** update dependency i18next-cli to v1.71.2 ([#1587](https://github.com/MustardSeedNetworks/niac-go/issues/1587)) ([b505ca4](https://github.com/MustardSeedNetworks/niac-go/commit/b505ca418866fa3e3edc0508cf1d88a956ca3b19))

## [0.94.81](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.80...v0.94.81) (2026-08-28)


### Bug Fixes

* **e2e:** stop behavior-timeline deadlocking on a failed route assertion ([#1582](https://github.com/MustardSeedNetworks/niac-go/issues/1582)) ([df06475](https://github.com/MustardSeedNetworks/niac-go/commit/df06475c55fe208beeca82a40c101e24db5882da)), closes [#1581](https://github.com/MustardSeedNetworks/niac-go/issues/1581)


### Continuous Integration

* use the App Client ID instead of the deprecated app-id input ([#1577](https://github.com/MustardSeedNetworks/niac-go/issues/1577)) ([10ce530](https://github.com/MustardSeedNetworks/niac-go/commit/10ce53094eff90b7f3f2eb5dd8f63201d32a56e5))

## [0.94.80](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.79...v0.94.80) (2026-08-28)


### Miscellaneous

* **deps:** lock file maintenance ([#1572](https://github.com/MustardSeedNetworks/niac-go/issues/1572)) ([be4ac2a](https://github.com/MustardSeedNetworks/niac-go/commit/be4ac2a72ca9aee61bbaf01e20b2981e27bcdd28))
* **deps:** lock file maintenance ([#1579](https://github.com/MustardSeedNetworks/niac-go/issues/1579)) ([f468260](https://github.com/MustardSeedNetworks/niac-go/commit/f468260eab867df2ad943001e03fb70f8fed7b52))
* **deps:** update dependency @types/node to v26.3.0 ([#1571](https://github.com/MustardSeedNetworks/niac-go/issues/1571)) ([74e1d07](https://github.com/MustardSeedNetworks/niac-go/commit/74e1d07d6497977b6551d85907645afa5702c8bc))
* **deps:** update dependency i18next-cli to v1.71.1 ([#1570](https://github.com/MustardSeedNetworks/niac-go/issues/1570)) ([b529735](https://github.com/MustardSeedNetworks/niac-go/commit/b5297359adb219aed37e54fc46ce57f1261f6246))
* **deps:** update github actions ([#1576](https://github.com/MustardSeedNetworks/niac-go/issues/1576)) ([3f489be](https://github.com/MustardSeedNetworks/niac-go/commit/3f489bef3a56337e38bc44b080692e50e2ec1884))
* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.2 ([#1575](https://github.com/MustardSeedNetworks/niac-go/issues/1575)) ([dba90ca](https://github.com/MustardSeedNetworks/niac-go/commit/dba90caf34534cd2fa6f100519b952c185d602b5))

## [0.94.79](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.78...v0.94.79) (2026-08-27)


### Continuous Integration

* adopt shared-workflow v1.8.0 ([#1563](https://github.com/MustardSeedNetworks/niac-go/issues/1563)) ([39c85f4](https://github.com/MustardSeedNetworks/niac-go/commit/39c85f45a354f0ae32ce7a5fd486bf0db0d29134))
* make .nvmrc the only source for the Node version ([#1565](https://github.com/MustardSeedNetworks/niac-go/issues/1565)) ([a36fc2e](https://github.com/MustardSeedNetworks/niac-go/commit/a36fc2eba4607f6d4238f0bcdff759d0231217fa))
* make gate implementations trigger the gates they implement ([#1560](https://github.com/MustardSeedNetworks/niac-go/issues/1560)) ([c5f34b9](https://github.com/MustardSeedNetworks/niac-go/commit/c5f34b91d8b545141e2c79ecc2e0be222e7ca843))
* refuse to release a tag whose commit never passed CI ([#1567](https://github.com/MustardSeedNetworks/niac-go/issues/1567)) ([3692051](https://github.com/MustardSeedNetworks/niac-go/commit/3692051780c12d6faf8d71ffe36cede4d9bb58a4))
* save the Go cache after compiling, cancel superseded runs, pin the macOS target ([#1569](https://github.com/MustardSeedNetworks/niac-go/issues/1569)) ([f410ff3](https://github.com/MustardSeedNetworks/niac-go/commit/f410ff34756ef21fa6e8787e330668cb9935d85e))


### Miscellaneous

* **deps:** lock file maintenance ([#1558](https://github.com/MustardSeedNetworks/niac-go/issues/1558)) ([8d5f7c9](https://github.com/MustardSeedNetworks/niac-go/commit/8d5f7c9adb4461ab4965e32ce9f77dd57a9ed0b4))

## [0.94.78](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.77...v0.94.78) (2026-08-27)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.34.0 ([#1556](https://github.com/MustardSeedNetworks/niac-go/issues/1556)) ([285f1be](https://github.com/MustardSeedNetworks/niac-go/commit/285f1be3ca84cf21b9de6abeb25cc0969416681e))

## [0.94.77](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.76...v0.94.77) (2026-08-27)


### Continuous Integration

* **dead-code:** make one step actually gate, on reachability ([#1548](https://github.com/MustardSeedNetworks/niac-go/issues/1548)) ([90fb757](https://github.com/MustardSeedNetworks/niac-go/commit/90fb757310306fd9b58a47918ff0dfccad074b1a))


### Miscellaneous

* **deps:** lock file maintenance ([#1546](https://github.com/MustardSeedNetworks/niac-go/issues/1546)) ([3c17960](https://github.com/MustardSeedNetworks/niac-go/commit/3c17960362ce70a9f5537f959c1ac07fe71107c2))
* **deps:** lock file maintenance ([#1553](https://github.com/MustardSeedNetworks/niac-go/issues/1553)) ([3a1da9e](https://github.com/MustardSeedNetworks/niac-go/commit/3a1da9e8967eeaf3969a787908d957ad6882191f))
* **deps:** lock file maintenance ([#1554](https://github.com/MustardSeedNetworks/niac-go/issues/1554)) ([42fd8af](https://github.com/MustardSeedNetworks/niac-go/commit/42fd8af76c998c4ed154f522a35fc923664e24ba))
* **deps:** lock file maintenance ([#1555](https://github.com/MustardSeedNetworks/niac-go/issues/1555)) ([3585b45](https://github.com/MustardSeedNetworks/niac-go/commit/3585b4564bf4ee6df0ce56ae3cfd541ea9ddca5c))
* **deps:** update dependency @types/react-dom to v19.2.5 ([#1551](https://github.com/MustardSeedNetworks/niac-go/issues/1551)) ([d760ac9](https://github.com/MustardSeedNetworks/niac-go/commit/d760ac9c38dea1180d2c0374ad3dd2e3282c4d0e))
* **deps:** update module github.com/securego/gosec/v2/cmd/gosec to v2.29.0 ([#1545](https://github.com/MustardSeedNetworks/niac-go/issues/1545)) ([f04284a](https://github.com/MustardSeedNetworks/niac-go/commit/f04284a1c56e682fda17302d4289f1d155812b0f))
* **deps:** update node.js to v26.8.0 ([#1549](https://github.com/MustardSeedNetworks/niac-go/issues/1549)) ([c1594e1](https://github.com/MustardSeedNetworks/niac-go/commit/c1594e129ac5eb4b0f9c20f9d37d0fdfa599c2d7))
* **deps:** update node.js to v26.8.1 ([#1552](https://github.com/MustardSeedNetworks/niac-go/issues/1552)) ([faff9fe](https://github.com/MustardSeedNetworks/niac-go/commit/faff9fef4bc147e63118f3126f6e81c16fc3d873))

## [0.94.76](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.75...v0.94.76) (2026-08-26)


### Bug Fixes

* **api:** detect an in-use port by the Winsock errno on Windows ([#1543](https://github.com/MustardSeedNetworks/niac-go/issues/1543)) ([548b58e](https://github.com/MustardSeedNetworks/niac-go/commit/548b58e611edf57d349bc810520a4dce550937eb))

## [0.94.75](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.74...v0.94.75) (2026-08-26)


### Bug Fixes

* **ci:** request the workflows scope for the release-please token ([#1541](https://github.com/MustardSeedNetworks/niac-go/issues/1541)) ([f5bb1e5](https://github.com/MustardSeedNetworks/niac-go/commit/f5bb1e505fb15d07e14bee99216f5bd728ac3842))
* **deps:** update dependency react-hook-form to v7.86.0 ([#1530](https://github.com/MustardSeedNetworks/niac-go/issues/1530)) ([1c02c6a](https://github.com/MustardSeedNetworks/niac-go/commit/1c02c6aba3e19ef55dc9e191f01ab10f1d41aa7a))
* **deps:** update module github.com/mustardseednetworks/foundation to v0.5.2 ([#1529](https://github.com/MustardSeedNetworks/niac-go/issues/1529)) ([6660da9](https://github.com/MustardSeedNetworks/niac-go/commit/6660da955f46a7f0086dee59ff858bd52a4843a1))
* **i18n:** fail the key gate on any finding, and see &lt;Trans&gt; keys ([#1532](https://github.com/MustardSeedNetworks/niac-go/issues/1532)) ([b331af9](https://github.com/MustardSeedNetworks/niac-go/commit/b331af945d47d7ba01a5e49a98c7a71fb11a6614)), closes [#1531](https://github.com/MustardSeedNetworks/niac-go/issues/1531)
* **i18n:** localize the last 35 hardcoded strings and make the check block ([#1528](https://github.com/MustardSeedNetworks/niac-go/issues/1528)) ([6a7556c](https://github.com/MustardSeedNetworks/niac-go/commit/6a7556cd728037b60701cdb3024e5b1724ab9810))
* **i18n:** semgrep for the fallback rules, and drop --ratchet ([#1525](https://github.com/MustardSeedNetworks/niac-go/issues/1525)) ([fc9295a](https://github.com/MustardSeedNetworks/niac-go/commit/fc9295afb972bf6f12e84215a3348a3d68cf0ad3))


### Miscellaneous

* **deps:** lock file maintenance ([#1536](https://github.com/MustardSeedNetworks/niac-go/issues/1536)) ([1a739ca](https://github.com/MustardSeedNetworks/niac-go/commit/1a739cace9c8a48a3bf177c95e695093dbd36a3e))
* **deps:** lock file maintenance ([#1538](https://github.com/MustardSeedNetworks/niac-go/issues/1538)) ([c7e2e6c](https://github.com/MustardSeedNetworks/niac-go/commit/c7e2e6c2340af0ba5b41c20b24f72ca4f99f92cd))
* **deps:** lock file maintenance ([#1539](https://github.com/MustardSeedNetworks/niac-go/issues/1539)) ([8fc47d3](https://github.com/MustardSeedNetworks/niac-go/commit/8fc47d3fb79c4292033f4bff5f38860da629b907))
* **deps:** update dependency @testing-library/user-event to v14.6.6 ([#1535](https://github.com/MustardSeedNetworks/niac-go/issues/1535)) ([8459bf0](https://github.com/MustardSeedNetworks/niac-go/commit/8459bf03a880f795782fe1360978fb7daccc1f09))
* **i18n:** adopt the shared gate from MustardSeedNetworks/.github ([#1534](https://github.com/MustardSeedNetworks/niac-go/issues/1534)) ([0c557be](https://github.com/MustardSeedNetworks/niac-go/commit/0c557be89c48c356065fadab5e9553c9c7b0d7ea)), closes [#1533](https://github.com/MustardSeedNetworks/niac-go/issues/1533)

## [0.94.74](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.73...v0.94.74) (2026-08-24)


### Continuous Integration

* compile the darwin build on a macOS runner ([#1521](https://github.com/MustardSeedNetworks/niac-go/issues/1521)) ([a916e77](https://github.com/MustardSeedNetworks/niac-go/commit/a916e77cec2d033f4ea8545747fa617701f56fb9))


### Miscellaneous

* **deps:** lock file maintenance ([#1522](https://github.com/MustardSeedNetworks/niac-go/issues/1522)) ([b1d6339](https://github.com/MustardSeedNetworks/niac-go/commit/b1d633985f51769d55f017ecda95909615ee26a9))

## [0.94.73](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.72...v0.94.73) (2026-08-24)


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.10 ([#1517](https://github.com/MustardSeedNetworks/niac-go/issues/1517)) ([7696e90](https://github.com/MustardSeedNetworks/niac-go/commit/7696e907de7e30faa39f99517339a4d7e7d942d7))

## [0.94.72](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.71...v0.94.72) (2026-08-24)


### Bug Fixes

* **i18n:** assert exact pins instead of a hardcoded version target ([#1513](https://github.com/MustardSeedNetworks/niac-go/issues/1513)) ([f73c4de](https://github.com/MustardSeedNetworks/niac-go/commit/f73c4de30a21c5f686a43923c374651436c9fd32))

## [0.94.71](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.70...v0.94.71) (2026-08-24)


### Miscellaneous

* **deps:** lock file maintenance ([#1509](https://github.com/MustardSeedNetworks/niac-go/issues/1509)) ([7b38eb3](https://github.com/MustardSeedNetworks/niac-go/commit/7b38eb341bea7aaf16bb2352caec7b18b7fa5d25))

## [0.94.70](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.69...v0.94.70) (2026-08-24)


### Bug Fixes

* **capture:** require payload before a port names an application protocol ([#1507](https://github.com/MustardSeedNetworks/niac-go/issues/1507)) ([9262e7a](https://github.com/MustardSeedNetworks/niac-go/commit/9262e7a78a245f09806e354dde9c4bf294bfa3e7)), closes [#1506](https://github.com/MustardSeedNetworks/niac-go/issues/1506)

## [0.94.69](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.68...v0.94.69) (2026-08-23)


### Miscellaneous

* **deps:** move to Go 1.27.0 ([#1504](https://github.com/MustardSeedNetworks/niac-go/issues/1504)) ([57422a8](https://github.com/MustardSeedNetworks/niac-go/commit/57422a8d9bfb12a330976b97299a84ad10d76081))

## [0.94.68](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.67...v0.94.68) (2026-08-23)


### Documentation

* **design:** record the completed Wave 8 sweep ([#1502](https://github.com/MustardSeedNetworks/niac-go/issues/1502)) ([34eb786](https://github.com/MustardSeedNetworks/niac-go/commit/34eb786de972bad2ffacedc167d3cf4ac7a34dd4))

## [0.94.67](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.66...v0.94.67) (2026-08-23)


### Bug Fixes

* **ui:** render server error details wherever an error is shown inline ([#1500](https://github.com/MustardSeedNetworks/niac-go/issues/1500)) ([2f7f961](https://github.com/MustardSeedNetworks/niac-go/commit/2f7f9619b168625d0e2800104f06413a81be6864)), closes [#1499](https://github.com/MustardSeedNetworks/niac-go/issues/1499)

## [0.94.66](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.65...v0.94.66) (2026-08-23)


### Bug Fixes

* **pcap:** show packet addresses and let application protocols be followed ([#1495](https://github.com/MustardSeedNetworks/niac-go/issues/1495)) ([4d6b073](https://github.com/MustardSeedNetworks/niac-go/commit/4d6b073912314e85311ea75f8f72d5689660edcc)), closes [#1497](https://github.com/MustardSeedNetworks/niac-go/issues/1497)

## [0.94.65](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.64...v0.94.65) (2026-08-23)


### Bug Fixes

* **api:** say why a walk capture failed ([#1489](https://github.com/MustardSeedNetworks/niac-go/issues/1489)) ([fb8a387](https://github.com/MustardSeedNetworks/niac-go/commit/fb8a3877ff99112eb134066f42f2dc59d18de0fb)), closes [#1488](https://github.com/MustardSeedNetworks/niac-go/issues/1488)
* **ui:** enable Behaviors from any device that has an interface ([#1492](https://github.com/MustardSeedNetworks/niac-go/issues/1492)) ([c9656e5](https://github.com/MustardSeedNetworks/niac-go/commit/c9656e56072380ec6d0faa98ae961f3c19bae500)), closes [#1491](https://github.com/MustardSeedNetworks/niac-go/issues/1491)

## [0.94.64](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.63...v0.94.64) (2026-08-23)


### Bug Fixes

* **ui:** stop pages scrolling sideways at phone and tablet widths ([#1487](https://github.com/MustardSeedNetworks/niac-go/issues/1487)) ([386fd1c](https://github.com/MustardSeedNetworks/niac-go/commit/386fd1c96a1909da979253bfc754744ebe72098e)), closes [#1483](https://github.com/MustardSeedNetworks/niac-go/issues/1483)

## [0.94.63](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.62...v0.94.63) (2026-08-23)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.0 ([#1479](https://github.com/MustardSeedNetworks/niac-go/issues/1479)) ([79dc98a](https://github.com/MustardSeedNetworks/niac-go/commit/79dc98a137e9e36a36d64755d64fd31e3f437ab9))
* **deps:** update dependency react-i18next to v17.0.12 ([#1478](https://github.com/MustardSeedNetworks/niac-go/issues/1478)) ([9f0a6b1](https://github.com/MustardSeedNetworks/niac-go/commit/9f0a6b10f93a9f9eef3ce197e99cdcd414c3489a))
* **ui:** accept the interface names error injection's own dropdown offers ([#1480](https://github.com/MustardSeedNetworks/niac-go/issues/1480)) ([98f8168](https://github.com/MustardSeedNetworks/niac-go/commit/98f8168ef77dc88fa9dbd32228f1a2c799ac6728)), closes [#1476](https://github.com/MustardSeedNetworks/niac-go/issues/1476)
* **ui:** make the packet filter chips toggle and combine with OR ([#1482](https://github.com/MustardSeedNetworks/niac-go/issues/1482)) ([71b6fac](https://github.com/MustardSeedNetworks/niac-go/commit/71b6fac4fd20eb38f3c8cdd2cf97f3621009ef9b)), closes [#1481](https://github.com/MustardSeedNetworks/niac-go/issues/1481)


### Miscellaneous

* **deps:** lock file maintenance ([#1484](https://github.com/MustardSeedNetworks/niac-go/issues/1484)) ([63e72ed](https://github.com/MustardSeedNetworks/niac-go/commit/63e72ed72adc0cb60f7533e791ede6788cea48da))
* **deps:** lock file maintenance ([#1486](https://github.com/MustardSeedNetworks/niac-go/issues/1486)) ([55621e8](https://github.com/MustardSeedNetworks/niac-go/commit/55621e8b5b9294aca2efae0984474a1a850351e5))
* **deps:** update dependency @vitejs/plugin-react to v6.1.0 ([#1443](https://github.com/MustardSeedNetworks/niac-go/issues/1443)) ([6b8cef0](https://github.com/MustardSeedNetworks/niac-go/commit/6b8cef0458d8b6a54609ee6dfeec7d59dada00ac))
* **deps:** update storybook monorepo to v10.5.10 ([#1477](https://github.com/MustardSeedNetworks/niac-go/issues/1477)) ([b117033](https://github.com/MustardSeedNetworks/niac-go/commit/b117033d3e4fea059a07f9057dcc68e603c55a37))

## [0.94.62](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.61...v0.94.62) (2026-08-23)


### Documentation

* **design:** update the closeout for v0.94.61 and the eighth follow-up ([#1474](https://github.com/MustardSeedNetworks/niac-go/issues/1474)) ([46275f4](https://github.com/MustardSeedNetworks/niac-go/commit/46275f41fa8599c470b460cabcff7a2633aeb1f2))

## [0.94.61](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.60...v0.94.61) (2026-08-23)


### Bug Fixes

* **ui:** show the preflight details the server sends ([#1473](https://github.com/MustardSeedNetworks/niac-go/issues/1473)) ([812bd4d](https://github.com/MustardSeedNetworks/niac-go/commit/812bd4d2fe353290acc7f320b40312cfb8f918f8)), closes [#1472](https://github.com/MustardSeedNetworks/niac-go/issues/1472)


### Documentation

* **design:** record the UI defect remediation closeout ([#1470](https://github.com/MustardSeedNetworks/niac-go/issues/1470)) ([d91526b](https://github.com/MustardSeedNetworks/niac-go/commit/d91526b3a4daeeb56c765247209484dfa7b962b4))

## [0.94.60](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.59...v0.94.60) (2026-08-23)


### Features

* **daemon:** let a native (untagged) session run alongside tagged ones ([#1454](https://github.com/MustardSeedNetworks/niac-go/issues/1454)) ([f097216](https://github.com/MustardSeedNetworks/niac-go/commit/f097216c4688a194532fe0a34c421c472e06c3d0)), closes [#1426](https://github.com/MustardSeedNetworks/niac-go/issues/1426) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)


### Bug Fixes

* **api:** complete the ADR-0007 camelCase migration on the client ([#1441](https://github.com/MustardSeedNetworks/niac-go/issues/1441)) ([69e15ae](https://github.com/MustardSeedNetworks/niac-go/commit/69e15ae9003b6fb55822889ef48cdb59d6e41ebf))
* **api:** group the segments view by per-device VLAN ([#1452](https://github.com/MustardSeedNetworks/niac-go/issues/1452)) ([8c1ea2c](https://github.com/MustardSeedNetworks/niac-go/commit/8c1ea2c20e53ca8da71254995b27c223bf3206bd)), closes [#1425](https://github.com/MustardSeedNetworks/niac-go/issues/1425) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **config:** make wizard drafts startable and preflight failures legible ([#1464](https://github.com/MustardSeedNetworks/niac-go/issues/1464)) ([da6b4df](https://github.com/MustardSeedNetworks/niac-go/commit/da6b4dfbf5d80e3c4ea0a9e60dae7107b6d4ff36)), closes [#1460](https://github.com/MustardSeedNetworks/niac-go/issues/1460) [#1461](https://github.com/MustardSeedNetworks/niac-go/issues/1461) [#1463](https://github.com/MustardSeedNetworks/niac-go/issues/1463)
* **daemon:** report device count from the running stack, not the start-time snapshot ([#1447](https://github.com/MustardSeedNetworks/niac-go/issues/1447)) ([9afd7cd](https://github.com/MustardSeedNetworks/niac-go/commit/9afd7cdabfed90190c8050b404c7629451e72fd3)), closes [#1423](https://github.com/MustardSeedNetworks/niac-go/issues/1423) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **fabric:** marshal empty topology collections as [] rather than null ([#1445](https://github.com/MustardSeedNetworks/niac-go/issues/1445)) ([ceb9d85](https://github.com/MustardSeedNetworks/niac-go/commit/ceb9d8501b44b493a15b5aaeea4ee844ca639e92)), closes [#1421](https://github.com/MustardSeedNetworks/niac-go/issues/1421) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **fabric:** return arrays, not null, from every preflight path ([#1468](https://github.com/MustardSeedNetworks/niac-go/issues/1468)) ([b863efc](https://github.com/MustardSeedNetworks/niac-go/commit/b863efc5a57c9156443963e9eb3fed6e27749a7a)), closes [#1467](https://github.com/MustardSeedNetworks/niac-go/issues/1467)
* **library:** ship one validated template tree instead of three ([#1456](https://github.com/MustardSeedNetworks/niac-go/issues/1456)) ([b2ffce3](https://github.com/MustardSeedNetworks/niac-go/commit/b2ffce34530efd9d9ac486a8fd49e407285c1d41)), closes [#1428](https://github.com/MustardSeedNetworks/niac-go/issues/1428) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **packets:** stop the inspector reporting a zero arrival time and a phantom IPv4 layer ([#1459](https://github.com/MustardSeedNetworks/niac-go/issues/1459)) ([e84331e](https://github.com/MustardSeedNetworks/niac-go/commit/e84331e6a0e1e53381a91ed01faff5cce42e2e3a)), closes [#1457](https://github.com/MustardSeedNetworks/niac-go/issues/1457) [#1458](https://github.com/MustardSeedNetworks/niac-go/issues/1458)
* **sse:** decode tagged L2 control frames instead of reporting Unknown ([#1455](https://github.com/MustardSeedNetworks/niac-go/issues/1455)) ([4a95cda](https://github.com/MustardSeedNetworks/niac-go/commit/4a95cdada9e547cec656e4c366936f766101f959)), closes [#1427](https://github.com/MustardSeedNetworks/niac-go/issues/1427) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* surface the reasons the API already knows ([#1449](https://github.com/MustardSeedNetworks/niac-go/issues/1449)) ([724aedf](https://github.com/MustardSeedNetworks/niac-go/commit/724aedfa83e8604b2f17ed2b630e01441b108c4a)), closes [#1429](https://github.com/MustardSeedNetworks/niac-go/issues/1429) [#1430](https://github.com/MustardSeedNetworks/niac-go/issues/1430) [#1431](https://github.com/MustardSeedNetworks/niac-go/issues/1431) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **ui:** derive About versions from the manifest and explain the disabled timeline button ([#1450](https://github.com/MustardSeedNetworks/niac-go/issues/1450)) ([71593d6](https://github.com/MustardSeedNetworks/niac-go/commit/71593d6b2c06b87a9067c0377f8178842950f616))
* **ui:** let Escape reach the focus trap so modals actually close ([#1466](https://github.com/MustardSeedNetworks/niac-go/issues/1466)) ([19da728](https://github.com/MustardSeedNetworks/niac-go/commit/19da72810d00ef84f65262e6220adfab19036030)), closes [#1465](https://github.com/MustardSeedNetworks/niac-go/issues/1465)
* **ui:** load the device into the editor from the flat API response ([#1446](https://github.com/MustardSeedNetworks/niac-go/issues/1446)) ([74c6768](https://github.com/MustardSeedNetworks/niac-go/commit/74c676885bb057790d9402857dae12cd4506b060)), closes [#1422](https://github.com/MustardSeedNetworks/niac-go/issues/1422) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **ui:** make clipped help tabs and the topology export menu reachable ([#1448](https://github.com/MustardSeedNetworks/niac-go/issues/1448)) ([aa5acb6](https://github.com/MustardSeedNetworks/niac-go/commit/aa5acb6c6e6ce5b586fcb606fe0b64dfbea66775)), closes [#1432](https://github.com/MustardSeedNetworks/niac-go/issues/1432) [#1433](https://github.com/MustardSeedNetworks/niac-go/issues/1433) [#1434](https://github.com/MustardSeedNetworks/niac-go/issues/1434) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **ui:** paint modal dialogs above their own backdrop ([#1442](https://github.com/MustardSeedNetworks/niac-go/issues/1442)) ([0e306e7](https://github.com/MustardSeedNetworks/niac-go/commit/0e306e7205293f797364eeba0eadfd11d74281bd)), closes [#1419](https://github.com/MustardSeedNetworks/niac-go/issues/1419) [#1420](https://github.com/MustardSeedNetworks/niac-go/issues/1420) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)
* **ui:** read the protocols the device API already returns ([#1451](https://github.com/MustardSeedNetworks/niac-go/issues/1451)) ([9846cb5](https://github.com/MustardSeedNetworks/niac-go/commit/9846cb5c0090fe01200ebe337030daa260f13928)), closes [#1424](https://github.com/MustardSeedNetworks/niac-go/issues/1424) [#1437](https://github.com/MustardSeedNetworks/niac-go/issues/1437)


### Miscellaneous

* **deps:** update dependency vite to v8.2.2 ([#1453](https://github.com/MustardSeedNetworks/niac-go/issues/1453)) ([846cca2](https://github.com/MustardSeedNetworks/niac-go/commit/846cca28266a419de836248f1ad203fbea50bf42))

## [0.94.59](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.58...v0.94.59) (2026-08-23)


### Documentation

* **design:** add UI defect remediation plan (19 defects, 8 waves) ([#1438](https://github.com/MustardSeedNetworks/niac-go/issues/1438)) ([a81dfb6](https://github.com/MustardSeedNetworks/niac-go/commit/a81dfb6fc421b096b1b8b80345e564052642f07e))

## [0.94.58](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.57...v0.94.58) (2026-08-22)


### Miscellaneous

* **deps:** lock file maintenance ([#1416](https://github.com/MustardSeedNetworks/niac-go/issues/1416)) ([965c1de](https://github.com/MustardSeedNetworks/niac-go/commit/965c1de84072df487f0b3fb12a2b6ef30c338317))

## [0.94.57](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.56...v0.94.57) (2026-08-22)


### Continuous Integration

* serialise Release Please so concurrent runs stop racing the ref ([#1414](https://github.com/MustardSeedNetworks/niac-go/issues/1414)) ([86ff65c](https://github.com/MustardSeedNetworks/niac-go/commit/86ff65c5e0600577e6381ee35d257ffd3e97c52a))

## [0.94.56](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.55...v0.94.56) (2026-08-22)


### Bug Fixes

* **deps:** update dependency lucide-react to v1.33.0 ([#1405](https://github.com/MustardSeedNetworks/niac-go/issues/1405)) ([5aa3f8e](https://github.com/MustardSeedNetworks/niac-go/commit/5aa3f8e0645f16e85d0911e8aac26ac5a5a520fb))

## [0.94.55](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.54...v0.94.55) (2026-08-22)


### Bug Fixes

* **deps:** update dependency react-i18next to v17.0.12 ([#1402](https://github.com/MustardSeedNetworks/niac-go/issues/1402)) ([7802c92](https://github.com/MustardSeedNetworks/niac-go/commit/7802c9289c3fcec0fa6ce9d460f59e4c20d59faf))

## [0.94.54](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.53...v0.94.54) (2026-08-22)


### Bug Fixes

* **deps:** update dependency i18next to v26.4.0 ([#1404](https://github.com/MustardSeedNetworks/niac-go/issues/1404)) ([669af9f](https://github.com/MustardSeedNetworks/niac-go/commit/669af9f2e05627e1dad21bcc5875d47dd9293614))
* **deps:** update dependency immer to v11.1.18 ([#1401](https://github.com/MustardSeedNetworks/niac-go/issues/1401)) ([e5d33f4](https://github.com/MustardSeedNetworks/niac-go/commit/e5d33f49aff5436194ffca18fd60bd0ae5f65907))
* **deps:** update dependency react-hook-form to v7.86.0 ([#1406](https://github.com/MustardSeedNetworks/niac-go/issues/1406)) ([8b8429a](https://github.com/MustardSeedNetworks/niac-go/commit/8b8429ac995f76215b2f03a5a2a51ac391923f60))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.10 ([#1398](https://github.com/MustardSeedNetworks/niac-go/issues/1398)) ([fa45259](https://github.com/MustardSeedNetworks/niac-go/commit/fa45259b70ce949a45d137d7092dd450931b6f75))
* **deps:** update dependency @vitejs/plugin-react to v6.1.0 ([#1403](https://github.com/MustardSeedNetworks/niac-go/issues/1403)) ([a0e670f](https://github.com/MustardSeedNetworks/niac-go/commit/a0e670f8ea1c1731220f35f821a7f67977a08ebb))
* **deps:** update frontend toolchain ([#1399](https://github.com/MustardSeedNetworks/niac-go/issues/1399)) ([0c75d09](https://github.com/MustardSeedNetworks/niac-go/commit/0c75d096296d811f1ce5ed996fd1780139c47b28))
* **deps:** update storybook monorepo to v10.5.10 ([#1400](https://github.com/MustardSeedNetworks/niac-go/issues/1400)) ([fb9affe](https://github.com/MustardSeedNetworks/niac-go/commit/fb9affec034a9ac51679bdafeb968162b97e0811))

## [0.94.53](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.52...v0.94.53) (2026-08-22)


### Bug Fixes

* **deps:** let npm regenerate the lockfile, which unblocks Renovate ([#1396](https://github.com/MustardSeedNetworks/niac-go/issues/1396)) ([8d80b3b](https://github.com/MustardSeedNetworks/niac-go/commit/8d80b3b460665d1b58ea32283b50a4c9067514b0))

## [0.94.52](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.51...v0.94.52) (2026-08-22)


### Continuous Integration

* exempt bots from the issue-title lint ([#1393](https://github.com/MustardSeedNetworks/niac-go/issues/1393)) ([2531ed5](https://github.com/MustardSeedNetworks/niac-go/commit/2531ed569e3934e7c754c3b30cabe473c2209970))


### Miscellaneous

* **deps:** update dependency @biomejs/biome to v2.5.9 ([#1394](https://github.com/MustardSeedNetworks/niac-go/issues/1394)) ([846ce4b](https://github.com/MustardSeedNetworks/niac-go/commit/846ce4b7880ff6a19ba529515053cf40fccf8adf))

## [0.94.51](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.50...v0.94.51) (2026-08-21)


### Miscellaneous

* **deps:** update github actions ([#1367](https://github.com/MustardSeedNetworks/niac-go/issues/1367)) ([2efe236](https://github.com/MustardSeedNetworks/niac-go/commit/2efe236aabda334977d24a34a61555d996dace49))
* **deps:** update module honnef.co/go/tools to v0.8.1 ([#1389](https://github.com/MustardSeedNetworks/niac-go/issues/1389)) ([727108a](https://github.com/MustardSeedNetworks/niac-go/commit/727108a9ad1e39e13a8b7db90883b967c9d3eb8f))

## [0.94.50](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.49...v0.94.50) (2026-08-21)


### Bug Fixes

* **deps:** update dependency @hookform/resolvers to v5.9.1 ([#1373](https://github.com/MustardSeedNetworks/niac-go/issues/1373)) ([04dd4f8](https://github.com/MustardSeedNetworks/niac-go/commit/04dd4f84072a22b904f65c099754a8174a552d71))
* **deps:** update dependency lucide-react to v1.32.0 ([#1383](https://github.com/MustardSeedNetworks/niac-go/issues/1383)) ([c9f8df2](https://github.com/MustardSeedNetworks/niac-go/commit/c9f8df22c42ab516257efdfeda93b445ab7dda39))


### Miscellaneous

* **deps:** update dependency @testing-library/user-event to v14.6.5 ([#1263](https://github.com/MustardSeedNetworks/niac-go/issues/1263)) ([59f4071](https://github.com/MustardSeedNetworks/niac-go/commit/59f40712f8976c344cc83f72085633b3e0c61545))
* **deps:** update dependency i18next-cli to v1.71.0 ([#1381](https://github.com/MustardSeedNetworks/niac-go/issues/1381)) ([9e8f38a](https://github.com/MustardSeedNetworks/niac-go/commit/9e8f38a53b3156b93ca2a13ca85cf48818551088))

## [0.94.49](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.48...v0.94.49) (2026-08-21)


### Continuous Integration

* refuse to start tests while orphaned test binaries are running ([#1384](https://github.com/MustardSeedNetworks/niac-go/issues/1384)) ([c1f8197](https://github.com/MustardSeedNetworks/niac-go/commit/c1f81977d5337646e1fb408ed9d5a20698a8a631))

## [0.94.48](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.47...v0.94.48) (2026-08-21)


### Features

* **devices:** open the selected device's own config in the detail pane ([#1380](https://github.com/MustardSeedNetworks/niac-go/issues/1380)) ([bf16750](https://github.com/MustardSeedNetworks/niac-go/commit/bf167505f75a8f6ec1fa5c952fbf27a8bedd64e2))


### Miscellaneous

* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.1 ([#1375](https://github.com/MustardSeedNetworks/niac-go/issues/1375)) ([3379b7c](https://github.com/MustardSeedNetworks/niac-go/commit/3379b7cdbf1a5a3d4e2c65facf0dba3b5b5a0cb8))
* **ts:** converge the strictness flags and gate the contract ([#1377](https://github.com/MustardSeedNetworks/niac-go/issues/1377)) ([08fa699](https://github.com/MustardSeedNetworks/niac-go/commit/08fa699d8e0fed719548546143e0cab7c9b6f1ed))

## [0.94.47](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.46...v0.94.47) (2026-08-20)


### Features

* **acceptance:** record the provenance a pinned result needs to be evidence ([#1360](https://github.com/MustardSeedNetworks/niac-go/issues/1360)) ([bf32992](https://github.com/MustardSeedNetworks/niac-go/commit/bf32992ccce1a3ec2cfa9a11e08a7d72e590e26b))
* **scenario:** bump the manifest to v4 with observations SEED can assert ([#1363](https://github.com/MustardSeedNetworks/niac-go/issues/1363)) ([ee12ed4](https://github.com/MustardSeedNetworks/niac-go/commit/ee12ed45c7338ceded80f19d441216b7b8e0ed8f))
* **topology:** draw the archetype's core-to-access tier bands ([#1365](https://github.com/MustardSeedNetworks/niac-go/issues/1365)) ([4d8780a](https://github.com/MustardSeedNetworks/niac-go/commit/4d8780a42c718875a64314076293d15be2018dc5))


### Bug Fixes

* **deps:** bump golang.org/x/mod to v0.40.0 for CVE-2026-56864/56865 ([#1372](https://github.com/MustardSeedNetworks/niac-go/issues/1372)) ([36af8b4](https://github.com/MustardSeedNetworks/niac-go/commit/36af8b403e1cee103bc5713f3e56fbfe6e3266da)), closes [#1371](https://github.com/MustardSeedNetworks/niac-go/issues/1371)
* **deps:** update module charm.land/bubbletea/v2 to v2.0.9 ([#1366](https://github.com/MustardSeedNetworks/niac-go/issues/1366)) ([ed6092e](https://github.com/MustardSeedNetworks/niac-go/commit/ed6092ed3bc2624ca19d9510e5331687de8a429c))
* **lint:** scope Biome's dist, build and coverage excludes to where they land ([#1369](https://github.com/MustardSeedNetworks/niac-go/issues/1369)) ([2746c8c](https://github.com/MustardSeedNetworks/niac-go/commit/2746c8cd3d145d7892ba49ef3cc44273e2724e9c))


### Miscellaneous

* **deps:** update module github.com/golangci/golangci-lint/v2/cmd/golangci-lint to v2.13.0 ([#1368](https://github.com/MustardSeedNetworks/niac-go/issues/1368)) ([39fcfb5](https://github.com/MustardSeedNetworks/niac-go/commit/39fcfb56e6280940ca3ac0390fcc70a8032ffb49))
* **ts:** turn on noUncheckedIndexedAccess across niac's UI ([#1374](https://github.com/MustardSeedNetworks/niac-go/issues/1374)) ([60792c7](https://github.com/MustardSeedNetworks/niac-go/commit/60792c75b6c63c5578bb481c0763bd2416040ad2)), closes [#1338](https://github.com/MustardSeedNetworks/niac-go/issues/1338)

## [0.94.46](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.45...v0.94.46) (2026-08-19)


### Bug Fixes

* **topology:** stop reporting a device status the daemon never measured ([#1354](https://github.com/MustardSeedNetworks/niac-go/issues/1354)) ([3df44e5](https://github.com/MustardSeedNetworks/niac-go/commit/3df44e5990fbe000ec28793ccb1a8f34e4beb221))


### Miscellaneous

* **deps:** lock file maintenance ([#1355](https://github.com/MustardSeedNetworks/niac-go/issues/1355)) ([0a2a351](https://github.com/MustardSeedNetworks/niac-go/commit/0a2a351afef01f36ee87704eb6781fd85cc7296d))

## [0.94.45](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.44...v0.94.45) (2026-08-18)


### Continuous Integration

* reconcile skipped releases with a 3-hourly release-please run ([#1351](https://github.com/MustardSeedNetworks/niac-go/issues/1351)) ([91ab871](https://github.com/MustardSeedNetworks/niac-go/commit/91ab87174638f2dfd8f0f967cfc24011134c5bb3))

## [0.94.44](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.43...v0.94.44) (2026-08-18)


### Features

* **ui:** add the Inspector archetype and converge the two packet inspectors ([#1348](https://github.com/MustardSeedNetworks/niac-go/issues/1348)) ([f0241ff](https://github.com/MustardSeedNetworks/niac-go/commit/f0241ff74853a3c3fbe0bd300dadc80083ae2f1f))


### Bug Fixes

* **ci:** size job budgets to their apt steps' worst case ([#1350](https://github.com/MustardSeedNetworks/niac-go/issues/1350)) ([5b6aafa](https://github.com/MustardSeedNetworks/niac-go/commit/5b6aafacf87194604a34a2fdc8d70845e8e3c1cf))

## [0.94.43](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.42...v0.94.43) (2026-08-18)


### Code Refactoring

* **ui:** settle the status vocabulary and stop bypassing StatusConfig ([#1345](https://github.com/MustardSeedNetworks/niac-go/issues/1345)) ([6acedbe](https://github.com/MustardSeedNetworks/niac-go/commit/6acedbeb39d134e63b80268ae4cc5a194bbbdf98))

## [0.94.42](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.41...v0.94.42) (2026-08-18)


### Features

* **ui:** move page help into the drawer's Pages tab ([#1339](https://github.com/MustardSeedNetworks/niac-go/issues/1339)) ([527a034](https://github.com/MustardSeedNetworks/niac-go/commit/527a0342a1d2e611290fb0da2bf02f9f3ce39021))

## [0.94.41](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.40...v0.94.41) (2026-08-17)


### Bug Fixes

* **protocols:** correct EDP wire format and mirror FDP address TLV on CDP ([#1335](https://github.com/MustardSeedNetworks/niac-go/issues/1335)) ([f984d0c](https://github.com/MustardSeedNetworks/niac-go/commit/f984d0cf7780ea0b98697620f547dd053dd3bbfe))

## [0.94.40](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.39...v0.94.40) (2026-08-17)


### Bug Fixes

* **protocols:** correct LLDP and CDP management address encodings ([#1332](https://github.com/MustardSeedNetworks/niac-go/issues/1332)) ([d7c16a4](https://github.com/MustardSeedNetworks/niac-go/commit/d7c16a4dcbc4ec8f24c231e52f157e14197b0355)), closes [#1330](https://github.com/MustardSeedNetworks/niac-go/issues/1330)
* **protocols:** emit a conforming CDP Address TLV protocol type ([#1326](https://github.com/MustardSeedNetworks/niac-go/issues/1326)) ([8983b5e](https://github.com/MustardSeedNetworks/niac-go/commit/8983b5eb7dc496d8abf9aa5c99d0e31507864017))


### Continuous Integration

* make CI conformance a blocking gate ([#1327](https://github.com/MustardSeedNetworks/niac-go/issues/1327)) ([109626e](https://github.com/MustardSeedNetworks/niac-go/commit/109626ec935fac62cfebf61777d53a359d49b3dd))


### Miscellaneous

* **deps:** lock file maintenance ([#1324](https://github.com/MustardSeedNetworks/niac-go/issues/1324)) ([824bd1c](https://github.com/MustardSeedNetworks/niac-go/commit/824bd1c55363815b323ab03af4d3fb20a077fa09))
* remove Lighthouse residue left by its deletion ([#1334](https://github.com/MustardSeedNetworks/niac-go/issues/1334)) ([720907f](https://github.com/MustardSeedNetworks/niac-go/commit/720907f05df47c9bd7e80ecad3717199408c7ee0)), closes [#1314](https://github.com/MustardSeedNetworks/niac-go/issues/1314)
* **ui:** remove stale license remnants ([#1331](https://github.com/MustardSeedNetworks/niac-go/issues/1331)) ([ef5f15d](https://github.com/MustardSeedNetworks/niac-go/commit/ef5f15d2d360101e50187a91a5af562d9d79e80d))

## [0.94.39](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.38...v0.94.39) (2026-08-17)


### Tests

* **e2e:** run chromium and webkit only ([#1318](https://github.com/MustardSeedNetworks/niac-go/issues/1318)) ([5c40201](https://github.com/MustardSeedNetworks/niac-go/commit/5c40201fbf08f63a45e95027d2168d612e348a12))


### Continuous Integration

* drop Lighthouse ([#1315](https://github.com/MustardSeedNetworks/niac-go/issues/1315)) ([3a469e6](https://github.com/MustardSeedNetworks/niac-go/commit/3a469e62fc79677d9f84eb8348f01e1fe9eb37d3))


### Miscellaneous

* **deps:** update module github.com/google/go-licenses to v2 ([#1313](https://github.com/MustardSeedNetworks/niac-go/issues/1313)) ([6af5f55](https://github.com/MustardSeedNetworks/niac-go/commit/6af5f55d8f4632059b3f344b2b2f033dd342bf97))

## [0.94.38](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.37...v0.94.38) (2026-08-16)


### Bug Fixes

* **ci:** give markdown lint a base ref in the merge queue ([#1304](https://github.com/MustardSeedNetworks/niac-go/issues/1304)) ([aab13ba](https://github.com/MustardSeedNetworks/niac-go/commit/aab13ba717a63ff7fe0658a73f468a11320b7306))


### Miscellaneous

* make revive doc-comment gate real, fix nolintlint findings ([#1308](https://github.com/MustardSeedNetworks/niac-go/issues/1308)) ([ba83130](https://github.com/MustardSeedNetworks/niac-go/commit/ba8313035727a5150ad9970d82d881f5dcdfbd96))

## [0.94.37](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.36...v0.94.37) (2026-08-16)


### Bug Fixes

* **release:** generate SBOMs for .deb and .rpm ([#1299](https://github.com/MustardSeedNetworks/niac-go/issues/1299)) ([e16ae30](https://github.com/MustardSeedNetworks/niac-go/commit/e16ae30be672a25bdcf9d7413299a02a3e48b723))


### Continuous Integration

* make required checks report on merge_group ([#1302](https://github.com/MustardSeedNetworks/niac-go/issues/1302)) ([9a70f1e](https://github.com/MustardSeedNetworks/niac-go/commit/9a70f1e5d71ff71e9df163a89ebb4536e49a09ec))
* stop PRs writing their own cache copies ([#1297](https://github.com/MustardSeedNetworks/niac-go/issues/1297)) ([2b41521](https://github.com/MustardSeedNetworks/niac-go/commit/2b415219e41a80f2be923e4749da9683ea5a3821))

## [0.94.36](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.35...v0.94.36) (2026-08-16)


### Bug Fixes

* **ci:** make the i18n gate actually gate ([#1286](https://github.com/MustardSeedNetworks/niac-go/issues/1286)) ([ffbe751](https://github.com/MustardSeedNetworks/niac-go/commit/ffbe7519408da78f1284732e47c3844fe9ce27b4))


### Continuous Integration

* consolidate duplicated apt-install blocks, right-size gates ([#1288](https://github.com/MustardSeedNetworks/niac-go/issues/1288)) ([4cd043d](https://github.com/MustardSeedNetworks/niac-go/commit/4cd043dbcfb70fe7aae5bf3bea3bfafcd45aa9f3))
* declare which jobs deliberately do not gate a merge ([#1295](https://github.com/MustardSeedNetworks/niac-go/issues/1295)) ([7000aaf](https://github.com/MustardSeedNetworks/niac-go/commit/7000aaf93ac5513b2b64d516e533eb69ca1adf7c))


### Miscellaneous

* **ci:** migrate to the shared fleet apt-install composite ([#1293](https://github.com/MustardSeedNetworks/niac-go/issues/1293)) ([d34f2c2](https://github.com/MustardSeedNetworks/niac-go/commit/d34f2c2773c25d126cfaf5690af223f9a7036215))
* **release:** drop the no-op trigger-release job ([#1291](https://github.com/MustardSeedNetworks/niac-go/issues/1291)) ([c0dc828](https://github.com/MustardSeedNetworks/niac-go/commit/c0dc82858eceac394c20f7ffe928ab31ebd55c38))

## [0.94.35](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.34...v0.94.35) (2026-08-16)


### Bug Fixes

* **ci:** bound apt waits in Playwright OS-deps step ([#1279](https://github.com/MustardSeedNetworks/niac-go/issues/1279)) ([bd686c8](https://github.com/MustardSeedNetworks/niac-go/commit/bd686c80473d10fe3156ab17e5f25e82da68a399))
* **ci:** bound apt waits in remaining install steps ([#1284](https://github.com/MustardSeedNetworks/niac-go/issues/1284)) ([a7f6274](https://github.com/MustardSeedNetworks/niac-go/commit/a7f6274f7ae27c53014aedd3caf28ad5617c0454))

## [0.94.34](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.33...v0.94.34) (2026-08-15)


### Bug Fixes

* **ci:** exempt bot PRs from the required PR-body check ([#1258](https://github.com/MustardSeedNetworks/niac-go/issues/1258)) ([40572fc](https://github.com/MustardSeedNetworks/niac-go/commit/40572fc757c942c52a253df7e39b684b06a0f699))
* **release:** stop requesting an App permission that is not granted ([#1275](https://github.com/MustardSeedNetworks/niac-go/issues/1275)) ([04be703](https://github.com/MustardSeedNetworks/niac-go/commit/04be7038d98e91927c43ff17bf294d2578ae98ff))


### Continuous Integration

* cache Playwright browsers and document the CI pipeline ([#1254](https://github.com/MustardSeedNetworks/niac-go/issues/1254)) ([3d0ac13](https://github.com/MustardSeedNetworks/niac-go/commit/3d0ac13b4fec881eae778c5f73c82fe0fcdc6842))
* pin Node via the setup-node composite everywhere ([#1256](https://github.com/MustardSeedNetworks/niac-go/issues/1256)) ([ef54556](https://github.com/MustardSeedNetworks/niac-go/commit/ef54556829a760b0e1a8ff60c3fd4f1dea2e0f6e))
* scope workflow permissions to jobs and narrow the release-please App token ([#1253](https://github.com/MustardSeedNetworks/niac-go/issues/1253)) ([1b684dd](https://github.com/MustardSeedNetworks/niac-go/commit/1b684dd183d768912cea92ba1e96d64a28e2d933))
* split race tests, verify UIBuildHash, add missing gates ([#1251](https://github.com/MustardSeedNetworks/niac-go/issues/1251)) ([97c8a8c](https://github.com/MustardSeedNetworks/niac-go/commit/97c8a8c7f8c125e3f68b4fcd1154f1014cffb7ab))


### Miscellaneous

* **deps:** bump remaining outdated dependencies to latest ([#1274](https://github.com/MustardSeedNetworks/niac-go/issues/1274)) ([63c9832](https://github.com/MustardSeedNetworks/niac-go/commit/63c983213ad4ba9cc211ea0a8a6ae0d1128b0b66)), closes [#1273](https://github.com/MustardSeedNetworks/niac-go/issues/1273)
* **deps:** take dependencies to latest and adopt TypeScript 7 ([#1270](https://github.com/MustardSeedNetworks/niac-go/issues/1270)) ([9fc602d](https://github.com/MustardSeedNetworks/niac-go/commit/9fc602d41f5a10b14dcca3c55f69a9c5971a1098))
* **deps:** update dependency lint-staged to v17.3.0 ([#1271](https://github.com/MustardSeedNetworks/niac-go/issues/1271)) ([5aa26cc](https://github.com/MustardSeedNetworks/niac-go/commit/5aa26cc5a280fdbfedec94ace71d432e54f68834))

## [0.94.33](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.32...v0.94.33) (2026-08-14)


### Bug Fixes

* **icmpv6:** send the reply body, not just the ICMPv6 header ([#1249](https://github.com/MustardSeedNetworks/niac-go/issues/1249)) ([a9beceb](https://github.com/MustardSeedNetworks/niac-go/commit/a9beceb31b143cba2870d674536ce91ee8eae63a))

## [0.94.32](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.31...v0.94.32) (2026-08-14)


### Bug Fixes

* **icmpv6:** answer neighbor discovery, and answer it on the right VLAN ([#1247](https://github.com/MustardSeedNetworks/niac-go/issues/1247)) ([a6d7628](https://github.com/MustardSeedNetworks/niac-go/commit/a6d7628798c54e19e109ed0feb828cfd71060f93))

## [0.94.31](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.30...v0.94.31) (2026-08-14)


### Features

* **lab:** prove the six packs are actually isolated ([#1231](https://github.com/MustardSeedNetworks/niac-go/issues/1231)) ([54924c5](https://github.com/MustardSeedNetworks/niac-go/commit/54924c5ec0c4da0e4094e2dfd05a622a626454e4))
* **linklive-acceptance:** make every report say what it compared ([#1229](https://github.com/MustardSeedNetworks/niac-go/issues/1229)) ([10bd4b4](https://github.com/MustardSeedNetworks/niac-go/commit/10bd4b4293640437efb10bef8e8bedf8a53b17ee))
* **scenario:** distinct warehouse and manufacturing shapes, and the AP utilization rule ([#1222](https://github.com/MustardSeedNetworks/niac-go/issues/1222)) ([a9c45fb](https://github.com/MustardSeedNetworks/niac-go/commit/a9c45fbc42883ed7bef0d84bb3bc1aedc83c5158))
* **scenario:** give campus, retail, and the provider POPs their own shape ([#1225](https://github.com/MustardSeedNetworks/niac-go/issues/1225)) ([f71c7bd](https://github.com/MustardSeedNetworks/niac-go/commit/f71c7bd7936bb53febc7f85fd007d1d2680816fc))
* **scenario:** give the hospital demo something to find ([#1227](https://github.com/MustardSeedNetworks/niac-go/issues/1227)) ([d84ed4f](https://github.com/MustardSeedNetworks/niac-go/commit/d84ed4f3b3dcc59f3fc14d5e29df4e0776c79a3d))
* **snmp:** answer SNMP queries over IPv6 ([#1244](https://github.com/MustardSeedNetworks/niac-go/issues/1244)) ([51acfcc](https://github.com/MustardSeedNetworks/niac-go/commit/51acfcc0a8fad24704619bd87c686aa542e90b26))


### Bug Fixes

* **acceptance:** expect the warning a pack deliberately authors ([#1228](https://github.com/MustardSeedNetworks/niac-go/issues/1228)) ([399f1be](https://github.com/MustardSeedNetworks/niac-go/commit/399f1be6d54da79ad9297d0f44c7febac5cb7d48))
* **api:** stop the device editor throwing away the fields it just showed you ([#1235](https://github.com/MustardSeedNetworks/niac-go/issues/1235)) ([4d30ae8](https://github.com/MustardSeedNetworks/niac-go/commit/4d30ae803da04f8a226286d47ad9978dbacb3ca7))
* **cli:** make niac monitor work, and report real numbers ([#1240](https://github.com/MustardSeedNetworks/niac-go/issues/1240)) ([4bc7316](https://github.com/MustardSeedNetworks/niac-go/commit/4bc73164da377f75f50358e0fc0f40fc7fd5eb73))
* **cli:** reconnect the last five commands to the daemon ([#1241](https://github.com/MustardSeedNetworks/niac-go/issues/1241)) ([b3314ed](https://github.com/MustardSeedNetworks/niac-go/commit/b3314ed7eafe6219953d19250f50ff27b5321555))
* **config:** refuse a second capture playback instead of deleting it ([#1236](https://github.com/MustardSeedNetworks/niac-go/issues/1236)) ([4dab243](https://github.com/MustardSeedNetworks/niac-go/commit/4dab243d00e51e158132c2ce095d6a124cb13c15))
* **deps:** move the nanoid pin to 3.3.18 to clear GHSA-2v37-7h3g-55p8 again ([#1242](https://github.com/MustardSeedNetworks/niac-go/issues/1242)) ([db3876e](https://github.com/MustardSeedNetworks/niac-go/commit/db3876efaa406256c5b15e7822e92ac8df7f8a84))
* **lab:** stop the isolation check reporting a leak that is not there ([#1234](https://github.com/MustardSeedNetworks/niac-go/issues/1234)) ([a4d6d49](https://github.com/MustardSeedNetworks/niac-go/commit/a4d6d49c05b8052c3bf28721e9afc46951e9f78f))
* **library:** report bundle-installed content as bundle content ([#1243](https://github.com/MustardSeedNetworks/niac-go/issues/1243)) ([1e1a007](https://github.com/MustardSeedNetworks/niac-go/commit/1e1a007c396f595e4382559cea270d57cbcc2e1b))
* **logs:** make --filter mean the same thing with and without --follow ([#1237](https://github.com/MustardSeedNetworks/niac-go/issues/1237)) ([1bc3aa2](https://github.com/MustardSeedNetworks/niac-go/commit/1bc3aa2df696f7f07690bd7cd68c9344e7104981))
* **security:** bump Go to 1.26.6 for five reachable stdlib CVEs ([#1246](https://github.com/MustardSeedNetworks/niac-go/issues/1246)) ([421976b](https://github.com/MustardSeedNetworks/niac-go/commit/421976b2003d4208d3fcbf93427a1e17bca58285))
* **snmp:** refuse a SET to an object the agent serves read-only ([#1233](https://github.com/MustardSeedNetworks/niac-go/issues/1233)) ([96cfd16](https://github.com/MustardSeedNetworks/niac-go/commit/96cfd1695e38569841aa67fb28136a16e52efecc))


### Documentation

* publish the scale baseline for the 531-device workload ([#1230](https://github.com/MustardSeedNetworks/niac-go/issues/1230)) ([1b5b9a9](https://github.com/MustardSeedNetworks/niac-go/commit/1b5b9a98d79070f0b1f3906e055800bd5bb8fb12))
* record the hospital story evidence and the limit on its error half ([#1232](https://github.com/MustardSeedNetworks/niac-go/issues/1232)) ([159464f](https://github.com/MustardSeedNetworks/niac-go/commit/159464f61634cee101e5fdd593431240dc75c39b))
* record the M4 acceptance results and the two capture preconditions ([#1226](https://github.com/MustardSeedNetworks/niac-go/issues/1226)) ([8f498c1](https://github.com/MustardSeedNetworks/niac-go/commit/8f498c1a2a1c77392c5509a08c20da4b2873de1a))


### Continuous Integration

* exempt bot PRs from the human change-PR body template ([#1245](https://github.com/MustardSeedNetworks/niac-go/issues/1245)) ([5ecf273](https://github.com/MustardSeedNetworks/niac-go/commit/5ecf2738d3efccdd1599af1499c82ae96e23725f))

## [0.94.30](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.29...v0.94.30) (2026-08-08)


### Documentation

* record how the lab is actually driven and what M4-1 settled ([#1221](https://github.com/MustardSeedNetworks/niac-go/issues/1221)) ([a328369](https://github.com/MustardSeedNetworks/niac-go/commit/a328369236914633bfcf1c9482c873ce055315af))


### Miscellaneous

* **deps-dev:** bump js-yaml ([#1210](https://github.com/MustardSeedNetworks/niac-go/issues/1210)) ([8379c04](https://github.com/MustardSeedNetworks/niac-go/commit/8379c04b21f1179aa89d4f9b71d2700aee28e4c9))

## [0.94.29](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.28...v0.94.29) (2026-08-08)


### Features

* **mdns:** let devices announce themselves on multicast DNS ([#1215](https://github.com/MustardSeedNetworks/niac-go/issues/1215)) ([294d4ce](https://github.com/MustardSeedNetworks/niac-go/commit/294d4ce60aefd9c6bc5a0aba0c45259df7009519))
* **scenario:** split endpoints by device class so hosts are not managed gear ([#1217](https://github.com/MustardSeedNetworks/niac-go/issues/1217)) ([cdc18b5](https://github.com/MustardSeedNetworks/niac-go/commit/cdc18b5fd844618a5a0fd6ce9ac496b02e868c84))


### Bug Fixes

* **acceptance:** stop the comparator expecting what Link-Live never reports ([#1219](https://github.com/MustardSeedNetworks/niac-go/issues/1219)) ([9c3a2b9](https://github.com/MustardSeedNetworks/niac-go/commit/9c3a2b9f6d111ab0c3f697b983dc1f13cf6fc86c))
* **deps:** pin nanoid to 3.3.17 to clear GHSA-2v37-7h3g-55p8 ([#1216](https://github.com/MustardSeedNetworks/niac-go/issues/1216)) ([1778b24](https://github.com/MustardSeedNetworks/niac-go/commit/1778b24f5b721297e7dc9a47a5fa8ed67d35c0d5))
* **netbios:** answer node status requests so endpoints are not anonymous ([#1214](https://github.com/MustardSeedNetworks/niac-go/issues/1214)) ([e10732b](https://github.com/MustardSeedNetworks/niac-go/commit/e10732b3f8b2da165ca0aedf0776c72e72ee79f0))
* **netbios:** answer the port the query came from ([#1218](https://github.com/MustardSeedNetworks/niac-go/issues/1218)) ([0967131](https://github.com/MustardSeedNetworks/niac-go/commit/09671312dedb41ff9a77e1732e27f12d95d9bb8f))
* **scenario:** report endpoint sysDescr the way a real agent would ([f7075c9](https://github.com/MustardSeedNetworks/niac-go/commit/f7075c963962970729ed088c5561c996a3bc5d98))


### Documentation

* decide vertical device realism and where imitation stops ([a7a0f02](https://github.com/MustardSeedNetworks/niac-go/commit/a7a0f0262b49fb31c08b2c05dd249ac005879f3a))
* modernise the topology spine and add the server and storage tier ([2fd5a2d](https://github.com/MustardSeedNetworks/niac-go/commit/2fd5a2d1ba321c911aa98ab40007e18979dba78b))

## [0.94.28](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.27...v0.94.28) (2026-08-07)


### Features

* **api:** address one simulation session explicitly ([0dcc6b4](https://github.com/MustardSeedNetworks/niac-go/commit/0dcc6b41b1c17a7af767f9c2e947b4c875e8a42e))
* **behavior,devicestate:** make timeline replay deterministic and checkpoints complete ([050dfab](https://github.com/MustardSeedNetworks/niac-go/commit/050dfab7aff93e66da64d2815dc8da41d14e0617))
* **daemon,api,ui:** report trunk capture health and degrade its sessions ([92a2166](https://github.com/MustardSeedNetworks/niac-go/commit/92a2166572c4782bcdb94e2d788a6210550fc956))
* **daemon:** enforce device and session budgets across the whole daemon ([5630a85](https://github.com/MustardSeedNetworks/niac-go/commit/5630a8544a6265a08fe20b47351549fe593bc41e))
* **devicestate:** add a link-down fault, and only that one ([156c2f0](https://github.com/MustardSeedNetworks/niac-go/commit/156c2f09e92ebd196ec394f8142e6844abb74a3e))
* **scenario:** author utilization that looks like a network under load ([622a262](https://github.com/MustardSeedNetworks/niac-go/commit/622a262afc887d06f2e67239524af1711bcd5984))
* **ui:** read runtime state from a named session ([55fc242](https://github.com/MustardSeedNetworks/niac-go/commit/55fc24204a8aed739a882767004e411e7f6c68ba))


### Bug Fixes

* **daemon:** stop a new session taking the default from a running one ([c99dc95](https://github.com/MustardSeedNetworks/niac-go/commit/c99dc952f6981960e29074553abc641364353075))
* **dns:** stop emitting a trailing empty label in PTR replies ([319ecd7](https://github.com/MustardSeedNetworks/niac-go/commit/319ecd706a06ea35b9e8c48a116c5393afcdaa4f)), closes [#1200](https://github.com/MustardSeedNetworks/niac-go/issues/1200)
* **lab:** name the logical attachment when starting a pack ([f7277fe](https://github.com/MustardSeedNetworks/niac-go/commit/f7277fe4f814fd9143170d943734a2e74a00bc2d))
* **scenario:** give endpoints an SNMP identity so they stop rendering as IPs ([46efb38](https://github.com/MustardSeedNetworks/niac-go/commit/46efb38dea8658ef8ea4d8ed843ca37ed875c1e7))
* **scenario:** keep authored utilization below the Link-Live warning line ([4d56ada](https://github.com/MustardSeedNetworks/niac-go/commit/4d56ada3bf00388945b7cc2aee5bf64c38ed3eac))


### Code Refactoring

* **api,daemon,cli:** remove feature gating and the 402 path ([bef04b5](https://github.com/MustardSeedNetworks/niac-go/commit/bef04b517ab2cd5c2748c47467a3cba051359546))
* **api:** drop the template upload and delete surface ([41d44e0](https://github.com/MustardSeedNetworks/niac-go/commit/41d44e059b1c6a748d8184ae91613a756ce6af54))
* delete the runtime license package, endpoint and CLI ([11b5804](https://github.com/MustardSeedNetworks/niac-go/commit/11b5804784b42f7cbdd2afeab362e950fda2233f))
* move home-directory resolution out of the license package ([2d4e5fd](https://github.com/MustardSeedNetworks/niac-go/commit/2d4e5fddcd31e86c94ebb9bd64c000c8867af8e8))
* **ui:** remove the license page, context and feature gates ([6299f97](https://github.com/MustardSeedNetworks/niac-go/commit/6299f97b2ef58f1576caec33e43e8d97a9650141))


### Documentation

* supersede runtime licensing and drop tier claims ([3ab5e37](https://github.com/MustardSeedNetworks/niac-go/commit/3ab5e3795aa942a6fcd1cdbd9d1de3498defbcc7)), closes [#1203](https://github.com/MustardSeedNetworks/niac-go/issues/1203)

## [0.94.27](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.26...v0.94.27) (2026-08-06)


### Features

* **api:** hold simulation state per session ([5196c6d](https://github.com/MustardSeedNetworks/niac-go/commit/5196c6dc13226999914e0609685916f1a477273a))
* **api:** scope SSE packet and stats streams to a session ([cedf2d2](https://github.com/MustardSeedNetworks/niac-go/commit/cedf2d2c6b91070ab0395857f4f02de37ff60a75))
* **api:** select and stop simulations by session ([8a1b51e](https://github.com/MustardSeedNetworks/niac-go/commit/8a1b51e87c4114e6c4d9d55587af1a076a3ae6dd))
* **config:** accept endpoint device types and ieee80211 interfaces ([98a885f](https://github.com/MustardSeedNetworks/niac-go/commit/98a885f7263aa6371dcad7f8b675f7beb0ab315e))
* **daemon,cli:** run concurrent trunk-VLAN sessions ([82461f2](https://github.com/MustardSeedNetworks/niac-go/commit/82461f2b75e9ae8873cdbdeb733e90447485bded))
* **daemon:** add trunk VLAN capture and replay primitives ([e936678](https://github.com/MustardSeedNetworks/niac-go/commit/e936678eb789ececd568e680e924bb3ef17fa0f2))
* **daemon:** persist and recover every active session ([3dcf788](https://github.com/MustardSeedNetworks/niac-go/commit/3dcf78801b07493e60c1c9f1e4be0a4c7d502582))
* **daemon:** track concurrent simulations in a session registry ([2021b74](https://github.com/MustardSeedNetworks/niac-go/commit/2021b74979013c45b4ca5db6aeec934c3ac5a538))
* **fabric:** add trunk attachment mode with an allowed-VLAN set ([91353b1](https://github.com/MustardSeedNetworks/niac-go/commit/91353b168487b9ea511ad9982ea9d4b97d39e1e3))
* **lab:** add a one-command Link-Live acceptance loop per pack ([05f0a09](https://github.com/MustardSeedNetworks/niac-go/commit/05f0a0940defd94780467b495fdeddbfdcd24a9e))
* **linklive-acceptance:** select the latest ready discovery by unit ([9964380](https://github.com/MustardSeedNetworks/niac-go/commit/9964380c935d5bcbddc226449c9750bfcb3415fe))
* **linklive:** compare authored interfaces against discovered telemetry ([99b7bd1](https://github.com/MustardSeedNetworks/niac-go/commit/99b7bd1d3f9cc06354a926a73b051a38334b8b38))
* **linklive:** refresh the access token when Link-Live returns 426 ([6868a8a](https://github.com/MustardSeedNetworks/niac-go/commit/6868a8a9824a250e938ff5c838e95aea3a4159e3))
* **protocols:** confine trunk traffic to the bound physical VLAN ([498c149](https://github.com/MustardSeedNetworks/niac-go/commit/498c149630c174ed3bad884823f79ce5ad36dd4e))
* **scenario:** give AP radios real identity and retier the scenario packs ([12566d0](https://github.com/MustardSeedNetworks/niac-go/commit/12566d00b2af34f792a6b55579ebc4934d41999e))
* **snmp:** publish ifType 71 for ieee80211 interfaces ([51c6225](https://github.com/MustardSeedNetworks/niac-go/commit/51c6225c0eba0e421348a4547ac8b746b80d6070))
* **ui:** offer trunk attachment and a session ID at preflight ([d8197e4](https://github.com/MustardSeedNetworks/niac-go/commit/d8197e420a3f3d3b84812809b7c7f590fd8028fe))
* **ui:** scope the live packet stream to the running session ([bd17bdc](https://github.com/MustardSeedNetworks/niac-go/commit/bd17bdc469a398f790bf426c1ae4f2be8fc66449))
* **ui:** separate presentation packs from the scale workload ([73e2003](https://github.com/MustardSeedNetworks/niac-go/commit/73e2003fa050ff503a854734bd782d38c01032a1))
* **ui:** show and control concurrent scenario sessions ([b0642c8](https://github.com/MustardSeedNetworks/niac-go/commit/b0642c8e1996a5e45557f35ab180e994dd21a6b6))


### Bug Fixes

* **i18n:** allow-list Enterprise in the enterprise-scale pack name ([8332701](https://github.com/MustardSeedNetworks/niac-go/commit/833270101976589744cb05138b2ffb67e440c6fc))
* **i18n:** restore the extractor's key order in the en page catalog ([727bd94](https://github.com/MustardSeedNetworks/niac-go/commit/727bd944dcd9db4adc9b825e9b84760f988cce30))
* **ui:** send the camel-case wire contract for simulation requests ([07853ff](https://github.com/MustardSeedNetworks/niac-go/commit/07853ff377f849749e1b1d9f1a715fc8ca981ec4))


### Code Refactoring

* **protocols,capture,replay:** depend on transport interfaces ([36bca82](https://github.com/MustardSeedNetworks/niac-go/commit/36bca82a7f31996928be98d6be8b3514fb751079))


### Documentation

* add 2026-08 NIAC architecture and program planning docs ([469895d](https://github.com/MustardSeedNetworks/niac-go/commit/469895da42d86a21fa9d8abf0321bf3727954a03))
* correct the scenario pack list in the REST reference ([126d60c](https://github.com/MustardSeedNetworks/niac-go/commit/126d60c68a9ee22239bb573380f69a2ac2e82af6))
* sequence all scenario-shape work into M4 ([13abe33](https://github.com/MustardSeedNetworks/niac-go/commit/13abe334d9b0f96f569e7b8cf66e3f73ad39da98))


### Tests

* **api:** cover session selection and SSE scoping ([dcd549d](https://github.com/MustardSeedNetworks/niac-go/commit/dcd549d5926af08dfeb8200a014499719854f0db))
* **api:** guard the scenario config size ceiling and pack count ([db465f5](https://github.com/MustardSeedNetworks/niac-go/commit/db465f593903bf42b2018e57ac012b3a52d1f6dd))
* **e2e:** report the response body when a daemon start assertion fails ([ec552d4](https://github.com/MustardSeedNetworks/niac-go/commit/ec552d4bce0446e63d78afc131b86c143040dab5))


### Miscellaneous

* **deps-dev:** bump fast-uri ([#1185](https://github.com/MustardSeedNetworks/niac-go/issues/1185)) ([d4163f1](https://github.com/MustardSeedNetworks/niac-go/commit/d4163f1af3a87bb7a2322fd447ba06c4693f4d2b))
* **ui:** bump brace-expansion to 5.0.9 ([50db5ad](https://github.com/MustardSeedNetworks/niac-go/commit/50db5ad483b6445621b48f6aba0ed13269c14233))

## [0.94.26](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.25...v0.94.26) (2026-07-30)


### Bug Fixes

* align generated topology with Link-Live ([#1183](https://github.com/MustardSeedNetworks/niac-go/issues/1183)) ([d453341](https://github.com/MustardSeedNetworks/niac-go/commit/d45334182fdd2d4eb8e83dffdb984272850b8f79))

## [0.94.25](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.24...v0.94.25) (2026-07-30)


### Documentation

* sync dependency metadata ([#1179](https://github.com/MustardSeedNetworks/niac-go/issues/1179)) ([144492e](https://github.com/MustardSeedNetworks/niac-go/commit/144492e039d7fa59128763bc25116bd094a18555))


### Tests

* **e2e:** replace weak page assertions ([#1181](https://github.com/MustardSeedNetworks/niac-go/issues/1181)) ([487929a](https://github.com/MustardSeedNetworks/niac-go/commit/487929aee23e60515e98a006678ba48acd2d3647))

## [0.94.24](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.23...v0.94.24) (2026-07-30)


### Bug Fixes

* complete Phase 6 defect hardening ([#1177](https://github.com/MustardSeedNetworks/niac-go/issues/1177)) ([3848e8e](https://github.com/MustardSeedNetworks/niac-go/commit/3848e8e33bdb51bb1b431719f22d910798097a7e))

## [0.94.23](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.22...v0.94.23) (2026-07-30)


### Features

* add fleet generation to scenario wizard ([#1159](https://github.com/MustardSeedNetworks/niac-go/issues/1159)) ([f334cab](https://github.com/MustardSeedNetworks/niac-go/commit/f334cab05fb725a518bb1872add305d5af231f17))
* add revision-safe draft topology mutations ([#1160](https://github.com/MustardSeedNetworks/niac-go/issues/1160)) ([b298a6a](https://github.com/MustardSeedNetworks/niac-go/commit/b298a6a1b5f88f668fd10b7728a71dcff8a62094))
* add revisioned scenario draft storage ([#1154](https://github.com/MustardSeedNetworks/niac-go/issues/1154)) ([8a88165](https://github.com/MustardSeedNetworks/niac-go/commit/8a88165bb282bc7a24f0223a30f83f8c754cebbe))
* add saved behavior timelines ([#1163](https://github.com/MustardSeedNetworks/niac-go/issues/1163)) ([072af57](https://github.com/MustardSeedNetworks/niac-go/commit/072af571cdf1de3f6476a3d8a8bf17937305b2ee))
* add versioned scenario packs ([#1165](https://github.com/MustardSeedNetworks/niac-go/issues/1165)) ([b9c9126](https://github.com/MustardSeedNetworks/niac-go/commit/b9c91267020eb93c8d4a47660f8111e721aaba30))
* add visual draft topology composer ([#1161](https://github.com/MustardSeedNetworks/niac-go/issues/1161)) ([37f78a7](https://github.com/MustardSeedNetworks/niac-go/commit/37f78a7b2082ead4d46f89291b6f5154c6970ac8))
* add walk capture profile review ([#1162](https://github.com/MustardSeedNetworks/niac-go/issues/1162)) ([131a886](https://github.com/MustardSeedNetworks/niac-go/commit/131a8862dcafabbb6521f7b40c31a12e57e028a3))
* expose protected scenario draft API ([#1155](https://github.com/MustardSeedNetworks/niac-go/issues/1155)) ([68a8071](https://github.com/MustardSeedNetworks/niac-go/commit/68a807164ed979a593c895872457f9b3f42f9a89))
* generate deterministic scenario fleets ([#1158](https://github.com/MustardSeedNetworks/niac-go/issues/1158)) ([2124508](https://github.com/MustardSeedNetworks/niac-go/commit/2124508bd8ae8860c37c43e1ab3ddc2284cbc8a6))
* make simulation wizard draft-first ([#1156](https://github.com/MustardSeedNetworks/niac-go/issues/1156)) ([1eb8842](https://github.com/MustardSeedNetworks/niac-go/commit/1eb88424e28d6a62dd7c7a1bb74e234ec9fddbce))


### Performance Improvements

* cache deterministic OUI allocation ([#1157](https://github.com/MustardSeedNetworks/niac-go/issues/1157)) ([a6d5f2d](https://github.com/MustardSeedNetworks/niac-go/commit/a6d5f2d2d5777d43924cc762f322a2081eed0136))


### Documentation

* plan customer scenario authoring ([#1150](https://github.com/MustardSeedNetworks/niac-go/issues/1150)) ([b3310b8](https://github.com/MustardSeedNetworks/niac-go/commit/b3310b814c141c21afbd9adf0d0fe67de190d770))

## [0.94.22](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.21...v0.94.22) (2026-07-28)


### Bug Fixes

* **discovery:** render complete multisite topology in Link-Live ([#1148](https://github.com/MustardSeedNetworks/niac-go/issues/1148)) ([e375361](https://github.com/MustardSeedNetworks/niac-go/commit/e375361b3769397713240bc7839498dc922da26d))

## [0.94.21](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.20...v0.94.21) (2026-07-26)


### Bug Fixes

* **snmp:** preserve discovery device roles ([#1146](https://github.com/MustardSeedNetworks/niac-go/issues/1146)) ([be443f6](https://github.com/MustardSeedNetworks/niac-go/commit/be443f6cb2f5ded1ee36371de6c24f155a65076f))

## [0.94.20](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.19...v0.94.20) (2026-07-26)


### Bug Fixes

* **snmp:** correlate routed clients in discovery ([#1142](https://github.com/MustardSeedNetworks/niac-go/issues/1142)) ([af08071](https://github.com/MustardSeedNetworks/niac-go/commit/af08071fe0b4df3b6417378087cd14374cd9af33))

## [0.94.19](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.18...v0.94.19) (2026-07-25)


### Bug Fixes

* improve discovery topology fidelity ([#1139](https://github.com/MustardSeedNetworks/niac-go/issues/1139)) ([a2feb7d](https://github.com/MustardSeedNetworks/niac-go/commit/a2feb7d5630ed9d6c0704fe53fed176da6321b7d))

## [0.94.18](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.17...v0.94.18) (2026-07-25)


### Bug Fixes

* harden Npcap SDK release dependency ([#1137](https://github.com/MustardSeedNetworks/niac-go/issues/1137)) ([68d5875](https://github.com/MustardSeedNetworks/niac-go/commit/68d587514536e9406eb2d3fb38382c79d0c9686f))

## [0.94.17](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.16...v0.94.17) (2026-07-25)


### Features

* **snmp:** simulate realistic interface telemetry ([#1134](https://github.com/MustardSeedNetworks/niac-go/issues/1134)) ([77926ef](https://github.com/MustardSeedNetworks/niac-go/commit/77926eff92d07650459ead41111334b869271425))

## [0.94.16](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.15...v0.94.16) (2026-07-25)


### Bug Fixes

* **snmp:** merge authored interfaces into synthesized MIB ([#1130](https://github.com/MustardSeedNetworks/niac-go/issues/1130)) ([4ea8956](https://github.com/MustardSeedNetworks/niac-go/commit/4ea89568cfef2bf22ab9e27579ffaa40438fe249))

## [0.94.15](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.14...v0.94.15) (2026-07-25)


### Bug Fixes

* **snmp:** preserve authored physical identity ([#1128](https://github.com/MustardSeedNetworks/niac-go/issues/1128)) ([21b370d](https://github.com/MustardSeedNetworks/niac-go/commit/21b370d72cafd89c66fff345b38c72222a968611)), closes [#1127](https://github.com/MustardSeedNetworks/niac-go/issues/1127)

## [0.94.14](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.13...v0.94.14) (2026-07-25)


### Bug Fixes

* **api:** enforce device limits on config generation ([#1114](https://github.com/MustardSeedNetworks/niac-go/issues/1114)) ([282beba](https://github.com/MustardSeedNetworks/niac-go/commit/282beba10a6043e7cf94e12d4575b302d8421107))
* **api:** project live simulation topology ([#1102](https://github.com/MustardSeedNetworks/niac-go/issues/1102)) ([117dac8](https://github.com/MustardSeedNetworks/niac-go/commit/117dac84b89119962715e80c68e58c493ea37115))
* **api:** publish authoritative stats stream ([#1111](https://github.com/MustardSeedNetworks/niac-go/issues/1111)) ([e5aefc4](https://github.com/MustardSeedNetworks/niac-go/commit/e5aefc4e566c16699facd238c180b18ae1f52db5))
* **auth:** secure browser API sessions ([#1090](https://github.com/MustardSeedNetworks/niac-go/issues/1090)) ([60d431e](https://github.com/MustardSeedNetworks/niac-go/commit/60d431e087c35e7053ec0ea53cd89f9ad764ba2c))
* **catalog:** enforce reproducible semantic sync ([#1107](https://github.com/MustardSeedNetworks/niac-go/issues/1107)) ([3eed7ad](https://github.com/MustardSeedNetworks/niac-go/commit/3eed7addd7569bd2ba66615188e07ae679eae6b2))
* **ci:** stop grading private UI as crawlable ([#1122](https://github.com/MustardSeedNetworks/niac-go/issues/1122)) ([5b443cf](https://github.com/MustardSeedNetworks/niac-go/commit/5b443cf86578065848534a4a56cf2914b4deee9c))
* **config:** reject duplicate segment tags ([#1093](https://github.com/MustardSeedNetworks/niac-go/issues/1093)) ([1916d87](https://github.com/MustardSeedNetworks/niac-go/commit/1916d8702c1b2f7651afe0dfc699fda6725f323f))
* **config:** resolve segment references at load time ([#1095](https://github.com/MustardSeedNetworks/niac-go/issues/1095)) ([50fcaed](https://github.com/MustardSeedNetworks/niac-go/commit/50fcaed2e0d5a3a352fa486ca9e57566c26debcd))
* **daemon:** recover active simulation after restart ([#1106](https://github.com/MustardSeedNetworks/niac-go/issues/1106)) ([8deada0](https://github.com/MustardSeedNetworks/niac-go/commit/8deada022b498307b19d66a1afd56090ceb12e44))
* **daemon:** recover from capture loop exit ([#1113](https://github.com/MustardSeedNetworks/niac-go/issues/1113)) ([f95a4d7](https://github.com/MustardSeedNetworks/niac-go/commit/f95a4d7be7645de96d155054d7631def78405c5f))
* **daemon:** replace simulations transactionally ([#1100](https://github.com/MustardSeedNetworks/niac-go/issues/1100)) ([f90e89b](https://github.com/MustardSeedNetworks/niac-go/commit/f90e89b853317ca20347e431a579d9e7c2a1145a))
* **daemon:** validate interfaces during preflight ([#1096](https://github.com/MustardSeedNetworks/niac-go/issues/1096)) ([497d635](https://github.com/MustardSeedNetworks/niac-go/commit/497d63573b6322c65a2bc4772664428d720a458a))
* **deps:** update foundation to v0.2.1 ([#1086](https://github.com/MustardSeedNetworks/niac-go/issues/1086)) ([694223b](https://github.com/MustardSeedNetworks/niac-go/commit/694223bc0e6fadbe7a3b41e7f626e6619d0541ad))
* **fabric:** account TTL expiry as a drop ([#1094](https://github.com/MustardSeedNetworks/niac-go/issues/1094)) ([ba7a5f8](https://github.com/MustardSeedNetworks/niac-go/commit/ba7a5f8869f208741c242c3b537a33a0f3506297))
* **fabric:** validate DHCP leases and options ([#1097](https://github.com/MustardSeedNetworks/niac-go/issues/1097)) ([965c17f](https://github.com/MustardSeedNetworks/niac-go/commit/965c17fefa7733f0821432145618ab25402033c9))
* **fabric:** validate live static route next hops ([#1092](https://github.com/MustardSeedNetworks/niac-go/issues/1092)) ([08d4e5d](https://github.com/MustardSeedNetworks/niac-go/commit/08d4e5d34b03108273d78b0595e3c765d8f87fe5))
* **i18n:** refresh runtime catalog extraction ([#1099](https://github.com/MustardSeedNetworks/niac-go/issues/1099)) ([50e0e87](https://github.com/MustardSeedNetworks/niac-go/commit/50e0e87c93764592568f29ac17ce7a27ed6a1094))
* **protocols:** bound UDP proxy concurrency ([#1088](https://github.com/MustardSeedNetworks/niac-go/issues/1088)) ([56078ce](https://github.com/MustardSeedNetworks/niac-go/commit/56078ce220c086ba0682f569095e69efca343424))
* **protocols:** confine routed discovery egress ([#1124](https://github.com/MustardSeedNetworks/niac-go/issues/1124)) ([26d71fa](https://github.com/MustardSeedNetworks/niac-go/commit/26d71fa542312608ed101dc54b60b9fefd641d7a))
* **protocols:** enforce single-use stack lifecycle ([#1105](https://github.com/MustardSeedNetworks/niac-go/issues/1105)) ([ee1ac0b](https://github.com/MustardSeedNetworks/niac-go/commit/ee1ac0b5de8ba1d5f47ee1f9119539549c866256))
* **protocols:** expire idle SSH sessions consistently ([#1112](https://github.com/MustardSeedNetworks/niac-go/issues/1112)) ([94d98ea](https://github.com/MustardSeedNetworks/niac-go/commit/94d98ea7295f58bd2d22120101d0a96c96c53b2b))
* **protocols:** route notifications through fabric ([#1101](https://github.com/MustardSeedNetworks/niac-go/issues/1101)) ([89e4317](https://github.com/MustardSeedNetworks/niac-go/commit/89e43172793ef238a639b5defa7544d9cfe68335))
* **protocols:** validate routed IPv4 ingress ([#1104](https://github.com/MustardSeedNetworks/niac-go/issues/1104)) ([6b466ba](https://github.com/MustardSeedNetworks/niac-go/commit/6b466bae443dbb8b8eca1465ac15e422c97d9e27))
* **snmp:** advertise authored CDP peer addresses ([#1126](https://github.com/MustardSeedNetworks/niac-go/issues/1126)) ([6d704df](https://github.com/MustardSeedNetworks/niac-go/commit/6d704df71e99ac6ab441edc99d55135caa8f2ee9))
* **snmp:** project runtime listener tables ([#1103](https://github.com/MustardSeedNetworks/niac-go/issues/1103)) ([5cb1c0f](https://github.com/MustardSeedNetworks/niac-go/commit/5cb1c0f33d9dba1596109d6178171580b31212a1))
* **ui:** consume packet SSE envelope ([#1108](https://github.com/MustardSeedNetworks/niac-go/issues/1108)) ([6e5f273](https://github.com/MustardSeedNetworks/niac-go/commit/6e5f27325f907e22e3159064b93afb613ec74350))
* **ui:** keep offline PCAP analysis accessible ([#1110](https://github.com/MustardSeedNetworks/niac-go/issues/1110)) ([8e12c02](https://github.com/MustardSeedNetworks/niac-go/commit/8e12c020bbbb1983fe1d1482abfa015bfecc77b6))
* **ui:** preflight runtime simulation starts ([#1098](https://github.com/MustardSeedNetworks/niac-go/issues/1098)) ([d04c3f3](https://github.com/MustardSeedNetworks/niac-go/commit/d04c3f352a9b56c6ef3ef16322de9bad67847fff))
* **ui:** resolve page metadata interpolation ([#1120](https://github.com/MustardSeedNetworks/niac-go/issues/1120)) ([084de53](https://github.com/MustardSeedNetworks/niac-go/commit/084de535321471371d8283b9df6a82ffcdd3bf95))


### Documentation

* **plan:** record stage two completion ([#1091](https://github.com/MustardSeedNetworks/niac-go/issues/1091)) ([78e6e55](https://github.com/MustardSeedNetworks/niac-go/commit/78e6e553a2512a5a7c9e7bc624640963b963f8f0))


### Tests

* **web:** enforce first-class browser matrix ([#1109](https://github.com/MustardSeedNetworks/niac-go/issues/1109)) ([a70385d](https://github.com/MustardSeedNetworks/niac-go/commit/a70385dc1687d0f5964cbb391146010dacfd7146))


### Miscellaneous

* **i18n:** migrate extraction to maintained cli ([#1089](https://github.com/MustardSeedNetworks/niac-go/issues/1089)) ([28587c2](https://github.com/MustardSeedNetworks/niac-go/commit/28587c2f8fef73a112427b3ff5f4d0b316407778))
* reconcile pre-1.0 closeout plans ([#1116](https://github.com/MustardSeedNetworks/niac-go/issues/1116)) ([773679e](https://github.com/MustardSeedNetworks/niac-go/commit/773679e9a6a7e3beb6ebfa1a094810189894c442))

## [0.94.13](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.12...v0.94.13) (2026-07-23)


### Bug Fixes

* **release:** keep content handoff outside checkout ([#1084](https://github.com/MustardSeedNetworks/niac-go/issues/1084)) ([83f888a](https://github.com/MustardSeedNetworks/niac-go/commit/83f888a8e71b30998608739b5cc5a8ca90530991))

## [0.94.12](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.11...v0.94.12) (2026-07-23)


### Bug Fixes

* **config:** confine nested segment configurations ([#1071](https://github.com/MustardSeedNetworks/niac-go/issues/1071)) ([e8c9194](https://github.com/MustardSeedNetworks/niac-go/commit/e8c91940f43c9415086482b1bafe13e09f560798))
* **release:** cover content packages with integrity metadata ([#1083](https://github.com/MustardSeedNetworks/niac-go/issues/1083)) ([eb4bd47](https://github.com/MustardSeedNetworks/niac-go/commit/eb4bd47863da7488e23bc5204ef93b5b407dfdd5))
* **tooling:** fail pre-commit checks closed ([#1067](https://github.com/MustardSeedNetworks/niac-go/issues/1067)) ([eb41e19](https://github.com/MustardSeedNetworks/niac-go/commit/eb41e196be34f4c818ad6acb86b6df2b5f46b494))


### Documentation

* add NIAC master closeout plan ([#1064](https://github.com/MustardSeedNetworks/niac-go/issues/1064)) ([cd059b2](https://github.com/MustardSeedNetworks/niac-go/commit/cd059b2d4e58f7e3679006c4d9b36573bc8fdb39))
* advance Stage 0 ledger ([#1070](https://github.com/MustardSeedNetworks/niac-go/issues/1070)) ([1864dc9](https://github.com/MustardSeedNetworks/niac-go/commit/1864dc968c1ac5155aed391d24b38317a82e4c46))
* complete Stage 0 defect reconciliation ([#1082](https://github.com/MustardSeedNetworks/niac-go/issues/1082)) ([b0e1e18](https://github.com/MustardSeedNetworks/niac-go/commit/b0e1e18aca3184dca03c27bd21d94116cbed8080))
* reconcile remaining remediation issues ([#1074](https://github.com/MustardSeedNetworks/niac-go/issues/1074)) ([ee44d48](https://github.com/MustardSeedNetworks/niac-go/commit/ee44d48c06e42072eee7a168ee3666d6b948b293))
* record nested containment delivery ([#1072](https://github.com/MustardSeedNetworks/niac-go/issues/1072)) ([c83c4ca](https://github.com/MustardSeedNetworks/niac-go/commit/c83c4ca27a87186da7345e22af999d3aab63cc35))
* record Stage 2 security reproductions ([#1073](https://github.com/MustardSeedNetworks/niac-go/issues/1073)) ([16ac84b](https://github.com/MustardSeedNetworks/niac-go/commit/16ac84b3119de7c765ecc6e2da2c15c9c6875976))

## [0.94.11](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.10...v0.94.11) (2026-07-23)


### Bug Fixes

* **api:** enforce HTTPS-only listeners ([#1063](https://github.com/MustardSeedNetworks/niac-go/issues/1063)) ([24dda89](https://github.com/MustardSeedNetworks/niac-go/commit/24dda89dedb2ecccda84a290758ca0010a56e0c7))


### Documentation

* retire stale pre-1.0 claims ([#1065](https://github.com/MustardSeedNetworks/niac-go/issues/1065)) ([90ad10b](https://github.com/MustardSeedNetworks/niac-go/commit/90ad10b90e7f956061fb534ec68494752361688a))

## [0.94.10](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.9...v0.94.10) (2026-07-23)


### Features

* **faults:** make interface faults observable ([#1059](https://github.com/MustardSeedNetworks/niac-go/issues/1059)) ([bb5493f](https://github.com/MustardSeedNetworks/niac-go/commit/bb5493f5bc893000e86e614dc77e1585c3157ffb))


### Bug Fixes

* **license:** pin Free tier device contract ([#1062](https://github.com/MustardSeedNetworks/niac-go/issues/1062)) ([a4291a7](https://github.com/MustardSeedNetworks/niac-go/commit/a4291a7099b38796d96396e07ef5d8c6c9ca4100))


### Documentation

* expand v0.94.9 remediation plan ([#1060](https://github.com/MustardSeedNetworks/niac-go/issues/1060)) ([5babd60](https://github.com/MustardSeedNetworks/niac-go/commit/5babd600e4d812c9bf45e5a00d7d16ebd0775278))

## [0.94.9](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.8...v0.94.9) (2026-07-23)


### Documentation

* plan post-release remediation ([#1054](https://github.com/MustardSeedNetworks/niac-go/issues/1054)) ([57a5348](https://github.com/MustardSeedNetworks/niac-go/commit/57a53481193f4b4fe9850e2c8058c5ebc84557fc))


### Miscellaneous

* **deps:** refresh current dependency metadata ([#1058](https://github.com/MustardSeedNetworks/niac-go/issues/1058)) ([fdd5797](https://github.com/MustardSeedNetworks/niac-go/commit/fdd5797b121a2110c9cc54b182d667c23cd8ef5a))

## [0.94.8](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.7...v0.94.8) (2026-07-23)


### Features

* add routed lab observability ([#1031](https://github.com/MustardSeedNetworks/niac-go/issues/1031)) ([4e5202b](https://github.com/MustardSeedNetworks/niac-go/commit/4e5202ba91ec61e8e64240253e976ed732fc0ca0))
* add stateful device CLI and packet-backed SSH ([#1028](https://github.com/MustardSeedNetworks/niac-go/issues/1028)) ([565bacd](https://github.com/MustardSeedNetworks/niac-go/commit/565bacd0f87ade17eb6ff15c814debd41cd3f98b))


### Bug Fixes

* **api:** declare template-use license gate ([#1023](https://github.com/MustardSeedNetworks/niac-go/issues/1023)) ([edfcd83](https://github.com/MustardSeedNetworks/niac-go/commit/edfcd83d0de6c134af854c2a712394c8cd6fdd9e))
* **release:** make manual dispatch snapshot-only ([#1027](https://github.com/MustardSeedNetworks/niac-go/issues/1027)) ([bd91a9f](https://github.com/MustardSeedNetworks/niac-go/commit/bd91a9fefad2fa131ebb33b3de415de556815c52))


### Documentation

* define pre-1.0 stabilization contract ([#1025](https://github.com/MustardSeedNetworks/niac-go/issues/1025)) ([fac8229](https://github.com/MustardSeedNetworks/niac-go/commit/fac82292a16ede00bbb61c8338db838d72c4be99))


### Miscellaneous

* align release CI toolchain ([#1026](https://github.com/MustardSeedNetworks/niac-go/issues/1026)) ([ebe050a](https://github.com/MustardSeedNetworks/niac-go/commit/ebe050a0c0c14eebd69fc0c004834639870b1d91))
* **deps:** refresh release and build tooling ([#1050](https://github.com/MustardSeedNetworks/niac-go/issues/1050)) ([d448016](https://github.com/MustardSeedNetworks/niac-go/commit/d448016cb7eac61e8b4a42a8ff8e29d893809aba))

## [0.94.7](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.6...v0.94.7) (2026-07-22)


### Features

* expose SNMP parity overlays in device editor ([#1020](https://github.com/MustardSeedNetworks/niac-go/issues/1020)) ([0824653](https://github.com/MustardSeedNetworks/niac-go/commit/0824653953262bdac9f573f190eadd369d4b6553))

## [0.94.6](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.5...v0.94.6) (2026-07-21)


### Features

* complete CyberScope routed MIB-II telemetry ([#1017](https://github.com/MustardSeedNetworks/niac-go/issues/1017)) ([f9b4298](https://github.com/MustardSeedNetworks/niac-go/commit/f9b42983aa1b2678970047dce9a5436d321bee49))
* **replay:** add bounded loop-count (--loop=N) ([#999](https://github.com/MustardSeedNetworks/niac-go/issues/999)) ([de57260](https://github.com/MustardSeedNetworks/niac-go/commit/de5726027219b02303ffe855931ece93bc4fa2c3))
* **replay:** add topspeed / pps / Mbps-cap rate modes ([#998](https://github.com/MustardSeedNetworks/niac-go/issues/998)) ([b37e2e5](https://github.com/MustardSeedNetworks/niac-go/commit/b37e2e54ce716cccc9411ba2b99a9d055be283a8))
* **replay:** apply a BPF filter on replay (selective subset) ([#1000](https://github.com/MustardSeedNetworks/niac-go/issues/1000)) ([8bb6e7a](https://github.com/MustardSeedNetworks/niac-go/commit/8bb6e7a1d4b33e3f9efad58ad806ad106423fd0d))
* **replay:** expose rate/loop/filter controls in the UI ([#1001](https://github.com/MustardSeedNetworks/niac-go/issues/1001)) ([e30c67a](https://github.com/MustardSeedNetworks/niac-go/commit/e30c67a2bd159c74792c35e07847df0ee52d6af6))
* **replay:** localize the whole ReplayControlPanel ([#1002](https://github.com/MustardSeedNetworks/niac-go/issues/1002)) ([49b1d5a](https://github.com/MustardSeedNetworks/niac-go/commit/49b1d5a139c2a0c683740c464f803a878a39d700))
* **replay:** stream pcap replay instead of materializing the whole file ([#997](https://github.com/MustardSeedNetworks/niac-go/issues/997)) ([2241cf2](https://github.com/MustardSeedNetworks/niac-go/commit/2241cf2f033c0fb9d317a3b8f357a6e2bd638bbe))


### Bug Fixes

* **capture:** open replay pcap via os.Root, read via pure-Go pcapgo ([#987](https://github.com/MustardSeedNetworks/niac-go/issues/987)) ([1c38205](https://github.com/MustardSeedNetworks/niac-go/commit/1c3820538e824bc13cd9304b8dd0b3b9f1593d12))
* **license:** remove BGP/OSPF/traffic_shaping vaporware surface ([#1011](https://github.com/MustardSeedNetworks/niac-go/issues/1011)) ([08bce6c](https://github.com/MustardSeedNetworks/niac-go/commit/08bce6ceb9f17143a6763e2fe583ab8cdb0002b9))
* **replay:** anchor pcap os.Root at the validated allowed dir ([#993](https://github.com/MustardSeedNetworks/niac-go/issues/993)) ([e288cf0](https://github.com/MustardSeedNetworks/niac-go/commit/e288cf0f65fcc179de385be7036c8905f23358f0)), closes [#986](https://github.com/MustardSeedNetworks/niac-go/issues/986)


### Code Refactoring

* **license:** consume shared foundation module for license + csrf ([#1005](https://github.com/MustardSeedNetworks/niac-go/issues/1005)) ([4a117eb](https://github.com/MustardSeedNetworks/niac-go/commit/4a117eb40138b62c24300954a5c8947d0080d7fe))


### Continuous Integration

* **license-check:** consume the fleet-shared reusable workflow ([#1007](https://github.com/MustardSeedNetworks/niac-go/issues/1007)) ([d20046b](https://github.com/MustardSeedNetworks/niac-go/commit/d20046b0912b9c49649a3d165276fc39843ece25))
* **license-check:** ignore first-party foundation module ([#1006](https://github.com/MustardSeedNetworks/niac-go/issues/1006)) ([35640bf](https://github.com/MustardSeedNetworks/niac-go/commit/35640bfebb3f2628440159deb732e15493ad6a4b))
* pin fleet-shared reusable workflows to a tagged SHA ([#1010](https://github.com/MustardSeedNetworks/niac-go/issues/1010)) ([1420659](https://github.com/MustardSeedNetworks/niac-go/commit/142065928a9f76014146e07f37aad1396bfaea67))
* **semgrep:** consume the fleet-shared reusable Semgrep workflow ([#1008](https://github.com/MustardSeedNetworks/niac-go/issues/1008)) ([40d4435](https://github.com/MustardSeedNetworks/niac-go/commit/40d443557d833006da6b962ad961026e8ad8db3f))


### Miscellaneous

* delete dead subsystems (simulator, mibdb, ipc server, snmp traps) ([#1012](https://github.com/MustardSeedNetworks/niac-go/issues/1012)) ([4020ff5](https://github.com/MustardSeedNetworks/niac-go/commit/4020ff5f4f444fa4aa087664308d88fc0254f733))
* onboard Renovate via shared org preset ([#1003](https://github.com/MustardSeedNetworks/niac-go/issues/1003)) ([f0b39cc](https://github.com/MustardSeedNetworks/niac-go/commit/f0b39ccd3229882e484b7c7cb5cd259977624808))
* **ui:** drop unused @tanstack/react-query dep ([#992](https://github.com/MustardSeedNetworks/niac-go/issues/992)) ([8812969](https://github.com/MustardSeedNetworks/niac-go/commit/8812969aad175caf6fe17895cf3810c150d51dee))
* **ui:** drop unused babel-plugin-react-compiler devDep ([#989](https://github.com/MustardSeedNetworks/niac-go/issues/989)) ([49da1e0](https://github.com/MustardSeedNetworks/niac-go/commit/49da1e0d63dc8e45d8416d91a36ca39e6f415f28))

## [0.94.5](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.4...v0.94.5) (2026-07-09)


### Bug Fixes

* **content:** enforce bundle extraction containment via os.Root ([#985](https://github.com/MustardSeedNetworks/niac-go/issues/985)) ([0665243](https://github.com/MustardSeedNetworks/niac-go/commit/0665243f7a8daaca101dadb279e854cd1a98345d))


### Code Refactoring

* use min/max builtins and range-over-int (D2) ([#982](https://github.com/MustardSeedNetworks/niac-go/issues/982)) ([568d6ea](https://github.com/MustardSeedNetworks/niac-go/commit/568d6ea41902d5a865fd96651caa7232350f34af))
* use slices.ContainsFunc for membership checks (D1) ([#980](https://github.com/MustardSeedNetworks/niac-go/issues/980)) ([e094fde](https://github.com/MustardSeedNetworks/niac-go/commit/e094fded9bcfbe41bc8a1e94e690d92e6c7972db))
* use sync.OnceValues and maps.Keys/slices.Sorted (D3+D4) ([#983](https://github.com/MustardSeedNetworks/niac-go/issues/983)) ([fa63df6](https://github.com/MustardSeedNetworks/niac-go/commit/fa63df660b098f68d296173f59260aca086c2312))


### Miscellaneous

* **deps:** bump to latest (frontend patches + Go x/ minor) ([#978](https://github.com/MustardSeedNetworks/niac-go/issues/978)) ([ad0f05e](https://github.com/MustardSeedNetworks/niac-go/commit/ad0f05eee2ffdb04e2ada86322bc42a52a652989))

## [0.94.4](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.3...v0.94.4) (2026-07-08)


### Features

* **release:** build Windows natively with CGO + Npcap SDK ([#976](https://github.com/MustardSeedNetworks/niac-go/issues/976)) ([7258170](https://github.com/MustardSeedNetworks/niac-go/commit/72581708c50e9622fdfce24beb97abfcf44f1639))

## [0.94.3](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.2...v0.94.3) (2026-07-08)


### Bug Fixes

* **release:** gitignore corpus checkout + writable daemon cert dir ([#974](https://github.com/MustardSeedNetworks/niac-go/issues/974)) ([1cf0280](https://github.com/MustardSeedNetworks/niac-go/commit/1cf02802c4906dc84f67b46dad7b3f6c50c174c4))

## [0.94.2](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.1...v0.94.2) (2026-07-08)


### Bug Fixes

* **release:** force bash on container SBOM/bundle steps ([#968](https://github.com/MustardSeedNetworks/niac-go/issues/968)) ([f331398](https://github.com/MustardSeedNetworks/niac-go/commit/f331398e1c592d45843bcd00c0ddc141fc80bce7))
* **security:** bump Go 1.26.4 -&gt; 1.26.5 for GO-2026-4970 ([#970](https://github.com/MustardSeedNetworks/niac-go/issues/970)) ([a883bb2](https://github.com/MustardSeedNetworks/niac-go/commit/a883bb22a875b580615859ec1ca0bde159aae414))


### Continuous Integration

* **lint:** exclude SA5011 in tests under Go 1.26.5 tooling lag ([#972](https://github.com/MustardSeedNetworks/niac-go/issues/972)) ([d2bcd1c](https://github.com/MustardSeedNetworks/niac-go/commit/d2bcd1cefaedcaa35c5953ef5f73bcc477363bf1))
* **release:** use msn-ci-bot App token for release-please ([#969](https://github.com/MustardSeedNetworks/niac-go/issues/969)) ([d02b216](https://github.com/MustardSeedNetworks/niac-go/commit/d02b216ff1ad5fc9793c4a4a52f310dea2200136))

## [0.94.1](https://github.com/MustardSeedNetworks/niac-go/compare/v0.94.0...v0.94.1) (2026-07-08)


### Features

* add SNMP walk analyzer and multi-VLAN segments views ([#906](https://github.com/MustardSeedNetworks/niac-go/issues/906)) ([ca39928](https://github.com/MustardSeedNetworks/niac-go/commit/ca39928f14bf4aa9f1a1e4d3c38f4cbf23f9e9d0))
* **api:** batch device delete in one request with per-hostname results ([#948](https://github.com/MustardSeedNetworks/niac-go/issues/948)) ([bfa2b43](https://github.com/MustardSeedNetworks/niac-go/commit/bfa2b437551de2b46c3648008aaa8a45e3a6872c))
* **api:** library install route + content-bundle upload UI ([#967](https://github.com/MustardSeedNetworks/niac-go/issues/967)) ([84a3b7c](https://github.com/MustardSeedNetworks/niac-go/commit/84a3b7c2607f6c6e622ed4b37d830420160b4622))
* **api:** library walk sanitize route + internal/sanitize extraction ([#954](https://github.com/MustardSeedNetworks/niac-go/issues/954)) ([8de0b48](https://github.com/MustardSeedNetworks/niac-go/commit/8de0b48d289246c17cf68b72b74f6e5b314f9129))
* **api:** per-device interfaces read route + Error-Injection interface dropdown ([#946](https://github.com/MustardSeedNetworks/niac-go/issues/946)) ([882f1d1](https://github.com/MustardSeedNetworks/niac-go/commit/882f1d196bd8a1237320e546f460098544a46907))
* **api:** structured YAML parse errors (line/column) + editor line highlight ([#947](https://github.com/MustardSeedNetworks/niac-go/issues/947)) ([5e1b515](https://github.com/MustardSeedNetworks/niac-go/commit/5e1b515788a81b2961b51f0544e9e802494c73f3))
* **api:** surface real libpcap BPF compile error to the UI ([#942](https://github.com/MustardSeedNetworks/niac-go/issues/942)) ([abbd929](https://github.com/MustardSeedNetworks/niac-go/commit/abbd929ed9b5138f27a2a465c51e1a5f1c7549f4))
* **content:** bundle generator + niac-content deb/rpm [UNVALIDATED packaging] ([#966](https://github.com/MustardSeedNetworks/niac-go/issues/966)) ([502acd7](https://github.com/MustardSeedNetworks/niac-go/commit/502acd76637b312b81ab1e9c769c511178d1d4d4))
* **library:** embed essential walks seeded on first run ([#965](https://github.com/MustardSeedNetworks/niac-go/issues/965)) ([f37130b](https://github.com/MustardSeedNetworks/niac-go/commit/f37130b8d607c78192414a92d50190efeabae4ea))
* **license:** human-readable labels + descriptions per feature flag ([#944](https://github.com/MustardSeedNetworks/niac-go/issues/944)) ([8f66983](https://github.com/MustardSeedNetworks/niac-go/commit/8f6698366c2d8a41eab9a5eebd712b5d8968172f))
* **release:** migrate to goreleaser-cross, retire native-runner matrix ([#908](https://github.com/MustardSeedNetworks/niac-go/issues/908)) ([ed1733f](https://github.com/MustardSeedNetworks/niac-go/commit/ed1733f8d8750d23c77944195ca7827aba37e9ff))
* **replay:** live progress (packets/bytes sent, percent) in status + UI bar ([#945](https://github.com/MustardSeedNetworks/niac-go/issues/945)) ([b4239a7](https://github.com/MustardSeedNetworks/niac-go/commit/b4239a7fb116e1698ab067bd18afc7fc55f8e23a))
* **ui:** accessible jargon-disclosure popovers + filter captions ([#932](https://github.com/MustardSeedNetworks/niac-go/issues/932)) ([8f739cb](https://github.com/MustardSeedNetworks/niac-go/commit/8f739cb9342495ba87efe3034d67877445283003))
* **ui:** Block/Overlay merge-view toggle in ConfigDiff ([#955](https://github.com/MustardSeedNetworks/niac-go/issues/955)) ([f02cb2b](https://github.com/MustardSeedNetworks/niac-go/commit/f02cb2b1d9b44d0768fb6cb875c58e0e3ed8e784))
* **ui:** clarify template preview CTAs (Use as-is / Customize first) ([#939](https://github.com/MustardSeedNetworks/niac-go/issues/939)) ([819b197](https://github.com/MustardSeedNetworks/niac-go/commit/819b197d3ee12ab5ddd60790642025734a7949a5))
* **ui:** complete the topology legend to match rendered encodings ([#931](https://github.com/MustardSeedNetworks/niac-go/issues/931)) ([80446b4](https://github.com/MustardSeedNetworks/niac-go/commit/80446b4d44d41aec9d658193310af209dd4447f5))
* **ui:** dashboard honesty + shared sim-status chip in header ([#927](https://github.com/MustardSeedNetworks/niac-go/issues/927)) ([2ca6dea](https://github.com/MustardSeedNetworks/niac-go/commit/2ca6dea7d40318c64eb8c8fea3538edcc558a5b6))
* **ui:** expand-all/collapse-all controls in ProtocolTree ([#953](https://github.com/MustardSeedNetworks/niac-go/issues/953)) ([a9fd433](https://github.com/MustardSeedNetworks/niac-go/commit/a9fd4338867e4e14592b1d1211c8a29c42844526))
* **ui:** group TrafficSection into three collapsible subsections ([#952](https://github.com/MustardSeedNetworks/niac-go/issues/952)) ([206f8f4](https://github.com/MustardSeedNetworks/niac-go/commit/206f8f4bcc723913a0532a8f78af62919493a5b8))
* **ui:** guided New Simulation wizard composing existing config flow ([#962](https://github.com/MustardSeedNetworks/niac-go/issues/962)) ([ee4eb1e](https://github.com/MustardSeedNetworks/niac-go/commit/ee4eb1edfb313d0455f71f8e4ece3321854da87c))
* **ui:** non-color direction glyphs in StreamView ([#951](https://github.com/MustardSeedNetworks/niac-go/issues/951)) ([15f15ad](https://github.com/MustardSeedNetworks/niac-go/commit/15f15ad49c73468ecc51234cc1988c59b879109a))
* **ui:** pcap upload progress bar and friendly over-limit error ([#960](https://github.com/MustardSeedNetworks/niac-go/issues/960)) ([6bdf4e0](https://github.com/MustardSeedNetworks/niac-go/commit/6bdf4e0445857daac8d3e0e8c2745eec28ddc96e))
* **ui:** persist topology layout to localStorage ([#956](https://github.com/MustardSeedNetworks/niac-go/issues/956)) ([e50bdd3](https://github.com/MustardSeedNetworks/niac-go/commit/e50bdd3d1cbae5f5d75dfdce014983a5271f29c1))
* **ui:** sanitize actions on the library walks view ([#961](https://github.com/MustardSeedNetworks/niac-go/issues/961)) ([fed1a6a](https://github.com/MustardSeedNetworks/niac-go/commit/fed1a6af703eddff4ee925cfa8fab869c70cda2a))
* **ui:** wire batch walk validation (validate-all) with per-file results ([#940](https://github.com/MustardSeedNetworks/niac-go/issues/940)) ([529adea](https://github.com/MustardSeedNetworks/niac-go/commit/529adea99aa5a1e7e048fe5ccbd39ea8e25e3b8b))
* **walk:** add OID to validation issues + OID column/filter in the validator ([#943](https://github.com/MustardSeedNetworks/niac-go/issues/943)) ([4bb0e56](https://github.com/MustardSeedNetworks/niac-go/commit/4bb0e5650384e9a3bf1625db960c305c4fe43ee0))


### Bug Fixes

* **api:** size pcap upload body cap for base64 overhead so 100MB raw is accepted ([#922](https://github.com/MustardSeedNetworks/niac-go/issues/922)) ([c5f7c2a](https://github.com/MustardSeedNetworks/niac-go/commit/c5f7c2a116226280e05683c61dad8171a8f9f110))
* **build:** make quality gates fail honestly, dedupe vars.mk ([#903](https://github.com/MustardSeedNetworks/niac-go/issues/903)) ([74b38d0](https://github.com/MustardSeedNetworks/niac-go/commit/74b38d0afe8da68bbe7954e2445236dddf8e8c33))
* **i18n:** keep 'walk'/'Walks' verbatim in es + gate it in CI ([#941](https://github.com/MustardSeedNetworks/niac-go/issues/941)) ([6a451b4](https://github.com/MustardSeedNetworks/niac-go/commit/6a451b4ad0845b7a54bcdb0b1367d851b17bc7e0))
* **release:** correct release-please manifest to 0.94.0 ([#964](https://github.com/MustardSeedNetworks/niac-go/issues/964)) ([ab4a957](https://github.com/MustardSeedNetworks/niac-go/commit/ab4a957394507453ec938875d36fe73562a30bc6))
* **security:** contain path traversal in converter + library (CodeQL go/path-injection) ([#907](https://github.com/MustardSeedNetworks/niac-go/issues/907)) ([f39ed36](https://github.com/MustardSeedNetworks/niac-go/commit/f39ed36b0e1844c8ec5dc9480889f3091e5be6c1))
* **ui:** data-safety guards (FTP password, walk auto-fix confirm, unsaved-changes guard) ([#925](https://github.com/MustardSeedNetworks/niac-go/issues/925)) ([5868328](https://github.com/MustardSeedNetworks/niac-go/commit/586832838eb03f1ab4f272b705b7aa5c6064f191))
* **ui:** mock useSimulationStatus in PacketInspectorPage filtered-export test ([#930](https://github.com/MustardSeedNetworks/niac-go/issues/930)) ([0f56374](https://github.com/MustardSeedNetworks/niac-go/commit/0f563744ab7d421ba6335bebf68cccaeb3923b63))
* **ui:** packet inspector auto-scroll, filtered export, hex header boundary ([#923](https://github.com/MustardSeedNetworks/niac-go/issues/923)) ([aacb4bd](https://github.com/MustardSeedNetworks/niac-go/commit/aacb4bd962d753d122dda75aa7f5ced392d9863a))
* **ui:** surface silent failures and correct misleading copy ([#924](https://github.com/MustardSeedNetworks/niac-go/issues/924)) ([4269b39](https://github.com/MustardSeedNetworks/niac-go/commit/4269b39e9aff8f99196ee7e5fe225723989d7876))


### Code Refactoring

* **api:** unify config store — migrate legacy configs into library networks ([#963](https://github.com/MustardSeedNetworks/niac-go/issues/963)) ([f480c9c](https://github.com/MustardSeedNetworks/niac-go/commit/f480c9cad5033b5b502d484972e69ac51bae9cd5))
* **ui:** consolidate delete-confirm modals onto shared ConfirmModal ([#928](https://github.com/MustardSeedNetworks/niac-go/issues/928)) ([70ce5ec](https://github.com/MustardSeedNetworks/niac-go/commit/70ce5ec80b8c05f04099208143f17fc99b12ccd7))
* **ui:** extract DataTable primitive and migrate fitting list views ([#957](https://github.com/MustardSeedNetworks/niac-go/issues/957)) ([83cdccc](https://github.com/MustardSeedNetworks/niac-go/commit/83cdcccd059908e508337e95e026b5495b6b9aa7))
* **ui:** resolve Devices naming collision + regroup nav (Tools/System, Fault Injection) ([#926](https://github.com/MustardSeedNetworks/niac-go/issues/926)) ([6e3abb2](https://github.com/MustardSeedNetworks/niac-go/commit/6e3abb222e24fdf1d9c5c7a1db6cf1aede3d5655))
* **ui:** wire global toast error surface, retire per-page banners ([#929](https://github.com/MustardSeedNetworks/niac-go/issues/929)) ([da0f479](https://github.com/MustardSeedNetworks/niac-go/commit/da0f479509c0cffa6770b94adc16acd368f76af2))


### Continuous Integration

* gate frontend on vitest + retry flaky libpcap-dev apt install ([#934](https://github.com/MustardSeedNetworks/niac-go/issues/934)) ([4211e0a](https://github.com/MustardSeedNetworks/niac-go/commit/4211e0ab335724ba18d013bded3066dc5c7ba5e8))
* **governance:** exempt release-please PRs from human PR-body template ([#918](https://github.com/MustardSeedNetworks/niac-go/issues/918)) ([11934a6](https://github.com/MustardSeedNetworks/niac-go/commit/11934a6f5b4bfe400e32aaf8766f8bfd42ade983))
* **perf:** enable Go cache, dedup -race, least-privilege ([#914](https://github.com/MustardSeedNetworks/niac-go/issues/914)) ([a3c43a1](https://github.com/MustardSeedNetworks/niac-go/commit/a3c43a153c9c803f76021151f5c0ac0d1fc21d53)), closes [#913](https://github.com/MustardSeedNetworks/niac-go/issues/913)
* **release:** use GITHUB_TOKEN for release-please ([#949](https://github.com/MustardSeedNetworks/niac-go/issues/949)) ([2acc0a2](https://github.com/MustardSeedNetworks/niac-go/commit/2acc0a2623c1ee024afe13678de357e41d4bfdbd))
* **security:** add Semgrep SAST gate ([#916](https://github.com/MustardSeedNetworks/niac-go/issues/916)) ([1ff7b02](https://github.com/MustardSeedNetworks/niac-go/commit/1ff7b0267394b31aa697871d5ee64d60b055a9cb))


### Miscellaneous

* **content:** remove phone-home online download path ([#959](https://github.com/MustardSeedNetworks/niac-go/issues/959)) ([021b97d](https://github.com/MustardSeedNetworks/niac-go/commit/021b97dec04554f7783cacca29a179bea5e4463c))
* **i18n:** externalize config-diff + library + debug + help/sidebar labels (en+es) ([#936](https://github.com/MustardSeedNetworks/niac-go/issues/936)) ([63bd846](https://github.com/MustardSeedNetworks/niac-go/commit/63bd8460d361fcf21ca11ddacc531c87b6e6cd98))
* **i18n:** externalize packet inspector + pcap + topology strings (en+es) ([#937](https://github.com/MustardSeedNetworks/niac-go/issues/937)) ([ba8d314](https://github.com/MustardSeedNetworks/niac-go/commit/ba8d31459833c98547f64da6f4bc56144ec3dd7a))
* **i18n:** externalize runtime + device-list/editor strings (en+es) ([#938](https://github.com/MustardSeedNetworks/niac-go/issues/938)) ([cb1b99a](https://github.com/MustardSeedNetworks/niac-go/commit/cb1b99a0755c66b4afd9ae7d0731fa54172d789c))
* **license:** add license-key-circumvention clause to BUSL Additional Use Grant ([#912](https://github.com/MustardSeedNetworks/niac-go/issues/912)) ([ae360a3](https://github.com/MustardSeedNetworks/niac-go/commit/ae360a34973452fe842573360a38b11c55273ed8))
* **ui:** remove dead components + stem storage-key leak + redundant Java-DSL card ([#921](https://github.com/MustardSeedNetworks/niac-go/issues/921)) ([3d018a3](https://github.com/MustardSeedNetworks/niac-go/commit/3d018a3180ef1c6e6297ff6d63dea2977a4b5061))

## [0.94.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.93.0...v0.94.0) (2026-07-05)


### Features

* **dhcp:** answer DHCPINFORM + quarantine DHCPDECLINE (completes [#881](https://github.com/MustardSeedNetworks/niac-go/issues/881)) ([#894](https://github.com/MustardSeedNetworks/niac-go/issues/894)) ([7c574ad](https://github.com/MustardSeedNetworks/niac-go/commit/7c574adb869cda2519d56a49812e50e3849a269d))
* multi-VLAN segment playback — run N demos at once (ADR 0008) ([#888](https://github.com/MustardSeedNetworks/niac-go/issues/888)) ([727281f](https://github.com/MustardSeedNetworks/niac-go/commit/727281f4cb78fc709a2125baa0341111d2d139f1))
* **ui:** add License page surfacing tier + features ([#901](https://github.com/MustardSeedNetworks/niac-go/issues/901)) ([80a2f54](https://github.com/MustardSeedNetworks/niac-go/commit/80a2f5458ce4e53967c50ed221fc1db4bedb8782))
* **ui:** localize TierGate upgrade tooltip via react-i18next ([#896](https://github.com/MustardSeedNetworks/niac-go/issues/896)) ([1727f83](https://github.com/MustardSeedNetworks/niac-go/commit/1727f833f025ad641665cbe76fbdc800a8c3573b)), closes [#713](https://github.com/MustardSeedNetworks/niac-go/issues/713)
* **ui:** migrate device editor to react-hook-form + valibot ([#899](https://github.com/MustardSeedNetworks/niac-go/issues/899)) ([0a3b5c4](https://github.com/MustardSeedNetworks/niac-go/commit/0a3b5c4d3fe54305cb71d36c585efd6d46cbadbc)), closes [#730](https://github.com/MustardSeedNetworks/niac-go/issues/730)


### Bug Fixes

* **dhcp:** NAK a REQUEST the server cannot satisfy instead of silence ([#886](https://github.com/MustardSeedNetworks/niac-go/issues/886)) ([e390184](https://github.com/MustardSeedNetworks/niac-go/commit/e39018458865ff5dcc9fab8764ca54041fef741c))
* **dns:** reply on the request VLAN so tagged testers resolve names ([#883](https://github.com/MustardSeedNetworks/niac-go/issues/883)) ([dcb88c2](https://github.com/MustardSeedNetworks/niac-go/commit/dcb88c206989708767515af95c8ec2172ebe05c8))
* **netbios:** reject invalid level-2 name encoding ([#850](https://github.com/MustardSeedNetworks/niac-go/issues/850)) ([#895](https://github.com/MustardSeedNetworks/niac-go/issues/895)) ([923a125](https://github.com/MustardSeedNetworks/niac-go/commit/923a125c96984dce6165715ef3090c3379ae6640))
* **ui:** remove dead exports and wire up non-functional settings/debug controls ([#900](https://github.com/MustardSeedNetworks/niac-go/issues/900)) ([f930c5f](https://github.com/MustardSeedNetworks/niac-go/commit/f930c5fafa1e4769edf8f0f47263a7b058b652fd))

## [0.93.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.92.0...v0.93.0) (2026-07-04)


### Features

* **dns:** wildcard catch-all forward record ([#864](https://github.com/MustardSeedNetworks/niac-go/issues/864)) ([d60ac9a](https://github.com/MustardSeedNetworks/niac-go/commit/d60ac9a01e3523287afe25ce20be9c9d396ed273))
* **protocols:** tag CDP/LLDP/FDP/EDP advertisements onto the device VLAN ([#860](https://github.com/MustardSeedNetworks/niac-go/issues/860)) ([b059989](https://github.com/MustardSeedNetworks/niac-go/commit/b059989a6f83bd17d033f462105fe7cd93c5cde4))
* **protocols:** tag reactive replies onto the request's VLAN ([#859](https://github.com/MustardSeedNetworks/niac-go/issues/859)) ([78a5a98](https://github.com/MustardSeedNetworks/niac-go/commit/78a5a98e1b96157bc7e5367d576114a45a9eca37))
* **snmp:** device identity (sysName) is authored, never from the walk ([#862](https://github.com/MustardSeedNetworks/niac-go/issues/862)) ([f5a76f1](https://github.com/MustardSeedNetworks/niac-go/commit/f5a76f179f8d9334042382c1c4c7c18def8fc27a))
* **snmp:** learn downstream host MACs into the bridge FDB (Nearest Switch) ([#869](https://github.com/MustardSeedNetworks/niac-go/issues/869)) ([1b7a8d1](https://github.com/MustardSeedNetworks/niac-go/commit/1b7a8d19fcfc07c03e3afc67a1f3cc1e9ee4d0b1))
* **snmp:** let authored trunk_ports topology win over walk neighbour tables ([#861](https://github.com/MustardSeedNetworks/niac-go/issues/861)) ([a98b310](https://github.com/MustardSeedNetworks/niac-go/commit/a98b310ba81bc3641d665337a15d1b3250440caa))
* **udp:** reflect NetAlly UDP performance probes back to the tester ([#879](https://github.com/MustardSeedNetworks/niac-go/issues/879)) ([d121b62](https://github.com/MustardSeedNetworks/niac-go/commit/d121b623bcaebbe08eddb74300a5d9c66cb7dc54))
* **udp:** reply ICMP port-unreachable from a closed UDP port ([#878](https://github.com/MustardSeedNetworks/niac-go/issues/878)) ([e8c4c4b](https://github.com/MustardSeedNetworks/niac-go/commit/e8c4c4b79cc5e7fb925b7042a2b42a4a92394faf))


### Bug Fixes

* **icmp:** VLAN-tag Time Exceeded so path analysis reaches a tagged tester ([#872](https://github.com/MustardSeedNetworks/niac-go/issues/872)) ([a903bd5](https://github.com/MustardSeedNetworks/niac-go/commit/a903bd514ac8526aa7dffc0149a81e49339742ed))
* **sanitize:** scrub device identity echoed outside the system group ([#857](https://github.com/MustardSeedNetworks/niac-go/issues/857)) ([df4771f](https://github.com/MustardSeedNetworks/niac-go/commit/df4771f070eaafbedf5f9792191d743d1da2d065))
* **snmp:** derive FDB bridge ports by inferred offset, not trailing number ([#874](https://github.com/MustardSeedNetworks/niac-go/issues/874)) ([7573d7b](https://github.com/MustardSeedNetworks/niac-go/commit/7573d7b3a2cc9d9abcf206eac3c7a3218fced504))
* **snmp:** learned FDB port must be an in-range bridge port ([#870](https://github.com/MustardSeedNetworks/niac-go/issues/870)) ([2633f73](https://github.com/MustardSeedNetworks/niac-go/commit/2633f7304d3b005e0940b61449eba3f66196941d))
* **snmp:** make NIAC fully discoverable by an SNMP scanner (GET-BULK, sort, cadence) ([#866](https://github.com/MustardSeedNetworks/niac-go/issues/866)) ([9a2ef82](https://github.com/MustardSeedNetworks/niac-go/commit/9a2ef820fb5ad6ee2ccc303081fe048e119e4d44))
* **stack:** in VLAN mode, ignore untagged frames (no native/default replay) ([#865](https://github.com/MustardSeedNetworks/niac-go/issues/865)) ([64ccc32](https://github.com/MustardSeedNetworks/niac-go/commit/64ccc32305b91b4c4c0cc4da1c0ffcd2ee85db7f))
* **stack:** received packets must not alias the reused capture buffer ([#863](https://github.com/MustardSeedNetworks/niac-go/issues/863)) ([f4bc403](https://github.com/MustardSeedNetworks/niac-go/commit/f4bc40324ef1dd1bd4e963b4248c49253c22a87c))
* **tcp:** reply to the request's VLAN and source MAC, add SYN-ACK for path probes ([#876](https://github.com/MustardSeedNetworks/niac-go/issues/876)) ([c6cf3a7](https://github.com/MustardSeedNetworks/niac-go/commit/c6cf3a756af235cd96de48616fc7d7cf33971789))

## [0.92.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.91.0...v0.92.0) (2026-07-03)


### Features

* **api:** make HTTP method and body-size authoritative in route registry ([#810](https://github.com/MustardSeedNetworks/niac-go/issues/810)) ([04e8f53](https://github.com/MustardSeedNetworks/niac-go/commit/04e8f539d513477b176097a4ca40acb8ee1813da))
* **snmp:** implement SNMPv3 USM authoritative engine (authPriv) ([#853](https://github.com/MustardSeedNetworks/niac-go/issues/853)) ([a3c5976](https://github.com/MustardSeedNetworks/niac-go/commit/a3c59763ef3bdc171bee6102462c6054d694c5e1))


### Bug Fixes

* **ci:** run E2E daemon with NIAC_E2E_DRY_RUN_SIMULATION=1 ([#817](https://github.com/MustardSeedNetworks/niac-go/issues/817)) ([43d2272](https://github.com/MustardSeedNetworks/niac-go/commit/43d2272b6d898a6f544d3da2a8e358c7125d93d6))
* **protocols:** bound DHCPv6 DUID and throttle iperf3 session sweep ([#852](https://github.com/MustardSeedNetworks/niac-go/issues/852)) ([eebebf6](https://github.com/MustardSeedNetworks/niac-go/commit/eebebf6a371a8c0a802a3beae4a63f8569bb5522))
* **sanitize:** correct numeric-walk identity scrub and stop OID corruption ([#854](https://github.com/MustardSeedNetworks/niac-go/issues/854)) ([68fe16e](https://github.com/MustardSeedNetworks/niac-go/commit/68fe16e4453315ce76b8378f2dc2f5e8ffea4a6e))
* **snmp:** make walk replay scale and stop dropping valid OIDs ([#844](https://github.com/MustardSeedNetworks/niac-go/issues/844)) ([38a6e73](https://github.com/MustardSeedNetworks/niac-go/commit/38a6e733977eb1f233dfde8c6ba356ba04442c3a))
* **snmp:** stop the simulator returning 0 OIDs — crash-safety, capture latency, bulk sizing ([#848](https://github.com/MustardSeedNetworks/niac-go/issues/848)) ([2b9bc0f](https://github.com/MustardSeedNetworks/niac-go/commit/2b9bc0fdce4c84cf52dd7735fd39ae3a2117ff98))
* **ui:** make the '?' help shortcut actually open the drawer (N1, N5) ([#812](https://github.com/MustardSeedNetworks/niac-go/issues/812)) ([202ba67](https://github.com/MustardSeedNetworks/niac-go/commit/202ba6722a88c3e5c340b50e017db87707801c6d))

## [0.91.0](https://github.com/MustardSeedNetworks/niac-go/compare/v0.90.0...v0.91.0) (2026-06-16)


### Features

* **api:** capability registry for declarative route policy (register) ([#800](https://github.com/MustardSeedNetworks/niac-go/issues/800)) ([1edc18e](https://github.com/MustardSeedNetworks/niac-go/commit/1edc18e6af95416ff9f214c25e5febc4f3340d5c))
* **api:** make HTTP method and body-size authoritative in route registry ([#810](https://github.com/MustardSeedNetworks/niac-go/issues/810)) ([04e8f53](https://github.com/MustardSeedNetworks/niac-go/commit/04e8f539d513477b176097a4ca40acb8ee1813da))
* **license:** replace forgeable rotor cipher with Ed25519-signed tokens ([#802](https://github.com/MustardSeedNetworks/niac-go/issues/802)) ([d111685](https://github.com/MustardSeedNetworks/niac-go/commit/d111685688c4c1b8b13404e96c0329bec0b5fec5))
* modernize niac operator surfaces ([4ebb685](https://github.com/MustardSeedNetworks/niac-go/commit/4ebb6857729b4d4dd08769ae6aa55121e7abd2ae))


### Bug Fixes

* **ci:** run E2E daemon with NIAC_E2E_DRY_RUN_SIMULATION=1 ([#817](https://github.com/MustardSeedNetworks/niac-go/issues/817)) ([43d2272](https://github.com/MustardSeedNetworks/niac-go/commit/43d2272b6d898a6f544d3da2a8e358c7125d93d6))
* **e2e:** route device-crud to /device-config (was /devices = Running Devices) ([#787](https://github.com/MustardSeedNetworks/niac-go/issues/787)) ([3709b38](https://github.com/MustardSeedNetworks/niac-go/commit/3709b38f9885c48a58a8faca4a6c09c39d8912e6))
* **ui:** drop sidebar-*-button testids on the mobile aside copy ([#786](https://github.com/MustardSeedNetworks/niac-go/issues/786)) ([995865f](https://github.com/MustardSeedNetworks/niac-go/commit/995865fce59df32a8dd9ba437bb2050a6681d193))
* **ui:** make the '?' help shortcut actually open the drawer (N1, N5) ([#812](https://github.com/MustardSeedNetworks/niac-go/issues/812)) ([202ba67](https://github.com/MustardSeedNetworks/niac-go/commit/202ba6722a88c3e5c340b50e017db87707801c6d))

## [0.90.0](https://github.com/krisarmstrong/niac-go/compare/v0.89.0...v0.90.0) (2026-05-29)


### Features

* **a11y:** axe harness + topology node hover tooltips ([#772](https://github.com/krisarmstrong/niac-go/issues/772)) ([3e70bf9](https://github.com/krisarmstrong/niac-go/commit/3e70bf9503b5f3ac1d4d2cd45dd305fa2cc70de5))
* **cli:** fill help gaps on license/template/content/etc + completeness test ([#773](https://github.com/krisarmstrong/niac-go/issues/773)) ([ffe1487](https://github.com/krisarmstrong/niac-go/commit/ffe14878a302fe409904cbb8992c6250a3c45db7))
* **help:** version badge in HelpDrawer header (in-app About) ([#774](https://github.com/krisarmstrong/niac-go/issues/774)) ([e9f6922](https://github.com/krisarmstrong/niac-go/commit/e9f69225e3f9dc28359bf436091752a2c427b2d9))
* **i18n:** en/es key parity + DNT compliance test (niac) ([#775](https://github.com/krisarmstrong/niac-go/issues/775)) ([68ea922](https://github.com/krisarmstrong/niac-go/commit/68ea92230ef6877153ff6494ee905833c180c9cb))


### Bug Fixes

* **api:** atomic mint in CSRFManager.GetOrCreate ([#776](https://github.com/krisarmstrong/niac-go/issues/776)) ([64bb407](https://github.com/krisarmstrong/niac-go/commit/64bb40713992f12c3cfbae5681a57c1a1d1bf016))

## [0.89.0](https://github.com/krisarmstrong/niac-go/compare/v0.88.3...v0.89.0) (2026-05-29)


### Features

* **api,ui:** scope-discovery endpoint + UI gating primitives ([#762](https://github.com/krisarmstrong/niac-go/issues/762)) ([#770](https://github.com/krisarmstrong/niac-go/issues/770)) ([e7f21a4](https://github.com/krisarmstrong/niac-go/commit/e7f21a4b78f5906299368b155d8d83b8ca537a3f))
* **api:** per-session CSRF tokens via CSRFManager ([#1257](https://github.com/krisarmstrong/niac-go/issues/1257) sub-4) ([#771](https://github.com/krisarmstrong/niac-go/issues/771)) ([2a84be9](https://github.com/krisarmstrong/niac-go/commit/2a84be9ea614a38447ad7e2cbf5ace614d27041b))
* **api:** ScopeAdmin tier gates whole-config replacement ([#743](https://github.com/krisarmstrong/niac-go/issues/743)) ([#769](https://github.com/krisarmstrong/niac-go/issues/769)) ([cb81b5c](https://github.com/krisarmstrong/niac-go/commit/cb81b5c2b0e63d3cfae089752ca2284f654081f0))
* **api:** unify authz-denial event name with seed/stem ([#1257](https://github.com/krisarmstrong/niac-go/issues/1257)) ([#767](https://github.com/krisarmstrong/niac-go/issues/767)) ([b107e47](https://github.com/krisarmstrong/niac-go/commit/b107e47f432c2139c0076366d87eeceab6a870eb))

## [0.88.3](https://github.com/krisarmstrong/niac-go/compare/v0.88.2...v0.88.3) (2026-05-29)


### Bug Fixes

* **ui:** repair token-discipline guard; close leaks it now catches ([#760](https://github.com/krisarmstrong/niac-go/issues/760)) ([e0145ab](https://github.com/krisarmstrong/niac-go/commit/e0145ab3315f38611f96ac785cc8daf79430ca5b))

## [0.88.2](https://github.com/krisarmstrong/niac-go/compare/v0.88.1...v0.88.2) (2026-05-29)


### Bug Fixes

* **security:** harden empty-store auth bypass + close CSRF gaps ([#739](https://github.com/krisarmstrong/niac-go/issues/739), [#740](https://github.com/krisarmstrong/niac-go/issues/740)) ([#755](https://github.com/krisarmstrong/niac-go/issues/755)) ([f698b04](https://github.com/krisarmstrong/niac-go/commit/f698b040fe35e0a5a4883b9af977599a706bc098))

## [0.88.1](https://github.com/krisarmstrong/niac-go/compare/v0.88.0...v0.88.1) (2026-05-28)


### Bug Fixes

* **ui:** re-sync shell from stem + add app.title — sidebar shows "NIAC" ([#750](https://github.com/krisarmstrong/niac-go/issues/750)) ([f63e297](https://github.com/krisarmstrong/niac-go/commit/f63e29720f525cc05e43a869f2a87174ff8a4318))

## [0.88.0](https://github.com/krisarmstrong/niac-go/compare/v0.87.0...v0.88.0) (2026-05-28)


### Features

* **ui:** add slim HeaderBar (Phase 2) ([#744](https://github.com/krisarmstrong/niac-go/issues/744)) ([3e36a05](https://github.com/krisarmstrong/niac-go/commit/3e36a0570d1dec229cf6ccf1c839352655b164dc))
* **ui:** sync canonical shell from stem + decouple drawers (Phase 1) ([#738](https://github.com/krisarmstrong/niac-go/issues/738)) ([5cf30fc](https://github.com/krisarmstrong/niac-go/commit/5cf30fc3bde7364a3b21b716d755fd32b4e4f12a))


### Bug Fixes

* **ci:** unblock NIAC main — duplicate heading + Lighthouse cert ([#745](https://github.com/krisarmstrong/niac-go/issues/745)) ([3d4a5ad](https://github.com/krisarmstrong/niac-go/commit/3d4a5ad8aea7c72e71d6d52c25f53455124e8d30))
* **ui:** restore missing spacing utility classes + dual-aside e2e selector ([#747](https://github.com/krisarmstrong/niac-go/issues/747)) ([f56ad75](https://github.com/krisarmstrong/niac-go/commit/f56ad75dbe724bdaf4f226ef218acd9a17a29483))

## [0.87.0](https://github.com/krisarmstrong/niac-go/compare/v0.86.0...v0.87.0) (2026-05-27)


### Features

* **license:** model bgp/ospf/snmpv3 on device, gate bgp+ospf ([#735](https://github.com/krisarmstrong/niac-go/issues/735)) ([5738d90](https://github.com/krisarmstrong/niac-go/commit/5738d905ad21efe9207e7c32c4381bb6a96c1e4b)), closes [#129](https://github.com/krisarmstrong/niac-go/issues/129)

## [0.86.0](https://github.com/krisarmstrong/niac-go/compare/v0.85.0...v0.86.0) (2026-05-27)


### Features

* **api:** add strict JSON decode helpers + sweep handlers ([#718](https://github.com/krisarmstrong/niac-go/issues/718)) ([#721](https://github.com/krisarmstrong/niac-go/issues/721)) ([b22344f](https://github.com/krisarmstrong/niac-go/commit/b22344f7a2bb845fe4bff3fa4f55e52de881e4d0))
* **forms:** adopt react-hook-form + zod resolver ([#725](https://github.com/krisarmstrong/niac-go/issues/725)) ([#729](https://github.com/krisarmstrong/niac-go/issues/729)) ([82bcdf4](https://github.com/krisarmstrong/niac-go/commit/82bcdf46e0664feb9684fdd45071a0dba826cec2))
* **forms:** migrate UploadTemplateModal + ErrorInjectionPanel ([#730](https://github.com/krisarmstrong/niac-go/issues/730)) ([#731](https://github.com/krisarmstrong/niac-go/issues/731)) ([c50d3a7](https://github.com/krisarmstrong/niac-go/commit/c50d3a729874b64c5f2f47ca3bd1966dd510f801))
* **i18n:** add check-keys.py — t() call ↔ EN locale cross-reference ([#723](https://github.com/krisarmstrong/niac-go/issues/723)) ([e71ca2b](https://github.com/krisarmstrong/niac-go/commit/e71ca2bdde321e852c48a3abb88e994beee91a10))
* **i18n:** add per-repo dynamic-prefixes allowlist for check-keys.py ([#732](https://github.com/krisarmstrong/niac-go/issues/732)) ([4ecab2c](https://github.com/krisarmstrong/niac-go/commit/4ecab2c2336dc25373c509b40c63d70a40184fbd))
* **i18n:** migrate 8 long-tail components to t() (16 strings) ([#720](https://github.com/krisarmstrong/niac-go/issues/720)) ([2caed9b](https://github.com/krisarmstrong/niac-go/commit/2caed9b2b4ce7d9dea9c2be115c5eeac969c950d))
* **i18n:** Phase 3 NIAC — bootstrap runtime + migrate ~110 hardcoded JSX strings ([#717](https://github.com/krisarmstrong/niac-go/issues/717)) ([ffeb7b1](https://github.com/krisarmstrong/niac-go/commit/ffeb7b1ff06cd913153b2af7f616d480ff372305))
* **i18n:** pluralization + Intl APIs + locale-aware formatters ([#719](https://github.com/krisarmstrong/niac-go/issues/719)) ([b8bf03d](https://github.com/krisarmstrong/niac-go/commit/b8bf03d9c7f11f6ff52b3288365f1d02a777eb1b))


### Bug Fixes

* **ci:** honor PLAYWRIGHT_IGNORE_HTTPS_ERRORS + Lighthouse cert flag ([#722](https://github.com/krisarmstrong/niac-go/issues/722)) ([eae281f](https://github.com/krisarmstrong/niac-go/commit/eae281f896529763055cffd11c2c6d0bde67842a))

## [0.85.0](https://github.com/krisarmstrong/niac-go/compare/v0.84.0...v0.85.0) (2026-05-26)


### Features

* **api:** add GET /api/v1/license read endpoint ([#710](https://github.com/krisarmstrong/niac-go/issues/710)) ([50e16c7](https://github.com/krisarmstrong/niac-go/commit/50e16c7ad8022f3594cd9cd93f63bd60237b41fc))

## [0.84.0](https://github.com/krisarmstrong/niac-go/compare/v0.83.1...v0.84.0) (2026-05-26)


### Features

* **i18n:** add errors.license.* keys for tier-gating UI ([#709](https://github.com/krisarmstrong/niac-go/issues/709)) ([76b2a93](https://github.com/krisarmstrong/niac-go/commit/76b2a934265c8cc7f5da120cab5ee4700ff4da4f))
* **license:** add per-route feature gating framework ([#704](https://github.com/krisarmstrong/niac-go/issues/704)) ([710b566](https://github.com/krisarmstrong/niac-go/commit/710b5668dd4a65dfb57d8df3ecf269aded4ee406))
* **license:** enforce Free-tier 10-device soft cap on device create ([#706](https://github.com/krisarmstrong/niac-go/issues/706)) ([44e254f](https://github.com/krisarmstrong/niac-go/commit/44e254fbfb34817ea8628a3a51072fb5ee10e714))
* **license:** gate pcap, templates, traffic_shaping, multi_ip ([#708](https://github.com/krisarmstrong/niac-go/issues/708)) ([0c87ce2](https://github.com/krisarmstrong/niac-go/commit/0c87ce2b2b72ba3ad04529cdfce6e831272bcaa6))
* **license:** gate STP/FTP/NetBIOS protocols on device create+update ([#707](https://github.com/krisarmstrong/niac-go/issues/707)) ([fe16dab](https://github.com/krisarmstrong/niac-go/commit/fe16dab121ce82fcc91c6a4eb699ae00bdb7ebf2))

## [0.83.1](https://github.com/krisarmstrong/niac-go/compare/v0.83.0...v0.83.1) (2026-05-26)


### Bug Fixes

* **ci:** switch e2e + lighthouse to HTTPS for TLS-only daemon ([#701](https://github.com/krisarmstrong/niac-go/issues/701)) ([b8aa9a5](https://github.com/krisarmstrong/niac-go/commit/b8aa9a536d45c24f9eee89f82a0286c37a87fe6b))
* **e2e:** switch fullstack config to HTTPS for TLS-only daemon ([#698](https://github.com/krisarmstrong/niac-go/issues/698)) ([7338525](https://github.com/krisarmstrong/niac-go/commit/7338525955e53a4195e2f5ac4bb679788ef82eb1))
* **license:** add RWMutex to Manager for safe concurrent access ([#703](https://github.com/krisarmstrong/niac-go/issues/703)) ([ed0d427](https://github.com/krisarmstrong/niac-go/commit/ed0d427440f9b9dd1ea3e7725b73b781450198dc))
* **scripts:** clean up all shellcheck warnings + pin severity=warning ([#696](https://github.com/krisarmstrong/niac-go/issues/696)) ([71ac82d](https://github.com/krisarmstrong/niac-go/commit/71ac82d544bfcbf148fc34ed28e6cbb90e230adc))

## [0.83.0](https://github.com/krisarmstrong/niac-go/compare/v0.82.0...v0.83.0) (2026-05-25)


### Features

* **converter:** add struct-tag validation for Config ([#685](https://github.com/krisarmstrong/niac-go/issues/685)) ([269a924](https://github.com/krisarmstrong/niac-go/commit/269a924d6d353b5ab183c5c57928ad14709d492d)), closes [#669](https://github.com/krisarmstrong/niac-go/issues/669)


### Bug Fixes

* **ci:** inject UIBuildHash ldflag (Universal Build Contract) ([#682](https://github.com/krisarmstrong/niac-go/issues/682)) ([d37b4f9](https://github.com/krisarmstrong/niac-go/commit/d37b4f961106dba2d37053e604995ee5a7e5f98d))
* **docs:** correct PR template 'cd web' -&gt; 'cd ui' ([#683](https://github.com/krisarmstrong/niac-go/issues/683)) ([3e5dc18](https://github.com/krisarmstrong/niac-go/commit/3e5dc187f64edd9083d13374676123f34d56a26b))
* **scripts:** deploy-validate add HTTPS support + canonical port 8445 ([#692](https://github.com/krisarmstrong/niac-go/issues/692)) ([740a746](https://github.com/krisarmstrong/niac-go/commit/740a746021241fde2fbcc1bfbf6037cfe9f8ed51))

## [0.82.0](https://github.com/krisarmstrong/niac-go/compare/v0.81.1...v0.82.0) (2026-05-25)


### Features

* **license:** add offline license framework with trial and keygen contract ([#671](https://github.com/krisarmstrong/niac-go/issues/671)) ([18d7b29](https://github.com/krisarmstrong/niac-go/commit/18d7b29c5ee774889198cc0d7816ee7ddb5aa043))
* **security:** Require HTTPS unconditionally ([#1070](https://github.com/krisarmstrong/niac-go/issues/1070)) ([#663](https://github.com/krisarmstrong/niac-go/issues/663)) ([1e33b59](https://github.com/krisarmstrong/niac-go/commit/1e33b59c64981a5555211dc62c9da844027cd38f))


### Bug Fixes

* **e2e:** repair niac config-diff strict-mode + gui-daemon test.skip typo ([#661](https://github.com/krisarmstrong/niac-go/issues/661)) ([2434259](https://github.com/krisarmstrong/niac-go/commit/2434259a04a85eeb23b6b61f11d178c003d3dbe5))

## [0.81.1](https://github.com/krisarmstrong/niac-go/compare/v0.81.0...v0.81.1) (2026-05-22)


### Performance Improvements

* **e2e:** bump CI workers 1-&gt;2 and retries 2-&gt;1 ([#658](https://github.com/krisarmstrong/niac-go/issues/658)) ([65afe89](https://github.com/krisarmstrong/niac-go/commit/65afe899a529814f34dca11892374e8310230e79))

## [0.81.0](https://github.com/krisarmstrong/niac-go/compare/v0.80.0...v0.81.0) (2026-05-22)


### Features

* **theme:** adopt botanical-earth surface palette (Phase 4) ([8133adb](https://github.com/krisarmstrong/niac-go/commit/8133adbe2e7fd01d8a4125d761fc1945a9b1256f))
* **theme:** adopt canonical responsive type scale (Phase 3) ([4f411f2](https://github.com/krisarmstrong/niac-go/commit/4f411f212b6d9269dc5a2c375735d740eb0d5d28))
* **theme:** Apply 2026-05-22 brand audit — NIAC becomes indigo + 5 modules ([26bc0f0](https://github.com/krisarmstrong/niac-go/commit/26bc0f0daaeaf8682ecf1b3d9d7cadd463863116))
* **theme:** differentiate NIAC modules + flatten component primitives (Phase 6) ([06764c0](https://github.com/krisarmstrong/niac-go/commit/06764c0d2f6ef0763dc0bcaf29c1e6e0ce77eb40))
* **theme:** identity shift — NIAC becomes indigo (Phase 5) ([5a2f110](https://github.com/krisarmstrong/niac-go/commit/5a2f110c1c08d7fb47cc81322cbaede9131a8d11))
* **theme:** self-host fonts via [@fontsource-variable](https://github.com/fontsource-variable), drop Space Grotesk (Phase 2) ([0010faf](https://github.com/krisarmstrong/niac-go/commit/0010faf6c4478efc29ecf55bd49e643a2239678f))
* **theme:** swap status palette to canonical brand-tied anchors (Phase 1) ([e806bb7](https://github.com/krisarmstrong/niac-go/commit/e806bb70b37e685a8a11ce6b3b5ac30783448dad))


### Bug Fixes

* **vite:** stop inlining font assets as data: URLs (CSP fix) ([4efa048](https://github.com/krisarmstrong/niac-go/commit/4efa0488194bd380e1b09c917fc4aea41b0a2d5f))
* **vite:** Stop inlining font assets as data: URLs (CSP fix) ([35e87ca](https://github.com/krisarmstrong/niac-go/commit/35e87ca52c333f517706d6c41aec8f09c0642ddc))

## [0.80.0](https://github.com/krisarmstrong/niac-go/compare/v0.79.0...v0.80.0) (2026-05-22)


### Features

* **stories:** cover 5 context-heavy src/ui/ primitives (Wave 5 / niac-W5-2c) ([#645](https://github.com/krisarmstrong/niac-go/issues/645)) ([d427a05](https://github.com/krisarmstrong/niac-go/commit/d427a05f23b4fa6d007965a21386783a98b2b25b))
* **stories:** cover 8 more src/ui/ primitives (Wave 5 / niac-W5-2b) ([#641](https://github.com/krisarmstrong/niac-go/issues/641)) ([191b195](https://github.com/krisarmstrong/niac-go/commit/191b195f0dc60b97c7df018159760fee6f099036))
* **stories:** primitive storybook coverage for src/ui/ (Wave 5 / niac-W5-2) ([#639](https://github.com/krisarmstrong/niac-go/issues/639)) ([6fac3bb](https://github.com/krisarmstrong/niac-go/commit/6fac3bb238e9ed55b9660e0a3883242d9e5346f0))
* **ui:** scaffold storybook 10 (Wave 5 / niac-W5-1, closes [#636](https://github.com/krisarmstrong/niac-go/issues/636)) ([#638](https://github.com/krisarmstrong/niac-go/issues/638)) ([4919cf1](https://github.com/krisarmstrong/niac-go/commit/4919cf14dc5085f0f4947dd3c5d381f1784c04f2))


### Bug Fixes

* **tsconfig:** drop deprecated baseUrl from tsconfig.app.json (TS 6 compat) ([#648](https://github.com/krisarmstrong/niac-go/issues/648)) ([a55317c](https://github.com/krisarmstrong/niac-go/commit/a55317cc65a6fa53c5daa0520894c7b02ffbd2d5))

## [0.79.0](https://github.com/krisarmstrong/niac-go/compare/v0.78.1...v0.79.0) (2026-05-20)


### Features

* **auth:** sighup token rotation + scoped tokens ([#632](https://github.com/krisarmstrong/niac-go/issues/632)) ([48567a9](https://github.com/krisarmstrong/niac-go/commit/48567a94e0444d7ca06148e1b7a3d1a86ea20a1e))
* TLS by default + canonical port 8445 + HTTP redirector + default-secure non-loopback (Wave 1) ([#630](https://github.com/krisarmstrong/niac-go/issues/630)) ([ea81fff](https://github.com/krisarmstrong/niac-go/commit/ea81fff4b3a42d8837ee569f62507a9c9237e998))

## [0.78.1](https://github.com/krisarmstrong/niac-go/compare/v0.78.0...v0.78.1) (2026-05-19)


### Bug Fixes

* **ci:** add target_tag input to SLSA backfill ([#75](https://github.com/krisarmstrong/niac-go/issues/75) follow-up) ([#626](https://github.com/krisarmstrong/niac-go/issues/626)) ([520803a](https://github.com/krisarmstrong/niac-go/commit/520803ad9daf6411fa9d77fcac287df15630862d))

## [0.78.0](https://github.com/krisarmstrong/niac-go/compare/v0.77.0...v0.78.0) (2026-05-19)


### Features

* **ci:** Add provenance_only mode for SLSA backfill ([#75](https://github.com/krisarmstrong/niac-go/issues/75)) ([#623](https://github.com/krisarmstrong/niac-go/issues/623)) ([d771b28](https://github.com/krisarmstrong/niac-go/commit/d771b28e3082990896dc3546db2c935714fa7b61))

## [0.77.0](https://github.com/krisarmstrong/niac-go/compare/v0.76.2...v0.77.0) (2026-05-19)


### Features

* Graceful port fallback when canonical port is in use ([#69](https://github.com/krisarmstrong/niac-go/issues/69)) ([#621](https://github.com/krisarmstrong/niac-go/issues/621)) ([ed835bd](https://github.com/krisarmstrong/niac-go/commit/ed835bdeb6c5f37029d5dd993dd6bd4d2f9863f6))

## [0.76.2](https://github.com/krisarmstrong/niac-go/compare/v0.76.1...v0.76.2) (2026-05-19)


### Bug Fixes

* **ci:** point Lighthouse at the real served URLs ([#65](https://github.com/krisarmstrong/niac-go/issues/65)) ([#619](https://github.com/krisarmstrong/niac-go/issues/619)) ([d8c04b3](https://github.com/krisarmstrong/niac-go/commit/d8c04b3c74b8e8b7485f3c6f7c6ac9378654c824))

## [0.76.1](https://github.com/krisarmstrong/niac-go/compare/v0.76.0...v0.76.1) (2026-05-19)


### Bug Fixes

* **ci:** exclude advisory e2e + lighthouse from CI Complete needs ([#616](https://github.com/krisarmstrong/niac-go/issues/616)) ([c49b92b](https://github.com/krisarmstrong/niac-go/commit/c49b92b0fe98ce7347f40338571053ee99f8b1df))

## [0.76.0](https://github.com/krisarmstrong/niac-go/compare/v0.75.1...v0.76.0) (2026-05-19)


### Features

* **ui:** Topbar with theme toggle + color sync with stem ([#613](https://github.com/krisarmstrong/niac-go/issues/613)) ([542771f](https://github.com/krisarmstrong/niac-go/commit/542771f21c41ff49db63d03c3c7a76ebd17742eb))

## [0.75.1](https://github.com/krisarmstrong/niac-go/compare/v0.75.0...v0.75.1) (2026-05-18)


### Bug Fixes

* **release:** replace broken SLSA generator with attest-build-provenance ([#611](https://github.com/krisarmstrong/niac-go/issues/611)) ([4471a33](https://github.com/krisarmstrong/niac-go/commit/4471a331ee60a9bd7ae024e311b8b79f484f8291))

## [0.75.0](https://github.com/krisarmstrong/niac-go/compare/v0.74.0...v0.75.0) (2026-05-18)


### Features

* dev-run target + product favicon + SPDX header migration ([#607](https://github.com/krisarmstrong/niac-go/issues/607)) ([557f3a9](https://github.com/krisarmstrong/niac-go/commit/557f3a97647a8e6883eab8b370e73f8cd99a5c26))
* **i18n:** add Spanish (es) locale with full namespace parity ([#608](https://github.com/krisarmstrong/niac-go/issues/608)) ([d04c911](https://github.com/krisarmstrong/niac-go/commit/d04c911a308263d12c1933d90600b3c6cd037da9))
* **ui:** add sun/moon toggle to sidebar footer + cmdk install ([#609](https://github.com/krisarmstrong/niac-go/issues/609)) ([08b2517](https://github.com/krisarmstrong/niac-go/commit/08b25171e2a29b8f7fb434c94e2a5f6563a028f8))

## [0.74.0](https://github.com/krisarmstrong/niac-go/compare/v0.73.0...v0.74.0) (2026-05-18)


### Features

* **ui:** harmonize color theme with seed/stem (MSN Green, dark default + light toggle) ([#604](https://github.com/krisarmstrong/niac-go/issues/604)) ([e475b0c](https://github.com/krisarmstrong/niac-go/commit/e475b0cdf49a482edf2ddb5d10718682309f5904))

## [0.73.0](https://github.com/krisarmstrong/niac-go/compare/v0.72.0...v0.73.0) (2026-05-18)


### Features

* **ui:** comprehensive tooltip parity — add ~16 tooltips for icon-only buttons + complex actions ([#602](https://github.com/krisarmstrong/niac-go/issues/602)) ([c80484d](https://github.com/krisarmstrong/niac-go/commit/c80484dd5f7d5d5cf5fa858ffc89933c99e9b518))

## [0.72.0](https://github.com/krisarmstrong/niac-go/compare/v0.71.0...v0.72.0) (2026-05-18)


### Features

* **ui:** comprehensive in-app help system with 7 tabbed sections ([#598](https://github.com/krisarmstrong/niac-go/issues/598)) ([7cb663e](https://github.com/krisarmstrong/niac-go/commit/7cb663ea22facd8197767b192e558090977899b8))

## [0.71.0](https://github.com/krisarmstrong/niac-go/compare/v0.70.0...v0.71.0) (2026-05-18)


### Bug Fixes

* **ci:** grant security-events: write to Security Scanning job ([#587](https://github.com/krisarmstrong/niac-go/issues/587)) ([9aa3af0](https://github.com/krisarmstrong/niac-go/commit/9aa3af0fc0be198aad6f648aaccd5258aaf468c0))


### Miscellaneous Chores

* cut v0.71.0 release with refactor + CI work ([#594](https://github.com/krisarmstrong/niac-go/issues/594)) ([ae4516e](https://github.com/krisarmstrong/niac-go/commit/ae4516e8c4ecfd5518e4005958c4ddd798e6c317))

## [Unreleased]

### Added
- Windows arm64 release binary (`niac-*-windows-arm64.zip`).
- Admin-side `--webhook-allowed-host` daemon flag (repeatable). When set,
  the alert webhook only dispatches to listed hostnames — exact-match
  allowlist, which is the canonical CodeQL barrier for `go/request-forgery`.
- `workflow_dispatch` `dry_run` input on `release.yml`. Dispatching with
  `dry_run=true` (default) builds and signs every artifact and uploads
  them as a workflow artifact for inspection, without publishing a
  GitHub release.
- `.gitattributes` (LF defaults, binary classification, linguist hints).
- `CODE_OF_CONDUCT.md` (Contributor Covenant 2.1).

### Changed
- **Packaging:** `release.yml` and the local `make deb` / `make rpm`
  targets both now use `nfpm` instead of `dpkg-deb` + `rpmbuild`. nfpm is
  pure Go, so cross-arch RPMs build cleanly without rpmrc/platform
  plumbing — the v0.66.34 arm64 .rpm gap is closed.
- **Dependency:** `github.com/google/gopacket v1.1.19` →
  `github.com/gopacket/gopacket v1.5.0` (maintained fork). Unblocks
  windows/arm64 (the upstream lacked `defs_windows_arm64.go`) and
  catches up to two years of security and protocol fixes.
- **CI workflows:** every multi-trigger workflow now has a concurrency
  group so rapid pushes cancel stale runs (`release.yml` keeps
  `cancel-in-progress: false` so back-to-back tags don't cancel each
  other — they're independent versions).
- **Action versions:** standardised to current latest majors —
  `actions/checkout@v6`, `actions/upload-artifact@v7`,
  `actions/download-artifact@v8`, `actions/setup-python@v6`,
  `actions/github-script@v9`, `aquasecurity/trivy-action@0.36.0`,
  `securego/gosec@v2.26.1`, `sigstore/cosign-installer@v4`,
  `softprops/action-gh-release@v3`, `codecov/codecov-action@v6`.
- **RPM filename:** uses canonical `x86_64` / `aarch64` instead of
  `amd64` / `arm64` (in-package `Architecture:` header was already
  correct via nfpm's translation).
- **Dependabot:** added the npm ecosystem (`/ui`), grouped per-ecosystem,
  conventional-commit prefixes (`chore(deps)`, `chore(ci)`,
  `chore(ui-deps)`).
- Migrated `pkg/` packages to `internal/` for better encapsulation.
- Renamed `pkg/httpapi` → `internal/api`.
- Moved `pkg/snmp` → `internal/protocols/snmp`.
- Renamed `test/` → `tests/` for consistency.
- Renamed `ui/src/context/` → `ui/src/contexts/` for consistency.

### Removed
- `.github/workflows/release-please.yml` — pointed `extra-files: VERSION`
  at a non-existent file, has been a no-op since it landed.
- `deploy/deb/{control,postinst,prerm,postrm}` and
  `deploy/rpm/niac.spec` — fully replaced by `.nfpm.yaml` and shared
  scripts under `deploy/nfpm/`.

### Security
- 15 of 16 open CodeQL alerts cleared in code (path-injection inline
  barriers at every filesystem sink, integer/allocation bound checks,
  SSRF host check inlined at the dispatch site). The remaining
  `go/request-forgery` alert was dismissed pending deployments adopting
  the new `--webhook-allowed-host` allowlist; tracked in #484.

## [0.66.35] - 2026-05-06

### Changed
- First release on the new nfpm-based pipeline. `release.yml` no longer
  invokes `dpkg-deb` or `rpmbuild`; both .deb and .rpm are produced from
  a single `.nfpm.yaml` per Linux arch.
- Replaces six earlier release attempts (v0.66.27..34) that all got
  stuck on Ubuntu's `rpm` cross-arch limitations.

### Added
- arm64 `.rpm` artifact restored (was dropped in v0.66.34 as a
  workaround).
- 32 signed artifacts: tar.gz + deb + rpm (linux), tar.gz + pkg (macOS),
  zip (windows-amd64), each with cosign bundle and CycloneDX SBOM, plus
  a signed `checksums.txt`.

## [0.66.27] – [0.66.34] - 2026-05-05/06 (release pipeline iteration)

These tags exist on the repository but did not produce GitHub releases.
Each one was a fix to the release pipeline, surfaced by the next stage
of the matrix:

- **0.66.27** — initial post-PR-#483 tag; broke on a dead `cp -r ui/dist/*`
  step in `release.yml` (vite emits straight to `internal/api/ui` so
  `ui/dist/` never exists).
- **0.66.28** — fixed the `ui/dist` copy; arm64 still failed because
  the apt-source-restriction `sed` mangled `microsoft-prod.list`.
- **0.66.29** — sed now skips pre-bracketed `deb [...]` lines; arm64
  still failed because Ubuntu noble's deb822 `ubuntu.sources` wasn't
  arch-restricted.
- **0.66.30** — replaced `ubuntu.sources` with explicit `[arch=amd64]`
  `.list` entries; arm64 still failed at `rpmbuild --target aarch64`.
- **0.66.31** — `--target aarch64-linux`; same rpmbuild error (Ubuntu's
  `rpm` package doesn't ship aarch64 platform configs).
- **0.66.32** — bypassed `--target` with explicit `_arch`/`_target_*`
  defines; same error (rpmrc itself gates valid build archs).
- **0.66.33** — synthesized the missing
  `/usr/lib/rpm/platform/aarch64-linux/macros` file inline; same error
  (rpmrc, not platform macros, is the gate).
- **0.66.34** — pragmatic workaround: skip arm64 .rpm entirely. Shipped
  4/5 platforms × 4 formats. The retro of this chain motivated the
  v0.66.35 nfpm migration.

The v0.66.27..33 tags remain as historical pointers to specific commits;
they are not formal releases (no GitHub release object, no published
artifacts).

## [0.1.0] - Initial Release

- Initial NIAC implementation.
