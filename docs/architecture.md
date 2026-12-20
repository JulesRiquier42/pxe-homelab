# Architecture et sécurité

## Composants

Le serveur Go fournit la console web embarquée, les scripts iPXE, les réponses d’installation et les fichiers en cache. Il ne nécessite aucune dépendance Go externe. Les outils système réalisent les opérations ISO et le hachage des mots de passe.

dnsmasq fournit TFTP et le proxy DHCP sur l’interface LAN. La configuration ne contient aucune plage d’attribution d’adresses. La box continue de répondre aux demandes DHCP et d’attribuer les baux.

Le chemin UEFI charge iPXE depuis TFTP, puis `autoexec.ipxe` charge le menu HTTP. Le menu présente un formulaire de code, puis un choix d’OS et des champs de configuration. L’interface pré-OS est un menu interactif iPXE, sans navigateur HTML. La console web d’administration possède une interface graphique adaptée au navigateur.

Le Pi 5 charge un noyau Alpine adapté au Pi depuis TFTP. Un overlay OpenRC lance une console locale Python. Le serveur fournit les images disque compressées et les paramètres de l’installation. Cette voie utilise le boot natif du Pi et son Ethernet intégré.

## Données

Le catalogue persiste dans `catalog.json`. Chaque image préparée possède un manifeste et un répertoire sous `media/`. Les fichiers `.ready` marquent les préparations terminées. Les ISO importées sont stockées localement. Les copies Proxmox propres à une installation se trouvent sous `jobs/`.

Les sessions, les codes, les paramètres d’installation et les événements du journal web restent en mémoire. Les événements sont aussi écrits sur la sortie standard et visibles dans journald. Après un redémarrage, les anciens codes et réponses deviennent invalides. Les anciens répertoires de tâches peuvent être supprimés manuellement après arrêt du service si aucun client ne les utilise.

## Accès

La console utilise un cookie HttpOnly SameSite Strict et une session de huit heures. Les opérations d’écriture exigent un en-tête spécifique. Les tentatives de connexion et d’utilisation des codes sont limitées par adresse source.

Les réponses sont adressées par un jeton aléatoire de 128 bits. Les réponses contiennent des hachages de mots de passe. Les URL sont donc sensibles. Les codes courts sont à usage unique et expirent. Les images et fichiers de démarrage restent accessibles sur le LAN pour permettre le démarrage.

Le mot de passe administrateur est dérivé avec PBKDF2-HMAC-SHA256. Les mots de passe des systèmes cibles sont hachés via OpenSSL avant stockage en mémoire. Le serveur ne journalise pas ces mots de passe.

## TLS

L’exécutable accepte `-tls-cert` et `-tls-key`. Pour activer TLS, créer une surcharge systemd de `ExecStart`, donner au compte de service un accès en lecture aux certificats, configurer `PXE_BASE_URL` avec l’origine HTTPS et mettre à jour les URL de démarrage. Les clients doivent faire confiance au certificat, y compris iPXE et les environnements d’installation. Le script d’installation configure HTTP pour permettre le premier démarrage sur un LAN isolé.

TFTP et les échanges DHCP restent sans chiffrement. Le filtrage réseau et la confiance dans le LAN restent nécessaires. Le service n’est pas destiné à une exposition publique.

## Journal

Le journal web reçoit les événements du serveur par SSE. Pour Debian et Ubuntu, un petit agent détecte des étapes connues dans les journaux locaux de l’installateur et transmet uniquement le nom de l’étape. Les journaux bruts peuvent contenir des secrets et ne sont pas envoyés. Les autres installateurs affichent leur progression sur leur console locale. Une étape finale signalée confirme l’exécution du hook correspondant, pas le succès du premier démarrage.
