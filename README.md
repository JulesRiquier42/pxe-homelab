# PXE Homelab

Serveur de déploiement pour un hôte Arch Linux. Une console web authentifiée gère les images, les installations et les événements. Les clients UEFI utilisent iPXE. Le Raspberry Pi 5 dispose d’un parcours réseau natif séparé.

## Fonctionnalités

- Catalogue actualisé toutes les six heures depuis les sources officielles, avec téléchargement à la demande et vérification SHA256.
- Debian, Ubuntu Server, Arch Linux, Rocky Linux, Proxmox VE et Proxmox Backup Server. Les architectures affichées dépendent des images publiées par chaque éditeur.
- Import d’ISO et préparation des fichiers de démarrage pour les installateurs pris en charge.
- Configuration du hostname, du domaine, du compte, du disque et du réseau DHCP ou statique. Un code à usage unique lance l’installation depuis le client.
- Journal web en direct pour les téléchargements, les préparations et les étapes reconnues des installateurs Debian et Ubuntu. Le parcours Pi signale aussi la progression de l’écriture.
- Service systemd et proxy DHCP/TFTP dnsmasq. La box reste responsable des baux IPv4.
- Raspberry Pi 5 en démarrage réseau natif avec Raspberry Pi OS Lite 64 bits et Ubuntu Server pour Pi.

## Avant de commencer

Le serveur attendu est `192.168.1.10/24`. Le proxy écoute sur l’interface qui possède cette adresse. Le Geekom doit démarrer en UEFI réseau avec Secure Boot désactivé pour les chargeurs iPXE fournis. Le Pi doit être relié en Ethernet et son EEPROM doit être configurée comme décrit dans [le guide Pi](docs/raspberry-pi.md).

Une installation efface **tout le disque cible**. Vérifier son nom sur la machine cliente avant de confirmer. Tester d’abord sur une VM ou un disque dédié. L’installation automatique dépend des installateurs et du matériel. Voir [la matrice de compatibilité](docs/compatibilite.md).

## Installation sur Arch

Prérequis de compilation et d’exécution

```bash
sudo pacman -S --needed go libarchive openssl xorriso zstd curl dnsmasq iproute2
make test
make build
sudo ./deploy/install.sh --enable-proxy --enable-pi
```

Le script installe un utilisateur système dédié, le service web et, avec les options indiquées, le proxy et les fichiers de démarrage. Il vérifie les sommes des archives iPXE et Alpine. Il ne modifie pas le DHCP de la box. Pour installer les dépendances manquantes depuis les dépôts Arch configurés, utiliser `--install-deps` avec le script.

Si l’adresse ou le réseau diffèrent, définir `PXE_SERVER_IP`, `PXE_NETWORK`, `PXE_NETMASK`, `PXE_INTERFACE` et éventuellement `PXE_PORT` dans l’environnement de la commande exécutée en root. Les valeurs par défaut correspondent au réseau indiqué ci-dessus. L’interface est détectée à partir de l’adresse du serveur.

Ouvrir **http://192.168.1.10:8080**. Récupérer le mot de passe initial sur le serveur

```bash
sudo cat /var/lib/pxe-homelab/bootstrap-password
```

Le changer dans Paramètres. Le fichier initial est supprimé après modification. Aucun mot de passe n’est inclus dans le dépôt.

## Installer une machine

1. Dans la console, actualiser le catalogue si nécessaire. Choisir une image puis **Configurer**. L’image est téléchargée automatiquement si elle manque.
2. Saisir les paramètres et le disque cible. Écrire `ERASE` après vérification du disque. La console affiche un code temporaire.
3. Démarrer le client en réseau. Dans iPXE, saisir le code de l’installation. Sur le Pi, saisir le code dans la console native.
4. Suivre la préparation et les étapes dans **Journal en direct**. Après installation, démarrer depuis le disque local.

Autre parcours

1. Cliquer sur **Code client** dans la console.
2. Saisir le code au démarrage du client.
3. Choisir l’OS et remplir les champs directement dans le formulaire iPXE ou dans la console du Pi.

Le code client expire après 20 minutes. Un code d’installation préparée expire après deux heures. Un code utilisé ne peut pas être réutilisé. Les configurations de travail expirent après six heures ou au redémarrage du service.

## Exploitation

```bash
sudo systemctl status pxe-homelab pxe-homelab-proxy
sudo journalctl -u pxe-homelab -f
sudo journalctl -u pxe-homelab-proxy -f
```

Le service web stocke ses données dans `/var/lib/pxe-homelab`. Les fichiers TFTP sont dans `/srv/pxe-homelab/tftp`. Les ISO Proxmox préparées sont copiées pour chaque installation et peuvent occuper plusieurs gigaoctets. Les copies expirées sont nettoyées pendant le fonctionnement. Prévoir de l’espace pour les images, les extractions et les copies temporaires.

Les paramètres d’écoute sont dans `/etc/pxe-homelab/service.env` et la configuration réseau dans `/etc/pxe-homelab/dnsmasq.conf`. Après modification, adapter aussi les URL de `autoexec.ipxe` et du `cmdline.txt` du Pi. Redémarrer les services concernés.

### Mise à jour du binaire

Après sauvegarde des données et lecture des changements

```bash
git pull --ff-only
make test build
sudo systemctl stop pxe-homelab
sudo install -m 0755 bin/pxe-homelab /usr/local/bin/pxe-homelab
sudo systemctl start pxe-homelab
```

Les unités et les fichiers de démarrage ont leurs propres versions. Vérifier leurs changements avant de les remplacer.

### Développement

```bash
make test
make build
./bin/pxe-homelab -listen 127.0.0.1:8080 -base-url http://127.0.0.1:8080 -data ./data
```

Le premier lancement crée `data/bootstrap-password`. Les tests des sources officielles sont facultatifs et nécessitent Internet

```bash
PXE_LIVE_TEST=1 go test -v ./internal/server
go test -race ./...
```

## Sécurité

Ce service est destiné à un LAN de confiance. Les fichiers de démarrage et les images sont accessibles aux clients sans connexion. Les réponses d’installation contiennent des hachages de mots de passe et sont accessibles par un jeton aléatoire temporaire. HTTP et TFTP ne chiffrent pas le trafic. Isoler le réseau de déploiement et limiter son accès avec le pare-feu. Ne pas exposer le port web à Internet.

La console utilise un mot de passe haché par PBKDF2, des cookies de session HttpOnly et une protection contre les requêtes intersites. Le mot de passe du système cible est haché avant stockage en mémoire. Le jeton de réponse donne accès à ce hachage. Les formulaires iPXE transmis en HTTP restent lisibles sur le réseau. Pour un LAN non fiable, configurer TLS avec un certificat approuvé par les clients et adapter les URL de démarrage. TFTP reste non chiffré. Voir [sécurité et architecture](docs/architecture.md).

## Dépannage

- Aucun démarrage réseau sur le Geekom — vérifier UEFI IPv4, Secure Boot, câble, VLAN et journal dnsmasq. La box doit continuer à attribuer les IP.
- Boucle iPXE — vérifier que `autoexec.ipxe` est accessible à la racine TFTP. Certains firmwares demandent une configuration spécifique.
- Pi sans fichiers TFTP — vérifier `TFTP_IP`, `TFTP_PREFIX` et `BOOT_ORDER` dans l’EEPROM.
- Échec Proxmox — vérifier `xorriso`, `zstd`, l’espace libre et la compatibilité de l’ISO avec l’installation automatisée.
- Catalogue incomplet — consulter les avertissements de la console et le journal systemd. Les versions précédemment connues sont conservées si une source est indisponible.

## Documentation

- [Architecture et sécurité](docs/architecture.md)
- [Compatibilité des installateurs](docs/compatibilite.md)
- [Démarrage natif Raspberry Pi 5](docs/raspberry-pi.md)
- [Sources officielles](docs/sources.md)
