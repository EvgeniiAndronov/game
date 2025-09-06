package rooms

import (
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/evgeniiandronov/models"
)

type RoomManager struct {
	rooms   map[string]*models.Room
	players map[string]*models.Player
	mutex   sync.RWMutex
}

func NewRoomManager() *RoomManager {
	rm := &RoomManager{
		rooms:   make(map[string]*models.Room),
		players: make(map[string]*models.Player),
	}

	// Создаем лобби по умолчанию
	lobby := rm.CreateRoom("lobby", "Lobby", 50)
	lobby.Width = 1200
	lobby.Height = 800

	return rm
}

func (rm *RoomManager) CreateRoom(id, name string, maxPlayers int) *models.Room {
	rm.mutex.Lock()
	defer rm.mutex.Unlock()

	room := &models.Room{
		ID:          id,
		Name:        name,
		MaxPlayers:  maxPlayers,
		Players:     make(map[string]*models.Player),
		Bots:        make(map[string]*models.Bot),
		Projectiles: make(map[string]*models.Projectile),
		Width:       2000, // Большая карта
		Height:      1500,
		CreatedAt:   time.Now(),
	}

	rm.rooms[id] = room
	return room
}

func (rm *RoomManager) GetRoom(roomID string) (*models.Room, bool) {
	rm.mutex.RLock()
	defer rm.mutex.RUnlock()

	room, exists := rm.rooms[roomID]
	return room, exists
}

func (rm *RoomManager) GetRooms() map[string]*models.Room {
	rm.mutex.RLock()
	defer rm.mutex.RUnlock()

	rooms := make(map[string]*models.Room)
	for id, room := range rm.rooms {
		rooms[id] = room
	}
	return rooms
}

func (rm *RoomManager) JoinRoom(roomID string, player *models.Player) error {
	rm.mutex.Lock()
	defer rm.mutex.Unlock()

	room, exists := rm.rooms[roomID]
	if !exists {
		return fmt.Errorf("room not found")
	}

	if len(room.Players) >= room.MaxPlayers {
		return fmt.Errorf("room is full")
	}

	// Удаляем игрока из предыдущей комнаты
	if player.RoomID != "" {
		if oldRoom, exists := rm.rooms[player.RoomID]; exists {
			oldRoom.Mutex.Lock()
			delete(oldRoom.Players, player.ID)
			oldRoom.Mutex.Unlock()
		}
	}

	// Инициализируем игрока для боевой системы
	player.RoomID = roomID
	player.X = 400 + float64((len(room.Players)%5)*50) // Разбрасываем игроков
	player.Y = 300 + float64((len(room.Players)/5)*50)
	player.TargetX = player.X
	player.TargetY = player.Y
	player.HP = 100
	player.MaxHP = 100
	player.Coins = 20 // Стартовые коины

	if player.Abilities == nil {
		player.Abilities = make(map[string]models.Ability)
	}
	if player.Cooldowns == nil {
		player.Cooldowns = make(map[string]int64)
	}

	room.Mutex.Lock()
	room.Players[player.ID] = player
	room.Mutex.Unlock()
	rm.players[player.ID] = player

	return nil
}

func (rm *RoomManager) LeaveRoom(playerID string) {
	rm.mutex.Lock()
	defer rm.mutex.Unlock()

	player, exists := rm.players[playerID]
	if !exists {
		return
	}

	if room, exists := rm.rooms[player.RoomID]; exists {
		room.Mutex.Lock()
		delete(room.Players, playerID)
		room.Mutex.Unlock()
	}

	delete(rm.players, playerID)
}

func (rm *RoomManager) UpdatePlayerPosition(playerID string, targetX, targetY float64) {
	rm.mutex.Lock()
	defer rm.mutex.Unlock()

	player, exists := rm.players[playerID]
	if !exists {
		return
	}

	// Проверяем границы комнаты
	room, roomExists := rm.rooms[player.RoomID]
	if roomExists {
		if targetX < 0 {
			targetX = 0
		}
		if targetX > room.Width {
			targetX = room.Width
		}
		if targetY < 0 {
			targetY = 0
		}
		if targetY > room.Height {
			targetY = room.Height
		}
	}

	player.TargetX = targetX
	player.TargetY = targetY
	player.LastSeen = time.Now()
}

func (rm *RoomManager) UpdatePositions() {
	rm.mutex.Lock()
	defer rm.mutex.Unlock()

	for _, player := range rm.players {
		speed := 3.0 // Пикселей за кадр (16ms)
		dx := player.TargetX - player.X
		dy := player.TargetY - player.Y
		dist := math.Sqrt(dx*dx + dy*dy)

		if dist > speed {
			player.X += dx / dist * speed
			player.Y += dy / dist * speed
		} else {
			player.X = player.TargetX
			player.Y = player.TargetY
		}
	}

	// Обновляем позиции ботов
	for _, room := range rm.rooms {
		for _, bot := range room.Bots {
			speed := 2.0 // Боты медленнее игроков
			dx := bot.TargetX - bot.X
			dy := bot.TargetY - bot.Y
			dist := math.Sqrt(dx*dx + dy*dy)

			if dist > speed {
				bot.X += dx / dist * speed
				bot.Y += dy / dist * speed
			} else {
				bot.X = bot.TargetX
				bot.Y = bot.TargetY
			}
		}
	}
}

func (rm *RoomManager) RemoveInactivePlayers(timeout time.Duration) []string {
	rm.mutex.Lock()
	defer rm.mutex.Unlock()

	var removedPlayers []string

	for playerID, player := range rm.players {
		if time.Since(player.LastSeen) > timeout {
			if room, exists := rm.rooms[player.RoomID]; exists {
				delete(room.Players, playerID)
			}
			delete(rm.players, playerID)
			removedPlayers = append(removedPlayers, playerID)
		}
	}

	return removedPlayers
}

func (rm *RoomManager) GetPlayer(playerID string) (*models.Player, bool) {
	rm.mutex.RLock()
	defer rm.mutex.RUnlock()

	player, exists := rm.players[playerID]
	return player, exists
}
