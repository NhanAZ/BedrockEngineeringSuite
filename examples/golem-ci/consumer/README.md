# Standalone plugin example

Copy this directory's contents into a plugin repository, including the
hidden `.github` directory. Set the repository variable `BES_REVISION` to a
reviewed full Bedrock Engineering Suite commit containing the CI example.
The workflow builds the plugin, prepares PocketMine-MP, runs the greeting
scenario and uploads the sanitized result. It runs on pushes to `main` and
manual dispatch.

For local use, build `build.php` with PHP's `phar.readonly=0`, then follow the
[CI guide](https://github.com/NhanAZ/BedrockEngineeringSuite/blob/main/docs/golem-ci.md#scenarios-and-external-plugins) with
`--plugin` and `--manifest ci/suite.json`.
