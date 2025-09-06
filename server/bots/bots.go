package bots

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	"github.com/evgeniiandronov/models"
)

type BotManager struct{}

func NewBotManager() *BotManager {
	return &BotManager{}
}

func (bm *BotManager) CreateBot(room *models.Room, botID string) *models.Bot {
	// Создаем базового игрока для бота
	player := &models.Player{
		ID:          botID,
		Username:    fmt.Sprintf("Bot_%d", rand.Intn(1000)),
		X:           100 + rand.Float64()*(room.Width-200),
		Y:           100 + rand.Float64()*(room.Height-200),
		HP:          150, // Уменьшили HP ботов
		MaxHP:       150,
		Coins:       0,
		Abilities:   make(map[string]models.Ability),
		Cooldowns:   make(map[string]int64),
		IsInvisible: false,
		RoomID:      room.ID,
		IsBot:       true,
	}

	player.TargetX = player.X
	player.TargetY = player.Y

	// Даем боту случайную атакующую способность
	attackAbilities := []models.AbilityType{models.LaserShot, models.KnifeThrow}
	chosenAbility := attackAbilities[rand.Intn(len(attackAbilities))]

	ability := models.DefaultAbilities[chosenAbility]
	ability.Key = "bot_attack"
	ability.Cooldown = 2000 // Увеличили кулдаун для ботов (они стреляют реже)
	player.Abilities["bot_attack"] = ability

	// Создаем патрульный маршрут
	patrolPath := bm.generatePatrolPath(room, player.X, player.Y)

	bot := &models.Bot{
		Player:      player,
		AIState:     "patrol",
		Target:      nil,
		LastAI:      time.Now(),
		PatrolPath:  patrolPath,
		CurrentPath: 0,
	}

	return bot
}

func (bm *BotManager) generatePatrolPath(room *models.Room, startX, startY float64) []models.Point {
	path := make([]models.Point, 4)

	// Создаем квадратный маршрут вокруг стартовой позиции
	radius := 100.0

	path[0] = models.Point{X: startX + radius, Y: startY}
	path[1] = models.Point{X: startX, Y: startY + radius}
	path[2] = models.Point{X: startX - radius, Y: startY}
	path[3] = models.Point{X: startX, Y: startY - radius}

	// Проверяем границы комнаты
	for i := range path {
		if path[i].X < 50 {
			path[i].X = 50
		}
		if path[i].X > room.Width-50 {
			path[i].X = room.Width - 50
		}
		if path[i].Y < 50 {
			path[i].Y = 50
		}
		if path[i].Y > room.Height-50 {
			path[i].Y = room.Height - 50
		}
	}

	return path
}

func (bm *BotManager) UpdateBotAI(bot *models.Bot, room *models.Room) {
	now := time.Now()

	// Обновляем ИИ каждые 200мс (замедлили)
	if now.Sub(bot.LastAI) < 200*time.Millisecond {
		return
	}
	bot.LastAI = now

	// Ищем ближайшего игрока
	nearestPlayer := bm.findNearestPlayer(bot, room)

	switch bot.AIState {
	case "patrol":
		if nearestPlayer != nil {
			distance := bm.getDistance(bot.Player, nearestPlayer)
			if distance < 250 { // Увеличили радиус обнаружения
				bot.AIState = "chase"
				bot.Target = nearestPlayer
			} else {
				bm.updatePatrol(bot)
			}
		} else {
			bm.updatePatrol(bot)
		}

	case "chase":
		if nearestPlayer == nil || bm.getDistance(bot.Player, nearestPlayer) > 300 {
			// Потеряли цель
			bot.AIState = "patrol"
			bot.Target = nil
		} else {
			bot.Target = nearestPlayer
			bm.updateChase(bot, room)
		}
	}
}

func (bm *BotManager) findNearestPlayer(bot *models.Bot, room *models.Room) *models.Player {
	var nearest *models.Player
	minDistance := math.MaxFloat64

	for _, player := range room.Players {
		if player.IsInvisible || player.HP <= 0 || player.IsBot {
			continue // Боты не атакуют других ботов
		}

		distance := bm.getDistance(bot.Player, player)
		if distance < minDistance {
			minDistance = distance
			nearest = player
		}
	}

	return nearest
}

func (bm *BotManager) getDistance(p1, p2 *models.Player) float64 {
	return math.Sqrt(math.Pow(p1.X-p2.X, 2) + math.Pow(p1.Y-p2.Y, 2))
}

func (bm *BotManager) updatePatrol(bot *models.Bot) {
	if len(bot.PatrolPath) == 0 {
		return
	}

	currentTarget := bot.PatrolPath[bot.CurrentPath]
	distance := math.Sqrt(math.Pow(bot.X-currentTarget.X, 2) + math.Pow(bot.Y-currentTarget.Y, 2))

	if distance < 30 {
		// Достигли точки патруля, переходим к следующей
		bot.CurrentPath = (bot.CurrentPath + 1) % len(bot.PatrolPath)
		currentTarget = bot.PatrolPath[bot.CurrentPath]
	}

	bot.TargetX = currentTarget.X
	bot.TargetY = currentTarget.Y
}

func (bm *BotManager) updateChase(bot *models.Bot, room *models.Room) {
	if bot.Target == nil {
		return
	}

	distance := bm.getDistance(bot.Player, bot.Target)

	// Если близко к цели, атакуем
	if distance < 180 { // Увеличили дистанцию атаки
		bm.tryAttack(bot, room)

		// Двигаемся к цели, но не слишком близко
		if distance > 80 { // Уменьшили минимальную дистанцию
			bot.TargetX = bot.Target.X
			bot.TargetY = bot.Target.Y
		}
	} else {
		// Преследуем цель
		bot.TargetX = bot.Target.X
		bot.TargetY = bot.Target.Y
	}
}

func (bm *BotManager) tryAttack(bot *models.Bot, room *models.Room) {
	if bot.Target == nil {
		return
	}

	// Проверяем кулдаун атаки
	now := time.Now().UnixMilli()
	if cooldownEnd, exists := bot.Cooldowns["bot_attack"]; exists && now < cooldownEnd {
		return
	}

	ability, exists := bot.Abilities["bot_attack"]
	if !exists {
		return
	}

	distance := bm.getDistance(bot.Player, bot.Target)
	if distance <= ability.Range {
		// Атакуем!
		bot.Cooldowns["bot_attack"] = now + int64(ability.Cooldown)

		// Создаем снаряд
		projectileID := fmt.Sprintf("bot_%s_%d", bot.ID, time.Now().UnixNano())

		projectile := &models.Projectile{
			ID:      projectileID,
			Type:    ability.Type,
			X:       bot.X,
			Y:       bot.Y,
			TargetX: bot.Target.X,
			TargetY: bot.Target.Y,
			Speed:   600,
			Damage:  ability.Damage,
			OwnerID: bot.ID,
			Created: time.Now(),
		}

		room.Projectiles[projectileID] = projectile
	}
}

func (bm *BotManager) SpawnBotsInRoom(room *models.Room, count int) {
	for i := 0; i < count; i++ {
		botID := fmt.Sprintf("bot_%s_%d", room.ID, i)

		// Проверяем, не существует ли уже бот с таким ID
		if _, exists := room.Bots[botID]; exists {
			continue
		}

		bot := bm.CreateBot(room, botID)
		room.Bots[botID] = bot
	}
}
