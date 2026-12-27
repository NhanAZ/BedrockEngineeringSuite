# AUDIT-0342 - Refresh the visible server catalog

## Scope

Record the maintainer-provided Winter Wonderland, All servers, New & Featured,
Trending and Other servers lists in their supplied order. Add the HappyBedrock
endpoint and distinguish current display names from historical discovery
selectors. Update the routing and collection documentation links.

## Evidence and limits

The maintainer supplied the visible listing. No authenticated discovery or
connection was performed for this update. The listing does not establish a
selector for Snowball Showdown or change the existing release matrix, collection
order, or server routing behavior.

## Validation

Documentation-only change. The canonical formatter, quality gate and
`git diff --check` passed. Static analysis reported zero issues and the
vulnerability scan reported no vulnerabilities. No live server validation is
claimed.
