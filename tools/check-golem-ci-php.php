<?php

declare(strict_types=1);

$required = ["chunkutils2", "crypto", "encoding", "gmp", "igbinary", "leveldb", "mbstring",
	"morton", "openssl", "phar", "pmmpthread", "simplexml", "sockets", "yaml", "zip"];
$missing = array_values(array_filter($required, static fn(string $extension) => !extension_loaded($extension)));
$versions = ["chunkutils2" => ["0.3.1", "0.4.0"], "crypto" => ["0.3.1", "0.4.0"],
	"encoding" => ["1.0.0", "1.1.0"], "pmmpthread" => ["6.1.0", "7.0.0"]];
foreach($versions as $extension => [$minimum, $maximum]){
	$version = phpversion($extension);
	if($version !== false && (version_compare($version, $minimum, "<") || version_compare($version, $maximum, ">="))){
		$missing[] = "$extension version";
	}
}
if(PHP_VERSION_ID < 80400 || PHP_VERSION_ID >= 80500){ $missing[] = "PHP 8.4"; }
if($missing !== []){
	fwrite(STDERR, "Unsupported CI PHP runtime: " . implode(", ", $missing) . "\n");
	exit(1);
}
echo "PocketMine CI PHP prerequisites verified.\n";
