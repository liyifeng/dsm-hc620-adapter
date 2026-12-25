# Source and licensing notes

The SA6400 implementation stages two external kernel modules from the Synology DSM 7.4 build 90080 GPL source for epyc7002. `kernel/stage-modules.py` derives code from the downstream SCSI `sd` driver and `dm-zoned` implementation and preserves the source copyright and license headers. The complete generated module source and Kbuild file used for the verified SA6400 build are kept in [DSM 7.4 module source](versions/7.4/x86_64/5.10.55+/epyc7002/kernel/modules/). The generator's ZBC inputs are `kernel/hc620-zbc.h` and `kernel/hc620-zbc.inc`. See [LICENSE](LICENSE).

| Build input | SHA-256 of the archive used |
| --- | --- |
| epyc7002 `linux-5.10.x.txz` | `6df405ae422f896d14cbb404ec64e55afd6e155c6c838aae2bfdb245495a5d2b` |
| `epyc7002-gcc1220_glibc236_x86_64-GPL.txz` | `57b3a8ecb0cab1a1c046189b4d188016a36b6ec1c7dcc0867bb050d6d9c5a1c6` |

[Synology GPL source archives](https://archive.synology.com/download/ToolChain/Synology%20NAS%20GPL%20Source/7.4-90080) · [Synology toolchain archives](https://archive.synology.com/download/ToolChain/toolchain/7.4-90080)

The x86_64 DSM 7.1 through 7.3 ports retain their own generators and module source snapshots under [versions/](versions/). Build input provenance and test evidence are documented in [docs/development.md](docs/development.md).
