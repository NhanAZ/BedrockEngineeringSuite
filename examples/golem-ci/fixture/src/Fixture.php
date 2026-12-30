<?php

declare(strict_types=1);

namespace GolemCIFixture;

use pocketmine\command\Command;
use pocketmine\command\CommandSender;
use pocketmine\player\Player;
use pocketmine\plugin\PluginBase;

final class Fixture extends PluginBase{
	public function onCommand(CommandSender $sender, Command $command, string $label, array $args) : bool{
		if(!$sender instanceof Player){ return false; }
		if($command->getName() === "ci-check"){
			$sender->sendForm(new ConfirmationForm());
			return true;
		}
		if($command->getName() === "ci-permission"){
			$sender->sendMessage($sender->hasPermission("ci.fixture.use") ? "CI permission granted" : "CI permission denied");
			return true;
		}
		return false;
	}
}
