# LeviLamina Golem compatibility

Reviewed 2026-12-29. The [pinned LeviLamina revision](https://github.com/LiteLDev/LeviLamina/commit/8f40d94229ee8103f8cd41d9b1672835c702d5f2) is LGPL-3.0. Its [package manifest](https://github.com/LiteLDev/LeviLamina/blob/8f40d94229ee8103f8cd41d9b1672835c702d5f2/lip.toml) targets Windows x64 BDS 1.26.60, protocol 2225. The current upstream head was `b44d7960f5b9b0a4e431089cc9a557f90bf386f8` and still targets the same BDS version. The pinned revision is retained for the compatibility investigation.

The [native mod API](https://github.com/LiteLDev/LeviLamina/blob/8f40d94229ee8103f8cd41d9b1672835c702d5f2/src/common/common/ll/api/mod/NativeMod.h) and [SimulatedPlayer API](https://github.com/LiteLDev/LeviLamina/blob/8f40d94229ee8103f8cd41d9b1672835c702d5f2/src/common/common/mc/server/SimulatedPlayer.h) provide a potential integration. The latter exports creation, movement and disconnect. The [build guide](https://github.com/LiteLDev/LeviLamina/blob/8f40d94229ee8103f8cd41d9b1672835c702d5f2/docs/contributing/building.md) requires XMake 3, LLVM clang-cl and MSVC 2022 with the Windows SDK. Those tools were unavailable in this workspace. Installing Visual Studio system-wide would exceed the authorized working directories.

P2-A12 remains blocked until the native toolchain and matching BDS/LeviLamina installation can build and exercise the adapter against P1-B03. No native mod was built or loaded. The upstream [creation crash report](https://github.com/LiteLDev/LeviLamina/issues/1819) concerns Script API behavior packs and is a report, not a verified result for this revision.

## Network workflow

Use the suite's [versioned BDS workflow](../validation.md) to observe a compatible local BDS session with its exact Bedrock profile. This exercises the network client and capture, without loading a LeviLamina mod or proving server-side actions. A matching 1.26.60 instance must be available before validating that historical profile. Keep the BDS version, mod revision and network evidence separate.
