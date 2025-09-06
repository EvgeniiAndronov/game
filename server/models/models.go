package models

import (
	"sync"
	"time"
)

type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Password string `json:"-"` // Не отправляем пароль в JSON
}

type AbilityType string

const (
	LaserShot  AbilityType = "laser_shot"
	KnifeThrow AbilityType = "knife_throw"
	Vampirism  AbilityType = "vampirism"
	Heal       AbilityType = "heal"
	Flash      AbilityType = "flash"
	Shadow     AbilityType = "shadow"
)

type Ability struct {
	Type        AbilityType `json:"type"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Damage      int         `json:"damage"`
	Range       float64     `json:"range"`
	Cooldown    int         `json:"cooldown"` // в миллисекундах
	Cost        int         `json:"cost"`     // стоимость в коинах
	Key         string      `json:"key"`      // клавиша для активации
}

type Player struct {
	ID             string             `json:"id"`
	Username       string             `json:"username"`
	X              float64            `json:"x"`
	Y              float64            `json:"y"`
	TargetX        float64            `json:"target_x"`
	TargetY        float64            `json:"target_y"`
	HP             int                `json:"hp"`
	MaxHP          int                `json:"max_hp"`
	Coins          int                `json:"coins"`
	Abilities      map[string]Ability `json:"abilities"` // key -> ability
	Cooldowns      map[string]int64   `json:"cooldowns"` // ability_type -> timestamp
	IsInvisible    bool               `json:"is_invisible"`
	InvisibleUntil int64              `json:"invisible_until"`
	LastSeen       time.Time          `json:"-"`
	RoomID         string             `json:"room_id"`
	IsBot          bool               `json:"is_bot"`
}

type Bot struct {
	*Player
	AIState     string    `json:"ai_state"`
	Target      *Player   `json:"-"`
	LastAI      time.Time `json:"-"`
	PatrolPath  []Point   `json:"-"`
	CurrentPath int       `json:"-"`
}

type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Projectile struct {
	ID      string      `json:"id"`
	Type    AbilityType `json:"type"`
	X       float64     `json:"x"`
	Y       float64     `json:"y"`
	TargetX float64     `json:"target_x"`
	TargetY float64     `json:"target_y"`
	Speed   float64     `json:"speed"`
	Damage  int         `json:"damage"`
	OwnerID string      `json:"owner_id"`
	IsHeal  bool        `json:"is_heal"`
	Created time.Time   `json:"-"`
}

type Room struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	MaxPlayers  int                    `json:"max_players"`
	Players     map[string]*Player     `json:"players"`
	Bots        map[string]*Bot        `json:"bots"`
	Projectiles map[string]*Projectile `json:"projectiles"`
	Width       float64                `json:"width"`
	Height      float64                `json:"height"`
	CreatedAt   time.Time              `json:"created_at"`
	Mutex       sync.RWMutex           `json:"-"`
}

type GameState struct {
	sync.RWMutex
	Rooms   map[string]*Room   `json:"rooms"`
	Players map[string]*Player `json:"players"`
}

type Message struct {
	Type     string      `json:"type"`
	Data     interface{} `json:"data,omitempty"`
	Username string      `json:"username,omitempty"`
	RoomID   string      `json:"room_id,omitempty"`
}

type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type RegisterRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type CreateRoomRequest struct {
	Name       string `json:"name"`
	MaxPlayers int    `json:"max_players"`
}

type JoinRoomRequest struct {
	RoomID string `json:"room_id"`
}

type UseAbilityRequest struct {
	AbilityType string  `json:"ability_type"`
	TargetX     float64 `json:"target_x"`
	TargetY     float64 `json:"target_y"`
}

type BuyAbilityRequest struct {
	AbilityType string `json:"ability_type"`
	Key         string `json:"key"`
}

// Предустановленные способности
var DefaultAbilities = map[AbilityType]Ability{
	LaserShot: {
		Type:        LaserShot,
		Name:        "Laser Shot",
		Description: "Shoots a laser beam at target",
		Damage:      35,
		Range:       300,
		Cooldown:    200, // Быстрее чем нож из-за меньшего урона
		Cost:        0,   // Бесплатная стартовая способность
		Key:         "",
	},
	KnifeThrow: {
		Type:        KnifeThrow,
		Name:        "Knife Throw",
		Description: "Throws a knife at enemy",
		Damage:      45,
		Range:       250,
		Cooldown:    250, // Уменьшили до четверти секунды
		Cost:        0,   // Бесплатная стартовая способность
		Key:         "",
	},
	Vampirism: {
		Type:        Vampirism,
		Name:        "Vampirism",
		Description: "Deals damage and heals you",
		Damage:      20, // Уменьшили урон
		Range:       200,
		Cooldown:    1000, // Увеличили кулдаун до 1 секунды
		Cost:        50,
		Key:         "",
	},
	Heal: {
		Type:        Heal,
		Name:        "Heal",
		Description: "Restores 30% of max HP",
		Damage:      0,
		Range:       0,
		Cooldown:    8000,
		Cost:        30,
		Key:         "",
	},
	Flash: {
		Type:        Flash,
		Name:        "Flash",
		Description: "Teleport to target location",
		Damage:      0,
		Range:       150,
		Cooldown:    5000,
		Cost:        40,
		Key:         "",
	},
	Shadow: {
		Type:        Shadow,
		Name:        "Shadow",
		Description: "Become invisible for 3 seconds",
		Damage:      0,
		Range:       0,
		Cooldown:    10000,
		Cost:        60,
		Key:         "",
	},
}
