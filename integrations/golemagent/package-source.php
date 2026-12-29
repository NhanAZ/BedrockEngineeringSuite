<?php

declare(strict_types=1);

if($argc !== 3 || !is_dir($argv[1]) || file_exists($argv[2]) || !class_exists(ZipArchive::class)){
	fwrite(STDERR, "Usage: php package-source.php LOCKED_RUNTIME OUTPUT.zip (ext-zip required)\n");
	exit(2);
}
$root = dirname(__DIR__, 2);
require __DIR__ . '/normalize-phar.php';
$lock = json_decode(file_get_contents(__DIR__ . '/runtime-lock.json'), true, 32, JSON_THROW_ON_ERROR);
$files = [];
foreach(['LICENSE', 'THIRD_PARTY_NOTICES.md', 'internal/golem/action-schema.json',
	'integrations/golemagent/plugin.yml', 'integrations/golemagent/runtime-lock.json',
	'integrations/golemagent/GOLEM-LICENSE.txt', 'integrations/golemagent/golem-0.7.0.patch',
	'integrations/golemagent/build.php', 'integrations/golemagent/build-runtime.php',
	'integrations/golemagent/normalize-phar.php', 'integrations/golemagent/package-source.php',
	'integrations/golemagent/RELEASE.md', 'integrations/golemagent/README.md',
	'integrations/golemagent/src/Agent.php', 'integrations/golemagent/src/Actions.php',
	'integrations/golemagent/src/View.php', 'integrations/golemagent/src/Personality.php',
	'integrations/golemagent/src/Behaviour.php', 'integrations/golemagent/tests/package.php',
	'integrations/golemagent/tests/runtime-package.php', 'integrations/golemagent/tests/runtime-lock.php',
	'integrations/golemagent/tests/adapter.php', 'integrations/golemagent/tests/smoke.php',
	'integrations/golemagent/tests/behaviour-smoke.php'] as $name){
	$files[$name] = $root . '/' . $name;
}
foreach($lock['sha256'] as $name => $hash){
	if(!preg_match('~^(?:src/[A-Za-z0-9_/]+\.php|plugin\.yml|LICENSE)$~D', $name)){
		throw new RuntimeException("Invalid runtime path: $name");
	}
	$path = $argv[1] . '/' . $name;
	if(!is_file($path) || !hash_equals($hash, hash_file('sha256', $path))){
		throw new RuntimeException("Runtime source mismatch: $name");
	}
	$files['runtime/' . $name] = $path;
}
ksort($files, SORT_STRING);
$hashes = [];
$contents = [];
foreach($files as $name => $path){
	if(!is_file($path)){ throw new RuntimeException("Missing source: $name"); }
	$contents[$name] = readGolemSource($path);
	$hashes[$name] = hash('sha256', $contents[$name]);
}
$manifest = json_encode(['schema' => 'bedrock-engineering-suite.golem-source.v1',
	'runtime_revision' => $lock['revision'], 'patch' => $lock['patch'], 'sha256' => $hashes],
	JSON_PRETTY_PRINT | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR) . "\n";
$zip = new ZipArchive();
if($zip->open($argv[2], ZipArchive::CREATE | ZipArchive::EXCL) !== true){ throw new RuntimeException('Cannot create source ZIP'); }
foreach($files as $name => $path){
	if(!$zip->addFromString($name, $contents[$name]) || !$zip->setCompressionName($name, ZipArchive::CM_STORE) ||
		!$zip->setMtimeName($name, 946684800) ||
		!$zip->setExternalAttributesName($name, ZipArchive::OPSYS_UNIX, 0100644 << 16)){
		throw new RuntimeException("Cannot add source: $name");
	}
}
if(!$zip->addFromString('SOURCE-PROVENANCE.json', $manifest) ||
	!$zip->setCompressionName('SOURCE-PROVENANCE.json', ZipArchive::CM_STORE) ||
	!$zip->setMtimeName('SOURCE-PROVENANCE.json', 946684800) ||
	!$zip->setExternalAttributesName('SOURCE-PROVENANCE.json', ZipArchive::OPSYS_UNIX, 0100644 << 16) || !$zip->close()){
	throw new RuntimeException('Cannot finish source ZIP');
}
$check = new ZipArchive();
if($check->open($argv[2], ZipArchive::CHECKCONS) !== true || $check->numFiles !== count($hashes) + 1 ||
	$check->getFromName('SOURCE-PROVENANCE.json') !== $manifest){
	throw new RuntimeException('Invalid source ZIP');
}
foreach($hashes as $name => $hash){
	$contents = $check->getFromName($name);
	if($contents === false || !hash_equals($hash, hash('sha256', $contents))){
		throw new RuntimeException("Source ZIP hash mismatch: $name");
	}
}
$check->close();
echo "Verified source ZIP $argv[2]\n";
