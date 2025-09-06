import pygame
import socket
import json
import threading
import time
import math
from enum import Enum

# Initialize pygame at module level
pygame.init()

class GameState(Enum):
    LOGIN = 1
    REGISTER = 2
    LOBBY = 3
    CHOOSE_ABILITY = 4
    GAME = 5

class GameClient:
    def __init__(self):
        self.sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
        self.server_addr = ("localhost", 8080)
        self.username = ""
        self.current_room = ""
        self.players = {}
        self.bots = {}
        self.projectiles = {}
        self.rooms = {}
        self.available_abilities = {}
        self.free_abilities = {}
        
        # Camera system for large map
        self.camera_x = 0
        self.camera_y = 0
        self.room_width = 2000
        self.room_height = 1500
        
        # GUI setup
        self.screen = pygame.display.set_mode((1000, 700))
        pygame.display.set_caption("MMO Battle Game")
        self.clock = pygame.time.Clock()
        self.font = pygame.font.Font(None, 36)
        self.small_font = pygame.font.Font(None, 24)
        self.tiny_font = pygame.font.Font(None, 18)
        
        # Game state
        self.state = GameState.LOGIN
        self.input_text = ""
        self.password_text = ""
        self.input_active = True
        self.password_active = False
        self.error_message = ""
        self.success_message = ""
        self.last_ping_time = 0
        self.show_shop_in_game = False
        self.show_key_selection = False
        self.selected_ability_for_key = ""
        self.player_abilities = {}
        
        # Animation system
        self.animations = {}  # {animation_id: {type, x, y, start_time, duration}}
        self.ability_cooldowns = {}  # {ability_key: end_time}
        
        # Ability selection
        self.selected_ability = ""
        self.selected_key = ""
        self.available_keys = ["q", "w", "e", "r", "t", "y", "a", "s", "d", "f", "1", "2", "3", "4", "5"]
        
        # Colors
        self.WHITE = (255, 255, 255)
        self.BLACK = (0, 0, 0)
        self.BLUE = (0, 100, 255)
        self.GREEN = (0, 255, 0)
        self.RED = (255, 0, 0)
        self.GRAY = (128, 128, 128)
        self.LIGHT_GRAY = (200, 200, 200)
        self.YELLOW = (255, 255, 0)
        self.ORANGE = (255, 165, 0)
        self.PURPLE = (128, 0, 128)
        
        # Start receive thread
        self.running = True
        recv_thread = threading.Thread(target=self.receive_messages)
        recv_thread.daemon = True
        recv_thread.start()
        
        # Start ping thread to keep connection alive
        ping_thread = threading.Thread(target=self.ping_server)
        ping_thread.daemon = True
        ping_thread.start()
        
    def world_to_screen(self, world_x, world_y):
        """Конвертирует мировые координаты в экранные"""
        return world_x - self.camera_x, world_y - self.camera_y
    
    def screen_to_world(self, screen_x, screen_y):
        """Конвертирует экранные координаты в мировые"""
        return screen_x + self.camera_x, screen_y + self.camera_y
        
    def update_camera(self):
        """Обновляет камеру чтобы игрок был в центре"""
        my_player = None
        for player_id, player in self.players.items():
            if player.get("username") == self.username:
                my_player = player
                break
                
        if my_player:
            # Центрируем камеру на игроке
            self.camera_x = my_player["x"] - 500  # Половина ширины экрана
            self.camera_y = my_player["y"] - 350  # Половина высоты экрана
            
            # Ограничиваем камеру границами карты
            self.camera_x = max(0, min(self.camera_x, self.room_width - 1000))
            self.camera_y = max(0, min(self.camera_y, self.room_height - 700))
    
    def add_animation(self, anim_type, x, y, duration=1000):
        """Добавляет анимацию"""
        anim_id = f"{anim_type}_{time.time()}"
        self.animations[anim_id] = {
            "type": anim_type,
            "x": x,
            "y": y,
            "start_time": pygame.time.get_ticks(),
            "duration": duration
        }
        
    def update_animations(self):
        """Обновляет анимации"""
        current_time = pygame.time.get_ticks()
        to_remove = []
        
        for anim_id, anim in self.animations.items():
            if current_time - anim["start_time"] > anim["duration"]:
                to_remove.append(anim_id)
                
        for anim_id in to_remove:
            del self.animations[anim_id]
            
    def draw_animations(self):
        """Рисует анимации"""
        current_time = pygame.time.get_ticks()
        
        for anim in self.animations.values():
            progress = (current_time - anim["start_time"]) / anim["duration"]
            if progress > 1.0:
                continue
                
            screen_x, screen_y = self.world_to_screen(anim["x"], anim["y"])
            
            if anim["type"] == "hit":
                # Анимация попадания - красная вспышка
                alpha = int(255 * (1.0 - progress))
                size = int(30 + progress * 20)
                color = (*self.RED, alpha)
                
                # Создаем поверхность с альфа-каналом
                hit_surface = pygame.Surface((size * 2, size * 2), pygame.SRCALPHA)
                pygame.draw.circle(hit_surface, color, (size, size), size)
                self.screen.blit(hit_surface, (screen_x - size, screen_y - size))
                
            elif anim["type"] == "death":
                # Анимация смерти - взрыв
                alpha = int(255 * (1.0 - progress))
                size = int(20 + progress * 40)
                
                # Рисуем несколько кругов для эффекта взрыва
                for i in range(3):
                    offset = i * 10
                    explosion_surface = pygame.Surface((size * 2, size * 2), pygame.SRCALPHA)
                    color = (*self.ORANGE, alpha // (i + 1))
                    pygame.draw.circle(explosion_surface, color, (size, size), size - offset)
                    self.screen.blit(explosion_surface, (screen_x - size, screen_y - size))
                    
            elif anim["type"] == "ability_cast":
                # Анимация использования способности - синяя волна
                alpha = int(255 * (1.0 - progress))
                size = int(progress * 50)
                
                cast_surface = pygame.Surface((size * 2, size * 2), pygame.SRCALPHA)
                color = (*self.BLUE, alpha)
                pygame.draw.circle(cast_surface, color, (size, size), size, 3)
                self.screen.blit(cast_surface, (screen_x - size, screen_y - size))
        
    def send_message(self, msg_type, data=None):
        message = {
            "type": msg_type,
            "data": data,
            "username": self.username
        }
        self.sock.sendto(json.dumps(message).encode(), self.server_addr)
        
    def ping_server(self):
        """Отправляет ping сообщения каждые 10 секунд для поддержания соединения"""
        while self.running:
            time.sleep(10)  # Пинг каждые 10 секунд
            if self.state in [GameState.LOBBY, GameState.GAME, GameState.CHOOSE_ABILITY] and self.username:
                try:
                    self.send_message("ping")
                    self.last_ping_time = time.time()
                    print(f"Ping sent at {time.strftime('%H:%M:%S')}")
                except Exception as e:
                    print(f"Ping error: {e}")
                    
    def receive_messages(self):
        while self.running:
            try:
                data, _ = self.sock.recvfrom(8192)  # Увеличили буфер до 8KB
                message = json.loads(data.decode())
                self.handle_server_message(message)
            except Exception as e:
                print(f"Receive error: {e}")
                time.sleep(0.1)
                
    def handle_server_message(self, message):
        msg_type = message.get("type")
        data = message.get("data")
        
        if msg_type == "login_success":
            self.username = data["username"]
            self.state = GameState.LOBBY
            self.success_message = "Login successful!"
            self.send_message("get_rooms")
            
        elif msg_type == "register_success":
            self.success_message = "Registration successful! Please login."
            self.state = GameState.LOGIN
            self.input_text = ""
            self.password_text = ""
            
        elif msg_type == "error":
            self.error_message = data["message"]
            
        elif msg_type == "rooms_list":
            self.rooms = data
            
        elif msg_type == "room_created":
            self.send_message("get_rooms")
            
        elif msg_type == "choose_free_ability":
            self.current_room = data["room_id"]
            self.free_abilities = data["abilities"]
            self.state = GameState.CHOOSE_ABILITY
            
        elif msg_type == "joined_room":
            self.current_room = data["room_id"]
            self.state = GameState.GAME
            self.players = {}
            self.bots = {}
            self.projectiles = {}
            # Сохраняем способности игрока
            self.player_abilities = data.get("abilities", {})
            
        elif msg_type == "left_room":
            self.current_room = ""
            self.players = {}
            self.bots = {}
            self.projectiles = {}
            self.state = GameState.LOBBY
            self.send_message("get_rooms")
            
        elif msg_type == "abilities_list":
            self.available_abilities = data
            
        elif msg_type == "ability_bought":
            self.success_message = f"Ability bought! Coins: {data['coins']}"
            # Обновляем способности игрока
            self.player_abilities = data.get("abilities", {})
            
        elif msg_type == "game_state":
            if self.state == GameState.GAME and self.current_room:
                # Сохраняем старые данные для сравнения
                old_players = self.players.copy()
                old_bots = self.bots.copy()
                
                new_players = data.get("players", {})
                new_bots = data.get("bots", {})
                
                # Плавная интерполяция позиций только для реальных игроков (не ботов)
                for player_id, new_player in new_players.items():
                    if player_id in old_players and not new_player.get("is_bot", False):
                        old_player = old_players[player_id]
                        # Интерполируем позицию только если изменение небольшое
                        dx = abs(new_player["x"] - old_player["x"])
                        dy = abs(new_player["y"] - old_player["y"])
                        if dx < 50 and dy < 50:  # Уменьшили порог для более плавного движения
                            new_player["x"] = old_player["x"] * 0.8 + new_player["x"] * 0.2
                            new_player["y"] = old_player["y"] * 0.8 + new_player["y"] * 0.2
                
                self.players = new_players
                # Боты обновляются мгновенно без интерполяции
                self.bots = new_bots
                self.projectiles = data.get("projectiles", {})
                self.room_width = data.get("room_width", 2000)
                self.room_height = data.get("room_height", 1500)
                
                # Проверяем изменения HP для анимаций
                for player_id, player in self.players.items():
                    if player_id in old_players:
                        old_hp = old_players[player_id].get("hp", 0)
                        new_hp = player.get("hp", 0)
                        if new_hp < old_hp:
                            # Игрок получил урон
                            self.add_animation("hit", player["x"], player["y"], 300)
                        if new_hp == 0 and old_hp > 0:
                            # Игрок умер
                            self.add_animation("death", player["x"], player["y"], 500)
                            
                for bot_id, bot in self.bots.items():
                    if bot_id in old_bots:
                        old_hp = old_bots[bot_id].get("hp", 0)
                        new_hp = bot.get("hp", 0)
                        if new_hp < old_hp:
                            # Бот получил урон
                            self.add_animation("hit", bot["x"], bot["y"], 300)
                        if new_hp == 0 and old_hp > 0:
                            # Бот умер
                            self.add_animation("death", bot["x"], bot["y"], 500)
            else:
                self.players = {}
                self.bots = {}
                self.projectiles = {}
                
    def update_camera(self):
        """Обновляет камеру чтобы игрок был в центре"""
        my_player = None
        for player_id, player in self.players.items():
            if player.get("username") == self.username:
                my_player = player
                break
                
        if my_player:
            # Центрируем камеру на игроке
            self.camera_x = my_player["x"] - 500  # Половина ширины экрана
            self.camera_y = my_player["y"] - 350  # Половина высоты экрана
            
            # Ограничиваем камеру границами карты
            self.camera_x = max(0, min(self.camera_x, self.room_width - 1000))
            self.camera_y = max(0, min(self.camera_y, self.room_height - 700))
            
    def world_to_screen(self, world_x, world_y):
        """Конвертирует мировые координаты в экранные"""
        return (world_x - self.camera_x, world_y - self.camera_y)
        
    def screen_to_world(self, screen_x, screen_y):
        """Конвертирует экранные координаты в мировые"""
        return (screen_x + self.camera_x, screen_y + self.camera_y)
        
    def draw_login_screen(self):
        self.screen.fill(self.WHITE)
        
        # Title
        title = self.font.render("MMO Battle Game - Login", True, self.BLACK)
        self.screen.blit(title, (350, 100))
        
        # Username input
        username_label = self.small_font.render("Username:", True, self.BLACK)
        self.screen.blit(username_label, (350, 200))
        
        username_rect = pygame.Rect(350, 230, 300, 40)
        color = self.BLUE if self.input_active else self.GRAY
        pygame.draw.rect(self.screen, color, username_rect, 2)
        username_surface = self.small_font.render(self.input_text, True, self.BLACK)
        self.screen.blit(username_surface, (username_rect.x + 5, username_rect.y + 10))
        
        # Password input
        password_label = self.small_font.render("Password:", True, self.BLACK)
        self.screen.blit(password_label, (350, 290))
        
        password_rect = pygame.Rect(350, 320, 300, 40)
        color = self.BLUE if self.password_active else self.GRAY
        pygame.draw.rect(self.screen, color, password_rect, 2)
        password_display = "*" * len(self.password_text)
        password_surface = self.small_font.render(password_display, True, self.BLACK)
        self.screen.blit(password_surface, (password_rect.x + 5, password_rect.y + 10))
        
        # Buttons
        login_button = pygame.Rect(350, 400, 140, 40)
        register_button = pygame.Rect(510, 400, 140, 40)
        
        pygame.draw.rect(self.screen, self.LIGHT_GRAY, login_button)
        pygame.draw.rect(self.screen, self.LIGHT_GRAY, register_button)
        
        login_text = self.small_font.render("Login", True, self.BLACK)
        register_text = self.small_font.render("Register", True, self.BLACK)
        
        self.screen.blit(login_text, (login_button.x + 50, login_button.y + 10))
        self.screen.blit(register_text, (register_button.x + 40, register_button.y + 10))
        
        # Messages
        if self.error_message:
            error_surface = self.small_font.render(self.error_message, True, self.RED)
            self.screen.blit(error_surface, (350, 470))
            
        if self.success_message:
            success_surface = self.small_font.render(self.success_message, True, self.GREEN)
            self.screen.blit(success_surface, (350, 470))
            
        return username_rect, password_rect, login_button, register_button    
    
    def draw_lobby_screen(self):
        self.screen.fill(self.WHITE)
        
        # Title
        title = self.font.render(f"Lobby - Welcome {self.username}!", True, self.BLACK)
        self.screen.blit(title, (300, 50))
        
        # Create room button
        create_button = pygame.Rect(50, 100, 150, 40)
        pygame.draw.rect(self.screen, self.LIGHT_GRAY, create_button)
        create_text = self.small_font.render("Create Room", True, self.BLACK)
        self.screen.blit(create_text, (create_button.x + 30, create_button.y + 10))
        
        # Refresh button
        refresh_button = pygame.Rect(220, 100, 100, 40)
        pygame.draw.rect(self.screen, self.LIGHT_GRAY, refresh_button)
        refresh_text = self.small_font.render("Refresh", True, self.BLACK)
        self.screen.blit(refresh_text, (refresh_button.x + 25, refresh_button.y + 10))
        
        # Shop button
        shop_button = pygame.Rect(340, 100, 100, 40)
        pygame.draw.rect(self.screen, self.YELLOW, shop_button)
        shop_text = self.small_font.render("Shop", True, self.BLACK)
        self.screen.blit(shop_text, (shop_button.x + 35, shop_button.y + 10))
        
        # Rooms list
        rooms_label = self.small_font.render("Available Rooms:", True, self.BLACK)
        self.screen.blit(rooms_label, (50, 160))
        
        room_buttons = []
        y_offset = 200
        for room_id, room_data in self.rooms.items():
            room_button = pygame.Rect(50, y_offset, 400, 40)
            pygame.draw.rect(self.screen, self.LIGHT_GRAY, room_button)
            
            room_info = f"{room_data['name']} ({len(room_data['players'])}/{room_data['max_players']})"
            room_text = self.small_font.render(room_info, True, self.BLACK)
            self.screen.blit(room_text, (room_button.x + 10, room_button.y + 10))
            
            room_buttons.append((room_button, room_id))
            y_offset += 50
            
        return create_button, refresh_button, shop_button, room_buttons
        
    def draw_ability_choice_screen(self):
        self.screen.fill(self.WHITE)
        
        # Title
        title = self.font.render("Choose Your Free Starting Ability", True, self.BLACK)
        self.screen.blit(title, (250, 100))
        
        # Instructions
        instruction = self.small_font.render("Select an ability and assign it to a key:", True, self.BLACK)
        self.screen.blit(instruction, (300, 150))
        
        # Ability buttons
        ability_buttons = []
        y_offset = 200
        
        for ability_type, ability in self.free_abilities.items():
            ability_button = pygame.Rect(200, y_offset, 600, 60)
            pygame.draw.rect(self.screen, self.LIGHT_GRAY, ability_button)
            
            # Ability info
            name_text = self.small_font.render(ability["name"], True, self.BLACK)
            desc_text = self.tiny_font.render(ability["description"], True, self.GRAY)
            damage_text = self.tiny_font.render(f"Damage: {ability['damage']}, Range: {ability['range']}", True, self.GRAY)
            
            self.screen.blit(name_text, (ability_button.x + 10, ability_button.y + 5))
            self.screen.blit(desc_text, (ability_button.x + 10, ability_button.y + 25))
            self.screen.blit(damage_text, (ability_button.x + 10, ability_button.y + 40))
            
            ability_buttons.append((ability_button, ability_type))
            y_offset += 80
            
        # Key selection
        key_label = self.small_font.render("Choose key:", True, self.BLACK)
        self.screen.blit(key_label, (200, y_offset + 20))
        
        key_buttons = []
        x_offset = 200
        for i, key in enumerate(self.available_keys[:10]):  # Показываем первые 10 клавиш
            key_button = pygame.Rect(x_offset, y_offset + 50, 30, 30)
            color = self.BLUE if key == self.selected_key else self.LIGHT_GRAY
            pygame.draw.rect(self.screen, color, key_button)
            
            key_text = self.tiny_font.render(key.upper(), True, self.BLACK)
            self.screen.blit(key_text, (key_button.x + 8, key_button.y + 8))
            
            key_buttons.append((key_button, key))
            x_offset += 40
            
        # Confirm button
        confirm_button = None
        if self.selected_ability and self.selected_key:
            confirm_button = pygame.Rect(400, y_offset + 100, 200, 40)
            pygame.draw.rect(self.screen, self.GREEN, confirm_button)
            confirm_text = self.small_font.render("Confirm Choice", True, self.BLACK)
            self.screen.blit(confirm_text, (confirm_button.x + 50, confirm_button.y + 10))
            
        return ability_buttons, key_buttons, confirm_button
        
    def draw_shop_screen(self):
        self.screen.fill(self.WHITE)
        
        # Title
        title = self.font.render("Ability Shop", True, self.BLACK)
        self.screen.blit(title, (400, 50))
        
        # Back button
        back_button = pygame.Rect(50, 50, 100, 40)
        pygame.draw.rect(self.screen, self.LIGHT_GRAY, back_button)
        back_text = self.small_font.render("Back", True, self.BLACK)
        self.screen.blit(back_text, (back_button.x + 35, back_button.y + 10))
        
        # Player info (assuming we have it)
        info_text = self.small_font.render("Your coins: Loading...", True, self.BLACK)
        self.screen.blit(info_text, (50, 100))
        
        # Abilities list
        ability_buttons = []
        y_offset = 150
        
        for ability_type, ability in self.available_abilities.items():
            if ability["cost"] == 0:  # Skip free abilities
                continue
                
            ability_button = pygame.Rect(50, y_offset, 700, 80)
            pygame.draw.rect(self.screen, self.LIGHT_GRAY, ability_button)
            
            # Ability info
            name_text = self.small_font.render(f"{ability['name']} - {ability['cost']} coins", True, self.BLACK)
            desc_text = self.tiny_font.render(ability["description"], True, self.GRAY)
            stats_text = self.tiny_font.render(f"Damage: {ability['damage']}, Range: {ability['range']}, Cooldown: {ability['cooldown']}ms", True, self.GRAY)
            
            self.screen.blit(name_text, (ability_button.x + 10, ability_button.y + 5))
            self.screen.blit(desc_text, (ability_button.x + 10, ability_button.y + 25))
            self.screen.blit(stats_text, (ability_button.x + 10, ability_button.y + 45))
            
            # Buy button
            buy_button = pygame.Rect(ability_button.x + 600, ability_button.y + 20, 80, 40)
            pygame.draw.rect(self.screen, self.GREEN, buy_button)
            buy_text = self.tiny_font.render("Buy", True, self.BLACK)
            self.screen.blit(buy_text, (buy_button.x + 25, buy_button.y + 15))
            
            ability_buttons.append((ability_button, buy_button, ability_type))
            y_offset += 90
            
        return back_button, ability_buttons
        
    def draw_game_screen(self):
        self.screen.fill(self.BLACK)
        
        # Draw map boundaries
        map_rect = pygame.Rect(-self.camera_x, -self.camera_y, self.room_width, self.room_height)
        pygame.draw.rect(self.screen, self.GRAY, map_rect, 2)
        
        # Draw projectiles with enhanced visuals
        for projectile_id, projectile in self.projectiles.items():
            screen_x, screen_y = self.world_to_screen(projectile["x"], projectile["y"])
            
            if projectile["type"] == "laser_shot":
                # Лазерный выстрел - красный с эффектом свечения
                pygame.draw.circle(self.screen, self.RED, (int(screen_x), int(screen_y)), 5)
                pygame.draw.circle(self.screen, self.WHITE, (int(screen_x), int(screen_y)), 2)
                
                # Добавляем след
                target_screen_x, target_screen_y = self.world_to_screen(projectile["target_x"], projectile["target_y"])
                pygame.draw.line(self.screen, (*self.RED, 100), (screen_x, screen_y), (target_screen_x, target_screen_y), 2)
                
            elif projectile["type"] == "knife_throw":
                # Нож - оранжевый с вращением
                pygame.draw.circle(self.screen, self.ORANGE, (int(screen_x), int(screen_y)), 6)
                pygame.draw.circle(self.screen, self.YELLOW, (int(screen_x), int(screen_y)), 3)
                
                # Рисуем "лезвие" ножа
                angle = math.atan2(projectile["target_y"] - projectile["y"], projectile["target_x"] - projectile["x"])
                blade_x = screen_x + math.cos(angle) * 8
                blade_y = screen_y + math.sin(angle) * 8
                pygame.draw.line(self.screen, self.WHITE, (screen_x, screen_y), (blade_x, blade_y), 2)
                
            elif projectile["type"] == "vampirism":
                # Вампиризм - красный шарик с эффектом пульсации
                pulse = abs(math.sin(pygame.time.get_ticks() * 0.01)) * 3 + 5
                pygame.draw.circle(self.screen, (200, 0, 0), (int(screen_x), int(screen_y)), int(pulse))
                pygame.draw.circle(self.screen, (255, 50, 50), (int(screen_x), int(screen_y)), int(pulse * 0.7))
                pygame.draw.circle(self.screen, (255, 100, 100), (int(screen_x), int(screen_y)), int(pulse * 0.4))
                
                # Добавляем частицы вокруг
                for i in range(3):
                    particle_angle = (pygame.time.get_ticks() * 0.005 + i * 2.1) % (2 * math.pi)
                    particle_x = screen_x + math.cos(particle_angle) * 15
                    particle_y = screen_y + math.sin(particle_angle) * 15
                    pygame.draw.circle(self.screen, (255, 0, 0), (int(particle_x), int(particle_y)), 2)
                
            else:
                # Другие снаряды
                pygame.draw.circle(self.screen, self.YELLOW, (int(screen_x), int(screen_y)), 4)
                pygame.draw.circle(self.screen, self.WHITE, (int(screen_x), int(screen_y)), 2)
        
        # Draw bots
        for bot_id, bot in self.bots.items():
            screen_x, screen_y = self.world_to_screen(bot["x"], bot["y"])
            
            # Bot circle
            pygame.draw.circle(self.screen, self.ORANGE, (int(screen_x), int(screen_y)), 18)
            
            # HP bar
            if bot["hp"] < bot["max_hp"]:
                bar_width = 30
                bar_height = 4
                bar_x = screen_x - bar_width // 2
                bar_y = screen_y - 30
                
                # Background
                pygame.draw.rect(self.screen, self.RED, (bar_x, bar_y, bar_width, bar_height))
                # Health
                health_width = (bot["hp"] / bot["max_hp"]) * bar_width
                pygame.draw.rect(self.screen, self.GREEN, (bar_x, bar_y, health_width, bar_height))
            
            # Username
            username_surface = self.tiny_font.render(bot["username"], True, self.WHITE)
            text_rect = username_surface.get_rect(center=(screen_x, screen_y - 45))
            self.screen.blit(username_surface, text_rect)
        
        # Draw players
        for player_id, player in self.players.items():
            screen_x, screen_y = self.world_to_screen(player["x"], player["y"])
            
            # Проверяем невидимость - если игрок невидим и это не мы сами, не рисуем его
            is_invisible = player.get("is_invisible", False)
            is_current_player = player.get("username") == self.username
            
            if is_invisible and not is_current_player:
                continue  # Пропускаем невидимых игроков (кроме себя)
            
            # Player circle
            color = self.GREEN if is_current_player else self.BLUE
            
            # Если это мы и мы невидимы, рисуем полупрозрачным
            if is_current_player and is_invisible:
                # Создаем полупрозрачную поверхность
                temp_surface = pygame.Surface((40, 40), pygame.SRCALPHA)
                pygame.draw.circle(temp_surface, (*color, 128), (20, 20), 20)
                self.screen.blit(temp_surface, (int(screen_x - 20), int(screen_y - 20)))
            else:
                pygame.draw.circle(self.screen, color, (int(screen_x), int(screen_y)), 20)
            
            # HP bar
            if player["hp"] < player["max_hp"]:
                bar_width = 35
                bar_height = 5
                bar_x = screen_x - bar_width // 2
                bar_y = screen_y - 35
                
                # Background
                pygame.draw.rect(self.screen, self.RED, (bar_x, bar_y, bar_width, bar_height))
                # Health
                health_width = (player["hp"] / player["max_hp"]) * bar_width
                pygame.draw.rect(self.screen, self.GREEN, (bar_x, bar_y, health_width, bar_height))
            
            # Username
            username_surface = self.tiny_font.render(player.get("username", ""), True, self.WHITE)
            text_rect = username_surface.get_rect(center=(screen_x, screen_y - 50))
            self.screen.blit(username_surface, text_rect)
            
            # Target position (only for current player)
            if is_current_player:
                target_screen_x, target_screen_y = self.world_to_screen(player["target_x"], player["target_y"])
                pygame.draw.circle(self.screen, self.YELLOW, 
                                 (int(target_screen_x), int(target_screen_y)), 5)
        
        # UI Elements
        # Player info
        my_player = None
        for player in self.players.values():
            if player.get("username") == self.username:
                my_player = player
                break
                
        if my_player:
            info_text = self.small_font.render(f"HP: {my_player['hp']}/{my_player['max_hp']} | Coins: {my_player['coins']}", 
                                             True, self.WHITE)
            self.screen.blit(info_text, (10, 10))
            
            # Abilities with cooldown indicators
            y_offset = 40
            current_time = pygame.time.get_ticks()
            
            for key, ability in self.player_abilities.items():
                # Основной текст способности
                ability_text = self.tiny_font.render(f"{key.upper()}: {ability['name']}", True, self.WHITE)
                self.screen.blit(ability_text, (10, y_offset))
                
                # Иконка и индикатор перезарядки
                icon_rect = pygame.Rect(200, y_offset - 2, 40, 16)
                
                # Проверяем кулдаун
                if key in self.ability_cooldowns and current_time < self.ability_cooldowns[key]:
                    # Способность на перезарядке
                    cooldown_remaining = self.ability_cooldowns[key] - current_time
                    cooldown_progress = 1.0 - (cooldown_remaining / ability["cooldown"])
                    
                    # Фон иконки (серый)
                    pygame.draw.rect(self.screen, self.GRAY, icon_rect)
                    
                    # Прогресс перезарядки (зеленый)
                    progress_width = int(icon_rect.width * cooldown_progress)
                    progress_rect = pygame.Rect(icon_rect.x, icon_rect.y, progress_width, icon_rect.height)
                    pygame.draw.rect(self.screen, self.GREEN, progress_rect)
                    
                    # Время до готовности
                    cooldown_text = self.tiny_font.render(f"{cooldown_remaining/1000:.1f}s", True, self.WHITE)
                    self.screen.blit(cooldown_text, (icon_rect.x + 45, y_offset))
                else:
                    # Способность готова
                    pygame.draw.rect(self.screen, self.GREEN, icon_rect)
                    ready_text = self.tiny_font.render("READY", True, self.BLACK)
                    self.screen.blit(ready_text, (icon_rect.x + 5, y_offset))
                
                # Рамка иконки
                pygame.draw.rect(self.screen, self.WHITE, icon_rect, 1)
                
                y_offset += 25
        
        # Room info
        room_info = self.small_font.render(f"Room: {self.current_room} | Players: {len(self.players)} | Bots: {len(self.bots)}", 
                                         True, self.WHITE)
        self.screen.blit(room_info, (10, self.screen.get_height() - 60))
        
        # Connection status
        time_since_ping = time.time() - self.last_ping_time if self.last_ping_time > 0 else 0
        if time_since_ping < 15:
            status_color = self.GREEN
            status_text = "Connected"
        elif time_since_ping < 30:
            status_color = self.YELLOW
            status_text = "Warning"
        else:
            status_color = self.RED
            status_text = "Disconnected"
            
        status_surface = self.small_font.render(f"Status: {status_text}", True, status_color)
        self.screen.blit(status_surface, (10, self.screen.get_height() - 40))
        
        # Leave room button
        leave_button = pygame.Rect(10, self.screen.get_height() - 100, 100, 30)
        pygame.draw.rect(self.screen, self.LIGHT_GRAY, leave_button)
        leave_text = self.small_font.render("Leave Room", True, self.BLACK)
        self.screen.blit(leave_text, (leave_button.x + 10, leave_button.y + 5))
        
        # Shop button in game
        shop_button = pygame.Rect(120, self.screen.get_height() - 100, 80, 30)
        pygame.draw.rect(self.screen, self.YELLOW, shop_button)
        shop_text = self.small_font.render("Shop", True, self.BLACK)
        self.screen.blit(shop_text, (shop_button.x + 25, shop_button.y + 5))
        
        return leave_button, shop_button
        
    def draw_in_game_shop(self):
        """Рисует магазин поверх игрового экрана"""
        # Полупрозрачный фон
        overlay = pygame.Surface((1000, 700))
        overlay.set_alpha(200)
        overlay.fill(self.BLACK)
        self.screen.blit(overlay, (0, 0))
        
        # Окно магазина
        shop_rect = pygame.Rect(150, 100, 700, 500)
        pygame.draw.rect(self.screen, self.WHITE, shop_rect)
        pygame.draw.rect(self.screen, self.BLACK, shop_rect, 3)
        
        # Заголовок
        title = self.font.render("Ability Shop", True, self.BLACK)
        self.screen.blit(title, (shop_rect.x + 250, shop_rect.y + 20))
        
        # Кнопка закрытия
        close_button = pygame.Rect(shop_rect.x + 650, shop_rect.y + 10, 40, 30)
        pygame.draw.rect(self.screen, self.RED, close_button)
        close_text = self.small_font.render("X", True, self.WHITE)
        self.screen.blit(close_text, (close_button.x + 15, close_button.y + 5))
        
        # Информация об игроке
        my_player = None
        for player in self.players.values():
            if player.get("username") == self.username:
                my_player = player
                break
                
        if my_player:
            coins_text = self.small_font.render(f"Your coins: {my_player.get('coins', 0)}", True, self.BLACK)
            self.screen.blit(coins_text, (shop_rect.x + 20, shop_rect.y + 60))
        
        # Список способностей
        y_offset = shop_rect.y + 100
        ability_buttons = []
        
        for ability_type, ability in self.available_abilities.items():
            if ability["cost"] == 0:  # Пропускаем бесплатные
                continue
                
            ability_rect = pygame.Rect(shop_rect.x + 20, y_offset, 660, 60)
            pygame.draw.rect(self.screen, self.LIGHT_GRAY, ability_rect)
            
            # Информация о способности
            name_text = self.small_font.render(f"{ability['name']} - {ability['cost']} coins", True, self.BLACK)
            desc_text = self.tiny_font.render(ability["description"], True, self.GRAY)
            stats_text = self.tiny_font.render(f"Damage: {ability['damage']}, Range: {ability['range']}, Cooldown: {ability['cooldown']}ms", True, self.GRAY)
            
            self.screen.blit(name_text, (ability_rect.x + 10, ability_rect.y + 5))
            self.screen.blit(desc_text, (ability_rect.x + 10, ability_rect.y + 25))
            self.screen.blit(stats_text, (ability_rect.x + 10, ability_rect.y + 40))
            
            # Кнопка покупки
            buy_button = pygame.Rect(ability_rect.x + 580, ability_rect.y + 15, 70, 30)
            pygame.draw.rect(self.screen, self.GREEN, buy_button)
            buy_text = self.tiny_font.render("Buy", True, self.BLACK)
            self.screen.blit(buy_text, (buy_button.x + 25, buy_button.y + 8))
            
            ability_buttons.append((buy_button, ability_type))
            y_offset += 70
            
        return close_button, ability_buttons
    

    def draw_key_selection_dialog(self):
        """Рисует диалог выбора клавиши для способности"""
        # Полупрозрачный фон
        overlay = pygame.Surface((1000, 700))
        overlay.set_alpha(150)
        overlay.fill(self.BLACK)
        self.screen.blit(overlay, (0, 0))
        
        # Окно диалога
        dialog_rect = pygame.Rect(300, 250, 400, 200)
        pygame.draw.rect(self.screen, self.WHITE, dialog_rect)
        pygame.draw.rect(self.screen, self.BLACK, dialog_rect, 3)
        
        # Заголовок
        title = self.font.render("Choose Key", True, self.BLACK)
        self.screen.blit(title, (dialog_rect.x + 130, dialog_rect.y + 20))
        
        # Информация о способности
        if self.selected_ability_for_key in self.available_abilities:
            ability = self.available_abilities[self.selected_ability_for_key]
            ability_text = self.small_font.render(f"Ability: {ability['name']}", True, self.BLACK)
            self.screen.blit(ability_text, (dialog_rect.x + 20, dialog_rect.y + 60))
        
        # Получаем доступные клавиши
        my_player = None
        for player in self.players.values():
            if player.get("username") == self.username:
                my_player = player
                break
                
        used_keys = set()
        if my_player:
            used_keys = set(my_player.get("abilities", {}).keys())
        
        available_keys = [key for key in self.available_keys if key not in used_keys]
        
        # Рисуем кнопки клавиш
        key_buttons = []
        x_offset = dialog_rect.x + 20
        y_offset = dialog_rect.y + 90
        
        for i, key in enumerate(available_keys[:10]):  # Показываем только первые 10
            if i > 0 and i % 5 == 0:  # Новая строка каждые 5 кнопок
                x_offset = dialog_rect.x + 20
                y_offset += 35
                
            key_button = pygame.Rect(x_offset, y_offset, 30, 30)
            pygame.draw.rect(self.screen, self.LIGHT_GRAY, key_button)
            pygame.draw.rect(self.screen, self.BLACK, key_button, 2)
            
            key_text = self.small_font.render(key.upper(), True, self.BLACK)
            text_rect = key_text.get_rect(center=key_button.center)
            self.screen.blit(key_text, text_rect)
            
            key_buttons.append((key_button, key))
            x_offset += 35
        
        # Кнопка отмены
        cancel_button = pygame.Rect(dialog_rect.x + 300, dialog_rect.y + 160, 80, 30)
        pygame.draw.rect(self.screen, self.RED, cancel_button)
        cancel_text = self.small_font.render("Cancel", True, self.WHITE)
        self.screen.blit(cancel_text, (cancel_button.x + 20, cancel_button.y + 5))
        
        return key_buttons, cancel_button        

    def run(self):
        show_shop = False
        
        while self.running:
            for event in pygame.event.get():
                if event.type == pygame.QUIT:
                    self.running = False
                    
                elif event.type == pygame.KEYDOWN:
                    if self.state == GameState.LOGIN:
                        if event.key == pygame.K_TAB:
                            self.input_active = not self.input_active
                            self.password_active = not self.password_active
                        elif event.key == pygame.K_RETURN:
                            if self.input_text and self.password_text:
                                self.send_message("login", {
                                    "username": self.input_text,
                                    "password": self.password_text
                                })
                        elif event.key == pygame.K_BACKSPACE:
                            if self.input_active:
                                self.input_text = self.input_text[:-1]
                            elif self.password_active:
                                self.password_text = self.password_text[:-1]
                        else:
                            if self.input_active:
                                self.input_text += event.unicode
                            elif self.password_active:
                                self.password_text += event.unicode
                                
                    elif self.state == GameState.GAME:
                        # Обработка выбора клавиши для способности (приоритет)
                        if self.show_key_selection:
                            key_pressed = pygame.key.name(event.key).lower()
                            if key_pressed in ['q', 'w', 'e', 'r', 't', 'y']:
                                # Покупаем способность
                                self.send_message("buy_ability", {
                                    "ability_type": self.selected_ability_for_key,
                                    "key": key_pressed
                                })
                                self.show_key_selection = False
                                self.selected_ability_for_key = ""
                            elif event.key == pygame.K_ESCAPE:
                                self.show_key_selection = False
                                self.selected_ability_for_key = ""
                        elif not self.show_shop_in_game:
                            # Handle ability keys
                            key_pressed = pygame.key.name(event.key).lower()
                        my_player = None
                        for player in self.players.values():
                            if player.get("username") == self.username:
                                my_player = player
                                break
                                
                        if my_player and key_pressed in self.player_abilities:
                            # Проверяем кулдаун
                            current_time = pygame.time.get_ticks()
                            ability = self.player_abilities[key_pressed]
                            
                            if key_pressed not in self.ability_cooldowns or current_time >= self.ability_cooldowns[key_pressed]:
                                # Get mouse position for targeting
                                mouse_x, mouse_y = pygame.mouse.get_pos()
                                world_x, world_y = self.screen_to_world(mouse_x, mouse_y)
                                
                                # Добавляем анимацию использования способности
                                self.add_animation("ability_cast", my_player["x"], my_player["y"], 400)
                                
                                # Устанавливаем кулдаун
                                self.ability_cooldowns[key_pressed] = current_time + ability["cooldown"]
                                
                                # Отправляем ключ способности, а не тип
                                self.send_message("use_ability", {
                                    "ability_type": key_pressed,  # Отправляем ключ (q, w, e, etc.)
                                    "target_x": world_x,
                                    "target_y": world_y
                                })
                                print(f"Used ability {key_pressed} at {world_x}, {world_y}")
                            else:
                                print(f"Ability {key_pressed} is on cooldown")
                                
                elif event.type == pygame.MOUSEBUTTONDOWN:
                    if self.state == GameState.LOGIN:
                        username_rect, password_rect, login_button, register_button = self.draw_login_screen()
                        
                        if username_rect.collidepoint(event.pos):
                            self.input_active = True
                            self.password_active = False
                        elif password_rect.collidepoint(event.pos):
                            self.input_active = False
                            self.password_active = True
                        elif login_button.collidepoint(event.pos):
                            if self.input_text and self.password_text:
                                self.send_message("login", {
                                    "username": self.input_text,
                                    "password": self.password_text
                                })
                        elif register_button.collidepoint(event.pos):
                            if self.input_text and self.password_text:
                                self.send_message("register", {
                                    "username": self.input_text,
                                    "password": self.password_text
                                })
                                
                    elif self.state == GameState.LOBBY:
                        if show_shop:
                            back_button, ability_buttons = self.draw_shop_screen()
                            
                            if back_button.collidepoint(event.pos):
                                show_shop = False
                            # Handle ability purchases here
                            
                        else:
                            create_button, refresh_button, shop_button, room_buttons = self.draw_lobby_screen()
                            
                            if create_button.collidepoint(event.pos):
                                room_name = f"{self.username}'s Room"
                                self.send_message("create_room", {
                                    "name": room_name,
                                    "max_players": 10
                                })
                            elif refresh_button.collidepoint(event.pos):
                                self.send_message("get_rooms")
                            elif shop_button.collidepoint(event.pos):
                                show_shop = True
                                self.send_message("get_abilities")
                            else:
                                for room_button, room_id in room_buttons:
                                    if room_button.collidepoint(event.pos):
                                        self.send_message("join_room", {"room_id": room_id})
                                        
                    elif self.state == GameState.CHOOSE_ABILITY:
                        ability_buttons, key_buttons, confirm_button = self.draw_ability_choice_screen()
                        
                        # Handle ability selection
                        for ability_button, ability_type in ability_buttons:
                            if ability_button.collidepoint(event.pos):
                                self.selected_ability = ability_type
                                
                        # Handle key selection
                        for key_button, key in key_buttons:
                            if key_button.collidepoint(event.pos):
                                self.selected_key = key
                                
                        # Handle confirm
                        if confirm_button and confirm_button.collidepoint(event.pos):
                            self.send_message("choose_free_ability", {
                                "ability_type": self.selected_ability,
                                "key": self.selected_key
                            })
                            self.selected_ability = ""
                            self.selected_key = ""
                                    
                    elif self.state == GameState.GAME:
                        if self.show_shop_in_game:
                            # Обработка магазина в игре
                            close_button, ability_buttons = self.draw_in_game_shop()
                            
                            if close_button.collidepoint(event.pos):
                                self.show_shop_in_game = False
                            else:
                                for buy_button, ability_type in ability_buttons:
                                    if buy_button.collidepoint(event.pos):
                                        # Показать диалог выбора клавиши
                                        self.selected_ability_for_key = ability_type
                                        self.show_key_selection = True
                        else:
                            leave_button, shop_button = self.draw_game_screen()
                            
                            if leave_button.collidepoint(event.pos):
                                # Отправляем серверу сообщение о выходе из комнаты
                                self.send_message("leave_room")
                            elif shop_button.collidepoint(event.pos):
                                self.show_shop_in_game = True
                                self.send_message("get_abilities")
                            elif event.button == 1:  # Left click to move
                                world_x, world_y = self.screen_to_world(event.pos[0], event.pos[1])
                                self.send_message("move", {
                                    "target_x": world_x,
                                    "target_y": world_y
                                })
            
            # Clear messages after some time
            if self.error_message or self.success_message:
                if pygame.time.get_ticks() % 3000 < 100:
                    self.error_message = ""
                    self.success_message = ""
            
            # Draw current screen
            if self.state == GameState.LOGIN:
                self.draw_login_screen()
            elif self.state == GameState.LOBBY:
                if show_shop:
                    self.draw_shop_screen()
                else:
                    self.draw_lobby_screen()
            elif self.state == GameState.CHOOSE_ABILITY:
                self.draw_ability_choice_screen()
            elif self.state == GameState.GAME:
                self.update_camera()  # Обновляем камеру
                self.update_animations()  # Обновляем анимации
                if self.show_shop_in_game:
                    self.draw_game_screen()
                    self.draw_animations()  # Рисуем анимации
                    self.draw_in_game_shop()
                    if self.show_key_selection:
                        self.draw_key_selection_dialog()
                else:
                    self.draw_game_screen()
                    self.draw_animations()  # Рисуем анимации
                
            pygame.display.flip()
            self.clock.tick(60)
        
        pygame.quit()
        
    def get_available_key(self):
        """Находит первую свободную клавишу"""
        my_player = None
        for player in self.players.values():
            if player.get("username") == self.username:
                my_player = player
                break
                
        if not my_player:
            return self.available_keys[0]
            
        used_keys = set(my_player.get("abilities", {}).keys())
        for key in self.available_keys:
            if key not in used_keys:
                return key
        return None

if __name__ == "__main__":
    client = GameClient()
    client.run()