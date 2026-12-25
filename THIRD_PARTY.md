# Third-party materials

The project resolves Go dependencies through [go.mod](go.mod) and [go.sum](go.sum). No upstream implementations are vendored here. The [license directory](third_party/licenses/) preserves upstream texts from the module cache for the ten external modules used by the Linux build and tests. It also contains the Go 1.27.5 license and licenses for the standard library's bundled Go modules.

| Module | Version | Upstream terms to retain |
| --- | --- | --- |
| github.com/modelcontextprotocol/go-sdk | v1.9.1 | Apache-2.0 and MIT during relicensing. Documentation contributions excluding specifications are CC-BY-4.0. See the [transition statement](third_party/licenses/github.com/modelcontextprotocol/go-sdk@v1.9.1/LICENSE). |
| go.yaml.in/yaml/v3 | v3.0.4 | MIT and Apache-2.0 by file. Retain the [Canonical notice](third_party/licenses/go.yaml.in/yaml/v3@v3.0.4/NOTICE). Used by the earlier demo. |
| github.com/google/jsonschema-go | v0.4.3 | MIT |
| github.com/segmentio/asm | v1.1.3 | MIT |
| github.com/segmentio/encoding | v0.5.4 | MIT. Its separate upstream fuzz corpus is excluded from this build. |
| github.com/yosida95/uritemplate/v3 | v3.0.2 | BSD-3-Clause |
| golang.org/x/oauth2 | v0.35.0 | BSD-3-Clause |
| golang.org/x/sync | v0.20.0 | BSD-3-Clause and accompanying PATENTS file |
| golang.org/x/sys | v0.41.0 | BSD-3-Clause and accompanying PATENTS file |
| golang.org/x/time | v0.15.0 | BSD-3-Clause and accompanying PATENTS file |

Additional modules in the selected graph fell outside the packages reported by `go list -deps -test ./...`. Their top-level licenses were reviewed separately. They include cloud.google.com/go/compute/metadata v0.3.0 (Apache-2.0), github.com/golang-jwt/jwt/v5 v5.3.1 (MIT), github.com/google/go-cmp v0.7.0, golang.org/x/tools v0.42.0 and gopkg.in/check.v1 at 20d25e280405 (BSD-style).

Lean, Python, jsonschema, Node.js, TypeScript, test runners and CI actions are separate development tools. Their installations and dependencies are outside this source distribution. Reassess the actual files, upstream attribution and notices for each binary, container, platform or bundled toolchain before redistribution. Include required notices with distributed copies and respect applicable modification, attribution and non-endorsement terms. The destination license does not replace third-party terms or establish the authorship of the supplied sources.
