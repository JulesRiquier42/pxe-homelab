# Compatibilité

| Distribution | Architecture | Méthode |
| --- | --- | --- |
| Debian | amd64, arm64 | ISO netinst et netboot officiel, preseed |
| Ubuntu Server | amd64, arm64 | ISO serveur, autoinstall et NoCloud |
| Arch Linux | amd64 | ISO officielle, installation UEFI par script |
| Rocky Linux | amd64, arm64 | ISO boot, Kickstart et dépôts réseau |
| Proxmox VE | amd64, arm64 si publié | ISO Proxmox préparée pour PXE et réponse TOML |
| Proxmox Backup Server | amd64 si publié | ISO Proxmox préparée pour PXE et réponse TOML |
| Raspberry Pi OS Lite | arm64, Pi 5 | Image disque XZ, console réseau native |
| Ubuntu Server pour Pi | arm64, Pi 5 | Image disque XZ, cloud-init |

La présence d’une architecture dans le catalogue ne garantit pas sa compatibilité avec une carte particulière. Les images ARM UEFI génériques et les images Raspberry Pi suivent des parcours distincts. Le Pi 5 utilise ses images dédiées.

## ISO importées

L’import accepte les familles indiquées dans le formulaire. L’ISO doit contenir les chemins attendus par l’adaptateur. Ubuntu doit être une image Server avec `casper/`. Arch doit être une ISO officielle avec `arch/`. Rocky doit être une image boot et la version majeure saisie doit correspondre au dépôt public. Proxmox doit être compatible avec l’installation automatisée.

Pour une ISO Debian importée, le serveur tente d’extraire le noyau et l’initrd de l’ISO. Le comportement dépend de la version et du type d’image. Une ISO netinst peut demander son support local. Pour le parcours recommandé, utiliser le catalogue Debian officiel avec son initrd netboot et ses sommes de contrôle.

L’import vérifie la signature ISO 9660 et calcule une empreinte locale. Vérifier soi-même l’origine et la signature d’une image importée. Les images disque Pi ne passent pas par l’import ISO.

## Limites

- Le projet n’implémente pas une conversion universelle des ISO. Les installateurs nécessitent des adaptateurs spécifiques.
- Les distributions graphiques de bureau, Windows et les architectures 32 bits ne sont pas prises en charge.
- Le script Arch crée une installation UEFI simple avec une partition EFI et une racine ext4. Il efface le disque choisi et refuse les disques amovibles.
- Les installateurs Proxmox utilisent un disque cible unique en ext4. Le serveur prépare une copie de l’ISO par installation. Le support PXE dépend du format de l’ISO et de xorriso et zstd.
- Le parcours Pi efface le support sélectionné, y compris une carte SD. La vérification SHA256 de l’image reçue est effectuée à la fin de l’écriture. Ne pas démarrer un support après une erreur de vérification.
- Les images récentes peuvent modifier leurs paramètres d’installation. Les tests automatisés couvrent la génération et le catalogue. Le démarrage physique et les installations complètes doivent être validés sur le matériel cible.
