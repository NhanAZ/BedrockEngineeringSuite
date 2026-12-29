<?php

declare(strict_types=1);

// Package only the reviewed runtime files, in a stable order.
if($argc !== 3 || ini_get('phar.readonly') === '1' || !is_dir($argv[1]) || file_exists($argv[2])){
	fwrite(STDERR, "Usage: php -d phar.readonly=0 build-runtime.php RUNTIME OUTPUT.phar\n");
	exit(2);
}
$root = rtrim($argv[1], "/\\") . DIRECTORY_SEPARATOR;
$lock = json_decode(file_get_contents(__DIR__ . '/runtime-lock.json'), true, 32, JSON_THROW_ON_ERROR);
$files = $lock['sha256'];
ksort($files, SORT_STRING);
foreach($files as $name => $hash){
	if(!preg_match('~^(?:src/[A-Za-z0-9_/]+\.php|plugin\.yml|LICENSE)$~D', $name) ||
		!is_file($root . $name) || !hash_equals($hash, hash_file('sha256', $root . $name))){
		throw new RuntimeException("Invalid or modified locked runtime file: $name");
	}
}
require __DIR__ . '/normalize-phar.php';
$phar = new Phar($argv[2], 0, 'Golem.phar');
$phar->startBuffering();
foreach($files as $name => $_){ $phar->addFromString($name, readGolemSource($root . $name)); }
$phar->setStub('<?php __HALT_COMPILER();');
$phar->setSignatureAlgorithm(Phar::SHA256);
$phar->stopBuffering();
unset($phar);
normalizeGolemPhar($argv[2]);
echo "Built $argv[2]\n";
