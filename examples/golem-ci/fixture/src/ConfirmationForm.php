<?php

declare(strict_types=1);

namespace GolemCIFixture;

use pocketmine\form\Form;
use pocketmine\player\Player;

final class ConfirmationForm implements Form{
	public function jsonSerialize() : array{
		return ["type" => "form", "title" => "CI confirmation", "content" => "Confirm the test", "buttons" => [["text" => "Confirm"]]];
	}

	public function handleResponse(Player $player, $data) : void{
		if($data !== 0){ return; }
		(new ConfirmedEvent())->call();
		$cancelled = new ConfirmedEvent();
		$cancelled->cancel();
		$cancelled->call();
		$player->sendMessage("CI confirmed");
	}
}
