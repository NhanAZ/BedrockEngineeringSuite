<?php

declare(strict_types=1);

namespace GolemCIFixture;

use pocketmine\event\Event;
use pocketmine\event\Cancellable;
use pocketmine\event\CancellableTrait;

final class ConfirmedEvent extends Event implements Cancellable{
	use CancellableTrait;
}
