<?php

declare(strict_types=1);

if($argc !== 2 || ini_get("phar.readonly") === "1" || file_exists($argv[1])){
	fwrite(STDERR, "Supply a new output PHAR with phar.readonly=0.\n");
	exit(2);
}
$phar = new Phar($argv[1], 0, "GolemCIFixture.phar");
$phar->startBuffering();
foreach(["plugin.yml", "src/Fixture.php", "src/ConfirmationForm.php", "src/ConfirmedEvent.php"] as $file){
	$phar->addFile(__DIR__ . "/" . $file, $file);
}
$phar->setStub("<?php __HALT_COMPILER();");
$phar->setSignatureAlgorithm(Phar::SHA256);
$phar->stopBuffering();
