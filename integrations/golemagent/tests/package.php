<?php

declare(strict_types=1);

if ($argc !== 2 || !is_file($argv[1])) {
	fwrite(STDERR, "Usage: php tests/package.php ADAPTER.phar\n");
	exit(2);
}

$phar = new Phar($argv[1]);
$required = ['plugin.yml', 'LICENSE', 'runtime-lock.json', 'action-schema.json', 'GOLEM-LICENSE.txt', 'src/Agent.php', 'src/Actions.php', 'src/View.php', 'src/Personality.php', 'src/Behaviour.php'];
foreach ($required as $path) {
	if (!isset($phar[$path])) {
		fwrite(STDERR, "Missing PHAR entry: $path\n");
		exit(1);
	}
}
foreach(new RecursiveIteratorIterator($phar) as $entry){
	if(!$entry->isFile()){ continue; }
	$name = substr($entry->getPathname(), strlen('phar://' . $phar->getPath() . '/'));
	if(!in_array($name, $required, true)){ throw new RuntimeException("Unexpected adapter PHAR entry: $name"); }
}
$root = dirname(__DIR__);
require $root . '/normalize-phar.php';
foreach(['plugin.yml', 'runtime-lock.json', 'GOLEM-LICENSE.txt', 'src/Agent.php', 'src/Actions.php',
	'src/View.php', 'src/Personality.php', 'src/Behaviour.php'] as $path){
	if(!hash_equals(hash('sha256', readGolemSource($root . '/' . $path)), hash('sha256', $phar[$path]->getContent()))){
		throw new RuntimeException("The adapter PHAR differs from source: $path");
	}
}
if($phar['LICENSE']->getContent() !== readGolemSource(dirname(__DIR__, 3) . '/LICENSE')){
	throw new RuntimeException('The adapter PHAR contains a different license.');
}

$manifest = json_decode($phar['runtime-lock.json']->getContent(), true, 32, JSON_THROW_ON_ERROR);
if($phar['action-schema.json']->getContent() !== readGolemSource(dirname(__DIR__, 3) . '/internal/golem/action-schema.json')){
	throw new RuntimeException('The adapter PHAR contains a different action schema.');
}
if (($manifest['revision'] ?? null) !== '18c86ea25b1d67fa9ceb6079c46ade2f8f99fc31' || ($manifest['patch'] ?? null) !== 'bdp-runtime-compat-3') {
	fwrite(STDERR, "The adapter PHAR has an unexpected Golem runtime lock.\n");
	exit(1);
}

fwrite(STDOUT, json_encode(['passed' => true, 'entries_checked' => count($required)], JSON_THROW_ON_ERROR) . "\n");
