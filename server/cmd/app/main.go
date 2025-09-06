package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"time"

	"github.com/evgeniiandronov/abilities"
	"github.com/evgeniiandronov/bots"
	"github.com/evgeniiandronov/database"
	"github.com/evgeniiandronov/models"
	"github.com/evgeniiandronov/rooms"
)

const (
	PORT           = ":8080"
	UPDATE_RATE    = 16 * time.Millisecond
	BROADCAST_RATE = 50 * time.Millisecond
	PLAYER_TIMEOUT = 60 * time.Second
)

type Server struct {
	db             *database.Database
	roomManager    *rooms.RoomManager
	abilityManager *abilities.AbilityManager
	botManager     *bots.BotManager
	conn           *net.UDPConn
	sessions       map[string]string // addr -> username
}

func main() {
	// Инициализация базы данных
	db, err := database.NewDatabase("game.db")
	if err != nil {
		log.Fatal("Failed to initialize database:", err)
	}
	defer db.Close()

	// Инициализация менеджеров
	roomManager := rooms.NewRoomManager()
	abilityManager := abilities.NewAbilityManager()
	botManager := bots.NewBotManager()

	// Настройка UDP сервера
	addr, err := net.ResolveUDPAddr("udp", PORT)
	if err != nil {
		log.Fatal("Failed to resolve address:", err)
	}

	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		log.Fatal("Failed to start server:", err)
	}
	defer conn.Close()

	server := &Server{
		db:             db,
		roomManager:    roomManager,
		abilityManager: abilityManager,
		botManager:     botManager,
		conn:           conn,
		sessions:       make(map[string]string),
	}

	fmt.Printf("Server started on %s\n", PORT)

	// Запуск горутин
	go server.updateGameLoop()
	go server.broadcastLoop()
	go server.cleanupLoop()

	// Обработка клиентов
	server.handleClients()
}

func (s *Server) handleClients() {
	buffer := make([]byte, 1024)

	for {
		n, addr, err := s.conn.ReadFromUDP(buffer)
		if err != nil {
			log.Printf("Read error: %v", err)
			continue
		}

		var msg models.Message
		if err := json.Unmarshal(buffer[:n], &msg); err != nil {
			log.Printf("JSON error: %v", err)
			continue
		}

		s.handleMessage(msg, addr)
	}
}

func (s *Server) handleMessage(msg models.Message, addr *net.UDPAddr) {
	addrStr := addr.String()

	switch msg.Type {
	case "register":
		s.handleRegister(msg, addr)
	case "login":
		s.handleLogin(msg, addr)
	case "get_rooms":
		s.handleGetRooms(addr)
	case "create_room":
		s.handleCreateRoom(msg, addr)
	case "join_room":
		s.handleJoinRoom(msg, addr)
	case "leave_room":
		s.handleLeaveRoom(addr)
	case "move":
		s.handleMove(msg, addrStr)
	case "use_ability":
		s.handleUseAbility(msg, addr)
	case "buy_ability":
		s.handleBuyAbility(msg, addr)
	case "get_abilities":
		s.handleGetAbilities(addr)
	case "choose_free_ability":
		s.handleChooseFreeAbility(msg, addr)
	case "ping":
		s.handlePing(addrStr)
	default:
		log.Printf("Unknown message type: %s", msg.Type)
	}
}

func (s *Server) handleRegister(msg models.Message, addr *net.UDPAddr) {
	var req models.RegisterRequest
	data, _ := json.Marshal(msg.Data)
	json.Unmarshal(data, &req)

	// Проверяем, существует ли пользователь
	exists, err := s.db.UserExists(req.Username)
	if err != nil {
		s.sendError(addr, "Database error")
		return
	}

	if exists {
		s.sendError(addr, "Username already exists")
		return
	}

	// Хешируем пароль
	hashedPassword := s.hashPassword(req.Password)

	// Создаем пользователя
	user, err := s.db.CreateUser(req.Username, hashedPassword)
	if err != nil {
		s.sendError(addr, "Failed to create user")
		return
	}

	s.sendResponse(addr, "register_success", user)
}

func (s *Server) handleLogin(msg models.Message, addr *net.UDPAddr) {
	var req models.LoginRequest
	data, _ := json.Marshal(msg.Data)
	json.Unmarshal(data, &req)

	// Хешируем пароль для проверки
	hashedPassword := s.hashPassword(req.Password)

	// Проверяем учетные данные
	user, err := s.db.GetUser(req.Username, hashedPassword)
	if err != nil {
		s.sendError(addr, "Invalid credentials")
		return
	}

	// Сохраняем сессию
	s.sessions[addr.String()] = user.Username

	s.sendResponse(addr, "login_success", user)
}

func (s *Server) handleGetRooms(addr *net.UDPAddr) {
	_, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	rooms := s.roomManager.GetRooms()
	s.sendResponse(addr, "rooms_list", rooms)
}

func (s *Server) handleCreateRoom(msg models.Message, addr *net.UDPAddr) {
	_, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	var req models.CreateRoomRequest
	data, _ := json.Marshal(msg.Data)
	json.Unmarshal(data, &req)

	roomID := fmt.Sprintf("room_%d", time.Now().Unix())
	room := s.roomManager.CreateRoom(roomID, req.Name, req.MaxPlayers)

	s.sendResponse(addr, "room_created", room)
}

func (s *Server) handleJoinRoom(msg models.Message, addr *net.UDPAddr) {
	username, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	var req models.JoinRoomRequest
	data, _ := json.Marshal(msg.Data)
	json.Unmarshal(data, &req)

	playerID := addr.String()
	player := &models.Player{
		ID:       playerID,
		Username: username,
		LastSeen: time.Now(),
	}

	err := s.roomManager.JoinRoom(req.RoomID, player)
	if err != nil {
		s.sendError(addr, err.Error())
		return
	}

	// Если у игрока нет способностей, предлагаем выбрать бесплатную атакующую
	if len(player.Abilities) == 0 {
		freeAbilities := map[string]models.Ability{
			"laser_shot":  models.DefaultAbilities[models.LaserShot],
			"knife_throw": models.DefaultAbilities[models.KnifeThrow],
		}

		s.sendResponse(addr, "choose_free_ability", map[string]interface{}{
			"room_id":   req.RoomID,
			"abilities": freeAbilities,
		})
	} else {
		s.sendResponse(addr, "joined_room", map[string]interface{}{
			"room_id":   req.RoomID,
			"abilities": player.Abilities,
		})
	}
}

func (s *Server) handleLeaveRoom(addr *net.UDPAddr) {
	username, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	playerID := addr.String()
	s.roomManager.LeaveRoom(playerID)

	log.Printf("Player %s (%s) left room", username, playerID)
	s.sendResponse(addr, "left_room", map[string]string{"status": "success"})
}

func (s *Server) handleMove(msg models.Message, playerID string) {
	data := msg.Data.(map[string]interface{})
	targetX := data["target_x"].(float64)
	targetY := data["target_y"].(float64)

	s.roomManager.UpdatePlayerPosition(playerID, targetX, targetY)
}

func (s *Server) handlePing(playerID string) {
	if player, exists := s.roomManager.GetPlayer(playerID); exists {
		player.LastSeen = time.Now()
	}
}

func (s *Server) handleUseAbility(msg models.Message, addr *net.UDPAddr) {
	username, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	var req models.UseAbilityRequest
	data, _ := json.Marshal(msg.Data)
	json.Unmarshal(data, &req)

	playerID := addr.String()
	player, exists := s.roomManager.GetPlayer(playerID)
	if !exists {
		s.sendError(addr, "Player not found")
		return
	}

	room, exists := s.roomManager.GetRoom(player.RoomID)
	if !exists {
		s.sendError(addr, "Room not found")
		return
	}

	log.Printf("Player %s attempting to use ability: %s at (%.1f, %.1f)", username, req.AbilityType, req.TargetX, req.TargetY)
	log.Printf("Player abilities: %+v", player.Abilities)

	// Если AbilityType это ключ, найдем соответствующую способность
	abilityKey := req.AbilityType
	if ability, exists := player.Abilities[abilityKey]; exists {
		log.Printf("Found ability by key %s: %+v", abilityKey, ability)
		// Используем способность по ключу
		err := s.abilityManager.UseAbilityByKey(player, abilityKey, req.TargetX, req.TargetY, room)
		if err != nil {
			log.Printf("Error using ability by key: %s", err.Error())
			s.sendError(addr, err.Error())
			return
		}
		log.Printf("Player %s used ability %s (key: %s)", username, ability.Type, abilityKey)
	} else {
		log.Printf("Ability key %s not found, trying as ability type", abilityKey)
		// Пробуем использовать как тип способности (старый способ)
		err := s.abilityManager.UseAbility(player, req.AbilityType, req.TargetX, req.TargetY, room)
		if err != nil {
			log.Printf("Error using ability by type: %s", err.Error())
			s.sendError(addr, err.Error())
			return
		}
		log.Printf("Player %s used ability %s", username, req.AbilityType)
	}
}

func (s *Server) handleBuyAbility(msg models.Message, addr *net.UDPAddr) {
	username, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	var req models.BuyAbilityRequest
	data, _ := json.Marshal(msg.Data)
	json.Unmarshal(data, &req)

	playerID := addr.String()
	player, exists := s.roomManager.GetPlayer(playerID)
	if !exists {
		s.sendError(addr, "Player not found")
		return
	}

	// Проверяем, есть ли такая способность
	abilityTemplate, exists := models.DefaultAbilities[models.AbilityType(req.AbilityType)]
	if !exists {
		s.sendError(addr, "Unknown ability")
		return
	}

	// Проверяем коины
	if player.Coins < abilityTemplate.Cost {
		s.sendError(addr, "Not enough coins")
		return
	}

	// Проверяем, не занята ли клавиша
	for _, ability := range player.Abilities {
		if ability.Key == req.Key {
			s.sendError(addr, "Key already in use")
			return
		}
	}

	// Покупаем способность
	ability := abilityTemplate
	ability.Key = req.Key
	player.Abilities[req.Key] = ability
	player.Coins -= abilityTemplate.Cost

	log.Printf("Player %s bought ability %s for key %s", username, req.AbilityType, req.Key)
	s.sendResponse(addr, "ability_bought", map[string]interface{}{
		"ability":   ability,
		"coins":     player.Coins,
		"abilities": player.Abilities, // Отправляем все способности
	})
}

func (s *Server) handleGetAbilities(addr *net.UDPAddr) {
	_, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	// Отправляем список доступных способностей
	availableAbilities := make(map[string]models.Ability)
	for abilityType, ability := range models.DefaultAbilities {
		availableAbilities[string(abilityType)] = ability
	}

	s.sendResponse(addr, "abilities_list", availableAbilities)
}

func (s *Server) handleChooseFreeAbility(msg models.Message, addr *net.UDPAddr) {
	username, authenticated := s.sessions[addr.String()]
	if !authenticated {
		s.sendError(addr, "Not authenticated")
		return
	}

	var req models.BuyAbilityRequest
	data, _ := json.Marshal(msg.Data)
	json.Unmarshal(data, &req)

	playerID := addr.String()
	player, exists := s.roomManager.GetPlayer(playerID)
	if !exists {
		s.sendError(addr, "Player not found")
		return
	}

	// Проверяем, что это бесплатная атакующая способность
	if req.AbilityType != "laser_shot" && req.AbilityType != "knife_throw" {
		s.sendError(addr, "Invalid free ability")
		return
	}

	// Даем бесплатную способность
	abilityTemplate := models.DefaultAbilities[models.AbilityType(req.AbilityType)]
	ability := abilityTemplate
	ability.Key = req.Key
	player.Abilities[req.Key] = ability

	log.Printf("Player %s chose free ability %s for key %s", username, req.AbilityType, req.Key)
	s.sendResponse(addr, "joined_room", map[string]interface{}{
		"room_id":   player.RoomID,
		"abilities": player.Abilities,
	})
}

func (s *Server) updateGameLoop() {
	for {
		rooms := s.roomManager.GetRooms()
		deltaTime := 0.016 // 16ms в секундах

		for _, room := range rooms {
			room.Mutex.Lock()
			// Обновляем снаряды
			s.abilityManager.UpdateProjectiles(room, deltaTime)

			// Обновляем невидимость
			s.abilityManager.UpdateInvisibility(room)

			// Обновляем ИИ ботов
			for _, bot := range room.Bots {
				s.botManager.UpdateBotAI(bot, room)
			}

			// Создаем ботов если их мало (только в игровых комнатах, не в лобби)
			if room.ID != "lobby" && len(room.Bots) < 8 && len(room.Players) > 0 {
				s.botManager.SpawnBotsInRoom(room, 8-len(room.Bots))
			}
			room.Mutex.Unlock()
		}

		s.roomManager.UpdatePositions()
		time.Sleep(UPDATE_RATE)
	}
}

func (s *Server) broadcastLoop() {
	for {
		rooms := s.roomManager.GetRooms()

		for _, room := range rooms {
			room.Mutex.RLock()
			if len(room.Players) == 0 {
				room.Mutex.RUnlock()
				continue
			}

			// Подготавливаем данные игроков (показываем всех, включая невидимых)
			playersData := make(map[string]interface{})
			for id, player := range room.Players {
				playersData[id] = map[string]interface{}{
					"username":     player.Username,
					"x":            player.X,
					"y":            player.Y,
					"target_x":     player.TargetX,
					"target_y":     player.TargetY,
					"hp":           player.HP,
					"max_hp":       player.MaxHP,
					"coins":        player.Coins,
					"is_bot":       player.IsBot,
					"is_invisible": player.IsInvisible, // Добавляем флаг невидимости
				}
			}

			// Добавляем ботов (ограничиваем количество для уменьшения размера JSON)
			botsData := make(map[string]interface{})
			botCount := 0
			for id, bot := range room.Bots {
				if bot.IsInvisible || botCount >= 4 { // Еще больше ограничиваем
					continue
				}

				botsData[id] = map[string]interface{}{
					"username": bot.Username,
					"x":        bot.X,
					"y":        bot.Y,
					"hp":       bot.HP,
					"max_hp":   bot.MaxHP,
					"is_bot":   true,
				}
				botCount++
			}

			// Добавляем снаряды
			projectilesData := make(map[string]interface{})
			for id, projectile := range room.Projectiles {
				projectilesData[id] = map[string]interface{}{
					"type":     projectile.Type,
					"x":        projectile.X,
					"y":        projectile.Y,
					"target_x": projectile.TargetX,
					"target_y": projectile.TargetY,
					"owner_id": projectile.OwnerID,
				}
			}

			gameState := map[string]interface{}{
				"players":     playersData,
				"bots":        botsData,
				"projectiles": projectilesData,
				"room_width":  room.Width,
				"room_height": room.Height,
			}

			gameStateData, err := json.Marshal(models.Message{
				Type: "game_state",
				Data: gameState,
			})
			if err != nil {
				continue
			}

			// Отправляем всем игрокам в комнате
			playerIDs := make([]string, 0, len(room.Players))
			for playerID := range room.Players {
				playerIDs = append(playerIDs, playerID)
			}
			room.Mutex.RUnlock()

			for _, playerID := range playerIDs {
				addr, err := net.ResolveUDPAddr("udp", playerID)
				if err != nil {
					continue
				}
				s.conn.WriteToUDP(gameStateData, addr)
			}
		}

		time.Sleep(BROADCAST_RATE)
	}
}

func (s *Server) cleanupLoop() {
	for {
		removedPlayers := s.roomManager.RemoveInactivePlayers(PLAYER_TIMEOUT)
		for _, playerID := range removedPlayers {
			delete(s.sessions, playerID)
			log.Printf("Player disconnected: %s", playerID)
		}
		time.Sleep(5 * time.Second)
	}
}

func (s *Server) sendResponse(addr *net.UDPAddr, msgType string, data interface{}) {
	msg := models.Message{
		Type: msgType,
		Data: data,
	}

	jsonData, err := json.Marshal(msg)
	if err != nil {
		log.Printf("JSON marshal error: %v", err)
		return
	}

	s.conn.WriteToUDP(jsonData, addr)
}

func (s *Server) sendError(addr *net.UDPAddr, message string) {
	s.sendResponse(addr, "error", map[string]string{"message": message})
}

func (s *Server) hashPassword(password string) string {
	hash := sha256.Sum256([]byte(password))
	return hex.EncodeToString(hash[:])
}
