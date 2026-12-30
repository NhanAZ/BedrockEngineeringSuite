<?php

declare(strict_types=1);

namespace GreetingPlugin;

use pocketmine\command\Command;
use pocketmine\command\CommandSender;
use pocketmine\plugin\PluginBase;

final class Main extends PluginBase{
	public function onCommand(CommandSender $sender, Command $command, string $label, array $args) : bool{
		if($command->getName() !== "greet"){ return false; }
		$sender->sendMessage("Hello from GreetingPlugin");
		return true;
	}
}
