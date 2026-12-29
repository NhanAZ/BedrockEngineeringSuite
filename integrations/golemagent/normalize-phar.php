<?php

declare(strict_types=1);

// PHP's Phar writer timestamps entries at build time. Normalize the manifest
// timestamps and recompute the SHA-256 integrity signature for reproducible output.
// Format: https://www.php.net/manual/en/phar.fileformat.phar.php
// Entries: https://www.php.net/manual/en/phar.fileformat.manifestfile.php
function readGolemSource(string $path): string{
	$source = file_get_contents($path);
	if($source === false){ throw new RuntimeException("Cannot read source: $path"); }
	return str_replace("\r\n", "\n", $source);
}

function normalizeGolemPhar(string $path): void{
	$bytes = file_get_contents($path);
	$stub = "<?php __HALT_COMPILER(); ?>\r\n";
	if($bytes === false || !str_starts_with($bytes, $stub) || strlen($bytes) < 64 ||
		substr($bytes, -8) !== pack('V', Phar::SHA256) . 'GBMB'){
		throw new RuntimeException('Unexpected PHAR format or signature');
	}
	$body = substr($bytes, 0, -40);
	if(!hash_equals(substr($bytes, -40, 32), hash('sha256', $body, true))){
		throw new RuntimeException('Invalid PHAR signature');
	}
	$offset = strlen($stub);
	$read = static function() use (&$offset, $body) : int{
		if($offset + 4 > strlen($body)){ throw new RuntimeException('Truncated PHAR manifest'); }
		$value = unpack('V', substr($body, $offset, 4))[1];
		$offset += 4;
		return $value;
	};
	$manifestLength = $read();
	$end = $offset + $manifestLength;
	$count = $read();
	$offset += 2; // API version
	$read(); // flags
	$aliasLength = $read();
	$offset += $aliasLength;
	$metadataLength = $read();
	$offset += $metadataLength;
	for($i = 0; $i < $count; ++$i){
		$nameLength = $read();
		$offset += $nameLength;
		$read(); // uncompressed size
		$timestamp = $offset;
		$read();
		$body = substr_replace($body, pack('V', 0), $timestamp, 4);
		$read(); // compressed size
		$read(); // CRC32
		$flagsOffset = $offset;
		$flags = $read();
		$body = substr_replace($body, pack('V', ($flags & ~0777) | 0644), $flagsOffset, 4);
		$fileMetadataLength = $read();
		$offset += $fileMetadataLength;
	}
	if($offset !== $end || $end > strlen($body)){ throw new RuntimeException('Invalid PHAR manifest length'); }
	$output = $body . hash('sha256', $body, true) . pack('V', Phar::SHA256) . 'GBMB';
	if(file_put_contents($path, $output, LOCK_EX) !== strlen($output)){ throw new RuntimeException('Cannot normalize PHAR'); }
}
