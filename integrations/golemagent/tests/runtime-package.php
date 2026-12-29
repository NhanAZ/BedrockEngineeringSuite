<?php

declare(strict_types=1);

if($argc !== 2 || !is_file($argv[1])){ throw new RuntimeException('Runtime PHAR is required'); }
$phar = new Phar($argv[1]);
$lock = json_decode(file_get_contents(__DIR__ . '/../runtime-lock.json'), true, 32, JSON_THROW_ON_ERROR);
$seen = [];
foreach(new RecursiveIteratorIterator($phar) as $entry){
	if(!$entry->isFile()){ continue; }
	$name = substr($entry->getPathname(), strlen('phar://' . $phar->getPath() . '/'));
	if(!isset($lock['sha256'][$name]) || !hash_equals($lock['sha256'][$name], hash('sha256', $entry->getContent()))){
		throw new RuntimeException("Unexpected or modified runtime PHAR entry: $name");
	}
	$seen[$name] = true;
}
if(count($seen) !== count($lock['sha256'])){ throw new RuntimeException('Runtime PHAR is missing locked files'); }
echo json_encode(['passed' => true, 'files_checked' => count($seen)], JSON_THROW_ON_ERROR) . "\n";
