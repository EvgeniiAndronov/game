#!/usr/bin/env python3
import socket
import json
import time

def send_message(sock, server_addr, msg_type, data=None, username=""):
    message = {
        "type": msg_type,
        "data": data,
        "username": username
    }
    sock.sendto(json.dumps(message).encode(), server_addr)

def main():
    sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    server_addr = ("localhost", 8080)
    
    # Логин
    print("Logging in...")
    send_message(sock, server_addr, "login", {"username": "test", "password": "test"})
    
    # Получаем ответ
    data, _ = sock.recvfrom(4096)
    response = json.loads(data.decode())
    print(f"Login response: {response}")
    
    if response.get("type") == "login_success":
        username = "test"
        
        # Создаем комнату
        print("Creating room...")
        send_message(sock, server_addr, "create_room", {"name": "Test Room", "max_players": 10}, username)
        
        time.sleep(1)
        
        # Присоединяемся к комнате
        print("Joining room...")
        send_message(sock, server_addr, "join_room", {"room_id": "test_room_1"}, username)
        
        # Получаем ответ
        data, _ = sock.recvfrom(4096)
        response = json.loads(data.decode())
        print(f"Join response: {response}")
        
        if response.get("type") == "choose_free_ability":
            # Выбираем способность
            print("Choosing ability...")
            send_message(sock, server_addr, "choose_free_ability", {"ability_type": "laser_shot", "key": "q"}, username)
            
            time.sleep(1)
            
            # Используем способность несколько раз
            for i in range(10):
                print(f"Using ability {i+1}...")
                send_message(sock, server_addr, "use_ability", {"ability_type": "q", "target_x": 500, "target_y": 500}, username)
                time.sleep(0.5)
                
                # Получаем game_state
                try:
                    sock.settimeout(0.1)
                    data, _ = sock.recvfrom(4096)
                    response = json.loads(data.decode())
                    if response.get("type") == "game_state":
                        players = response.get("data", {}).get("players", {})
                        for player_id, player in players.items():
                            if player.get("username") == username:
                                print(f"Player coins: {player.get('coins', 0)}")
                except:
                    pass
                    
        print("Test completed")
    
    sock.close()

if __name__ == "__main__":
    main()