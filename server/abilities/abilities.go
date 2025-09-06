package abilities

import (
	"fmt"
	"math"
	"time"

	"github.com/evgeniiandronov/models"
)

type AbilityManager struct{}

func NewAbilityManager() *AbilityManager {
	return &AbilityManager{}
}

func (am *AbilityManager) UseAbilityByKey(player *models.Player, abilityKey string, targetX, targetY float64, room *models.Room) error {
	ability, exists := player.Abilities[abilityKey]
	if !exists {
		return fmt.Errorf("ability not found for key %s", abilityKey)
	}

	// Проверяем кулдаун
	now := time.Now().UnixMilli()
	if cooldownEnd, exists := player.Cooldowns[abilityKey]; exists && now < cooldownEnd {
		return fmt.Errorf("ability on cooldown")
	}

	// Проверяем дистанцию только для Vampirism (Flash обрабатывает дистанцию самостоятельно)
	if ability.Range > 0 && ability.Type == models.Vampirism {
		distance := math.Sqrt(math.Pow(targetX-player.X, 2) + math.Pow(targetY-player.Y, 2))
		if distance > ability.Range {
			return fmt.Errorf("target too far")
		}
	}

	// Устанавливаем кулдаун
	player.Cooldowns[abilityKey] = now + int64(ability.Cooldown)

	// Выполняем способность по типу
	return am.executeAbilityByType(player, ability, targetX, targetY, room)
}

func (am *AbilityManager) UseAbility(player *models.Player, abilityType string, targetX, targetY float64, room *models.Room) error {
	ability, exists := player.Abilities[abilityType]
	if !exists {
		return fmt.Errorf("ability not found")
	}

	// Проверяем кулдаун
	now := time.Now().UnixMilli()
	if cooldownEnd, exists := player.Cooldowns[abilityType]; exists && now < cooldownEnd {
		return fmt.Errorf("ability on cooldown")
	}

	// Проверяем дистанцию для способностей с дальностью
	if ability.Range > 0 {
		distance := math.Sqrt(math.Pow(targetX-player.X, 2) + math.Pow(targetY-player.Y, 2))
		if distance > ability.Range {
			return fmt.Errorf("target too far")
		}
	}

	// Устанавливаем кулдаун
	player.Cooldowns[abilityType] = now + int64(ability.Cooldown)

	// Выполняем способность
	return am.executeAbilityByType(player, ability, targetX, targetY, room)
}

func (am *AbilityManager) executeAbilityByType(player *models.Player, ability models.Ability, targetX, targetY float64, room *models.Room) error {
	switch ability.Type {
	case models.LaserShot:
		return am.useLaserShot(player, targetX, targetY, room, ability)
	case models.KnifeThrow:
		return am.useKnifeThrow(player, targetX, targetY, room, ability)
	case models.Vampirism:
		return am.useVampirism(player, targetX, targetY, room, ability)
	case models.Heal:
		return am.useHeal(player, ability)
	case models.Flash:
		return am.useFlash(player, targetX, targetY, ability)
	case models.Shadow:
		return am.useShadow(player, ability)
	default:
		return fmt.Errorf("unknown ability type: %s", ability.Type)
	}
}

func (am *AbilityManager) useLaserShot(player *models.Player, targetX, targetY float64, room *models.Room, ability models.Ability) error {
	projectileID := fmt.Sprintf("laser_%s_%d", player.ID, time.Now().UnixNano())

	projectile := &models.Projectile{
		ID:      projectileID,
		Type:    models.LaserShot,
		X:       player.X,
		Y:       player.Y,
		TargetX: targetX,
		TargetY: targetY,
		Speed:   800, // пикселей в секунду
		Damage:  ability.Damage,
		OwnerID: player.ID,
		Created: time.Now(),
	}

	room.Projectiles[projectileID] = projectile
	return nil
}

func (am *AbilityManager) useKnifeThrow(player *models.Player, targetX, targetY float64, room *models.Room, ability models.Ability) error {
	projectileID := fmt.Sprintf("knife_%s_%d", player.ID, time.Now().UnixNano())

	projectile := &models.Projectile{
		ID:      projectileID,
		Type:    models.KnifeThrow,
		X:       player.X,
		Y:       player.Y,
		TargetX: targetX,
		TargetY: targetY,
		Speed:   600,
		Damage:  ability.Damage,
		OwnerID: player.ID,
		Created: time.Now(),
	}

	room.Projectiles[projectileID] = projectile
	return nil
}

func (am *AbilityManager) useVampirism(player *models.Player, targetX, targetY float64, room *models.Room, ability models.Ability) error {
	// Находим цель в указанной точке в радиусе попадания
	var target *models.Player
	hitRadius := 30.0 // Радиус попадания

	// Проверяем игроков
	for _, otherPlayer := range room.Players {
		if otherPlayer.ID == player.ID || otherPlayer.IsInvisible {
			continue
		}

		// Проверяем дистанцию до игрока от точки прицеливания
		distanceToTarget := math.Sqrt(math.Pow(otherPlayer.X-targetX, 2) + math.Pow(otherPlayer.Y-targetY, 2))
		if distanceToTarget <= hitRadius {
			target = otherPlayer
			break
		}
	}

	// Проверяем ботов
	if target == nil {
		for _, bot := range room.Bots {
			if bot.IsInvisible {
				continue
			}

			distanceToTarget := math.Sqrt(math.Pow(bot.X-targetX, 2) + math.Pow(bot.Y-targetY, 2))
			if distanceToTarget <= hitRadius {
				target = bot.Player
				break
			}
		}
	}

	if target != nil {
		// Создаем снаряд вампиризма (красный шарик, летящий от цели к игроку)
		projectileID := fmt.Sprintf("vampirism_%d_%d", player.ID, time.Now().UnixNano())
		projectile := &models.Projectile{
			ID:      projectileID,
			Type:    "vampirism",
			X:       target.X,
			Y:       target.Y,
			TargetX: player.X,
			TargetY: player.Y,
			Speed:   400,
			Damage:  ability.Damage,
			OwnerID: player.ID,
			IsHeal:  true, // Специальный флаг для лечения
		}

		// Наносим урон цели
		target.HP -= ability.Damage
		if target.HP < 0 {
			target.HP = 0
		}

		// Восстанавливаем здоровье игроку (50% от нанесенного урона)
		healAmount := ability.Damage / 2
		player.HP += healAmount
		if player.HP > player.MaxHP {
			player.HP = player.MaxHP
		}

		// Добавляем снаряд в комнату
		room.Projectiles[projectileID] = projectile

		// Если цель умерла, даем коины
		if target.HP == 0 && !target.IsBot {
			player.Coins += 10
			am.respawnPlayer(target, room)
		} else if target.HP == 0 && target.IsBot {
			player.Coins += 5
			// Найдем соответствующего бота
			for _, bot := range room.Bots {
				if bot.Player == target {
					am.respawnBot(bot, room)
					break
				}
			}
		}
	}

	return nil
}

func (am *AbilityManager) useHeal(player *models.Player, ability models.Ability) error {
	healAmount := int(float64(player.MaxHP) * 0.3) // 30% от максимального HP
	player.HP += healAmount
	if player.HP > player.MaxHP {
		player.HP = player.MaxHP
	}
	return nil
}

func (am *AbilityManager) useFlash(player *models.Player, targetX, targetY float64, ability models.Ability) error {
	// Вычисляем направление от игрока к цели
	dx := targetX - player.X
	dy := targetY - player.Y

	// Вычисляем расстояние
	distance := math.Sqrt(dx*dx + dy*dy)

	// Если расстояние меньше максимального, телепортируемся в точку клика
	if distance <= ability.Range {
		player.X = targetX
		player.Y = targetY
	} else {
		// Иначе телепортируемся на максимальное расстояние в направлении клика
		ratio := ability.Range / distance
		newX := player.X + dx*ratio
		newY := player.Y + dy*ratio

		// Проверяем границы карты (предполагаем размер 2000x1500)
		if newX < 0 {
			newX = 0
		} else if newX > 2000 {
			newX = 2000
		}

		if newY < 0 {
			newY = 0
		} else if newY > 1500 {
			newY = 1500
		}

		player.X = newX
		player.Y = newY
	}

	player.TargetX = player.X
	player.TargetY = player.Y
	return nil
}

func (am *AbilityManager) useShadow(player *models.Player, ability models.Ability) error {
	player.IsInvisible = true
	player.InvisibleUntil = time.Now().Add(3 * time.Second).UnixMilli()
	return nil
}

func (am *AbilityManager) UpdateProjectiles(room *models.Room, deltaTime float64) {
	toRemove := []string{}

	for projectileID, projectile := range room.Projectiles {
		// Движение снаряда
		dx := projectile.TargetX - projectile.X
		dy := projectile.TargetY - projectile.Y
		distance := math.Sqrt(dx*dx + dy*dy)

		if distance < 5 { // Снаряд достиг цели
			toRemove = append(toRemove, projectileID)
			continue
		}

		// Нормализуем направление и двигаем снаряд
		moveDistance := projectile.Speed * deltaTime
		projectile.X += (dx / distance) * moveDistance
		projectile.Y += (dy / distance) * moveDistance

		// Проверяем столкновения с игроками
		hit := false
		for _, player := range room.Players {
			if player.ID == projectile.OwnerID || player.IsInvisible || player.IsBot {
				continue
			}

			playerDistance := math.Sqrt(math.Pow(player.X-projectile.X, 2) + math.Pow(player.Y-projectile.Y, 2))
			if playerDistance < 20 { // Радиус попадания
				// Попадание!
				player.HP -= projectile.Damage
				if player.HP < 0 {
					player.HP = 0
				}

				// Если игрок умер, даем коины стрелку
				if player.HP == 0 {
					// Ищем владельца снаряда среди игроков
					var owner *models.Player
					for _, p := range room.Players {
						if p.ID == projectile.OwnerID {
							owner = p
							break
						}
					}

					if owner != nil {
						owner.Coins += 15 // Больше монет за игрока чем за бота
						fmt.Printf("PvP KILL: Player %s killed player %s, got 15 coins (total: %d)\n", owner.Username, player.Username, owner.Coins)
					} else {
						// Проверяем, не бот ли это
						isFromBot := false
						for _, bot := range room.Bots {
							if bot.ID == projectile.OwnerID {
								isFromBot = true
								fmt.Printf("BOT KILL: Bot %s killed player %s\n", bot.Username, player.Username)
								break
							}
						}
						if !isFromBot {
							fmt.Printf("PvP KILL: Owner not found for projectile (OwnerID: %s)\n", projectile.OwnerID)
						}
					}
					am.respawnPlayer(player, room)
				}

				hit = true
				break
			}
		}

		// Проверяем столкновения с ботами (только если снаряд от игрока)
		if !hit {
			// Проверяем, что снаряд от игрока, а не от бота
			isFromBot := false
			for _, bot := range room.Bots {
				if bot.ID == projectile.OwnerID {
					isFromBot = true
					break
				}
			}

			if !isFromBot { // Только снаряды игроков могут попадать в ботов
				for _, bot := range room.Bots {
					if bot.IsInvisible {
						continue
					}

					botDistance := math.Sqrt(math.Pow(bot.X-projectile.X, 2) + math.Pow(bot.Y-projectile.Y, 2))
					if botDistance < 20 {
						bot.HP -= projectile.Damage
						if bot.HP < 0 {
							bot.HP = 0
						}

						if bot.HP == 0 {
							// Ищем владельца снаряда среди игроков
							var owner *models.Player
							for _, p := range room.Players {
								if p.ID == projectile.OwnerID {
									owner = p
									break
								}
							}

							if owner != nil {
								owner.Coins += 5
								fmt.Printf("Player %s killed bot %s, got 5 coins (total: %d)\n", owner.Username, bot.Username, owner.Coins)
							}
							am.respawnBot(bot, room)
						}

						hit = true
						break
					}
				}
			}
		}

		if hit {
			toRemove = append(toRemove, projectileID)
		}

		// Удаляем старые снаряды (через 3 секунды)
		if time.Since(projectile.Created) > 3*time.Second {
			toRemove = append(toRemove, projectileID)
		}
	}

	// Удаляем снаряды
	for _, id := range toRemove {
		delete(room.Projectiles, id)
	}
}

func (am *AbilityManager) UpdateInvisibility(room *models.Room) {
	now := time.Now().UnixMilli()

	for _, player := range room.Players {
		if player.IsInvisible && now > player.InvisibleUntil {
			player.IsInvisible = false
		}
	}

	for _, bot := range room.Bots {
		if bot.IsInvisible && now > bot.InvisibleUntil {
			bot.IsInvisible = false
		}
	}
}

func (am *AbilityManager) respawnPlayer(player *models.Player, room *models.Room) {
	player.HP = player.MaxHP
	// Случайная позиция возрождения
	player.X = 100 + float64(time.Now().UnixNano()%int64(room.Width-200))
	player.Y = 100 + float64(time.Now().UnixNano()%int64(room.Height-200))
	player.TargetX = player.X
	player.TargetY = player.Y
}

func (am *AbilityManager) respawnBot(bot *models.Bot, room *models.Room) {
	bot.HP = bot.MaxHP
	bot.X = 100 + float64(time.Now().UnixNano()%int64(room.Width-200))
	bot.Y = 100 + float64(time.Now().UnixNano()%int64(room.Height-200))
	bot.TargetX = bot.X
	bot.TargetY = bot.Y
	fmt.Printf("Bot %s respawned at %.1f, %.1f\n", bot.Username, bot.X, bot.Y)
}
