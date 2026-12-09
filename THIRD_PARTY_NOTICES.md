# Third-Party Notices

## MasterDNS Client / MasterDnsVPN

- Source: https://github.com/masterking32/MasterDnsVPN
- License: MIT

```text
MIT License

Copyright (c) 2026 Amin Mahmoudi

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
```

## StormDNS

- Source: https://github.com/nullroute1970/StormDNS
- License: MIT

```text
MIT License

Copyright (c) 2026 Amin Mahmoudi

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
```

## CottenDns

- Source: https://github.com/WhiteDNS/CottenDns
- License: MIT

```text
MIT License

Original work:
Copyright (c) 2026 Amin Mahmoudi

Upstream modifications and derivative work:
Copyright (c) 2026 NullRoute1970

Modifications and derivative work:
Copyright (c) 2026 tajirax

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
```

## tun2proxy

- Source: https://github.com/tun2proxy/tun2proxy
- Base release: v0.8.1, commit `27466222b9261d7ef4a4872fc15111cf0d0e95bb`
- Built from pinned source with the Android host lifecycle patch in `third_party/tun2proxy`; stopping the JNI runner returns to Android without terminating the app process.
- Build inputs and per-ABI checksums: `third_party/tun2proxy/SOURCE.json` and the packaged `assets/tun2proxy-build.json`.
- License: MIT

```text
MIT License

Copyright (c) @ssrlive, B. Blechschmidt and contributors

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
```

## Experimental Soar engine

Soar v0.2.6 (Apache-2.0), golang.org/x/crypto v0.52.0 and golang.org/x/sys v0.45.0 (BSD), and Go runtime (BSD).
Full license texts and the KevinNet DNS data notice are packaged in `app/src/main/assets/soar-third-party-notices.txt`.
The engine uses the upstream Soar protocol without modifying its wire format.
WhiteDNS 1.6.7 adds client scheduling and query-size adaptation changes; these
are WhiteDNS modifications to Lantern code, documented in
`soar-engine/third_party/soar/WHITEDNS_CHANGES.md`. The upstream author and license
remain unchanged.

## Vazirmatn fonts

Source: https://github.com/rastikerdar/vazirmatn

Copyright 2015 The Vazirmatn Project Authors.

The bundled regular and bold fonts use the SIL Open Font License 1.1. The full
license is included in the APK as `assets/vazirmatn-OFL.txt` and in this repository
as `third_party/fonts/vazirmatn/OFL.txt`.
