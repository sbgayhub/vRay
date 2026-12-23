# Third-party notices

vRay embeds an entire Xray core in its process and builds its interface from two
Go UI libraries. Their licences and the licences of everything they pull in are
reproduced or referenced here, as those licences require.

This file is generated from the module graph, not written from memory: the
versions below match `go.mod`, and a version bump that forgets this file is a
release blocker (see `scripts/check-notices.sh`).

## Direct dependencies

| Module | Version | Licence |
|---|---|---|
| `github.com/xtls/xray-core` | v1.260327.1-0.20261222153708-cb0b20ee851d | MPL-2.0 |
| `go.yaml.in/yaml/v4` | v4.0.0 | MIT and Apache-2.0 |
| `github.com/egoist/mygo` | v0.11.1 | MIT |
| `github.com/xiyaowong/flagicons` | v0.0.2 | MIT |
| `github.com/Cyenoch/mygoicons` | v0.5.0 | MIT (Lucide ISC/MIT) |
| `github.com/ELY-Open-Source/CrychicUI` | v0.0.0-20261110123803-1c55e6a884bb | MIT |

### MPL-2.0 and what it means here

Xray-core is licensed under the Mozilla Public License 2.0, which is
file-scoped: modifications to Xray's own source files must be published under the
same licence, but a program that merely links to it is not thereby relicensed.

vRay does not modify Xray. It calls `core.StartInstance` and reads statistics
through Xray's own gRPC service, so the MPL obligations here are the ones a
combined work carries: the licence text is included below, and Xray's source is
available from the module path named above or from
<https://github.com/XTLS/Xray-core>.

## Wintun

`resources/windows-<arch>/wintun.dll` is the WireGuard project's Wintun driver,
preloaded by Xray's TUN inbound on Windows. It is fetched by
`scripts/fetch-wintun.ps1`, not committed: the committed `wintun.sha256` pins the
exact binary that ships.

- Project: <https://www.wintun.net/>
- Licence: WireGuard's Wintun is distributed under the MIT licence.

## Country flags

github.com/xiyaowong/flagicons embeds the 4:3 and square country flag SVGs from
lipis/flag-icons. The upstream flag asset licence is reproduced below.

### MIT License (flag-icons)

Copyright (c) 2013 Panayiotis Lipiridis

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies
of the Software, and to permit persons to whom the Software is furnished to do
so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## Lucide icons

`github.com/Cyenoch/mygoicons/lucide` embeds the Lucide icon artwork
(`@iconify-json/lucide` 1.2.156). Its upstream ISC and Feather MIT notices are
reproduced below.

### ISC License (Lucide)

Copyright (c) 2026 Lucide Icons and Contributors

Permission to use, copy, modify, and/or distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.

### MIT License (Feather-derived Lucide icons)

Copyright (c) 2013-present Cole Bemis

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.

## Icon and font assets

`resources/icon.png` and `internal/shell/icons/tray-*.png` are vRay's own artwork, © 2026
sbgayhub, all rights reserved.

Text is rendered by MyGO's own text stack (`github.com/go-text/typesetting`),
which ships no fonts. vRay uses the system UI font, so no font licence travels
with this application.

## Transitive dependencies

Every module whose packages end up in the vRay binary, as `go list -deps`
reports it — not the whole module graph, which would list modules only a
dependency's tests use and bury the ones that ship. `scripts/check-notices.sh`
compares this table with the build in both directions and
`scripts/check-notices.sh --update` rewrites it.

<!-- BEGIN GENERATED -->
| Module | Version |
|---|---|
| `github.com/Cyenoch/mygoicons` | v0.5.0 |
| `github.com/ELY-Open-Source/CrychicUI` | v0.0.0-20261110123803-1c55e6a884bb |
| `github.com/apernet/quic-go` | v0.65.1-0.20261109005002-2895f039137a |
| `github.com/ebitengine/purego` | v0.11.3 |
| `github.com/egoist/mygo` | v0.11.1 |
| `github.com/ghodss/yaml` | v1.0.1-0.20220118164431-d8423dcdf344 |
| `github.com/go-text/typesetting` | v0.3.5 |
| `github.com/google/uuid` | v1.6.0 |
| `github.com/gorilla/websocket` | v1.5.3 |
| `github.com/huin/goupnp` | v1.3.1 |
| `github.com/jackpal/go-nat-pmp` | v1.1.1 |
| `github.com/juju/ratelimit` | v1.0.2 |
| `github.com/klauspost/compress` | v1.21.0 |
| `github.com/klauspost/cpuid/v2` | v2.4.2 |
| `github.com/koron/go-ssdp` | v0.9.2 |
| `github.com/libp2p/go-nat` | v1.0.1-0.20250821073202-01afc089f138 |
| `github.com/libp2p/go-netroute` | v0.4.0 |
| `github.com/miekg/dns` | v1.1.74 |
| `github.com/molecule-man/go-brrr` | v1.3.1 |
| `github.com/pelletier/go-toml` | v1.9.5 |
| `github.com/pion/dtls/v3` | v3.1.16 |
| `github.com/pion/logging` | v0.2.4 |
| `github.com/pion/stun/v3` | v3.1.7 |
| `github.com/pion/transport/v4` | v4.1.3 |
| `github.com/pion/transport/v5` | v5.1.7 |
| `github.com/pires/go-proxyproto` | v0.16.0 |
| `github.com/quic-go/qpack` | v0.6.0 |
| `github.com/refraction-networking/utls` | v1.8.3-0.20261108164504-a13c59ffe98b |
| `github.com/robfig/cron/v3` | v3.0.1 |
| `github.com/vishvananda/netlink` | v1.3.1 |
| `github.com/vishvananda/netns` | v0.0.5 |
| `github.com/wlynxg/anet` | v0.0.5 |
| `github.com/xiyaowong/flagicons` | v0.0.2 |
| `github.com/xtls/reality` | v0.0.0-20261108101329-4bb46b2afd8b |
| `github.com/xtls/xray-core` | v1.260327.1-0.20261222153708-cb0b20ee851d |
| `github.com/yuin/gopher-lua` | v1.1.2 |
| `go.yaml.in/yaml/v4` | v4.0.0 |
| `go4.org/netipx` | v0.0.0-20260823151212-3075585bcbeb |
| `golang.org/x/crypto` | v0.62.0 |
| `golang.org/x/crypto/x509roots/fallback` | v0.0.0-20261222204925-9fdfd382df7f |
| `golang.org/x/exp` | v0.0.0-20261221221335-b60be12c2001 |
| `golang.org/x/image` | v0.49.0 |
| `golang.org/x/net` | v0.65.0 |
| `golang.org/x/sync` | v0.25.0 |
| `golang.org/x/sys` | v0.51.0 |
| `golang.org/x/text` | v0.45.0 |
| `golang.zx2c4.com/wintun` | v0.0.0-20230126152724-0fa3db229ce2 |
| `golang.zx2c4.com/wireguard` | v0.0.0-20261024220952-b3bc704ef0ee |
| `golang.zx2c4.com/wireguard/windows` | v1.1.1 |
| `google.golang.org/genproto/googleapis/rpc` | v0.0.0-20261221170044-6871568f69e5 |
| `google.golang.org/grpc` | v1.86.0 |
| `google.golang.org/protobuf` | v1.36.12 |
| `gopkg.in/yaml.v2` | v2.4.0 |
| `layeh.com/gopher-luar` | v1.0.11 |
| `lukechampine.com/blake3` | v1.5.3 |
<!-- END GENERATED -->

## Xray-core's licence

The Mozilla Public License, version 2.0, is reproduced in full at
<https://www.mozilla.org/media/MPL/2.0/index.txt>. It is not copied here because
a hand-copied licence text drifts from the real one; the URL above is the
authoritative text Xray-core itself carries.

## Reporting

If anything in this file is wrong or missing, that is a licence defect and worth
reporting: see <https://github.com/sbgayhub/vRay/issues>.
