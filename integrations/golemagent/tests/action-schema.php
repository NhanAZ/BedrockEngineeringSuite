<?php

declare(strict_types=1);

namespace pocketmine\plugin {
	class PluginBase{}
}

namespace {
require dirname(__DIR__) . '/src/Actions.php';
require dirname(__DIR__) . '/src/Agent.php';

use BedrockDebugProxy\GolemAgent\Actions;
use BedrockDebugProxy\GolemAgent\Agent;

$schema = json_decode(file_get_contents(dirname(__DIR__, 3) . '/internal/golem/action-schema.json'), false, 128, JSON_THROW_ON_ERROR);
if($schema->{'$id'} !== Agent::ACTION_SCHEMA){ throw new RuntimeException('Unexpected action schema identity'); }
$session = (new ReflectionClass(Agent::class))->getConstant('SESSION_ACTIONS');
foreach($schema->oneOf as $entry){
	$name = substr($entry->{'$ref'}, strlen('#/$defs/action_'));
	$definition = $schema->{'$defs'}->{'action_' . $name};
	$fields = $definition->properties->args->properties ?? new stdClass();
	$expected = $session[$name] ?? Actions::METHODS[$name] ?? null;
	if($expected === null && ($definition->{'x-availability'} ?? null) === 'optional'){ continue; }
	if($expected === null || $definition->properties->op->const !== $name){
		throw new RuntimeException("Unknown common action $name");
	}
	$actual = array_keys((array) $fields);
	sort($actual);
	sort($expected);
	if($actual !== $expected){ throw new RuntimeException("Argument names differ for $name"); }
	$playerScoped = isset($definition->properties->player);
	if($playerScoped === isset($session[$name])){ throw new RuntimeException("Scope differs for $name"); }
}
echo "Golem shared action schema checks passed.\n";
}
