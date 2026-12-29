<?php

declare(strict_types=1);

namespace pocketmine\plugin {
	class PluginBase{
		public static string $directory;
		public function getDataFolder() : string{ return self::$directory; }
		public function getDescription() : object{ return new class{ public function getVersion() : string{ return 'test'; } }; }
		public function getServer() : object{ return new class{
			public function getName() : string{ return 'fixture'; }
			public function getPocketMineVersion() : string{ return '5.0'; }
			public function getTick() : int{ return 42; }
		}; }
	}
}

namespace {
	require dirname(__DIR__) . '/src/Actions.php';
	require dirname(__DIR__) . '/src/View.php';
	require dirname(__DIR__) . '/src/Agent.php';

	use BedrockDebugProxy\GolemAgent\Agent;
	use pocketmine\plugin\PluginBase;

	$directory = sys_get_temp_dir() . DIRECTORY_SEPARATOR . 'golem-adapter-' . bin2hex(random_bytes(12)) . DIRECTORY_SEPARATOR;
	if(!mkdir($directory . 'responses', 0700, true) || !mkdir($directory . 'requests', 0700)){ throw new RuntimeException('Cannot create fixture directory'); }
	PluginBase::$directory = $directory;
	try{
		$agent = new Agent();
		$set = static function(string $name, mixed $value) use ($agent) : void{ (new ReflectionProperty(Agent::class, $name))->setValue($agent, $value); };
		$invoke = static fn(string $name, mixed ...$args) => (new ReflectionMethod(Agent::class, $name))->invoke($agent, ...$args);
		$set('boot', 'fixture-boot');
		$set('started', hrtime(true));
		$set('journal', $directory . 'journal.jsonl');
		$adapter = $invoke('adapter');
		if($adapter['schema'] !== Agent::ADAPTER_SCHEMA || $adapter['server']['version'] !== '5.0' || !in_array('spawn', $adapter['capabilities']['session_actions'], true)){
			throw new RuntimeException('Invalid adapter handshake');
		}
		foreach([Agent::ADAPTER_SCHEMA, Agent::SCHEMA] as $i => $schema){
			$set('active', ['schema' => $schema, 'transport_id' => (string) $i, 'request' => ['id' => 'step']]);
			$invoke('finish', null, new InvalidArgumentException('fixture failure'));
			$response = json_decode(file_get_contents($directory . "responses/$i.json"), true, 32, JSON_THROW_ON_ERROR);
			if($response['schema'] !== $schema || $response['ok'] !== false || $response['id'] !== 'step'){
				throw new RuntimeException('Invalid reply identity');
			}
			if($i === 0 && ($response['adapter_id'] !== Agent::ADAPTER_ID || $response['failure']['code'] !== 'invalid_argument')){
				throw new RuntimeException('Invalid typed failure');
			}
		}
		$cases = [
			['list', 'fixture-boot', 30000, false, null],
			['unknown', 'fixture-boot', 30000, false, 'unsupported_action'],
			['list', 'old-boot', 30000, false, 'identity_mismatch'],
			['list', 'fixture-boot', -1000, false, 'deadline_exceeded'],
			['list', 'fixture-boot', 30000, true, 'cancelled']
		];
		foreach($cases as $i => [$op, $boot, $budget, $cancelled, $failure]){
			$id = sprintf('00000000-0000-4000-8000-%012d', $i + 1);
			$envelope = ['schema' => Agent::ADAPTER_SCHEMA, 'adapter_id' => Agent::ADAPTER_ID,
				'boot' => $boot, 'transport_id' => $id, 'deadline_unix_ms' => (int) floor(microtime(true) * 1000) + $budget,
				'request' => ['id' => 'case-' . $i, 'op' => $op]];
			file_put_contents($directory . "requests/$id.json", json_encode($envelope, JSON_THROW_ON_ERROR));
			if($cancelled){ file_put_contents($directory . "requests/$id.cancel", 'cancelled'); }
			$invoke('pump');
			$reply = json_decode(file_get_contents($directory . "responses/$id.json"), true, 32, JSON_THROW_ON_ERROR);
			if($reply['id'] !== 'case-' . $i || $reply['ok'] !== ($failure === null) || ($reply['failure']['code'] ?? null) !== $failure){
				throw new RuntimeException("Invalid conformance reply for $op");
			}
			if(!is_file($directory . "requests/$id.json.claimed")){ throw new RuntimeException('Request was not claimed'); }
		}
		$events = file($directory . 'journal.jsonl', FILE_IGNORE_NEW_LINES);
		$expectedKinds = ['response', 'response'];
		foreach($cases as $_){ array_push($expectedKinds, 'request', 'response'); }
		if(count($events) !== count($expectedKinds)){ throw new RuntimeException('Unexpected journal length'); }
		$elapsed = -1;
		foreach($events as $index => $line){
			$event = json_decode($line, true, 32, JSON_THROW_ON_ERROR);
			if($event['adapter_schema'] !== Agent::ADAPTER_SCHEMA || $event['adapter_id'] !== Agent::ADAPTER_ID ||
				$event['boot'] !== 'fixture-boot' || $event['sequence'] !== $index + 1 ||
				$event['kind'] !== $expectedKinds[$index] || (int) $event['elapsed_nano'] < $elapsed){
				throw new RuntimeException('Invalid journal envelope');
			}
			$elapsed = (int) $event['elapsed_nano'];
		}
		// Invalid local input must remain available for inspection and must not
		// disable the mailbox or execute on a later tick.
		$invalidFiles = [
			'bad-name.json' => '{}',
			'00000000-0000-4000-8000-000000000006.json' => '{',
			'00000000-0000-4000-8000-000000000007.json' => str_repeat('x', 1048577),
			'00000000-0000-4000-8000-000000000008.json' => '{"transport_id":"wrong"}'
		];
		foreach($invalidFiles as $file => $content){
			file_put_contents($directory . 'requests/' . $file, $content);
			$invoke('pump');
			if(file_get_contents($directory . 'requests/' . $file . '.claimed') !== $content){ throw new RuntimeException('Rejected request was not preserved'); }
		}
		$rejected = array_slice(file($directory . 'journal.jsonl', FILE_IGNORE_NEW_LINES), count($events));
		foreach($rejected as $line){
			if(json_decode($line, true, 32, JSON_THROW_ON_ERROR)['kind'] !== 'request.rejected'){ throw new RuntimeException('Missing rejection evidence'); }
		}
		if(count($rejected) !== count($invalidFiles)){ throw new RuntimeException('Missing rejected requests'); }
		$duplicate = '00000000-0000-4000-8000-000000000008.json';
		file_put_contents($directory . 'requests/' . $duplicate, 'duplicate');
		$invoke('pump');
		$copies = glob($directory . 'requests/' . $duplicate . '.duplicate-*.claimed');
		if(count($copies) !== 1 || file_get_contents($copies[0]) !== 'duplicate' ||
			file_get_contents($directory . 'requests/' . $duplicate . '.claimed') !== $invalidFiles[$duplicate]){
			throw new RuntimeException('Duplicate request overwrote evidence');
		}
		$id = '00000000-0000-4000-8000-000000000009';
		file_put_contents($directory . "requests/$id.json", json_encode(['schema' => Agent::ADAPTER_SCHEMA, 'adapter_id' => Agent::ADAPTER_ID,
			'boot' => 'fixture-boot', 'transport_id' => $id, 'deadline_unix_ms' => (int) (microtime(true) * 1000) + 30000,
			'request' => ['id' => 'after-rejection', 'op' => 'list']], JSON_THROW_ON_ERROR));
		$invoke('pump');
		if(!json_decode(file_get_contents($directory . "responses/$id.json"), true, 32, JSON_THROW_ON_ERROR)['ok']){ throw new RuntimeException('Mailbox did not recover'); }
	}finally{
		foreach(array_keys($invalidFiles ?? []) as $file){
			foreach(['', '.claimed'] as $suffix){ if(is_file($directory . 'requests/' . $file . $suffix)){ unlink($directory . 'requests/' . $file . $suffix); } }
			foreach(glob($directory . 'requests/' . $file . '.duplicate-*.claimed') ?: [] as $copy){ unlink($copy); }
		}
		foreach(["requests/$id.json", "requests/$id.json.claimed", "responses/$id.json"] as $file){
			if(is_file($directory . $file)){ unlink($directory . $file); }
		}
		foreach(['responses/0.json', 'responses/1.json', 'journal.jsonl'] as $file){ if(is_file($directory . $file)){ unlink($directory . $file); } }
		foreach($cases ?? [] as $i => $_){
			$id = sprintf('00000000-0000-4000-8000-%012d', $i + 1);
			foreach(["requests/$id.json", "requests/$id.json.claimed", "requests/$id.cancel", "responses/$id.json"] as $file){
				if(is_file($directory . $file)){ unlink($directory . $file); }
			}
		}
		rmdir($directory . 'requests');
		rmdir($directory . 'responses');
		rmdir($directory);
	}
	echo "Golem adapter contract checks passed.\n";
}
