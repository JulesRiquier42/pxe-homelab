# Raspberry Pi 5

Le parcours utilise le chargeur EEPROM natif, le port Ethernet intégré et un environnement Alpine temporaire chargé par TFTP. Il n’exige pas de firmware UEFI tiers.

## Préparation

Installer le serveur avec `--enable-proxy --enable-pi`. Le script récupère une archive Alpine officielle vérifiée, place ses fichiers sous `tftp/pi5/` et sert le modloop via HTTP. Au démarrage, Alpine récupère les paquets nécessaires depuis ses dépôts. Le Pi doit disposer d’un accès Internet pour cette étape.

Configurer l’EEPROM depuis un système Raspberry Pi OS fonctionnel, selon le [guide officiel de configuration du bootloader](https://www.raspberrypi.com/documentation/computers/raspberry-pi.html). La commande habituelle pour modifier la configuration est

```bash
sudo rpi-eeprom-config -e
```

Ajouter ou adapter ces paramètres en conservant les autres réglages nécessaires

```text
BOOT_ORDER=0xf12
TFTP_IP=192.168.1.10
TFTP_PREFIX=1
TFTP_PREFIX_STR=pi5/
```

L’ordre ci-dessus essaie le réseau, puis la carte SD, puis recommence. Pour privilégier ensuite le support installé, remettre un ordre adapté aux disques utilisés. Par exemple `0xf461` essaie SD, NVMe puis USB avant de recommencer. Une configuration EEPROM incorrecte peut empêcher le démarrage. Conserver un support de récupération et suivre la documentation Raspberry Pi.

## Installation

1. Créer un code client dans la console web.
2. Démarrer le Pi par Ethernet. La console locale affiche les images compatibles.
3. Choisir l’image, le support et les paramètres. Confirmer l’effacement en saisissant `ERASE /dev/...`.
4. Attendre la vérification SHA256, puis éteindre et démarrer depuis le support installé.

Pour Raspberry Pi OS, la configuration utilise le fichier `userconf.txt`, le marqueur SSH et, pour une IP statique, un profil NetworkManager. Pour Ubuntu, les fichiers cloud-init de la partition de démarrage sont configurés.

Le Pi n’installe pas automatiquement les ISO ARM génériques ou Proxmox. Le firmware du Pi et les noyaux génériques ont des exigences matérielles différentes. Le démarrage natif et la configuration de la première connexion restent à valider sur le Pi réel.
