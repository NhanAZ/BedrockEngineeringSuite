# Observed dimension bounds

Protocol 2259's [DimensionDefinition schema](https://github.com/Mojang/bedrock-protocol-docs/blob/c4d38cbcd57c2428306073643a07278142021f0f/json/DimensionDefinition.json)
names Minimum Y and Height Range without defining their arithmetic. The
[gophertunnel definition](https://github.com/Sandertv/gophertunnel/blob/50defa730ee5f2e77ad2bf3973d3bdc9a3ac05ba/minecraft/protocol/world.go)
describes the latter as a block count above the minimum. The
[Microsoft dimension-height component](https://github.com/MicrosoftDocs/minecraft-creator/blob/f977a45fc40d89144fd20d4dde12ee235a83dc78/creator/Reference/Content/DimensionReference/Examples/DimensionComponents/dimensionheight.md)
describes its configuration height as total vertical height. The
[custom-dimension tutorial](https://learn.microsoft.com/en-us/minecraft/creator/documents/scripting/custom-dimension-api-tutorial)
illustrates -64 through 319 for height 384.

We interpret the wire height as a count and report the inclusive maximum as
minimum + height - 1. This is an inference from the field description and
configuration documentation. The reviewed
[Dragonfly server](https://github.com/df-mc/dragonfly/blob/9e625a7cfffd3c8046bbd39d47f2918509ecb27c/server/server.go)
subtracts the inclusive range endpoints without adding one. The reviewed
[bedrocktool world state](https://github.com/bedrock-tool/bedrocktool/blob/6693a4efb524ea4bb0824ee46553ac4df2a2a4ac/handlers/worlds/worldstate/world.go)
uses the field as an upper endpoint. A controlled custom-dimension wire capture
is still needed to settle this disagreement.

DimensionData is scoped to the selected flow and capture. Missing, invalid or
conflicting definitions do not supply section bounds. The three vanilla
dimensions retain their established ranges. The JSON view preserves observed
definitions and identifies unresolved dimensions. Composed saves retain the
source of each definition and reject conflicting names, IDs or heights.
The current `.mcworld` writer supports the three standard dimensions only.
Custom dimension storage and behavior-pack installation remain unsupported.
