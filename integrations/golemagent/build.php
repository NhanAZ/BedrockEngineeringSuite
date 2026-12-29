<?php

declare(strict_types=1);

// No downloads or source execution. Package only this companion plugin.
if($argc !== 2 || ini_get('phar.readonly') === '1'){
	fwrite(STDERR, "Usage: php -d phar.readonly=0 integrations/golemagent/build.php OUTPUT.phar\n");
	exit(2);
}
$output = $argv[1];
if(file_exists($output)){ throw new RuntimeException('Output already exists. Choose another output path.'); }
require __DIR__ . '/normalize-phar.php';
$phar = new Phar($output, 0, 'GolemAgent.phar');
$phar->startBuffering();
$phar->addFromString('plugin.yml', readGolemSource(__DIR__ . '/plugin.yml'));
$phar->addFromString('LICENSE', readGolemSource(dirname(__DIR__, 2) . '/LICENSE'));
$phar->addFromString('runtime-lock.json', readGolemSource(__DIR__ . '/runtime-lock.json'));
$phar->addFromString('action-schema.json', readGolemSource(dirname(__DIR__, 2) . '/internal/golem/action-schema.json'));
$phar->addFromString('GOLEM-LICENSE.txt', readGolemSource(__DIR__ . '/GOLEM-LICENSE.txt'));
foreach(['Agent', 'Actions', 'View', 'Personality', 'Behaviour'] as $class){
	$phar->addFromString('src/' . $class . '.php', readGolemSource(__DIR__ . '/src/' . $class . '.php'));
}
$phar->setStub('<?php __HALT_COMPILER();');
$phar->setSignatureAlgorithm(Phar::SHA256);
$phar->stopBuffering();
unset($phar);
normalizeGolemPhar($output);
echo "Built $output\n";
